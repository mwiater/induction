# CLI reference

Run `induction help` or append `--help` to any command for built-in help. The
`induction list commands` command prints the current command tree. Unless noted,
commands accept the global `--config` flag. Model-manager commands require the
`--beta` acknowledgement flag.

## Commands and subcommands

| Command | Description | Beta / `--beta` |
| --- | --- | --- |
| `induction [PROMPT]` | Run inference and manage Induction. With no flags, opens the model selector and waits for chat input; with one positional prompt and no flags, submits it after selection; with inference flags, starts the existing flag-based workflow. |  |
| `induction dashboard` | Manage generated dashboard artifacts. |  |
| `induction dashboard generate` | Generate dashboard metrics from persisted sessions. |  |
| `induction challenges` | Validate YAML-defined challenges. |  |
| `induction challenges validate` | Validate a challenge configuration. |  |
| `induction run sia` | Run the optional beta/work-in-progress SIA evaluation and write `data/dashboard/sia.json`. | Beta; no `--beta` |
| `induction run` | Run experimental workflows. |  |
| `induction run challenges` | Run a YAML-defined browser challenge server. |  |
| `induction run challenges fleet` | Run all configured challenger models across common seeds. |  |
| `induction run challenges replay` | Inspect a recorded challenge replay. |  |
| `induction run playground` | Run a browser cooperative challenge. |  |
| `induction help` | Show help about any command. |  |
| `induction list` | List available command groups. |  |
| `induction list applicationTools` | List application tool names and descriptions. |  |
| `induction list commands` | List all commands and subcommands with descriptions. |  |
| `induction models` | Search, download, and manage models. Alias: `induction model-manager`. | ☑ |
| `induction models details [MODEL]` | Show installed model details. | ☑ |
| `induction models download REPOSITORY FILE` | Download a model file. | ☑ |
| `induction models files REPOSITORY` | List files in a model repository. | ☑ |
| `induction models inspect MODEL` | Inspect a model's capabilities and runtime. | ☑ |
| `induction models list` | List installed or loaded models. | ☑ |
| `induction models mmproj` | Check installed vision models for downloaded mmproj files. | ☑ |
| `induction models refresh` | Fetch raw `/v1/models` JSON into `data/.local/v1_models.json`. | ☑ |
| `induction models fit` | Build `data/.local/models/modelsFit.json` from persisted sessions for historical model selection. | ☑ |
| `induction models redistribute` | Inspect server models and pipeline modality requirements to support model redistribution planning. | ☑ |
| `induction models card REPOSITORY` | Read revision-pinned Hugging Face model metadata and provenance. | ☑ |
| `induction models lineage REPOSITORY` | Inspect model lineage metadata and report metadata-only limitations. | ☑ |
| `induction models gguf REPOSITORY` | Inspect repository-level GGUF metadata hints without downloading weights. | ☑ |
| `induction models evaluations REPOSITORY` | Show published evaluation metadata from model information. | ☑ |
| `induction models evals --beta` | Sync published evaluations into the compact v2 registry using `evalsToInclude` from `induction.yaml`. `--model ALIAS` limits local discovery; `--repo OWNER/NAME --dry-run` inspects one repository; `--debug` shows source progress; `--migrate-only` converts v1 offline. Configured families are filtered before lineage attribution and stale excluded records are pruned during a full sync. Incomplete discovery exits nonzero while retaining known scores. | ☑ |
| `induction models tree REPOSITORY` | Browse a revision-pinned repository tree. | ☑ |
| `induction models collections [SLUG]` | Browse Hugging Face collections. | ☑ |
| `induction datasets search [QUERY]` | Search Hugging Face datasets. |  |
| `induction datasets view REPOSITORY` | Read dataset viewer rows for a selected config and split. |  |
| `induction models remove [MODEL]` | Remove an installed model. | ☑ |
| `induction models search [QUERY]` | Search model repositories. | ☑ |
| `induction models update [MODEL]` | Update an installed model. | ☑ |
| `induction models verify [MODEL]` | Verify an installed model. | ☑ |
| `induction pdf` | Work with PDF files. |  |
| `induction pdf preview` | Preview extracted text from a PDF. |  |
| `induction pipeline` | Create and work with pipelines. |  |
| `induction pipeline generate` | Generate a runnable pipeline from a complex prompt. |  |
| `induction pipeline resolve TEMPLATE` | Resolve unavailable pipeline step models against the local fleet and write a runnable pipeline. Use `--dry-run` to preview without writing. |  |
| `induction postgresql` | Inspect and synchronize PostgreSQL pipeline configurations. Requires PostgreSQL access in the configured YAML. |  |
| `induction postgresql listPipelines` | List current pipeline names, descriptions, versions, and update timestamps. |  |
| `induction postgresql showPipelines NAME` | Print the exact stored YAML for one pipeline. |  |
| `induction postgresql validatePipelines NAME` | Fetch and validate one pipeline using the normal pipeline loader. |  |
| `induction postgresql exportPipelines NAME --output FILE` | Save the exact stored YAML to a private local file. |  |
| `induction postgresql comparePipelines NAME --file FILE` | Compare stored YAML with a local file by SHA-256. |  |
| `induction postgresql check` | Validate PostgreSQL settings and test connectivity. |  |
| `induction postgresql syncPipelines` | Add or update root-level `pipelines/*.yaml` and `pipelines/*.yml` files without deleting other database rows. Use `--directory DIR` to select another directory. Requires database write permission. |  |
| `induction postgresql addPipelines --pipeline FILE` | Add one local pipeline file; fails if the file is missing or its filename stem already exists remotely. |  |
| `induction postgresql removePipelines` | Open an interactive list; select with arrow keys, press Enter, then confirm with `y` or `n`. |  |
| `induction postgresql runPipelines` | Open an interactive list; select with arrow keys, then press Enter to execute the selected remote pipeline through the normal `--pipeline` path. |  |
| `induction runtime` | Manage the server's runtime models. |  |
| `induction runtime load MODEL` | Load a runtime model. |  |
| `induction runtime status` | Show the server's runtime model state. |  |
| `induction runtime switch MODEL` | Switch the active runtime model. |  |
| `induction runtime unload MODEL` | Unload a runtime model. |  |
| `induction server` | Inspect the configured inference server. |  |
| `induction server inspect` | Inspect the configured inference server. |  |
| `induction sessions` | Manage persisted inference sessions. |  |
| `induction sessions summarize` | Summarize persisted sessions, batches, and pipeline artifacts. Use `--json` for machine-readable output. |  |
| `induction sessions clean` | Remove empty and invalid persisted sessions. Use `--failed` to also remove failed sessions. |  |
| `induction sessions failed` | List failed persisted sessions and their errors. |  |
| `induction sessions purge` | Remove all persisted inference data from sessions, pipeline artifacts, and batches. |  |
| `induction sessions inspect` | Replay a persisted chat session as an instant transcript. Use `--latest` to automatically select the most recently updated valid session. |  |
| `induction chain DEFINITION` | Run a validated pipeline chain. |  |
| `induction chain --validate DEFINITION` | Validate a chain and resolve all referenced pipelines without inference. |  |
| `induction chain --resume ID` | Resume the next incomplete stage of a chain. |  |
| `induction chain --inspect ID` | Inspect a persisted chain manifest. |  |
| `induction chain --list` | List chain executions, newest first. |  |
| `induction ui` | Preview console UI options. |  |
| `induction ui theme` | Preview console UI theme colors and styles. |  |

