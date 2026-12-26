package session_test

import (
	"context"
	"testing"

	sdk "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/session"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"

	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/refs"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/resources"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
	storypb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha2"
	dnd5epb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/v1alpha1"
	"github.com/KirkDiggler/rpg-api/internal/auth"
	"github.com/KirkDiggler/rpg-api/internal/entities"
	characterhandler "github.com/KirkDiggler/rpg-api/internal/handlers/dnd5e/v1alpha1/character"
	characterorch "github.com/KirkDiggler/rpg-api/internal/orchestrators/character"
	diceorch "github.com/KirkDiggler/rpg-api/internal/orchestrators/dice"
	"github.com/KirkDiggler/rpg-api/internal/pkg/clock"
	"github.com/KirkDiggler/rpg-api/internal/pkg/idgen"
	characterrepo "github.com/KirkDiggler/rpg-api/internal/repositories/character"
	characterdraft "github.com/KirkDiggler/rpg-api/internal/repositories/character_draft"
	dicesession "github.com/KirkDiggler/rpg-api/internal/repositories/dice_session"
)

const (
	baneSpellRef              = "dnd5e:spells:bane"
	thunderwaveSpellRef       = "dnd5e:spells:thunderwave"
	dissonantWhispersSpellRef = "dnd5e:spells:dissonant-whispers"
	commandSpellRef           = "dnd5e:spells:command"
)

func newCharacterCreationHandler(t *testing.T, h *acceptanceHarness) *characterhandler.Handler {
	t.Helper()
	// The real Manager, which this harness already stands up. These
	// playthroughs never level anyone, but the handler requires the SDK
	// because two of its RPCs are pure calls into it, and a handler that
	// builds without one would only fail later and further away.
	handler, err := characterhandler.NewHandler(&characterhandler.HandlerConfig{
		CharacterService: newAcceptanceCharacterService(t, h),
		Sessions:         h.manager.Manager,
	})
	require.NoError(t, err)
	return handler
}

func newAcceptanceCharacterService(t *testing.T, h *acceptanceHarness) characterorch.Service {
	t.Helper()

	drafts, err := characterdraft.NewRedis(&characterdraft.Config{
		Client: h.redis, Clock: clock.New(), IDGenerator: idgen.NewSequential("stored-draft"),
	})
	require.NoError(t, err)
	diceSessions, err := dicesession.NewRedisRepository(&dicesession.Config{Client: h.redis, Clock: clock.New()})
	require.NoError(t, err)
	diceService, err := diceorch.NewOrchestrator(&diceorch.Config{
		DiceSessionRepo: diceSessions, IDGenerator: idgen.NewSequential("roll"),
	})
	require.NoError(t, err)
	// The production StatusGames over the session's door: a seated character
	// reads in its run's world.
	statusGames, err := characterorch.NewStatusGames(&characterorch.StatusGamesConfig{Worlds: h.manager.Manager})
	require.NoError(t, err)
	characters, err := characterorch.New(&characterorch.Config{
		DraftRepo: drafts, CharacterRepo: h.charRepo, DiceService: diceService,
		IDGenerator: idgen.NewSequential("character"), DraftIDGenerator: idgen.NewSequential("draft"),
		Equipment: h.manager.Manager, StatusGames: statusGames,
	})
	require.NoError(t, err)
	return characters
}

