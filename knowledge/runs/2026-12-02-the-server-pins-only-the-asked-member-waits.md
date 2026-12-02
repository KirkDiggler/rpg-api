# Run — 2026-12-02 — the member is asked, the table is not S3 the server pins the engine where only the asked member waits

Slice [rpg-project#1403](https://github.com/KirkDiggler/rpg-project/issues/1403) of story [rpg-project#989](https://github.com/KirkDiggler/rpg-project/issues/989). Base: `rpg-api` `dev` at [`e95da5e2`](https://github.com/KirkDiggler/rpg-api/commit/e95da5e2).

## Shipped

- Pins moved to encounter v0.284.0 and session v0.240.0, plus one gate-of-three acceptance test where a free-roam check pauses on bob's Guidance die — [rpg-project#1403](https://github.com/KirkDiggler/rpg-project/issues/1403).

## Decided

- The new test stands on the gate of three (`testdata/the-gate-of-three.yaml`) with its own small setup, never a helper that loads the castle, because the castle scene ran 22.8 s against the 10 s budget; the DC 30 claim to gate-1 gives a free-roam check its roll pause — [rpg-project#1403](https://github.com/KirkDiggler/rpg-project/issues/1403).

## Found

- No production file moves: every freeze mapping (`ErrWindowOpen`, `ShortfallWindowOpen`, roll-window clock marks) is a pure sentinel mapping and the two combat `requireFrozenRows` tests pass unedited — [Rests-on comment](https://github.com/KirkDiggler/rpg-project/issues/1403#issuecomment-7329392073).

## Mistaken

- The first cut of the new test built its scene through the castle and took 22.8 s; `TestAcceptance_StatusReadsThePartySharing` was a budget trip already at 10.1 s because it launched the castle three times — now both stand on small sites — [rpg-project#1403](https://github.com/KirkDiggler/rpg-project/issues/1403). — [rpg-project#1403](https://github.com/KirkDiggler/rpg-project/issues/1403).