## Flags

`--help` (or `-h`) is available on every command. `--config` is a persistent
root flag, so it can be used with any command that reads the application
configuration.

### Global configuration

| Flag | Default | Description |
| --- | --- | --- |
| `--config FILE` | `induction.yaml` | Configuration file. |

### Pipeline chains (`induction chain`)

| Form | Description |
| --- | --- |
| `induction chain DEFINITION` | Execute stages sequentially. |
| `induction chain DEFINITION --non-interactive` | Execute with plain progress on stderr and pipeline output on stdout. |
| `induction chain --validate DEFINITION` | Strictly validate the chain and every referenced pipeline without inference, model loading, or session creation. |
| `induction chain --resume ID` | Resume the next incomplete stage using the definition recorded in the manifest. |
| `induction chain --inspect ID` | Print the persisted manifest without inference. |
| `induction chain --list` | Print executions newest first with ID, name, state, progress, and update time. |

Exactly one form is allowed. Chain IDs are generated safe filenames; arbitrary
paths are rejected. Chain manifests and locks live under
`.chain-executions/<id>/`. See [Pipeline chains](PIPELINE-CHAINS.md) for the
YAML contract, handoff modes, security warnings, recovery rules, and
troubleshooting.

### Direct inference (`induction`)

Interactive root invocations:

