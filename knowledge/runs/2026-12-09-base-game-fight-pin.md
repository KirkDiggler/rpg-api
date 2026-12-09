# Run — 2026-12-09 — A fight at a table calls the hand off: session v0.275.5

Slice [rpg-project#1617](https://github.com/KirkDiggler/rpg-project/issues/1617) of story [rpg-project#1605](https://github.com/KirkDiggler/rpg-project/issues/1605) (the operator's ruling 32 on rpg-project#851). Base: `rpg-api` `dev` at [`4997770e`](https://github.com/KirkDiggler/rpg-api/commit/4997770e). Toolkit: rpg-toolkit PR 2883, tag `rulebooks/dnd5e/session/v0.275.5`.

## Shipped

- Pin moved alone: `rulebooks/dnd5e/session` v0.275.4 to v0.275.5. That is the only `go.mod` line that changed (plus its two `go.sum` lines). Non-test code compiled and vetted unchanged. The whole suite before any other change failed one test, the existing guard `TestStatusError_MapsEverySDKSentinel/ErrFightAtTable` — [c33b8194](https://github.com/KirkDiggler/rpg-api/commit/c33b8194).
- `sdkerr` maps `ErrFightAtTable` to FailedPrecondition, the session's sentence kept ("No hand can be dealt while someone at the table is in a fight.") — red [084ef841](https://github.com/KirkDiggler/rpg-api/commit/084ef841) (`expected: 0x9, actual: 0xd` for ErrFightAtTable), green [598a1367](https://github.com/KirkDiggler/rpg-api/commit/598a1367).
- One acceptance test, through the real handlers, `TestAcceptance_AFightAtTheTableCallsTheHandOff` — [01516765](https://github.com/KirkDiggler/rpg-api/commit/01516765). Alice and bob sit at the cheat site's table; positive first, both are offered `deal`, a hand opens, both stakes (20 copper) leave the wallets, alice rolls a cup. Alice then strikes a seated guard while both seats hold a live stream. Asserted as a client receives it: each stream carries one called-off step for the table with no hand; both wallets are back to 100 copper; the tables list shows no hand, four seats (nobody unseated) and no `deal` on offer for either viewer; a `deal` from each is FailedPrecondition with the sentence, and takes nothing; no step carries faces, kept dice or a seat's rolled faces. The fight's end IS reachable here: the first blow drops gambler-1, the second drops gambler-2, then `deal` is offered again and a new hand plays with stakes paid.

## Decided

- The API adds no fight logic and no table rule: it converts the session's called-off step as it does every step and maps its one new refusal.
- The sentence reaches the client as the session's own text: `err.Error()` of the refusal reads "a fight is going on at the table: No hand can be dealt while ..." the way every other table refusal carries its sentinel before its sentence. Tests check the sentence is contained.

## Found

- The acceptance test passes on arrival (the mapping commit already made its refusal true), so it is a test commit naming its mutant: the handler's `ErrFightAtTable` case removed. Run that way it fails with "never Internal: table move: a fight is going on at the table: No hand can be dealt while someone at the table is in a fight." Reverting only the pin cannot be run alone (the mapping names a symbol the older module lacks).
- Gate: `go test -count=1 ./...` all ok; `go test -count=1 ./internal/integration/session` ok; `make release-pin-check ci-safety-test test-mode-check` pass; `scripts/ci-checks.sh` runs the suite with Docker and ran past the foreground limit, so its parts were run separately.
- `golangci-lint run ./...` has one finding I did not write: `internal/integration/session/two_seat_reads_test.go:33` (govet shadow of `err`). Left alone.

## Try it

Sit at the mess hall table on the walk site, deal, then attack one of the gamblers mid-hand. The hand is called off, your stake comes back, the message reads "The hand was called off: someone at the table is in a fight.", and there is no Deal until the fight is over.

Issues: https://github.com/KirkDiggler/rpg-project/issues/1617 and https://github.com/KirkDiggler/rpg-project/issues/1605

— mini-game agent (sonnet), on behalf of KirkDiggler
