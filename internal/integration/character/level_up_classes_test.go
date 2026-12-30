// Copyright (C) 2026 Kirk Diggler
// SPDX-License-Identifier: GPL-3.0-or-later

package characterintegration

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	dnd5ev1alpha1 "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/v1alpha1"
	"github.com/KirkDiggler/rpg-api/internal/integration/harness"
	characterrepo "github.com/KirkDiggler/rpg-api/internal/repositories/character"
	"github.com/KirkDiggler/rpg-api/internal/sandboxseed"
)

// LevelUpClassesSuite runs the per-class fixture set against the real
// CharacterService and real Redis.
//
// This is the test that answers the question the set exists for: can every
// class be created from its own catalog entry, with no per-class code, and be
// standing at the level-2 threshold afterwards. A fake catalog could only prove
// the loop iterates.
type LevelUpClassesSuite struct {
	suite.Suite
	ctx     context.Context
	cancel  context.CancelFunc
	server  *harness.TestServer
	release func()
}

func TestLevelUpClassesSuite(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	suite.Run(t, new(LevelUpClassesSuite))
}

func (s *LevelUpClassesSuite) SetupTest() {
	s.ctx, s.cancel = context.WithTimeout(context.Background(), 5*time.Minute)
	s.release = sharedRedis.Lease()

	var err error
	s.server, err = harness.NewWithRedis(s.ctx, characterServerConfig(), sharedRedis.Addr)
	s.Require().NoError(err, "failed to create test server")
	s.Require().NoError(s.server.FlushRedis(s.ctx), "failed to flush redis")
}

func (s *LevelUpClassesSuite) TearDownTest() {
	if s.server != nil {
		s.server.Close()
	}
	if s.cancel != nil {
		s.cancel()
	}
	if s.release != nil {
		s.release()
	}
}

func (s *LevelUpClassesSuite) authCtx(playerID string) context.Context {
	return metadata.AppendToOutgoingContext(s.ctx, "authorization", "Dev "+playerID)
}

func (s *LevelUpClassesSuite) listExactlyOne(identity string) *dnd5ev1alpha1.Character {
	s.T().Helper()
	response, err := s.server.CharacterClient.ListCharacters(
		s.authCtx(identity), &dnd5ev1alpha1.ListCharactersRequest{PageSize: 100})
	require.NoError(s.T(), err)
	require.Len(s.T(), response.GetCharacters(), 1, "identity %s", identity)
	return response.GetCharacters()[0]
}

// blockedClasses are the classes the generic path CANNOT create, each with the
// defect that blocks it.
//
// EMPTY, and that is the finding. It held "ranger" until rpg-toolkit#1781's
// last commit: getClassSubmissions built the fighting-style submission with the
// FIGHTER's choice id, its own comment reading "Would need mapping for other
// classes", so a ranger's style was recorded under ranger-fighting-style while
// the submission claimed fighter-fighting-style. The validator never saw it
// answered, Draft.IsClassComplete was false forever, and a ranger could not be
// created by any client with any choices. The fix routes the draft's choices
// through choices.SubmissionsFrom, so each submission carries the requirement's
// own id.
//
// This map is the record and the police. The assertions below fail in BOTH
// directions: a class that starts working must be removed from here — which is
// exactly how the ranger entry left — and a class that stops working is not
// absorbed silently. Nothing in rpg-api may be added here as a workaround;
// entries name rules-engine defects, and working around one in the API would be
// the "game logic in the API" smell this repo refuses.
var blockedClasses = map[string]string{}

