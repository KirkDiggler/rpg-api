# Run — 2026-12-02 — a run can stop while a die question is open, the server pins it (api)

Slice [rpg-project#1437](https://github.com/KirkDiggler/rpg-project/issues/1437) of story [rpg-project#989](https://github.com/KirkDiggler/rpg-project/issues/989). Base: `rpg-api` `dev` at `153b2aed`.

## Shipped

- Pins: encounter v0.291.0 to v0.291.2, session v0.241.4 to v0.241.6; `go mod tidy` moved nothing else — [rpg-project#1437](https://github.com/KirkDiggler/rpg-project/issues/1437).
- Two tests on the gate of three over a real Guidance cast: the asked member leaves and the others play on; the last member leaves while asked — [rpg-project#1437](https://github.com/KirkDiggler/rpg-project/issues/1437).

## Decided

- Test 3 (an ending fires while someone is asked) is left out: no small site under the repository's testdata has a reachable ending with a checked line; no site is authored here — [rests-on comment](https://github.com/KirkDiggler/rpg-project/issues/1437#issuecomment-7336569718).
- "Free" after both leave is shown by launching the same two members again on the same site — [rests-on comment](https://github.com/KirkDiggler/rpg-project/issues/1437#issuecomment-7336569718).

## Found

- Both tests pass at the old pins; the expected `encounter closed` refusal of the last member's Exit does not reproduce in this scene — [gap](https://github.com/KirkDiggler/rpg-project/issues/1437#issuecomment-7336569718).
- Before any change, `make pre-commit` passed (0 lint issues) in 8m30s — [rests-on comment](https://github.com/KirkDiggler/rpg-project/issues/1437#issuecomment-7336569718).

## Mistaken

- none observed — [rpg-project#1437](https://github.com/KirkDiggler/rpg-project/issues/1437).
