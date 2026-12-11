package evals

import (
	"fmt"
	"regexp"
)

var hubPRNumber = regexp.MustCompile(`^[1-9][0-9]*$`)

func populateSubmissionURL(e *Evaluation) {
	if e == nil || e.SubmissionURL != nil {
		return
	}
	if e.PullRequest != nil && hubPRNumber.MatchString(*e.PullRequest) {
		url := repoURL(e.SourceRepository) + "/discussions/" + *e.PullRequest
		e.SubmissionURL = &url
		return
	}
	if e.SourceType == "legacy_model_index" {
		url := repoURL(e.SourceRepository)
		e.SubmissionURL = &url
	}
}

// populateSourceExtras retains source facts that normalization cannot express.
// The original response remains available in the protected v1 migration input.
func populateSourceExtras(e *Evaluation) {
	if e == nil || e.RawData == nil {
		return
	}
	extra := map[string]any{}
	if e.SourceType == "legacy_model_index" {
		legacyExtras(e, extra)
	} else {
		modernExtras(e, extra)
	}
	if len(extra) > 0 {
		e.SourceExtra = extra
	}
}

func modernExtras(e *Evaluation, extra map[string]any) {
	outer := e.RawData
	for key, value := range outer {
		if key != "data" && key != "filename" && key != "pullRequest" && key != "verified" {
			extra[key] = value
		}
	}
	data := mapField(outer, "data")
	if data == nil {
		data = outer
	}
	for key, value := range data {
		if key != "dataset" && key != "value" && key != "score" && key != "source" && key != "date" && key != "notes" && key != "comment" && key != "metric" {
			extra["data."+key] = value
		}
	}
	if dataset := mapField(data, "dataset"); dataset != nil {
		for key, value := range dataset {
			if key != "id" && key != "name" && key != "revision" && key != "task_id" {
				extra["dataset."+key] = value
			}
		}
	}
	if source := mapField(data, "source"); source != nil {
		if user := firstString(source, "user"); user != "" {
			e.Submitter = &user
		}
		for key, value := range source {
			if key != "user" && key != "name" && key != "url" {
				extra["source."+key] = value
			}
		}
	}
	if metric := mapField(data, "metric"); metric != nil {
		for key, value := range metric {
			if key != "name" && key != "type" && key != "id" && key != "value" {
				extra["metric."+key] = value
			}
		}
	}
}

func legacyExtras(e *Evaluation, extra map[string]any) {
	raw := e.RawData
	for key, value := range raw {
		if key != "dataset" && key != "task" && key != "metrics" && key != "source" {
			extra[key] = value
		}
	}
	if dataset := mapField(raw, "dataset"); dataset != nil {
		for key, value := range dataset {
			if key != "id" && key != "name" {
				extra["dataset."+key] = value
			}
		}
	}
	if task := mapField(raw, "task"); task != nil {
		for key, value := range task {
			if key == "name" && value != deref(e.TaskID) || key != "id" && key != "type" && key != "name" {
				extra["task."+key] = value
			}
		}
	}
	if source := mapField(raw, "source"); source != nil {
		for key, value := range source {
			if key != "url" && key != "name" && key != "user" {
				extra["source."+key] = value
			}
		}
	}
	if metrics, ok := raw["metrics"].([]any); ok {
		matched := false
		for _, item := range metrics {
			metric, ok := item.(map[string]any)
			if !ok || firstString(metric, "name", "type", "id") != deref(e.MetricName) || fmt.Sprint(metric["value"]) != fmt.Sprint(e.MetricValue) {
				continue
			}
			matched = true
			for key, value := range metric {
				if key != "name" && key != "type" && key != "id" && key != "value" && key != "score" && key != "unit" && key != "metric_unit" && key != "verified" {
					extra["metric."+key] = value
				}
			}
			break
		}
		if !matched {
			extra["unmatched_metrics"] = metrics
		}
	}
}

func deref(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func normalizeEvaluationOptional(e *Evaluation) {
	for _, value := range []**string{&e.SourceRevision, &e.SubmissionURL, &e.EvaluatedModel, &e.EvaluatedRepository, &e.DatasetName, &e.DatasetRevision, &e.TaskID, &e.DatasetConfig, &e.DatasetSplit, &e.MetricName, &e.MetricUnit, &e.MetricDirection, &e.Evaluator, &e.EvaluationDate, &e.Notes, &e.PullRequest, &e.Submitter, &e.MetricRuleID, &e.ProtocolSignature} {
		if *value != nil && **value == "" {
			*value = nil
		}
	}
}
