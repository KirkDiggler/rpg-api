# Run — 2026-12-03 — a table step read from a run reaches the wire (api)

Carved out of the table games server slice ([rpg-project#1458](https://github.com/KirkDiggler/rpg-project/issues/1458)) so the act conversion can merge ahead of the handlers. Base: `rpg-api` `dev` at `34af6538`.

## Shipped

- The `table_step` act body with its 13 kinds, `tableconv.GameTableToProto`, their tests, and the pins (session v0.250.1, encounter v0.301.0, `rulebooks/dnd5e` v0.261.1, `play/tablegame` v0.1.0, protos `gen/go` at `6443bf7d`) — [rpg-api#1335](https://github.com/KirkDiggler/rpg-api/pull/1335).
