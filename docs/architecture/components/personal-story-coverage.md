# Personal Story: recipient evidence index

This is a migration **index**, not a second schema or a promise of alpha3 parity. The [conversion inventory](../../../internal/handlers/dnd5e/session/v1alpha2/convert_act_test.go#L410-L443) checks the pinned alpha2 `Act.body` oneof against the SDK cases; `speak` and `arrest` are retired. A conversion case proves mapping, **not delivery**. The alpha3 experience contract is a crosswalk, not recipient evidence. These examples exercise the real StoryService handler in process, not a network client; [helpers](../../../internal/integration/session/story_helpers_test.go) distinguish subscribed acts from history. The fixture-specific examples do not establish general visibility, all recipients, pagination, remote transport or alpha3 disclosure. The separate [movement leak](https://github.com/KirkDiggler/rpg-project/issues/2076) is not resolved here.

Each linked test name is its Go `-run` selector; slash-separated suite selectors must retain both components. Links point to the assertion (sometimes in a helper called by that test). Live means subscribed delivery; history means GetStory. A live/history comparison is for the same recipient and captured suffix, not a universal parity claim. Unknown means no qualifying recipient assertion was identified in this inventory, not that delivery cannot occur.

## Active bodies

| Body | Recipient example, assertion and limit |
| --- | --- |
| walk | [`TestAcceptance_MovementStoryByRecipient`](../../../internal/integration/session/movement_story_acceptance_test.go#L82-L119): Alice live and history, visible peer Bob history; one-cell voluntary Walk. The [Walk assertion](../../../internal/integration/session/movement_story_acceptance_test.go#L48-L65) checks kind, cause and path. This does not prove out-of-sight privacy. |
| attack | [`TestAcceptance_GreatWeaponFightingRollTraceCrossesLiveAndStory`](../../../internal/integration/session/roll_trace_acceptance_test.go#L182-L184): Alice live and history; [attack fields and roll trace](../../../internal/integration/session/roll_trace_acceptance_test.go#L90-L105). |
| cast | [`TestAcceptance_TrueStrikeDeliversAConditionWithNoRoll`](../../../internal/integration/session/cast_acceptance_test.go#L317-L329): Bella live and [history](../../../internal/integration/session/cast_acceptance_test.go#L352); True Strike, no roll. |
| activate | [`TestAcceptance_TrueStrikeDeliversAConditionWithNoRoll`](../../../internal/integration/session/cast_acceptance_test.go#L340-L352): Bella live and history; condition result on Bella. |
| save | Bard owner history: [`TestBaneTwoGuards/split_guard_hits_concentration_held`](../../../internal/integration/session/bane_two_guards_acceptance_test.go#L47), [`TestBaneTwoGuards/split_guard_hits_concentration_lost`](../../../internal/integration/session/bane_two_guards_acceptance_test.go#L48), [`TestBaneTwoGuards/both_fail_guard_hits_concentration_held`](../../../internal/integration/session/bane_two_guards_acceptance_test.go#L49), [`TestBaneTwoGuards/both_fail_guard_hits_concentration_lost`](../../../internal/integration/session/bane_two_guards_acceptance_test.go#L50). [Standalone concentration save](../../../internal/integration/session/bane_two_guards_acceptance_test.go#L268-L305) follows and shares the attack act; [roll and outcome](../../../internal/integration/session/bane_two_guards_acceptance_test.go#L318-L341) and failure endings are checked. Single-seat fixture: no observer claim. The split case asserts nested target saves; both-fail placement is tracked by [toolkit#2102](https://github.com/KirkDiggler/rpg-toolkit/issues/2102). |
| speech | [`TestAcceptance_TheSharingDial`](../../../internal/integration/session/sharing_acceptance_test.go#L134-L150): Bob live; Alice's shout delivered via Alice. |
| relocate | [`TestAcceptance_GoingQuietlyMarchesTheHeldInsideTheLine`](../../../internal/integration/session/going_quietly_acceptance_test.go#L77-L84): Alice history; relocation is one piece of a march. |
| show | [`TestAcceptance_TheMarchIsToldPieceByPiece`](../../../internal/integration/session/status_pieces_acceptance_test.go#L85-L90): Alice history; fade and words pieces. |
| table_step | [`TestAcceptance_AHandAtTheTableIsPlayedThrough`](../../../internal/integration/session/table_games_acceptance_test.go#L225-L253): Alice history; ordered steps and cupped faces. |
| interact | [`TestAcceptance_InteractIsDoneToAThing`](../../../internal/integration/session/interact_acceptance_test.go#L120-L143): Alice, Bob and Carol live; own and seen words differ. |
| death_save | [`TestAcceptance_DeathSave`](../../../internal/integration/session/death_save_acceptance_test.go#L381-L390): actor and ally live and history in ordinary success; response-matching payload. |
| loot | [`TestAcceptanceBodyArmsSuite/TestAuthoredArmsReachOnlyTheLooter`](../../../internal/integration/session/body_arms_acceptance_test.go#L90-L103): witness live; ordinary loot act omits item details. |
| hold | [`TestAcceptance_HoldingRemovesThePropForEveryone`](../../../internal/integration/session/holdings_acceptance_test.go#L353-L362): Alice and Bob history; holder and prop. |
| drop | [`TestAcceptance_LeavingFromAnywhereElseDropsWhatYouCarry`](../../../internal/integration/session/holdings_acceptance_test.go#L449-L464): Alice history; Bob drops the prop at his cell. |
| barred | [`TestSmoke_GateBump`](../../../internal/integration/session/gate_bump_acceptance_test.go#L75-L92): Alice live; mover, barrier and cell. This smoke is skipped in short mode. |
| door | [`TestAcceptance_KeyedDoorStoryByRecipient`](../../../internal/integration/session/keyed_story_acceptance_test.go#L86-L98): Alice live and history, Bob history; opening and key in this fixture. |
| equip | [`TestAcceptance_PersonalEquipStory`](../../../internal/integration/session/personal_action_story_acceptance_test.go#L40-L74): seated cleric and Alice history; [draw and stow assertions](../../../internal/integration/session/personal_action_story_acceptance_test.go#L55-L71) check actor, slot, mace and change, with no actor Walk. This fixture does not establish general visibility or live delivery. |
| stay | [`TestAcceptance_PersonalVoluntaryWaitStory`](../../../internal/integration/session/personal_action_story_acceptance_test.go#L76-L107): Alice and Bob history; [Stay assertion](../../../internal/integration/session/personal_action_story_acceptance_test.go#L91-L105) checks Alice and the voluntary Wait cause, with no Alice Walk. This does not cover monster refusals or live delivery. |
| sneak | [`TestAcceptance_PersonalRolledSneakStory`](../../../internal/integration/session/personal_action_story_acceptance_test.go#L118-L196): Alice history contains the [guard contest and roll between Walks](../../../internal/integration/session/personal_action_story_acceptance_test.go#L150-L185); the toggle has empty Alice and Bob suffixes. Bob history is read, but [peer disclosure is not required](../../../internal/integration/session/personal_action_story_acceptance_test.go#L186-L194): if present, via and contents are checked. This does not approve disclosure or prove live delivery. |
| rest | [`TestAcceptance_AShortRestTellsTheEndedStatusOnceByItsName`](../../../internal/integration/session/second_dose_acceptance_test.go#L88-L140): Alice and Bob history; Alice rests, then her condition is removed in the same delivery unit. Owner totals and absent roll are checked; no hit dice or healing, and no requirement for Bob to see private balances. |
| table_answer | [`TestAcceptance_AWatcherIsSentOnlyWhoAnswered`](../../../internal/integration/session/pick_shape_acceptance_test.go#L104-L113): Bob live receives only who; Alice live receives roll and candidates. |
| state | See [state](#state-subtypes) for recipient examples and unknowns. |
| perception | See [perception](#perception-subtypes) for recipient examples and unknowns. |
| clock | See [clock](#clock-subtypes) for recipient examples and unknowns. |

## State subtypes

| Kind | Evidence and limit |
| --- | --- |
| DOWNED, EXPERIENCE | [`TestTheRunEndsWhenTheBossFalls`](../../../internal/integration/session/acceptance_test.go#L1039-L1063): Alice history, ordering and settlement. |
| STANCE | [`TestAcceptance_TheLetterCarriedToTheChiefTurnsTheCamp`](../../../internal/integration/session/holdout_acceptance_test.go#L476-L505): Alice history, changed stance. |
| CONCENTRATION_ENDED | [`TestEffectsReleaseAdoptionSuite/TestLastMemberEndReasonSurvivesLiveAndColdStory`](../../../internal/integration/session/effects_release_adoption_test.go#L54-L77): Bella and Alice live and history; `members_empty` reason. |
| CONDITION_REMOVED | [`TestAcceptance_AStatusThatRunsOutIsToldOnceWithRoundsPassed`](../../../internal/integration/session/a_status_that_runs_out_acceptance_test.go#L30-L60): Alice history; condition payload and reason, not an independent explicit kind comparison. |
| MACHINE | Unknown: no qualifying player-recipient assertion identified. |

## Perception subtypes

| Sense | Evidence and limit |
| --- | --- |
| SIGHT | [`TestAcceptance_DeliveredSightPayloadsCarryNoConditions`](../../../internal/integration/session/delivered_conditions_acceptance_test.go#L34-L62): caster live; a sighting exists and delivered acts omit conditions. |
| HEARING | [`TestAcceptance_AShoutIsHeardUnseen`](../../../internal/integration/session/gate_shout_acceptance_test.go#L101-L123): Bob live hears the words in a `Speech` with `Perceived.senses` set to HEARING; speaker and addressee are absent. This is provenance on Speech, not a standalone `Perception` hearing body, whose recipient proof remains unknown. |
| DISCOVERY | Unknown: no qualifying recipient assertion identified. |
| REVEAL | [`TestAcceptance_OpeningAConcealedDoorRevealsTheRoomOnTheWire`](../../../internal/integration/session/concealed_reveal_acceptance_test.go#L201-L219): Alice history; one named secret. |
| CELLS | [`TestAcceptance_KeyedDoorStoryByRecipient`](../../../internal/integration/session/keyed_story_acceptance_test.go#L35-L82): Alice live and history; Bob history; own and shared cells after opening. |

## Clock subtypes

| Mark | Evidence and limit |
| --- | --- |
| TICK | [`TestAcceptanceBodyArmsSuite/TestAuthoredArmsReachOnlyTheLooter`](../../../internal/integration/session/body_arms_acceptance_test.go#L90-L103): witness live; a tick is not proof of a window. |
| TURN_ENDED | [`TestGetStoryMatchesLiveEvents`](../../../internal/integration/session/story_events_test.go#L87-L104): Alice live and history; both driven turns. |
| FIGHT_FORMED, FIGHT_DISSOLVED, ARRIVED, ENDED | [`TestAcceptance_TheLetterCarriedToTheChiefTurnsTheCamp`](../../../internal/integration/session/holdout_acceptance_test.go#L476-L510): Alice history; ordered marks in this scenario. |
| JOINED | [`TestGetStoryMatchesLiveEvents`](../../../internal/integration/session/story_events_test.go#L106-L117): Alice history, own join. |
| EXITED | [`TestAcceptance_LeavingThroughTheBoundExitEndsTheRun`](../../../internal/integration/session/holdings_acceptance_test.go#L373-L406): Bob history, bound exit. |
| SCENE_OPENED, FIGHT_JOINED | Unknown: no qualifying recipient assertion identified. |
| WINDOW_OPENED | [`TestAcceptance_ReactionWindowCrossesTheWire`](../../../internal/integration/session/interrupt_acceptance_test.go#L210-L230): Alice live; [helper filters this exact mark](../../../internal/integration/session/interrupt_acceptance_test.go#L130-L139). |
| ROLL_WINDOW_OPENED | [`TestAcceptance_BardicInspirationSpendCrossesTheWire`](../../../internal/integration/session/bard_inspiration_acceptance_test.go#L310-L335): Alice live and history, Bella history; [helper filters this exact mark](../../../internal/integration/session/bard_inspiration_acceptance_test.go#L171-L180). |
| WAKE_CUT | Unknown: no qualifying player-recipient assertion identified. The conversion case alone does not establish delivery. |

Unspecified enum values are zero sentinels, not gameplay recipient examples. Record-only behavior diagnostics are distinct from these clock marks and do not require player disclosure.

## Reproduce and maintain

From the API worktree root, with the Go version and dependencies in `go.mod`, run a row's selector exactly, without `-short` (the gate smoke skips in short mode):

```sh
go test -v -count=1 ./internal/integration/session -run '^TestAcceptance_KeyedDoorStoryByRecipient$'
go test -v -count=1 ./internal/integration/session -run '^TestEffectsReleaseAdoptionSuite$/^TestLastMemberEndReasonSurvivesLiveAndColdStory$'
go test -v -count=1 ./internal/handlers/dnd5e/session/v1alpha2 -run '^TestConvertActSuite$/^TestConvertEveryBody$'
```

Replace the selector with the linked test name; for a suite use `^Suite$/^Method$`. Check `=== RUN` and `--- PASS` for the intended test and subtest, not just package `ok`: Go can succeed with no matching tests. Session examples use in-process miniredis; see [test instructions](../../how-to/run-integration-tests.md). Inspect the asserted body, recipient, and live/history path before updating a row. When alpha3 proof lands, link its exact assertion and runnable selector, record recipient and limits, and keep any unproven alpha2 or alpha3 side explicit; a matching type or converter is not delivery proof.
