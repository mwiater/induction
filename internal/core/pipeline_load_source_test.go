package induction

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestLoadPipelineWithConfigUsesSameParserForFilesystem(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "pipeline.yaml")
	data := []byte("name: demo\nsteps:\n  - name: step\n    model: model\n    userPrompt: hello\n")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	pipeline, err := LoadPipelineWithConfig(path, &Config{})
	if err != nil {
		t.Fatal(err)
	}
	if pipeline.Name != "demo" || pipeline.Steps[0].UserPrompt != "hello" || pipeline.FilePath != path {
		t.Fatalf("unexpected pipeline: %#v", pipeline)
	}
}

func TestConfigPostgresDefaultsOnlyWhenEnabled(t *testing.T) {
	cfg := &Config{ConfigSources: &ConfigSources{Postgres: &PostgresSourceConfig{Enabled: true}}}
	cfg.normalizeSourceDefaults()
	p := cfg.ConfigSources.Postgres
	if p.ConnectionStringEnv != "INDUCTION_POSTGRES_DSN" || p.Schema != "induction" || p.Table != "pipeline_configs" || p.ConnectionTimeout != Duration(5*time.Second) || p.QueryTimeout != Duration(10*time.Second) {
		t.Fatalf("unexpected PostgreSQL defaults: %#v", p)
	}
	cfg.ConfigSources.Postgres.ConnectionString = "host=db user=reader sslmode=disable"
	if got := cfg.PostgresSource().ConnectionString; got != "host=db user=reader sslmode=disable" {
		t.Fatalf("connection string was not copied: %q", got)
	}
	cfg.ConfigSources.Postgres.WriteConnectionString = "host=db user=writer sslmode=disable"
	if got := cfg.PostgresSource().WriteConnectionString; got != "host=db user=writer sslmode=disable" {
		t.Fatalf("write connection string was not copied: %q", got)
	}
	disabled := &Config{ConfigSources: &ConfigSources{Postgres: &PostgresSourceConfig{}}}
	disabled.normalizeSourceDefaults()
	if disabled.ConfigSources.Postgres.Schema != "" {
		t.Fatal("disabled source unexpectedly received defaults")
	}
}

func TestLoadPipelineWithConfigRejectsDisabledPostgresBeforeParsing(t *testing.T) {
	_, err := LoadPipelineWithConfig("postgres://research", &Config{})
	if err == nil || err.Error() != "pipeline configuration source is disabled" {
		t.Fatalf("unexpected error: %v", err)
	}
}
