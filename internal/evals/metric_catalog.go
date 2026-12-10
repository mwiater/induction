package evals

import (
	"encoding/json"
	"fmt"
)

// MetricCatalogVersion changes only when documented benchmark rules change.
const MetricCatalogVersion = "2"

// MetricRule is an exact, evidence-backed interpretation of one source metric.
type MetricRule struct {
	ID, DatasetID, TaskID, Selector, Name, Unit, Direction string
	Min, Max                                               *float64
	EvidenceURL, Explanation, Protocol                     string
}

func metricRules() []MetricRule {
	percentMin, percentMax := 0.0, 100.0
	ratioMin, ratioMax := 0.0, 1.0
	rules := []MetricRule{
		{ID: "swe-verified-resolved-v1", DatasetID: "SWE-bench/SWE-bench_Verified", TaskID: "swe_bench_%_resolved", Name: "resolution rate", Unit: "percent", Direction: "higher_is_better", Min: &percentMin, Max: &percentMax, EvidenceURL: "https://github.com/SWE-bench/SWE-bench/blob/main/docs/faq.md", Explanation: "The official FAQ defines resolution rate as percentage of submitted instances resolved."},
		{ID: "mmlu-pro-accuracy-v1", DatasetID: "TIGER-Lab/MMLU-Pro", TaskID: "mmlu_pro", Name: "accuracy", Unit: "percent", Direction: "higher_is_better", Min: &percentMin, Max: &percentMax, EvidenceURL: "https://huggingface.co/datasets/TIGER-Lab/MMLU-Pro", Explanation: "The official benchmark leaderboard reports scores on a 0 to 100 scale."},
	}
	legacyDatasets := []string{"legacy:d4eae562ab088dc1", "legacy:2a06f7c26e936271", "legacy:17682e615ba86403", "legacy:a37d6b546d9fd47d", "legacy:84b72d1b69632e8a", "legacy:42ad39f5ee44e339"}
	for _, dataset := range legacyDatasets {
		rules = append(rules, MetricRule{ID: "kev-accuracy-" + dataset, DatasetID: dataset, TaskID: "text-classification", Selector: "accuracy", Name: "accuracy", Unit: "ratio", Direction: "higher_is_better", Min: &ratioMin, Max: &ratioMax, EvidenceURL: "https://huggingface.co/jaredpalmer/kev-4b", Explanation: "Kev model cards report accuracy as fractions on these named panels.", Protocol: "kev-card-reported-v1"})
		rules = append(rules, MetricRule{ID: "kev-brier-" + dataset, DatasetID: dataset, TaskID: "text-classification", Selector: "brier_score", Name: "brier_score", Unit: "unitless", Direction: "lower_is_better", EvidenceURL: "https://huggingface.co/jaredpalmer/kev-4b", Explanation: "Kev cards identify Brier as a calibration error; bounds are left unknown because scoring conventions vary.", Protocol: "kev-card-reported-v1"})
	}
	return rules
}

// ValidateMetricCatalog rejects duplicate or ambiguous exact selectors.
func ValidateMetricCatalog() error {
	ids := map[string]bool{}
	selectors := map[string]bool{}
	for _, rule := range metricRules() {
		if rule.ID == "" || rule.DatasetID == "" || rule.TaskID == "" || rule.EvidenceURL == "" {
			return fmt.Errorf("incomplete metric rule %q", rule.ID)
		}
		key := rule.DatasetID + "\x00" + rule.TaskID + "\x00" + rule.Selector
		if ids[rule.ID] || selectors[key] {
			return fmt.Errorf("duplicate or ambiguous metric rule %q", rule.ID)
		}
		ids[rule.ID], selectors[key] = true, true
	}
	return nil
}

func enrichEvaluation(e *Evaluation) {
	if e == nil {
		return
	}
	for _, rule := range metricRules() {
		if e.DatasetID != rule.DatasetID || deref(e.TaskID) != rule.TaskID || rule.Selector != "" && deref(e.MetricName) != rule.Selector {
			continue
		}
		conflict := false
		if nonemptyMismatch(e.MetricName, rule.Name) || nonemptyMismatch(e.MetricUnit, rule.Unit) || nonemptyMismatch(e.MetricDirection, rule.Direction) {
			conflict = true
		}
		if conflict {
			e.MetadataIssue = "catalog_conflict"
			return
		}
		if e.MetricName == nil {
			e.MetricName = ptr(rule.Name)
		}
		if e.MetricUnit == nil {
			e.MetricUnit = ptr(rule.Unit)
		}
		if e.MetricDirection == nil {
			e.MetricDirection = ptr(rule.Direction)
		}
		if e.MetricMin == nil {
			e.MetricMin = rule.Min
		}
		if e.MetricMax == nil {
			e.MetricMax = rule.Max
		}
		e.MetricRuleID = ptr(rule.ID)
		if rule.Protocol != "" {
			e.ProtocolSignature = ptr(rule.Protocol)
		}
		return
	}
}

func nonemptyMismatch(value *string, expected string) bool {
	return value != nil && *value != "" && *value != expected
}

func resetCatalogDerived(e *Evaluation) {
	if e == nil {
		return
	}
	if e.MetricRuleID != nil || e.MetadataIssue != "" {
		e.MetricUnit = nil
		e.MetricDirection = nil
		e.MetricMin = nil
		e.MetricMax = nil
		e.MetricRuleID = nil
		e.ProtocolSignature = nil
		e.MetadataIssue = ""
	}
}

func catalogMetadata(e Evaluation) string {
	type snapshot struct {
		Unit, Direction, RuleID, Protocol, Issue string
		Min, Max                              *float64
	}
	b, _ := json.Marshal(snapshot{
		Unit: deref(e.MetricUnit), Direction: deref(e.MetricDirection),
		RuleID: deref(e.MetricRuleID), Protocol: deref(e.ProtocolSignature),
		Issue: e.MetadataIssue, Min: e.MetricMin, Max: e.MetricMax,
	})
	return string(b)
}
