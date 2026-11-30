# Run — 2026-11-30 — a guard who sees an escaped prisoner shouts in that step, over the wire

## Shipped

- The server runs encounter v0.275.0 and session v0.234.0; the front gate fixture is the toolkit's site at that tag; one acceptance test shows the shout, the stopped walk and the formed fight in the Move that made the sighting. No production code changed — [slice 7r](https://github.com/KirkDiggler/rpg-project/issues/1361).

## Decided

- The fight is shown over the wire by the Move's `formed` (order holds alice and gate-1), one fight-formed clock act in her story from that Move, and her turn clock; the issue left which to the builder — [slice 7r](https://github.com/KirkDiggler/rpg-project/issues/1361).
- The shout's act tag is asserted equal to the tag of the walk acts of the same Move — [slice 7r](https://github.com/KirkDiggler/rpg-project/issues/1361).

## Found

- On the pins alone, only the new test failed (old fixture has no gap in the cells' wall); `dev` already ran the new timing for `TestAcceptance_AGuardsOwnMachineMarchesAPlayerPieceByPiece`, so no existing test was edited — [pins comment](https://github.com/KirkDiggler/rpg-project/issues/1361#issuecomment-7265592388).
- The first round stopped on the material channels field in `internal/notedwords`, answered by its own lane in rpg-api#1299 — [gap](https://github.com/KirkDiggler/rpg-project/issues/1361#issuecomment-7263684753).

## Mistaken

- none observed — [slice 7r](https://github.com/KirkDiggler/rpg-project/issues/1361).
