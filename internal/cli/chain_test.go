package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	induction "github.com/mwiater/induction"
)

func cliChainFixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "p.yaml"), []byte("name: p\nsteps:\n  - name: one\n    model: m\n    userPrompt: hello\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "chain.yaml")
	if err := os.WriteFile(path, []byte("name: cli-test\ncontext:\n  overflow: truncate\npipelines:\n  - pipeline: p.yaml\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestChainCommandValidateIsReadOnly(t *testing.T) {
	path := cliChainFixture(t)
	command := newChainCommand()
	var out, errOut bytes.Buffer
	command.SetOut(&out)
	command.SetErr(&errOut)
	command.SetArgs([]string{"--validate", path})
	if err := command.Execute(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "name: cli-test") || !strings.Contains(out.String(), "overflow: truncate") {
		t.Fatalf("output = %q", out.String())
	}
	if _, err := os.Stat(".chain-executions"); !os.IsNotExist(err) {
		t.Fatalf("validation created execution data: %v", err)
	}
}

func TestChainCommandRejectsConflictingActions(t *testing.T) {
	for name, args := range map[string][]string{
		"list and validate":       {"--list", "--validate", "chain.yaml"},
		"extra execution args":    {"one.yaml", "two.yaml"},
		"resume argument":         {"--resume", "chain-test", "extra"},
		"noninteractive validate": {"--non-interactive", "--validate", "chain.yaml"},
	} {
		t.Run(name, func(t *testing.T) {
			command := newChainCommand()
			command.SetArgs(args)
			if err := command.Execute(); err == nil {
				t.Fatal("expected error")
			}
		})
	}
}

func TestChainCommandListAndInspect(t *testing.T) {
	t.Chdir(t.TempDir())
	root := ".chain-executions"
	for _, item := range []struct {
		id, name, status string
		updated          time.Time
	}{{"chain-new", "new", "running", time.Now().UTC()}, {"chain-old", "old", "failed", time.Now().Add(-time.Hour).UTC()}} {
		dir := filepath.Join(root, item.id)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		m := induction.ChainManifest{SchemaVersion: 1, ID: item.id, Name: item.name, Status: item.status, UpdatedAt: item.updated, Stages: []induction.ChainStageManifest{{Index: 1, Status: item.status}}}
		b, _ := json.Marshal(m)
		if err := os.WriteFile(filepath.Join(dir, "manifest.json"), b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	list := newChainCommand()
	var listOut bytes.Buffer
	list.SetOut(&listOut)
	list.SetArgs([]string{"--list"})
	if err := list.Execute(); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(listOut.String()), "\n")
	if len(lines) != 2 || !strings.HasPrefix(lines[0], "chain-new") {
		t.Fatalf("list = %q", listOut.String())
	}
	inspect := newChainCommand()
	var inspectOut bytes.Buffer
	inspect.SetOut(&inspectOut)
	inspect.SetArgs([]string{"--inspect", "chain-old"})
	if err := inspect.Execute(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(inspectOut.String(), `"name": "old"`) {
		t.Fatalf("inspect = %q", inspectOut.String())
	}
}
