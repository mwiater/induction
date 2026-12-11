# Pipeline templates and local model resolution

Pipeline templates are portable pipeline definitions whose model IDs do not
need to exist on the user's inference server. Induction can use historical
model-fit data and the current local `/v1/models` catalog to produce a runnable
pipeline with locally available models.

```text
pipeline-templates/*.yaml + modelsFit.json + local /v1/models catalog
                                ↓
                         pipelines/*.yaml
```

Template files and persisted sessions are read-only inputs. The resolver writes
new pipeline files; it does not modify the templates or session data.

## Commands

### `sessions fit-models`

Build the historical fit index used by resolution:

```bash
induction sessions fit-models
```

The model-manager group is available in the release-ready CLI. The default output is
`data/.local/models/modelsFit.json`.

Example output:

```text
Model-fit index written to data/.local/models/modelsFit.json (26 shapes, 3816 successful snapshots, 0 failed snapshots).
```

Options include:

```bash
induction sessions fit-models --objective balanced --min-observations 5
induction sessions fit-models --sessions-dir .sessions --output /tmp/modelsFit.json --quiet
induction sessions fit-models --json
```

Objectives are `balanced`, `reliability`, `latency`, and `throughput`.
The generated file records canonical shape keys, scores, evidence, metric
coverage, actual tool use, tool availability, and observation time bounds.

### Removed redistribution experiment

Inspect the local model catalog and pipeline modality requirements without
modifying anything:

```bash
The unfinished redistribution command has been removed from the public CLI.
```

The command emits JSON describing models, input/output modalities, configured
model usage, and step requirements. It is useful for diagnosing why a model
can or cannot serve a template step.

### `pipeline resolve TEMPLATE`

Resolve unavailable step model IDs against the local model fleet and write a
runnable pipeline:

```bash
induction pipelines resolve \
  pipeline-templates/pipeline.image-text.yaml
```

The default output is `pipelines/pipeline.image-text.yaml`.

Example output:

```text
extract-form-content: resolved -> Granite-4.1-4B-Q4_K_M (selected compatible local model from historical fit)
validate-form-record: resolved -> Granite-4.0-Micro-3B-Q8_0 (selected compatible local model from historical fit)
Resolved pipeline written to pipelines/pipeline.image-text.yaml.
```

The resolver preserves models already present in the local `/v1/models`
catalog, replaces unavailable template IDs, applies hard modality checks, and
uses `modelsFit.json` to rank compatible candidates. Image and document file
sizes are included when estimating prompt size. Attachment paths are rewritten
relative to the generated pipeline location.

Use an explicit output path or overwrite an existing file with `--force`:

```bash
induction pipelines resolve \
  pipeline-templates/pipeline.image-text.yaml \
  --output pipelines/forms.yaml --force
```

### Preview with `--dry-run` and `--json`

Preview decisions without writing a pipeline:

```bash
induction pipelines resolve \
  pipeline-templates/pipeline.image-text.yaml \
  --dry-run
```

For automation, request JSON:

```bash
induction pipelines resolve \
  pipeline-templates/pipeline.image-text.yaml \
  --dry-run --json
```

Example JSON:

```json
{
  "template": "pipeline-templates/pipeline.image-text.yaml",
  "output": "pipelines/pipeline.image-text.yaml",
  "dry_run": true,
  "steps": [
    {
      "step": "extract-form-content",
      "original_model": "ABC",
      "resolved_model": "Granite-4.1-4B-Q4_K_M",
      "status": "resolved",
      "reason": "selected compatible local model from historical fit",
      "shape_key": "vision|text|generation|none|application|1|large",
      "score": 0.9553,
      "observations": 26,
      "recommended": true,
      "shape_match": "exact"
    }
  ]
}
```

### Resolve a directory

Resolve all `*.yaml` templates into a destination directory:

```bash
induction pipelines resolve \
  --input-dir pipeline-templates \
  --output-dir pipelines
```

Each output filename is derived from its template filename. `--output` is for
single-template resolution.

### Strict resolution

Require every replacement to have a recommended historical fit:

```bash
induction pipelines resolve \
  pipeline-templates/pipeline.image-text.yaml \
  --strict
```

With `--strict`, an unresolved step or a best candidate below the fit file's
minimum-evidence threshold fails the command and prevents the output pipeline
from being written. Without it, the report identifies unresolved or low-
evidence steps.

### Objectives

The default objective is `balanced`:

```bash
induction pipelines resolve TEMPLATE --objective balanced
induction pipelines resolve TEMPLATE --objective reliability
induction pipelines resolve TEMPLATE --objective latency
induction pipelines resolve TEMPLATE --objective throughput
```

For consistent results, generate the fit file with the same objective:

```bash
induction sessions fit-models --objective latency
induction pipelines resolve TEMPLATE --objective latency
```

## End-to-end workflow

This example resolves and runs the shared image/text template.

### 1. Inspect the server and local models

```bash
induction server inspect --json
induction model-manager sync-catalog
```

`model-manager sync-catalog` saves a raw catalog snapshot at
`data/.local/v1_models.json`. Resolution queries the live catalog directly.

### 2. Generate historical fit data

After representative local model runs have created sessions:

```bash
induction sessions fit-models --objective balanced
```

### 3. Preview the template resolution

```bash
induction pipelines resolve \
  pipeline-templates/pipeline.image-text.yaml \
  --dry-run --json > /tmp/image-text-resolution.json
```

Review the selected models, shape keys, scores, observations, and unresolved
steps in the JSON report.

### 4. Write the local pipeline

```bash
induction pipelines resolve \
  pipeline-templates/pipeline.image-text.yaml \
  --output pipelines/pipeline.image-text.yaml
```

### 5. Run it

```bash
induction --pipeline pipelines/pipeline.image-text.yaml
```

The resolved file is now a normal pipeline. The portable template remains
unchanged in `pipeline-templates/`.

## Resolution behavior

The resolver only selects model IDs present in the current local catalog. A
historical model that is not local is evidence, not an install request.

Hard compatibility checks are applied for image, audio, and decision steps.
Tool availability is kept separate from actual historical tool use. A tool-free
step prefers no-tool observations; an MCP step requires MCP-used observations.

Matching proceeds from exact shape to less-specific compatible shape. The JSON
report's `shape_match` identifies the match quality. `score` controls ranking;
`recommended` indicates sufficient historical evidence.

The resolver does not evaluate semantic correctness of free-form text. It uses
the telemetry and derived format checks available in `modelsFit.json`.

