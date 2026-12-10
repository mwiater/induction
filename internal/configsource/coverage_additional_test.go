package configsource

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestNewResultCopiesDataAndHashesExactBytes(t *testing.T) {
	data := []byte("name: demo\n")
	result := NewResult(Reference{Original: "demo.yaml", Canonical: "demo.yaml", Kind: KindFile}, data)
	data[0] = 'X'
	if string(result.Data) != "name: demo\n" || result.SHA256 == "" {
		t.Fatalf("NewResult did not preserve input bytes: %#v", result)
	}
	if result.Reference != "demo.yaml" || result.Kind != KindFile {
		t.Fatalf("unexpected result metadata: %#v", result)
	}
}

func TestPostgresValidationRejectsUnsafeConfiguration(t *testing.T) {
	tests := []PostgresConfig{
		{Enabled: true, ConnectionString: "host=db", Schema: "BadSchema"},
		{Enabled: true, ConnectionString: "host=db", Table: "bad-table"},
		{Enabled: true, ConnectionString: "host=db", ConnectionTimeout: -time.Second},
		{Enabled: true, ConnectionString: "host=db", QueryTimeout: -time.Second},
	}
	for _, config := range tests {
		if err := newPostgresSource(config).validate(); err == nil {
			t.Errorf("validate(%+v) succeeded", config)
		}
	}
	t.Setenv("INDUCTION_MISSING_DSN", "")
	if err := newPostgresSource(PostgresConfig{Enabled: true, ConnectionStringEnv: "INDUCTION_MISSING_DSN"}).validate(); err == nil || !strings.Contains(err.Error(), "environment variable") {
		t.Fatalf("unexpected missing DSN error: %v", err)
	}
	if err := newPostgresSource(PostgresConfig{}).validate(); !errors.Is(err, ErrSourceDisabled) {
		t.Fatalf("disabled source error = %v", err)
	}
}

func TestPostgresWriteOperationsValidateBeforeConnecting(t *testing.T) {
	source := newPostgresSource(PostgresConfig{Enabled: true, ConnectionString: "host=db"})
	ctx := context.Background()
	if err := source.add(ctx, "", []byte("x")); err == nil {
		t.Fatal("empty add name was accepted")
	}
	if err := source.add(ctx, "demo", nil); err == nil {
		t.Fatal("empty add content was accepted")
	}
	if err := source.add(ctx, "demo", []byte("x")); err == nil || !strings.Contains(err.Error(), "writeConnectionString") {
		t.Fatalf("unexpected add error: %v", err)
	}
	if err := source.remove(ctx, ""); err == nil {
		t.Fatal("empty remove name was accepted")
	}
	if err := source.remove(ctx, "demo"); err == nil || !strings.Contains(err.Error(), "writeConnectionString") {
		t.Fatalf("unexpected remove error: %v", err)
	}
	if _, err := source.list(ctx); err == nil || !strings.Contains(err.Error(), "PostgreSQL query failed") {
		t.Fatalf("unexpected list error: %v", err)
	}
}

func TestPostgresHelpers(t *testing.T) {
	if got := quoteIdentifier("induction", "pipeline_configs"); got != `"induction"."pipeline_configs"` {
		t.Fatalf("quoteIdentifier = %q", got)
	}
	if got := hashBytes([]byte("hello")); got != "2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824" {
		t.Fatalf("hashBytes = %q", got)
	}
	if got := postgresQueryError(context.Background(), errors.New("boom")); got.Error() != "PostgreSQL query failed" {
		t.Fatalf("query error = %v", got)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Nanosecond)
	defer cancel()
	time.Sleep(time.Millisecond)
	if got := postgresQueryError(ctx, errors.New("boom")); got.Error() != "PostgreSQL query timed out" {
		t.Fatalf("timeout error = %v", got)
	}
}