```bash
# Open the model selector, then wait for the first chat message.
induction

# Open the model selector, submit the prompt, and keep the chat open.
induction "Explain how transformers work"
```

The root command also accepts exactly one positional prompt with no explicitly
supplied flags, for example `induction "Hello!"`. It opens the existing model
selector, submits the prompt after the selected model is ready, and stays open
for follow-up questions. Quoting is recommended for multiword prompts and
shell metacharacters, but shell quote syntax cannot be inspected. Do not
combine this shortcut with flags; use the existing flag-based workflow for
advanced options. A prompt identical to a registered subcommand is resolved as
that subcommand instead.

These flags run inference when supplied directly to `induction`. `--pipeline`
selects a pipeline instead of direct inference. Request parameter flags override
the corresponding configured/model defaults when explicitly provided.

| Flag | Default | Description |
| --- | --- | --- |
| `--model ID` | empty | Model ID to use for inference. Required for direct inference; not required with `--pipeline`. |
| `--userPrompt TEXT` | empty | Initial user prompt. |
| `--systemPrompt TEXT` | empty | System prompt override. |
| `--responseFormat FORMAT` | empty | Response format: `text`, `json_object`, or `json_schema`. |
| `--jsonSchema JSON` | empty | Inline JSON schema object; requires a JSON response format. |
| `--image PATH` | empty | Local image path. |
| `--document PATH` | empty | Local PDF/document path. |
| `--documents DIR` | empty | Directory containing local PDF files. |
| `--pipeline PATH` | empty | Pipeline YAML path or explicit `postgres://NAME` configuration reference. |
| `--pipeline-model ID` | empty | Override ordinary generative pipeline steps with this model ID. |
| `--pipeline-decision-model ID` | empty | Override `decision:` and `classification:` pipeline steps with this decision-capable model ID. |
| `--temperature NUMBER` | `0` (unset) | Request temperature override. |
| `--top-p NUMBER` | `0` (unset) | Request top-p override. |
| `--top-k NUMBER` | `0` (unset) | Request top-k override. |
| `--max-tokens NUMBER` | `0` (unset) | Request maximum token override. |
| `--repeat-penalty NUMBER` | `0` (unset) | Request repeat-penalty override. |
| `--seed NUMBER` | `0` (unset) | Request seed override. |
| `--min-p NUMBER` | `0` (unset) | Request minimum-probability sampling threshold. |
| `--xtc-probability NUMBER` | `0` (unset) | Request XTC token-exclusion probability. |
| `--xtc-threshold NUMBER` | `0` (unset) | Request XTC probability threshold. |
| `--typical-p NUMBER` | `0` (unset) | Request typical sampling probability mass. |
| `--presence-penalty NUMBER` | `0` (unset) | Penalize tokens based on whether they have appeared. |
| `--frequency-penalty NUMBER` | `0` (unset) | Penalize tokens based on how often they have appeared. |
| `--repeat-last-n NUMBER` | `0` (unset) | Number of recent tokens considered by repeat-penalty sampling. |
| `--autosubmit` | `false` | Submit `--userPrompt` automatically. Requires a non-empty `--userPrompt`. |
| `--autoexit` | `false` | Exit after the automated response and session save. Requires `--autosubmit`. |
| `--usemcp` | `false` | Enable configured MCP servers for this direct inference. |

`--image` cannot be combined with `--document` or `--documents`; `--document`
and `--documents` cannot be combined. `--pipeline` cannot be combined with the
direct inference flags.

