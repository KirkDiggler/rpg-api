# Run — 2026-12-03 — a line being weighed is refused, not broken, the server pins it (api)

Slice [rpg-project#1444](https://github.com/KirkDiggler/rpg-project/issues/1444) of story [rpg-project#989](https://github.com/KirkDiggler/rpg-project/issues/989). Base: `rpg-api` `dev` at `e33a813d`.

## Shipped

- Pins: encounter v0.291.2 to v0.293.0, session v0.241.6 to v0.242.0; `go mod tidy` moved nothing else — [rpg-project#1444](https://github.com/KirkDiggler/rpg-project/issues/1444).
- `sdkerr` maps the session's `ErrLineWeighed` and `ErrLockWorked` to FAILED_PRECONDITION with the engine's sentence, with the two rows of the sentinel coverage test — [rpg-project#1444](https://github.com/KirkDiggler/rpg-project/issues/1444).
- Three tests on the gate of three over a real Guidance cast: the other member is not offered the weighed line, is refused (not broken) if they say it, and sees the line follow its ordinary rule once answered — [rpg-project#1444](https://github.com/KirkDiggler/rpg-project/issues/1444).

## Decided

- Both refusals take FAILED_PRECONDITION, the status of a held door, by joining the held-door sentinel arm — [rests-on comment](https://github.com/KirkDiggler/rpg-project/issues/1444#issuecomment-7338587840).
- Test 4 (a lock) is left out: the gate of three has no lock. The second half of test 3 (a line whose failure hides nothing) is left out: every checked line there gives a tried-note on failure, and the one that cannot fail (sparring, DC 1) asks no question — [rests-on comment](https://github.com/KirkDiggler/rpg-project/issues/1444#issuecomment-7338587840).
- The door view's `WorkedBy` is ignored: the wire has no field and the protos are not touched here; carried forward to the wire slice — [rpg-project#1444](https://github.com/KirkDiggler/rpg-project/issues/1444).

## Found

- `StatusErrorFor` lives at `internal/handlers/dnd5e/sdkerr/errors.go`, not `internal/sdkerr/errors.go` — [rests-on comment](https://github.com/KirkDiggler/rpg-project/issues/1444#issuecomment-7338587840).
- At the old pins the cleric's second guest is accepted and offered; no existing acceptance test fails at the new pins — [F3](https://github.com/KirkDiggler/rpg-project/issues/1444#issuecomment-7338626070).
- Before any change, `make pre-commit` passed (0 lint issues) in 8m39s — [rests-on comment](https://github.com/KirkDiggler/rpg-project/issues/1444#issuecomment-7338587840).

## Mistaken

- none observed — [rpg-project#1444](https://github.com/KirkDiggler/rpg-project/issues/1444).
