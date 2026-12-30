package character

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/suite"
	"go.uber.org/mock/gomock"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/KirkDiggler/rpg-toolkit/core"
	toolkitchar "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/character"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/classes"
	dnd5ecombat "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/combat"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/refs"
	sdk "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/session"
	tkstatus "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/status"

	dnd5ev1alpha1 "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/v1alpha1"

	"github.com/KirkDiggler/rpg-api/internal/auth"
	"github.com/KirkDiggler/rpg-api/internal/entities"
	"github.com/KirkDiggler/rpg-api/internal/orchestrators/character"
	charactermock "github.com/KirkDiggler/rpg-api/internal/orchestrators/character/mock"
)

const (
	levelUpCharacterID = "char-1"
	levelUpPlayerID    = "player-1"
)

// fakeSessions stands in for the SDK's Manager.
//
// A fake rather than a generated mock because the interface is two methods and
// every test here wants to script an OUTCOME, not assert a call shape: the
// handler's whole job is translating what comes back, so what comes back is
// the fixture. It also records what was sent, which is how the submission
// tests read the request without a second mechanism.
type fakeSessions struct {
	nextLevel func(*sdk.NextLevelInput) (*sdk.NextLevelOutput, error)
	levelUp   func(*sdk.LevelUpInput) (*sdk.LevelUpOutput, error)

	nextLevelCalls int
	levelUpCalls   int
	lastLevelUp    *sdk.LevelUpInput
}

func (f *fakeSessions) NextLevel(_ context.Context, in *sdk.NextLevelInput) (*sdk.NextLevelOutput, error) {
	f.nextLevelCalls++
	if f.nextLevel == nil {
		return nil, fmt.Errorf("NextLevel called with no scripted outcome, for %q", in.Character)
	}
	return f.nextLevel(in)
}

func (f *fakeSessions) LevelUp(_ context.Context, in *sdk.LevelUpInput) (*sdk.LevelUpOutput, error) {
	f.levelUpCalls++
	f.lastLevelUp = in
	if f.levelUp == nil {
		return nil, fmt.Errorf("LevelUp called with no scripted outcome, for %q", in.Character)
	}
	return f.levelUp(in)
}

type LevelUpHandlerTestSuite struct {
	suite.Suite
	ctrl        *gomock.Controller
	mockService *charactermock.MockService
	sessions    *fakeSessions
	handler     *Handler
	ctx         context.Context
}

func TestLevelUpHandlerSuite(t *testing.T) {
	suite.Run(t, new(LevelUpHandlerTestSuite))
}

func (s *LevelUpHandlerTestSuite) SetupTest() {
	s.ctrl = gomock.NewController(s.T())
	s.mockService = charactermock.NewMockService(s.ctrl)
	s.sessions = &fakeSessions{}
	s.ctx = auth.WithPlayerID(context.Background(), levelUpPlayerID)

	var err error
	s.handler, err = NewHandler(&HandlerConfig{
		CharacterService: s.mockService,
		Sessions:         s.sessions,
	})
	s.Require().NoError(err)
}

func (s *LevelUpHandlerTestSuite) TearDownTest() {
	s.ctrl.Finish()
}

func (s *LevelUpHandlerTestSuite) ownedCharacter(classID classes.Class, level int) *character.GetCharacterOutput {
	return &character.GetCharacterOutput{
		Character: &entities.Character{Data: &toolkitchar.Data{
			ID:         levelUpCharacterID,
			PlayerID:   levelUpPlayerID,
			ClassID:    classID,
			Level:      level,
			Experience: 300,
		}},
		ArmorClass: &dnd5ecombat.ACBreakdown{Total: 13},
	}
}

// expectOwned answers the ownership gate once.
func (s *LevelUpHandlerTestSuite) expectOwned(classID classes.Class) {
	s.mockService.EXPECT().
		GetCharacterRecord(gomock.Any(), &character.GetCharacterRecordInput{CharacterID: levelUpCharacterID}).
		Return(s.ownedRecord(classID), nil)
}

// ownedRecord is the gate's unfolded read of the caller's own level-1 sheet.
func (s *LevelUpHandlerTestSuite) ownedRecord(classID classes.Class) *character.GetCharacterRecordOutput {
	return &character.GetCharacterRecordOutput{Character: s.ownedCharacter(classID, 1).Character}
}

// TestGetNextLevel_ProjectsWhatTheSDKHandsIt is the whole of this handler's
// job now: one SDK call, one projection, no rule.
//
// One spell ref in, one Choice out carrying that ref. Which options a
// character should be offered is the SDK's claim and is tested there; what is
// tested HERE is that the projection neither drops nor mangles what it was
// given, which is why the assertion names the ref rather than checking the
// list is non-empty.
func (s *LevelUpHandlerTestSuite) TestGetNextLevel_ProjectsWhatTheSDKHandsIt() {
	s.expectOwned(classes.Bard)
	s.sessions.nextLevel = func(in *sdk.NextLevelInput) (*sdk.NextLevelOutput, error) {
		s.Equal(levelUpCharacterID, in.Character)
		return &sdk.NextLevelOutput{
			// The sheet HOLDS 1; the level being described is 2. The two are
			// separate fields on the SDK for a reason, and a fixture that set
			// only one of them is how the projection read the wrong one in the
			// first place.
			Level:          1,
			ClassLevel:     2,
			CharacterLevel: 2,
			Class:          refs.Classes.Bard().String(),
			ClassName:      "Bard",
			HitDie:         8,
			Choices: []sdk.LevelChoice{{
				ID:         "bard-spells-2",
				Label:      "Choose 1 spell",
				Kind:       sdk.LevelChoiceSpell,
				Count:      1,
				SpellLevel: 1,
				Options:    []string{refs.Spells.HealingWord().String()},
			}},
		}, nil
	}

	got, err := s.handler.GetNextLevel(s.ctx, &dnd5ev1alpha1.GetNextLevelRequest{
		CharacterId: levelUpCharacterID,
	})

	s.Require().NoError(err)
	s.Equal(int32(2), got.GetLevel(),
		"the level being TAKEN, not the one the sheet holds")
	s.Equal(dnd5ev1alpha1.Class_CLASS_BARD, got.GetClass(), "the class ref becomes the wire's enum")
	s.Equal(int32(8), got.GetHitDie())

	s.Require().Len(got.GetChoices(), 1)
	choice := got.GetChoices()[0]
	s.Equal("bard-spells-2", choice.GetId())
	s.Equal("Choose 1 spell", choice.GetDescription())
	s.Equal(int32(1), choice.GetChooseCount())
	s.Equal(dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_SPELLS, choice.GetChoiceType())
	s.Equal(int32(1), choice.GetSpellOptions().GetSpellLevel())
	s.Equal([]string{refs.Spells.HealingWord().String()}, choice.GetSpellOptions().GetAvailableRefs(),
		"one ref in, the same one ref out")
}

