# Run — 2026-12-16 — Keep cast S9 the server judges a lock's tool and passes the refusal on

Slice [rpg-project#1828](https://github.com/KirkDiggler/rpg-project/issues/1828) of story [rpg-project#1531](https://github.com/KirkDiggler/rpg-project/issues/1531). Base: `rpg-api` `dev` at [`bb70cdac`](https://github.com/KirkDiggler/rpg-api/commit/bb70cdac).

## Shipped

- Session v0.293.0 and encounter v0.341.0 pinned; no other toolkit module's pin moved — [slice](https://github.com/KirkDiggler/rpg-project/issues/1828).
- `sessionworld.Load` and `sessionworld.ReadBack` hand `sdk.ToolNames()` beside `sdk.ConditionNames()`, so a lock's `tool:` is judged at publish and launch — [slice](https://github.com/KirkDiggler/rpg-project/issues/1828).
- `sdk.ErrLockNeedsTool` maps to `FailedPrecondition` in place of `ErrLockNeedsThing` — [slice](https://github.com/KirkDiggler/rpg-project/issues/1828).
- Acceptance tests on the pinned `a-lock-asks-for-its-tool-site` replace the pick-needs-the-picks ones; the castle's two tool locks write `thieves-tools` — [slice](https://github.com/KirkDiggler/rpg-project/issues/1828).

## Decided

- The read-back wire test's engine side now calls `sessionworld.ReadBack`, the server's own call, so both sides name tools the same way — [slice](https://github.com/KirkDiggler/rpg-project/issues/1828).

## Found

- Before the mapping, a member without the tool was refused as `Internal` with the engine's sentence `picking the lock on "..." needs Thieves' Tools` — [slice](https://github.com/KirkDiggler/rpg-project/issues/1828).
- Before `Tools` was passed, a lock naming `lockpiks` compiled — [slice](https://github.com/KirkDiggler/rpg-project/issues/1828).
- No test failed for a character picking a castle lock without thieves' tools; the one test that failed on the castle read-back said the tool by id where it now says it by name — [slice](https://github.com/KirkDiggler/rpg-project/issues/1828).

## Mistaken

- None observed — [slice](https://github.com/KirkDiggler/rpg-project/issues/1828).
