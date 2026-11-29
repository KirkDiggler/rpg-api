# Run — 2026-11-29 — a march of several is told together, over the wire (api)

Slice [rpg-project#1343](https://github.com/KirkDiggler/rpg-project/issues/1343) of story [rpg-project#989](https://github.com/KirkDiggler/rpg-project/issues/989). Base: `rpg-api` `dev` at `5a038801`.

## Shipped

- `go.mod`, `go.sum`: session v0.230.0 to v0.231.0; nothing else moved — [rpg-project#1343](https://github.com/KirkDiggler/rpg-project/issues/1343).
- `internal/integration/session/march_together_acceptance_test.go`: two players marched by `march-all` are each told fade out and words before any relocation, their own set down with both ends, then their own fade in — [rpg-project#1343](https://github.com/KirkDiggler/rpg-project/issues/1343).

## Decided

- The test reads each player's whole story (their own and the other's relocation count) rather than only live acts; the issue named "the acts that player receives" — [rpg-project#1343](https://github.com/KirkDiggler/rpg-project/issues/1343).

## Found

- With the pin alone nothing failed to build or test; no production code changed — [rpg-project#1343](https://github.com/KirkDiggler/rpg-project/issues/1343).
- Before the pin the new test failed for bob only: his fade out and words came at 20, after the first relocation at 15 — [rpg-project#1343](https://github.com/KirkDiggler/rpg-project/issues/1343).

## Mistaken

- none observed
