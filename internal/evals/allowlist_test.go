package evals

import (
	"context"
	"encoding/json"
	"testing"
	"time"
)

func TestResolveBenchmarkFamilies(t *testing.T) {
	allowed, err := ResolveBenchmarkFamilies([]string{"SWE-bench", "mmlu_pro", "kev", "kev"})
	if err != nil {
		t.Fatal(err)
	}
	if len(allowed) != 3 {
		t.Fatalf("unexpected resolved allowlist: %#v", allowed)
	}
	if _, err := ResolveBenchmarkFamilies([]string{"not-a-benchmark"}); err == nil {
		t.Fatal("unknown benchmark family was accepted")
	}
}

func TestCanonicalBenchmarkFamilyUsesExactSources(t *testing.T) {
	cases := []struct {
		name   string
		e      Evaluation
		family string
	}{
		{name: "gpqa", e: Evaluation{DatasetID: "Idavidrein/gpqa"}, family: "gpqa"},
		{name: "mmlu pro", e: Evaluation{DatasetID: "TIGER-Lab/MMLU-Pro"}, family: "mmlu-pro"},
		{name: "terminal", e: Evaluation{DatasetID: "harborframework/terminal-bench-2.1"}, family: "terminal-bench"},
		{name: "kev", e: Evaluation{DatasetID: "legacy:2a06f7c26e936271", SourceRepository: "jaredpalmer/kev-4b"}, family: "kev"},
		{name: "unknown", e: Evaluation{DatasetID: "org/mixed", TaskID: stringPtr("mixed")}, family: ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := CanonicalBenchmarkFamily(tc.e); got != tc.family {
				t.Fatalf("family=%q, want %q", got, tc.family)
			}
		})
	}
}

func TestDiscoveryAppliesBenchmarkAllowlist(t *testing.T) {
	hub := &fakeModelInfoClient{info: map[string]any{"evalResults": []any{
		map[string]any{"filename": "gpqa.yaml", "data": map[string]any{"dataset": map[string]any{"id": "Idavidrein/gpqa", "task_id": "diamond"}, "value": json.Number("0.7")}},
		map[string]any{"filename": "other.yaml", "data": map[string]any{"dataset": map[string]any{"id": "org/other", "task_id": "other"}, "value": json.Number("0.8")}},
	}}}
	allowed, err := ResolveBenchmarkFamilies([]string{"gpqa"})
	if err != nil {
		t.Fatal(err)
	}
	refs, evaluations, _, _, _, err := discoverDetailed(context.Background(), hub, "org/model", func() time.Time { return time.Unix(1, 0) }, allowed)
	if err != nil {
		t.Fatal(err)
	}
	if len(refs) != 1 || len(evaluations) != 1 {
		t.Fatalf("filtered discovery refs=%d evaluations=%d", len(refs), len(evaluations))
	}
	for _, evaluation := range evaluations {
		if evaluation.BenchmarkFamily != "gpqa" {
			t.Fatalf("unexpected retained family %q", evaluation.BenchmarkFamily)
		}
	}
}

func TestPruneExcludedEvaluations(t *testing.T) {
	r := NewRegistry(time.Unix(1, 0))
	keep := Evaluation{EvaluationID: "keep", Status: "active", EvaluationConfig: map[string]any{}, RawData: map[string]any{}}
	drop := Evaluation{EvaluationID: "drop", Status: "active", EvaluationConfig: map[string]any{}, RawData: map[string]any{}}
	r.Evaluations["keep"], r.Evaluations["drop"] = keep, drop
	r.Models["model"] = Model{ModelID: "model", BaseModels: []LineageEdge{}, Lineage: []LineageEdge{}, EvaluationRefs: []EvaluationRef{{EvaluationID: "keep", Attribution: "direct_repository"}}, HistoricalRefs: []EvaluationRef{}, DiagnosticCodes: []string{}, EvaluationStatus: "direct", DiscoveryStatus: "complete"}
	pruneExcludedEvaluations(r)
	if _, ok := r.Evaluations["drop"]; ok {
		t.Fatal("excluded evaluation was not pruned")
	}
	if _, ok := r.Evaluations["keep"]; !ok {
		t.Fatal("referenced evaluation was pruned")
	}
}
