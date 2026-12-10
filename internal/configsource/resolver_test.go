package configsource

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestResolveReferences(t *testing.T) {
	tests := []struct {
		input, kind, locator, canonical string
	}{
		{"pipelines/research.yaml", "file", "pipelines/research.yaml", "pipelines/research.yaml"},
		{"file:///tmp/research.yaml", "file", "/tmp/research.yaml", "file:///tmp/research.yaml"},
		{"postgres://Research%2BSQL", "postgres", "Research+SQL", "postgres://Research%2BSQL"},
		{"postgres://cross-domain-research", "postgres", "cross-domain-research", "postgres://cross-domain-research"},
	}
	for _, test := range tests {
		ref, err := Resolve(test.input)
		if err != nil {
			t.Fatalf("Resolve(%q): %v", test.input, err)
		}
		if string(ref.Kind) != test.kind || ref.Locator != test.locator || ref.Canonical != test.canonical {
			t.Errorf("Resolve(%q) = %#v", test.input, ref)
		}
	}
}

func TestResolveRejectsAmbiguousOrUnsupportedReferences(t *testing.T) {
	for _, input := range []string{"postgres://research?version=3", "postgres://research#fragment", "postgres://a/b", "postgres://a\\b", "postgres://", "postgres://a%2", "https://example.org/x", "file://other/x"} {
		if _, err := Resolve(input); err == nil {
			t.Errorf("Resolve(%q) succeeded", input)
		}
	}
}

func TestResolverFilesystemPreservesBytesAndDoesNotReadPostgresSettings(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "pipeline.yaml")
	want := []byte("# comment\r\nname: demo\r\nsteps:\r\n  - name: step\r\n    model: m\r\n    userPrompt: hello\r\n")
	if err := os.WriteFile(path, want, 0o600); err != nil {
		t.Fatal(err)
	}
	resolver := NewResolver(PostgresConfig{Enabled: true, ConnectionStringEnv: "INDUCTION_INVALID_DSN"})
	result, err := resolver.Fetch(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	if string(result.Data) != string(want) || result.SHA256 == "" || result.ResourceBaseDir != dir {
		t.Fatalf("unexpected result: %#v", result)
	}
	if _, err := resolver.Fetch(context.Background(), "postgres://missing"); err == nil || !strings.Contains(err.Error(), "environment variable") {
		t.Fatalf("unexpected remote error: %v", err)
	}
}

func TestResolverDisabledAndNotFoundSentinels(t *testing.T) {
	resolver := NewResolver(PostgresConfig{})
	_, err := resolver.Fetch(context.Background(), "postgres://research")
	if !errors.Is(err, ErrSourceDisabled) {
		t.Fatalf("errors.Is(%v, ErrSourceDisabled) = false", err)
	}
	if !errors.Is(ErrNotFound, ErrNotFound) {
		t.Fatal("sentinel is not comparable")
	}
}

func TestPostgresConnectionStringTakesPrecedenceOverEnvironment(t *testing.T) {
	t.Setenv("INDUCTION_TEST_DSN", "not-used")
	source := newPostgresSource(PostgresConfig{Enabled: true, ConnectionString: "host=db user=reader", ConnectionStringEnv: "INDUCTION_TEST_DSN"})
	if err := source.validate(); err != nil {
		t.Fatalf("passwordless configured DSN should validate: %v", err)
	}
}

func TestReadPipelineDirectorySelectsImmediateYAMLFiles(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"zeta.yaml":  "zeta",
		"alpha.yml":  "alpha",
		"ignore.txt": "ignore",
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, "nested.yaml"), 0o700); err != nil {
		t.Fatal(err)
	}
	selected, err := ReadPipelineDirectory(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(selected) != 2 || selected[0].Name != "alpha" || selected[1].Name != "zeta" || string(selected[0].Content) != "alpha" {
		t.Fatalf("selected files = %#v", selected)
	}
}

func TestReadPipelineDirectoryRejectsDuplicateStems(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"research.yaml", "research.yml"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("name: research\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := ReadPipelineDirectory(dir); err == nil || !strings.Contains(err.Error(), "duplicate name") {
		t.Fatalf("unexpected duplicate error: %v", err)
	}
}

func TestSyncRequiresConfiguredPostgresBeforeReadingDirectory(t *testing.T) {
	resolver := NewResolver(PostgresConfig{})
	_, err := resolver.SyncPipelines(context.Background(), filepath.Join(t.TempDir(), "missing"))
	if !errors.Is(err, ErrSourceDisabled) {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestSyncRequiresSeparateWriterConnectionString(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "research.yaml"), []byte("name: research\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	resolver := NewResolver(PostgresConfig{Enabled: true, ConnectionString: "host=db user=reader"})
	_, err := resolver.SyncPipelines(context.Background(), dir)
	if err == nil || !strings.Contains(err.Error(), "writeConnectionString is required") {
		t.Fatalf("unexpected writer configuration error: %v", err)
	}
}
