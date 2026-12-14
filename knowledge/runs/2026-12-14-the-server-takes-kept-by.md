# Run — 2026-12-14 — The server takes a status kept by its giver

Slice [rpg-project#1783](https://github.com/KirkDiggler/rpg-project/issues/1783) of story [rpg-project#1670](https://github.com/KirkDiggler/rpg-project/issues/1670). Base: `rpg-api` `dev` at [`45bc35d0`](https://github.com/KirkDiggler/rpg-api/commit/45bc35d082cc77721174050354a1206427c0d90f).

## Shipped

- Pin rules v0.313.0, encounter v0.338.0, resolution v0.111.0, and session v0.284.0 without changing server code — [slice PR by head branch](https://github.com/KirkDiggler/rpg-api/pulls?q=is%3Apr+head%3Achore%2Fthe-server-takes-kept-by).

## Decided

- Land all four pins in one PR · options: adopt the rules release first or take the four releases together · because: the rules release admits `kept_by: giver` but the older session gives it incorrectly — [rpg-project#1783](https://github.com/KirkDiggler/rpg-project/issues/1783).

## Found

- Tidy refreshed the checksums for the four releases and did not move another requirement — [slice PR by head branch](https://github.com/KirkDiggler/rpg-api/pulls?q=is%3Apr+head%3Achore%2Fthe-server-takes-kept-by).

## Mistaken

- None observed — [rpg-project#1783](https://github.com/KirkDiggler/rpg-project/issues/1783).
