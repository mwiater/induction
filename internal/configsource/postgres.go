package configsource

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var identifierPattern = regexp.MustCompile(`^[a-z_][a-z0-9_]{0,62}$`)

type postgresSource struct {
	config    PostgresConfig
	mu        sync.Mutex
	pool      *pgxpool.Pool
	writePool *pgxpool.Pool
}

func newPostgresSource(config PostgresConfig) *postgresSource {
	if config.ConnectionStringEnv == "" {
		config.ConnectionStringEnv = "INDUCTION_POSTGRES_DSN"
	}
	if config.Schema == "" {
		config.Schema = "induction"
	}
	if config.Table == "" {
		config.Table = "pipeline_configs"
	}
	if config.ConnectionTimeout == 0 {
		config.ConnectionTimeout = 5 * time.Second
	}
	if config.QueryTimeout == 0 {
		config.QueryTimeout = 10 * time.Second
	}
	return &postgresSource{config: config}
}

func (s *postgresSource) validate() error {
	if !s.config.Enabled {
		return ErrSourceDisabled
	}
	if !identifierPattern.MatchString(s.config.Schema) || !identifierPattern.MatchString(s.config.Table) {
		return errors.New("PostgreSQL schema and table must be safe lowercase identifiers")
	}
	if s.config.ConnectionTimeout <= 0 || s.config.QueryTimeout <= 0 {
		return errors.New("PostgreSQL timeouts must be greater than zero")
	}
	if strings.TrimSpace(s.config.ConnectionString) == "" && strings.TrimSpace(os.Getenv(s.config.ConnectionStringEnv)) == "" {
		return fmt.Errorf("PostgreSQL environment variable %q is not set", s.config.ConnectionStringEnv)
	}
	return nil
}

func (s *postgresSource) getPool(ctx context.Context) (*pgxpool.Pool, error) {
	return s.getPoolFor(ctx, "")
}

func (s *postgresSource) getPoolFor(ctx context.Context, override string) (*pgxpool.Pool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if override == "" && s.pool != nil {
		return s.pool, nil
	}
	if override != "" && s.writePool != nil {
		return s.writePool, nil
	}
	if err := s.validate(); err != nil {
		return nil, err
	}
	dsn := s.config.ConnectionString
	if override != "" {
		dsn = override
	}
	if strings.TrimSpace(dsn) == "" {
		dsn = os.Getenv(s.config.ConnectionStringEnv)
	}
	parsed, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, errors.New("invalid PostgreSQL connection settings")
	}
	parsed.ConnConfig.ConnectTimeout = s.config.ConnectionTimeout
	parsed.MaxConns = 2
	parsed.MinConns = 0
	pool, err := pgxpool.NewWithConfig(ctx, parsed)
	if err != nil {
		return nil, errors.New("create PostgreSQL connection pool")
	}
	if override == "" {
		s.pool = pool
	} else {
		s.writePool = pool
	}
	return pool, nil
}

func (s *postgresSource) fetch(ctx context.Context, ref Reference) (Result, error) {
	pool, err := s.getPool(ctx)
	if err != nil {
		return Result{}, err
	}
	queryCtx, cancel := context.WithTimeout(ctx, s.config.QueryTimeout)
	defer cancel()
	query := fmt.Sprintf("SELECT id::text, name, content, version, updated_at FROM %s WHERE name = $1", quoteIdentifier(s.config.Schema, s.config.Table))
	var result Result
	var updated time.Time
	err = pool.QueryRow(queryCtx, query, ref.Locator).Scan(&result.RecordID, &result.Name, &result.Data, &result.Version, &updated)
	if errors.Is(err, pgx.ErrNoRows) {
		return Result{}, fmt.Errorf("%w: postgres://%s", ErrNotFound, ref.Locator)
	}
	if err != nil {
		if errors.Is(queryCtx.Err(), context.DeadlineExceeded) {
			return Result{}, fmt.Errorf("PostgreSQL configuration fetch timed out")
		}
		return Result{}, errors.New("PostgreSQL configuration fetch failed")
	}
	if len(result.Data) == 0 || strings.TrimSpace(string(result.Data)) == "" {
		return Result{}, errors.New("PostgreSQL pipeline configuration content is empty")
	}
	base := s.config.ResourceBaseDir
	if base != "" && !filepath.IsAbs(base) {
		return Result{}, errors.New("PostgreSQL resourceBaseDir must be absolute")
	}
	result.Reference, result.CanonicalReference, result.Kind, result.ResourceBaseDir = ref.Original, ref.Canonical, ref.Kind, base
	result.UpdatedAt = &updated
	result.SHA256 = hashBytes(result.Data)
	return result, nil
}

