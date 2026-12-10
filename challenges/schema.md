# Challenge schema

Version `1` requires `metadata`, exactly two `models`, `simulation`, `variables`, `actions`, `scoring`, and the other top-level sections shown in `reactor.yaml`. Unknown fields and duplicate YAML keys fail before inference.

Variables are `number`, `integer`, or `boolean`, with `initial`, optional `min`, `max`, and `unit`. `derived` maps names to expressions. Expressions support literals, identifiers, parentheses, unary minus/not, arithmetic, comparisons, `&&`, `||`, `min`, `max`, `clamp`, `abs`, `floor`, `ceil`, and lazy `if(condition, yes, no)`. Division by zero, nonfinite values, type mismatches, and unsafe syntax fail.

Actions have an ID, label, boolean `when`, and atomic effects: `set`, `increment`, `decrement`, `enable`, `disable`, or `terminate`. Every config must provide `wait`. Rules use `on_start`, `on_round_start`, `on_action`, `on_round_end`, `on_interval`, `on_threshold`, or `on_end`; events use a round and effects. Bounds are checked after each transaction.

Visualization component types are container, processor, connection, gauge, progress_bar, numeric_display, status_indicator, line_chart, scoreboard, event_log, action_log, and leaderboard. Bindings must name a declared variable or derived value. Tournament seeds are deterministic scenario inputs, not pair-specific randomness. Artifact roots are resolved under the configured root and path traversal is rejected.

Visualization additionally accepts `theme`, `layout`, `animation`, and `effects`. Animation limits are `transition_ms`, `event_ms`, `max_particles_per_pipe`, `max_particles_per_scene`, and `reduced_motion`; effects use enumerated trigger/style metadata and target declared component IDs or `scene`. Components may declare `x`, `y`, `width`, `height`, `source`, `target`, `color`, `animation`, and `glow`. These fields control presentation only and are excluded from simulation decisions.

Orchestration fields mirror the playground: `backendConfig`, `challenge`, `server.host`, `server.port`, `server.noOpen`, `inference`, and two `models` assignments. Each assignment retains `decisionModel` as an optional helper and uses `challengerModel` as the scored text model, plus optional endpoint/UI labels.

`inference.challengerResponseFormat` and `inference.challengerJSONSchema` optionally request structured challenger output through the existing Induction `ChatRequest` fields. Reactor uses `json_schema` with one required `action` string. The schema may list all configured action IDs; the engine still filters against the round's legal action set after decoding. If the backend rejects structured output, the adapter falls back to the dynamic legal-action grammar and retains strict validation.

To add a challenge, copy the YAML shape, change only declarative state/actions/rules/events/layout, and run validation. A new primitive is needed only for semantics not expressible as bounded numeric rules or the listed effects.
