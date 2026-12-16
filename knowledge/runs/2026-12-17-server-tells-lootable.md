# Run — 2026-12-17 — Loot is the one call: the server tells lootable

Slice [rpg-project#1844](https://github.com/KirkDiggler/rpg-project/issues/1844) of story [rpg-project#1824](https://github.com/KirkDiggler/rpg-project/issues/1824). Base: `rpg-api` `dev` at [`5558572c`](https://github.com/KirkDiggler/rpg-api/commit/5558572cf9195dd5c57c1643d283334f35bf98a7).

## Shipped

- Adopted encounter `v0.343.0`, session `v0.296.1`, and `gen/go` at the generated commit behind `v0.1.319`; both placed-prop converters copy `Lootable` — [slice branch](https://github.com/KirkDiggler/rpg-api/compare/dev...feat/server-tells-lootable).
- Played the fixed-layout and observer-specific sightings, observed-empty after Loot, and live prop-party source for both recipients; kept the body/member source control — [slice branch](https://github.com/KirkDiggler/rpg-api/compare/dev...feat/server-tells-lootable).

## Decided

- Adopt and pass through: the SDK decides lootability, visibility and story audience; the server changes neither Loot nor who may read what — [slice scope](https://github.com/KirkDiggler/rpg-project/issues/1844).
- The lead ruled body-source coverage a green-before/after control rather than a new red-first case — [body-source finding](https://github.com/KirkDiggler/rpg-project/issues/1844#issuecomment-7787757006).

## Found

- Tidy replaces only the three pins' module and `/go.mod` checksum entries; the quiver floor control is the test that changes from assembled layout to a member's testimony — [slice branch](https://github.com/KirkDiggler/rpg-api/compare/dev...feat/server-tells-lootable).
- Before adoption the sword appeared as fixed layout, Alice had no placed or observed-empty sighting, and the loot act lacked a source for both live recipients; the two mapper-drop mutants each fail their unit test and the v1alpha1 mutant also fails the played sighting test — [slice branch](https://github.com/KirkDiggler/rpg-api/compare/dev...feat/server-tells-lootable).
- The first `make test` found five atlas fixtures with stale bytes: old and adopted Go module graphs project thirteen fixtures, and deleting only 321 new `"lootable": false` lines from the adopted output restores the five changed files byte for byte; the other eight do not change — [atlas fixtures](https://github.com/KirkDiggler/rpg-api/tree/feat/server-tells-lootable/internal/dungeons/testdata/atlas).

## Mistaken

- The first grouped unit-test filter anchored the whole v1alpha2 suite/subtest path as one alternative and selected no tests in that package; a suite/subtest filter with separate anchors showed the mapper was red before adding the copy — [v1alpha2 test](https://github.com/KirkDiggler/rpg-api/blob/feat/server-tells-lootable/internal/handlers/dnd5e/session/v1alpha2/convert_act_test.go).
