package evals

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
)

// decodeRegistry reads both the original snapshot and the compact v2 contract.
func decodeRegistry(data []byte) (*Registry, error) {
	var header struct {
		SchemaVersion int `json:"schema_version"`
	}
	if err := json.Unmarshal(data, &header); err != nil {
		return nil, err
	}
	if header.SchemaVersion != 1 && header.SchemaVersion != SchemaVersion {
		return nil, fmt.Errorf("unsupported model evaluation schema version %d; expected 1 or %d", header.SchemaVersion, SchemaVersion)
	}
	if header.SchemaVersion == 1 {
		var r Registry
		if err := json.Unmarshal(data, &r); err != nil {
			return nil, err
		}
		if err := r.Validate(); err != nil {
			return nil, err
		}
		for id, evaluation := range r.Evaluations {
			populateSourceExtras(&evaluation)
			populateSubmissionURL(&evaluation)
			resetCatalogDerived(&evaluation)
			enrichEvaluation(&evaluation)
			normalizeEvaluationOptional(&evaluation)
			evaluation.BenchmarkFamily = CanonicalBenchmarkFamily(evaluation)
			evaluation.ContentHash = contentHash(evaluation)
			r.Evaluations[id] = evaluation
		}
		r.Metadata.CatalogVersion = MetricCatalogVersion
		r.SchemaVersion = SchemaVersion
		r.MigratedFromV1 = true
		return &r, nil
	}
	var disk map[string]any
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if err := decoder.Decode(&disk); err != nil {
		return nil, err
	}
	models := mapField(disk, "models")
	for id, value := range models {
		model, ok := value.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("invalid compact model %q", id)
		}
		model["model_id"] = id
		model["model_card_url"] = repoURL(stringValue(model["repository_id"]))
		model["evaluation_refs"] = expandGroups(model["evaluation_groups"])
		delete(model, "evaluation_groups")
		for _, key := range []string{"base_models", "lineage", "historical_refs", "diagnostic_codes"} {
			if _, ok := model[key]; !ok {
				model[key] = []any{}
			}
		}
	}
	repositories := mapField(disk, "repositories")
	for id, value := range repositories {
		repository, ok := value.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("invalid compact repository %q", id)
		}
		repository["repository_id"] = id
		repository["model_card_url"] = repoURL(id)
		repository["evaluation_ids"] = []any{}
		if _, ok := repository["base_models"]; !ok {
			repository["base_models"] = []any{}
		}
		for _, edgeValue := range repository["base_models"].([]any) {
			if edge, ok := edgeValue.(map[string]any); ok {
				edge["child"] = id
			}
		}
	}
	evaluations := mapField(disk, "evaluations")
	for id, value := range evaluations {
		evaluation, ok := value.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("invalid compact evaluation %q", id)
		}
		evaluation["evaluation_id"] = id
		evaluation["raw_data"] = map[string]any{}
		if _, ok := evaluation["evaluation_config"]; !ok {
			evaluation["evaluation_config"] = map[string]any{}
		}
		if _, ok := evaluation["dataset_name"]; !ok {
			evaluation["dataset_name"] = evaluation["dataset_id"]
		}
		if _, ok := evaluation["source_url"]; !ok {
			evaluation["source_url"] = repoURL(stringValue(evaluation["source_repository"]))
		}
		if repository, ok := repositories[stringValue(evaluation["source_repository"])].(map[string]any); ok {
			repository["evaluation_ids"] = append(repository["evaluation_ids"].([]any), id)
		}
	}
	for _, value := range repositories {
		repository := value.(map[string]any)
		ids := repository["evaluation_ids"].([]any)
		sort.Slice(ids, func(i, j int) bool { return ids[i].(string) < ids[j].(string) })
	}
	encoded, err := json.Marshal(disk)
	if err != nil {
		return nil, err
	}
	var r Registry
	decoder = json.NewDecoder(bytes.NewReader(encoded))
	decoder.UseNumber()
	if err := decoder.Decode(&r); err != nil {
		return nil, err
	}
	if err := r.Validate(); err != nil {
		return nil, err
	}
	for id, evaluation := range r.Evaluations {
		beforeCatalog := catalogMetadata(evaluation)
		resetCatalogDerived(&evaluation)
		enrichEvaluation(&evaluation)
		normalizeEvaluationOptional(&evaluation)
		evaluation.BenchmarkFamily = CanonicalBenchmarkFamily(evaluation)
		evaluation.ContentHash = contentHash(evaluation)
		r.Evaluations[id] = evaluation
		if beforeCatalog != catalogMetadata(evaluation) {
			r.CatalogChanged = true
		}
	}
	if r.Metadata.CatalogVersion != MetricCatalogVersion {
		for id, evaluation := range r.Evaluations {
			populateSubmissionURL(&evaluation)
			resetCatalogDerived(&evaluation)
			enrichEvaluation(&evaluation)
			normalizeEvaluationOptional(&evaluation)
			evaluation.BenchmarkFamily = CanonicalBenchmarkFamily(evaluation)
			evaluation.ContentHash = contentHash(evaluation)
			r.Evaluations[id] = evaluation
		}
		r.Metadata.CatalogVersion = MetricCatalogVersion
		r.CatalogChanged = true
	}
	return &r, nil
}

func repoURL(repository string) string {
	if repository == "" {
		return ""
	}
	return "https://huggingface.co/" + repository
}

