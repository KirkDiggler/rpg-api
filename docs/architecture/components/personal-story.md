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

## Movement observations

[`TestAcceptance_MovementStoryByRecipient`](../../../internal/integration/session/movement_story_acceptance_test.go) exercises the pinned alpha2 Story and real alpha1 commands in an open room. Alice's voluntary one-cell Walk reaches Alice and Bob, who can see her: `mover=alice`, the destination path, `kind=OWN`, empty cause, not forced and no `via`. The owner's live Walk matches her catch-up suffix; Bob is checked by catch-up, not live. An unmarked Walk is not by itself evidence of personal sight: the fixture separately checks Bob's view.

A confirmed `SetSneaking(true)` or `SetSneaking(false)` response is a command result, not a Story delivery: both recipients' complete cursor suffixes are empty for these toggles. Movement with Sneak on and after turning it off yields the same kind and empty cause in this fixture. This is not a Stealth roll and does not establish what a roll would disclose. In a separate fight, Dash produces an Activate identifying Alice and the Dash ability for both recipients; the subsequent Walk is a separate act with kind `OWN` and empty cause. Dash and Sneak checks use catch-up only. These observations are not a general disclosure or renderer policy.

The out-of-sight case is **excluded from the passing test**: the pinned alpha2 build sends an unmarked Walk even to the distant recipient under own view. The failing privacy reproduction and its limits are recorded in [the slice](https://github.com/KirkDiggler/rpg-api/issues/1430#issuecomment-8271248124); the encounter-provider adoption distinction is [independently checked](https://github.com/KirkDiggler/rpg-project/issues/2076#issuecomment-8271270883). Do not treat an unmarked delivery as proof it was personally witnessed. Alpha3 and later provider behavior remain unverified by this test.

```sh
go test -count=1 -run '^TestAcceptance_MovementStoryByRecipient$' ./internal/integration/session
```
