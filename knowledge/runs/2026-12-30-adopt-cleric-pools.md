# Run — 2026-12-30 — rpg-api adopts the cleric pools

Slice [rpg-project#2010](https://github.com/KirkDiggler/rpg-project/issues/2010) of story [rpg-project#1947](https://github.com/KirkDiggler/rpg-project/issues/1947). Base: `rpg-api` `dev` at [`3bff3ba1`](https://github.com/KirkDiggler/rpg-api/commit/3bff3ba1).

## Shipped

- Toolkit pins moved to `rulebooks/dnd5e` v0.337.4, `resolution` v0.117.4, `session` v0.305.2; `go get` asked no other tag; the bump compiles with no production change — [rests-on](https://github.com/KirkDiggler/rpg-project/issues/2010#issuecomment-8240415656).
- `TestWardingFlareSuite/TestAttackedLightClericPaysAReactionAndOneWardingFlareUse`: a drafted Light cleric's reaction row is priced `[reaction 1, charges 1 "Warding Flare"]`, taking it stores `warding_flare` one lower and the v1alpha2 sheet's resource row shows it — [issue Tests](https://github.com/KirkDiggler/rpg-project/issues/2010).
- `TestNativeLightReactionOwnerSheetAndReplay` reads the count from `CharacterData.resources` (`warding_flare`) instead of the status row's `have.uses`, and asserts the status row states no count — [issue Path 3](https://github.com/KirkDiggler/rpg-project/issues/2010).

## Decided

- The two converter unit tests that used Warding Flare as the example of a status keeping a count (`TestConvertCharacterDataToProto_ActiveConditionsAreTheStatusRows`, `TestCharacterStateToProto_StatusRows`) now use True Strike, which still keeps `uses` in `status/rulebook_spellsclocks.go`; the converters copy `Have` generically and no number changed — [issue Path 3](https://github.com/KirkDiggler/rpg-project/issues/2010).

## Found

- No rpg-api mapping change is needed: the price passes every `CostComponent` through (`costComponentsToProto`), rpg-api reads no taken offer's `Spent` (session writes the stored sheet), and v1alpha2 `CharacterData.resources` already maps every sheet resource row — [issue Path 2](https://github.com/KirkDiggler/rpg-project/issues/2010).
- The v1alpha1 `Character` message never fills `class_resources`, so it shows no class pool (ki included); the web reads the v1alpha2 sheet — [issue Path 2](https://github.com/KirkDiggler/rpg-project/issues/2010).
- No seed gives these statuses `uses`: the sandbox cleric is a Life cleric made through the creation RPCs, and the level-up and gallery seeds hand-write no cleric status — [issue Path 4](https://github.com/KirkDiggler/rpg-project/issues/2010).
- Against `dev`'s pins both Warding Flare tests fail (no `warding_flare` pool on the drafted sheet; the status row holds `have.uses`) — [issue Tests](https://github.com/KirkDiggler/rpg-project/issues/2010).

## Mistaken

- none observed — [issue](https://github.com/KirkDiggler/rpg-project/issues/2010).
