package evals

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSyncWithProgressReportsEachModelAndRepository(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"data":[{"id":"first","path":"/models/org/repo/model.gguf"},{"id":"second","path":"/models/org/repo/model-q8.gguf"}]}`))
	}))
	defer server.Close()
	hub := &fakeModelInfoClient{info: map[string]any{"model_index": []any{}}}
	var events []Progress
	registry, err := SyncWithProgress(context.Background(), server.URL, filepath.Join(t.TempDir(), "registry.json"), server.Client(), hub, time.Now, func(p Progress) { events = append(events, p) })
	if err != nil {
		t.Fatal(err)
	}
	if len(registry.Models) != 2 || len(events) != 6 {
		t.Fatalf("models=%d events=%+v", len(registry.Models), events)
	}
	if events[0].Stage != "model_start" || events[1].Stage != "repository" || events[2].Stage != "repository_complete" || events[3].Stage != "model_complete" || events[3].Processed != 1 || events[5].Stage != "model_complete" || events[5].Processed != 2 {
		t.Fatalf("unexpected sequence: %+v", events)
	}
}

type fakeModelInfoClient struct {
	info       map[string]any
	repository string
	properties []string
}

type mappedModelInfoClient map[string]map[string]any

func (m mappedModelInfoClient) ModelInfo(_ context.Context, repository string, _ []string) (map[string]any, error) {
	return m[repository], nil
}

type fakeStructuredModelInfoClient struct{ metadataCalls int }

func (f *fakeStructuredModelInfoClient) ModelInfo(context.Context, string, []string) (map[string]any, error) {
	return map[string]any{"model_index": []any{map[string]any{"name": "model", "results": []any{map[string]any{"dataset": map[string]any{"name": "legacy"}, "metrics": []any{map[string]any{"type": "accuracy", "value": 0.5}}}}}}}, nil
}

func (f *fakeStructuredModelInfoClient) EvaluationMetadata(context.Context, string, ...string) (map[string]any, error) {
	f.metadataCalls++
	return map[string]any{"eval_results": []any{map[string]any{"dataset": map[string]any{"id": "org/modern"}, "value": 0.8}}}, nil
}

func (f *fakeModelInfoClient) ModelInfo(_ context.Context, repository string, properties []string) (map[string]any, error) {
	f.repository = repository
	f.properties = properties
	return f.info, nil
}

func TestDiscoverReadsEvaluationsFromHFCLIModelInfo(t *testing.T) {
	client := &fakeModelInfoClient{info: map[string]any{
		"eval_results": []any{map[string]any{"dataset": map[string]any{"id": "org/benchmark"}, "value": 0.8}},
		"sha":          "revision-123",
		"card_data":    map[string]any{},
		"base_models":  map[string]any{"models": []any{map[string]any{"id": "org/parent"}}, "relation": "finetune"},
	}}
	refs, evaluations, edges, err := discover(context.Background(), client, "creator/model-GGUF", time.Now)
	if err != nil {
		t.Fatal(err)
	}
	if len(evaluations) != 1 {
		t.Fatalf("collected %d evaluations, want 1", len(evaluations))
	}
	if client.repository != "creator/model-GGUF" || len(client.properties) != 4 || client.properties[0] != "evalResults" || client.properties[1] != "cardData" || client.properties[2] != "baseModels" || client.properties[3] != "model-index" {
		t.Fatalf("ModelInfo called for %q with properties %#v", client.repository, client.properties)
	}
	if len(refs) != 1 || len(edges) != 1 || edges[0].Parent != "org/parent" || edges[0].Relationship != "finetune" {
		t.Fatalf("discovered refs/edges = %#v / %#v", refs, edges)
	}
	_, _, _, _, revision, err := discoverDetailed(context.Background(), client, "creator/model-GGUF", time.Now)
	if err != nil || revision != "revision-123" {
		t.Fatalf("revision = %q, err = %v", revision, err)
	}
}

func TestParsersAcceptHFCLISnakeCaseMetadata(t *testing.T) {
	raw := map[string]any{
		"eval_results": []any{map[string]any{"dataset": map[string]any{"id": "org/modern"}, "value": 0.8}},
		"card_data": map[string]any{
			"model-index": []any{map[string]any{"results": []any{map[string]any{
				"dataset": map[string]any{"name": "Legacy Benchmark"},
				"metrics": []any{map[string]any{"name": "accuracy", "value": 0.7}},
			}}}},
		},
		"base_models": map[string]any{"models": []any{map[string]any{"id": "org/parent"}}, "relation": "finetune"},
	}
	parsed := map[string]Evaluation{}
	parseModern(raw, "org/model", time.Now, parsed)
	parseLegacy(raw, "org/model", time.Now, parsed)
	edges := parseBaseModels(raw, "org/model")
	if len(parsed) != 2 {
		t.Fatalf("parsed %d evaluations, want modern and legacy results", len(parsed))
	}
	if len(edges) != 1 || edges[0].Parent != "org/parent" {
		t.Fatalf("parsed lineage = %#v, want org/parent", edges)
	}
}

func TestDiscoverFetchesStructuredFilesAlongsideLegacyResults(t *testing.T) {
	client := &fakeStructuredModelInfoClient{}
	_, evaluations, _, err := discover(context.Background(), client, "org/model", time.Now)
	if err != nil {
		t.Fatal(err)
	}
	if client.metadataCalls != 1 {
		t.Fatalf("structured metadata calls = %d, want 1", client.metadataCalls)
	}
	if len(evaluations) != 2 {
		t.Fatalf("evaluations = %d, want legacy plus modern YAML", len(evaluations))
	}
	seen := map[string]bool{}
	for _, evaluation := range evaluations {
		seen[evaluation.SourceType] = true
	}
	if !seen["legacy_model_index"] || !seen["modern_yaml"] {
		t.Fatalf("source types = %#v", seen)
	}
}

func TestFetchInventoryResolvesRuntimeModelPath(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" {
			t.Fatalf("path = %q, want /v1/models", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"data":[{"id":"alias","status":{"args":["--model","/opt/models/creator/model-GGUF/model-Q4_K_M.gguf"]}}]}`))
	}))
	defer server.Close()

	inventory, err := fetchInventory(context.Background(), server.Client(), server.URL)
	if err != nil {
		t.Fatal(err)
	}
	if len(inventory) != 1 || inventory[0].Path != "/opt/models/creator/model-GGUF/model-Q4_K_M.gguf" {
		t.Fatalf("inventory = %#v, want the authoritative --model path", inventory)
	}
}