func createFinalizedBaneBard(t *testing.T, h *acceptanceHarness, playerID string) string {
	t.Helper()
	ctx := auth.WithPlayerID(context.Background(), playerID)
	handler := newCharacterCreationHandler(t, h)

	created, err := handler.CreateDraft(ctx, &dnd5epb.CreateDraftRequest{})
	require.NoError(t, err)
	draftID := created.GetDraft().GetId()
	_, err = handler.UpdateName(ctx, &dnd5epb.UpdateNameRequest{DraftId: draftID, Name: "Bella"})
	require.NoError(t, err)
	_, err = handler.UpdateRace(ctx, &dnd5epb.UpdateRaceRequest{
		DraftId: draftID, Race: dnd5epb.Race_RACE_HUMAN,
		RaceChoices: []*dnd5epb.ChoiceData{{
			Category: dnd5epb.ChoiceCategory_CHOICE_CATEGORY_LANGUAGES,
			Source:   dnd5epb.ChoiceSource_CHOICE_SOURCE_RACE,
			Selection: &dnd5epb.ChoiceData_Languages{Languages: &dnd5epb.LanguageSelection{
				Languages: []dnd5epb.Language{dnd5epb.Language_LANGUAGE_ELVISH},
			}},
		}},
	})
	require.NoError(t, err)
	_, err = handler.UpdateClass(ctx, &dnd5epb.UpdateClassRequest{
		DraftId: draftID, Class: dnd5epb.Class_CLASS_BARD,
		ClassChoices: []*dnd5epb.ChoiceData{
			{
				Category: dnd5epb.ChoiceCategory_CHOICE_CATEGORY_SKILLS,
				Source:   dnd5epb.ChoiceSource_CHOICE_SOURCE_CLASS,
				ChoiceId: "bard-skills",
				Selection: &dnd5epb.ChoiceData_Skills{Skills: &dnd5epb.SkillSelection{Skills: []dnd5epb.Skill{
					dnd5epb.Skill_SKILL_PERFORMANCE, dnd5epb.Skill_SKILL_PERSUASION, dnd5epb.Skill_SKILL_DECEPTION,
				}}},
			},
			{
				Category: dnd5epb.ChoiceCategory_CHOICE_CATEGORY_TOOLS,
				Source:   dnd5epb.ChoiceSource_CHOICE_SOURCE_CLASS,
				ChoiceId: "bard-instruments",
				Selection: &dnd5epb.ChoiceData_Tools{Tools: &dnd5epb.ToolSelection{Tools: []dnd5epb.Tool{
					dnd5epb.Tool_TOOL_LUTE, dnd5epb.Tool_TOOL_FLUTE, dnd5epb.Tool_TOOL_DRUM,
				}}},
			},
			{
				Category: dnd5epb.ChoiceCategory_CHOICE_CATEGORY_EQUIPMENT, Source: dnd5epb.ChoiceSource_CHOICE_SOURCE_CLASS,
				ChoiceId: "bard-weapons-primary", OptionId: "bard-weapon-a",
				Selection: &dnd5epb.ChoiceData_Equipment{Equipment: &dnd5epb.EquipmentSelection{}},
			},
			{
				Category: dnd5epb.ChoiceCategory_CHOICE_CATEGORY_EQUIPMENT, Source: dnd5epb.ChoiceSource_CHOICE_SOURCE_CLASS,
				ChoiceId: "bard-pack", OptionId: "bard-pack-b",
				Selection: &dnd5epb.ChoiceData_Equipment{Equipment: &dnd5epb.EquipmentSelection{}},
			},
			{
				Category: dnd5epb.ChoiceCategory_CHOICE_CATEGORY_EQUIPMENT, Source: dnd5epb.ChoiceSource_CHOICE_SOURCE_CLASS,
				ChoiceId: "bard-instrument", OptionId: "bard-instrument-a",
				Selection: &dnd5epb.ChoiceData_Equipment{Equipment: &dnd5epb.EquipmentSelection{}},
			},
			{
				Category: dnd5epb.ChoiceCategory_CHOICE_CATEGORY_CANTRIPS, Source: dnd5epb.ChoiceSource_CHOICE_SOURCE_CLASS,
				ChoiceId: "bard-cantrips-1",
				Selection: &dnd5epb.ChoiceData_Spells{Spells: &dnd5epb.SpellSelection{SpellRefs: []string{
					"dnd5e:spells:true-strike", "dnd5e:spells:vicious-mockery",
				}}},
			},
			{
				Category: dnd5epb.ChoiceCategory_CHOICE_CATEGORY_SPELLS, Source: dnd5epb.ChoiceSource_CHOICE_SOURCE_CLASS,
				ChoiceId: "bard-spells-1",
				// ALL OF THEM, because the level-1 pick takes every
				// supported spell (rpg-toolkit#1661) and validates the count
				// exactly. This test is about Bane; the other three ride
				// along only because the pick refuses a bard who left a slot
				// empty.
				Selection: &dnd5epb.ChoiceData_Spells{Spells: &dnd5epb.SpellSelection{SpellRefs: []string{
					baneSpellRef, thunderwaveSpellRef, dissonantWhispersSpellRef, commandSpellRef,
				}}},
			},
		},
	})
	require.NoError(t, err)
	_, err = handler.UpdateBackground(ctx, &dnd5epb.UpdateBackgroundRequest{
		DraftId: draftID, Background: dnd5epb.Background_BACKGROUND_OUTLANDER,
		BackgroundChoices: []*dnd5epb.ChoiceData{{
			Category: dnd5epb.ChoiceCategory_CHOICE_CATEGORY_TOOLS,
			Source:   dnd5epb.ChoiceSource_CHOICE_SOURCE_BACKGROUND,
			ChoiceId: "outlander-instrument",
			Selection: &dnd5epb.ChoiceData_Tools{Tools: &dnd5epb.ToolSelection{
				Tools: []dnd5epb.Tool{dnd5epb.Tool_TOOL_LUTE},
			}},
		}},
	})
	require.NoError(t, err)
	_, err = handler.UpdateAbilityScores(ctx, &dnd5epb.UpdateAbilityScoresRequest{
		DraftId: draftID,
		ScoresInput: &dnd5epb.UpdateAbilityScoresRequest_AbilityScores{AbilityScores: &dnd5epb.AbilityScores{
			Strength: 8, Dexterity: 14, Constitution: 12, Intelligence: 10, Wisdom: 12, Charisma: 16,
		}},
	})
	require.NoError(t, err)

	validated, err := handler.GetDraft(ctx, &dnd5epb.GetDraftRequest{DraftId: draftID})
	require.NoError(t, err)
	require.True(t, validated.GetDraft().GetValidation().GetIsValid(),
		"normal draft validation must accept the Bane choice: %s", validated.GetDraft().GetValidation())
	finalized, err := handler.FinalizeDraft(ctx, &dnd5epb.FinalizeDraftRequest{DraftId: draftID})
	require.NoError(t, err)
	require.Contains(t, finalized.GetCharacter().GetKnownSpells(), baneSpellRef,
		"the spell this playthrough is about reached the finalized character")
	return finalized.GetCharacter().GetId()
}

