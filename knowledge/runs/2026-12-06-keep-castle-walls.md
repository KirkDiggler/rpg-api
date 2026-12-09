# Run — 2026-12-06 — Keep castle walls

Content refresh under [rpg-project#1531](https://github.com/KirkDiggler/rpg-project/issues/1531). Base: `rpg-api` `dev` at [`a86782c5`](https://github.com/KirkDiggler/rpg-api/commit/a86782c5).

## Shipped

- Prepared for review, not merged: 76 castle wall appearances, 27 perimeter segments at 8.15, and the large gateway at the south forecourt entrance; copy/cast and projected-atlas checks pass — [scope and plan](https://github.com/KirkDiggler/rpg-project/issues/1531#issuecomment-7447994702).

## Decided

- Kirk chose castle walls everywhere, then narrowed the taller walls to the perimeter and the large door to the forecourt entrance; interior gatehouse walls retain height 3, and other doors retain their styles — [agreement recorded 2026-12-06](https://github.com/KirkDiggler/rpg-project/issues/1531#issuecomment-7447994702).

- On the follow-up, Kirk supplied an edited interior wall as the template: all 49 interiors are 3.72 high; all 29 interior doors use its native-width castle double doorway, captured frame and closed state. This supersedes retaining the old interior doors and height 3; perimeter walls and doors stay unchanged — [operator correction and implementation scope](https://github.com/KirkDiggler/rpg-api/pull/1365#issuecomment-7565970858).

## Found

- The outside outline has 27 segments, including northern projections and the eastern recess; the refreshed atlas changes only presentation scalars, preserving all floor cells, footprints, crossings, regions, placements and starts — [plan and evidence thread](https://github.com/KirkDiggler/rpg-project/issues/1531#issuecomment-7447994702).
- The CI tidy check treats successful dependency download messages as a module diff; after downloads, the identical tree passes `make ci-check` without any go.mod/go.sum change — [rpg-api#1364](https://github.com/KirkDiggler/rpg-api/issues/1364).

- Narrowing the interior doors reduces authored crossing edges from 182 to 76 while all 33 doors retain at least one crossing; floor cells and regions stay identical. A studio check opens and recloses the supplied double door through its state selector — [follow-up scope and evidence](https://github.com/KirkDiggler/rpg-api/pull/1365#issuecomment-7565970858).

## Mistaken

- An initial fixture-edit matcher found both a placed wall ID and its structural wall ID; its match-count assertion stopped before writing the fixture, and the corrected match requires the adjacent presentation ref — [scope and verification](https://github.com/KirkDiggler/rpg-project/issues/1531#issuecomment-7447994702).