func TestFindPathResolvesRuntimePreset(t *testing.T) {
	model := map[string]any{
		"status": map[string]any{"preset": "ctx-size = 8192\nmodel = \"/opt/models/creator/model-GGUF/model-Q4_K_M.gguf\"\n"},
	}
	if got := findPath(model); got != "/opt/models/creator/model-GGUF/model-Q4_K_M.gguf" {
		t.Fatalf("findPath() = %q, want preset model path", got)
	}
}

func TestResolveModelPathPOSIXWindowsAndShard(t *testing.T) {
	tests := []struct{ name, path, wantRepo, wantArtifact string }{
		{"posix", "/models/creator/model-GGUF/subdir/model-Q4_K_M-00001-of-00002.gguf", "creator/model-GGUF", "subdir/model-Q4_K_M-00001-of-00002.gguf"},
		{"windows", `C:\models\creator\model-GGUF\model-Q8_0.gguf`, "creator/model-GGUF", "model-Q8_0.gguf"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			repo, artifact, err := ResolveModelPath(test.path, []string{"models"})
			if err != nil || repo != test.wantRepo || artifact != test.wantArtifact {
				t.Fatalf("got %q %q %v", repo, artifact, err)
			}
		})
	}
	if _, _, err := ResolveModelPath("/tmp/creator/model/file.gguf", []string{"models"}); err == nil {
		t.Fatal("ambiguous path accepted")
	}
	if _, _, err := ResolveModelPath("/models/../creator/model/file.gguf", []string{"models"}); err == nil {
		t.Fatal("traversal accepted")
	}
}

