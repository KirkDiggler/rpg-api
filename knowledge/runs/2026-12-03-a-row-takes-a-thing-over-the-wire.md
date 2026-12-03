# Run — 2026-12-03 — a line that takes a thing reaches the player, the server proof (api)

Slice [rpg-project#1486](https://github.com/KirkDiggler/rpg-project/issues/1486) of story [rpg-project#1448](https://github.com/KirkDiggler/rpg-project/issues/1448). Base: `rpg-api` `dev` at `2aaf0770`.

## Shipped

- Pins: encounter v0.297.0 to v0.298.0, session v0.246.0 to v0.247.0; `go mod tidy` moved nothing else — [rpg-project#1486](https://github.com/KirkDiggler/rpg-project/issues/1486).
- Seven acceptance tests on the session module's own taking site, read from the pinned module as test data: a trade says what was handed over before what was received, a finished trade is not offered and a forged one is a readable refusal, a payment takes the sum, a missed haggle takes the coin when the verdict lands and a made one takes nothing, a prop's payment shows to its payer alone, and the record stays the record — [rpg-project#1486](https://github.com/KirkDiggler/rpg-project/issues/1486).

## Decided

- The haggle's waiting roll is made with the seeded cleric's real Guidance on the haggler, answered Keep; the d20 is decided by the harness dice (face 1 misses, face 20 lands) — [facts comment](https://github.com/KirkDiggler/rpg-project/issues/1486#issuecomment-7365334305).
- The record staying the record is observed as: every act has a body, the record read holds the `handed_over` beat once, and the captured default log holds no unknown or undecodable beat — [facts comment](https://github.com/KirkDiggler/rpg-project/issues/1486#issuecomment-7365334305).

## Found

- A take of coins is read as the line's requirement, so a bad unit is told at no path, while a take of an unknown item is told at its own path — [facts comment](https://github.com/KirkDiggler/rpg-project/issues/1486#issuecomment-7365334305).
- At the old pins the site file is not in the session module, so the tests stop at reading it — [facts comment](https://github.com/KirkDiggler/rpg-project/issues/1486#issuecomment-7365334305).

## Mistaken

- none observed — [rpg-project#1486](https://github.com/KirkDiggler/rpg-project/issues/1486).
