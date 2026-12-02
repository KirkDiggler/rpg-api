# Run — 2026-12-02 — a cast kept up on another member, the server pins it (api)

Slice [rpg-project#1433](https://github.com/KirkDiggler/rpg-project/issues/1433) of story [rpg-project#989](https://github.com/KirkDiggler/rpg-project/issues/989). Base: `rpg-api` `dev` at `6364541c`.

## Shipped

- Pins: session v0.241.1 to v0.241.4, resolution v0.91.1 to v0.91.2; `go mod tidy` moved nothing else — [rpg-project#1433](https://github.com/KirkDiggler/rpg-project/issues/1433).
- Two tests on the gate of three over a real Guidance cast: the caster equips and unequips while her cast stands on an ally; the ally leaves and her stored sheet takes no die — [rpg-project#1433](https://github.com/KirkDiggler/rpg-project/issues/1433).

## Decided

- Test 3 (an ending closes the run clean) is left out: the gate of three has no ending, only the castle does — [rests-on comment](https://github.com/KirkDiggler/rpg-project/issues/1433#issuecomment-7335844700).
- The equip door is the character service's EquipItem and UnequipItem, which route through the run for a seated character; the item is the cleric's mace in the main hand — [rests-on comment](https://github.com/KirkDiggler/rpg-project/issues/1433#issuecomment-7335844700).

## Found

- At the old pins the wire answers an equip with a bare "character data unavailable"; the engine's cause ("requires missing holder") shows only on the session Manager's own error — [rests-on comment](https://github.com/KirkDiggler/rpg-project/issues/1433#issuecomment-7335844700).
- Before any change, `make pre-commit` passed (0 lint issues) in 8m32s — [rests-on comment](https://github.com/KirkDiggler/rpg-project/issues/1433#issuecomment-7335844700).

## Mistaken

- none observed — [rpg-project#1433](https://github.com/KirkDiggler/rpg-project/issues/1433).
