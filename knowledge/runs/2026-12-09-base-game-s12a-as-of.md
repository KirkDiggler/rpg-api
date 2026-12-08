# Run — 2026-12-09 — Base game S12a as_of

Slice [rpg-project#1620](https://github.com/KirkDiggler/rpg-project/issues/1620) of story [rpg-project#1605](https://github.com/KirkDiggler/rpg-project/issues/1605). Base: `rpg-api` `dev` at [`654551dc`](https://github.com/KirkDiggler/rpg-api/commit/654551dc).

This is S12a only. Offers are not carried yet: `GameTable.offers` is never set (absent, not empty). S12b needs a newer toolkit table and a later slice.

## Shipped

- Protos pin moved to v0.1.310 (generated head 6fd0629) on its own, whole suite green before any code — [5b1286d1](https://github.com/KirkDiggler/rpg-api/commit/5b1286d1).
- `tableconv.StampPerViewer` sets `GameTable.as_of`; `TableMove` and `ListTables` call it with the handler's clock — [3f8f136b](https://github.com/KirkDiggler/rpg-api/commit/3f8f136b).
- Guard tests: converter never stamps, step tables carry no `as_of`/`offers`, no answer carries `offers` — [bbb16078](https://github.com/KirkDiggler/rpg-api/commit/bbb16078).

## Decided

- `GameTableToProto` keeps its one parameter and takes no time; a named `StampPerViewer` stamps the two per-viewer answers, so the shared step path cannot carry `as_of` by accident. The slice text proposed an `asOf` parameter; the merged wire contract says a step's table never carries it — [protos table.proto](https://github.com/KirkDiggler/rpg-api-protos/blob/main/dnd5e/api/session/v1alpha2/table.proto).
- `TableMove` reads the handler clock once, so the move's `At` and the answer's `as_of` are one instant. This is deliberate: the toolkit stamps the roll (`Cup.RolledAt = in.At`) with that same instant, so a client's wait `not_before - as_of` is exactly the game's beat; a second, later read would make `as_of` later than the roll's stamp and the client wait too short — [review of rpg-api PR 1370](https://github.com/KirkDiggler/rpg-api/pull/1370) and [3f8f136b](https://github.com/KirkDiggler/rpg-api/commit/3f8f136b).

## Found

- Gap: the slice brief said to give the converter an `asOf` time and stamp the stream too; the merged wire contract forbids `as_of` on a step's table, so the contract was followed and the gap reported — [comment on #1620](https://github.com/KirkDiggler/rpg-project/issues/1620#issuecomment-7527102844).
- Mutants killed: converter stamping time fails `TestGameTableToProto_NeverSetsAsOfOrOffers` and `TestAcceptance_AsOfRidesOnlyThePerViewerAnswers`; stamping the step table in `convert_act.go` fails the acceptance test ("a step's table never carries as_of") — [bbb16078](https://github.com/KirkDiggler/rpg-api/commit/bbb16078).

## Mistaken

- none observed. The guard tests passed on arrival, so no red exists for them; the mutants above stand in — [bbb16078](https://github.com/KirkDiggler/rpg-api/commit/bbb16078).

Issues: https://github.com/KirkDiggler/rpg-project/issues/1620 and https://github.com/KirkDiggler/rpg-project/issues/1605

— mini-game agent (sonnet), on behalf of KirkDiggler
