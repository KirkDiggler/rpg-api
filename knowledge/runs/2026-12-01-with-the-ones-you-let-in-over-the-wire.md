# Run — 2026-12-01 — the one who comes after is offered a line because someone was let through, over the wire (api)

Slice [rpg-project#1377](https://github.com/KirkDiggler/rpg-project/issues/1377) of story [rpg-project#989](https://github.com/KirkDiggler/rpg-project/issues/989). Base: `rpg-api` `dev` at `182d26ac`.

## Shipped

- Pins: encounter v0.276.0 to v0.277.0, session v0.235.0 to v0.236.0; `go mod tidy` moved nothing else — [rpg-project#1377](https://github.com/KirkDiggler/rpg-project/issues/1377).
- `internal/integration/session/testdata/the-front-gate.yaml` is the session's `the-front-gate-walk.yaml` at v0.236.0 byte for byte (23 lines added) — [rpg-project#1377](https://github.com/KirkDiggler/rpg-project/issues/1377).
- `internal/integration/session/with_them_acceptance_test.go`: three tests over the wire (nobody let through: not served; someone let through: the second is served it, the first is not; they say it and are let through) — [rpg-project#1377](https://github.com/KirkDiggler/rpg-project/issues/1377).

## Decided

- Test 1 asserts the line is not served as available (absent or unavailable), because the issue says "not served" without naming the row shape — [rpg-project#1377](https://github.com/KirkDiggler/rpg-project/issues/1377).

## Found

- On the pins alone, with the old fixture, `make test` (9m17s) and `make test-integration` (8m59s) both pass — [rpg-project#1377](https://github.com/KirkDiggler/rpg-project/issues/1377).
- Before the pins and fixture the new Tests 2 and 3 fail at "bob is offered with-them"; Test 1 passes vacuously because the line does not exist yet — [rpg-project#1377](https://github.com/KirkDiggler/rpg-project/issues/1377).
- Proof (a), old fixture with new pins: Tests 2 and 3 fail; proof (b), `not: { noted: admitted }` removed from the line: Test 2 fails at "alice, who was let through, is not offered it" — [rpg-project#1377](https://github.com/KirkDiggler/rpg-project/issues/1377).
- The authoring who-words handler serves `the_speaker` and `anyone` (both `read`) with `allowed_in` `requires`; no code change — [rpg-project#1377](https://github.com/KirkDiggler/rpg-project/issues/1377).

## Mistaken

- none observed
