# Run — 2026-12-02 — the member is asked, the table is not S3 the server pins the engine where only the asked member waits

Slice [rpg-project#1403](https://github.com/KirkDiggler/rpg-project/issues/1403) of story [rpg-project#989](https://github.com/KirkDiggler/rpg-project/issues/989). Base: `rpg-api` `dev` at [`e95da5e2`](https://github.com/KirkDiggler/rpg-api/commit/e95da5e2).

## Shipped

- Pins moved to encounter v0.284.0 and session v0.240.0, plus one gate-site acceptance test where a free-roam check pauses on bob's Guidance die — [rpg-project#1403](https://github.com/KirkDiggler/rpg-project/issues/1403).

## Decided

- The new test rides on the gate site with the existing `guided` helper rather than a new site, because that site already gives a free-roam check a roll pause — [rpg-project#1403](https://github.com/KirkDiggler/rpg-project/issues/1403).

## Found

- No production file moves: every freeze mapping (`ErrWindowOpen`, `ShortfallWindowOpen`, roll-window clock marks) is a pure sentinel mapping and the two combat `requireFrozenRows` tests pass unedited — [Rests-on comment](https://github.com/KirkDiggler/rpg-project/issues/1403#issuecomment-7329392073).
- The `guided=true` branch of `admittedWithBobComingUp` had no caller before this slice — [rpg-project#1403](https://github.com/KirkDiggler/rpg-project/issues/1403).

## Mistaken

- none observed — [rpg-project#1403](https://github.com/KirkDiggler/rpg-project/issues/1403).
