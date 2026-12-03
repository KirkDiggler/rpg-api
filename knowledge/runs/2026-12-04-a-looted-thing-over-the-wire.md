# Run — 2026-12-04 — a held thing taken by loot reaches everyone who saw it, the server (api)

Slice [rpg-project#1519](https://github.com/KirkDiggler/rpg-project/issues/1519) of story [rpg-project#1448](https://github.com/KirkDiggler/rpg-project/issues/1448). Base: `rpg-api` `dev` at `eca50a80`.

## Shipped

- Pins: encounter v0.302.0 to v0.304.0, session v0.251.0 to v0.253.0; `go mod tidy` moved nothing else — [rpg-project#1519](https://github.com/KirkDiggler/rpg-project/issues/1519).
- Two acceptance tests on the session module's lieutenant's-cloak site, read as test data and changed in the test so the lieutenant holds a brass key: a felled and looted lieutenant gives the looter and a witness a hold act `from` the lieutenant beside the loot's own act, and a body holding nothing gives no hold act beside it — [rpg-project#1519](https://github.com/KirkDiggler/rpg-project/issues/1519).

## Decided

- The felling is the Attack RPC on a decided critical hit (the harness's high faces) against the lieutenant as the site authors him (2d8, 9 hit points), then the Loot RPC; nothing is written to a stored value (Amendment 1), and without the decided dice the loot is refused as "member is not down"; the whole test takes 0.06 s — [facts comment](https://github.com/KirkDiggler/rpg-project/issues/1519#issuecomment-7389649681).
- Test 2 (the looter opens the key's lock) is left out: the site has no locked door and adding one would be authoring a door — [facts comment](https://github.com/KirkDiggler/rpg-project/issues/1519#issuecomment-7389649681).

## Found

- No existing test fails at the new pins, and nothing of the table-games story fails — [facts comment](https://github.com/KirkDiggler/rpg-project/issues/1519#issuecomment-7389649681).
- At the old pins the looted key reaches no hold act at all: test 1 sees an empty list — [facts comment](https://github.com/KirkDiggler/rpg-project/issues/1519#issuecomment-7389649681).

## Mistaken

- none observed — [rpg-project#1519](https://github.com/KirkDiggler/rpg-project/issues/1519).
