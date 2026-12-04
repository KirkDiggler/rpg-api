# Run — 2026-12-01 — the served castle's gate is in the new pieces, and the gate of three plays over the wire (api)

Slice [rpg-project#1386](https://github.com/KirkDiggler/rpg-project/issues/1386) of story [rpg-project#989](https://github.com/KirkDiggler/rpg-project/issues/989). Base: `rpg-api` `dev` at `e7a50f59`.

## Shipped

- Pins: encounter v0.277.0 to v0.280.0, session v0.236.0 to v0.238.0; `go mod tidy` moved only those two lines and their go.sum entries — [rpg-project#1386](https://github.com/KirkDiggler/rpg-project/issues/1386).
- `content/the-mad-king.yaml` is the toolkit's converted castle at encounter v0.280.0 byte for byte; no `interactions:` — [rpg-project#1386](https://github.com/KirkDiggler/rpg-project/issues/1386).
- `internal/integration/session/testdata/the-gate-of-three.yaml` is the session's site at v0.238.0 byte for byte, with one test over the wire: two false claims at two speakers, the note heard by all three, Held — [rpg-project#1386](https://github.com/KirkDiggler/rpg-project/issues/1386).
- Tests that played the castle's old gate are deleted (11 functions, one subtest, the lobby approach test); the click-attack, ghost and pick-shape tests stay and walk on from a hail stop through one shared helper; the two authoring read-back tests take the converted castle's values — [rpg-project#1386](https://github.com/KirkDiggler/rpg-project/issues/1386).

## Decided

- The two authoring read-back tests are kept with the converted castle's values (the `straggler` way with persuasion 13 and deception 15; the vouch give's edges); the seizure-on-sight and jail's-wanted blocks of the note-edges test are removed because the converted castle has no `interactions:` to read them from — [amendment 3](https://github.com/KirkDiggler/rpg-project/issues/1386#issuecomment-7298315896).
- Only the failing subtest of `TestAcceptance_TheGateGuardChecksArrivals` was deleted (the troupe crossing in through the old gate); its two other subtests pass and stay — [rpg-project#1386](https://github.com/KirkDiggler/rpg-project/issues/1386).

## Found

- Before any change: build 3.8s, `go test -short -race ./...` 9m22s, `go test -race ./internal/integration/...` 9m00s, all green — [comment](https://github.com/KirkDiggler/rpg-project/issues/1386#issuecomment-7297744881).
- On the new pins, the atlas fixture and `castle_copies_test.go` pass unedited: the converted castle's atlas is the old atlas — [comment](https://github.com/KirkDiggler/rpg-project/issues/1386#issuecomment-7298113174).
- A hail now stops a walk with no stop reason and no address on the Speak row, so every walk helper that required the address had to walk on instead — [comment](https://github.com/KirkDiggler/rpg-project/issues/1386#issuecomment-7298113174).
- The served castle's gate plays as the Gate of Three's except the hail order on the approach, the castle's real DCs and the absent `sparring` and `with-them` lines — [smoke walk](https://github.com/KirkDiggler/rpg-project/issues/1386#issuecomment-7298344019).

## Mistaken

- The smoke walk's paths were read from git after the deletion, not before as the amendment asked; the first deletion pass ran before the amendment arrived — [smoke walk](https://github.com/KirkDiggler/rpg-project/issues/1386#issuecomment-7298344019).
- Three tests that only walked past the gate were deleted with the ones that assert it; the rule now written on the issue (a test is deleted when what it asserts is the old way) restores them — [amendment 3](https://github.com/KirkDiggler/rpg-project/issues/1386#issuecomment-7298315896).
