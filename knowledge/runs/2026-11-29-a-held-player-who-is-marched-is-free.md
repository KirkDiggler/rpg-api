# Run — 2026-11-29 — a held player who is marched is free to walk (api)

Slice [rpg-project#1340](https://github.com/KirkDiggler/rpg-project/issues/1340) of story [rpg-project#989](https://github.com/KirkDiggler/rpg-project/issues/989). Base: `rpg-api` `dev` at `089ff6b4`.

## Shipped

- `go.mod`, `go.sum`: rules v0.256.0 to v0.257.0, encounter v0.270.0 to v0.271.0, resolution v0.89.0 to v0.90.0, session v0.229.0 to v0.230.0; tidy moved nothing else — [rpg-project#1340](https://github.com/KirkDiggler/rpg-project/issues/1340).
- `internal/integration/session/hold_ends_on_relocation_acceptance_test.go` and `testdata/held-then-marched.yaml` (the toolkit's own site, key unchanged): a held player's Move is refused, after the march it succeeds in the cells; a hold not written to end on a relocation still refuses it — [rpg-project#1340](https://github.com/KirkDiggler/rpg-project/issues/1340).

## Decided

- none beyond the issue's own calls — [rpg-project#1340](https://github.com/KirkDiggler/rpg-project/issues/1340).

## Found

- With the pins alone no existing test failed: `TestEveryWordAndEveryFieldCrosses` compares by reflection, and no test relocates with a refusing announcer — [rpg-project#1340](https://github.com/KirkDiggler/rpg-project/issues/1340).
- A held player's refused Move is `FailedPrecondition` with `You are Held; you cannot move.` (`You are Held fast; you cannot move.` for the other hold) — [rpg-project#1340](https://github.com/KirkDiggler/rpg-project/issues/1340).

## Mistaken

- The first draft of Test 1 stepped to a cell that was not a neighbour, and got `InvalidArgument` where `FailedPrecondition` was expected; the step is now taken from the member's own cell — [rpg-project#1340](https://github.com/KirkDiggler/rpg-project/issues/1340).
