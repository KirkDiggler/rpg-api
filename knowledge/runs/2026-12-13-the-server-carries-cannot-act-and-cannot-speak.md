# Run — 2026-12-13 — The server carries cannot act and cannot speak

Slice [rpg-project#1766](https://github.com/KirkDiggler/rpg-project/issues/1766) of story [rpg-project#1670](https://github.com/KirkDiggler/rpg-project/issues/1670). Base: `rpg-api` `dev` at [`a77176a5`](https://github.com/KirkDiggler/rpg-api/commit/a77176a5a20238c439be72a82dcafc2197cc3763).

## Shipped

- Pin `rulebooks/dnd5e` v0.309.0, `encounter` v0.336.1, and `session` v0.282.0 — [slice PR by head branch](https://github.com/KirkDiggler/rpg-api/pulls?q=is%3Apr+head%3Afeat%2Fthe-server-carries-cannot-act-and-cannot-speak).
- Pass the three refusal sentences through `StatusErrorFor` as `FailedPrecondition`, with tests for one hold, two holds, and each bare sentinel — [slice PR by head branch](https://github.com/KirkDiggler/rpg-api/pulls?q=is%3Apr+head%3Afeat%2Fthe-server-carries-cannot-act-and-cannot-speak).

## Decided

- A new session refusal's pin and its case in `StatusErrorFor` land in one pull request · options: pin first, cases after · because: an unknown refusal reaches the player as an internal error with raw text · [rpg-project#1766](https://github.com/KirkDiggler/rpg-project/issues/1766).

## Found

- On the pins-only commit, `TestStatusError_MapsEverySDKSentinel` flagged `ErrCannotAct`, `ErrCannotSpeak`, and `ErrCannotAnswer`; the remaining short race test groups passed — [pins-only commit](https://github.com/KirkDiggler/rpg-api/commit/5547583b6536b8bdeb266b4d8d7898bef23aa1d2).

## Mistaken

- None observed — [rpg-project#1766](https://github.com/KirkDiggler/rpg-project/issues/1766).
