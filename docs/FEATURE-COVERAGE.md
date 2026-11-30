# Feature coverage matrix

This matrix is derived from the public pipeline model in `internal/core/pipeline.go`, native validation in `internal/core/pipeline_load.go`, execution and transform code, and the maintained examples. “Live” is intentionally pending until a real compatible server run is performed.

| ID | Feature / variant | Source | Scope | Docs | Positive test | Negative test | Deterministic E2E | Root example / step | Live | Status / gap |
|---|---|---|---|---|---|---|---|---|---|---|
| PIPE-001 | name, ordered steps | `pipeline.go:Pipeline` | pipeline | schema ref | `TestLoadAllPipelineExamples` | `TestLoadPipelineRejectsDuplicateSteps` | pending | all / each step | pending | covered offline |
| PIPE-002 | generator model + user prompt | `pipeline_load.go:Validate` | pipeline | schema ref | `TestLoadAllPipelineExamples` | pipeline validation tests | pending | text-01 / answer | pending | covered offline |
| PIPE-003 | system prompt and references | `pipeline_references.go` | pipeline | schema ref | `TestRenderPipelineChunkReference` | `TestLoadPipelineRejects...` reference cases | pending | text-02 / analysis | pending | covered offline |
| PIPE-004 | text, files, images, documents inputs | `pipeline.go:InputSet` | pipeline | schema ref | `TestTextBatchInputValidates` | input validation tests | pending | document-01 / extract | pending | fixtures/live pending |
| PIPE-005 | batch items and stop_on_error | `batch.go`, `pipeline.go` | pipeline | PIPELINES.md | batch tests | batch recovery tests | pending | batch-* | pending | fixtures/live pending |
| PIPE-006 | image attachment | `pipeline_load.go` | pipeline | schema ref | `TestImagePipelineModelCoverage` | image-after-first-step test | pending | image-01 / inspect | pending | live vision pending |
| PIPE-007 | document attachment | `pipeline_load.go` | pipeline | schema ref | document example tests | document-after-first-step test | pending | document-01 / extract | pending | live model pending |
| PIPE-008 | MCP opt-in | `pipeline.go:UseMCP` | pipeline | MCP.md | `TestPipelineMCPIsOptIn` | MCP config tests | pending | mcp-01 / fetch | pending | external service pending |
| PIPE-009 | response formats | `models.go:ResponseFormat` | pipeline | schema ref | `TestLoadPipelineLoadsStructuredOutputSettings` | unsupported format test | pending | text-01 / return-json | pending | covered offline |
| PIPE-010 | JSON schema output | `pipeline_load.go` | pipeline | schema ref | structured output tests | `TestLoadPipelineRejectsSchemaWithoutJSONResponseFormat` | pending | image-01 / structured | pending | live model pending |
| PIPE-011 | grammar | `StepOutputConfig` | pipeline | schema ref | `TestLoadFullExamplePipeline` | retry/schema validation tests | pending | knowledge-graph / profile-lens | pending | live model pending |
| PIPE-012 | generation parameters | `PipelineParameters` | pipeline | schema ref | pipeline loader tests | native type tests | pending | custom-model-parameters / generate | pending | live model pending |
| PIPE-013 | legacy temperature | `PipelineStep.Temperature` | pipeline | schema ref | loader tests | invalid type native parser | pending | knowledge-graph / extract | pending | covered offline |
| PIPE-014 | classification | `ClassificationConfig` | pipeline | decision guide | classification tests | candidate/format tests | pending | decision-routing-03 / route | pending | live decision pending |
| PIPE-015 | decision candidates | `DecisionConfig` | pipeline | decision guide | decision tests | candidate count tests | pending | decision-routing-01 / route | pending | live decision pending |
| PIPE-016 | Systemone decision | `DecisionConfig` | pipeline | decision guide | systemone tests | systemone config tests | pending | decision-routing-02 / score | pending | live model pending |
| PIPE-017 | conditional `when` | `WhenCondition` | pipeline | decision guide | routing tests | future/non-decision reference tests | pending | decision-routing-01 / branches | pending | live decision pending |
| PIPE-018 | `forEach` fan-out and `as` | `pipeline_executor.go` | pipeline | schema ref | batch/reference tests | invalid collection tests | pending | knowledge-graph / extract | pending | live model pending |
| PIPE-019 | text.concat | `pipeline_transforms.go` | pipeline | schema ref | `TestTextConcatTransformResolvesOrderedParts` | transform input tests | pending | text-transform-01 / combined | pending | covered offline; live pending |
| PIPE-020 | text.select | `pipeline_transforms.go` | pipeline | schema ref | `TestTextSelectTransform` | transform input tests | pending | prompt-optimization-02 / select | pending | covered offline |
| PIPE-021 | knowledge graph transforms | `pipeline_transforms.go` | pipeline | knowledge graph docs | graph tests | graph validation tests | pending | emergent-knowledge-graph-* | pending | live model pending |
| PIPE-022 | output artifacts | `pipeline_artifacts.go` | pipeline | DASHBOARD.md | artifact tests | invalid artifact path tests | pending | document-01 / return-json | pending | covered offline |
| PIPE-023 | quality contracts | `pipeline_quality.go` | pipeline | schema ref | quality tests | quality boundary tests | pending | decision-routing-01 / review | pending | live model pending |
| PIPE-024 | bounded retry validation | `pipeline_retry.go` | pipeline | schema ref | retry tests | retry config tests | pending | prompt-optimization-02 / review | pending | live model pending |
| PIPE-025 | application tools | `internal/cli/application_tools.go` | CLI/internal | APPLICATION-TOOLS.md | application tool tests | argument/error tests | pending | application-tools-* | pending | local runtime pending |
| PIPE-026 | dashboard metrics | `dashboard.go` | internal | DASHBOARD.md | dashboard tests | empty/optional data tests | pending | all successful sessions | pending | real seed blocked |

The root transform example uses model outputs only as inputs to the deterministic
operation, so its live evidence is still model-dependent while its transform
behavior remains fully deterministic and unit-tested.
