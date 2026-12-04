# Run — 2026-12-04 — a roll stays under the cup for a beat before it is shown (api)

The rpg-api part of [rpg-project#1523](https://github.com/KirkDiggler/rpg-project/issues/1523) (story [rpg-project#1458](https://github.com/KirkDiggler/rpg-project/issues/1458)). Base: `rpg-api` `dev` at `3c97bd2a`.

## Shipped

- The Show move reaches the session; every table move is stamped with the server's own clock (an injected `Now`, the wall clock by default), and nothing in a request is read for time — [rpg-project#1523](https://github.com/KirkDiggler/rpg-project/issues/1523).
- The cupped and shown steps, `slow`, `under_cup` and `roll_beat_seconds` are converted; the three cup refusals keep the session's sentence under FAILED_PRECONDITION.
- One acceptance test proves the roller's faces reach her stream, her `ListTables` and her move response, and reach neither a seated member nor a member not at the table by any of the three.

## Found

- The pins are a pseudo-version of the toolkit session draft until its tag exists — [rpg-toolkit#2753](https://github.com/KirkDiggler/rpg-toolkit/pull/2753).
