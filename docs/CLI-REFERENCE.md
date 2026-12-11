# CLI reference

The canonical command grammar is:

```text
induction <target> <action> [options]
```

The supported public command tree is:

```text
induction
├── model-manager
├── pipelines
├── database
├── server
├── runtime
├── sessions
└── tools
```

Use `induction tools list-commands` to print the complete command tree.
Use `induction tools list-commands --simple` to print only executable leaf
commands in alphabetical order.

## Model manager

`model-manager` handles model discovery, provider metadata, local model files,
and the local model catalog. Hugging Face is currently implicit. Commands that
contact Hugging Face require `modelManager.huggingFaceToken` in
`induction.yaml`.

```bash
induction model-manager list
induction model-manager inspect MODEL
induction model-manager search [QUERY]
induction model-manager download [QUERY]
induction model-manager inspect-card REPOSITORY
induction model-manager list-files REPOSITORY
induction model-manager inspect-tree REPOSITORY
induction model-manager inspect-lineage REPOSITORY
induction model-manager inspect-gguf REPOSITORY
induction model-manager check-mmproj
induction model-manager sync-catalog
induction model-manager sync-evaluations
induction model-manager update [MODEL]
induction model-manager verify [MODEL]
induction model-manager remove [MODEL]
```

`download` is a permanent visible alias of `search`; both open the Bubble Tea
model-selection interface. There is no separate direct repository-file download
command.

## Pipelines

Local storage is the default. Use `--store postgres` for PostgreSQL-backed
pipeline operations.

```bash
induction pipelines list
induction pipelines inspect --pipeline NAME
induction pipelines generate
induction pipelines resolve PATH
induction pipelines validate NAME
induction pipelines run --pipeline NAME
induction pipelines run-all --all-models

induction pipelines list --store postgres
induction pipelines inspect --store postgres --pipeline NAME
induction pipelines add --store postgres --pipeline PATH
induction pipelines remove --store postgres
induction pipelines sync --store postgres
induction pipelines export --store postgres NAME --output PATH
induction pipelines validate --store postgres NAME
induction pipelines run --store postgres --pipeline NAME
```

The default local inference output directories are `.sessions/`, `.batches/`,
and `.pipeline-artifacts/`.

## Database

Database setup uses an explicit backend. PostgreSQL is the initial backend.

```bash
induction database check --backend postgres
induction database init --backend postgres
induction database status --backend postgres
induction database migrate --backend postgres
```

Induction-owned data is isolated in an Induction-specific schema and table. The
database commands do not administer unrelated PostgreSQL objects.

## Server and runtime

```bash
induction server inspect
induction server status

induction runtime list-models
induction runtime status
induction runtime load-model --model MODEL
induction runtime unload-model --model MODEL
induction runtime switch-model --model MODEL
```

`server inspect` displays configuration and server details. `server status`
checks availability. Runtime commands operate on models loaded or managed by
the inference server.

## Sessions

```bash
induction sessions list
induction sessions list-failed
induction sessions inspect --session PATH
induction sessions inspect --latest
induction sessions summarize
induction sessions fit-models
induction sessions clean
induction sessions purge
```

`sessions purge` removes data from `.sessions/`, `.batches/`, and
`.pipeline-artifacts/`. It always requires interactive confirmation and has no
force or non-interactive bypass.

## Tools

```bash
induction tools list
induction tools list-commands
induction tools generate-dashboard
induction tools inspect-ui-theme
induction tools preview-pdf --file PATH
```

## Global options

```text
--config PATH
```

Use kebab-case for all new command and flag names. Common flags use these
canonical names:

- `--output` for generated or exported output destinations.
- `--objective` for model-fit ranking objectives.
- `--dry-run` for reporting without writing changes.
- `--force` only for overwriting generated output; never as a purge bypass.
- `--revision` for external repository revisions.
- `--query` for search or filter expressions.
- `--json` where structured output is supported, but not for interactive model
  search.
