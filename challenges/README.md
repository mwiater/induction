# Induction challenges

Challenges are declarative, turn-based simulations. Reactor is the first benchmark: two independent text-model-controlled reactors receive the same public scenario and choose one action per round. The browser and replay layers can consume the same typed snapshots; challenge rules never run in JavaScript.

## Validate

Build Induction as usual, then validate the canonical configuration before connecting a model:

```sh
induction challenges validate --config challenges/induction-challenge-reactor.yaml
```

The checked-in orchestration uses the shared `Clef-Flash-Q4_K_M` decision model, with separate challenger text models: `Granite-4.1-4B-Q4_K_M` for reactor A and `Agents-A1-Apex-35B-A3B-MTP-I-Quality` for reactor B. Assignments use the same endpoint/model shape as `playgrounds/induction-playground-01.yaml`. Validation is intentionally offline and rejects unknown YAML fields, duplicate keys, unsafe expressions, invalid bounds, missing `wait`, bad event schedules, and unsupported visual types.

The engine supports the generic state/rule/action contract and the existing Induction native SystemOne client. A client adapter records attempts and latency and never invents probabilities. The adapter is available to the eventual live runner; model discovery and lifecycle remain owned by Induction.

## Reactor rules

All reactor constants, actions, equations, events, scoring, metrics, and visual bindings live in `reactor.yaml`. The score is configured net worth minus the frozen initial net worth; survival is compared first, then score with a tolerance of `0.000001`. Resources may be fractional. Scenario seeds are `[42, 43, 44]` in the canonical tournament configuration; future fleet orchestration must use common seeds and exclude failed trials from rankings.

The canonical first `wait` result is throughput 1, ore 99, fuel 98, coolant 98, product 2, temperature 36.5, pressure 22, and score 8. This is a regression target for the full production rule implementation.

The deterministic reference-policy check runs 30 seeded variants. The current report is: greedy mean score `830.094319`, survival `100%`; safety-aware mean score `830.094319`, survival `100%`; seeded random mean score `301.226829`, survival `63.3%`; wait-only mean score `54.960000`, survival `0%`. These are synthetic operational comparisons, not scientific intelligence ratings. The reference test is `TestReferenceBenchmarkThirtySeeds`.

## Structure and limitations

`internal/challenges` contains the strict schema, safe expression interpreter, state/transition engine, observation serializer, browser server, trial runner, GBNF adapter, and SystemOne protocol-repair helper. Run two configured models through the existing Induction binary with:

```sh
./cmd/induction --config induction.yaml run challenges --challenge-config challenges/induction-challenge-reactor.yaml
```

Override the model IDs with `--models MODEL_A,MODEL_B`. `schema.md` documents the supported YAML surface and `future-challenges.md` records designs that are not implemented. Browser replay/fleet artifact orchestration remains a follow-up to the existing playground server integration.
The command prints the local URL and waits for the browser's **Start challenge** button before model discovery or inference begins. Round logs are streamed over SSE; the browser never computes gameplay state.

Each challenger text request uses a dynamically generated GBNF grammar containing only the legal action IDs for that round. If the challenger emits malformed/empty output, SystemOne classifies only whether a format-repair retry should occur; it never selects the reactor action. The same challenger model then receives one repaired retry. Helper use is logged with the helper model and outcome.

Run the common-seed fleet and derive pairwise rankings with:

```sh
go run ./cmd/induction --config induction.yaml run challenges fleet --challenge-config challenges/induction-challenge-reactor.yaml
```

Inspect a recorded trial without inference with:

```sh
go run ./cmd/induction run challenges replay --run .induction/challenges/<run-id>/trials/<model-hash>/<seed>/rounds.jsonl
```