Direct inference and pipeline steps do not use configured MCP servers by
default. Use `--usemcp` for direct inference or set `usemcp: true` on an
individual pipeline step when that step should receive MCP tools.

### PostgreSQL pipeline utilities

The PostgreSQL inspection commands are read-only. The `syncPipelines`,
`addPipelines`, and `removePipelines` commands write through the configured
writer connection. All commands require an enabled
`configSources.postgres` block with either `connectionString` in the YAML or a
configured `connectionStringEnv` whose environment variable is set. Commands
fail before contacting PostgreSQL when the block is absent, disabled, or
missing connection settings. Passwords remain outside the YAML and are read
from PostgreSQL's normal `~/.pgpass` or `PGPASSFILE` lookup.

The write commands additionally require `writeConnectionString` and a role
with INSERT, UPDATE, and DELETE permission as applicable.

Examples:

```bash
induction --config induction.yaml postgresql check
induction --config induction.yaml postgresql listPipelines
induction --config induction.yaml postgresql showPipelines research
induction --config induction.yaml postgresql validatePipelines research
induction --config induction.yaml postgresql exportPipelines research --output /path/to/research.yaml
induction --config induction.yaml postgresql comparePipelines research --file /path/to/research.yaml
induction --config induction.yaml postgresql syncPipelines
induction --config induction.yaml postgresql addPipelines --pipeline pipelines/research.yaml
induction --config induction.yaml postgresql removePipelines
induction --config induction.yaml postgresql runPipelines
```

In `removePipelines`, select a row with Up/Down or the arrow keys, press
Enter, then confirm with `y` or cancel with `n`:

```text
> research (v3)
  cross-domain-research (v1)

Up/Down: select  Enter: remove  q/Esc: quit

Delete "research"? [y/N] y
```

`runPipelines` executes the selected remote pipeline through the same path as:

```bash
induction --pipeline postgres://research
```

`showPipelines` and `exportPipelines` preserve the exact database bytes,
including comments and final newlines. `comparePipelines` exits nonzero when
the local and database SHA-256 values differ.

`syncPipelines` reads only immediate YAML files in `pipelines/` by default. Each file's
filename stem becomes its database name. Existing names are updated only when
content differs; names not represented by local files are preserved. The
operation uses a transaction and requires a PostgreSQL role with INSERT and
UPDATE permission, unlike the runtime reader role. Configure that role in
`configSources.postgres.writeConnectionString`; the normal `connectionString`
continues to serve read-only commands.

`addPipelines` derives the remote name from the local filename stem and stores
the exact file bytes. It never overwrites an existing row. `removePipelines`
uses the read connection to populate its list and the write connection for
deletion; after a confirmed deletion it refreshes the list.

All request parameter flags are optional. An omitted flag is not included in
the inference request, so the model/server default is preserved. Explicit
values of `0` are sent when the flag is supplied.

### Pipeline generation (`induction pipeline generate`)

Exactly one of `--prompt` and `--prompt-file` is required. `--model` and
`--output` are also required.

| Flag | Default | Description |
| --- | --- | --- |
| `--model ID` | empty | Model ID used for planning and generated steps. |
| `--decision-model ID` | empty | Decision-capable model ID for generated `decision:` steps; defaults to `--model`. |
| `--prompt TEXT` | empty | Original user prompt. |
| `--prompt-file PATH` | empty | File containing the original user prompt. |
| `--output PATH` | empty | Output pipeline YAML path. |
| `--force` | `false` | Overwrite an existing output file. |
| `--validate` | `false` | Append a read-only final validation step. |

### PDF preview (`induction pdf preview`)

| Flag | Default | Description |
| --- | --- | --- |
| `--file PATH` | empty; required | Path to the PDF file. |

### Model manager (`induction models`)

All model-manager commands require `--beta`. The following persistent flags
are inherited by the `models` command and all its subcommands:

| Flag | Default | Description |
| --- | --- | --- |
| `--beta` | `false`; required | Acknowledge that this feature is in development. |
| `--models-path DIR` | empty | Directory used to store models. |
| `--search-results N` | `0` (configuration default applies) | Maximum search results. |
| `--preferred-provider NAME` | none | Preferred provider; repeat the flag to specify multiple providers. |