// TestGetNextLevel_AConfirmationNamesWhatItBrings is R4.14 on the wire: a
// level that asks nothing is still a screen with content. The feature and the
// hit die are what make it "Level 2: Action Surge" rather than a bare button.
func (s *LevelUpHandlerTestSuite) TestGetNextLevel_AConfirmationNamesWhatItBrings() {
	s.expectOwned(classes.Fighter)
	s.sessions.nextLevel = func(*sdk.NextLevelInput) (*sdk.NextLevelOutput, error) {
		return &sdk.NextLevelOutput{
			Level:          1,
			ClassLevel:     2,
			CharacterLevel: 2,
			Class:          refs.Classes.Fighter().String(),
			ClassName:      "Fighter",
			HitDie:         10,
			Features:       []string{refs.Features.ActionSurge().String()},
		}, nil
	}

	got, err := s.handler.GetNextLevel(s.ctx, &dnd5ev1alpha1.GetNextLevelRequest{
		CharacterId: levelUpCharacterID,
	})

	s.Require().NoError(err)
	s.Empty(got.GetChoices())
	s.Equal(int32(10), got.GetHitDie())
	s.Require().Len(got.GetFeatures(), 1)
	s.Equal(refs.Features.ActionSurge().String(), got.GetFeatures()[0].GetId())
	s.Equal("Action Surge", got.GetFeatures()[0].GetName())
	s.Equal(int32(2), got.GetFeatures()[0].GetLevel())
	s.Equal("Fighter", got.GetFeatures()[0].GetClassName())
}

// TestGetNextLevel_AForeignCharacterIsNotFoundAndNeverReachesTheSDK pins the
// gate. Ownership of the calling player is transport's, not the engine's: the SDK is
// handed a character id and has no notion of who holds the connection.
func (s *LevelUpHandlerTestSuite) TestGetNextLevel_AForeignCharacterIsNotFoundAndNeverReachesTheSDK() {
	s.mockService.EXPECT().
		GetCharacterRecord(gomock.Any(), &character.GetCharacterRecordInput{CharacterID: levelUpCharacterID}).
		Return(&character.GetCharacterRecordOutput{
			Character: &entities.Character{Data: &toolkitchar.Data{
				ID: levelUpCharacterID, PlayerID: "somebody-else",
			}},
		}, nil)

	_, err := s.handler.GetNextLevel(s.ctx, &dnd5ev1alpha1.GetNextLevelRequest{
		CharacterId: levelUpCharacterID,
	})

	s.Equal(codes.NotFound, status.Code(err))
	s.Zero(s.sessions.nextLevelCalls, "a character the caller does not own never reaches the engine")
}

// TestLevelUp_AForeignCharacterIsNotFoundAndNeverReachesTheSDK: the write
// refuses the same way the read does, and for the same reason.
func (s *LevelUpHandlerTestSuite) TestLevelUp_AForeignCharacterIsNotFoundAndNeverReachesTheSDK() {
	s.mockService.EXPECT().
		GetCharacterRecord(gomock.Any(), &character.GetCharacterRecordInput{CharacterID: levelUpCharacterID}).
		Return(&character.GetCharacterRecordOutput{
			Character: &entities.Character{Data: &toolkitchar.Data{
				ID: levelUpCharacterID, PlayerID: "somebody-else",
			}},
		}, nil)

	_, err := s.handler.LevelUp(s.ctx, &dnd5ev1alpha1.LevelUpRequest{
		CharacterId:    levelUpCharacterID,
		HitPointMethod: dnd5ev1alpha1.HitPointMethod_HIT_POINT_METHOD_AVERAGE,
	})

	s.Equal(codes.NotFound, status.Code(err))
	s.Zero(s.sessions.levelUpCalls, "nothing is leveled for a caller who does not own the sheet")
}

// TestLevelUp_UnspecifiedMethodNeverReachesTheSDK. Rolled and averaged write
// different numbers into a record that is never corrected, so there is no
// defensible default between them and the refusal comes before anything runs.
func (s *LevelUpHandlerTestSuite) TestLevelUp_UnspecifiedMethodNeverReachesTheSDK() {
	_, err := s.handler.LevelUp(s.ctx, &dnd5ev1alpha1.LevelUpRequest{
		CharacterId: levelUpCharacterID,
	})

	s.Equal(codes.InvalidArgument, status.Code(err))
	s.Contains(status.Convert(err).Message(), "hit_point_method")
	s.Zero(s.sessions.levelUpCalls)
}

