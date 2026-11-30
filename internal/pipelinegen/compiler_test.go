package pipelinegen

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mwiater/induction"
)

func TestParsePlanResponseAcceptsContentAndReasoningAndReportsErrors(t *testing.T) {
	valid := `{"classification":"simple","decomposition_recommended":false,"reason":"one step","objective":"Explain","deliverables":["answer"]}`
	for name, interaction := range map[string]*induction.Interaction{
		"content":   {Content: valid},
		"reasoning": {ReasoningContent: valid},
	} {
		plan, err := ParsePlanResponse(interaction)
		if err != nil || plan.Classification != "simple" {
			t.Errorf("%s: plan=%+v err=%v", name, plan, err)
		}
	}
	for _, interaction := range []*induction.Interaction{nil, {Response: ""}, {Content: `{"classification":"simple","unknown":true}`, Response: "server response"}} {
		if _, err := ParsePlanResponse(interaction); err == nil {
			t.Errorf("invalid planner response was accepted: %+v", interaction)
		}
	}
}

func TestParsePlanResponseAcceptsCompactDecisionCandidates(t *testing.T) {
	interaction := &induction.Interaction{Content: `{
        "classification":"composite",
        "decomposition_recommended":true,
        "reason":"bounded choice",
        "objective":"Choose an approach",
        "constraints":[],
        "deliverables":["choice"],
        "tasks":[{
          "id":"choose",
          "name":"Choose an approach",
          "objective":"Select one option",
          "inputs":[],
          "output_requirements":["one choice"],
          "acceptance_criteria":["valid choice"],
          "kind":"decision",
          "decision":{"candidates":["primary","backup"],"instructions":"Choose one."}
        }]
    }`}
	plan, err := ParsePlanResponse(interaction)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Tasks[0].Decision.Candidates["primary"] != "primary" {
		t.Fatalf("unexpected candidates: %#v", plan.Tasks[0].Decision.Candidates)
	}
}

func TestParsePlanResponseAcceptsDecisionCandidateKeys(t *testing.T) {
	interaction := &induction.Interaction{Content: `{
        "classification":"composite",
        "decomposition_recommended":true,
        "reason":"bounded choice",
        "objective":"Choose an approach",
        "constraints":[],
        "deliverables":["choice"],
        "tasks":[{
          "id":"choose",
          "name":"Choose an approach",
          "objective":"Select one option",
          "inputs":[],
          "output_requirements":["one choice"],
          "acceptance_criteria":["valid choice"],
          "kind":"decision",
          "decision":{"candidate_keys":["primary","backup"],"instructions":"Choose one."}
        }]
    }`}
	plan, err := ParsePlanResponse(interaction)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Tasks[0].Decision.Candidates["backup"] != "backup" {
		t.Fatalf("unexpected candidates: %#v", plan.Tasks[0].Decision.Candidates)
	}
}

func TestParsePlanResponseAcceptsDescribedDecisionCandidates(t *testing.T) {
	interaction := &induction.Interaction{Content: `{
        "classification":"composite",
        "decomposition_recommended":true,
        "reason":"bounded choice",
        "objective":"Choose an approach",
        "constraints":[],
        "deliverables":["choice"],
        "tasks":[{
          "id":"choose",
          "name":"Choose an approach",
          "objective":"Select one option",
          "inputs":[],
          "output_requirements":["one choice"],
          "acceptance_criteria":["valid choice"],
          "kind":"decision",
          "decision":{"candidates":[{"key":"primary","description":"Primary approach"},{"key":"backup","description":"Backup approach"}],"instructions":"Choose one."}
        }]
    }`}
	plan, err := ParsePlanResponse(interaction)
	if err != nil {
		t.Fatal(err)
	}
	if plan.Tasks[0].Decision.Candidates["primary"] != "Primary approach" {
		t.Fatalf("unexpected candidates: %#v", plan.Tasks[0].Decision.Candidates)
	}
}

type staticPlanner struct{ plan *DecompositionPlan }

func (s staticPlanner) Plan(context.Context, string, string) (*DecompositionPlan, error) {
	return s.plan, nil
}