Additional model-manager command flags:

| Command | Flag | Default | Description |
| --- | --- | --- | --- |
| `models search` | `--json` | `false` | Write search results as JSON. |
| `models files` | `--json` | `false` | Write repository file results as JSON. |
| `models files` | `--all` | `false` | Show all repository files, including files normally filtered out. |
| `models download` | `--revision SHA` | empty (current revision) | Immutable repository revision to download from. |
| `models download` | `--yes` | `false`; required | Confirm the download. |
| `models list` | `--installed` | `false` | List installed models. Mutually exclusive with `--loaded`; one is required. |
| `models list` | `--loaded` | `false` | List currently loaded models. Mutually exclusive with `--installed`; one is required. |
| `models list` | `--json` | `false` | Write results as JSON. |
| `models details` | `--json` | `false` | Write model details as JSON; requires a `MODEL` argument. |
| `models inspect` | `--json` | `false` | Write inspection results as JSON. |
| `models verify` | `--json` | `false` | Write verification results as JSON; requires a `MODEL` argument. |
| `models remove` | `--yes` | `false` | Confirm removal; requires a `MODEL` argument. |
| `models update` | `--yes` | `false` | Confirm update; requires a `MODEL` argument. |
| `models mmproj` | `--yes` | `false` | Download all missing mmproj files without prompting. |
| `models mmproj` | `--json` | `false` | Write check results as JSON. |

### Hugging Face inspection workflows

The inspection commands use the existing `modelManager.huggingFaceToken`
setting, falling back to the `HF_TOKEN` environment behavior already used by
the model manager. They do not download model weights, execute repository
content, change presets, or mutate Hugging Face resources. `--json` writes a
schema-versioned envelope containing `data`, `sources`, and any `warnings`;
`--out FILE` additionally publishes the same envelope atomically. The default
revision is `main` and `--limit` is bounded to 500.

Model commands are registered under the existing beta-gated `models` group:

```bash
induction models card Qwen/Qwen2.5-7B-Instruct --json
induction models tree Qwen/Qwen2.5-7B-Instruct --revision main --json
induction models collections --owner Qwen --json
induction datasets search gsm8k --json
induction datasets view openai/gsm8k --config main --split test --length 20 --json
```

The direct Hub transport is context-bound, caps JSON responses, validates
repository identifiers, retries transient service failures at most twice, and
only sends the configured bearer token to the Hugging Face Hub origin. Dataset
viewer data is not an immutable revision contract; exports should retain the
returned source URL and retrieval timestamp. GGUF currently reports repository
metadata and explicitly warns when a file header has not been inspected.

Without `--yes`, `models remove` and `models update` use the interactive
interface. `models details` and `models verify` also use the interactive
interface unless `--json` is provided.

### Server and runtime JSON output

| Command | Flag | Default | Description |
| --- | --- | --- | --- |
| `induction server inspect` | `--json` | `false` | Write server inspection as JSON. |
| `induction runtime status` | `--json` | `false` | Write runtime model state as JSON. |
| `induction runtime load MODEL` | `--json` | `false` | Write the load result as JSON. |
| `induction runtime unload MODEL` | `--json` | `false` | Write the unload result as JSON. |
| `induction runtime switch MODEL` | `--json` | `false` | Write the switch result as JSON. |

## Complete command options and examples

The examples below show representative output. Values such as model names,
session IDs, ports, counts, and timestamps depend on the local workspace and
server state. All commands also accept `--help`; commands that access the
configured server or model manager additionally inherit the documented global
`--config` option.

### Discovery and maintenance commands

| Command | Options and flags | Example | Expected output |
| --- | --- | --- | --- |
| `induction help [COMMAND]` | No command-specific flags. | `induction help sessions inspect` | Cobra help text showing usage, flags, and inherited flags. |
| `induction list applicationTools` | No command-specific flags. | `induction list applicationTools` | One application-tool name and description per line. |
| `induction list commands` | No command-specific flags. | `induction list commands` | An indented command tree headed `Commands and Subcommands:`. |
| `induction dashboard generate` | No command-specific flags. | `induction dashboard generate` | `Dashboard generated: data/dashboard/dashboard.html` plus metrics, session, snapshot, model, and evaluation status lines. |
| `induction pdf preview` | `--file PATH` required. | `induction pdf preview --file report.pdf` | Extracted PDF text on stdout. |
| `induction ui theme` | No command-specific flags. | `induction ui theme` | A terminal preview of the available console theme styles. |

