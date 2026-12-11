package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	induction "github.com/mwiater/induction"
)

func TestRenderSessionTranscript(t *testing.T) {
	session := &induction.ChatSession{
		Messages: []induction.Message{{Role: "system", Content: "hidden"}},
		Snapshots: []*induction.ModelSnapshot{{
			Messages: []induction.Message{
				{Role: "system", Content: "hidden"},
				{Role: "user", Content: "hello"},
				{Role: "assistant", Content: "answer"},
			},
			Interaction: []induction.Interaction{{Content: "answer", ReasoningContent: "thinking"}},
		}},
	}
	var out bytes.Buffer
	if err := induction.RenderSessionTranscript(&out, session); err != nil {
		t.Fatal(err)
	}
	result := out.String()
	if !strings.Contains(result, "★ You: hello") || !strings.Contains(result, "✦ Assistant: <think>thinking</think>answer") {
		t.Fatalf("unexpected transcript: %q", result)
	}
	if strings.Contains(result, "hidden") {
		t.Fatalf("system message leaked into transcript: %q", result)
	}
}

func TestSessionsPurgeCommandIsRegistered(t *testing.T) {
	command := NewRootCommand()
	sessions, _, err := command.Find([]string{"sessions"})
	if err != nil {
		t.Fatal(err)
	}
	purge, _, err := sessions.Find([]string{"purge"})
	if err != nil {
		t.Fatal(err)
	}
	if purge.Use != "purge" {
		t.Fatalf("unexpected purge command: %q", purge.Use)
	}
}

func TestSessionsSummarizeCommandIsRegistered(t *testing.T) {
	command := NewRootCommand()
	sessions, _, err := command.Find([]string{"sessions"})
	if err != nil {
		t.Fatal(err)
	}
	summarize, _, err := sessions.Find([]string{"summarize"})
	if err != nil {
		t.Fatal(err)
	}
	if summarize.Use != "summarize" {
		t.Fatalf("unexpected summarize command: %q", summarize.Use)
	}
}

func TestSessionsInspectLatest(t *testing.T) {
	workspace := t.TempDir()
	t.Chdir(workspace)
	if err := os.Mkdir(".sessions", 0o700); err != nil {
		t.Fatal(err)
	}
	old := `{"version":1,"id":"00000000-0000-4000-8000-000000000001","type":"direct","saved":true,"title":"old","model":"model","created_at":"2026-01-01T00:00:00Z","updated_at":"2026-01-01T00:00:00Z","messages":[{"role":"user","content":"old"}],"snapshots":[]}`
	latest := `{"version":1,"id":"00000000-0000-4000-8000-000000000002","type":"direct","saved":true,"title":"latest","model":"model","created_at":"2026-01-02T00:00:00Z","updated_at":"2026-01-02T00:00:00Z","messages":[{"role":"user","content":"latest"}],"snapshots":[]}`
	if err := os.WriteFile(filepath.Join(".sessions", "old.json"), []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(".sessions", "latest.json"), []byte(latest), 0o600); err != nil {
		t.Fatal(err)
	}
	command := NewRootCommand()
	var out bytes.Buffer
	command.SetOut(&out)
	command.SetErr(&out)
	command.SetArgs([]string{"sessions", "inspect", "--latest"})
	if err := command.Execute(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "★ You: latest") || strings.Contains(out.String(), "★ You: old") {
		t.Fatalf("unexpected transcript: %q", out.String())
	}
}

func TestSessionsInspectLatestRejectsSessionPath(t *testing.T) {
	command := NewRootCommand()
	command.SetArgs([]string{"sessions", "inspect", "--latest", "--session", "somewhere.json"})
	if err := command.Execute(); err == nil || !strings.Contains(err.Error(), "cannot be combined") {
		t.Fatalf("error = %v", err)
	}
}

func TestSessionsFailedCommandListsFailures(t *testing.T) {
	workspace := t.TempDir()
	t.Chdir(workspace)
	if err := os.Mkdir(".sessions", 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(".sessions", "failed.json"), []byte(`{"error":"model failed"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(".sessions", "ok.json"), []byte(`{"error":""}`), 0o600); err != nil {
		t.Fatal(err)
	}

	command := NewRootCommand()
	var out bytes.Buffer
	command.SetOut(&out)
	command.SetErr(&out)
	command.SetArgs([]string{"sessions", "list-failed"})
	if err := command.Execute(); err != nil {
		t.Fatal(err)
	}
	if got, want := out.String(), ".sessions/failed.json: model failed\n"; got != want {
		t.Fatalf("output = %q, want %q", got, want)
	}
}

func TestSessionsCleanRequiresFailedFlag(t *testing.T) {
	workspace := t.TempDir()
	t.Chdir(workspace)
	if err := os.Mkdir(".sessions", 0o700); err != nil {
		t.Fatal(err)
	}
	failed := filepath.Join(".sessions", "failed.json")
	if err := os.WriteFile(failed, []byte(`{"version":1,"id":"00000000-0000-0000-0000-000000000104","type":"direct","saved":false,"title":"","model":"model","messages":[],"snapshots":[],"error":"model failed"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	invalid := filepath.Join(".sessions", "invalid.json")
	if err := os.WriteFile(invalid, []byte(`not json`), 0o600); err != nil {
		t.Fatal(err)
	}

	command := NewRootCommand()
	command.SetArgs([]string{"sessions", "clean"})
	if err := command.Execute(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(failed); err != nil {
		t.Fatalf("failed session was removed without --failed: %v", err)
	}
	if _, err := os.Stat(invalid); !os.IsNotExist(err) {
		t.Fatalf("invalid session was not removed: %v", err)
	}

	command = NewRootCommand()
	command.SetArgs([]string{"sessions", "clean", "--failed"})
	if err := command.Execute(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(failed); !os.IsNotExist(err) {
		t.Fatalf("failed session was not removed with --failed: %v", err)
	}
}
