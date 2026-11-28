# Run — 2026-11-28 — Unreal S7 fixture serves StoryService

Slice [rpg-project#1308](https://github.com/KirkDiggler/rpg-project/issues/1308) of story [rpg-project#1237](https://github.com/KirkDiggler/rpg-project/issues/1237). Base: `rpg-api` `dev` at [`9cfd8e77`](https://github.com/KirkDiggler/rpg-api/commit/9cfd8e77be5f07e1224271563d8f407cc30a6bdc).

## Shipped

- The Unreal spike fixture registers the existing seated StoryService beside Session and Record; a network test reads a replayed act as Alice — [rpg-project#1308](https://github.com/KirkDiggler/rpg-project/issues/1308).

## Decided

- The fixture uses the acceptance harness's story handler and keeps the production Dev auth interceptors; the client re-pin remains separate — [re-pin ruling](https://github.com/KirkDiggler/rpg-project/issues/1308#issuecomment-7246195588).

## Found

- The regression test receives `Unimplemented: unknown service` before registration; after registration the TCP fixture sends a `CLOCK_MARK_JOINED` act for Alice in `castle_1` — [rpg-project#1308](https://github.com/KirkDiggler/rpg-project/issues/1308).

## Mistaken

- none observed