func (s *postgresSource) list(ctx context.Context) ([]PipelineRecord, error) {
	pool, err := s.getPool(ctx)
	if err != nil {
		return nil, err
	}
	queryCtx, cancel := context.WithTimeout(ctx, s.config.QueryTimeout)
	defer cancel()
	query := fmt.Sprintf("SELECT name, description, version, updated_at FROM %s ORDER BY name", quoteIdentifier(s.config.Schema, s.config.Table))
	rows, err := pool.Query(queryCtx, query)
	if err != nil {
		return nil, postgresQueryError(queryCtx, err)
	}
	defer rows.Close()
	var records []PipelineRecord
	for rows.Next() {
		var record PipelineRecord
		var description *string
		if err := rows.Scan(&record.Name, &description, &record.Version, &record.UpdatedAt); err != nil {
			return nil, errors.New("PostgreSQL pipeline metadata scan failed")
		}
		if description != nil {
			record.Description = *description
		}
		records = append(records, record)
	}
	if err := rows.Err(); err != nil {
		return nil, postgresQueryError(queryCtx, err)
	}
	return records, nil
}

func (s *postgresSource) check(ctx context.Context) error {
	pool, err := s.getPool(ctx)
	if err != nil {
		return err
	}
	pingCtx, cancel := context.WithTimeout(ctx, s.config.ConnectionTimeout)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		if errors.Is(pingCtx.Err(), context.DeadlineExceeded) {
			return errors.New("PostgreSQL connection check timed out")
		}
		return errors.New("PostgreSQL connection check failed")
	}
	return nil
}

func (s *postgresSource) init(ctx context.Context) error {
	pool, err := s.getPoolFor(ctx, s.config.WriteConnectionString)
	if err != nil {
		return err
	}
	queryCtx, cancel := context.WithTimeout(ctx, s.config.QueryTimeout)
	defer cancel()
	statements := []string{
		fmt.Sprintf("CREATE SCHEMA IF NOT EXISTS %s", quoteSchema(s.config.Schema)),
		fmt.Sprintf("CREATE TABLE IF NOT EXISTS %s (id text PRIMARY KEY DEFAULT md5(random()::text || clock_timestamp()::text), name text NOT NULL UNIQUE, content text NOT NULL, description text, version integer NOT NULL DEFAULT 1, updated_at timestamptz NOT NULL DEFAULT now())", quoteIdentifier(s.config.Schema, s.config.Table)),
	}
	for _, statement := range statements {
		if _, err := pool.Exec(queryCtx, statement); err != nil {
			return postgresQueryError(queryCtx, err)
		}
	}
	return nil
}

func (s *postgresSource) migrate(ctx context.Context) error {
	if err := s.init(ctx); err != nil {
		return err
	}
	pool, err := s.getPoolFor(ctx, s.config.WriteConnectionString)
	if err != nil {
		return err
	}
	queryCtx, cancel := context.WithTimeout(ctx, s.config.QueryTimeout)
	defer cancel()
	for _, statement := range []string{
		fmt.Sprintf("ALTER TABLE %s ADD COLUMN IF NOT EXISTS description text", quoteIdentifier(s.config.Schema, s.config.Table)),
		fmt.Sprintf("ALTER TABLE %s ADD COLUMN IF NOT EXISTS version integer NOT NULL DEFAULT 1", quoteIdentifier(s.config.Schema, s.config.Table)),
		fmt.Sprintf("ALTER TABLE %s ADD COLUMN IF NOT EXISTS updated_at timestamptz NOT NULL DEFAULT now()", quoteIdentifier(s.config.Schema, s.config.Table)),
	} {
		if _, err := pool.Exec(queryCtx, statement); err != nil {
			return postgresQueryError(queryCtx, err)
		}
	}
	return nil
}

func (s *postgresSource) status(ctx context.Context) (DatabaseStatus, error) {
	pool, err := s.getPool(ctx)
	if err != nil {
		return DatabaseStatus{}, err
	}
	queryCtx, cancel := context.WithTimeout(ctx, s.config.QueryTimeout)
	defer cancel()
	var exists bool
	if err := pool.QueryRow(queryCtx, "SELECT EXISTS (SELECT 1 FROM information_schema.tables WHERE table_schema = $1 AND table_name = $2)", s.config.Schema, s.config.Table).Scan(&exists); err != nil {
		return DatabaseStatus{}, postgresQueryError(queryCtx, err)
	}
	return DatabaseStatus{Schema: s.config.Schema, Table: s.config.Table, Ready: exists}, nil
}

