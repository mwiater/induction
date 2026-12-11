// Package configsource retrieves pipeline YAML from local and configured remote sources.
package configsource

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"time"
)

// Kind identifies the adapter that supplied a pipeline configuration.
type Kind string

const (
	// KindFile identifies a local filesystem configuration.
	KindFile Kind = "file"
	// KindPostgres identifies a PostgreSQL configuration.
	KindPostgres Kind = "postgres"
)

// Reference is a validated pipeline configuration reference.
type Reference struct {
	// Original is the reference supplied by the caller.
	Original string
	// Canonical is the stable escaped representation of the reference.
	Canonical string
	// Locator is the decoded source-specific location.
	Locator string
	// Kind identifies the source adapter.
	Kind Kind
}

// Result contains the exact bytes and provenance returned by a source.
type Result struct {
	// Data is the unmodified UTF-8 YAML returned by the source.
	Data []byte
	// Reference is the original caller reference.
	Reference string
	// CanonicalReference is the stable escaped reference.
	CanonicalReference string
	// Kind identifies the source adapter.
	Kind Kind
	// ResourceBaseDir is the base used for relative local resources.
	ResourceBaseDir string
	// RecordID is the PostgreSQL record UUID when applicable.
	RecordID string
	// Name is the exact PostgreSQL record name when applicable.
	Name string
	// Version is the PostgreSQL current revision when applicable.
	Version int
	// UpdatedAt is the PostgreSQL revision timestamp when applicable.
	UpdatedAt *time.Time
	// SHA256 is the lowercase hash of Data.
	SHA256 string
}

// PipelineRecord is the metadata returned by PostgreSQL list operations.
type PipelineRecord struct {
	// Name is the exact database pipeline name.
	Name string
	// Description is the optional database description.
	Description string
	// Version is the current database revision.
	Version int
	// UpdatedAt is the current database revision timestamp.
	UpdatedAt time.Time
}

// PipelineFile is one root-level YAML file selected for synchronization.
type PipelineFile struct {
	// Name is the filename stem used as the database pipeline name.
	Name string
	// Path is the local source path.
	Path string
	// Content is the exact file content.
	Content []byte
}

// SyncResult summarizes one additive synchronization run.
type SyncResult struct {
	// Files is the number of selected source files.
	Files int
	// Changed is the number of inserted or changed database rows reported by PostgreSQL.
	Changed int64
}

// DatabaseStatus describes the configured Induction database area.
type DatabaseStatus struct {
	Schema string `json:"schema"`
	Table  string `json:"table"`
	Ready  bool   `json:"ready"`
}

// ErrNotFound indicates that a source has no matching configuration.
var ErrNotFound = errors.New("pipeline configuration not found")

// ErrInvalidReference indicates malformed source syntax.
var ErrInvalidReference = errors.New("invalid pipeline configuration reference")

// ErrUnsupportedSource indicates an explicit scheme without an adapter.
var ErrUnsupportedSource = errors.New("unsupported pipeline configuration source")

// ErrSourceDisabled indicates that a requested adapter is disabled.
var ErrSourceDisabled = errors.New("pipeline configuration source is disabled")

// ErrAlreadyExists indicates that an add operation would replace an existing row.
var ErrAlreadyExists = errors.New("pipeline configuration already exists")

// NewResult constructs a result and hashes its exact bytes.
func NewResult(ref Reference, data []byte) Result {
	digest := sha256.Sum256(data)
	return Result{Data: append([]byte(nil), data...), Reference: ref.Original, CanonicalReference: ref.Canonical, Kind: ref.Kind, SHA256: hex.EncodeToString(digest[:])}
}

// Source retrieves raw configuration bytes for a resolved reference.
type Source interface {
	Fetch(ctx context.Context, ref Reference) (Result, error)
}
