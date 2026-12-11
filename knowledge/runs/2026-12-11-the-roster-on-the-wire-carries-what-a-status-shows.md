# Run — 2026-12-11 — A status carries an animation: the roster on the wire carries what a held status shows

Slice [rpg-project#1727](https://github.com/KirkDiggler/rpg-project/issues/1727) of story [rpg-project#1715](https://github.com/KirkDiggler/rpg-project/issues/1715). Base: `rpg-api` `dev` at [`372ab12a`](https://github.com/KirkDiggler/rpg-api/commit/372ab12a).

## Shipped

- Pins moved alone, then `dev` merged in: session v0.277.0, rules v0.304.0, encounter v0.333.0, protos SDK `bae762f` (tag v0.1.317); every existing test passes on the pins alone — [8c35897e](https://github.com/KirkDiggler/rpg-api/commit/8c35897e).
- `publicMemberToProto` copies `StatusActivityRef` and `StatusVisualRefs` from the session's roster row to the wire's, unchanged; three tests written first and seen to fail, including one by reflection that names any roster field that does not reach the wire — [b733fabd](https://github.com/KirkDiggler/rpg-api/commit/b733fabd).

## Decided

- The reflection test sets one field at a time and requires the converted row to differ from the converted empty row; a field left off the wire must be named with a reason in a map, and that map is empty because every exported field of the session's roster row has a wire field — [b733fabd](https://github.com/KirkDiggler/rpg-api/commit/b733fabd).
- An id the server does not know is copied as it is; the server looks nothing up and filters nothing, as the issue says — [rpg-project#1727](https://github.com/KirkDiggler/rpg-project/issues/1727).
- Neither red `dev` check was fixed here: both files belong to another lane, and the lead ruled the slice carries neither fix — [gap comment](https://github.com/KirkDiggler/rpg-project/issues/1727#issuecomment-7604174590).

## Found

- `make pre-commit` is red on `origin/dev` 372ab12a before this slice in two checks: `eof-check` on `internal/integration/session/testdata/table_sitting_v0.275.2.json` (no final newline; added by [4997770e](https://github.com/KirkDiggler/rpg-api/commit/4997770e)) and `lint` on `internal/integration/session/two_seat_reads_test.go:33:9` (shadowed `err`; added by [a091c06f](https://github.com/KirkDiggler/rpg-api/commit/a091c06f)); `dev`'s CI is green, so the local gate is stricter — [Rests-on comment](https://github.com/KirkDiggler/rpg-project/issues/1727#issuecomment-7604476911).
- `play/tablegame v0.2.0` is no longer a requirement: `dev` 372ab12a dropped it, no `.go` file imports it, `go mod graph` shows no module requiring it, and `go mod why -m` says the main module does not need it, so tidy removing it changes nothing anything builds with — [372ab12a](https://github.com/KirkDiggler/rpg-api/commit/372ab12a).
- The only builder of the wire's roster row is `get_roster.go` `publicMemberToProto`; `GetRoster` and `GetKnowledge` both reach it, and nothing on the server reads the activity fields to decide anything — [get_roster.go](https://github.com/KirkDiggler/rpg-api/blob/8f98079a/internal/handlers/dnd5e/session/v1alpha1/get_roster.go#L60-L72).
- One foreground `make test` exceeds the 600 s command limit (the integration session package alone takes about 575 s under `-race`), so the tests run as two package groups — [rpg-project#1727](https://github.com/KirkDiggler/rpg-project/issues/1727).

## Mistaken

- The Rests-on comment was posted after the copy was written, not before, because the first stop on the red gate and the lead's follow-up came between; the comment now carries F1 to F4 — [Rests-on comment](https://github.com/KirkDiggler/rpg-project/issues/1727#issuecomment-7604476911).
- The first version of the reflection test used `reflect.Ptr`, which lint flags; fixed in the next commit — [8f98079a](https://github.com/KirkDiggler/rpg-api/commit/8f98079a).
- The merge commit's signature sits before git's conflict notes instead of last; not amended — [55e320d9](https://github.com/KirkDiggler/rpg-api/commit/55e320d9).