### Challenge commands

| Command | Options and flags | Example | Expected output |
| --- | --- | --- | --- |
| `induction challenges validate` | `--config PATH` (default `challenges/induction-challenge-reactor.yaml`). | `induction challenges validate --config challenges/induction-challenge-reactor.yaml` | `valid challenge "<id>" (<rounds> rounds, <actions> actions)`. |
| `induction run challenges` | `--challenge-config PATH` (default `challenges/induction-challenge-reactor.yaml`); `--models ID1,ID2`; `--host ADDRESS`; `--port PORT`; `--no-open`. | `induction run challenges --no-open` | `Challenge server listening at http://<host>:<port>`. With `--no-open`, also prints a browser instruction. |
| `induction run challenges fleet` | No command-specific flags. | `induction run challenges fleet` | `fleet run=<id> artifacts=<path>` followed by one ranking line per challenger model. |
| `induction run challenges replay` | `--run PATH` required; path to `trials/<model-hash>/<seed>/rounds.jsonl`. | `induction run challenges replay --run trials/model/0/rounds.jsonl` | `replay=<trial-id> frames=<count>`. |
| `induction run playground` | `--playground-config PATH` (default `playgrounds/induction-playground-01.yaml`); `--challenge ID`; `--host ADDRESS` (default `0.0.0.0`); `--port PORT` (default `8090`, `0` selects an ephemeral port); `--no-open`. | `induction run playground --challenge reactor --no-open` | `Playground listening at http://<host>:<port>` and, with `--no-open`, `Open the URL in a browser to start.` |
| `induction run sia` | No command-specific flags. | `induction run sia` | Evaluator progress from the SIA subprocess; writes `data/dashboard/sia.json`. This command is beta/work-in-progress but does not require `--beta`. |

### Runtime and server inspection

| Command | Options and flags | Example | Expected output |
| --- | --- | --- | --- |
| `induction server inspect` | `--json`. | `induction server inspect --json` | JSON server inspection containing endpoint, health, role, models, and loaded models. Without `--json`, a tabular `Server` report. |
| `induction runtime status` | `--json`. | `induction runtime status` | A `MODEL STATE FAILED` table. JSON returns the runtime status object. |
| `induction runtime load MODEL` | `--json`. | `induction runtime load Granite-4.1-4B-Q4_K_M` | `<Model> loaded in <duration>.` or a JSON runtime operation. |
| `induction runtime unload MODEL` | `--json`. | `induction runtime unload Granite-4.1-4B-Q4_K_M` | `<Model> unloaded in <duration>.` or a JSON runtime operation. |
| `induction runtime switch MODEL` | `--json`. | `induction runtime switch Granite-4.1-4B-Q4_K_M` | `Switched runtime to <model> in <duration>.` or a JSON runtime operation. |

### Persisted sessions

| Command | Options and flags | Example | Expected output |
| --- | --- | --- | --- |
| `induction sessions clean` | `--failed` also removes sessions with recorded failures. | `induction sessions clean --failed` | Counts for scanned, deleted, invalid, null-snapshot, empty, and failed sessions. |
| `induction sessions failed` | No command-specific flags. | `induction sessions failed` | One `<path>: <error>` line per failed session. |
| `induction sessions inspect` | `--session PATH`, or `--latest`; the two are mutually exclusive. | `induction sessions inspect --latest` | The selected session rendered as an instant transcript. `--latest` selects the most recently updated valid session. |
| `induction sessions purge` | No command-specific flags. **Destructive:** removes contents of `.sessions`, `.pipeline-artifacts`, and `.batches` while preserving the directories. | `induction sessions purge` | `Inference data purged: <entries> entries from <directories> directories`. |
| `induction sessions summarize` | `--json`. | `induction sessions summarize --json` | JSON containing storage, sessions, batches, artifacts, pipelines, model usage, failures, and reconciliation. Without `--json`, a human-readable operational summary. |

