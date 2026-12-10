package induction

import (
	"os"
	"path/filepath"
	"testing"
)

func TestBuildSessionSummary(t *testing.T) {
	root := t.TempDir()
	sessions := filepath.Join(root, ".sessions")
	batches := filepath.Join(root, ".batches")
	artifacts := filepath.Join(root, ".pipeline-artifacts")
	for _, directory := range []string{sessions, batches, artifacts} {
		if err := os.MkdirAll(directory, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	session := `{"version":1,"id":"session-1","type":"pipeline","title":"demo","model":"model-a","updated_at":"2026-01-02T03:04:05Z","messages":[{"role":"user","content":"hello"}],"snapshots":[{"ModelID":"model-a","inputType":"vision"}]}`
	if err := os.WriteFile(filepath.Join(sessions, "session-1.json"), []byte(session), 0o600); err != nil {
		t.Fatal(err)
	}
	failed := `{"version":1,"id":"session-2","type":"pipeline","title":"demo","model":"model-a","error":"pipeline step \"extract\" returned invalid JSON","snapshots":[]}`
	if err := os.WriteFile(filepath.Join(sessions, "session-2.json"), []byte(failed), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sessions, "invalid.json"), []byte("not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	batch := `{"id":"batch-1","pipeline":"demo","status":"completed_with_errors","items":[{"status":"completed"},{"status":"failed"}]}`
	if err := os.WriteFile(filepath.Join(batches, "batch-1.json"), []byte(batch), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "v1_models.json"), []byte(`{"data":[{"id":"model-a"},{"id":"model-unused"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(artifacts, "session-1"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(artifacts, "session-1", "final-output.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(artifacts, "orphan"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(artifacts, "orphan", "final-output.md"), []byte("output"), 0o600); err != nil {
		t.Fatal(err)
	}

	result, err := BuildSessionSummary(SessionSummaryOptions{SessionsDirectory: sessions, BatchesDirectory: batches, ArtifactsDirectory: artifacts, ModelCatalogPath: filepath.Join(root, "v1_models.json")})
	if err != nil {
		t.Fatal(err)
	}
	if result.Sessions.Files != 3 || result.Sessions.Loaded != 2 || result.Sessions.Invalid != 1 || result.Sessions.Errors != 1 {
		t.Fatalf("sessions = %+v", result.Sessions)
	}
	if result.Sessions.InputTypes["vision"] != 1 || result.Sessions.Types["pipeline"] != 2 {
		t.Fatalf("session dimensions = %+v", result.Sessions)
	}
	if len(result.TopModels) != 1 || result.TopModels[0].Name != "model-a" || result.TopModels[0].Uses != 3 {
		t.Fatalf("top models = %+v", result.TopModels)
	}
	if len(result.UnderrepresentedModels) != 2 || result.UnderrepresentedModels[0].Name != "model-unused" || result.UnderrepresentedModels[0].Uses != 0 {
		t.Fatalf("underrepresented models = %+v", result.UnderrepresentedModels)
	}
	if result.Batches.Loaded != 1 || result.Batches.Completed != 1 || result.Batches.Failed != 1 {
		t.Fatalf("batches = %+v", result.Batches)
	}
	if result.Artifacts.Runs != 2 || result.Artifacts.Files != 2 || result.Artifacts.ByName["final-output.json"] != 1 {
		t.Fatalf("artifacts = %+v", result.Artifacts)
	}
	if result.Reconciliation.ArtifactRunsWithoutSessions != 1 || result.Reconciliation.SessionsWithoutArtifactRuns != 1 {
		t.Fatalf("reconciliation = %+v", result.Reconciliation)
	}
	if len(result.Failures) != 1 || result.Failures[0].Class != "invalid_output" {
		t.Fatalf("failures = %+v", result.Failures)
	}
}
