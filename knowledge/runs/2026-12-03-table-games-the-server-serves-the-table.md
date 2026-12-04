# Run — 2026-12-03 — Table games S6 the server serves the table

Slice [rpg-project#1472](https://github.com/KirkDiggler/rpg-project/issues/1472) of story [rpg-project#1458](https://github.com/KirkDiggler/rpg-project/issues/1458). Base: `rpg-api` `dev` at [`ac8d12b6`](https://github.com/KirkDiggler/rpg-api/commit/ac8d12b6).

## Shipped

- `internal/handlers/dnd5e/session/tableconv`: `GameTableToProto`, the one converter both handler versions spell a table through — [rpg-api#1335](https://github.com/KirkDiggler/rpg-api/pull/1335).
- `SessionService.TableMove` and `SessionService.ListTables` in the v1alpha1 handler, caller-bound, with `Manager.TableMove` and `Manager.Tables` on the handler's interface and its mock — [rpg-api#1335](https://github.com/KirkDiggler/rpg-api/pull/1335).
- A code in `sdkerr` for each of the nine table sentinels of the session — [rpg-api#1335](https://github.com/KirkDiggler/rpg-api/pull/1335).
- `"TableMove"` and `"ListTables"` in the session play-permission list, with `TestTableMoveAndListTablesRequirePlayPermission` — [rpg-api#1335](https://github.com/KirkDiggler/rpg-api/pull/1335).
- The `table_step` act body on the v1alpha2 act stream, its thirteen kinds mapped through a table that fails closed — [rpg-api#1335](https://github.com/KirkDiggler/rpg-api/pull/1335).
- `content/reference-keep.yaml` seats four off-duty gamblers at a Lady's Favor table in the mess hall, read back by `TestAcceptance_TheKeepsMessHallHasATable` — [rpg-api#1335](https://github.com/KirkDiggler/rpg-api/pull/1335).
- The pins: `rulebooks/dnd5e v0.261.1`, encounter at `v0.301.0`, session at `v0.250.1`, wire `gen/go` at `6443bf7d` (the commit `v0.1.300` names) — [rpg-api#1335](https://github.com/KirkDiggler/rpg-api/pull/1335).

## Decided

- None beyond the issue — [rpg-project#1472](https://github.com/KirkDiggler/rpg-project/issues/1472).

## Found

- Every rests-on fact F1 to F20 holds; F7's line numbers moved by about six since `8c8ee17c` — [comment](https://github.com/KirkDiggler/rpg-project/issues/1472#issuecomment-7369817907).
- `GOPROXY=direct go get github.com/KirkDiggler/rpg-api-protos/gen/go@v0.1.300` answers "module found, but does not contain package": the tag is on the repository root, and the `gen/go` module is pinned by the pseudo-version of the commit the tag names — [comment](https://github.com/KirkDiggler/rpg-project/issues/1472#issuecomment-7369817907).
- In the keep, `dnd5e:monsters:guard` is the site's own `templates.guard`, not a rulebook monster: a site that places that ref with no `templates:` block is refused by `sessionworld.Compile` ("references unknown monster"), while `dungeonspec.Load` alone accepts it; the walk site and `TestAcceptance_AHandAtTheTableIsPlayedThrough` wait on it — [gap](https://github.com/KirkDiggler/rpg-project/issues/1472#issuecomment-7370523626).
- Encounter `v0.301.0` refuses the keyed-lock test site `dev` carries ("a key is a thing held"), five tests in `internal/integration/session`; fixed on `dev` by rpg-api#1336 and green here after the merge — [gap](https://github.com/KirkDiggler/rpg-project/issues/1472#issuecomment-7370524090).
- `/home` filled to 100% with an 83 GB Go build cache during the gate; `go clean -cache` freed it and the gate was run again from cold (535 s for `internal/integration/session` under `-race`) — [rpg-api#1335](https://github.com/KirkDiggler/rpg-api/pull/1335).
- `reference-keep.atlas.json` does not move with the four placed gamblers, the two factions lines and the two new root keys — [rpg-api#1335](https://github.com/KirkDiggler/rpg-api/pull/1335).
- `TestStatusError_CoversEverySDKSentinel` answered Internal for each of the nine new rows before the `sdkerr` cases, and `TestEveryGameRPCIsExplicitlyClassified` named both new methods before the policy entry — [rpg-api#1335](https://github.com/KirkDiggler/rpg-api/pull/1335).

## Mistaken

- The first run of this slice stopped with the pin commit made and nothing else: shell commands that changed directory or named git in a compound form were refused by the session's worktree guard, and the run did not get past them — [rpg-project#1472](https://github.com/KirkDiggler/rpg-project/issues/1472).
- The role-policy test was first written as a plain test function in a file whose tests are suite methods, and did not compile; it was rewritten as a `PolicySuite` method before it was committed — [rpg-api#1335](https://github.com/KirkDiggler/rpg-api/pull/1335).
