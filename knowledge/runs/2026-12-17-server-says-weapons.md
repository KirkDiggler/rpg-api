# Run — 2026-12-17 — Loot is the one call: the server says weapons

Slice [rpg-project#1848](https://github.com/KirkDiggler/rpg-project/issues/1848) of story [rpg-project#1824](https://github.com/KirkDiggler/rpg-project/issues/1824). Base: `rpg-api` `dev` at [`cee82dc4`](https://github.com/KirkDiggler/rpg-api/commit/cee82dc4aa9c30b7f00cf504547d3646c10229c8).

## Shipped

- Adopted encounter `v0.343.1` and session `v0.297.0`; renamed 68 weapon keys in 26 existing YAML files without changing their refs or order, and kept the server's compiled-site handoff — [slice branch](https://github.com/KirkDiggler/rpg-api/compare/dev...feat/server-says-weapons).
- Exercised publish and validate, stored-copy launch, authored and stock body loot, the witness stream, and the shipped keep's gate lieutenant grants — [slice branch](https://github.com/KirkDiggler/rpg-api/compare/dev...feat/server-says-weapons).

## Decided

- The toolkit owns the grants and the refusal wording; the server keeps the existing field-errors response for authoring and leaves the stored launch status alone, per the lead's ruling — [authoring contract gap](https://github.com/KirkDiggler/rpg-project/issues/1848#issuecomment-7795030427).

## Found

- The old pins accept `actions:` and reject `weapons:`; they leave the played looter's stock unchanged and seat no grants on `gate-lt`. The adopted pins reverse those results; the plain body remains empty and the witness stream still shows only the Loot act and clock tick — [slice branch](https://github.com/KirkDiggler/rpg-api/compare/dev...feat/server-says-weapons).
- A stored copy with `actions:` reaches the caller as `Internal` with the compiler's path and replacement sentence intact; the typed launch refusal remains open — [rpg-project#1837](https://github.com/KirkDiggler/rpg-project/issues/1837).
- Leaving `actions:` on the shipped castle blocks registry boot and fails `TestStartEncounter_BuildsAGenuineNewStackSession`; the original YAML was restored — [slice branch](https://github.com/KirkDiggler/rpg-api/compare/dev...feat/server-says-weapons).

## Mistaken

- The first probes used a legacy dialect with no templates, a non-catalogue guard ref, and a witness assertion that omitted the normal clock tick. The corrected probes used a template-capable site, a stock goblin, and the ordinary Loot-and-clock stream; then the red runs reached the intended assertions — [slice branch](https://github.com/KirkDiggler/rpg-api/compare/dev...feat/server-says-weapons).
