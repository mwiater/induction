// Package pipelinegen plans and compiles prompt decomposition pipelines.
package pipelinegen

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	induction "github.com/mwiater/induction"
	"gopkg.in/yaml.v3"
)

// DecompositionPlan is the planner's deliberately small intermediate representation.
// DecompositionPlan is an exported type in this package's public data model.
type DecompositionPlan struct {
	// Classification stores the value represented by this member.
	Classification string `json:"classification"`
	// DecompositionRecommended stores the value represented by this member.
	DecompositionRecommended bool `json:"decomposition_recommended"`
	// Reason stores the value represented by this member.
	Reason string `json:"reason"`
	// Objective stores the value represented by this member.
	Objective string `json:"objective"`
	// Constraints stores the value represented by this member.
	Constraints []string `json:"constraints"`
	// Deliverables stores the value represented by this member.
	Deliverables []string `json:"deliverables"`
	// Tasks stores the value represented by this member.
	Tasks []DecomposedTask `json:"tasks"`
}

// DecomposedTask is an exported type in this package's public data model.
type DecomposedTask struct {
	// Kind selects the generated step type. Empty and "generate" mean an
	// ordinary generative step; "decision" emits a bounded decision step.
	Kind string `json:"kind,omitempty"`
	// ID stores the value represented by this member.
	ID string `json:"id"`
	// Name stores the value represented by this member.
	Name string `json:"name"`
	// Objective stores the value represented by this member.
	Objective string `json:"objective"`
	// Inputs stores the value represented by this member.
	Inputs []string `json:"inputs"`
	// OutputRequirements stores the value represented by this member.
	OutputRequirements []string `json:"output_requirements"`
	// AcceptanceCriteria stores the value represented by this member.
	AcceptanceCriteria []string `json:"acceptance_criteria"`
	// Decision describes the bounded candidates when Kind is "decision".
	Decision *DecomposedDecision `json:"decision,omitempty"`
}

// DecomposedDecision describes a bounded decision selected by the planner.
type DecomposedDecision struct {
	// Candidates maps one-token candidate keys to semantic descriptions.
	Candidates map[string]string `json:"candidates"`
	// Instructions explains the decision to the decision-capable model.
	Instructions string `json:"instructions"`
}

// UnmarshalJSON accepts the canonical candidate map and the compact array
// form emitted by some models. Array candidates use the candidate key as
// their semantic description so the generated decision remains executable.
func (d *DecomposedDecision) UnmarshalJSON(data []byte) error {
	var raw struct {
		CandidateKeys []string        `json:"candidate_keys"`
		Candidates    json.RawMessage `json:"candidates"`
		Instructions  string          `json:"instructions"`
	}
	decoder := json.NewDecoder(strings.NewReader(string(data)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&raw); err != nil {
		return err
	}
	if len(raw.Candidates) == 0 && len(raw.CandidateKeys) == 0 {
		return fmt.Errorf("decision candidates are required")
	}
	var candidates map[string]string
	if len(raw.Candidates) > 0 {
		if err := json.Unmarshal(raw.Candidates, &candidates); err == nil {
			d.Candidates = candidates
			d.Instructions = raw.Instructions
			return nil
		}
	}
	if len(raw.CandidateKeys) > 0 {
		candidates = make(map[string]string, len(raw.CandidateKeys))
		for _, key := range raw.CandidateKeys {
			candidates[key] = key
		}
		d.Candidates = candidates
		d.Instructions = raw.Instructions
		return nil
	}
	if len(raw.Candidates) == 0 {
		return fmt.Errorf("decision candidates are required")
	}
	var described []struct {
		Key         string `json:"key"`
		Description string `json:"description"`
	}
	if err := json.Unmarshal(raw.Candidates, &described); err == nil && len(described) > 0 {
		candidates = make(map[string]string, len(described))
		for _, candidate := range described {
			candidates[candidate.Key] = candidate.Description
		}
		d.Candidates = candidates
		d.Instructions = raw.Instructions
		return nil
	}
	var keys []string
	if err := json.Unmarshal(raw.Candidates, &keys); err != nil {
		return fmt.Errorf("decision candidates must be an object or string array: %w", err)
	}
	candidates = make(map[string]string, len(keys))
	for _, key := range keys {
		candidates[key] = key
	}
	d.Candidates = candidates
	d.Instructions = raw.Instructions
	return nil
}

// Planner is the only dependency needed by the generator CLI, making planning testable.
// Planner is an exported type in this package's public data model.
type Planner interface {
	Plan(context.Context, string, string) (*DecompositionPlan, error)
}

// ParsePlanResponse decodes the planner's structured inference result.
func ParsePlanResponse(interaction *induction.Interaction) (*DecompositionPlan, error) {
	if interaction == nil {
		return nil, fmt.Errorf("planner returned no interaction")
	}
	for _, candidate := range []string{interaction.Content, interaction.ReasoningContent} {
		if strings.TrimSpace(candidate) == "" {
			continue
		}
		var plan DecompositionPlan
		dec := json.NewDecoder(strings.NewReader(candidate))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&plan); err == nil {
			return &plan, nil
		}
	}
	response := strings.TrimSpace(interaction.Response)
	if len(response) > 500 {
		response = response[:500] + "..."
	}
	if response == "" {
		return nil, fmt.Errorf("planner returned an empty structured response; the model may not support JSON-schema output")
	}
	return nil, fmt.Errorf("planner returned no valid structured response; server response: %s", response)
}

