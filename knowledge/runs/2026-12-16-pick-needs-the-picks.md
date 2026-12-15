# Run — 2026-12-16 — Keep cast S6 the server passes the lockpick refusal

Slice [rpg-project#1817](https://github.com/KirkDiggler/rpg-project/issues/1817) of story [rpg-project#1531](https://github.com/KirkDiggler/rpg-project/issues/1531). Base: `rpg-api` `dev` at [`50995b8d`](https://github.com/KirkDiggler/rpg-api/commit/50995b8d).

## Shipped

- Session v0.292.0 and encounter v0.340.0 pinned; `sdk.ErrLockNeedsThing` maps to `FailedPrecondition` beside `ErrLockNeedsKey` — [slice](https://github.com/KirkDiggler/rpg-project/issues/1817).
- Acceptance test on the pinned module's `a-pick-needs-the-picks-site`: a member holding the picks opens the door, a member holding nothing is refused — [slice](https://github.com/KirkDiggler/rpg-project/issues/1817).

## Decided

- The server holds no new copy of the rule: the engine's sentence passes through as the whole message, in the code a key-only lock gets — [slice](https://github.com/KirkDiggler/rpg-project/issues/1817).
- `doorApproachToProto` still drops `needs`, because no proto change is in this slice — [slice](https://github.com/KirkDiggler/rpg-project/issues/1817).

## Found

- Before the mapping, the refusal reached the player as `Internal` with the text `picking the lock on "..." needs the Lockpicks` — [slice](https://github.com/KirkDiggler/rpg-project/issues/1817).
- Pinning the two tags moved no other toolkit module's pin — [slice](https://github.com/KirkDiggler/rpg-project/issues/1817).

## Mistaken

- None observed — [slice](https://github.com/KirkDiggler/rpg-project/issues/1817).