// TestLevelUp_SendsTheChoiceIdAndRefsAndNoCategory pins the submission shape.
//
// The SDK derives the kind of each answer from the question it asked under
// that id, so a category on the way back would be a second name for one fact,
// free to disagree with the first. What crosses is the id and the refs.
func (s *LevelUpHandlerTestSuite) TestLevelUp_SendsTheChoiceIdAndRefsAndNoCategory() {
	s.mockService.EXPECT().
		GetCharacterRecord(gomock.Any(), &character.GetCharacterRecordInput{CharacterID: levelUpCharacterID}).
		Return(s.ownedRecord(classes.Bard), nil)
	s.mockService.EXPECT().
		GetCharacter(gomock.Any(), &character.GetCharacterInput{CharacterID: levelUpCharacterID}).
		Return(s.ownedCharacter(classes.Bard, 2), nil)
	s.sessions.levelUp = func(*sdk.LevelUpInput) (*sdk.LevelUpOutput, error) {
		return &sdk.LevelUpOutput{Gained: sdk.LevelGained{CharacterLevel: 2}}, nil
	}

	_, err := s.handler.LevelUp(s.ctx, &dnd5ev1alpha1.LevelUpRequest{
		CharacterId:    levelUpCharacterID,
		HitPointMethod: dnd5ev1alpha1.HitPointMethod_HIT_POINT_METHOD_AVERAGE,
		Choices: []*dnd5ev1alpha1.ChoiceData{{
			Category: dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_SPELLS,
			ChoiceId: "bard-spells-2",
			Selection: &dnd5ev1alpha1.ChoiceData_Spells{Spells: &dnd5ev1alpha1.SpellSelection{
				SpellRefs: []string{refs.Spells.HealingWord().String()},
			}},
		}},
	})

	s.Require().NoError(err)
	s.Require().NotNil(s.sessions.lastLevelUp)
	s.Equal(levelUpCharacterID, s.sessions.lastLevelUp.Character)
	s.Equal(sdk.HitPointsAverage, s.sessions.lastLevelUp.HitPointMethod)
	s.Require().Len(s.sessions.lastLevelUp.Choices, 1)
	s.Equal("bard-spells-2", s.sessions.lastLevelUp.Choices[0].ChoiceID)
	s.Equal([]string{refs.Spells.HealingWord().String()}, s.sessions.lastLevelUp.Choices[0].Selections)
}

// TestLevelUp_ReportsWhatTheLevelBroughtAndRereadsTheSheet pins both halves of
// the response.
//
// The SDK returns no character by its own boundary law -- it reports that it
// saved -- so the projected sheet comes from a READ, which is also what makes
// the response show what is actually stored rather than a value handed back.
//
// R4.7 is why the resource changes are on the wire at all: "a slot increase is
// not a question and is applied without asking", so nothing on the screen
// would mention it unless the engine said so.
func (s *LevelUpHandlerTestSuite) TestLevelUp_ReportsWhatTheLevelBroughtAndRereadsTheSheet() {
	s.mockService.EXPECT().
		GetCharacterRecord(gomock.Any(), &character.GetCharacterRecordInput{CharacterID: levelUpCharacterID}).
		Return(s.ownedRecord(classes.Bard), nil)
	s.mockService.EXPECT().
		GetCharacter(gomock.Any(), &character.GetCharacterInput{CharacterID: levelUpCharacterID}).
		Return(s.ownedCharacter(classes.Bard, 2), nil)
	s.sessions.levelUp = func(*sdk.LevelUpInput) (*sdk.LevelUpOutput, error) {
		return &sdk.LevelUpOutput{Gained: sdk.LevelGained{
			CharacterLevel: 2,
			ClassLevel:     2,
			HitPointGain:   6,
			Resources: []sdk.ResourceMaximumChange{
				{Key: "spell_slot_level_1", Name: "1st-level Spell Slots", From: 2, To: 3},
				{Key: "hit_dice", Name: "Hit Dice", From: 1, To: 2},
			},
		}}, nil
	}

	got, err := s.handler.LevelUp(s.ctx, &dnd5ev1alpha1.LevelUpRequest{
		CharacterId:    levelUpCharacterID,
		HitPointMethod: dnd5ev1alpha1.HitPointMethod_HIT_POINT_METHOD_AVERAGE,
	})

	s.Require().NoError(err)
	s.Equal(int32(2), got.GetCharacter().GetLevel(), "the re-read sheet, not the request")
	s.Equal(int32(300), got.GetCharacter().GetExperiencePoints())
	s.Equal(int32(2), got.GetGained().GetLevel())
	s.Equal(int32(6), got.GetGained().GetHitPointsGained())

	s.Require().Len(got.GetGained().GetResourceChanges(), 2)
	first := got.GetGained().GetResourceChanges()[0]
	s.Equal("spell_slot_level_1", first.GetKey())
	s.Equal("1st-level Spell Slots", first.GetName(), "the SDK names the pool; nothing here looks it up")
	s.Equal(int32(2), first.GetPreviousMaximum())
	s.Equal(int32(3), first.GetNewMaximum())
	second := got.GetGained().GetResourceChanges()[1]
	s.Equal("hit_dice", second.GetKey())
	s.Equal(int32(1), second.GetPreviousMaximum())
	s.Equal(int32(2), second.GetNewMaximum())
}

// TestLevelUp_CarriesTheSDKRefusalWithItsOwnCodeAndSentence pins what a refused
// level tells the player.
//
// The engine names what it refused and why; the client shows that sentence.
// The code comes from the one shared translation table, not from a second one
// in this package. And the sheet is never re-read after a refusal: a client
// that got a character back alongside an error would have no way to know
// whether the level happened.
func (s *LevelUpHandlerTestSuite) TestLevelUp_CarriesTheSDKRefusalWithItsOwnCodeAndSentence() {
	s.expectOwned(classes.Fighter)
	s.sessions.levelUp = func(*sdk.LevelUpInput) (*sdk.LevelUpOutput, error) {
		// ErrCannotAdvance is the SDK's unearned-level refusal. What this test
		// pins is the CODE and the SENTENCE, not the sentinel: the engine
		// names the total and the threshold, and that is what the player
		// reads.
		return nil, fmt.Errorf(
			"character %q has 0 experience and level 2 needs 300: %w",
			levelUpCharacterID, sdk.ErrCannotAdvance)
	}

	_, err := s.handler.LevelUp(s.ctx, &dnd5ev1alpha1.LevelUpRequest{
		CharacterId:    levelUpCharacterID,
		HitPointMethod: dnd5ev1alpha1.HitPointMethod_HIT_POINT_METHOD_AVERAGE,
	})

	s.Equal(codes.FailedPrecondition, status.Code(err))
	s.Contains(status.Convert(err).Message(), "300", "the engine's own sentence reaches the client")
	s.Contains(status.Convert(err).Message(), "0 experience")
}