func expandGroups(value any) []any {
	result := []any{}
	groups, _ := value.([]any)
	for _, groupValue := range groups {
		group, ok := groupValue.(map[string]any)
		if !ok {
			continue
		}
		ids, _ := group["evaluation_ids"].([]any)
		for _, id := range ids {
			ref := map[string]any{}
			for key, value := range group {
				if key != "evaluation_ids" {
					ref[key] = value
				}
			}
			ref["evaluation_id"] = id
			switch ref["attribution"] {
			case "exact_artifact":
				ref["exact_model"], ref["is_base_model"] = true, false
			case "inherited_base":
				ref["exact_model"], ref["is_base_model"] = false, true
			case "direct_repository":
				ref["is_base_model"] = false
			}
			result = append(result, ref)
		}
	}
	return result
}

// encodeRegistryV2 writes compact groups while keeping stable map keys and scores.
func encodeRegistryV2(r *Registry) ([]byte, error) {
	if r == nil || r.SchemaVersion != SchemaVersion {
		return nil, errors.New("compact registry requires schema version 2")
	}
	encoded, err := json.Marshal(r)
	if err != nil {
		return nil, err
	}
	var disk map[string]any
	decoder := json.NewDecoder(bytes.NewReader(encoded))
	decoder.UseNumber()
	if err := decoder.Decode(&disk); err != nil {
		return nil, err
	}
	for _, value := range mapField(disk, "models") {
		model := value.(map[string]any)
		delete(model, "model_id")
		delete(model, "model_card_url")
		model["evaluation_groups"] = groupRefs(model["evaluation_refs"])
		delete(model, "evaluation_refs")
		for _, key := range []string{"base_models", "lineage", "historical_refs", "diagnostic_codes"} {
			if values, ok := model[key].([]any); ok && len(values) == 0 {
				delete(model, key)
			}
		}
		removeNulls(model)
	}
	for id, value := range mapField(disk, "repositories") {
		repository := value.(map[string]any)
		delete(repository, "repository_id")
		delete(repository, "model_card_url")
		delete(repository, "evaluation_ids")
		if edges, ok := repository["base_models"].([]any); ok {
			for _, edgeValue := range edges {
				if edge, ok := edgeValue.(map[string]any); ok && edge["child"] == id {
					delete(edge, "child")
				}
			}
			if len(edges) == 0 {
				delete(repository, "base_models")
			}
		}
		removeNulls(repository)
	}
	for _, value := range mapField(disk, "evaluations") {
		evaluation := value.(map[string]any)
		delete(evaluation, "evaluation_id")
		delete(evaluation, "raw_data")
		if evaluation["dataset_name"] == evaluation["dataset_id"] {
			delete(evaluation, "dataset_name")
		}
		if evaluation["source_url"] == repoURL(stringValue(evaluation["source_repository"])) {
			delete(evaluation, "source_url")
		}
		if config, ok := evaluation["evaluation_config"].(map[string]any); ok && len(config) == 0 {
			delete(evaluation, "evaluation_config")
		}
		for _, key := range []string{"source_revision", "evaluated_model", "evaluated_repository", "dataset_revision", "task_id", "dataset_config", "dataset_split", "metric_name", "metric_unit", "metric_direction", "evaluator", "evaluation_date", "notes", "pull_request", "submitter", "metric_rule_id", "protocol_signature"} {
			if evaluation[key] == "" {
				delete(evaluation, key)
			}
		}
		removeNulls(evaluation)
	}
	return json.MarshalIndent(disk, "", "  ")
}

// DashboardProjection exposes compact presentation fields without raw source
// payloads, local absolute paths, lifecycle hashes, or duplicate references.
func DashboardProjection(r *Registry) (json.RawMessage, error) {
	encoded, err := encodeRegistryV2(r)
	if err != nil {
		return nil, err
	}
	var disk map[string]any
	if err := json.Unmarshal(encoded, &disk); err != nil {
		return nil, err
	}
	metadata := mapField(disk, "metadata")
	disk["registry_last_updated"] = metadata["last_updated"]
	delete(disk, "metadata")
	for id, value := range mapField(disk, "models") {
		model := value.(map[string]any)
		model["model_id"] = id
		delete(model, "model_path")
		delete(model, "artifact_revision")
		delete(model, "artifact_digest")
		delete(model, "first_discovered")
		delete(model, "last_updated")
	}
	for _, value := range mapField(disk, "evaluations") {
		evaluation := value.(map[string]any)
		delete(evaluation, "content_hash")
		delete(evaluation, "first_discovered")
		delete(evaluation, "last_updated")
	}
	for _, value := range mapField(disk, "repositories") {
		repository := value.(map[string]any)
		delete(repository, "first_discovered")
		delete(repository, "last_updated")
	}
	return json.Marshal(disk)
}

func removeNulls(value map[string]any) {
	for key, field := range value {
		if field == nil {
			delete(value, key)
		}
	}
}

func groupRefs(value any) []any {
	refs, _ := value.([]any)
	byKey := map[string]map[string]any{}
	for _, refValue := range refs {
		ref, ok := refValue.(map[string]any)
		if !ok {
			continue
		}
		id := stringValue(ref["evaluation_id"])
		group := map[string]any{}
		for key, field := range ref {
			if key != "evaluation_id" && key != "exact_model" && key != "is_base_model" && field != nil {
				group[key] = field
			}
		}
		encoded, _ := json.Marshal(group)
		key := string(encoded)
		if _, ok := byKey[key]; !ok {
			group["evaluation_ids"] = []string{}
			byKey[key] = group
		}
		byKey[key]["evaluation_ids"] = append(byKey[key]["evaluation_ids"].([]string), id)
	}
	keys := make([]string, 0, len(byKey))
	for key := range byKey {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	result := make([]any, 0, len(keys))
	for _, key := range keys {
		group := byKey[key]
		ids := group["evaluation_ids"].([]string)
		sort.Strings(ids)
		group["evaluation_ids"] = ids
		result = append(result, group)
	}
	return result
}
