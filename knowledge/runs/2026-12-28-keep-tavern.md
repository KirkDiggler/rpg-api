# Run — 2026-12-28 — Reference Keep table

Slice [rpg-api#1419](https://github.com/KirkDiggler/rpg-api/issues/1419) of [rpg-project#1458](https://github.com/KirkDiggler/rpg-project/issues/1458). Base: `rpg-api` `dev` at [a6273341](https://github.com/KirkDiggler/rpg-api/commit/a6273341).

## Shipped

- Enabled Palm and set the Keep's Show beat to two seconds, with compiled-content assertions and instructions for changing seat count — [content change](https://github.com/KirkDiggler/rpg-api/commit/ee3e813d).

## Decided

- KirkDiggler preferred two seconds on 2026-12-28; the author sets it, not a new engine or renderer default — [timing trial](https://github.com/KirkDiggler/rpg-dnd5e-web/issues/1660#issuecomment-8145093823).
- Kept four named opponents in the reference and used the existing seat list rather than introducing a competing count — [seat configuration](https://github.com/KirkDiggler/rpg-api/blob/ee3e813d/docs/how-to/reference-keep.md#set-up-the-mess-hall-table).

- Matched the existing cheat site's uncapped Palm for playtesting rather than imposing an unrequested limit. The Keep authors no penalty for getting caught, so a player can turn every die to three. Balance remains an author decision — [review probe](https://github.com/KirkDiggler/rpg-api/pull/1420#discussion_r5079048988).

## Found

- The existing table path can turn one die under a private cup and supply the changed faces publicly at Show — [two-seat exercise](https://github.com/KirkDiggler/rpg-dnd5e-web/issues/1661#issuecomment-8157467914).

## Mistaken

- The original test checked Palm's action but not the condition that keeps it off the empty cup's offer list — [missing condition probe](https://github.com/KirkDiggler/rpg-api/pull/1420#discussion_r5079048993).