// TestLevelUp_GainedFeaturesReachTheWire is the write side of done-when 6: "a
// fighter at 300 XP is offered a confirmation that names Action Surge, takes
// it, and comes out with Action Surge."
//
// The READ side was pinned and the write side was not: replacing the gained
// features projection with nil passed the entire suite, integration run
// included. This asserts the ref, the name, the level and the class name, so
// nil-ing it fails here — and the class name is the one field proving the
// re-read sheet feeds the projection, since LevelGained carries no class.
func (s *LevelUpHandlerTestSuite) TestLevelUp_GainedFeaturesReachTheWire() {
	s.expectOwned(classes.Fighter)
	s.mockService.EXPECT().
		GetCharacter(gomock.Any(), &character.GetCharacterInput{CharacterID: levelUpCharacterID}).
		Return(s.ownedCharacter(classes.Fighter, 2), nil)
	s.sessions.levelUp = func(*sdk.LevelUpInput) (*sdk.LevelUpOutput, error) {
		return &sdk.LevelUpOutput{Gained: sdk.LevelGained{
			CharacterLevel: 2,
			HitPointGain:   7,
			Features:       []string{refs.Features.ActionSurge().String()},
		}}, nil
	}

	got, err := s.handler.LevelUp(s.ctx, &dnd5ev1alpha1.LevelUpRequest{
		CharacterId:    levelUpCharacterID,
		HitPointMethod: dnd5ev1alpha1.HitPointMethod_HIT_POINT_METHOD_ROLLED,
	})

	s.Require().NoError(err)
	s.Require().Len(got.GetGained().GetFeatures(), 1,
		"the level granted a feature and the response must name it")
	feature := got.GetGained().GetFeatures()[0]
	s.Equal(refs.Features.ActionSurge().String(), feature.GetId())
	s.Equal("Action Surge", feature.GetName())
	s.Equal(int32(2), feature.GetLevel())
	s.Equal("Fighter", feature.GetClassName(),
		"from the re-read sheet, since LevelGained carries no class")
}

// TestGetNextLevel_AnUnknownChoiceKindRefusesTheRead pins R6.1a: a requirement
// kind the seam cannot offer is refused at the read, "so a client is never
// shown a confirmation the write will refuse."
//
// Before this, an unknown kind was projected as UNSPECIFIED with its options
// still packed into SpellOptions — a spell picker for a question that is not
// about spells — and levelChoiceSubmissions refused that same category coming
// back. The server offered a choice its own write path rejects.
//
// The kind here is deliberately out of range rather than a real constant:
// LevelChoiceKind has three values (cantrip, spell, subclass), and the case
// this guards is a fourth one arriving -- an ability score improvement is the
// likeliest, and it carries options that are neither spells nor subclasses.
func (s *LevelUpHandlerTestSuite) TestGetNextLevel_AnUnknownChoiceKindRefusesTheRead() {
	s.expectOwned(classes.Fighter)
	s.sessions.nextLevel = func(*sdk.NextLevelInput) (*sdk.NextLevelOutput, error) {
		return &sdk.NextLevelOutput{
			Level: 3, ClassLevel: 4, CharacterLevel: 4,
			Class:     refs.Classes.Fighter().String(),
			ClassName: "Fighter",
			HitDie:    10,
			Choices: []sdk.LevelChoice{{
				ID:      "fighter-asi-4",
				Label:   "Improve your ability scores",
				Kind:    sdk.LevelChoiceKind("ability_score_improvement"),
				Count:   1,
				Options: []string{"dnd5e:abilities:str"},
			}},
		}, nil
	}

	_, err := s.handler.GetNextLevel(s.ctx, &dnd5ev1alpha1.GetNextLevelRequest{
		CharacterId: levelUpCharacterID,
	})

	s.Require().Error(err, "a kind this build cannot offer must not be projected")
	s.Equal(codes.FailedPrecondition, status.Code(err),
		"the ENGINE sent a kind this build cannot read; the caller asked a "+
			"well-formed question and nothing they change would help, so this is "+
			"not their invalid argument")
	s.Contains(status.Convert(err).Message(), "ability_score_improvement",
		"the refusal names the kind, so the gap is diagnosable from the wire")
}

// TestLevelChoiceCategory_MapsTheKindsThisBuildOffers is the positive half, so
// the refusal above cannot be satisfied by refusing everything.
func (s *LevelUpHandlerTestSuite) TestLevelChoiceCategory_MapsTheKindsThisBuildOffers() {
	spells, err := levelChoiceCategory(sdk.LevelChoiceSpell)
	s.Require().NoError(err)
	s.Equal(dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_SPELLS, spells)

	cantrips, err := levelChoiceCategory(sdk.LevelChoiceCantrip)
	s.Require().NoError(err)
	s.Equal(dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_CANTRIPS, cantrips)

	subclass, err := levelChoiceCategory(sdk.LevelChoiceSubclass)
	s.Require().NoError(err)
	s.Equal(dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_SUBCLASS, subclass)
	fightingStyle, err := levelChoiceCategory(sdk.LevelChoiceFightingStyle)
	s.Require().NoError(err)
	s.Equal(dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_FIGHTING_STYLE, fightingStyle)
}

// TestLevelUpSubmissions_RefuseACategoryThisPathCannotAnswer. A dropped answer
// reaches the engine as a missing one, and the player is told they failed to
// choose something they did choose -- so an unreadable choice is an error that
// names it.
func (s *LevelUpHandlerTestSuite) TestLevelUpSubmissions_RefuseACategoryThisPathCannotAnswer() {
	_, err := levelChoiceSubmissions([]*dnd5ev1alpha1.ChoiceData{{
		Category: dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_SKILLS,
		ChoiceId: "rogue-skills-2",
	}})

	s.Equal(codes.InvalidArgument, status.Code(err))
	s.Contains(status.Convert(err).Message(), "rogue-skills-2")
}

