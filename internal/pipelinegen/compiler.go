// Package pipelinegen turns complex prompts into validated, executable
// Induction pipelines through a planner, compiler, and optional validator.
package pipelinegen

import (
	"fmt"
	"regexp"
	"strings"

	induction "github.com/mwiater/induction"
)

// Compile is an exported operation provided by this package.
func Compile(p *DecompositionPlan, model, originalPrompt string, includeValidation bool) (*induction.Pipeline, error) {
	return CompileWithDecisionModel(p, model, model, originalPrompt, includeValidation)
}

// CompileWithDecisionModel compiles a plan using separate ordinary and
// decision-capable models. If decisionModel is blank, model is used for both.
func CompileWithDecisionModel(p *DecompositionPlan, model, decisionModel, originalPrompt string, includeValidation bool) (*induction.Pipeline, error) {
	if err := ValidatePlan(p); err != nil {
		return nil, err
	}
	if !p.DecompositionRecommended {
		return nil, nil
	}
	if strings.TrimSpace(model) == "" {
		return nil, fmt.Errorf("model is required")
	}
	if strings.TrimSpace(decisionModel) == "" {
		decisionModel = model
	}
	pipe := &induction.Pipeline{Name: "generated-" + slug(p.Objective), Steps: make([]induction.PipelineStep, 0, len(p.Tasks)+2)}
	for i, task := range p.Tasks {
		prompt := taskPrompt(p, task, originalPrompt, i == 0)
		step := induction.PipelineStep{Name: task.ID, Model: model, SystemPrompt: TaskSystemPrompt, UserPrompt: prompt}
		if strings.EqualFold(task.Kind, "decision") {
			step.Model = decisionModel
			step.Decision = &induction.DecisionConfig{Candidates: task.Decision.Candidates, Instructions: task.Decision.Instructions}
		}
		pipe.Steps = append(pipe.Steps, step)
	}
	pipe.Steps = append(pipe.Steps, induction.PipelineStep{Name: "synthesize", Model: model, SystemPrompt: SynthesisSystemPrompt, UserPrompt: synthesisPrompt(p)})
	if includeValidation {
		pipe.Steps = append(pipe.Steps, induction.PipelineStep{Name: "validate", Model: model, SystemPrompt: ValidationSystemPrompt, UserPrompt: "[VALIDATION]\n\nValidate the synthesized answer immediately above against the original user prompt and the pipeline's stated objective, constraints, and deliverables."})
	}
	if err := pipe.Validate(); err != nil {
		return nil, fmt.Errorf("generated pipeline failed validation: %w", err)
	}
	return pipe, nil
}

// list performs the internal operation described by its signature.
func list(label string, xs []string) string {
	var b strings.Builder
	if len(xs) == 0 {
		return label + "\n- None\n"
	}
	b.WriteString(label + "\n")
	for _, x := range xs {
		if strings.TrimSpace(x) != "" {
			fmt.Fprintf(&b, "- %s\n", strings.TrimSpace(x))
		}
	}
	return b.String()
}

// taskPrompt performs the internal operation described by its signature.
func taskPrompt(p *DecompositionPlan, t DecomposedTask, original string, first bool) string {
	var b strings.Builder
	if first {
		b.WriteString("[ORIGINAL USER PROMPT]\n<USER_PROMPT>\n" + original + "\n</USER_PROMPT>\n\n")
	}
	b.WriteString("[PIPELINE CONTEXT]\n\nOriginal objective:\n" + p.Objective + "\n\n")
	b.WriteString(list("Original constraints:", p.Constraints) + "\n" + list("Requested deliverables:", p.Deliverables) + "\n")
	b.WriteString("[CURRENT TASK]\n\nTask:\n" + t.Name + "\n\nObjective:\n" + t.Objective + "\n\n" + list("Inputs:", t.Inputs) + "\n" + list("Required output:", t.OutputRequirements) + "\n" + list("Acceptance criteria:", t.AcceptanceCriteria) + "\nComplete this task only.\n")
	return b.String()
}

// synthesisPrompt performs the internal operation described by its signature.
func synthesisPrompt(p *DecompositionPlan) string {
	return "[FINAL SYNTHESIS]\n\nUsing the original request and the completed intermediate work above, produce the final response requested by the user.\n\nOriginal objective:\n" + p.Objective + "\n\n" + list("Required deliverables:", p.Deliverables) + "\n" + list("Constraints:", p.Constraints) + "\nThe original user prompt earlier in the conversation remains the source of truth."
}

// nonWord holds package-level state used internally by this package.
var nonWord = regexp.MustCompile(`[^a-z0-9]+`)

// slug performs the internal operation described by its signature.
func slug(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = nonWord.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-")
	if len(s) > 64 {
		s = s[:64]
		s = strings.Trim(s, "-")
	}
	if s == "" {
		s = "prompt"
	}
	return s
}