// TestEveryClassIsCreatedFromItsOwnCatalogEntry is the whole claim. Every class
// the catalog offers is created by answering the choices that class itself
// declares, finalized, and left holding the experience for level 2.
//
// A class the generic path cannot finalize is named, never skipped: that is a
// finding about the engine's content, and the run continues so one defect
// cannot hide eleven answers.
func (s *LevelUpClassesSuite) TestEveryClassIsCreatedFromItsOwnCatalogEntry() {
	out, err := sandboxseed.SeedLevelUpClasses(s.ctx, &sandboxseed.SeedLevelUpClassesInput{
		Client: s.server.CharacterClient,
		Store:  s.server.CharacterRepo,
	})
	s.Require().NotNil(out, "a partial run still reports what it seeded")

	seeded := map[string]bool{}
	for _, class := range out.Classes {
		seeded[class.Class] = true
	}

	if len(blockedClasses) == 0 {
		s.Require().NoError(err, "no class is blocked, so every class must seed")
	} else {
		s.Require().Error(err,
			"every class seeded, so nothing is blocked any more: DELETE the entries from "+
				"blockedClasses above. This assertion is how a fixed engine defect gets "+
				"noticed instead of being carried forever.")
		for class, why := range blockedClasses {
			s.Contains(err.Error(), "level-up-"+class,
				"blockedClasses says %s is blocked by %q, but the run did not fail on it. "+
					"If that defect is fixed, delete the entry; if a different class failed, "+
					"that is a NEW finding and belongs in its own entry.", class, why)
			s.False(seeded[class], "%s is blocked and must not report as seeded", class)
		}
		s.Contains(err.Error(), fmt.Sprintf("%d of 12", len(blockedClasses)),
			"exactly %d class(es) must fail. A different count means a class outside "+
				"blockedClasses broke, and it must not hide behind the known ones.",
			len(blockedClasses))
	}

	s.Len(out.Classes, 12-len(blockedClasses),
		"every class that is not blocked must seed")

	for _, class := range out.Classes {
		s.Run(class.Class, func() {
			s.Require().NotEmpty(class.CharacterID)
			s.Equal("level-up-"+class.Class, class.Identity)
			s.NotEmpty(class.ChoiceIDs, "%s answered no choices at all", class.Class)

			character := s.listExactlyOne(class.Identity)
			s.Equal(int32(1), character.GetLevel(), "seeded at level 1, holding the experience for 2")
			s.Equal(int32(300), character.GetExperiencePoints())
			s.Equal(int32(2), character.GetEntitledLevel())
			s.Equal(int32(900), character.GetNextLevelThreshold())
		})
	}
}

// classesWithNoOfferableLevelTwo are the classes whose level 2 the engine
// REFUSES to describe, with the reason.
//
// This is not a bug and not a gap in this service. Druid and wizard both take
// their subclass at level 2, and no druid or wizard subclass brings anything
// yet, so the rulebook offers that subclass choice with no options. The SDK
// leaves an option-less subclass requirement untranslated and refuses the
// whole level rather than handing back a form with a hole in it, which is the
// honest answer: a choice with nothing to pick would be a screen that cannot
// be completed.
//
// Same both-directions property as blockedClasses: when a druid or wizard
// subclass brings something, that class starts answering and the assertions
// below demand its entry be removed.
var classesWithNoOfferableLevelTwo = map[string]string{
	"druid":  "takes its Circle at level 2; no druid subclass brings anything yet, so the choice has no options",
	"wizard": "takes its Tradition at level 2; no wizard subclass brings anything yet, so the choice has no options",
	// A different reason from the other two, and worth stating precisely
	// rather than as "no spells". Verified against the pinned rulebook:
	// GetClassRequirementsGainedAtLevel(Ranger, 2).Spellbook asks for a COUNT
	// OF 2 and carries ZERO options, because no ranger spell is castable in
	// this build. Bard's row offers 5 for 1 and sorcerer's 15 for 1, so this
	// is ranger content, not a spell-choice bug.
	//
	// A choice that cannot satisfy its own count is unanswerable, and the
	// engine now refuses the level rather than offering it (design R4.4f).
	// That is the right end of the seam: before the rule, this reached the
	// screen as a form demanding two picks from an empty list, which no
	// client could submit and no error explained.
	"ranger": "level 2 asks for 2 spells and offers 0; no castable ranger spells in this build",
}

