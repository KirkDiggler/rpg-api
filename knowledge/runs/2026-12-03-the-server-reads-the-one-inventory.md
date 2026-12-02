# Run — 2026-12-03 — the server reads the one inventory (api)

Slice [rpg-project#1456](https://github.com/KirkDiggler/rpg-project/issues/1456) of story [rpg-project#1448](https://github.com/KirkDiggler/rpg-project/issues/1448). Base: `rpg-api` `dev` at `92f4671c`.

## Shipped

- Pins: `rulebooks/dnd5e` v0.258.0 to v0.260.0, resolution v0.91.2 to v0.92.0, session v0.242.0 to v0.243.0; `go mod tidy` moved nothing else — [rpg-project#1456](https://github.com/KirkDiggler/rpg-project/issues/1456).
- The two v1alpha1 mappers (the character message and `GetCharacterInventory`) share one function that says an authored row with its own id, a quantity of one and its name as `custom_name`, never an empty id or a zero count — [rpg-project#1456](https://github.com/KirkDiggler/rpg-project/issues/1456).
- Unit tests on both mappers and on the v2 mapping, and one acceptance test that loots an authored cloak and reads the character — [rpg-project#1456](https://github.com/KirkDiggler/rpg-project/issues/1456).

## Decided

- An authored row is mapped, not left out: the message has an id, a count and a `custom_name`, which is what an honest row needs; the cost is that `item_id` is documented as an `Equipment.id` and an authored id is not one — [facts comment](https://github.com/KirkDiggler/rpg-project/issues/1456#issuecomment-7359554318).
- The authored worth is not shown as the v2 price: the price is the server-recomputed `PriceOf` a trade must match, and the toolkit's view does not carry the worth; carried forward as its own wire field — [facts comment](https://github.com/KirkDiggler/rpg-project/issues/1456#issuecomment-7359554318).
- The acceptance test reads the session module's `lieutenants-cloak-walk.yaml` from the pinned module as test data; no site of this repository has an authored item — [facts comment](https://github.com/KirkDiggler/rpg-project/issues/1456#issuecomment-7359554318).

## Found

- A loot of an authored item needs the launch to carry the site's key: launched without a `DungeonKey` the loot refuses with `has no record of where it was copied from`; the served launch passes one — [rpg-project#1456](https://github.com/KirkDiggler/rpg-project/issues/1456).
- Two existing test fixtures needed a stamp because `magicitems.New` now takes where the copy came from — [fixtures comment](https://github.com/KirkDiggler/rpg-project/issues/1456#issuecomment-7359624578).
- Every existing acceptance and sandboxseed test passes unedited at the new pins — [fixtures comment](https://github.com/KirkDiggler/rpg-project/issues/1456#issuecomment-7359624578).

## Mistaken

- none observed — [rpg-project#1456](https://github.com/KirkDiggler/rpg-project/issues/1456).
