# Run — 2026-12-20 — Resume interrupted crossings

## Shipped

- Adopted the encounter and session fixes without changing any RPC handlers — [#1415](https://github.com/KirkDiggler/rpg-api/pull/1415).

## Decided

- Keep placement and participation policy in the toolkit; every API verb must reload the same saved encounter — [#1922](https://github.com/KirkDiggler/rpg-project/issues/1922).

## Found

- The server returned placement errors on both clients after EndTurn succeeded because the following reads reconstructed the same blocked cell — [castle evidence](https://github.com/KirkDiggler/rpg-project/issues/1922).

## Mistaken

- None observed — [#1415](https://github.com/KirkDiggler/rpg-api/pull/1415).