// TestEveryClassCanBeAskedForItsNextLevel walks the read half for all twelve:
// the level-up screen has to be able to describe level 2 for every class, not
// only the two the wave was designed around. A class whose level 2 asks nothing
// and grants nothing still answers, with its hit die.
func (s *LevelUpClassesSuite) TestEveryClassCanBeAskedForItsNextLevel() {
	// The error is deliberately not asserted here: which classes fail to be
	// CREATED is the other test's claim, and this one is about whether the
	// ones that exist can be asked what their next level brings.
	out, _ := sandboxseed.SeedLevelUpClasses(s.ctx, &sandboxseed.SeedLevelUpClassesInput{
		Client: s.server.CharacterClient,
		Store:  s.server.CharacterRepo,
	})
	s.Require().NotNil(out)
	s.Require().NotEmpty(out.Classes)

	// Every refused class must actually be VISITED below. The loop walks what
	// seeded, and this test deliberately drops the seed error -- which class
	// creates is the sibling test's claim. Without this, a refused class that
	// failed to seed would simply never be checked, and its entry in the map
	// would sit unexercised while the suite stayed green. NotEmpty above is
	// far too weak on its own: one seeded class satisfies it.
	visited := map[string]bool{}

	for _, seeded := range out.Classes {
		s.Run(seeded.Class, func() {
			character := s.listExactlyOne(seeded.Identity)
			next, nextErr := s.server.CharacterClient.GetNextLevel(
				s.authCtx(seeded.Identity),
				&dnd5ev1alpha1.GetNextLevelRequest{CharacterId: character.GetId()},
			)
			visited[seeded.Class] = true
			if why, blocked := classesWithNoOfferableLevelTwo[seeded.Class]; blocked {
				require.Error(s.T(), nextErr,
					"%s answered, so its level 2 IS offerable now (%s): remove it from "+
						"classesWithNoOfferableLevelTwo", seeded.Class, why)
				s.Equal(codes.FailedPrecondition, status.Code(nextErr),
					"a level this build cannot describe is the character's situation, "+
						"not a malformed request")
				s.T().Logf("%s level 2: refused, %s", seeded.Class, why)
				return
			}

			require.NoError(s.T(), nextErr, "%s cannot be asked what level 2 brings", seeded.Class)
			s.Equal(int32(2), next.GetLevel(), "the level being taken, not the one held")
			s.Positive(next.GetHitDie(), "a class with no hit die cannot roll for hit points")

			// Report shape, not a pass/fail: what each class's level 2
			// actually asks and grants is the per-class answer the walk wants.
			ids := make([]string, 0, len(next.GetChoices()))
			for _, choice := range next.GetChoices() {
				ids = append(ids, choice.GetId())
			}
			features := make([]string, 0, len(next.GetFeatures()))
			for _, feature := range next.GetFeatures() {
				features = append(features, feature.GetName())
			}
			s.T().Logf("%s level 2: choices=%v features=%v hit_die=d%d",
				seeded.Class, ids, features, next.GetHitDie())
		})
	}

	for class, why := range classesWithNoOfferableLevelTwo {
		s.True(visited[class],
			"%s is in classesWithNoOfferableLevelTwo (%s) but never seeded, so its "+
				"refusal went unchecked. A claim nothing exercises is worse than no "+
				"claim: fix the seeding or remove the entry.", class, why)
	}
}

// fighterArchetypeAnswer is one answer to the fighter's level 3 Martial
// Archetype choice, as a client sends it.
func fighterArchetypeAnswer(subclass dnd5ev1alpha1.Subclass) *dnd5ev1alpha1.ChoiceData {
	return &dnd5ev1alpha1.ChoiceData{
		Category: dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_SUBCLASS,
		ChoiceId: "fighter-archetype",
		Selection: &dnd5ev1alpha1.ChoiceData_Subclass{Subclass: &dnd5ev1alpha1.SubclassSelection{
			Subclass: subclass,
		}},
	}
}