### Pipeline commands

| Command | Options and flags | Example | Expected output |
| --- | --- | --- | --- |
| `induction pipeline generate` | `--model ID` required; exactly one of `--prompt TEXT` and `--prompt-file PATH`; `--output PATH` required; `--decision-model ID`; `--force`; `--validate`. | `induction pipeline generate --model MODEL --prompt 'Analyze these files' --output pipelines/generated/task.yaml --validate` | A generated pipeline written to the output path, or a validation/error report. |
| `induction pipeline resolve TEMPLATE` | `--output PATH`; `--input-dir DIR`; `--output-dir DIR` (default `pipelines`); `--fit PATH` (default `data/.local/models/modelsFit.json`); `--objective balanced|reliability|latency|throughput`; `--dry-run`; `--json`; `--force`; `--strict`. | `induction pipeline resolve pipeline-templates/pipeline.image-text.yaml --dry-run --json` | A per-step resolution report. Without `--dry-run`, the resolved pipeline is written to `pipelines/` or `--output`. |
| `induction chain DEFINITION` | Positional chain definition; `--non-interactive`; alternatively one of `--validate`, `--resume ID`, `--inspect ID`, or `--list`. | `induction chain chains/example.yaml --non-interactive` | Stage progress and final chain status. `--validate` prints validation success; `--inspect` prints a manifest; `--list` prints executions newest first. |

Chain actions are mutually exclusive. `--resume ID` resumes the next
incomplete stage, `--inspect ID` prints a persisted manifest, and `--list`
lists chain executions. Chain state is stored under `.chain-executions/`.

### Model manager and Hugging Face commands (beta)

Every command under `induction models` is beta-gated and requires the explicit
`--beta` acknowledgement. The flag may be placed on the group or the
subcommand, for example `induction models --beta list --installed` or
`induction models list --beta --installed`. The `models` group also has the
alias `model-manager`.

All model commands inherit:

| Flag | Default | Meaning |
| --- | --- | --- |
| `--beta` | required | Acknowledge that the model-manager feature is in beta. |
| `--models-path DIR` | configuration | Override the model storage directory. |
| `--search-results N` | configuration | Override the maximum search result count. |
| `--preferred-provider NAME` | none | Preferred provider; repeatable. |

