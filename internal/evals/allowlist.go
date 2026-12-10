package evals

import (
	"fmt"
	"sort"
	"strings"
)

// SupportedBenchmarkFamilies is the stable user-facing vocabulary accepted by
// induction.yaml's evalsToInclude setting.
var SupportedBenchmarkFamilies = []string{
	"swe-bench",
	"gpqa",
	"mmlu-pro",
	"hle",
	"terminal-bench",
	"extractbench",
	"ifbench",
	"kev",
	"typed-decisions",
}

// ResolveBenchmarkFamilies validates and canonicalizes configured family names.
// Matching is case-insensitive and accepts underscores in place of hyphens,
// while the returned keys always use the documented canonical spelling.
func ResolveBenchmarkFamilies(values []string) (map[string]struct{}, error) {
	if len(values) == 0 {
		return nil, nil
	}
	known := map[string]struct{}{}
	for _, family := range SupportedBenchmarkFamilies {
		known[family] = struct{}{}
	}
	resolved := map[string]struct{}{}
	for _, value := range values {
		family := normalizeBenchmarkFamily(value)
		if family == "" {
			return nil, fmt.Errorf("evalsToInclude contains an empty benchmark family")
		}
		if _, ok := known[family]; !ok {
			return nil, fmt.Errorf("unsupported evalsToInclude family %q; supported families: %s", value, strings.Join(SupportedBenchmarkFamilies, ", "))
		}
		resolved[family] = struct{}{}
	}
	return resolved, nil
}

// CanonicalBenchmarkFamily resolves an evaluation's exact source identity to
// the stable family vocabulary. Unknown datasets intentionally remain empty;
// they are not guessed from score magnitude or generic task text.
func CanonicalBenchmarkFamily(e Evaluation) string {
	dataset := strings.ToLower(strings.TrimSpace(e.DatasetID))
	source := strings.ToLower(strings.TrimSpace(e.SourceRepository))
	switch {
	case dataset == "swe-bench/swe-bench_verified", dataset == "scaleai/swe-bench_pro", dataset == "swe-bench/swe-bench_multilingual":
		return "swe-bench"
	case dataset == "idavidrein/gpqa":
		return "gpqa"
	case dataset == "tiger-lab/mmlu-pro":
		return "mmlu-pro"
	case dataset == "cais/hle":
		return "hle"
	case strings.Contains(dataset, "terminal-bench"):
		return "terminal-bench"
	case dataset == "llamaindex/extractbench":
		return "extractbench"
	case dataset == "allenai/ifbench_test":
		return "ifbench"
	case source == "jaredpalmer/kev-4b" || source == "jaredpalmer/kev-9b":
		return "kev"
	case dataset == "localllama/typed-decisions" || strings.Contains(dataset, "typed-decisions"):
		return "typed-decisions"
	default:
		return ""
	}
}

func normalizeBenchmarkFamily(value string) string {
	return strings.ToLower(strings.ReplaceAll(strings.TrimSpace(value), "_", "-"))
}

func familyAllowed(family string, allowed map[string]struct{}) bool {
	if allowed == nil {
		return true
	}
	_, ok := allowed[family]
	return ok
}

func filterEvaluationMap(evaluations map[string]Evaluation, allowed map[string]struct{}) map[string]Evaluation {
	if allowed == nil {
		return evaluations
	}
	filtered := make(map[string]Evaluation)
	for id, evaluation := range evaluations {
		evaluation.BenchmarkFamily = CanonicalBenchmarkFamily(evaluation)
		if familyAllowed(evaluation.BenchmarkFamily, allowed) {
			evaluation.ContentHash = contentHash(evaluation)
			filtered[id] = evaluation
		}
	}
	return filtered
}

// SortedBenchmarkFamilies returns a deterministic display order for resolved
// family names.
func SortedBenchmarkFamilies(values map[string]struct{}) []string {
	result := make([]string, 0, len(values))
	for value := range values {
		result = append(result, value)
	}
	sort.Strings(result)
	return result
}

func pruneExcludedEvaluations(registry *Registry) {
	used := map[string]struct{}{}
	for modelID, model := range registry.Models {
		model.EvaluationRefs = filterRefsToRegistry(model.EvaluationRefs, registry.Evaluations, used)
		model.HistoricalRefs = filterRefsToRegistry(model.HistoricalRefs, registry.Evaluations, used)
		registry.Models[modelID] = model
	}
	for repositoryID, repository := range registry.Repositories {
		ids := repository.EvaluationIDs[:0]
		for _, id := range repository.EvaluationIDs {
			if _, ok := used[id]; ok {
				ids = append(ids, id)
			}
		}
		repository.EvaluationIDs = ids
		registry.Repositories[repositoryID] = repository
	}
	for id := range registry.Evaluations {
		if _, ok := used[id]; !ok {
			delete(registry.Evaluations, id)
		}
	}
}

func filterRefsToRegistry(refs []EvaluationRef, evaluations map[string]Evaluation, used map[string]struct{}) []EvaluationRef {
	filtered := refs[:0]
	for _, ref := range refs {
		if _, ok := evaluations[ref.EvaluationID]; !ok {
			continue
		}
		filtered = append(filtered, ref)
		used[ref.EvaluationID] = struct{}{}
	}
	return filtered
}
