# Run — 2026-12-03 — a given item or coins reaches the player, the server pins it (api)

Slice [rpg-project#1460](https://github.com/KirkDiggler/rpg-project/issues/1460) of story [rpg-project#1448](https://github.com/KirkDiggler/rpg-project/issues/1448). Base: `rpg-api` `dev` at `8c8ee17c`.

## Shipped

- Pins: `rulebooks/dnd5e` v0.260.0 to v0.260.1, encounter v0.293.0 to v0.294.0, session v0.243.0 to v0.244.0; `go mod tidy` moved nothing else — [rpg-project#1460](https://github.com/KirkDiggler/rpg-project/issues/1460).
- Four acceptance tests on the session module's own small giving site, read from the pinned module as test data: the key reaches the one who asked and no one else, coins raise the wallet once, the v1alpha1 inventory message says the key by id, quantity one and name, and a bad coin unit refuses the launch readably — [rpg-project#1460](https://github.com/KirkDiggler/rpg-project/issues/1460).

## Decided

- Test 4 launches through the session Manager and maps the refusal with `sdkerr.StatusErrorFor`, because the server has no Launch RPC on the session service; the lobby's start is the real route and is reported as a gap — [facts comment](https://github.com/KirkDiggler/rpg-project/issues/1460#issuecomment-7361367277).
- The given key's v2 row is found by its custom ref and name, since the given row's id is the site's id plus a stamp ("brass-key-<hash>") — [rpg-project#1460](https://github.com/KirkDiggler/rpg-project/issues/1460).
- No production change: the session's refusal already maps to NOT_FOUND with its sentence through `sdkerr` — [facts comment](https://github.com/KirkDiggler/rpg-project/issues/1460#issuecomment-7361367277).

## Found

- The lobby's start returns `codes.Internal` for a launch refused for unknown content (no arm in `lobbyStatusError`) — [gap](https://github.com/KirkDiggler/rpg-project/issues/1460#issuecomment-7361367277).
- The authoring check (`contentRefusals`) never reads the content check's coin refusals, so an author is told about `coins: 5 zz` only at launch — [facts comment](https://github.com/KirkDiggler/rpg-project/issues/1460#issuecomment-7361367277).
- The session store is the fenced save: a verb's sheets and its world land in one script — [facts comment](https://github.com/KirkDiggler/rpg-project/issues/1460#issuecomment-7361367277).

## Mistaken

- none observed — [rpg-project#1460](https://github.com/KirkDiggler/rpg-project/issues/1460).
