# Pipeline schema and authoring reference

The machine-readable contract is [`pipelines/pipeline.schema.json`](../pipelines/pipeline.schema.json) and uses JSON Schema Draft 2020-12. It describes supported authoring keys; it is not a replacement for Induction's native YAML loader and semantic validation. An editor can associate YAML files with the schema using:

```yaml
# yaml-language-server: $schema=./pipeline.schema.json
```

## Minimal runnable pipeline

```yaml
name: answer
steps:
  - name: answer
    model: MODEL_ID
    userPrompt: Answer the question.
```

`name` and a non-empty `steps` array are required. A generator step requires `model` and `userPrompt`; a transform step instead requires `transform` and must not include inference settings.

## Root properties

| YAML key | Type | Meaning and runtime rules |
|---|---|---|
| `name` | string | Pipeline identity; required and non-empty. |
| `config` | string | Configuration path carried by the pipeline. |
| `prompt` | string | Optional pipeline-level prompt metadata. |
| `inputs` | object | One external input set; at least one input is required at runtime. |
| `batch` | object | Independent input items; omitted IDs are derived. |
| `steps` | array | Ordered execution steps with unique names. |

Input paths may be local files or remote HTTP(S) sources. Relative paths are resolved relative to the pipeline file. Images and documents are only accepted on the first step; a step cannot specify both.

## Step properties

| YAML key | Type | Meaning |
|---|---|---|
| `name` | string | Required unique step name. |
| `model` | string | Model ID or supported reference; required for generator, decision, and classification steps, not transforms. |
| `userPrompt`, `systemPrompt` | string | Prompt text. References use supported `{{ steps.NAME.output }}`, `{{ inputs.* }}`, `{{ item }}`, and runtime forms. |
| `image`, `document` | string | First-step attachment; relative paths are resolved against the YAML file. |
| `usemcp` | boolean | Opts this step into configured MCP access; default false. |
| `responseFormat` | object | `type` is `text`, `json`, `json_object`, or `json_schema`. |
| `jsonSchema` | object | JSON response schema; requires a JSON response format and cannot accompany a decision. |
| `parameters` | object | Generation overrides listed below. |
| `temperature` | number | Legacy per-step temperature override. |
| `classification` | object | Legacy bounded token classification. |
| `decision` | object | Bounded decision, including optional Systemone endpoint settings. |
| `when` | object | Conditional execution based on an earlier decision. |
| `output` | object | Persisted result: `type`, `artifact`/matching `path`, `grammar`, and `jsonSchema`. |
| `quality` | object | Deterministic text checks and retry count. |
| `retry` | object | Bounded generator retry using `validate` and/or `qualityGate`. |
| `transform` | string | One of the seven registered transforms in the schema. |
| `input` | object | Transform-specific dynamic inputs with reference values. |
| `contract` | string array | Non-empty output contract criteria. |
| `forEach` | string | Fan-out collection reference; `as` names each item, default `item`. |

### Generation parameters

Supported keys are `temperature`, `topP`, `topK`, `maxTokens`, `repeatPenalty`, `seed`, `minP`, `xtcProbability`, `xtcThreshold`, `typicalP`, `presencePenalty`, `frequencyPenalty`, and `repeatLastN`. Nil fields preserve server/model defaults.

### Decisions and routing

Legacy `classification` and `decision` are mutually exclusive. Ordinary decisions require at least two non-empty candidate keys and labels; native loading defaults `topLogprobs` to 20 and requires it to cover the candidate count. Systemone decisions use their own `type`, `state`, `instructions`, `questionID`, and candidate contract. A `when` condition must refer to an earlier decision step and use `equals`, `minScore`, or `maxScore`.

### Transforms

`text.concat` joins `input.parts` strings with blank lines. `text.select` reads a decision object and a `choices` object. Knowledge-graph transforms consume and produce the structured observation, candidate, resolution, graph, and semantic objects used by the knowledge-graph example.

## Runtime-only constraints

Native parsing uses YAML known fields. YAML anchors and aliases are accepted by the YAML parser, while the schema describes the resulting authoring object. Unknown keys are rejected by native loading. Schema validation cannot establish file existence, URL reachability, reference ordering, artifact safety after interpolation, model modality/capability, MCP/tool availability, server support, semantic JSON validity, or decision candidate compatibility. These remain runtime checks.

Native defaults are not JSON Schema assignments: decision `topLogprobs` defaults to 20, a `forEach` step defaults `as` to `item`, and an output type defaults to `text`.

The maintained executable examples are catalogued in [`pipelines/README.md`](../pipelines/README.md). The existing runner is documented in [`docs/PIPELINES.md`](PIPELINES.md) and remains the supported live invocation.
