# Induction Playground

The playground is an experimental browser challenge runner. It serves a
HTTP page bound to all IPv4 interfaces and uses the configured Induction backend for model
discovery, System-1 decisions, multimodal generation, model loading, and
telemetry.

## Configuration

The playground uses separate orchestration files in [`playgrounds/`](../playgrounds/): [`induction-playground-01.yaml`](../playgrounds/induction-playground-01.yaml) is the normal challenge, [`induction-playground-02.yaml`](../playgrounds/induction-playground-02.yaml) is the maze-based Aurora Relay variant, [`induction-playground-03.yaml`](../playgrounds/induction-playground-03.yaml) is the package handoff challenge, [`induction-playground-04.yaml`](../playgrounds/induction-playground-04.yaml) is the Brass Works mechanics showcase, and [`induction-playground-05.yaml`](../playgrounds/induction-playground-05.yaml) is the Night Watch visibility/patrol challenge.
It selects the backend config, challenge ID, server bind/port, challenge
properties, and decision/communication model for each agent. All challenges
are defined under `challenges` in this file.
The checked-in assignments use vision-capable `Clef-Flash-Q4_K_M` for
decisions for both agents.
Challenger 1 uses `Qwen-3.5-9B-MTP-General-Q4_K_M` (UI name
`Qwen-3.5-9B`) for text output and vision analysis. Challenger 2 uses
`Granite-4.1-4B-Q4_K_M` (UI name `Granite-4.1-4B`) for text output and
vision analysis.

Communication requests explicitly disable model thinking so the configured
text-generation models produce their coordination message in the response
content rather than leaving only hidden/reasoning output.

`playgrounds/induction-playground-01.yaml` also sets a moderate
`percentCommunicationChance`. Routine movement can remain silent; communication
is favored when a decision explicitly selects speaking or when coordination is
useful.

## Run it

From the repository root, make sure `induction.yaml` exists and points at a
running compatible Induction/llama.cpp backend. Then run:

```sh
GOCACHE=/tmp/induction-gocache go run ./cmd/induction \
  --config induction.yaml run playground --playground-config playgrounds/induction-playground-01.yaml --no-open
```

The installed-command equivalent is:

```sh
induction --config induction.yaml run playground --playground-config playgrounds/induction-playground-01.yaml --no-open
```

The default bind address is `0.0.0.0:8090`. Open `http://127.0.0.1:8090` on
the same machine, or use the host machine's reachable IP address from another
device. The command also accepts:

```text
--challenge ID            Select a challenge from that file.
--playground-config PATH  Load orchestration/model settings (default playgrounds/induction-playground-01.yaml).
--host HOST               HTTP bind address; must be 0.0.0.0.
--port PORT               HTTP port; defaults to 8090 in `playgrounds/induction-playground-01.yaml`.
--no-open                 Suppress browser-opening behavior.
```

For example:

```sh
induction --config induction.yaml run playground \
  --challenge cooperative-switches \
  --port 8090 --no-open
```

The selected challenge YAML is validated before the HTTP listener starts. The configuration must
contain exactly two agents, a screenshot-enabled observation section, valid
grid dimensions/colors, supported objects/actions, and bounded inference and
communication settings. See the reference schema at
[`internal/playground/challenges.schema.json`](../internal/playground/challenges.schema.json).

## Backend, models, and max-models=1

The command reads the backend endpoint from `induction.yaml`. A configured
backend and compatible models are required for actual inference. The current
server exposes `/api/v1/models`; `playgrounds/induction-playground-01.yaml` assigns each agent's
decision and communication model. Before every request, the playground calls
the existing `Client.SwitchModel(..., WithUnloadOthers(true))`, then uses the
existing `GenerateSnapshot` path. This explicitly unloads the previous model
and loads the requested one, so backends configured with `max-models=1` are
supported.

## HTTP surface

The page and browser SDK use these routes:

```text
GET  /api/v1/health
GET  /api/v1/models
GET  /api/v1/playground/bootstrap
POST /api/v1/inference
POST /api/v1/decision
POST /api/v1/inference/cancel
```

POST requests require the per-server
`X-Induction-Playground-Token` header. The server binds to `0.0.0.0` and does
not accept arbitrary image file paths or remote image URLs.

## What is implemented

- CLI registration and loopback server lifecycle.
- Bounded strict YAML decoding with duplicate-key detection and semantic
  validation.
- Embedded default challenge and challenge selection flags.
- Health, model discovery, bootstrap, inference, decision, and cancellation
  endpoints.
- Browser SDK request scaffolding for text, image, decision, cancellation,
  timeout, and error handling.
- Deterministic JavaScript engine primitives for state, movement, collisions,
  predicates, events, scoring, and replay.
- Basic package tests and CLI help validation.

## Unfinished items

The implementation is not yet the complete MVP described in
`.local/PLAYGROUND-IMPLEMENTATION-GUIDE.md`.

1. The embedded page is currently a minimal harness. A complete responsive UI,
   canvas renderer, speech bubbles, transcript, action log, controls, terminal
   overlay, export, and replay UI still need to be integrated.
2. The controller/turn scheduler is unfinished. It must alternate two agents,
   capture a PNG and textual state for every decision, make a second request
   only for speaking turns, guard against stale responses, and support pause,
   step, stop, reset, and communication-only retry.
3. Model assignment is unfinished. The server needs verified capability-aware
   selectors for each agent's System-1 decision and generative communication
   roles, with no silent text-only fallback.
4. Session/history isolation and complete persistence/metrics mapping still
   need integration with the existing Induction session behavior.
5. The server still needs the guide's complete security and resource checks:
   Host/origin validation, PNG signature/dimension validation, model allowlists,
   prompt/schema bounds, and complete active-request cancellation behavior.
6. YAML validation needs the remaining contract checks, including full
   predicate/effect unions, entity overlap/blocking rules, finite-number and
   rectangle checks, defaults/limits, and synchronized schema coverage.
7. Deterministic tests for the full reference solution, failure, cancellation,
   invalid actions, alternate YAML challenge, replay equality, and scoring are
   still needed.
8. Browser E2E tests are still needed to assert actual canvas pixels, PNG
   delivery, alternating identities, silent versus speaking request counts,
   cancellation, reset, and terminal behavior.
9. A real multimodal integration run has not been performed. Until that is
   exercised and recorded, the playground cannot be called MVP-complete.

## Tests

Focused tests:

```sh
GOCACHE=/tmp/induction-gocache go test ./internal/cli ./internal/playground
node --check internal/playground/web/engine.js
node --check internal/playground/web/induction.js
```

The full suite can be run with:

```sh
GOCACHE=/tmp/induction-gocache go test ./...
```

In the managed sandbox, an existing core test may fail before executing its
assertions because `httptest` attempts to bind an IPv6 loopback listener and
the sandbox denies that operation. This is recorded in
[`internal/playground/IMPLEMENTATION-STATUS.md`](../internal/playground/IMPLEMENTATION-STATUS.md).
