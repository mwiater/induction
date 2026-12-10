# Official pipeline examples

Every YAML file directly under this directory is an official runner candidate. The existing runner discovers these files in sorted order; files under `generated/` and `_hold/` are intentionally outside that discovery set.

Run static/native validation offline:

```bash
go test ./internal/core -run 'TestLoadAllPipelineExamples|TestPipelineSchema' -count=1
```

Run the live suite only with a configured, reachable server and already-loaded models:

```bash
./scripts/autorun-pipelines.sh
./scripts/autorun-pipelines.sh --all-models
```

The runner substitutes ordinary generation models and discovers decision-capable models from the server catalog. It skips image pipelines for models that do not advertise image input, and returns nonzero for required failures or missing decision capability. Live runs create normal sessions, artifacts, and metrics; keep them isolated.

| Group | Files | Coverage | Prerequisites |
|---|---:|---|---|
| Text | 6 | multi-step text generation, artifacts, and deterministic concatenation | generation model |
| Document | 2 | local and multi-document inputs | document-capable model and fixtures |
| Image / OCR | 2 | image, image-text, JSON schema | vision model and fixture images |
| Batch | 2 | batch document/image execution | corresponding modality and fixtures |
| Decision routing | 3 | decision, classification, `when`, score/confidence routing | generation and decision-capable models |
| MCP | 5 | opt-in MCP tool workflows | configured MCP servers |
| Knowledge graph | 1 | fan-out, references, deterministic graph transforms | document model and fixtures |
| Prompt optimization | 2 | conditional review and repair | generation and decision models |
| Application tools | 12 | configured application-tool calls | tool-enabled runtime and local files |
| Parameters/recommendations | 2 | generation parameters and recommendation workflow | generation model and relevant history |

The catalog contains 39 root YAML files. Specialized or network-dependent examples may be blocked in a live run; that is evidence to record, not a pass. No example embeds credentials, private endpoints, or synthetic dashboard telemetry.

## Chained proof of concept

The emergent knowledge graph pipeline also has a complete working chain
reconstruction. Validate it before running against a configured inference
server:

```bash
induction chain --validate chains/chain.emergent-knowledge-graph-01.yaml
```

See [`docs/PIPELINE-CHAINS.md`](../docs/PIPELINE-CHAINS.md) for chain
semantics and [`chains/chain.emergent-knowledge-graph-01.yaml`](../chains/chain.emergent-knowledge-graph-01.yaml)
for the definition. Its stage pipelines live in
[`chains/pipelines/`](../chains/pipelines/), not in this root pipeline catalog.
