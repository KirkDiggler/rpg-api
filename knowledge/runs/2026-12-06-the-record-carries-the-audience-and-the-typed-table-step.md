# Run — 2026-12-06 — The record read carries each entry's audience and the typed table step (api)

The rpg-api prerequisite of [rpg-project#1529](https://github.com/KirkDiggler/rpg-project/issues/1529) (story [rpg-project#1458](https://github.com/KirkDiggler/rpg-project/issues/1458)). Base: `rpg-api` `dev` at `bf70a54c`.

## Shipped

- `recordEventToProto` fills `audience` from the session's `Audience` as recorded, and for a `table_step` entry fills `table_step` through `session.TableStepOfRecord` and the act path's own `tableStepToProto`; both `GetRecord` and `StreamRecord` carry it — [rpg-project#1529](https://github.com/KirkDiggler/rpg-project/issues/1529).
- Pins: protos `gen/go` at the commit of `v0.1.306`, session `v0.258.0` (with `rulebooks/dnd5e v0.268.0` and encounter `v0.307.0`).

## Decided

- A row that cannot be typed (an unreadable row, a kind with no wire word) leaves `table_step` unset and keeps the raw fields; the error is logged and the read goes on — [rpg-project#1529](https://github.com/KirkDiggler/rpg-project/issues/1529).

## Found

- `compared` decodes in the session but has no wire kind (it is told to no player), so its entry carries an empty audience, no typed step and its raw fields; the screen reads the compare from `fields_json` or the wire gains a kind — [rpg-project#1529](https://github.com/KirkDiggler/rpg-project/issues/1529).
