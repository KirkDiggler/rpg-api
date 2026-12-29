# Run — 2026-12-29 — Classes to level 3 S4 the server offers the archetype choice

Slice [rpg-project#1955](https://github.com/KirkDiggler/rpg-project/issues/1955) of story [rpg-project#1949](https://github.com/KirkDiggler/rpg-project/issues/1949). Base: `rpg-api` `dev` at [`e5486c89`](https://github.com/KirkDiggler/rpg-api/commit/e5486c89).

## Shipped

- `GetNextLevel` projects the session's subclass kind as `CHOICE_CATEGORY_SUBCLASS` with `SubclassOptions`; `LevelUp` reads a `SubclassSelection` back as the subclass ref, returns the re-read sheet's statuses, and `Character.subclass` is set — [#1421](https://github.com/KirkDiggler/rpg-api/pull/1421).
- Pins: protos `gen/go` at `50a5331f6322` (tagged `v0.1.324`), `rulebooks/dnd5e` `v0.327.0`, `session` pseudo-version at `458573ca2c82` of unmerged rpg-toolkit#3146 — [#1421](https://github.com/KirkDiggler/rpg-api/pull/1421).

## Decided

- An option the wire cannot name fails the read as INTERNAL naming the ref, and an unspecified subclass answer is INVALID_ARGUMENT; both are the issue's path steps 3 and 4 — [rpg-project#1955](https://github.com/KirkDiggler/rpg-project/issues/1955).
- The session is pinned by commit, not tag, on the lead's instruction while rpg-toolkit#3146 is in review; the PR stays draft until the tag — [rests-on comment](https://github.com/KirkDiggler/rpg-project/issues/1955#issuecomment-8202212006).

## Found

- With the session at `458573ca2c82`, druid and wizard still have no offerable level 2: the rulebook offers their subclass requirement with no options, so the stale #1767 reason in `classesWithNoOfferableLevelTwo` no longer names the cause — [gap](https://github.com/KirkDiggler/rpg-project/issues/1955#issuecomment-8202561409).
- `classes.Subclass` and `core.ID` are both aliases of `string`; a conversion between them is flagged by `unconvert` — [#1421](https://github.com/KirkDiggler/rpg-api/pull/1421).
- A booted server over its own Redis answers `GetNextLevel` for a level 2 fighter at 900 experience with `fighter-archetype` → `[SUBCLASS_CHAMPION]`, and `LevelUp` with Champion returns `CONDITION_ID_IMPROVED_CRITICAL` — [#1421](https://github.com/KirkDiggler/rpg-api/pull/1421).

## Mistaken

- `TestLevelUpSubmissions_RefuseAnUnspecifiedSubclass` first passed before any code, because the old category refusal also answered INVALID_ARGUMENT naming the choice; it now asserts the refusal is not the "only spells and cantrips" one, and fails red without the change — [#1421](https://github.com/KirkDiggler/rpg-api/pull/1421).
