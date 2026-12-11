package evals

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCompactMigrationPreservesIDsValuesAndGroups(t *testing.T) {
	now := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)
	r := NewRegistry(now)
	r.SchemaVersion = 1
	raw := map[string]any{"evalResults": []any{
		map[string]any{"filename": ".eval_results/shared.yaml", "pullRequest": json.Number("7"), "verified": false, "data": map[string]any{"dataset": map[string]any{"id": "org/task-a"}, "value": json.Number("0"), "source": map[string]any{"user": "submitter", "name": "Paper", "url": "https://example.org/paper"}}},
		map[string]any{"filename": ".eval_results/shared.yaml", "pullRequest": json.Number("7"), "verified": false, "data": map[string]any{"dataset": map[string]any{"id": "org/task-b"}, "value": json.Number("-1")}},
	}}
	parsed := map[string]Evaluation{}
	parseModern(raw, "org/model", func() time.Time { return now }, parsed)
	if len(parsed) != 2 {
		t.Fatalf("parsed %d entries", len(parsed))
	}
	r.Evaluations = parsed
	ids := []string{}
	for id, e := range parsed {
		ids = append(ids, id)
		e.SourceExtra = nil
		e.Submitter = nil
		r.Evaluations[id] = e
	}
	r.Repositories["org/model"] = Repository{RepositoryID: "org/model", ModelCardURL: repoURL("org/model"), BaseModels: []LineageEdge{}, SourceStates: map[string]string{"modern_api": "complete"}, EvaluationIDs: ids, FirstDiscovered: now, LastUpdated: now}
	refs := []EvaluationRef{}
	for _, id := range ids {
		refs = append(refs, EvaluationRef{EvaluationID: id, Attribution: "inherited_base", ExactModel: ptr(false), IsBaseModel: ptr(true), EvaluatedRepository: ptr("org/model"), LineageDepth: ptr(1), LineagePaths: [][]string{{"org/local", "org/model"}}, Evidence: map[string]any{"kind": "declared_parent"}})
	}
	r.Models["alias"] = Model{ModelID: "alias", Active: true, RepositoryID: ptr("org/local"), BaseModels: []LineageEdge{}, Lineage: []LineageEdge{}, EvaluationRefs: refs, HistoricalRefs: []EvaluationRef{}, DiagnosticCodes: []string{}, EvaluationStatus: "inherited", DiscoveryStatus: "complete", FirstDiscovered: now, LastUpdated: now}
	v1, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	migrated, err := decodeRegistry(v1)
	if err != nil {
		t.Fatal(err)
	}
	if migrated.SchemaVersion != 2 || !migrated.MigratedFromV1 {
		t.Fatal("v1 migration marker missing")
	}
	if !migrated.Models["alias"].FirstDiscovered.Equal(now) || !migrated.Evaluations[ids[0]].FirstDiscovered.Equal(now) {
		t.Fatal("v1 first_discovered timestamps were not preserved")
	}
	v2, err := encodeRegistryV2(migrated)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(v2, []byte(`"raw_data"`)) || bytes.Contains(v2, []byte(`"evaluation_refs"`)) || !bytes.Contains(v2, []byte(`"submitter"`)) {
		t.Fatal("compact record retained raw duplication or lost submitter")
	}
	var compact map[string]any
	if err := json.Unmarshal(v2, &compact); err != nil {
		t.Fatal(err)
	}
	groups := compact["models"].(map[string]any)["alias"].(map[string]any)["evaluation_groups"].([]any)
	if len(groups) != 1 || len(groups[0].(map[string]any)["evaluation_ids"].([]any)) != 2 {
		t.Fatalf("groups = %#v", groups)
	}
	reloaded, err := decodeRegistry(v2)
	if err != nil {
		t.Fatal(err)
	}
	if len(reloaded.Models["alias"].EvaluationRefs) != 2 || len(reloaded.Evaluations) != 2 {
		t.Fatal("compact round trip lost links or evaluations")
	}
	for id, original := range parsed {
		got := reloaded.Evaluations[id]
		if got.EvaluationID != id || got.DatasetID != original.DatasetID || got.MetricValue != original.MetricValue || got.Verified == nil || *got.Verified || got.PullRequest == nil || *got.PullRequest != "7" {
			t.Fatalf("evaluation %s changed: %+v", id, got)
		}
	}
}

func TestOfflineMigrationNoOpAndUnknownVersion(t *testing.T) {
	path := filepath.Join(t.TempDir(), "registry.json")
	if err := os.WriteFile(path, []byte(`{"schema_version":99}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("future schema accepted")
	}
	before, _ := os.ReadFile(path)
	if _, err := Migrate(t.Context(), path, time.Now); err == nil {
		t.Fatal("future schema migrated")
	}
	after, _ := os.ReadFile(path)
	if !bytes.Equal(before, after) {
		t.Fatal("failed migration changed input")
	}
}

func TestReferenceSchemaMatchesCompactVersion(t *testing.T) {
	contents, err := os.ReadFile(filepath.Join("..", "..", ".schemas", "model_evals.json"))
	if err != nil {
		t.Fatal(err)
	}
	var schema map[string]any
	if err := json.Unmarshal(contents, &schema); err != nil {
		t.Fatal(err)
	}
	properties := schema["properties"].(map[string]any)
	if properties["schema_version"].(map[string]any)["const"].(float64) != SchemaVersion {
		t.Fatalf("reference schema version does not match %d", SchemaVersion)
	}
	definitions := schema["$defs"].(map[string]any)
	group := definitions["group"].(map[string]any)
	if group["properties"].(map[string]any)["evaluation_ids"] == nil {
		t.Fatal("reference schema omitted grouped evaluation IDs")
	}
}

func TestLegacySourceExtrasKeepDistinctTaskName(t *testing.T) {
	e := Evaluation{SourceType: "legacy_model_index", TaskID: ptr("text-classification"), MetricName: ptr("accuracy"), MetricValue: json.Number("0.838"), RawData: map[string]any{
		"dataset": map[string]any{"name": "transfer-v4", "type": "mixed"},
		"task":    map[string]any{"type": "text-classification", "name": "typed decisions", "read once)": nil},
		"metrics": []any{map[string]any{"type": "accuracy", "value": json.Number("0.838")}},
	}}
	populateSourceExtras(&e)
	if e.SourceExtra["task.name"] != "typed decisions" || e.SourceExtra["dataset.type"] != "mixed" {
		t.Fatalf("legacy evidence dropped: %#v", e.SourceExtra)
	}
	if _, present := e.SourceExtra["task.read once)"]; !present {
		t.Fatal("unknown null-valued source extension dropped")
	}
}
