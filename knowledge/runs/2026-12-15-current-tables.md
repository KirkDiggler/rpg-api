# Run — 2026-12-15 — Alive, not lagging: current tables

Slice [#1810](https://github.com/KirkDiggler/rpg-project/issues/1810) of [#879](https://github.com/KirkDiggler/rpg-project/issues/879). Base: [API dev](https://github.com/KirkDiggler/rpg-api/commit/9d3aff3e).

## Shipped

- The authenticated table list uses the existing current checkpoint capability for empty and occupied tables — [provider](https://github.com/KirkDiggler/rpg-toolkit/pull/3059).

## Decided

- Exercise empty, visible, hidden and dealt tables at the handler · options: rely on the keep alone or measure across distinct seats · because: the benchmark fighter sees no table and cannot prove a seated member and a bystander receive their own views — [contract](https://github.com/KirkDiggler/rpg-project/issues/1810).

## Found

- At 150 waits the ten-read replay fetches no story segments but still makes 20 HGETALL calls for 4.89 MB total Redis output — [measurements](https://github.com/KirkDiggler/rpg-project/issues/1810#issuecomment-7748366503).

## Mistaken

- None observed — [checks](https://github.com/KirkDiggler/rpg-project/issues/1810).
