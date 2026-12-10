# Induction Playground implementation status

This branch implements the browser playground MVP around the checked-out Induction APIs.

- [x] Phase 0 audit: CLI is `internal/cli/run.go`; inference entry points are `Client.GenerateSnapshot`, `Infer`, `ListModelCatalog`; multimodal messages use `ContentPart`; native System-1 uses `DecisionConfig{Endpoint: "systemone"}`. Baseline `GOCACHE=/tmp/induction-gocache go test ./...` reaches existing tests; the sandbox denies IPv6 listeners in `internal/core/api_test.go`.
- [x] Phase 1 command/server: `command.go` equivalent is in `internal/cli/run.go`; routes and `0.0.0.0` server binding are in `server.go`.
- [x] Phase 2 YAML: the three files under `playgrounds/` are configuration sources; `config.go` performs bounded strict decoding, duplicate-key detection, version, dimensions, colors, IDs, entity types and screenshot validation.
- [x] Phase 3 API/SDK: health, models, bootstrap, inference, decision, log and cancellation routes; `web/induction.js` provides the browser adapter. Each playground YAML supplies role assignments and requests validate them.
- [x] Phase 4 engine: deterministic action validation, turns, collisions, predicates, events, scoring and replay are in `web/engine.js`.
- [ ] Phase 5-8: full renderer/controller, browser E2E harness and a real multimodal model run remain to be completed. The current page is a minimal embedded harness and does not claim MVP completion.
- [x] Phase 9 documentation: quick-start and contract notes are in `README.md`.

Known limitations: model IDs are explicitly configured in the playground YAML files and are not silently auto-selected; histories/session persistence and the complete canvas controller still need integration. Every inference request uses the existing `SwitchModel` unload-others/load lifecycle for `max-models=1` backends.