func TestRegistryValidationAndEmptySerializationShape(t *testing.T) {
	now := time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)
	r := NewRegistry(now)
	if err := r.Validate(); err != nil {
		t.Fatal(err)
	}
	r.Models["model"] = Model{ModelID: "model", Active: true, BaseModels: []LineageEdge{}, Lineage: []LineageEdge{}, EvaluationRefs: []EvaluationRef{}, HistoricalRefs: []EvaluationRef{}, DiagnosticCodes: []string{}, EvaluationStatus: "unavailable", DiscoveryStatus: "complete"}
	if err := r.Validate(); err != nil {
		t.Fatal(err)
	}
	r.Models["model"] = Model{ModelID: "model", Active: true, BaseModels: []LineageEdge{}, Lineage: []LineageEdge{}, HistoricalRefs: []EvaluationRef{}, DiagnosticCodes: []string{}, EvaluationStatus: "unavailable", DiscoveryStatus: "complete", EvaluationRefs: []EvaluationRef{{EvaluationID: "missing", Attribution: "direct_repository"}}}
	if err := r.Validate(); err == nil {
		t.Fatal("missing evaluation reference accepted")
	}
}

func TestStableEvaluationIDIgnoresScore(t *testing.T) {
	a := Evaluation{SourceRepository: "owner/repo", SourceType: "legacy_model_index", SourceLocator: "results/0", DatasetID: "owner/task", MetricName: stringPtr("accuracy"), MetricValue: 1}
	b := a
	b.MetricValue = 2
	if StableEvaluationID(a) != StableEvaluationID(b) {
		t.Fatal("score became part of evaluation identity")
	}
}

func TestModernWrappedWireResults(t *testing.T) {
	raw := map[string]any{"evalResults": []any{
		map[string]any{"dataset": map[string]any{"id": "org/task", "task_id": "bare"}, "value": json.Number("0")},
		map[string]any{"filename": ".eval_results/run.yaml", "verified": false, "data": map[string]any{"dataset": map[string]any{"id": "org/task", "task_id": "hard", "revision": "abc"}, "value": json.Number("-1.52"), "notes": "test", "verification_token": "private"}},
		map[string]any{"error": "invalid dataset", "filename": ".eval_results/invalid.yaml"},
	}}
	out := map[string]Evaluation{}
	stats := parseModernSource(raw, "org/model", time.Now, out, "modern_api")
	if len(out) != 2 {
		t.Fatalf("got %d modern results, want 2", len(out))
	}
	if stats.raw != 3 || stats.accepted != 2 || stats.rejected != 1 {
		t.Fatalf("modern parse statistics = %+v", stats)
	}
	for _, e := range out {
		if e.SourceLocator == ".eval_results/run.yaml" {
			if e.MetricValue != json.Number("-1.52") || e.TaskID == nil || *e.TaskID != "hard" || e.Verified == nil || *e.Verified || e.DatasetRevision == nil || *e.DatasetRevision != "abc" {
				t.Fatalf("wrapped entry: %+v", e)
			}
			inner, _ := e.RawData["data"].(map[string]any)
			if _, ok := inner["verification_token"]; ok {
				t.Fatal("verification token retained")
			}
		}
	}
}

