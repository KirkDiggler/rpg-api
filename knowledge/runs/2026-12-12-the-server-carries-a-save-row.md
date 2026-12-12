# Run — 2026-12-12 — The server carries a save as a row of its own

Slice [rpg-project#1754](https://github.com/KirkDiggler/rpg-project/issues/1754) of story [rpg-project#1670](https://github.com/KirkDiggler/rpg-project/issues/1670). Base: `rpg-api` `dev` at [`e3276e69`](https://github.com/KirkDiggler/rpg-api/commit/e3276e69681e74d4e35a9525ed6a364e3d7e6b57).

## Shipped

- Pin session v0.281.0, encounter v0.334.0, resolution v0.108.0, and the generated protos at `4c94e84ad112` (v0.1.318) — [slice PR by head branch](https://github.com/KirkDiggler/rpg-api/pulls?q=is%3Apr+head%3Afeat%2Fthe-server-carries-a-save-row).
- Use one `saveToProto` conversion for an activation's saves and a standalone `Act_Save`; the converter table compares the full failed Frightened save with the expected wire row, including its DC and explicit false verdict — [slice PR by head branch](https://github.com/KirkDiggler/rpg-api/pulls?q=is%3Apr+head%3Afeat%2Fthe-server-carries-a-save-row).

## Decided

- A new body kind's pin and its `setBody` case land in one pull request · options: pin first, case after · because: the closed set refuses an unknown body, so the pin alone breaks the row stream · [rpg-project#1754](https://github.com/KirkDiggler/rpg-project/issues/1754).

## Found

- With the new pins but no case, the table row fails with `body session.SaveResult: no v1alpha2 spelling`; with the case it passes in the first short race test group — [slice PR by head branch](https://github.com/KirkDiggler/rpg-api/pulls?q=is%3Apr+head%3Afeat%2Fthe-server-carries-a-save-row).

## Mistaken

- none observed — [rpg-project#1754](https://github.com/KirkDiggler/rpg-project/issues/1754).
