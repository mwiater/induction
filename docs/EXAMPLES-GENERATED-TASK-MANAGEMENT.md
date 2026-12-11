# Generated Pipeline Examples

These examples show the complete lifecycle of a generated pipeline: start with
a natural-language request, generate and validate a pipeline definition, then
run the generated pipeline to produce the requested result.

## 1. Generate the task-management pipeline

The source request is kept in
[`data/fixtures/pipelinegen/task-management-api-prompt-01.txt`](../data/fixtures/pipelinegen/task-management-api-prompt-01.txt).

From the repository root:

```bash
go run ./cmd/induction pipelines generate \
  --model "Qwen-3.6-35B-A3B-MTP-Coding-Q8_K_XL" \
  --prompt-file data/fixtures/pipelinegen/task-management-api-prompt-01.txt \
  --output pipelines/generated/generated-pipeline-task-management-api.yaml \
  --force \
  --validate
```

The generated pipeline currently contains six work stages, followed by
`synthesize` and `validate`:

1. Requirements and assumptions
2. Core data model
3. REST API specification
4. Authentication and authorization
5. Testing strategy
6. Deployment and observability
7. Final synthesis
8. Read-only validation

Run it with:

```bash
induction --pipeline pipelines/generated/generated-pipeline-task-management-api.yaml
```

The checked-in result is
[`pipelines/generated/generated-pipeline-task-management-api.yaml`](../pipelines/generated/generated-pipeline-task-management-api.yaml).

## 2. Generate the everyday dinner-party pipeline

The dinner-party prompt is kept in
[`data/fixtures/pipelinegen/plan-a-dinner-party-prompt-02.txt`](../data/fixtures/pipelinegen/plan-a-dinner-party-prompt-02.txt).

```bash
go run ./cmd/induction pipelines generate \
  --model "Qwen-3.6-35B-A3B-MTP-Coding-Q8_K_XL" \
  --decision-model "Kev-4B-Q8_0" \
  --prompt-file data/fixtures/pipelinegen/plan-a-dinner-party-prompt-02.txt \
  --output pipelines/generated/generated-pipeline-plan-a-dinner-party.yaml \
  --force \
  --validate
```

The generated pipeline currently contains three work stages, followed by
`synthesize` and `validate`:

1. Assumptions and clarifying questions
2. Native bounded menu-direction decision
3. Detailed execution plan
4. Final synthesis
5. Read-only validation

This is the more approachable example: it demonstrates decomposition,
intermediate artifacts, explicit alternatives, confidence levels, and
practical contingency planning without requiring specialist knowledge.

## Decision-model scope

The dinner-party pipeline contains a native bounded `decision:` step using
`Kev-4B-Q8_0`. It compares three menu directions—Asian, Italian, and
Mexican—and selects one before the generation model creates the execution
plan. Candidate probabilities are evaluated only across the configured
choices, and the selected result is available to subsequent pipeline stages.

In both examples, the generated YAML is validated before it is written. The
final `validate` stage is a model-based review that returns a PASS/FAIL-style
report; it is not a machine-enforced quality gate.

Pipeline run artifacts are stored under `.pipeline-artifacts/<run-id>/`.
