# Run — 2026-12-27 — Cast recovery

[API #1418](https://github.com/KirkDiggler/rpg-api/pull/1418) for [#1944](https://github.com/KirkDiggler/rpg-project/issues/1944). Base: `dev` at [`a6273341`](https://github.com/KirkDiggler/rpg-api/commit/a6273341), integrated through [`e54a8b57`](https://github.com/KirkDiggler/rpg-api/commit/e54a8b57).

## Shipped

- The API consumes encounter v0.349.1 for the cast-time sight refresh — [toolkit #3142](https://github.com/KirkDiggler/rpg-toolkit/pull/3142).

## Decided

- Preserve the distinction between Turn and sight instead of modifying the server projection — [stale current sight](https://github.com/KirkDiggler/rpg-project/issues/1944).

## Found

- Healing Word returned both UP in Turn and UP in the cleric’s current sight without another action — [walk](https://github.com/KirkDiggler/rpg-dnd5e-web/issues/1648#issuecomment-8140665071).

## Mistaken

- The initial make test command exceeded its time budget; the complete retry passed with a longer timeout — [verification](https://github.com/KirkDiggler/rpg-dnd5e-web/issues/1648#issuecomment-8140665071).
