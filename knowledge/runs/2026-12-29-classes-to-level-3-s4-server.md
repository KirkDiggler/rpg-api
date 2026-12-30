# Run — 2026-12-29 — Classes to level 3 S4 the server offers the archetype choice

Slice [rpg-project#1955](https://github.com/KirkDiggler/rpg-project/issues/1955) of story [rpg-project#1949](https://github.com/KirkDiggler/rpg-project/issues/1949). Base: `rpg-api` `dev` at [`e5486c89`](https://github.com/KirkDiggler/rpg-api/commit/e5486c89).

## Shipped

- `GetNextLevel` projects the session's subclass kind as `CHOICE_CATEGORY_SUBCLASS` with `SubclassOptions`; `LevelUp` reads a `SubclassSelection` back as the subclass ref, returns the re-read sheet's statuses, and `Character.subclass` is set — [#1421](https://github.com/KirkDiggler/rpg-api/pull/1421).
- Pins: protos `gen/go` at `50a5331f6322` (tagged `v0.1.324`), `rulebooks/dnd5e` `v0.327.0`, `session` `v0.303.0` (rpg-toolkit#3146 merged; the first push pinned its head `458573ca2c82`) — [#1421](https://github.com/KirkDiggler/rpg-api/pull/1421).
- `levelChoiceSubmissions` refuses a second answer to one choice id as INVALID_ARGUMENT — [#1421](https://github.com/KirkDiggler/rpg-api/pull/1421).

## Decided

- An option the wire cannot name fails the read as INTERNAL naming the ref, and an unspecified subclass answer is INVALID_ARGUMENT; both are the issue's path steps 3 and 4 — [rpg-project#1955](https://github.com/KirkDiggler/rpg-project/issues/1955).
- At most one submission per choice id reaches the session, refused otherwise as INVALID_ARGUMENT: added to the issue's path by the lead after the session review found the rulebook records two answers to one archetype choice with the first winning (rpg-toolkit#3147) — [rpg-toolkit#3147](https://github.com/KirkDiggler/rpg-toolkit/issues/3147).

## Found

- Druid and wizard still have no offerable level 2 with subclass-as-a-choice in the session: none of their subclasses has grants (`classes.SubclassHasGrants` is false for circle-land, circle-moon and all eight wizard traditions), so the rulebook offers the choice with no options. The comment and reason strings in `classesWithNoOfferableLevelTwo` now say so; keys and assertions unchanged, ruled by the lead — [gap](https://github.com/KirkDiggler/rpg-project/issues/1955#issuecomment-8202561409).
- `classes.Subclass` and `core.ID` are both aliases of `string`; a conversion between them is flagged by `unconvert` — [#1421](https://github.com/KirkDiggler/rpg-api/pull/1421).
- A booted server over its own Redis answers `GetNextLevel` for a level 2 fighter at 900 experience with `fighter-archetype` → `[SUBCLASS_CHAMPION]`, and `LevelUp` with Champion returns `CONDITION_ID_IMPROVED_CRITICAL` — [#1421](https://github.com/KirkDiggler/rpg-api/pull/1421).

- `session` `v0.303.0` differs from `458573ca2c82` by rpg-toolkit#3141 (the pre-choice attack dice kept in the roll window: `act_bodies.go`, `landings.go`), which merged first; the archetype code is the same — [rpg-toolkit#3141](https://github.com/KirkDiggler/rpg-toolkit/pull/3141).

## Mistaken

- `TestLevelUpSubmissions_RefuseAnUnspecifiedSubclass` first passed before any code, because the old category refusal also answered INVALID_ARGUMENT naming the choice; it now asserts the refusal is not the "only spells and cantrips" one, and fails red without the change — [#1421](https://github.com/KirkDiggler/rpg-api/pull/1421).
