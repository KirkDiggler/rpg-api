# Run — 2026-11-29 — A guard's own machine marches a player over the wire

Slice [rpg-project#1328](https://github.com/KirkDiggler/rpg-project/issues/1328) of story [rpg-project#989](https://github.com/KirkDiggler/rpg-project/issues/989). Base: `rpg-api` `dev` at `1ec36d96`.

## Shipped

- The server runs encounter v0.270.0 and session v0.229.0; a test shows a player's client receives a guard's own-machine march as four acts of four ids under one act tag, with no production code changed — [rpg-project#1328](https://github.com/KirkDiggler/rpg-project/issues/1328).
- A walk whose sixth cell pays the round stops there, short of its path, with the march told — [rpg-project#1328](https://github.com/KirkDiggler/rpg-project/issues/1328).

## Decided

- The last slice's test says "shares the act tag of the first" and asserts four different ids, because the pieces are separate record entries — [rpg-project#1322](https://github.com/KirkDiggler/rpg-project/issues/1322).

## Found

- The pins alone broke no test; the who-words test looks rows up by name and pins no count — [rests-on comment](https://github.com/KirkDiggler/rpg-project/issues/1328#issuecomment-7250509239).
- Before the pins the fixture is refused at launch: `"apply_status" is not a key this build reads` — [rests-on comment](https://github.com/KirkDiggler/rpg-project/issues/1328#issuecomment-7250509239).
- In the fixture the jailer's dose comes due in the verb after the march, not the same one, so Test 2 was left out — [gap](https://github.com/KirkDiggler/rpg-project/issues/1328#issuecomment-7250510594).

## Mistaken

- None observed — [rpg-project#1328](https://github.com/KirkDiggler/rpg-project/issues/1328).