// TestLevelUpSubmissions_AcceptBothSpellShapes: cantrips and leveled spells
// are separate categories on the wire and both are level-up answers.
func (s *LevelUpHandlerTestSuite) TestLevelUpSubmissions_AcceptBothSpellShapes() {
	got, err := levelChoiceSubmissions([]*dnd5ev1alpha1.ChoiceData{
		{
			Category: dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_CANTRIPS,
			ChoiceId: "bard-cantrips-4",
			Selection: &dnd5ev1alpha1.ChoiceData_Spells{Spells: &dnd5ev1alpha1.SpellSelection{
				SpellRefs: []string{refs.Spells.ViciousMockery().String()},
			}},
		},
		{
			Category: dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_SPELLS,
			ChoiceId: "bard-spells-2",
			Selection: &dnd5ev1alpha1.ChoiceData_Spells{Spells: &dnd5ev1alpha1.SpellSelection{
				SpellRefs: []string{refs.Spells.HealingWord().String()},
			}},
		},
	})

	s.Require().NoError(err)
	s.Require().Len(got, 2)
	s.Equal("bard-cantrips-4", got[0].ChoiceID)
	s.Equal([]string{refs.Spells.ViciousMockery().String()}, got[0].Selections)
	s.Equal("bard-spells-2", got[1].ChoiceID)
	s.Equal([]string{refs.Spells.HealingWord().String()}, got[1].Selections)
}

// TestNewHandler_RefusesWithoutTheSDK. A handler that serves every other RPC
// and panics on the two advancement ones is a worse failure than one that
// refuses to build.
func (s *LevelUpHandlerTestSuite) TestNewHandler_RefusesWithoutTheSDK() {
	_, err := NewHandler(&HandlerConfig{CharacterService: s.mockService})

	s.Require().Error(err)
	s.Contains(err.Error(), "session SDK is required")
}

// subclassRef is the canonical ref the SDK uses for a subclass option and a
// subclass selection: "dnd5e:subclasses:<id>".
func subclassRef(id classes.Subclass) string {
	return (&core.Ref{Module: refs.Module, Type: refs.TypeSubclasses, ID: id}).String()
}

// TestGetNextLevel_AFighterIsOfferedItsArchetype: a level 2 fighter's next
// level asks for its Martial Archetype, and the wire carries that question as
// a subclass choice with the rulebook's options as Subclass values.
//
// Which subclasses are offered is the SDK's answer; what is tested here is
// that the one option handed over arrives as SUBCLASS_CHAMPION under the
// subclass category, and in no spell arm.
func (s *LevelUpHandlerTestSuite) TestGetNextLevel_AFighterIsOfferedItsArchetype() {
	s.expectOwned(classes.Fighter)
	s.sessions.nextLevel = func(*sdk.NextLevelInput) (*sdk.NextLevelOutput, error) {
		return &sdk.NextLevelOutput{
			Level: 2, ClassLevel: 3, CharacterLevel: 3,
			Class:     refs.Classes.Fighter().String(),
			ClassName: "Fighter",
			HitDie:    10,
			Choices: []sdk.LevelChoice{{
				ID:      "fighter-archetype",
				Label:   "Choose your Martial Archetype",
				Kind:    sdk.LevelChoiceSubclass,
				Count:   1,
				Options: []string{subclassRef(classes.Champion)},
			}},
		}, nil
	}

	got, err := s.handler.GetNextLevel(s.ctx, &dnd5ev1alpha1.GetNextLevelRequest{
		CharacterId: levelUpCharacterID,
	})

	s.Require().NoError(err)
	s.Require().Len(got.GetChoices(), 1)
	choice := got.GetChoices()[0]
	s.Equal("fighter-archetype", choice.GetId())
	s.Equal(int32(1), choice.GetChooseCount())
	s.Equal(dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_SUBCLASS, choice.GetChoiceType())
	s.Equal([]dnd5ev1alpha1.Subclass{dnd5ev1alpha1.Subclass_SUBCLASS_CHAMPION},
		choice.GetSubclassOptions().GetAvailable(),
		"the one option the SDK offered, as the wire's enum")
	s.Nil(choice.GetSpellOptions(), "a subclass question is not labeled as a spell picker")
}

// TestGetNextLevel_ASubclassOptionWithNoWireValueIsAnInternalError: an option
// the wire cannot name is never dropped. Dropping it would show the player a
// shorter list than the rulebook offered -- the server deciding which
// subclasses are offered -- so the read fails and names the ref.
func (s *LevelUpHandlerTestSuite) TestGetNextLevel_ASubclassOptionWithNoWireValueIsAnInternalError() {
	s.expectOwned(classes.Fighter)
	unmapped := "dnd5e:subclasses:no-such-archetype"
	s.sessions.nextLevel = func(*sdk.NextLevelInput) (*sdk.NextLevelOutput, error) {
		return &sdk.NextLevelOutput{
			Level: 2, ClassLevel: 3, CharacterLevel: 3,
			Class:     refs.Classes.Fighter().String(),
			ClassName: "Fighter",
			HitDie:    10,
			Choices: []sdk.LevelChoice{{
				ID:      "fighter-archetype",
				Label:   "Choose your Martial Archetype",
				Kind:    sdk.LevelChoiceSubclass,
				Count:   1,
				Options: []string{subclassRef(classes.Champion), unmapped},
			}},
		}, nil
	}

	_, err := s.handler.GetNextLevel(s.ctx, &dnd5ev1alpha1.GetNextLevelRequest{
		CharacterId: levelUpCharacterID,
	})

	s.Require().Error(err)
	s.Equal(codes.Internal, status.Code(err))
	s.Contains(status.Convert(err).Message(), unmapped)
}

