package induction

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writeChainFixture(t *testing.T, definition, pipeline string) string {
	t.Helper()
	dir := t.TempDir()
	p := filepath.Join(dir, "p.yaml")
	if err := os.WriteFile(p, []byte(pipeline), 0o600); err != nil {
		t.Fatal(err)
	}
	c := filepath.Join(dir, "chain.yaml")
	if err := os.WriteFile(c, []byte(definition), 0o600); err != nil {
		t.Fatal(err)
	}
	return c
}

func TestLoadChainDefaultsAndRelativeResolution(t *testing.T) {
	path := writeChainFixture(t, "name: demo\npipelines:\n  - pipeline: p.yaml\n  - pipeline: p.yaml\n    inherit: all-final\n", "name: p\nsteps:\n  - name: one\n    model: test\n    userPrompt: hello\n")
	c, err := LoadChain(path)
	if err != nil {
		t.Fatal(err)
	}
	if c.Pipelines[0].Inherit != "final" || c.Pipelines[1].Inherit != "all-final" {
		t.Fatalf("defaults = %#v", c.Pipelines)
	}
	if !filepath.IsAbs(c.Pipelines[0].Pipeline) || c.Pipelines[0].Pipeline != c.Pipelines[1].Pipeline {
		t.Fatalf("resolved paths = %#v", c.Pipelines)
	}
}

func TestLoadChainRejectsStrictDefinitionErrors(t *testing.T) {
	pipeline := "name: p\nsteps:\n  - name: one\n    model: test\n    userPrompt: hello\n"
	for name, definition := range map[string]string{
		"unknown":    "name: demo\nunknown: true\npipelines:\n - pipeline: p.yaml\n",
		"duplicate":  "name: demo\nname: other\npipelines:\n - pipeline: p.yaml\n",
		"empty":      "name: demo\npipelines: []\n",
		"first mode": "name: demo\npipelines:\n - pipeline: p.yaml\n   inherit: session\n",
	} {
		t.Run(name, func(t *testing.T) {
			path := writeChainFixture(t, definition, pipeline)
			if _, err := LoadChain(path); err == nil {
				t.Fatal("expected error")
			}
		})
	}
}

