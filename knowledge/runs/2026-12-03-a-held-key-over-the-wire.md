# Run — 2026-12-03 — a key is held, and a held key reaches the player, the server (api)

Slice [rpg-project#1498](https://github.com/KirkDiggler/rpg-project/issues/1498) of story [rpg-project#1448](https://github.com/KirkDiggler/rpg-project/issues/1448). Base: `rpg-api` `dev` at `ac8d12b6`.

## Shipped

- Pins: encounter v0.298.0 to v0.300.0, session v0.247.0 to v0.249.0; `go mod tidy` moved nothing else — [rpg-project#1498](https://github.com/KirkDiggler/rpg-project/issues/1498).
- The keyed-lock acceptance tests pick the key up with the wire's hold verb instead of being given it by a line, and three new tests play the ruling: only the holder opens the gate, a key is not carried into a new run, and a key a guard holds cannot be picked up — [rpg-project#1498](https://github.com/KirkDiggler/rpg-project/issues/1498).

## Decided

- The keyed-lock helpers take the site and the run as fields so one scene can launch a second run on the same site; the two edited tests change only how the key arrives — [facts comment](https://github.com/KirkDiggler/rpg-project/issues/1498#issuecomment-7370487306).
- Both members leave the first run by Exit, which does not end it (the guards stay, so it stays open), and the second run is launched on the same site with the same characters through the harness's launch, as every scene's setup does; the ruling is proven because a new run is a new encounter with a new record of who holds what — [Amendment 1](https://github.com/KirkDiggler/rpg-project/issues/1498#issuecomment-7371215431).
- "In the new run the key lies on the floor again" is shown by bob picking it up there while alice, who sees him do it, holds nothing; the atlas read does not list the key before it is held, so it is not the witness — [facts comment](https://github.com/KirkDiggler/rpg-project/issues/1498#issuecomment-7370487306).
- A hold of a key a guard holds comes out as `FailedPrecondition` ("prop is already held") through the existing mapping, so no error mapping is added — [facts comment](https://github.com/KirkDiggler/rpg-project/issues/1498#issuecomment-7370487306).

## Found

- Only two existing tests failed at the new pins, both because the key is no longer a line's gift — [facts comment](https://github.com/KirkDiggler/rpg-project/issues/1498#issuecomment-7370487306).
- A custom item named as a key is told at validation at the key's own path, with a sentence beginning "a key is a thing held" — [facts comment](https://github.com/KirkDiggler/rpg-project/issues/1498#issuecomment-7370487306).

## Mistaken

- none observed — [rpg-project#1498](https://github.com/KirkDiggler/rpg-project/issues/1498).