// TestAFighterTakesTheChampionAtLevelThree drives the seeded fighter from 1 to
// 3 through the real CharacterService, session SDK and rulebook: the handler
// tests fake the SDK, so this is the one test where the offer and the answer
// are the rulebook's own.
//
// Level 2 is taken through LevelUp; the experience for 3 (900) is written to
// the store the way the seeder writes experience, because no RPC grants any.
// At 900 the next level offers the archetype choice with Champion as its one
// option; two answers to that choice are refused before the session sees them
// (the sheet stays at 2); Champion is taken, and the response and a later read
// both carry the subclass, with Improved Critical among the active conditions.
func (s *LevelUpClassesSuite) TestAFighterTakesTheChampionAtLevelThree() {
	out, _ := sandboxseed.SeedLevelUpClasses(s.ctx, &sandboxseed.SeedLevelUpClassesInput{
		Client: s.server.CharacterClient,
		Store:  s.server.CharacterRepo,
	})
	s.Require().NotNil(out)

	identity := ""
	for _, seeded := range out.Classes {
		if seeded.Class == "fighter" {
			identity = seeded.Identity
		}
	}
	s.Require().NotEmpty(identity, "a fighter was seeded")
	authCtx := s.authCtx(identity)

	character := s.listExactlyOne(identity)
	id := character.GetId()
	s.Equal(dnd5ev1alpha1.Subclass_SUBCLASS_UNSPECIFIED, character.GetSubclass(),
		"a level 1 fighter has no subclass yet")

	toTwo, err := s.server.CharacterClient.LevelUp(authCtx, &dnd5ev1alpha1.LevelUpRequest{
		CharacterId:    id,
		HitPointMethod: dnd5ev1alpha1.HitPointMethod_HIT_POINT_METHOD_AVERAGE,
	})
	s.Require().NoError(err, "level 2")
	s.Require().Equal(int32(2), toTwo.GetCharacter().GetLevel())

	stored, err := s.server.CharacterRepo.Get(s.ctx, characterrepo.GetInput{ID: id})
	s.Require().NoError(err)
	stored.Character.Data.Experience = 900
	_, err = s.server.CharacterRepo.Update(s.ctx, characterrepo.UpdateInput{Character: stored.Character})
	s.Require().NoError(err)

	next, err := s.server.CharacterClient.GetNextLevel(authCtx, &dnd5ev1alpha1.GetNextLevelRequest{CharacterId: id})
	s.Require().NoError(err, "a level 2 fighter at 900 experience can be asked for level 3")
	s.Equal(int32(3), next.GetLevel())
	s.Require().Len(next.GetChoices(), 1)
	choice := next.GetChoices()[0]
	s.Equal("fighter-archetype", choice.GetId())
	s.Equal(dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_SUBCLASS, choice.GetChoiceType())
	s.Equal([]dnd5ev1alpha1.Subclass{dnd5ev1alpha1.Subclass_SUBCLASS_CHAMPION},
		choice.GetSubclassOptions().GetAvailable(),
		"the rulebook's one offerable archetype, as the wire's enum")
	s.Nil(choice.GetSpellOptions())

	_, dupErr := s.server.CharacterClient.LevelUp(authCtx, &dnd5ev1alpha1.LevelUpRequest{
		CharacterId:    id,
		HitPointMethod: dnd5ev1alpha1.HitPointMethod_HIT_POINT_METHOD_AVERAGE,
		Choices: []*dnd5ev1alpha1.ChoiceData{
			fighterArchetypeAnswer(dnd5ev1alpha1.Subclass_SUBCLASS_CHAMPION),
			fighterArchetypeAnswer(dnd5ev1alpha1.Subclass_SUBCLASS_BATTLE_MASTER),
		},
	})
	s.Require().Error(dupErr, "two answers to one choice are refused")
	s.Equal(codes.InvalidArgument, status.Code(dupErr))
	s.Contains(status.Convert(dupErr).Message(), "fighter-archetype")
	s.Equal(int32(2), s.listExactlyOne(identity).GetLevel(),
		"the refused level never reached the session: the sheet is still level 2")

	up, err := s.server.CharacterClient.LevelUp(authCtx, &dnd5ev1alpha1.LevelUpRequest{
		CharacterId:    id,
		HitPointMethod: dnd5ev1alpha1.HitPointMethod_HIT_POINT_METHOD_AVERAGE,
		Choices: []*dnd5ev1alpha1.ChoiceData{
			fighterArchetypeAnswer(dnd5ev1alpha1.Subclass_SUBCLASS_CHAMPION),
		},
	})
	s.Require().NoError(err, "level 3 as Champion")
	s.Equal(int32(3), up.GetCharacter().GetLevel())
	s.Equal(dnd5ev1alpha1.Subclass_SUBCLASS_CHAMPION, up.GetCharacter().GetSubclass())
	conditionIDs := make([]dnd5ev1alpha1.ConditionId, 0, len(up.GetCharacter().GetActiveConditions()))
	for _, condition := range up.GetCharacter().GetActiveConditions() {
		conditionIDs = append(conditionIDs, condition.GetId())
	}
	s.Contains(conditionIDs, dnd5ev1alpha1.ConditionId_CONDITION_ID_IMPROVED_CRITICAL,
		"the Champion's Improved Critical rides along on the response")

	again, err := s.server.CharacterClient.GetCharacter(authCtx, &dnd5ev1alpha1.GetCharacterRequest{CharacterId: id})
	s.Require().NoError(err)
	s.Equal(int32(3), again.GetCharacter().GetLevel())
	s.Equal(dnd5ev1alpha1.Subclass_SUBCLASS_CHAMPION, again.GetCharacter().GetSubclass(),
		"the stored sheet reads back as a Champion")
}

