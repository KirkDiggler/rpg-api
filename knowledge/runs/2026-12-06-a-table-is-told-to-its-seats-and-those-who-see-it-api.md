# Run — 2026-12-06 — A table is told to its seats and to those who can see it (api)

The rpg-api part of [rpg-project#1544](https://github.com/KirkDiggler/rpg-project/issues/1544) (ruling 16), story [rpg-project#1458](https://github.com/KirkDiggler/rpg-project/issues/1458). Base: `rpg-api` `dev` at `142d0949`.

## Shipped

- Session `v0.263.0` (with encounter `v0.310.0`; `rulebooks/dnd5e v0.271.0` and resolution `v0.96.0` stay as dev has them). No production code changed: the server passes through who the session tells, who it lists a table to, and how it refuses a move at a table out of sight — [rpg-project#1544](https://github.com/KirkDiggler/rpg-project/issues/1544).
- One new scene on a small fixture with a wall: a member behind it is told none of a table's public steps (stream and story), is shown no table, and gets the same refusal as for an unknown table id; once she walks to the line of the wall's gap she is shown the table and told from the next step, not the earlier ones; the record, in development mode, names the narrower audience and then the wider.

## Found

- Every existing assertion held at the new pin without a change: the walk site is one open room, so the member who never sat (the record test's dan, the cup test's carol) stands in sight. Their tests now say so, by comments and by the outcome they already assert.
