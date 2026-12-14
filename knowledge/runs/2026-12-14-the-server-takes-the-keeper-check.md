# Run — 2026-12-14 — The server takes the site check for a keeper with no sheet

Slice [rpg-project#1785](https://github.com/KirkDiggler/rpg-project/issues/1785) of story [rpg-project#1670](https://github.com/KirkDiggler/rpg-project/issues/1670). Base: `rpg-api` `dev` at [`fac4ae83`](https://github.com/KirkDiggler/rpg-api/commit/fac4ae8338c5c4271570c121351c8c996945359e).

## Shipped

- Pin resolution v0.112.0 and session v0.285.1 without changing server code — [slice PR by head branch](https://github.com/KirkDiggler/rpg-api/pulls?q=is%3Apr+head%3Achore%2Fthe-server-takes-the-keeper-check).

## Decided

- Take the released site check and named refusal without a handler change · options: add a handler-specific refusal path or use the existing one · because: the server already forwards the site check's refusal path and message — [rpg-project#1785](https://github.com/KirkDiggler/rpg-project/issues/1785).

## Found

- Tidy refreshed the two releases' checksums and moved no other requirement — [slice PR by head branch](https://github.com/KirkDiggler/rpg-api/pulls?q=is%3Apr+head%3Achore%2Fthe-server-takes-the-keeper-check).

## Mistaken

- The issue named the older slice's occupied worktree path; the lead approved a fresh path without reusing it — [rpg-project#1785](https://github.com/KirkDiggler/rpg-project/issues/1785).
