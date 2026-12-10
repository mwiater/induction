package evals

import (
	"encoding/json"
	"math"
)

// DefaultEvidenceWeights returns the dashboard's adjustable confidence heuristics.
func DefaultEvidenceWeights() map[string]float64 {
	return map[string]float64{"exact_artifact": 1, "direct_repository": 0.8, "inherited_base": 0.5}
}

// ComparisonSignature separates benchmark, metric and protocol identities.
// A false comparable result means the signature is useful for raw browsing
// only; unknown protocols never form an automatic cross-model leaderboard.
func ComparisonSignature(e Evaluation) (signature string, comparable bool) {
	parts := []string{e.DatasetID, deref(e.DatasetRevision), deref(e.TaskID), deref(e.DatasetConfig), deref(e.DatasetSplit), deref(e.MetricName), deref(e.MetricUnit), deref(e.ProtocolSignature)}
	if e.ProtocolSignature == nil {
		parts = append(parts, deref(e.Notes), e.SourceRepository, e.SourceLocator, deref(e.PullRequest))
	}
	encoded, _ := json.Marshal(parts)
	return string(encoded), e.ProtocolSignature != nil && e.MetricDirection != nil && e.MetricUnit != nil && e.MetadataIssue == ""
}

// WeightedUtility normalizes a documented bounded score before applying
// attribution confidence. It never changes the source metric value.
func WeightedUtility(e Evaluation, ref EvaluationRef, weights map[string]float64) (float64, bool, string) {
	if ref.Provisional {
		return 0, false, "provisional_selection"
	}
	if _, comparable := ComparisonSignature(e); !comparable {
		return 0, false, "unknown_protocol_or_metric"
	}
	if e.MetricMin == nil || e.MetricMax == nil || *e.MetricMax <= *e.MetricMin {
		return 0, false, "unknown_bounds"
	}
	weight, ok := weights[ref.Attribution]
	if !ok || weight < 0 || weight > 1 {
		return 0, false, "unknown_attribution_weight"
	}
	var value float64
	switch raw := e.MetricValue.(type) {
	case json.Number:
		var err error
		value, err = raw.Float64()
		if err != nil {
			return 0, false, "non_numeric_score"
		}
	case float64:
		value = raw
	case int:
		value = float64(raw)
	default:
		return 0, false, "non_numeric_score"
	}
	if math.IsNaN(value) || math.IsInf(value, 0) || value < *e.MetricMin || value > *e.MetricMax {
		return 0, false, "out_of_range"
	}
	var utility float64
	switch deref(e.MetricDirection) {
	case "higher_is_better":
		utility = (value - *e.MetricMin) / (*e.MetricMax - *e.MetricMin)
	case "lower_is_better":
		utility = (*e.MetricMax - value) / (*e.MetricMax - *e.MetricMin)
	default:
		return 0, false, "unknown_direction"
	}
	depth := 0
	if ref.LineageDepth != nil {
		depth = *ref.LineageDepth
	}
	for i := 1; i < depth; i++ {
		weight *= 0.8
	}
	if math.IsNaN(utility*weight) || math.IsInf(utility*weight, 0) {
		return 0, false, "invalid_utility"
	}
	return utility * weight, true, ""
}
