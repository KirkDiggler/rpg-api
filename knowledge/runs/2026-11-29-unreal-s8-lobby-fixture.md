# Run — 2026-11-29 — Unreal S8 lobby fixture

Slice [rpg-project#1324](https://github.com/KirkDiggler/rpg-project/issues/1324) of story [rpg-project#1237](https://github.com/KirkDiggler/rpg-project/issues/1237). Base: `rpg-api` `dev` at [`15b55b3e`](https://github.com/KirkDiggler/rpg-api/commit/15b55b3e93d76aad484295e61fbb4e85476f217c).

## Shipped

- The Unreal spike serves Lobby and Character with the integration stack's handlers; Dev dungeon calls resolve the fixture world, and a new lobby can start the castle — [PR A scope](https://github.com/KirkDiggler/rpg-project/issues/1324#4-path).
- `TestUESpikeServesLobbyAndCharacters` exercises draft, finalization, list, lobby, dungeon picker, ready, start, seat and castle atlas over TCP — [PR A scope](https://github.com/KirkDiggler/rpg-project/issues/1324#4-path).

## Decided

- Expose the existing castle lobby stack and preserve the pre-seated scenarios; keep the trusted world at the auth boundary, not in request parameters — [PR A scope](https://github.com/KirkDiggler/rpg-project/issues/1324#4-path).

## Found

- The live `player-alice` call asks `GetSeat` for `character_1` and receives only `session=castle_2`, matching `StartEncounter`; its atlas has 128 cells — [seat contract discrepancy](https://github.com/KirkDiggler/rpg-project/issues/1324#issuecomment-7248807143).
- `ValidateDraft` is a served stub; the client-side engine-validation flow still needs a ruling, and the fixture leaves it untouched — [validation gap](https://github.com/KirkDiggler/rpg-project/issues/1324#issuecomment-7248851685).

## Mistaken

- None observed — [prerequisite check](https://github.com/KirkDiggler/rpg-project/issues/1324#issuecomment-7248806936).