func TestAcceptance_BaneCreationCastPaymentAndAffectedRoll(t *testing.T) {
	h := newAcceptanceHarnessWithDice(t, failedSaveDice{})
	const bardPlayer = "player-bella"
	bardID := createFinalizedBaneBard(t, h, bardPlayer)
	bardCtx := auth.WithPlayerID(context.Background(), bardPlayer)
	fighterCtx := auth.WithPlayerID(context.Background(), "player-fighter")

	_, err := h.charRepo.Create(context.Background(), characterrepo.CreateInput{
		Character: &entities.Character{Data: armedFighter("fighter", "player-fighter")},
	})
	require.NoError(t, err)
	h.launch(t, "bane-playthrough",
		withMonsters(buildOpenRoom(t, 12, 6), monsterAt("skel-1", refs.Monsters.Skeleton().String(), 4, 0)),
		seatAt(bardID, 2, 0), seatAt("fighter", 3, 0))
	// Reactions in hand, written after the launch: it long-rests the party and
	// would overwrite a sheet written before it.
	inCombat(t, h.charRepo, bardID, 1)
	inCombat(t, h.charRepo, "fighter", 1)

	turn, err := h.handler.Turn(bardCtx, &sessionpb.TurnRequest{Session: "bane-playthrough", Member: bardID})
	require.NoError(t, err)
	if turn.GetActive() == "fighter" {
		_, err = h.handler.EndTurn(fighterCtx, &sessionpb.EndTurnRequest{
			Session: "bane-playthrough", Member: "fighter",
			DeclarationId: currentDeclarationID(fighterCtx, t, h.handler, "bane-playthrough", "fighter", sessionpb.Verb_VERB_END_TURN),
		})
		require.NoError(t, err)
	}
	turn, err = h.handler.Turn(bardCtx, &sessionpb.TurnRequest{Session: "bane-playthrough", Member: bardID})
	require.NoError(t, err)
	require.Equal(t, bardID, turn.GetActive())

	row := castRowForSession(bardCtx, t, h, "bane-playthrough", bardID, baneSpellRef)
	require.Equal(t, int32(1), row.GetMinTargets())
	require.Equal(t, int32(3), row.GetMaxTargets())
	require.Equal(t, []*sessionpb.CostComponent{
		{Currency: sessionpb.Currency_CURRENCY_ACTION, Needed: 1},
		{Currency: sessionpb.Currency_CURRENCY_CHARGES, Needed: 1, Label: "1st-level Spell Slots"},
	}, row.GetCost())

	before, err := h.charRepo.Get(context.Background(), characterrepo.GetInput{ID: bardID})
	require.NoError(t, err)
	require.Equal(t, 2, before.Character.Data.Resources[resources.SpellSlotLevel1].Current)
	_, err = h.handler.Cast(bardCtx, &sessionpb.CastRequest{
		Session: "bane-playthrough", Member: bardID, DeclarationId: row.GetId(),
		Target: "fighter", Targets: []string{"fighter"},
	})
	requireGRPCCode(t, err, codes.InvalidArgument)

	_, err = h.handler.Cast(bardCtx, &sessionpb.CastRequest{
		Session: "bane-playthrough", Member: bardID, DeclarationId: row.GetId(), Targets: []string{"fighter"},
	})
	require.NoError(t, err)
	after, err := h.charRepo.Get(context.Background(), characterrepo.GetInput{ID: bardID})
	require.NoError(t, err)
	require.Equal(t, 1, after.Character.Data.Resources[resources.SpellSlotLevel1].Current,
		"one successful cast spends exactly one provider-owned slot")

	story := storyOf(bardCtx, t, h.story, "bane-playthrough", bardID)
	var castAct *storypb.CastAct
	var baned *storypb.ActivationResult
	var banedBy *storypb.ActivateAct
	for _, act := range story {
		if cast := act.GetCast(); cast != nil && cast.GetSpell().GetRef() == baneSpellRef {
			castAct = cast
		}
		for _, result := range act.GetActivate().GetResults() {
			if result.GetKind() == statusGivenKind && result.GetRef() == statusRef(refs.Statuses.Baned().ID) {
				baned = result
				banedBy = act.GetActivate()
			}
		}
	}
	require.NotNil(t, castAct, "the cast reaches the story as a cast act:\n%s", storyEventsJSON(story))
	// The act that applies Baned names what applied it (rpg-project#643 F).
	require.NotNil(t, banedBy, "Baned is applied by an activate act:\n%s", storyEventsJSON(story))
	require.Equal(t, baneSpellRef, banedBy.GetAbility().GetRef())
	require.Equal(t, "Bane", banedBy.GetAbility().GetName())
	require.Equal(t, bardID, castAct.GetBy().GetId())
	require.Len(t, castAct.GetTargets(), 1)
	require.Equal(t, "fighter", castAct.GetTargets()[0].GetId())

	// The save is folded into the cast act's result for its target, and it
	// carries the provider-authored roll facts: the die that fell, the
	// modifiers, and a total that is exactly their sum.
	require.Len(t, castAct.GetResults(), 1)
	result := castAct.GetResults()[0]
	require.Equal(t, "fighter", result.GetTarget().GetId())
	require.Equal(t, storypb.CastOutcome_CAST_OUTCOME_FAILED, result.GetOutcome(), "the rigged dice fail the save")
	require.Equal(t, "cha", result.GetAbility(), "Bane is a Charisma save")
	save := result.GetSave()
	require.NotNil(t, save, "the Bane saving throw carries provider-authored calculation facts")
	require.NotEmpty(t, save.GetTerms())
	require.Equal(t, baneSpellRef, save.GetTerms()[0].GetSourceRef(), "the save's die names the spell that forced it")
	sum := int32(0)
	for _, face := range save.GetDice() {
		sum += face
	}
	for _, modifier := range save.GetModifiers() {
		sum += modifier.GetValue()
	}
	require.Equal(t, sum, save.GetTotal(), "the total is the calculation's own sum")

	// WHOSE BANE. Two casters can each land Bane on this fighter, and the
	// condition's address is target plus ref plus source -- so the act that
	// announces one must name the caster, or a client holding two rows cannot
	// say which is which, and cannot strike the right one when a removal
	// arrives. Read here, end to end, because the walk found the typed field
	// empty while the raw payload beside it carried the id (2026-09-12).
	require.NotNil(t, baned, "the failed save attached Bane, and the story says so")
	require.Equal(t, "fighter", baned.GetTarget().GetId())
	require.Equal(t, bardID, baned.GetSourceId(),
		"the caster who spent the slot is the source the act names")

	_, err = h.handler.EndTurn(bardCtx, &sessionpb.EndTurnRequest{
		Session: "bane-playthrough", Member: bardID,
		DeclarationId: currentDeclarationID(bardCtx, t, h.handler, "bane-playthrough", bardID, sessionpb.Verb_VERB_END_TURN),
	})
	require.NoError(t, err)
	attackID := currentDeclarationID(
		fighterCtx, t, h.handler, "bane-playthrough", "fighter", sessionpb.Verb_VERB_ATTACK,
	)
	attack, err := h.handler.Attack(fighterCtx, &sessionpb.AttackRequest{
		Session: "bane-playthrough", Attacker: "fighter", Target: "skel-1", DeclarationId: attackID,
	})
	require.NoError(t, err)
	require.NotNil(t, attack.GetCalculation())
	// The die Bane takes off names the status it stands on (`baned`); the
	// spell is the status's origin, which today's wire has no field for.
	banedRef := statusRef(refs.Statuses.Baned().ID)
	var bane *sessionpb.RollComponent
	for _, component := range attack.GetCalculation().GetComponents() {
		if component.GetSource().GetRef() == banedRef {
			bane = component
			break
		}
	}
	require.NotNil(t, bane, "the affected attack carries the Baned calculation component")
	require.True(t, bane.GetSubtractDice())
	require.Equal(t, bardID, bane.GetSource().GetSourceId(), "responsible source identity crosses the API")

	// The origin, read through the session's types until the wire carries it.
	var origin *sdk.RollDiceTerm
	for _, a := range sdkAttackActs(fighterCtx, t, h, "bane-playthrough", "fighter") {
		if a.Roll == nil {
			continue
		}
		for i := range a.Roll.Terms {
			if a.Roll.Terms[i].SourceRef == banedRef {
				origin = &a.Roll.Terms[i]
			}
		}
	}
	require.NotNil(t, origin, "the attack roll's Baned die reaches the session's act")
	require.Equal(t, originRef, origin.OriginKind)
	require.Equal(t, baneSpellRef, origin.OriginID, "Baned came from the Bane spell")
}

func castRowForSession(
	ctx context.Context, t *testing.T, h *acceptanceHarness, sessionID, member, spellRef string,
) *sessionpb.Declaration {
	t.Helper()
	out, err := h.handler.Afford(ctx, &sessionpb.AffordRequest{Session: sessionID, Member: member})
	require.NoError(t, err)
	for _, row := range out.GetDeclarations() {
		if row.GetVerb() == sessionpb.Verb_VERB_CAST && row.GetSpell().GetRef() == spellRef {
			return row
		}
	}
	require.FailNow(t, "Bane declaration not offered")
	return nil
}