func validPlan() *DecompositionPlan {
	return &DecompositionPlan{Classification: "composite", DecompositionRecommended: true, Reason: "multiple useful stages", Objective: "Produce a design", Deliverables: []string{"A design"}, Tasks: []DecomposedTask{
		{ID: "Analyze Requirements", Name: "Analyze requirements", Objective: "Identify requirements", OutputRequirements: []string{"Requirements"}, AcceptanceCriteria: []string{"Concrete"}},
		{ID: "Design Solution", Name: "Design solution", Objective: "Design the solution", Inputs: []string{"Requirements"}, OutputRequirements: []string{"Design"}, AcceptanceCriteria: []string{"Coherent"}},
	}}
}

func TestCompileProducesLoadablePipeline(t *testing.T) {
	p, err := Compile(validPlan(), "test-model", "Original request", true)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Steps) != 4 || p.Steps[0].Name != "analyze-requirements" || p.Steps[3].Name != "validate" {
		t.Fatalf("unexpected steps: %#v", p.Steps)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "generated.yaml")
	if err := WritePipeline(path, p, false); err != nil {
		t.Fatal(err)
	}
	loaded, err := induction.LoadPipeline(path)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Steps[0].Model != "test-model" || !strings.Contains(loaded.Steps[0].UserPrompt, "<USER_PROMPT>\nOriginal request") {
		t.Fatalf("unexpected loaded pipeline: %#v", loaded.Steps[0])
	}
	if err := WritePipeline(path, p, false); err == nil {
		t.Fatal("expected overwrite refusal")
	}
	if err := WritePipeline(path, p, true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
}

func TestSimplePlanDoesNotCompile(t *testing.T) {
	p := &DecompositionPlan{Classification: "simple", Reason: "one task", Objective: "Explain it", Deliverables: []string{"Explanation"}}
	compiled, plan, err := Generate(context.Background(), staticPlanner{p}, "model", "prompt", false)
	if err != nil || compiled != nil || plan != p {
		t.Fatalf("unexpected result: pipeline=%v plan=%v err=%v", compiled, plan, err)
	}
}

func TestValidatePlanRejectsReservedAndContradictoryOutput(t *testing.T) {
	p := validPlan()
	p.Tasks[0].ID = "synthesize"
	if err := ValidatePlan(p); err == nil {
		t.Fatal("expected reserved name rejection")
	}
	p = validPlan()
	p.Classification = "simple"
	if err := ValidatePlan(p); err == nil {
		t.Fatal("expected contradictory plan rejection")
	}
}

func TestValidatePlanAllowsOrdinaryDocumentDeliverable(t *testing.T) {
	p := validPlan()
	p.Tasks[0].OutputRequirements = []string{"A structured document of requirements"}
	if err := ValidatePlan(p); err != nil {
		t.Fatalf("ordinary document deliverable was rejected: %v", err)
	}
}

func TestCompileWithDecisionModelProducesNativeDecisionStep(t *testing.T) {
	p := validPlan()
	p.Tasks[0].Kind = "decision"
	p.Tasks[0].Decision = &DecomposedDecision{
		Candidates:   map[string]string{"primary": "Prefer the primary approach", "backup": "Prefer the backup approach"},
		Instructions: "Choose the approach that best satisfies the stated objective.",
	}
	compiled, err := CompileWithDecisionModel(p, "generation-model", "decision-model", "Original request", false)
	if err != nil {
		t.Fatal(err)
	}
	if compiled.Steps[0].Model != "decision-model" || compiled.Steps[0].Decision == nil {
		t.Fatalf("expected native decision step: %#v", compiled.Steps[0])
	}
	if compiled.Steps[1].Model != "generation-model" || compiled.Steps[1].Decision != nil {
		t.Fatalf("unexpected ordinary step: %#v", compiled.Steps[1])
	}
	if err := compiled.Validate(); err != nil {
		t.Fatalf("compiled decision pipeline did not validate: %v", err)
	}
}

func TestValidatePlanRejectsMalformedDecisionTask(t *testing.T) {
	p := validPlan()
	p.Tasks[0].Kind = "decision"
	if err := ValidatePlan(p); err == nil {
		t.Fatal("expected missing decision configuration rejection")
	}
	p = validPlan()
	p.Tasks[0].Kind = "decision"
	p.Tasks[0].Decision = &DecomposedDecision{Candidates: map[string]string{"not safe": "bad", "yes": "good"}, Instructions: "Choose"}
	if err := ValidatePlan(p); err == nil {
		t.Fatal("expected unsafe candidate rejection")
	}
}