// TestLevelUp_AFighterBecomesAChampion: the wire's SUBCLASS_CHAMPION reaches
// the SDK as the Champion's canonical ref, and the re-read sheet comes back
// carrying its subclass and the statuses the subclass gave it.
func (s *LevelUpHandlerTestSuite) TestLevelUp_AFighterBecomesAChampion() {
	s.expectOwned(classes.Fighter)
	s.mockService.EXPECT().
		GetCharacter(gomock.Any(), &character.GetCharacterInput{CharacterID: levelUpCharacterID}).
		Return(&character.GetCharacterOutput{
			Character: &entities.Character{Data: &toolkitchar.Data{
				ID:         levelUpCharacterID,
				PlayerID:   levelUpPlayerID,
				ClassID:    classes.Fighter,
				SubclassID: classes.Champion,
				Level:      3,
				Experience: 900,
			}},
			ArmorClass: &dnd5ecombat.ACBreakdown{Total: 16},
			Statuses: []tkstatus.StatusRow{{
				Ref:   refs.Statuses.ImprovedCritical(),
				Title: "Improved Critical",
			}},
		}, nil)
	s.sessions.levelUp = func(*sdk.LevelUpInput) (*sdk.LevelUpOutput, error) {
		return &sdk.LevelUpOutput{Gained: sdk.LevelGained{CharacterLevel: 3, ClassLevel: 3}}, nil
	}

	got, err := s.handler.LevelUp(s.ctx, &dnd5ev1alpha1.LevelUpRequest{
		CharacterId:    levelUpCharacterID,
		HitPointMethod: dnd5ev1alpha1.HitPointMethod_HIT_POINT_METHOD_AVERAGE,
		Choices: []*dnd5ev1alpha1.ChoiceData{{
			Category: dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_SUBCLASS,
			ChoiceId: "fighter-archetype",
			Selection: &dnd5ev1alpha1.ChoiceData_Subclass{Subclass: &dnd5ev1alpha1.SubclassSelection{
				Subclass: dnd5ev1alpha1.Subclass_SUBCLASS_CHAMPION,
			}},
		}},
	})

	s.Require().NoError(err)
	s.Require().NotNil(s.sessions.lastLevelUp)
	s.Require().Len(s.sessions.lastLevelUp.Choices, 1)
	s.Equal("fighter-archetype", s.sessions.lastLevelUp.Choices[0].ChoiceID)
	s.Equal([]string{subclassRef(classes.Champion)}, s.sessions.lastLevelUp.Choices[0].Selections,
		"the wire's enum reaches the SDK as the subclass's canonical ref")

	s.Equal(dnd5ev1alpha1.Subclass_SUBCLASS_CHAMPION, got.GetCharacter().GetSubclass(),
		"the re-read sheet carries its subclass")
	conditionIDs := make([]dnd5ev1alpha1.ConditionId, 0, len(got.GetCharacter().GetActiveConditions()))
	for _, condition := range got.GetCharacter().GetActiveConditions() {
		conditionIDs = append(conditionIDs, condition.GetId())
	}
	s.Contains(conditionIDs, dnd5ev1alpha1.ConditionId_CONDITION_ID_IMPROVED_CRITICAL,
		"the statuses read with the sheet reach the returned character")
}

// TestLevelUpSubmissions_RefuseAnUnspecifiedSubclass: a subclass answer that
// names no subclass -- the enum left unset, or no selection at all -- is the
// client's invalid argument, refused before the SDK is reached and naming the
// choice.
func (s *LevelUpHandlerTestSuite) TestLevelUpSubmissions_RefuseAnUnspecifiedSubclass() {
	for name, selection := range map[string]*dnd5ev1alpha1.ChoiceData_Subclass{
		"unspecified enum": {Subclass: &dnd5ev1alpha1.SubclassSelection{
			Subclass: dnd5ev1alpha1.Subclass_SUBCLASS_UNSPECIFIED,
		}},
		"no selection": nil,
	} {
		s.Run(name, func() {
			data := &dnd5ev1alpha1.ChoiceData{
				Category: dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_SUBCLASS,
				ChoiceId: "fighter-archetype",
			}
			if selection != nil {
				data.Selection = selection
			}

			_, err := levelChoiceSubmissions([]*dnd5ev1alpha1.ChoiceData{data})

			s.Require().Error(err)
			s.Equal(codes.InvalidArgument, status.Code(err))
			s.Contains(status.Convert(err).Message(), "fighter-archetype")
			s.NotContains(status.Convert(err).Message(), "only spells and cantrips",
				"refused because no subclass was named, not because the category is unread")
		})
	}
}

// TestLevelUpSubmissions_RefuseTwoAnswersToOneChoice: at most one submission
// per choice id reaches the session. Two answers to one archetype choice would
// otherwise both be recorded with the first winning (rpg-toolkit#3147), so the
// second is the client's invalid argument, naming the choice.
func (s *LevelUpHandlerTestSuite) TestLevelUpSubmissions_RefuseTwoAnswersToOneChoice() {
	answer := func(subclass dnd5ev1alpha1.Subclass) *dnd5ev1alpha1.ChoiceData {
		return &dnd5ev1alpha1.ChoiceData{
			Category: dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_SUBCLASS,
			ChoiceId: "fighter-archetype",
			Selection: &dnd5ev1alpha1.ChoiceData_Subclass{Subclass: &dnd5ev1alpha1.SubclassSelection{
				Subclass: subclass,
			}},
		}
	}

	_, err := levelChoiceSubmissions([]*dnd5ev1alpha1.ChoiceData{
		answer(dnd5ev1alpha1.Subclass_SUBCLASS_CHAMPION),
		answer(dnd5ev1alpha1.Subclass_SUBCLASS_BATTLE_MASTER),
	})

	s.Require().Error(err)
	s.Equal(codes.InvalidArgument, status.Code(err))
	s.Contains(status.Convert(err).Message(), "fighter-archetype")
}