// TestAPaladinTakesAFightingStyleAtLevelTwo drives the seeded paladin from 1
// to 2 through the real CharacterService, session SDK and rulebook: its next
// level asks for a fighting style, Defense is taken, and the stored sheet
// reads back at level 2 holding it. Which styles are offered is the
// rulebook's answer, so the test asks only that Defense is among them.
func (s *LevelUpClassesSuite) TestAPaladinTakesAFightingStyleAtLevelTwo() {
	out, _ := sandboxseed.SeedLevelUpClasses(s.ctx, &sandboxseed.SeedLevelUpClassesInput{
		Client: s.server.CharacterClient,
		Store:  s.server.CharacterRepo,
	})
	s.Require().NotNil(out)

	identity := ""
	for _, seeded := range out.Classes {
		if seeded.Class == "paladin" {
			identity = seeded.Identity
		}
	}
	s.Require().NotEmpty(identity, "a paladin was seeded")
	authCtx := s.authCtx(identity)
	id := s.listExactlyOne(identity).GetId()

	next, err := s.server.CharacterClient.GetNextLevel(authCtx, &dnd5ev1alpha1.GetNextLevelRequest{CharacterId: id})
	s.Require().NoError(err, "a level 1 paladin at 300 experience can be asked for level 2")
	s.Equal(int32(2), next.GetLevel())
	var styleChoice *dnd5ev1alpha1.Choice
	for _, choice := range next.GetChoices() {
		if choice.GetChoiceType() == dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_FIGHTING_STYLE {
			styleChoice = choice
		}
	}
	s.Require().NotNil(styleChoice, "level 2 asks the paladin for a fighting style")
	s.Equal(int32(1), styleChoice.GetChooseCount())
	s.Contains(styleChoice.GetFightingStyleOptions().GetAvailable(), dnd5ev1alpha1.FightingStyle_FIGHTING_STYLE_DEFENSE)

	up, err := s.server.CharacterClient.LevelUp(authCtx, &dnd5ev1alpha1.LevelUpRequest{
		CharacterId:    id,
		HitPointMethod: dnd5ev1alpha1.HitPointMethod_HIT_POINT_METHOD_AVERAGE,
		Choices: []*dnd5ev1alpha1.ChoiceData{{
			Category: dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_FIGHTING_STYLE,
			ChoiceId: styleChoice.GetId(),
			Selection: &dnd5ev1alpha1.ChoiceData_FightingStyle{FightingStyle: &dnd5ev1alpha1.FightingStyleSelection{
				Style: dnd5ev1alpha1.FightingStyle_FIGHTING_STYLE_DEFENSE,
			}},
		}},
	})
	s.Require().NoError(err, "level 2 with Defense")
	s.Equal(int32(2), up.GetCharacter().GetLevel())

	again, err := s.server.CharacterClient.GetCharacter(authCtx, &dnd5ev1alpha1.GetCharacterRequest{CharacterId: id})
	s.Require().NoError(err)
	s.Equal(int32(2), again.GetCharacter().GetLevel())
	s.Contains(again.GetCharacter().GetFightingStyles(), dnd5ev1alpha1.FightingStyle_FIGHTING_STYLE_DEFENSE,
		"the stored sheet reads back holding Defense")
}
