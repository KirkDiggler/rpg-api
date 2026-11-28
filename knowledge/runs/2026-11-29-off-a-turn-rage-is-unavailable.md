# Run — 2026-11-29 — off a turn Rage is unavailable and refused (api)

Slice [rpg-project#1302](https://github.com/KirkDiggler/rpg-project/issues/1302) of story [rpg-project#1131](https://github.com/KirkDiggler/rpg-project/issues/1131). Base: `rpg-api` `dev` at `e4c90441`.

## Shipped

- `go.mod` and `go.sum`: rules v0.253.0 to v0.254.0, session v0.224.0 to v0.225.0; encounter v0.267.0 and resolution v0.88.0 stay; tidy moved nothing else; no production file changed — [rpg-project#1302](https://github.com/KirkDiggler/rpg-project/issues/1302).
- `off_a_turn_acceptance_test.go`: Rage off a turn is shown unavailable with `only in a fight` and its use is refused ABORTED with nothing spent; Second Wind stays available off a turn — [rpg-project#1302](https://github.com/KirkDiggler/rpg-project/issues/1302).

## Decided

- Test 4 was written, building the fighter from the sheet the Second Wind acceptance test uses — [rpg-project#1302](https://github.com/KirkDiggler/rpg-project/issues/1302).

## Found

- Before the pins Test 1 failed on `available` (Should be false). With that assertion made non-fatal: reason expected 7 (UNAVAILABLE) actual 0, text expected "only in a fight" actual "", and Activate returned no error — [rpg-project#1302](https://github.com/KirkDiggler/rpg-project/issues/1302).
- The whole suite is green after the pins with no existing test edited; `make lint` reports only the four known issues in `zz_ue_spike_test.go` — [rpg-project#1302](https://github.com/KirkDiggler/rpg-project/issues/1302).
- The comment on `inAFightWith` saying a turn clock is "the only place activations exist" is out of date and was left alone — [rpg-project#1302](https://github.com/KirkDiggler/rpg-project/issues/1302).

## Mistaken

- none observed
