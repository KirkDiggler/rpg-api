# Run — 2026-12-31 — personal Story effect endings

## Shipped

- Retain recipient Story assertions for the concentration save and short rest explaining effect endings — [slice](https://github.com/KirkDiggler/rpg-api/issues/1434).

## Decided

- Assert the owner's rest totals, not the observer's private balances, as directed — [slice](https://github.com/KirkDiggler/rpg-api/issues/1434).
- Keep the guard saves nested in the cast distinct from the owner's standalone damage save and Cast's persistence response — [slice](https://github.com/KirkDiggler/rpg-api/issues/1434).

## Found

- Alice and Bob both received the RestAct and its same-ID condition removal; Bob also received Alice's balances in this fixture, not a disclosure requirement — [slice](https://github.com/KirkDiggler/rpg-api/issues/1434).
- In both-fail controls the first guard save is in CastAct and the second guard save appears in the same cast's following ActivateAct; both are delivered, so the two-CastResult check is limited to the split case while concentration checks cover both — [existing provider issue](https://github.com/KirkDiggler/rpg-toolkit/issues/2102).
- Temporary filtered-delivery mutations independently removed the cast, standalone save, concentration end, Baned removal, RestAct and rested removal; each made its scoped acceptance test fail — [slice](https://github.com/KirkDiggler/rpg-api/issues/1434).

## Mistaken

- A later full `make test` reached Go's 10-minute session-package deadline while tests continued; a process-local `GOFLAGS=-timeout=20m` retry passed without changing settings — [slice](https://github.com/KirkDiggler/rpg-api/issues/1434).
- The first full test run exposed my split-save assertion mistakenly applied to both-fail controls, whose cast delivery segments differ; narrowed the nested-CastResult assertion to split cases and kept standalone concentration checks for all four cases — [slice](https://github.com/KirkDiggler/rpg-api/issues/1434).