func TestCapturedQwenModernResult(t *testing.T) {
	// Public Hub response, Qwen/Qwen3-Coder-Next, expand[]=evalResults,
	// captured 2026-12-07. Only unrelated entries were omitted.
	const fixture = `{"evalResults":[{"filename":".eval_results/mmlu-pro.yaml","verified":false,"data":{"dataset":{"id":"TIGER-Lab/MMLU-Pro","task_id":"mmlu_pro"},"value":80.52,"source":{"url":"https://arxiv.org/abs/2603.00729","name":"Paper (Tables 4 and 8)"},"date":"2026-11-02T14:20:41.000Z"},"pullRequest":53}]}`
	var raw map[string]any
	decoder := json.NewDecoder(strings.NewReader(fixture))
	decoder.UseNumber()
	if err := decoder.Decode(&raw); err != nil {
		t.Fatal(err)
	}
	out := map[string]Evaluation{}
	parseModern(raw, "Qwen/Qwen3-Coder-Next", time.Now, out)
	if len(out) != 1 {
		t.Fatalf("decoded %d metrics, want 1", len(out))
	}
	for _, e := range out {
		if e.DatasetID != "TIGER-Lab/MMLU-Pro" || e.MetricValue != json.Number("80.52") || e.TaskID == nil || *e.TaskID != "mmlu_pro" || e.PullRequest == nil || *e.PullRequest != "53" || e.SourceLocator != ".eval_results/mmlu-pro.yaml" {
			t.Fatalf("incorrect public API result: dataset=%q value=%v task=%q pr=%q locator=%q", e.DatasetID, e.MetricValue, *e.TaskID, *e.PullRequest, e.SourceLocator)
		}
	}
}

func TestDiscoverMarksRejectedModernEntryPartial(t *testing.T) {
	hub := &fakeModelInfoClient{info: map[string]any{"evalResults": []any{
		map[string]any{"filename": ".eval_results/good.yaml", "data": map[string]any{"dataset": map[string]any{"id": "org/task"}, "value": json.Number("0")}},
		map[string]any{"filename": ".eval_results/bad.yaml", "error": "invalid score"},
	}}}
	_, evaluations, _, state, _, err := discoverDetailed(context.Background(), hub, "org/model", time.Now)
	if err != nil || state != "partial_invalid_entries" || len(evaluations) != 1 {
		t.Fatalf("state=%q evaluations=%d err=%v", state, len(evaluations), err)
	}
}

