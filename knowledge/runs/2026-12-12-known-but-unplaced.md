# A remembered member need not have a position

## Shipped
- [Ownership audit](https://github.com/KirkDiggler/rpg-api/issues/1049): GetView keeps both a sighting with no known position and a remembered position. The default shared-view castle walk remains; the own-view plain-walk repeat and its budget exception are gone.

## Decided
- [Encounter v0.333.2](https://github.com/KirkDiggler/rpg-toolkit/blob/rulebooks/dnd5e/encounter/v0.333.2/rulebooks/dnd5e/encounter/encounter_test.go) checks the visible old cell is empty after a plain walk. Its castle passage test checks two witnesses remain aware of the mover without locating them. The API still walks the own-view grate relocation; this slice removes only the extra gatehouse launch.

## Found
- [Session v0.280.0](https://github.com/KirkDiggler/rpg-toolkit/blob/rulebooks/dnd5e/session/v0.280.0/rulebooks/dnd5e/session/seen_internal_test.go) projects unknown location to a retained sighting with nil Seen. Forcing the API to substitute a zero cell failed the new handler test.

## Mistaken
- The original [two-walk allowance](https://github.com/KirkDiggler/rpg-api/blob/e3276e69/.github/testbudget/rpg-api.allow) was not needed for one walk. At the same local revision under race: 14.27s for both before, 7.04–7.31s for shared view after. Not a CI job saving.
