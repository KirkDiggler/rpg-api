# Run — 2026-12-02 — the gate reacts to what its lines told it S-server the server ships the gate that reacts to what its lines told it

Slice [rpg-project#1420](https://github.com/KirkDiggler/rpg-project/issues/1420) of story [rpg-project#1408](https://github.com/KirkDiggler/rpg-project/issues/1408). Base: `rpg-api` `dev` at [`b0d39a02`](https://github.com/KirkDiggler/rpg-api/commit/b0d39a02).

## Shipped

- Encounter pin moved to v0.291.0 (session stays v0.241.0), `content/the-mad-king.yaml` byte-identical to the pinned castle, the gate of three re-authored to give and wait on `gate-claim`, and three tests on the gate of three — [rpg-project#1420](https://github.com/KirkDiggler/rpg-project/issues/1420).

## Decided

- Ten rows tell the gate `gate-claim`: the five claims (troupe, sparring, straggler, with-them, the captain's guest), each way; `gate-claim` is last of every list — [rests-on comment](https://github.com/KirkDiggler/rpg-project/issues/1420#issuecomment-7333139072).
- `never-alive` and every unchecked line tell the gate nothing, as "Stand aside or bleed." does in the castle — [rests-on comment](https://github.com/KirkDiggler/rpg-project/issues/1420#issuecomment-7333139072).
- A line that tells nothing is tested by taking the troupe failure's `gate-claim` out of the site in the test, not by adding a spoken line to the site — [failing-test comment](https://github.com/KirkDiggler/rpg-project/issues/1420#issuecomment-7333332359).

## Found

- Re-authored with lists, the gate of three does not load at encounter v0.285.0 (`cannot unmarshal !!seq into dungeonspec.giveBody`); at v0.289.1 two members in sight seize on one failed claim; v0.290.0 fixes it — [failing-test comment](https://github.com/KirkDiggler/rpg-project/issues/1420#issuecomment-7333332359).
- No existing test fails at the new pin and no server code reads a row's `give`; the atlas fixture and the content-hash pins hold unedited — [failing-test comment](https://github.com/KirkDiggler/rpg-project/issues/1420#issuecomment-7333332359).

## Mistaken

- The first draft of the silent-claim test compared whole sites with `NotEqual`, which printed the 700-line site on failure; it now compares as a bool — [failing-test comment](https://github.com/KirkDiggler/rpg-project/issues/1420#issuecomment-7333332359).