// fightingStyleRef is the canonical ref the SDK uses for a fighting-style
// option and a fighting-style selection: "dnd5e:fighting_styles:<id>".
func fightingStyleRef(id string) string {
	return (&core.Ref{Module: refs.Module, Type: refs.TypeFightingStyles, ID: id}).String()
}

// paladinStyleChoice is the question a level 1 paladin's next level asks, as
// the SDK hands it over, with the given option refs.
func paladinStyleChoice(options ...string) sdk.LevelChoice {
	return sdk.LevelChoice{
		ID:      "paladin-fighting-style",
		Label:   "Choose a fighting style",
		Kind:    sdk.LevelChoiceFightingStyle,
		Count:   1,
		Options: options,
	}
}

// TestGetNextLevel_APaladinIsOfferedItsFightingStyle: a level 1 paladin's
// next level asks for a fighting style, and the wire carries it as a
// fighting-style choice whose options are the SDK's refs as FightingStyle
// values, in the SDK's order, in no spell arm.
func (s *LevelUpHandlerTestSuite) TestGetNextLevel_APaladinIsOfferedItsFightingStyle() {
	s.expectOwned(classes.Paladin)
	s.sessions.nextLevel = func(*sdk.NextLevelInput) (*sdk.NextLevelOutput, error) {
		return &sdk.NextLevelOutput{
			Level: 1, ClassLevel: 2, CharacterLevel: 2,
			Class:     refs.Classes.Paladin().String(),
			ClassName: "Paladin",
			HitDie:    10,
			Choices: []sdk.LevelChoice{paladinStyleChoice(
				fightingStyleRef("defense"),
				fightingStyleRef("dueling"),
				fightingStyleRef("great_weapon_fighting"),
				fightingStyleRef("protection"),
			)},
		}, nil
	}

	got, err := s.handler.GetNextLevel(s.ctx, &dnd5ev1alpha1.GetNextLevelRequest{
		CharacterId: levelUpCharacterID,
	})

	s.Require().NoError(err)
	s.Require().Len(got.GetChoices(), 1)
	choice := got.GetChoices()[0]
	s.Equal("paladin-fighting-style", choice.GetId())
	s.Equal("Choose a fighting style", choice.GetDescription())
	s.Equal(int32(1), choice.GetChooseCount())
	s.Equal(dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_FIGHTING_STYLE, choice.GetChoiceType())
	s.Equal([]dnd5ev1alpha1.FightingStyle{
		dnd5ev1alpha1.FightingStyle_FIGHTING_STYLE_DEFENSE,
		dnd5ev1alpha1.FightingStyle_FIGHTING_STYLE_DUELING,
		dnd5ev1alpha1.FightingStyle_FIGHTING_STYLE_GREAT_WEAPON_FIGHTING,
		dnd5ev1alpha1.FightingStyle_FIGHTING_STYLE_PROTECTION,
	}, choice.GetFightingStyleOptions().GetAvailable(),
		"the SDK's four options, as the wire's enum, in its order")
	s.Nil(choice.GetSpellOptions(), "a fighting-style question is not labeled as a spell picker")
}

// TestGetNextLevel_AFightingStyleOptionWithNoWireValueIsAnInternalError: an
// option the wire cannot name is never dropped. Dropping it would show the
// player a shorter list than the rulebook offered -- the server deciding which
// styles are offered -- so the read fails and names the ref.
func (s *LevelUpHandlerTestSuite) TestGetNextLevel_AFightingStyleOptionWithNoWireValueIsAnInternalError() {
	s.expectOwned(classes.Paladin)
	unmapped := fightingStyleRef("no-such-style")
	s.sessions.nextLevel = func(*sdk.NextLevelInput) (*sdk.NextLevelOutput, error) {
		return &sdk.NextLevelOutput{
			Level: 1, ClassLevel: 2, CharacterLevel: 2,
			Class:     refs.Classes.Paladin().String(),
			ClassName: "Paladin",
			HitDie:    10,
			Choices:   []sdk.LevelChoice{paladinStyleChoice(fightingStyleRef("defense"), unmapped)},
		}, nil
	}

	_, err := s.handler.GetNextLevel(s.ctx, &dnd5ev1alpha1.GetNextLevelRequest{
		CharacterId: levelUpCharacterID,
	})

	s.Require().Error(err)
	s.Equal(codes.Internal, status.Code(err))
	s.Contains(status.Convert(err).Message(), unmapped)
}

// paladinStyleAnswer is one answer to the paladin's fighting-style choice, as
// a client sends it.
func paladinStyleAnswer(style dnd5ev1alpha1.FightingStyle) *dnd5ev1alpha1.ChoiceData {
	return &dnd5ev1alpha1.ChoiceData{
		Category: dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_FIGHTING_STYLE,
		ChoiceId: "paladin-fighting-style",
		Selection: &dnd5ev1alpha1.ChoiceData_FightingStyle{FightingStyle: &dnd5ev1alpha1.FightingStyleSelection{
			Style: style,
		}},
	}
}

