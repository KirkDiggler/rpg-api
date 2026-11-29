# Run — 2026-11-29 — the pieces of a status cross the wire (api)

Slice [rpg-project#1320](https://github.com/KirkDiggler/rpg-project/issues/1320) of story [rpg-project#989](https://github.com/KirkDiggler/rpg-project/issues/989). Base: `rpg-api` `dev` at `cf7c60e6`.

## Shipped

- `go.mod`, `go.sum`: rules v0.254.0 to v0.256.0, encounter v0.267.0 to v0.269.0, resolution v0.88.0 to v0.89.0, session v0.225.0 to v0.228.0, protos `gen/go` to `v0.0.0-20261129000256-9f623badec8f` — [rpg-project#1320](https://github.com/KirkDiggler/rpg-project/issues/1320).
- `convert_act.go`: a `ShowAct` converts to the `show` body through `showKindToProto`; an unknown kind refuses the act — [rpg-project#1320](https://github.com/KirkDiggler/rpg-project/issues/1320).
- `get_status_words.go`: the status word carries `RequiredWith` — [rpg-project#1320](https://github.com/KirkDiggler/rpg-project/issues/1320).

## Decided

- Test 4 (a watcher outside the speaker's party told the leaving end only) was left out: the helpers seat one party that shares one view — [rpg-project#1320](https://github.com/KirkDiggler/rpg-project/issues/1320).

## Found

- With the pins alone exactly two tests failed and nothing failed to compile: `TestEveryWordAndEveryFieldCrosses` (`Words.RequiredWith`) and `TestConvertEveryBody` (the body "show" has no conversion case) — [rpg-project#1320](https://github.com/KirkDiggler/rpg-project/issues/1320).
- A second member seated beside the speaker is told her relocation through her with both ends, and no show act — [rpg-project#1320](https://github.com/KirkDiggler/rpg-project/issues/1320).

## Mistaken

- none observed