func (s *postgresSource) sync(ctx context.Context, files []PipelineFile) (SyncResult, error) {
	dsn := s.config.WriteConnectionString
	if strings.TrimSpace(dsn) == "" {
		return SyncResult{}, errors.New("PostgreSQL writeConnectionString is required for sync")
	}
	pool, err := s.getPoolFor(ctx, dsn)
	if err != nil {
		return SyncResult{}, err
	}
	queryCtx, cancel := context.WithTimeout(ctx, s.config.QueryTimeout)
	defer cancel()
	tx, err := pool.Begin(queryCtx)
	if err != nil {
		return SyncResult{}, postgresQueryError(queryCtx, err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	query := fmt.Sprintf("INSERT INTO %s AS pipeline_target (name, content) VALUES ($1, $2) ON CONFLICT (name) DO UPDATE SET content = EXCLUDED.content WHERE pipeline_target.content IS DISTINCT FROM EXCLUDED.content", quoteIdentifier(s.config.Schema, s.config.Table))
	var changed int64
	for _, file := range files {
		result, err := tx.Exec(queryCtx, query, file.Name, string(file.Content))
		if err != nil {
			return SyncResult{}, postgresQueryError(queryCtx, err)
		}
		changed += result.RowsAffected()
	}
	if err := tx.Commit(queryCtx); err != nil {
		return SyncResult{}, postgresQueryError(queryCtx, err)
	}
	return SyncResult{Files: len(files), Changed: changed}, nil
}

func (s *postgresSource) add(ctx context.Context, name string, content []byte) error {
	if strings.TrimSpace(name) == "" {
		return errors.New("PostgreSQL pipeline name is empty")
	}
	if len(content) == 0 {
		return errors.New("pipeline content is empty")
	}
	if strings.TrimSpace(s.config.WriteConnectionString) == "" {
		return errors.New("PostgreSQL writeConnectionString is required for addPipeline")
	}
	pool, err := s.getPoolFor(ctx, s.config.WriteConnectionString)
	if err != nil {
		return err
	}
	queryCtx, cancel := context.WithTimeout(ctx, s.config.QueryTimeout)
	defer cancel()
	var exists bool
	if err := pool.QueryRow(queryCtx, fmt.Sprintf("SELECT EXISTS (SELECT 1 FROM %s WHERE name = $1)", quoteIdentifier(s.config.Schema, s.config.Table)), name).Scan(&exists); err != nil {
		return postgresQueryError(queryCtx, err)
	}
	if exists {
		return fmt.Errorf("%w: %s", ErrAlreadyExists, name)
	}
	if _, err := pool.Exec(queryCtx, fmt.Sprintf("INSERT INTO %s (name, content) VALUES ($1, $2)", quoteIdentifier(s.config.Schema, s.config.Table)), name, string(content)); err != nil {
		return postgresQueryError(queryCtx, err)
	}
	return nil
}

func (s *postgresSource) remove(ctx context.Context, name string) error {
	if strings.TrimSpace(name) == "" {
		return errors.New("PostgreSQL pipeline name is empty")
	}
	if strings.TrimSpace(s.config.WriteConnectionString) == "" {
		return errors.New("PostgreSQL writeConnectionString is required for removePipeline")
	}
	pool, err := s.getPoolFor(ctx, s.config.WriteConnectionString)
	if err != nil {
		return err
	}
	queryCtx, cancel := context.WithTimeout(ctx, s.config.QueryTimeout)
	defer cancel()
	result, err := pool.Exec(queryCtx, fmt.Sprintf("DELETE FROM %s WHERE name = $1", quoteIdentifier(s.config.Schema, s.config.Table)), name)
	if err != nil {
		return postgresQueryError(queryCtx, err)
	}
	if result.RowsAffected() == 0 {
		return fmt.Errorf("%w: %s", ErrNotFound, name)
	}
	return nil
}

func postgresQueryError(ctx context.Context, err error) error {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return errors.New("PostgreSQL query timed out")
	}
	return errors.New("PostgreSQL query failed")
}

func quoteIdentifier(schema, table string) string { return pgx.Identifier{schema, table}.Sanitize() }
func quoteSchema(schema string) string            { return pgx.Identifier{schema}.Sanitize() }
func hashBytes(data []byte) string                { return fmt.Sprintf("%x", sha256.Sum256(data)) }

func (s *postgresSource) close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pool != nil {
		s.pool.Close()
		s.pool = nil
	}
	if s.writePool != nil {
		s.writePool.Close()
		s.writePool = nil
	}
}