// TestLevelUp_APaladinTakesAFightingStyle: the wire's FIGHTING_STYLE_DUELING
// reaches the SDK as the style's canonical ref, one selection in one
// submission, and the re-read sheet comes back holding the style.
func (s *LevelUpHandlerTestSuite) TestLevelUp_APaladinTakesAFightingStyle() {
	s.expectOwned(classes.Paladin)
	s.mockService.EXPECT().
		GetCharacter(gomock.Any(), &character.GetCharacterInput{CharacterID: levelUpCharacterID}).
		Return(&character.GetCharacterOutput{
			Character: &entities.Character{Data: &toolkitchar.Data{
				ID:         levelUpCharacterID,
				PlayerID:   levelUpPlayerID,
				ClassID:    classes.Paladin,
				Level:      2,
				Experience: 300,
			}},
			ArmorClass: &dnd5ecombat.ACBreakdown{Total: 16},
			Statuses: []tkstatus.StatusRow{{
				Ref:   tkstatus.RefOf("fighting_style_dueling"),
				Title: "Dueling",
			}},
		}, nil)
	s.sessions.levelUp = func(*sdk.LevelUpInput) (*sdk.LevelUpOutput, error) {
		return &sdk.LevelUpOutput{Gained: sdk.LevelGained{CharacterLevel: 2, ClassLevel: 2}}, nil
	}

	got, err := s.handler.LevelUp(s.ctx, &dnd5ev1alpha1.LevelUpRequest{
		CharacterId:    levelUpCharacterID,
		HitPointMethod: dnd5ev1alpha1.HitPointMethod_HIT_POINT_METHOD_AVERAGE,
		Choices:        []*dnd5ev1alpha1.ChoiceData{paladinStyleAnswer(dnd5ev1alpha1.FightingStyle_FIGHTING_STYLE_DUELING)},
	})

	s.Require().NoError(err)
	s.Require().NotNil(s.sessions.lastLevelUp)
	s.Require().Len(s.sessions.lastLevelUp.Choices, 1)
	s.Equal("paladin-fighting-style", s.sessions.lastLevelUp.Choices[0].ChoiceID)
	s.Equal([]string{fightingStyleRef("dueling")}, s.sessions.lastLevelUp.Choices[0].Selections,
		"the wire's enum reaches the SDK as the style's canonical ref, and only it")

	s.Equal(int32(2), got.GetCharacter().GetLevel())
	s.Contains(got.GetCharacter().GetFightingStyles(), dnd5ev1alpha1.FightingStyle_FIGHTING_STYLE_DUELING,
		"the held style reaches the returned character")
}

// TestLevelUpSubmissions_RefuseAnUnspecifiedFightingStyle: a fighting-style
// answer that names no style -- the enum left unset, no selection at all, or
// an out-of-range value this build has no style for (proto3 passes unknown
// enum integers through) -- is the client's invalid argument naming the
// choice. It is never answered by a default style on the player's behalf.
func (s *LevelUpHandlerTestSuite) TestLevelUpSubmissions_RefuseAnUnspecifiedFightingStyle() {
	for name, selection := range map[string]*dnd5ev1alpha1.ChoiceData_FightingStyle{
		"unspecified enum": {FightingStyle: &dnd5ev1alpha1.FightingStyleSelection{
			Style: dnd5ev1alpha1.FightingStyle_FIGHTING_STYLE_UNSPECIFIED,
		}},
		"no selection": nil,
		"out-of-range enum": {FightingStyle: &dnd5ev1alpha1.FightingStyleSelection{
			Style: dnd5ev1alpha1.FightingStyle(99),
		}},
	} {
		s.Run(name, func() {
			data := &dnd5ev1alpha1.ChoiceData{
				Category: dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_FIGHTING_STYLE,
				ChoiceId: "paladin-fighting-style",
			}
			if selection != nil {
				data.Selection = selection
			}

			got, err := levelChoiceSubmissions([]*dnd5ev1alpha1.ChoiceData{data})

			s.Require().Error(err, "no default style answers for the player: got %v", got)
			s.Equal(codes.InvalidArgument, status.Code(err))
			s.Contains(status.Convert(err).Message(), "paladin-fighting-style")
			s.NotContains(status.Convert(err).Message(), "level-up answers only",
				"refused because no style was named, not because the category is unread")
		})
	}
}

// TestLevelUp_TwoFightingStyleAnswersAreRefusedAtTheDoor: two answers to the
// paladin's one style choice are refused before the SDK is reached, so the
// refusal a client sees is this door's -- INVALID_ARGUMENT naming the choice
// -- and never the rulebook's own duplicate refusal behind it.
func (s *LevelUpHandlerTestSuite) TestLevelUp_TwoFightingStyleAnswersAreRefusedAtTheDoor() {
	s.expectOwned(classes.Paladin)

	_, err := s.handler.LevelUp(s.ctx, &dnd5ev1alpha1.LevelUpRequest{
		CharacterId:    levelUpCharacterID,
		HitPointMethod: dnd5ev1alpha1.HitPointMethod_HIT_POINT_METHOD_AVERAGE,
		Choices: []*dnd5ev1alpha1.ChoiceData{
			paladinStyleAnswer(dnd5ev1alpha1.FightingStyle_FIGHTING_STYLE_DEFENSE),
			paladinStyleAnswer(dnd5ev1alpha1.FightingStyle_FIGHTING_STYLE_DUELING),
		},
	})

	s.Require().Error(err)
	s.Equal(codes.InvalidArgument, status.Code(err))
	s.Equal(`choice "paladin-fighting-style" is answered more than once`, status.Convert(err).Message())
	s.Zero(s.sessions.levelUpCalls, "the SDK is never reached")
}

// TestLevelUp_AnOutOfRangeFightingStyleNeverReachesTheSDK: a fighting style
// value this build has no style for is refused at the door as INVALID_ARGUMENT
// naming the choice, and the SDK is never called -- creation's converter
// would otherwise answer Defense for it.
func (s *LevelUpHandlerTestSuite) TestLevelUp_AnOutOfRangeFightingStyleNeverReachesTheSDK() {
	s.expectOwned(classes.Paladin)

	_, err := s.handler.LevelUp(s.ctx, &dnd5ev1alpha1.LevelUpRequest{
		CharacterId:    levelUpCharacterID,
		HitPointMethod: dnd5ev1alpha1.HitPointMethod_HIT_POINT_METHOD_AVERAGE,
		Choices: []*dnd5ev1alpha1.ChoiceData{
			paladinStyleAnswer(dnd5ev1alpha1.FightingStyle(99)),
		},
	})

	s.Require().Error(err)
	s.Equal(codes.InvalidArgument, status.Code(err))
	s.Contains(status.Convert(err).Message(), "paladin-fighting-style")
	s.Zero(s.sessions.levelUpCalls, "the SDK is never reached")
}