// Generate validates a plan and compiles it into an ordinary pipeline.
func Generate(ctx context.Context, planner Planner, model, prompt string, includeValidation bool) (*induction.Pipeline, *DecompositionPlan, error) {
	if planner == nil {
		return nil, nil, fmt.Errorf("planner is required")
	}
	plan, err := planner.Plan(ctx, model, prompt)
	if err != nil {
		return nil, nil, err
	}
	if err := ValidatePlan(plan); err != nil {
		return nil, nil, err
	}
	if !plan.DecompositionRecommended {
		return nil, plan, nil
	}
	p, err := Compile(plan, model, prompt, includeValidation)
	if err != nil {
		return nil, plan, err
	}
	return p, plan, nil
}

// WritePipeline validates and atomically writes a generated pipeline as YAML.
func WritePipeline(path string, pipeline *induction.Pipeline, force bool) error {
	if pipeline == nil {
		return fmt.Errorf("pipeline is nil")
	}
	path = strings.TrimSpace(path)
	if path == "" {
		return fmt.Errorf("output path is required")
	}
	// Validate relative resources as they will be resolved from the directory
	// containing the written pipeline, while preserving their relative form in
	// the serialized YAML.
	validationPipeline := *pipeline
	validationPipeline.Steps = append([]induction.PipelineStep(nil), pipeline.Steps...)
	for i := range validationPipeline.Steps {
		for _, value := range []*string{&validationPipeline.Steps[i].Image, &validationPipeline.Steps[i].Document} {
			if *value != "" && !induction.IsRemoteSource(*value) && !filepath.IsAbs(*value) {
				*value = filepath.Join(filepath.Dir(path), *value)
			}
		}
	}
	if err := validationPipeline.Validate(); err != nil {
		return fmt.Errorf("generated pipeline failed validation: %w", err)
	}
	if _, err := os.Stat(path); err == nil && !force {
		return fmt.Errorf("output %q already exists; use --force to overwrite", path)
	} else if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("check output %q: %w", path, err)
	}
	data, err := yaml.Marshal(pipeline)
	if err != nil {
		return fmt.Errorf("serialize generated pipeline: %w", err)
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create output directory: %w", err)
	}
	tmp, err := os.CreateTemp(dir, ".pipeline-*.yaml")
	if err != nil {
		return fmt.Errorf("create temporary output: %w", err)
	}
	tmpName := tmp.Name()
	defer func() { _ = os.Remove(tmpName) }()
	if err = tmp.Chmod(0o644); err == nil {
		_, err = tmp.Write(data)
	}
	if err == nil {
		err = tmp.Sync()
	}
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return fmt.Errorf("write generated pipeline: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("install generated pipeline: %w", err)
	}
	return nil
}
