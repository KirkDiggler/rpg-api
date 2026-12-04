# Run — 2026-12-06 — The turn limit and a seat's turns left reach the wire (api)

The server part of [rpg-project#1530](https://github.com/KirkDiggler/rpg-project/issues/1530) (story [rpg-project#1458](https://github.com/KirkDiggler/rpg-project/issues/1458)). Base: `rpg-api` `dev` at `1c620759`.

## Shipped

- Session `v0.260.0` (with `rulebooks/dnd5e v0.270.0`, encounter `v0.309.0`): `Cheat.UsesPerHand` reaches `TableCheat.uses_per_hand`, and a seat's own `TurnsLeft` reaches `TableHandSeat.turns_left` with real presence (unset is no limit or not your seat; zero is set) — [rpg-project#1530](https://github.com/KirkDiggler/rpg-project/issues/1530).
- A compared step found in a member's story is now dropped silently (logged server-side) on a story read, the stream's replay and the live path, instead of going out as a refused act — [rpg-project#1529](https://github.com/KirkDiggler/rpg-project/issues/1529).

## Found

- With the compare dropped on player paths, making the engine's second compare public no longer shows on any stream, so the second-turn tests break the turned step's audience instead — [rpg-project#1530](https://github.com/KirkDiggler/rpg-project/issues/1530).
