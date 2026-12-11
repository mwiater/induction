package configsource

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// PostgresConfig configures the optional PostgreSQL source. It is validated
// when a PostgreSQL reference is first fetched.
type PostgresConfig struct {
	Enabled               bool
	ConnectionString      string
	WriteConnectionString string
	ConnectionStringEnv   string
	Schema                string
	Table                 string
	ConnectionTimeout     time.Duration
	QueryTimeout          time.Duration
	ResourceBaseDir       string
}

// Resolver dispatches references to registered source adapters.
type Resolver struct {
	postgres *postgresSource
}

// NewResolver creates a resolver without opening a database connection.
func NewResolver(config PostgresConfig) *Resolver {
	return &Resolver{postgres: newPostgresSource(config)}
}

// Close releases resources owned by the resolver.
func (r *Resolver) Close() {
	if r != nil && r.postgres != nil {
		r.postgres.close()
	}
}

// Resolve validates and classifies a caller reference.
func Resolve(reference string) (Reference, error) {
	if reference == "" {
		return Reference{}, fmt.Errorf("%w: reference is empty", ErrInvalidReference)
	}
	if !strings.Contains(reference, "://") {
		return Reference{Original: reference, Canonical: reference, Locator: reference, Kind: KindFile}, nil
	}
	if strings.HasPrefix(strings.ToLower(reference), "postgres://") {
		encoded := reference[strings.Index(reference, "://")+3:]
		if encoded == "" || strings.ContainsAny(encoded, "?#@") {
			return Reference{}, fmt.Errorf("%w: postgres references only contain a pipeline name", ErrInvalidReference)
		}
		name, err := url.PathUnescape(encoded)
		if err != nil || !utf8.ValidString(name) || strings.TrimSpace(name) == "" || name != strings.TrimSpace(name) {
			return Reference{}, fmt.Errorf("%w: invalid PostgreSQL pipeline name", ErrInvalidReference)
		}
		for _, r := range name {
			if unicode.IsControl(r) || r == '/' || r == '\\' || unicode.IsSpace(r) {
				return Reference{}, fmt.Errorf("%w: invalid PostgreSQL pipeline name", ErrInvalidReference)
			}
		}
		return Reference{Original: reference, Canonical: "postgres://" + escapeName(name), Locator: name, Kind: KindPostgres}, nil
	}
	parsed, err := url.Parse(reference)
	if err != nil {
		return Reference{}, fmt.Errorf("%w: %v", ErrInvalidReference, err)
	}
	switch strings.ToLower(parsed.Scheme) {
	case "file":
		if parsed.RawQuery != "" || parsed.Fragment != "" || (parsed.Host != "" && parsed.Host != "localhost") {
			return Reference{}, fmt.Errorf("%w: file URI authority, query, and fragment are not supported", ErrInvalidReference)
		}
		path, err := url.PathUnescape(parsed.EscapedPath())
		if err != nil || !utf8.ValidString(path) || path == "" {
			return Reference{}, fmt.Errorf("%w: invalid file URI path", ErrInvalidReference)
		}
		canonical := (&url.URL{Scheme: "file", Path: path}).String()
		return Reference{Original: reference, Canonical: canonical, Locator: path, Kind: KindFile}, nil
	case "postgres":
		return Reference{}, fmt.Errorf("%w: malformed PostgreSQL reference", ErrInvalidReference)
	default:
		return Reference{}, fmt.Errorf("%w: scheme %q", ErrUnsupportedSource, parsed.Scheme)
	}
}

func escapeName(name string) string { return strings.ReplaceAll(url.PathEscape(name), "+", "%2B") }

// Fetch resolves and retrieves a pipeline configuration.
func (r *Resolver) Fetch(ctx context.Context, reference string) (Result, error) {
	ref, err := Resolve(reference)
	if err != nil {
		return Result{}, err
	}
	switch ref.Kind {
	case KindFile:
		data, err := os.ReadFile(filepath.Clean(ref.Locator))
		if err != nil {
			return Result{}, fmt.Errorf("read pipeline %q: %w", reference, err)
		}
		result := NewResult(ref, data)
		result.ResourceBaseDir = filepath.Dir(ref.Locator)
		return result, nil
	case KindPostgres:
		if r == nil || r.postgres == nil {
			return Result{}, ErrSourceDisabled
		}
		return r.postgres.fetch(ctx, ref)
	default:
		return Result{}, ErrUnsupportedSource
	}
}

