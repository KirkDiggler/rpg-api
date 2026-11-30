# Run — 2026-11-30 — the words conversion suite costs what the test budget allows (api)

Slice [rpg-project#1363](https://github.com/KirkDiggler/rpg-project/issues/1363) of story [rpg-project#989](https://github.com/KirkDiggler/rpg-project/issues/989). Base: `rpg-api` `dev` at `b5752ff5`.

## Shipped

- `internal/notedwords/convert_test.go`: fixtures read and the castle converted once, copies handed out; the suite split into three top-level tests sharing one base, no assertion changed — [rpg-project#1363](https://github.com/KirkDiggler/rpg-project/issues/1363).

## Decided

- Way 1 (do once) and way 2 (own top-level tests) both, because the four castle Loads (about 1s each under -race) stay and way 1 alone left one top-level test near 6s — [rpg-project#1363](https://github.com/KirkDiggler/rpg-project/issues/1363).
- The Wall and Material tests keep their own Load, since they change the loaded value in place — [rpg-project#1363](https://github.com/KirkDiggler/rpg-project/issues/1363).

## Found

- Before: `TestConvertSuite` 7.31s; one `dungeonspec.Load` about 0.97s, one `Convert` 0.12s, `SetupTest` 0.15s run 9 times — [rpg-project#1363](https://github.com/KirkDiggler/rpg-project/issues/1363).
- After: `TestConvertSuite` 0.23-0.50s, `TestConvertComparisonSuite` 2.85s, `TestConvertAuthoredIntentSuite` 2.61s — [rpg-project#1363](https://github.com/KirkDiggler/rpg-project/issues/1363).

## Mistaken

- none observed
