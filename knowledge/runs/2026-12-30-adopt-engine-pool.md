# Run — 2026-12-30 — rpg-api adopts the engine pool

Slice [rpg-project#1995](https://github.com/KirkDiggler/rpg-project/issues/1995) of [rpg-project#1947](https://github.com/KirkDiggler/rpg-project/issues/1947). Base: `dev` at [f04bd6ae](https://github.com/KirkDiggler/rpg-api/commit/f04bd6ae).

## Shipped

- Toolkit pins moved to `rulebooks/dnd5e` v0.335.1, `resolution` v0.116.1, `session` v0.305.1, `mechanics/effects` v0.10.1; `mechanics/resources` dropped by tidy; no production file changed — [rests-on](https://github.com/KirkDiggler/rpg-project/issues/1995#issuecomment-8237323028).
- `ResetType:` removed from 26 `RecoverableResourceData` literals in nine test files, no number changed — [provider change](https://github.com/KirkDiggler/rpg-toolkit/pull/3169).

## Decided

- The level 4 fighter's saved `spell_slot_1` (0 of 3) in `TestStartEncounter_FirstAdmissionPersistsCompleteLongRestOutcomes` is deleted with its assertion: no fighter row gives a slot pool, and the issue's Path 3 allows deleting a made-up pool; the barbarian's Rage (0 → 3) still carries "a spent long-rest pool reads full after first admission" — [issue Path 3](https://github.com/KirkDiggler/rpg-project/issues/1995), [ruling](https://github.com/KirkDiggler/rpg-project/issues/1992#issuecomment-8236027941).

## Found

- `dev` already pinned `session` v0.305.0, so the session crossing is only the v0.305.1 patch (rpg-toolkit#3180) — [rests-on](https://github.com/KirkDiggler/rpg-project/issues/1995#issuecomment-8237323028).
- `internal/sandboxseed` production code writes no pool; the made-up `hit-dice` key lives only in the gallery clone test, which never loads through the rulebook — [issue Path 4](https://github.com/KirkDiggler/rpg-project/issues/1995).
- No rpg-api test spends a class pool and then short-rests; the nearest spends Action Surge — [issue](https://github.com/KirkDiggler/rpg-project/issues/1995).

## Mistaken

- none observed — [issue](https://github.com/KirkDiggler/rpg-project/issues/1995).
