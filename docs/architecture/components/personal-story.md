# Personal Story: keyed door baseline

[Recipient evidence index](personal-story-coverage.md) — runnable alpha2 examples and explicit gaps.

The `dnd5e.api.session.v1alpha2.StoryService` exposes a recipient's story through `StreamEvents` and `GetStory`. A command response is not a story delivery. The integration harness calls the real handlers without a network hop.

## One journey

[`TestAcceptance_KeyedDoorStoryByRecipient`](../../../internal/integration/session/keyed_story_acceptance_test.go) uses the pinned session fixture: Alice holds the brass key, approaches the servants door and unlocks it once; Bob witnesses. Both histories contain Alice's one-cell approach. From each recipient's complete pre-unlock cursor, the test compares the catch-up suffix to that recipient's own full history. Alice's live suffix also matches her catch-up; Bob catches up without a live subscription. Resuming after each last complete delivery is empty.

In this scene each suffix includes a door act identifying Alice, the opened door and the brass-key prop, with no roll, plus perception. The observed unlock places the door and four perceptions at world time 0, then a clock tick at time 1, all in the same unlock act. The test requires a later tick in that act and nondecreasing world time, rather than pinning the exact count or time. IDs are ordering keys; the test checks their order rather than fixed values. These are observations of alpha2, not a requirement that another service disclose the key to witnesses. Key presence alone does not generally explain its meaning; this fixture relates the returned ID to the prop Alice held.

Run from the repository root:

```sh
go test -count=1 -run '^TestAcceptance_KeyedDoorStoryByRecipient$' ./internal/integration/session
```

## Limits

This single fixture does not prove all visibility, redaction, pagination boundaries, disconnect/lag, remote transport, clients or live play. It does not establish alpha3 parity or its disclosure policy; alpha3 remains unknown until exercised on released providers. See [the slice issue](https://github.com/KirkDiggler/rpg-api/issues/1427).
