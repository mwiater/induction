package evals

import (
	"encoding/json"
	"testing"
)

func boundedEvaluation(value any, direction string, min, max float64) Evaluation {
	task, unit := "task", "ratio"
	return Evaluation{DatasetID: "benchmark", TaskID: &task, MetricUnit: &unit, MetricDirection: &direction, MetricValue: value, MetricMin: &min, MetricMax: &max, ProtocolSignature: ptr("fixed-v1")}
}

func TestWeightedUtilityPreservesDirectionAndConfidence(t *testing.T) {
	weights := DefaultEvidenceWeights()
	direct := EvaluationRef{Attribution: "direct_repository"}
	accuracy := boundedEvaluation(json.Number("0.838"), "higher_is_better", 0, 1)
	if got, ok, reason := WeightedUtility(accuracy, EvaluationRef{Attribution: "inherited_base"}, weights); !ok || got != .419 || reason != "" {
		t.Fatalf("accuracy utility = %v %v %q", got, ok, reason)
	}
	brier := boundedEvaluation(json.Number("0.224"), "lower_is_better", 0, 1)
	if got, ok, reason := WeightedUtility(brier, EvaluationRef{Attribution: "inherited_base"}, weights); !ok || got != .388 || reason != "" {
		t.Fatalf("Brier utility = %v %v %q", got, ok, reason)
	}
	if got, ok, reason := WeightedUtility(accuracy, EvaluationRef{Attribution: direct.Attribution, Provisional: true}, weights); ok || got != 0 || reason != "provisional_selection" {
		t.Fatalf("provisional utility = %v %v %q", got, ok, reason)
	}
	outOfRange := boundedEvaluation(json.Number("101"), "higher_is_better", 0, 100)
	if _, ok, reason := WeightedUtility(outOfRange, direct, map[string]float64{"direct_repository": .8}); ok || reason != "out_of_range" {
		t.Fatalf("out-of-range utility accepted: %v %q", ok, reason)
	}
	zero := boundedEvaluation(json.Number("0"), "higher_is_better", 0, 1)
	if got, ok, _ := WeightedUtility(zero, EvaluationRef{Attribution: "exact_artifact"}, weights); !ok || got != 0 {
		t.Fatalf("valid zero score lost: %v %v", got, ok)
	}
	negative := boundedEvaluation(json.Number("-9.2"), "higher_is_better", 0, 100)
	if _, ok, _ := WeightedUtility(negative, direct, map[string]float64{"direct_repository": .8}); ok {
		t.Fatal("negative out-of-range score ranked")
	}
}

func TestComparisonSignatureSeparatesProtocolVariants(t *testing.T) {
	first := boundedEvaluation(80.9, "higher_is_better", 0, 100)
	second := first
	second.ProtocolSignature = ptr("gpqa:reasoning=medium;tools=present")
	first.ProtocolSignature = ptr("gpqa:reasoning=high;tools=present")
	a, comparableA := ComparisonSignature(first)
	b, comparableB := ComparisonSignature(second)
	if a == b || !comparableA || !comparableB {
		t.Fatalf("protocols were merged: %q %q %v %v", a, b, comparableA, comparableB)
	}
	unknown := second
	unknown.ProtocolSignature = nil
	if _, comparable := ComparisonSignature(unknown); comparable {
		t.Fatal("unknown protocol considered comparable")
	}
}
