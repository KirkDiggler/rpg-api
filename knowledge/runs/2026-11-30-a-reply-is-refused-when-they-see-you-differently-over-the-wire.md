# Run — 2026-11-30 — a reply is refused when they see you differently than when you looked, over the wire

## Shipped

- The server runs encounter v0.276.0 and session v0.235.0; every Speak row for a line said to a creature is served with its revision (the one case of `speakOptionHoldConsistent` that refused it is gone); two acceptance tests show the stale reply is ABORTED with nothing spent and that the next look offers the line again — [slice 8c](https://github.com/KirkDiggler/rpg-project/issues/1367).

## Decided

- The message is asserted two ways: it ends with the sentence, and, separately, the whole text is exactly `speak: <sentence>`, so a change of the prefix is decided, not silent; `sdkerr` is unchanged — [amendment](https://github.com/KirkDiggler/rpg-project/issues/1367#issuecomment-7270472223).
- The entry `revision_on_no_interaction` of `TestSpeakOptionsToProto_InconsistentHoldIsRefused` is deleted, the removed case's own pin — [edit comment](https://github.com/KirkDiggler/rpg-project/issues/1367).

## Found

- On the pins and the guard alone, two tests failed: that pinned entry, and the new test's exact-message assertion (the refusal crosses as `speak: <sentence>`) — [failures comment](https://github.com/KirkDiggler/rpg-project/issues/1367).
- `go test -short -race ./...` also runs the session acceptance tests — [slice 8c](https://github.com/KirkDiggler/rpg-project/issues/1367).

## Mistaken

- The brief asked for the bare sentence; the Manager's verb prefix crosses, so the slice stopped on a gap until the assertion was corrected — [gap](https://github.com/KirkDiggler/rpg-project/issues/1367#issuecomment-7270472223).
