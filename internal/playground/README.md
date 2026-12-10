# Playground

Run the browser challenge with:

```sh
induction run playground --no-open
induction run playground --challenge cooperative-switches --port 8090
```

The normal orchestration file is [`../../playgrounds/induction-playground-01.yaml`](../../playgrounds/induction-playground-01.yaml). The maze-based Aurora Relay variant is [`../../playgrounds/induction-playground-02.yaml`](../../playgrounds/induction-playground-02.yaml), the package handoff variant is [`../../playgrounds/induction-playground-03.yaml`](../../playgrounds/induction-playground-03.yaml), Brass Works showcases keys, crates, switches, terrain, energy, and abilities, and Night Watch showcases limited visibility, radio range, patrol hazards, and timed cargo. Both assign vision-capable `Clef-Flash-Q4_K_M` to decisions and `Granite-4.1-4B-Q4_K_M` to communication for both agents. They select `induction.yaml`, the challenge, server bind, challenge properties, and role models. Every request uses the existing unload-others/load lifecycle before inference, supporting `max-models=1`.

API routes are `/api/v1/health`, `/api/v1/models`, `/api/v1/playground/bootstrap`, `/api/v1/inference`, `/api/v1/decision`, and `/api/v1/inference/cancel`. POST routes require the per-server `X-Induction-Playground-Token` header. The server accepts PNG data URLs in image content and does not accept file paths or remote URLs.

Tests: `GOCACHE=/tmp/induction-gocache go test ./...`. A real multimodal model run is not claimed until compatible models and a configured backend are available.
