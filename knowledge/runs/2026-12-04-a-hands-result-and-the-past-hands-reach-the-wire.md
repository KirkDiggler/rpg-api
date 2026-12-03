# Run — 2026-12-04 — a hand's result and the sitting's past hands reach the wire (api)

Slice R3 of [rpg-project#1513](https://github.com/KirkDiggler/rpg-project/issues/1513), with [rpg-project#1505](https://github.com/KirkDiggler/rpg-project/issues/1505) folded in. Base: `rpg-api` `dev` at `a6355f61`.

## Shipped

- Pins: `rulebooks/dnd5e` v0.261.1 to v0.264.0, protos `gen/go` to the commit of `v0.1.302` (`2dfac833`); session and encounter stay at dev's — [rpg-project#1513](https://github.com/KirkDiggler/rpg-project/issues/1513).
- `tableconv` maps `Last` and `Past` through `handResultToProto`, with three conversion tests; the acceptance walk asserts `last_hand` after the keep, a second `ListTables` with the same `last_hand` and one past hand, and each step's table; two #1505 refusal tests and a zero seat purse for a player — [rpg-project#1505](https://github.com/KirkDiggler/rpg-project/issues/1505).

## Found

- `GameTableToProto` returned before any result could be set when no hand was open; the result is set ahead of that return, and a `TableMove` response carries `past_hands` because it is a read — [facts comment](https://github.com/KirkDiggler/rpg-project/issues/1513).
