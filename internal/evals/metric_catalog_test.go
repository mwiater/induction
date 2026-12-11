package evals

import "testing"

func TestMetricCatalogExactRulesAndUnknowns(t *testing.T) {
	if err := ValidateMetricCatalog(); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name, dataset, task, metric, unit, direction string
		bounded                                      bool
	}{
		{"kev accuracy", "legacy:2a06f7c26e936271", "text-classification", "accuracy", "ratio", "higher_is_better", true},
		{"kev Brier", "legacy:2a06f7c26e936271", "text-classification", "brier_score", "unitless", "lower_is_better", false},
		{"SWE Verified", "SWE-bench/SWE-bench_Verified", "swe_bench_%_resolved", "", "percent", "higher_is_better", true},
		{"MMLU Pro", "TIGER-Lab/MMLU-Pro", "mmlu_pro", "", "percent", "higher_is_better", true},
		{"unknown", "other/benchmark", "mmlu_pro", "", "", "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := Evaluation{DatasetID: tc.dataset, TaskID: &tc.task}
			if tc.metric != "" {
				e.MetricName = &tc.metric
			}
			enrichEvaluation(&e)
			if deref(e.MetricUnit) != tc.unit || deref(e.MetricDirection) != tc.direction || (e.MetricMin != nil && e.MetricMax != nil) != tc.bounded {
				t.Fatalf("enriched metric: %+v", e)
			}
		})
	}
}

func TestMetricCatalogConflictDisablesRule(t *testing.T) {
	task, wrong := "mmlu_pro", "ratio"
	e := Evaluation{DatasetID: "TIGER-Lab/MMLU-Pro", TaskID: &task, MetricUnit: &wrong}
	enrichEvaluation(&e)
	if e.MetadataIssue != "catalog_conflict" || e.MetricRuleID != nil || *e.MetricUnit != "ratio" {
		t.Fatalf("conflicting upstream metadata overwritten: %+v", e)
	}
}
