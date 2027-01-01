# Run — 2026-12-31 — personal Story recipient evidence index

Slice [rpg-api#1432](https://github.com/KirkDiggler/rpg-api/issues/1432) of [rpg-project#1924](https://github.com/KirkDiggler/rpg-project/issues/1924). Base: `dev` at [`56eb0d1b`](https://github.com/KirkDiggler/rpg-api/commit/56eb0d1b34d9ce3ee8a557eebbe03c104aa0ed90).

## Shipped

- Added the linked alpha2 recipient evidence index and reproduction instructions, with explicit unknowns and subtype limits — [rpg-api#1433](https://github.com/KirkDiggler/rpg-api/pull/1433).

## Decided

- Kept alpha3 parity and the movement leak separate from fixture-specific alpha2 recipient evidence; conversion alone cannot establish delivery — [rpg-api#1432](https://github.com/KirkDiggler/rpg-api/issues/1432).
- Did not replay full CI or run a UI walk for a documentation-only change, as the issue and operator scope require focused verification instead — [rpg-api#1432](https://github.com/KirkDiggler/rpg-api/issues/1432).
- Split HEARING provenance from a standalone Perception hearing body and kept DISCOVERY separate: the shared sense enum does not turn a Speech assertion into a Perception-body assertion — [review finding](https://github.com/KirkDiggler/rpg-api/pull/1433#discussion_r5114482973).
- Included the newly merged visible-peer Walk example without claiming out-of-sight privacy or a Sneak contest from toggle commands — [movement baseline](https://github.com/KirkDiggler/rpg-api/pull/1431).

## Found

- The pinned generated proto module is `v0.0.0-20261230202628-65028fa33f6f`; the converter test exercises 24 active body cases, while recipient proof is narrower — [conversion inventory](https://github.com/KirkDiggler/rpg-api/blob/56eb0d1b34d9ce3ee8a557eebbe03c104aa0ed90/internal/handlers/dnd5e/session/v1alpha2/convert_act_test.go#L410-L443).
- Focused session selectors produced 23 top-level passes with no skips; the separately suite-qualified concentration test passed, and conversion ran all 24 body subtests — [rpg-api#1432](https://github.com/KirkDiggler/rpg-api/issues/1432).
- Standalone save and rolled sneak lack an identified qualifying recipient assertion; nested cast saves and sneak toggles do not prove them — [rpg-api#1432](https://github.com/KirkDiggler/rpg-api/issues/1432).
- The focused selectors `TestAcceptance_AShoutIsHeardUnseen` and `TestAcceptance_MovementStoryByRecipient` both ran and passed after merging dev, including the movement subtests — [shout](https://github.com/KirkDiggler/rpg-api/blob/8d315500c1f71cc691fd2cbdda80123472c61ad2/internal/integration/session/gate_shout_acceptance_test.go#L101-L123), [movement](https://github.com/KirkDiggler/rpg-api/blob/8d315500c1f71cc691fd2cbdda80123472c61ad2/internal/integration/session/movement_story_acceptance_test.go#L82-L125).

## Mistaken

- The initial concentration scout named the suite method without its suite prefix; the corrected `TestEffectsReleaseAdoptionSuite/TestLastMemberEndReasonSurvivesLiveAndColdStory` selector ran and passed — [assertion](https://github.com/KirkDiggler/rpg-api/blob/56eb0d1b34d9ce3ee8a557eebbe03c104aa0ed90/internal/integration/session/effects_release_adoption_test.go#L22-L27).
- The exit scout attributed the history assertion to Alice; the assertion reads Bob's story, and the index names Bob — [assertion](https://github.com/KirkDiggler/rpg-api/blob/56eb0d1b34d9ce3ee8a557eebbe03c104aa0ed90/internal/integration/session/holdings_acceptance_test.go#L402-L410).
- The first draft incorrectly treated `WAKE_CUT` as a record-only diagnostic; the pinned encounter writes it to everyone, so the index preserves it as unknown recipient evidence instead — [encounter source](https://github.com/KirkDiggler/rpg-toolkit/blob/rulebooks/dnd5e/encounter/v0.349.1/rulebooks/dnd5e/encounter/wakebeats.go#L424-L440).
- The original HEARING row implied no positive hearing evidence at all; Bob receives a Speech marked with HEARING provenance, while standalone Perception hearing remains unverified — [review finding](https://github.com/KirkDiggler/rpg-api/pull/1433#discussion_r5114482973).