func TestLoadChainPoliciesAndAbsolutePaths(t *testing.T) {
	pipeline := "name: p\nsteps:\n  - name: one\n    model: test\n    userPrompt: hello\n"
	dir := t.TempDir()
	pipelinePath := filepath.Join(dir, "p.yaml")
	if err := os.WriteFile(pipelinePath, []byte(pipeline), 0o600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "chain.yaml")
	definition := "name: demo\ncontext:\n  overflow: truncate\npipelines:\n  - pipeline: " + pipelinePath + "\n    inherit: none\n    context:\n      overflow: error\n"
	if err := os.WriteFile(path, []byte(definition), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := LoadChain(path)
	if err != nil {
		t.Fatal(err)
	}
	if c.Context == nil || c.Context.Overflow != ChainOverflowTruncate {
		t.Fatalf("chain context = %#v", c.Context)
	}
	if c.Pipelines[0].Context == nil || c.Pipelines[0].Context.Overflow != ChainOverflowError {
		t.Fatalf("stage context = %#v", c.Pipelines[0].Context)
	}
	if !filepath.IsAbs(c.Pipelines[0].Pipeline) {
		t.Fatalf("pipeline path is not absolute: %q", c.Pipelines[0].Pipeline)
	}
}

func TestLoadChainRejectsMalformedDocumentsAndReferences(t *testing.T) {
	pipeline := "name: p\nsteps:\n  - name: one\n    model: test\n    userPrompt: hello\n"
	for name, definition := range map[string]string{
		"second document":    "name: demo\npipelines:\n - pipeline: p.yaml\n---\nname: extra\n",
		"missing pipeline":   "name: demo\npipelines:\n - pipeline: missing.yaml\n",
		"empty path":         "name: demo\npipelines:\n - pipeline: '  '\n",
		"bad overflow":       "name: demo\ncontext:\n  overflow: discard\npipelines:\n - pipeline: p.yaml\n",
		"bad stage overflow": "name: demo\npipelines:\n - pipeline: p.yaml\n   context:\n     overflow: discard\n",
	} {
		t.Run(name, func(t *testing.T) {
			path := writeChainFixture(t, definition, pipeline)
			if _, err := LoadChain(path); err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
}

func writePersistedChainSession(t *testing.T, path string, session *ChatSession) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(session)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestBuildChainHandoffModesAndDeterministicHash(t *testing.T) {
	t.Chdir(t.TempDir())
	firstPath := filepath.Join(".sessions", "first.json")
	secondPath := filepath.Join(".sessions", "second.json")
	writePersistedChainSession(t, firstPath, &ChatSession{Version: chatSessionVersion, ID: "00000000-0000-4000-8000-000000000001", Type: sessionTypePipeline, Saved: true, Title: "first", Model: "m", FinalOutput: `{"large":9007199254740993}`})
	writePersistedChainSession(t, secondPath, &ChatSession{Version: chatSessionVersion, ID: "00000000-0000-4000-8000-000000000002", Type: sessionTypePipeline, Saved: true, Title: "second", Model: "m", FinalOutput: "plain\ntext"})
	prior := []ChainStageManifest{{Index: 1, Status: "completed", SessionPath: firstPath}, {Index: 2, Status: "completed", SessionPath: secondPath}}
	second, err := LoadChatSession(secondPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"final", "all-final"} {
		handoff, hash, err := buildChainHandoff(second, prior, mode, "p.yaml")
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(handoff, `--- BEGIN INHERITED PIPELINE DATA ---`) || hash == "" {
			t.Fatalf("mode %s handoff=%q hash=%q", mode, handoff, hash)
		}
		want := sha256.Sum256([]byte(handoff))
		if hash != hex.EncodeToString(want[:]) {
			t.Fatalf("mode %s hash mismatch", mode)
		}
		if mode == "final" && strings.Contains(handoff, "first") {
			t.Fatal("final mode included non-immediate source")
		}
		if mode == "all-final" && !strings.Contains(handoff, "9007199254740993") {
			t.Fatal("all-final lost numeric precision")
		}
	}
	if got, _, err := buildChainHandoff(second, prior, "none", "p.yaml"); err != nil || got != "" {
		t.Fatalf("none handoff=%q err=%v", got, err)
	}
	sessionHandoff, _, err := buildChainHandoff(second, prior, "session", "p.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(sessionHandoff, `"final_output"`) {
		t.Fatal("session mode did not include persisted JSON")
	}
}

func TestBuildChainArtifactHandoffRejectsMissingAndReadsTextJSON(t *testing.T) {
	t.Chdir(t.TempDir())
	session := &ChatSession{Version: chatSessionVersion, ID: "00000000-0000-4000-8000-000000000003", Type: sessionTypePipeline, Saved: true, Title: "stage", Model: "m", FinalOutput: "ok"}
	prior := []ChainStageManifest{{Index: 1, Status: "completed", SessionPath: "stage.json"}}
	if _, _, err := buildChainHandoff(session, prior, "artifacts", "p.yaml"); err == nil || !strings.Contains(err.Error(), "artifact_unavailable") {
		t.Fatalf("missing artifact error = %v", err)
	}
	root := filepath.Join(".pipeline-artifacts", session.ID)
	if err := os.MkdirAll(root, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "text.txt"), []byte("hello ✓"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "data.json"), []byte(`{"n":9007199254740993}`), 0o600); err != nil {
		t.Fatal(err)
	}
	handoff, _, err := buildChainHandoff(session, prior, "artifacts", "p.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(handoff, "hello ✓") || !strings.Contains(handoff, "9007199254740993") {
		t.Fatalf("artifact handoff = %s", handoff)
	}
}

func TestBuildChainHandoffRejectsBinaryAndOversizedArtifacts(t *testing.T) {
	t.Chdir(t.TempDir())
	session := &ChatSession{ID: "00000000-0000-4000-8000-000000000004"}
	prior := []ChainStageManifest{{Index: 1, Status: "completed", SessionPath: "stage.json"}}
	root := filepath.Join(".pipeline-artifacts", session.ID)
	if err := os.MkdirAll(root, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "binary.bin"), []byte{0xff, 0xfe}, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := buildChainHandoff(session, prior, "artifacts", "p.yaml"); err == nil || !strings.Contains(err.Error(), "unsupported binary") {
		t.Fatalf("binary error = %v", err)
	}
	if err := os.Remove(filepath.Join(root, "binary.bin")); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(filepath.Join(root, "large.txt"))
	if err != nil {
		t.Fatal(err)
	}
	chunk := strings.Repeat("x", 1<<20)
	for i := 0; i < chainHandoffLimit/(1<<20)+1; i++ {
		if _, err := f.WriteString(chunk); err != nil {
			t.Fatal(err)
		}
	}
	_ = f.Close()
	if _, _, err := buildChainHandoff(session, prior, "artifacts", "p.yaml"); err == nil || !strings.Contains(err.Error(), "handoff_too_large") {
		t.Fatalf("large error = %v", err)
	}
}

func TestWriteChainManifestAtomicAndPrivate(t *testing.T) {
	dir := t.TempDir()
	now := time.Now().UTC()
	m := &ChainManifest{SchemaVersion: 1, ID: "chain-test", Name: "test", Status: "pending", CreatedAt: now, UpdatedAt: now}
	if err := writeChainManifest(dir, m); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "manifest.json")
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("manifest permissions = %o", info.Mode().Perm())
	}
	loaded, err := readChainManifest(path)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.ID != m.ID || loaded.SchemaVersion != 1 {
		t.Fatalf("loaded = %#v", loaded)
	}
}

func TestReconcileRunningStage(t *testing.T) {
	t.Chdir(t.TempDir())
	meta := &ChainSessionMetadata{ID: "chain-test", Index: 2, AttemptID: "a-1"}
	session := &ChatSession{Version: chatSessionVersion, ID: "00000000-0000-4000-8000-000000000005", Type: sessionTypePipeline, Saved: true, Title: "stage", Model: "m", FinalOutput: "done", Chain: meta}
	path := filepath.Join(sessionDirectory, session.ID+".json")
	writePersistedChainSession(t, path, session)
	stage := &ChainStageManifest{Index: 2, Status: "running", Attempts: []ChainAttemptManifest{{ID: "a-1", Status: "running"}}}
	ok, err := reconcileRunningStage(stage, "chain-test")
	if err != nil || !ok {
		t.Fatalf("reconcile = %v, %v", ok, err)
	}
	if stage.SessionID != session.ID || stage.Attempts[0].Status != "completed" {
		t.Fatalf("stage = %#v", stage)
	}
}

func TestAppendPipelineHandoffOnlyChangesFirstContent(t *testing.T) {
	if got := appendPipelineHandoff("original", "\n\nINHERITED"); got != "original\n\nINHERITED" {
		t.Fatalf("got %v", got)
	}
}
