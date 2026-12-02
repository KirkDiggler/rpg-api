# Run — 2026-12-02 — the spent cast die, the server pins it (api)

Slice [rpg-project#1425](https://github.com/KirkDiggler/rpg-project/issues/1425) of story [rpg-project#989](https://github.com/KirkDiggler/rpg-project/issues/989). Base: `rpg-api` `dev` at `88ed4143`.

## Shipped

- Pins: session v0.241.0 to v0.241.1, resolution v0.91.0 to v0.91.1; `go mod tidy` moved nothing else — [rpg-project#1425](https://github.com/KirkDiggler/rpg-project/issues/1425).
- Three tests on the gate of three play the scene over the wire to its end: spend, keep, and walk away while asked, each followed by another member's command and both members leaving — [rpg-project#1425](https://github.com/KirkDiggler/rpg-project/issues/1425).

## Decided

- Walking away is the fighter's four-step walk west along the yard, (-5,9) to (-8,9); one step leaves the question open, so the test walks until it is gone — [rests-on comment](https://github.com/KirkDiggler/rpg-project/issues/1425#issuecomment-7333894480).
- The spent die is recognised in the delivered roll as the one d4 term, the only d4 on the gate's check — [rpg-project#1425](https://github.com/KirkDiggler/rpg-project/issues/1425).

## Found

- At the old pins, spend fails at the cleric's Move with "bind applications: application cast:… requires missing member {alice dnd5e:conditions:guided …}"; keep and walk away pass there, since neither spends the die — [rests-on comment](https://github.com/KirkDiggler/rpg-project/issues/1425#issuecomment-7333894480).
- Before any change, `make pre-commit` passed (0 lint issues) in 8m09s — [rests-on comment](https://github.com/KirkDiggler/rpg-project/issues/1425#issuecomment-7333894480).

## Mistaken

- The first walk-away path stepped one cell and one diagonal, which the grid refuses or leaves the question open; probed the cells before settling — [rpg-project#1425](https://github.com/KirkDiggler/rpg-project/issues/1425).