func TestSyncOptionsDryRunTargetAndNoOp(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"data":[{"id":"first","path":"/models/org/repo/model-Q4_K_M.gguf"},{"id":"second","path":"/models/org/repo/model-Q8_0.gguf"}]}`))
	}))
	defer server.Close()
	fixed := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)
	hub := &fakeModelInfoClient{info: map[string]any{"evalResults": []any{map[string]any{"filename": ".eval_results/one.yaml", "data": map[string]any{"dataset": map[string]any{"id": "org/benchmark"}, "value": json.Number("0.7")}}}}}
	path := filepath.Join(t.TempDir(), "registry.json")
	clock := func() time.Time { return fixed }
	if _, err := SyncWithOptions(context.Background(), server.URL, path, server.Client(), hub, clock, nil, SyncOptions{ModelID: "first", DryRun: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("dry run created registry: %v", err)
	}
	first, err := SyncWithOptions(context.Background(), server.URL, path, server.Client(), hub, clock, nil, SyncOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Models) != 2 || len(first.Evaluations) != 1 {
		t.Fatalf("first sync: models=%d evals=%d", len(first.Models), len(first.Evaluations))
	}
	before, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	bytesBefore, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := SyncWithOptions(context.Background(), server.URL, path, server.Client(), hub, clock, nil, SyncOptions{ModelID: "first"}); err != nil {
		t.Fatal(err)
	}
	if _, err := SyncWithOptions(context.Background(), server.URL, path, server.Client(), hub, clock, nil, SyncOptions{}); err != nil {
		t.Fatal(err)
	}
	after, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	bytesAfter, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(bytesBefore, bytesAfter) || !os.SameFile(before, after) {
		t.Fatal("identical replay rewrote the registry")
	}
	var stored Registry
	if err := json.Unmarshal(bytesAfter, &stored); err != nil {
		t.Fatal(err)
	}
	if !stored.Models["second"].Active {
		t.Fatal("targeted sync deactivated unselected model")
	}
}

func TestInheritedSelectionIsProvisionalWhenDirectSourceOmitted(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"data":[{"id":"local","path":"/models/org/local/model-Q4_K_M.gguf"}]}`))
	}))
	defer server.Close()
	hub := mappedModelInfoClient{
		"org/local": {"_eval_results_state": "omitted", "base_models": map[string]any{"relation": "quantized", "models": []any{"org/base"}}},
		"org/base":  {"evalResults": []any{map[string]any{"filename": ".eval_results/run.yaml", "data": map[string]any{"dataset": map[string]any{"id": "org/benchmark"}, "value": json.Number("0.8")}}}},
	}
	r, err := SyncWithOptions(context.Background(), server.URL, filepath.Join(t.TempDir(), "registry.json"), server.Client(), hub, time.Now, nil, SyncOptions{DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	m := r.Models["local"]
	if m.EvaluationStatus != "inherited" || m.DiscoveryStatus != "partial" || len(m.EvaluationRefs) != 1 || !m.EvaluationRefs[0].Provisional || m.EvaluationRefs[0].Attribution != "inherited_base" {
		t.Fatalf("inheritance with uncertain direct source: %+v", m)
	}
}

func TestAliasArtifactQuantizationMismatchIsDiagnostic(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"data":[{"id":"Ripple-65B-Preview-AD-Q4_K_M","path":"/models/org/repo/Ripple-65B-Preview-AD-Q5_K_M.gguf"}]}`))
	}))
	defer server.Close()
	hub := &fakeModelInfoClient{info: map[string]any{"evalResults": []any{}}}
	r, err := SyncWithOptions(context.Background(), server.URL, filepath.Join(t.TempDir(), "registry.json"), server.Client(), hub, time.Now, nil, SyncOptions{DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	m := r.Models["Ripple-65B-Preview-AD-Q4_K_M"]
	if m.Quantization == nil || *m.Quantization != "Q5_K_M" || !containsString(m.DiagnosticCodes, "alias_artifact_quantization_mismatch") {
		t.Fatalf("artifact mismatch was not reported: %+v", m)
	}
}

func TestLegacyEvaluationFirstDiscoveredIsRetainedAcrossSync(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"data":[{"id":"legacy","path":"/models/org/repo/model-Q4_K_M.gguf"}]}`))
	}))
	defer server.Close()
	hub := &fakeModelInfoClient{info: map[string]any{"model_index": []any{map[string]any{"name": "Kev-4B", "results": []any{map[string]any{"dataset": map[string]any{"name": "transfer-v4", "type": "mixed"}, "task": map[string]any{"type": "text-classification", "name": "typed decisions"}, "metrics": []any{map[string]any{"type": "accuracy", "value": json.Number("0.838")}}}}}}}}
	path := filepath.Join(t.TempDir(), "registry.json")
	clock := func() time.Time { return time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC) }
	first, err := SyncWithOptions(context.Background(), server.URL, path, server.Client(), hub, clock, nil, SyncOptions{})
	if err != nil {
		t.Fatal(err)
	}
	id := first.Models["legacy"].EvaluationRefs[0].EvaluationID
	initial := first.Evaluations[id].FirstDiscovered
	initialUpdated := first.Evaluations[id].LastUpdated
	if _, err := SyncWithOptions(context.Background(), server.URL, path, server.Client(), hub, func() time.Time { return clock().Add(time.Hour) }, nil, SyncOptions{}); err != nil {
		t.Fatal(err)
	}
	second, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if !second.Evaluations[id].FirstDiscovered.Equal(initial) || !second.Evaluations[id].LastUpdated.Equal(initialUpdated) {
		t.Fatalf("legacy lifecycle changed: first %s -> %s, last %s -> %s", initial, second.Evaluations[id].FirstDiscovered, initialUpdated, second.Evaluations[id].LastUpdated)
	}
}