// ListPipelines returns current PostgreSQL pipeline metadata in name order.
func (r *Resolver) ListPipelines(ctx context.Context) ([]PipelineRecord, error) {
	if r == nil || r.postgres == nil {
		return nil, ErrSourceDisabled
	}
	return r.postgres.list(ctx)
}

// CheckPostgres verifies configuration and obtains a live database connection.
func (r *Resolver) CheckPostgres(ctx context.Context) error {
	if r == nil || r.postgres == nil {
		return ErrSourceDisabled
	}
	return r.postgres.check(ctx)
}

// InitPostgres creates the Induction-owned schema and pipeline table.
func (r *Resolver) InitPostgres(ctx context.Context) error {
	if r == nil || r.postgres == nil {
		return ErrSourceDisabled
	}
	return r.postgres.init(ctx)
}

// MigratePostgres applies repeatable Induction-owned schema migrations.
func (r *Resolver) MigratePostgres(ctx context.Context) error {
	if r == nil || r.postgres == nil {
		return ErrSourceDisabled
	}
	return r.postgres.migrate(ctx)
}

// StatusPostgres reports the configured Induction database area.
func (r *Resolver) StatusPostgres(ctx context.Context) (DatabaseStatus, error) {
	if r == nil || r.postgres == nil {
		return DatabaseStatus{}, ErrSourceDisabled
	}
	return r.postgres.status(ctx)
}

// SyncPipelines adds or updates root-level YAML files without deleting rows.
func (r *Resolver) SyncPipelines(ctx context.Context, directory string) (SyncResult, error) {
	if r == nil || r.postgres == nil {
		return SyncResult{}, ErrSourceDisabled
	}
	if err := r.postgres.validate(); err != nil {
		return SyncResult{}, err
	}
	files, err := ReadPipelineDirectory(directory)
	if err != nil {
		return SyncResult{}, err
	}
	return r.postgres.sync(ctx, files)
}

// AddPipeline inserts one pipeline and rejects an existing database name.
func (r *Resolver) AddPipeline(ctx context.Context, name string, content []byte) error {
	if r == nil || r.postgres == nil {
		return ErrSourceDisabled
	}
	return r.postgres.add(ctx, name, content)
}

// RemovePipeline deletes one pipeline by exact database name.
func (r *Resolver) RemovePipeline(ctx context.Context, name string) error {
	if r == nil || r.postgres == nil {
		return ErrSourceDisabled
	}
	return r.postgres.remove(ctx, name)
}

// ReadPipelineDirectory reads only immediate .yaml and .yml files.
func ReadPipelineDirectory(directory string) ([]PipelineFile, error) {
	entries, err := os.ReadDir(directory)
	if err != nil {
		return nil, fmt.Errorf("read pipeline directory %q: %w", directory, err)
	}
	files := make([]PipelineFile, 0)
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		extension := strings.ToLower(filepath.Ext(entry.Name()))
		if extension != ".yaml" && extension != ".yml" {
			continue
		}
		path := filepath.Join(directory, entry.Name())
		info, err := entry.Info()
		if err != nil {
			return nil, fmt.Errorf("inspect pipeline file %q: %w", path, err)
		}
		if !info.Mode().IsRegular() {
			continue
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("read pipeline file %q: %w", path, err)
		}
		files = append(files, PipelineFile{Name: strings.TrimSuffix(entry.Name(), filepath.Ext(entry.Name())), Path: path, Content: content})
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Name < files[j].Name })
	for i := 1; i < len(files); i++ {
		if files[i-1].Name == files[i].Name {
			return nil, fmt.Errorf("pipeline directory contains duplicate name %q", files[i].Name)
		}
	}
	return files, nil
}

// PostgresReference returns the canonical reference for an exact pipeline name.
func PostgresReference(name string) (string, error) {
	if name == "" {
		return "", fmt.Errorf("%w: pipeline name is empty", ErrInvalidReference)
	}
	ref, err := Resolve("postgres://" + escapeName(name))
	if err != nil {
		return "", err
	}
	return ref.Canonical, nil
}
