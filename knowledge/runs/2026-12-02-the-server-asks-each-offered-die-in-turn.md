# Run — 2026-12-02 — the member is asked, the table is not S4 the server pins the engine that asks about each offered die in turn

Slice [rpg-project#1415](https://github.com/KirkDiggler/rpg-project/issues/1415) of story [rpg-project#989](https://github.com/KirkDiggler/rpg-project/issues/989). Base: `rpg-api` `dev` at [`deb96370`](https://github.com/KirkDiggler/rpg-api/commit/deb96370).

## Shipped

- Pins moved to session v0.241.0, resolution v0.91.0, rulebooks/dnd5e v0.258.0 and encounter v0.285.0, plus one gate-of-three acceptance test where a member holding Guidance then Bardic Inspiration is asked about each in turn — [rpg-project#1415](https://github.com/KirkDiggler/rpg-project/issues/1415).

## Decided

- Encounter v0.285.0, exactly what session v0.241.0 requires; v0.286.0 (a thing that keeps notes) is not taken — [rpg-project#1415](https://github.com/KirkDiggler/rpg-project/issues/1415).
- The test stands on the gate of three with its own small setup, never a helper that loads the castle, and asserts only what the wire carries: the second roll-window act, the next React row's new declaration id and ref, no landed roll between, one landed roll after the second answer — [rpg-project#1415](https://github.com/KirkDiggler/rpg-project/issues/1415).
- Bob's step while alice is asked goes back along the road to (-6,11), a cell the walk already crossed — [first comment](https://github.com/KirkDiggler/rpg-project/issues/1415#issuecomment-7331425670).

## Found

- A question's close is not on the wire: `BeatRollWindowClosed` is record-only in session v0.241.0 and `ReactResponse` names no window, so the two questions are told apart by the offer's ref and the declaration id only — [act_family.go at v0.241.0](https://github.com/KirkDiggler/rpg-toolkit/blob/rulebooks/dnd5e/session/v0.241.0/rulebooks/dnd5e/session/act_family.go#L65).
- No existing test fails at the new pins and nothing stops building; the full local race run takes about 490 s and many acceptance tests already pass 10 s before the move — [failing-test comment](https://github.com/KirkDiggler/rpg-project/issues/1415#issuecomment-7331618129).

## Mistaken

- The new test first stepped bob onto alice's own cell and the server refused the move as a bad position; the cell was changed to a road cell — [failing-test comment](https://github.com/KirkDiggler/rpg-project/issues/1415#issuecomment-7331618129).
- The test and helper were written before the Rests-on comment was posted (no pin and no existing test had moved); the comment says so — [first comment](https://github.com/KirkDiggler/rpg-project/issues/1415#issuecomment-7331425670).
