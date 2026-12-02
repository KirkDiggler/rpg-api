# Run — 2026-12-03 — a sum that is not coins is told to its author (api)

Slice [rpg-project#1461](https://github.com/KirkDiggler/rpg-project/issues/1461) of story [rpg-project#1448](https://github.com/KirkDiggler/rpg-project/issues/1448). Base: `rpg-api` `dev` at `235e5e41`.

## Shipped

- The lobby's start maps a launch refused for unknown content to `NotFound` with the engine's sentence whole, the status the session's own mapping gives it, instead of the default `Internal` — [rpg-project#1461](https://github.com/KirkDiggler/rpg-project/issues/1461).
- The authoring check reports a bad coin amount like its other content refusals, on `validate_only` and on a real put, on no path with the session's message naming the line and the amount — [rpg-project#1461](https://github.com/KirkDiggler/rpg-project/issues/1461).
- Three acceptance tests (the lobby handler's start, the authoring handler's validate and put, a site with `5 gp` validating and launching) and two unit tests on `lobbyStatusError` — [rpg-project#1461](https://github.com/KirkDiggler/rpg-project/issues/1461).

## Decided

- `ErrUnknownContent` is `NotFound` in the lobby, as in `sdkerr`, because the issue asks for the same status the session mapping uses; the message is the error text whole — [facts comment](https://github.com/KirkDiggler/rpg-project/issues/1461#issuecomment-7361953648).
- The coin refusal is reported on no path: the compiled site does not know the line's place in the file, the way an unplaceable activation is reported — [facts comment](https://github.com/KirkDiggler/rpg-project/issues/1461#issuecomment-7361953648).
- Test 1 hands the lobby the compiled site through a stub registry: after this change the real registry refuses a bad coin site at `Get`, before any launch — [facts comment](https://github.com/KirkDiggler/rpg-project/issues/1461#issuecomment-7361953648).

## Found

- No other launch-time content refusal was skipped at validation: statuses, items and activations were read, only coins was not — [facts comment](https://github.com/KirkDiggler/rpg-project/issues/1461#issuecomment-7361953648).
- A stored site that no longer compiles fails at `storeRegistry.Get` with an error `lobbyStatusError` does not know either (default `Internal`); reported, not fixed — [facts comment](https://github.com/KirkDiggler/rpg-project/issues/1461#issuecomment-7361953648).

## Mistaken

- none observed — [rpg-project#1461](https://github.com/KirkDiggler/rpg-project/issues/1461).