| Command | Additional options and flags | Example | Expected output |
| --- | --- | --- | --- |
| `induction models` | Optional initial query; inherited model-manager flags. | `induction models --beta granite` | Interactive model-manager UI. |
| `induction models search [QUERY]` | `--json`. | `induction models search --beta granite --json` | JSON search results, or interactive selection without `--json`. |
| `induction models files REPOSITORY` | `--json`; `--all`. | `induction models files --beta org/model --json` | Repository revision and file paths/sizes, or a JSON envelope. |
| `induction models download REPOSITORY FILE` | `--revision SHA`; `--yes` required. | `induction models download --beta --yes org/model model-Q4.gguf` | Downloaded installation manifest as JSON. |
| `induction models list` | Exactly one of `--installed` or `--loaded`; `--json`. | `induction models list --beta --installed` | Installed artifact paths or currently loaded model IDs. |
| `induction models details [MODEL]` | `--json`; JSON mode requires `MODEL`. | `induction models details --beta MODEL --json` | Installation details or an interactive details view. |
| `induction models inspect MODEL` | `--json`. | `induction models inspect --beta MODEL --json` | Model capability and runtime inspection data. |
| `induction models verify [MODEL]` | `--json`; JSON mode requires `MODEL`. | `induction models verify --beta MODEL --json` | Verification result, normally with status `VERIFIED`. |
| `induction models remove [MODEL]` | `--yes`; `MODEL` required with `--yes`. | `induction models remove --beta --yes MODEL` | Removed model ID. Without `--yes`, interactive confirmation. |
| `induction models update [MODEL]` | `--yes`; `MODEL` required with `--yes`. | `induction models update --beta --yes MODEL` | `CURRENT` or an updated installation manifest. |
| `induction models mmproj` | `--yes`; `--json`. | `induction models mmproj --beta --json` | Per-repository text-only/vision status, or JSON results. |
| `induction models refresh` | No command-specific flags. | `induction models refresh --beta` | `Refreshed data/.local/v1_models.json from <server>/v1/models.` |
| `induction models fit` | `--sessions-dir DIR` (default `.sessions`); `--output PATH` (default `data/.local/models/modelsFit.json`); `--objective balanced|reliability|latency|throughput`; `--min-observations N`; `--json`; `--quiet`. | `induction models fit --beta --objective balanced` | `Model-fit index written to ... (N shapes, N successful snapshots, N failed snapshots).` |
| `induction models redistribute` | `--pipelines-dir DIR` (default `pipelines`). | `induction models redistribute --beta` | Model/pipeline modality redistribution recommendations. |
| `induction models card REPOSITORY` | `--revision REV` (default `main`); `--limit N` (default `50`, max `500`); `--out PATH`; `--json`. | `induction models card --beta org/model --json` | Revision-pinned model-card metadata as JSON or a formatted report. |
| `induction models lineage REPOSITORY` | `--revision REV`; `--depth N` (default `2`, max `4`); `--max-nodes N` (default `100`, max `500`); `--direction` set to `ancestors`, `descendants`, or `both`; `--limit N`; `--out PATH`; `--json`. | `induction models lineage --beta org/model --direction ancestors --json` | Lineage graph metadata and warnings. |
| `induction models gguf REPOSITORY` | `--revision REV`; `--file PATH`; `--ctx N` (default `8192`); `--limit N`; `--out PATH`; `--json`. | `induction models gguf --beta org/model --file model.gguf --json` | GGUF/repository metadata and planning information. |
| `induction models evaluations REPOSITORY` | `--revision REV`; `--limit N`; `--out PATH`; `--json`. | `induction models evaluations --beta org/model --json` | Published evaluation metadata. |
| `induction models tree REPOSITORY` | `--revision REV`; `--recursive` (default true); `--expand`; `--limit N`; `--out PATH`; `--json`. | `induction models tree --beta org/model --recursive --json` | Repository tree entries and metadata. |
| `induction models collections [SLUG]` | `--owner NAME`; `--query TEXT`; `--revision REV`; `--limit N`; `--out PATH`; `--json`. | `induction models collections --beta --owner org --json` | Hugging Face collection records. |
| `induction models evals` | `--model ALIAS`; `--repo OWNER/NAME`; `--dry-run`; `--debug`; `--migrate-only`. | `induction models evals --beta --dry-run` | Evaluation synchronization progress and registry results. `--migrate-only` performs the local schema migration without network access. |

### Dataset commands

Dataset commands are not beta-gated. They use the configured Hugging Face
token when required and share the common `--revision`, `--limit`, `--out`, and
`--json` options where shown.

| Command | Options and flags | Example | Expected output |
| --- | --- | --- | --- |
| `induction datasets search [QUERY]` | `--query TEXT`; `--revision REV` (default `main`); `--limit N` (default `50`, max `500`); `--out PATH`; `--json`. | `induction datasets search gsm8k --json` | Dataset search records as JSON or a formatted result list. |
| `induction datasets view REPOSITORY` | `--config NAME` (default `main`); `--split NAME`; `--offset N` (default `0`); `--length N` (default `20`, max `100`); `--revision REV`; `--limit N`; `--out PATH`; `--json`. | `induction datasets view openai/gsm8k --split test --length 20 --json` | Selected dataset rows with source/revision metadata. |

### Direct inference output examples

```text
$ induction server inspect
Server
  Endpoint  http://127.0.0.1:8080
  Health    yes
  Role      model
  Models    3
  Loaded    1

$ induction runtime status
MODEL                                      STATE     FAILED
Granite-4.1-4B-Q4_K_M                     loaded    false

$ induction sessions inspect --latest
★ You: What is the current pipeline status?
✦ Assistant: The latest pipeline completed successfully.
```

When an operation fails, the command returns a non-zero exit status and writes
the diagnostic to stderr. Destructive model and session operations should be
run with explicit confirmation flags only after checking the target.
