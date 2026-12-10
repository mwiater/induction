# Reactor spectator experience

`induction run challenges` starts the embedded spectator server. The server is
idle until **Start challenge** is pressed; browser animation never calls model
inference and never mutates authoritative state.

## Transport and replay

`GET /api/challenge` returns sanitized model/layout metadata. `GET /api/state`
returns status, current immutable state projections, logs, and results.
`GET /api/events` is an SSE stream of committed round messages.
`GET /api/results` returns final status/results. `GET /api/replay?model=ID`
returns recorded frames, or `&round=N` returns one frame. `POST /api/start`
starts once; `POST /api/stop` cancels the active run. Replaying recorded frames
does not call inference.

The renderer is SVG-first: two equal industrial bays, procedural tanks/pipes,
reactor cores, gauges, action/status text, responsive stacking, keyboard-safe
buttons, and reduced-motion CSS. It uses the YAML visual registry and generic
resource bindings. The current compact scene is intentionally dependency-free;
particle paths and transient effect pools can be extended through the declared
connection/effect schema without changing engine code.

Fleet artifacts use a hashed model directory and contain `manifest.json`,
`trials/<model-hash>/<seed>/rounds.jsonl`, trial summaries, `pairwise.json`,
and `rankings.json`. `CacheKey` includes the serialized effective config,
model/fingerprint/settings, seed, repeat, and schema version. Keep artifact
directories for audit/replay; there is no automatic retention deletion.

All renderer labels use text content, no external assets or CDN, and visual
configuration is validated before inference. The SVG is a read-only projection:
score, resource, warning, failure, and result states must come from committed
snapshots. Decorative rotation is disabled when throughput is zero or reduced
motion is requested.
