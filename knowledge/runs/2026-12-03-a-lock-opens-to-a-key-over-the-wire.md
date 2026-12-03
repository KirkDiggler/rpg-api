# Run — 2026-12-03 — a lock that opens to a key reaches the player, the server (api)

Slice [rpg-project#1482](https://github.com/KirkDiggler/rpg-project/issues/1482) of story [rpg-project#1448](https://github.com/KirkDiggler/rpg-project/issues/1448). Base: `rpg-api` `dev` at `71741a4d`.

## Shipped

- Pins: encounter v0.296.0 to v0.297.0, session v0.245.0 to v0.246.0, the protos generated module to `…20261203014346-a1ad6a07488f` (v0.1.299); `go mod tidy` moved nothing else — [rpg-project#1482](https://github.com/KirkDiggler/rpg-project/issues/1482).
- `Key` is copied through both approach converters, the door act converter and the Unlock handler (`UnlockResponse.key`); `ErrLockNeedsKey` joins `ErrLockWorked` in the FAILED_PRECONDITION arm — [rpg-project#1482](https://github.com/KirkDiggler/rpg-project/issues/1482).
- Five acceptance tests on the session module's own key-lock site and three converter unit tests — [rpg-project#1482](https://github.com/KirkDiggler/rpg-project/issues/1482).

## Decided

- The gate is reached by a four-cell walk between the two guards to the cell below its doorway, since it is out of range from the party's seat — [facts comment](https://github.com/KirkDiggler/rpg-project/issues/1482#issuecomment-7364770206).
- A key-opened door is recognised in the answer by its `key` and in bob's story by a door act with a key and no roll — [facts comment](https://github.com/KirkDiggler/rpg-project/issues/1482#issuecomment-7364770206).

## Found

- At the new pins before the change a key-only lock's refusal was `codes.Internal` with its sentence, and a key way crossed the wire as an empty approach — [facts comment](https://github.com/KirkDiggler/rpg-project/issues/1482#issuecomment-7364770206).
- Door ids on the wire carry the site key as a prefix (`<site>/<door>`) — [facts comment](https://github.com/KirkDiggler/rpg-project/issues/1482#issuecomment-7364770206).
- An unknown key item is told at validation at its own path, with the declared items named — [facts comment](https://github.com/KirkDiggler/rpg-project/issues/1482#issuecomment-7364770206).

## Mistaken

- none observed — [rpg-project#1482](https://github.com/KirkDiggler/rpg-project/issues/1482).
