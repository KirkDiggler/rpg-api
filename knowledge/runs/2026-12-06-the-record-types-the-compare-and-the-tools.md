# Run — 2026-12-06 — The record types the compare and the table tools (api)

Part of [rpg-project#1529](https://github.com/KirkDiggler/rpg-project/issues/1529) (story [rpg-project#1458](https://github.com/KirkDiggler/rpg-project/issues/1458)), after rpg-api#1345. Base: `rpg-api` `dev` at `2496f8d9`.

## Shipped

- The record path types a `compared` entry (the turner, the cheat total, every score, who beat it), `shareable` on a `spotted` step, the table tools' kinds and a fine's `payee`; protos `gen/go` at the commit of `v0.1.307`, session `v0.259.0` (with `rulebooks/dnd5e v0.269.0`, which carries the tool steps and the payee) — [rpg-project#1529](https://github.com/KirkDiggler/rpg-project/issues/1529).
- Three guards: a player's path refuses a compared step; scores and beaten seats are set for a compared step only; only the record path may spell one.

- `ErrBarred` and `ErrTableClosed`, new at session `v0.259.0`, are FAILED_PRECONDITION with the session's sentence, in the table's group — [rpg-project#1529](https://github.com/KirkDiggler/rpg-project/issues/1529).

## Found

- A public step's audience names every member of the run, seated or not (an unseated member is in a `shown` step's audience), while a step told to "the others" names the other seats only; the screen reads "everyone at the table" by comparing an audience with the table's seats — [rpg-project#1529](https://github.com/KirkDiggler/rpg-project/issues/1529).
