package session_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/suite"

	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/refs"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/resources"
	sdk "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/session"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/spells"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
	storypb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha2"
	characterpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/v1alpha2/character"
	encounterv2pb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/v1alpha2/encounter"
	"github.com/KirkDiggler/rpg-api/internal/auth"
	characterhandler "github.com/KirkDiggler/rpg-api/internal/handlers/dnd5e/v2/character"
	characterrepo "github.com/KirkDiggler/rpg-api/internal/repositories/character"
)

type WardingFlareSuite struct{ suite.Suite }

// wardingFlareStatusID is the rulebook's status a Light cleric holds for
// Warding Flare (status/rulebook_cleric.go); the toolkit exports no constant
// for it.
const wardingFlareStatusID = "warding_flare"

// usesOnSheet reads a Light cleric's Warding Flare uses as the owner's sheet
// shows them on the wire: the resource row the sheet's warding_flare pool
// fills (CharacterData.resources, key resources.WardingFlare). The status row
// carries no count: the uses are the sheet's pool, which the offer's price
// names (status/rulebook_cleric.go clericCost).
func usesOnSheet(ctx context.Context, s *suite.Suite, sheetHandler *characterhandler.Handler, id string) int32 {
	view, err := sheetHandler.GetCharacterData(ctx, &characterpb.GetCharacterDataRequest{CharacterId: id})
	s.Require().NoError(err, "the owner reads the sheet")
	var flare *encounterv2pb.ConditionView
	for _, held := range view.GetCharacter().GetConditions() {
		if held.GetRef().GetId() == wardingFlareStatusID {
			flare = held
		}
	}
	s.Require().NotNil(flare, "the Light cleric's sheet shows Warding Flare")
	s.Empty(flare.GetHave(), "the status row states no count; one place holds it, the sheet's pool")
	for _, row := range view.GetCharacter().GetResources() {
		if row.GetKey() == string(resources.WardingFlare) {
			return row.GetCurrent()
		}
	}
	s.Fail("the Light cleric's sheet has a warding_flare resource row")
	return 0
}

func TestWardingFlareSuite(t *testing.T) { suite.Run(t, new(WardingFlareSuite)) }
func (s *WardingFlareSuite) TestNativeLightReactionOwnerSheetAndReplay() {
	for _, spend := range []bool{true, false} {
		s.Run(map[bool]string{true: "use", false: "decline"}[spend], func() {
			t := s.T()
			h, ctx, id := nativeClericCombatSceneAt(t, 8, 2, spells.FaerieFire)
			sheetHandler, err := characterhandler.New(&characterhandler.HandlerConfig{CharacterService: newAcceptanceCharacterService(t, h)})
			s.Require().NoError(err)
			// Warding Flare's one count is the sheet's warding_flare pool,
			// read off the owner's sheet on the wire (ResourceView).
			initial := usesOnSheet(ctx, &s.Suite, sheetHandler, id)
			s.Positive(initial)
			assertSheet := func(want int32) { s.Equal(want, usesOnSheet(ctx, &s.Suite, sheetHandler, id)) }
			assertSheet(initial)
			otherCtx := auth.WithPlayerID(context.Background(), "player-alice")
			_, err = sheetHandler.GetCharacterData(otherCtx, &characterpb.GetCharacterDataRequest{CharacterId: id})
			s.Error(err, "private resources stay owner-only")
			_, err = h.handler.EndTurn(ctx, &sessionpb.EndTurnRequest{Session: castSessionID, Member: id, DeclarationId: currentDeclarationID(ctx, t, h.handler, castSessionID, id, sessionpb.Verb_VERB_END_TURN)})
			s.Require().NoError(err)
			useGuidingBoltDice(t, h, 2)
			attacked, err := h.handler.Attack(otherCtx, &sessionpb.AttackRequest{Session: castSessionID, Attacker: "alice", Target: id, DeclarationId: currentDeclarationID(otherCtx, t, h.handler, castSessionID, "alice", sessionpb.Verb_VERB_ATTACK)})
			s.Require().NoError(err)
			s.True(attacked.GetPaused())
			s.Nil(attacked.GetCalculation())
			reopenClericHost(t, h, sdk.StaleTargetRefuse)
			useGuidingBoltDice(t, h, 2)
			row := reactRow(ctx, t, h, castSessionID, id)
			s.Require().NotNil(row)
			// The reaction names the status that offers it, and the feature it
			// came from as its origin.
			s.Equal(statusRef(wardingFlareStatusID), row.GetReaction().GetRef())
			s.Equal(originRef, row.GetReaction().GetOriginKind())
			s.Equal(refs.Features.WardingFlare().String(), row.GetReaction().GetOriginId())
			// A lone offer is taken or declined: options appear only when two
			// or more reactions stand together, so this row carries none and
			// the answer names none.
			s.Empty(row.GetOptions())
			in := &sessionpb.ReactRequest{Session: castSessionID, Member: id, DeclarationId: row.GetId(), Choice: sessionpb.ReactChoice_REACT_CHOICE_HOLD}
			if spend {
				in.Choice = sessionpb.ReactChoice_REACT_CHOICE_STRIKE
			}
			_, err = h.handler.React(otherCtx, in)
			s.Error(err, "another player cannot answer this reaction")
			live := watchCastActs(ctx, t, h, id, func() { _, e := h.handler.React(ctx, in); s.Require().NoError(e) })
			want := initial
			if spend {
				want--
			}
			assertSheet(want)
			stored, err := h.charRepo.Get(ctx, characterrepo.GetInput{ID: id})
			s.Require().NoError(err)
			s.Equal(2, stored.Character.Data.Resources[resources.SpellSlotLevel1].Current)
			swings := 0
			for _, act := range live {
				b := act.GetAttack()
				if b == nil {
					continue
				}
				s.Equal(storypb.AttackOutcome_ATTACK_OUTCOME_MISS, b.GetOutcome())
				s.Equal("alice", b.GetBy().GetId())
				s.Equal(id, b.GetTo().GetId())
				swings++
				var imposed []*storypb.RollInfluence
				for _, influence := range b.GetRoll().GetInfluences() {
					if influence.GetKind() == storypb.InfluenceKind_INFLUENCE_KIND_DISADVANTAGE {
						imposed = append(imposed, influence)
					}
				}
				if spend {
					s.Require().Len(imposed, 1)
					s.Equal(statusRef(wardingFlareStatusID), imposed[0].GetSourceRef())
					// Where the status came from: the Light domain's feature.
					s.Equal(originRef, imposed[0].GetOriginKind())
					s.Equal(refs.Features.WardingFlare().String(), imposed[0].GetOriginId())
				} else {
					s.Empty(imposed)
				}
			}
			s.Equal(1, swings)
			_, err = h.handler.React(ctx, in)
			s.Error(err)
			assertSheet(want)
			reopenClericHost(t, h, sdk.StaleTargetRefuse)
			requireLiveIsStory(ctx, t, h, castSessionID, id, live)
		})
	}
}

// TestAttackedLightClericPaysAReactionAndOneWardingFlareUse is the slice's
// acceptance (rpg-project#2010): a Light cleric made through the draft is
// attacked by a creature it can see and gets the reaction window; the wire's
// price is the turn's reaction and one use of the sheet's warding_flare pool,
// passed through as the rulebook states it; taking it stores the sheet with
// warding_flare one lower, and the character view the player reads shows
// that count. One place holds the count: the stored sheet's resource row.
func (s *WardingFlareSuite) TestAttackedLightClericPaysAReactionAndOneWardingFlareUse() {
	t := s.T()
	h, ctx, id := nativeClericCombatSceneAt(t, 8, 2, spells.FaerieFire)
	sheetHandler, err := characterhandler.New(&characterhandler.HandlerConfig{CharacterService: newAcceptanceCharacterService(t, h)})
	s.Require().NoError(err)
	storedUses := func() int {
		stored, e := h.charRepo.Get(ctx, characterrepo.GetInput{ID: id})
		s.Require().NoError(e)
		pool, ok := stored.Character.Data.Resources[resources.WardingFlare]
		s.Require().True(ok, "the drafted Light cleric's stored sheet holds the warding_flare pool")
		return pool.Current
	}
	before := storedUses()
	s.Positive(before)
	s.Equal(int32(before), usesOnSheet(ctx, &s.Suite, sheetHandler, id), "the view shows the stored pool")

	otherCtx := auth.WithPlayerID(context.Background(), "player-alice")
	_, err = h.handler.EndTurn(ctx, &sessionpb.EndTurnRequest{Session: castSessionID, Member: id, DeclarationId: currentDeclarationID(ctx, t, h.handler, castSessionID, id, sessionpb.Verb_VERB_END_TURN)})
	s.Require().NoError(err)
	useGuidingBoltDice(t, h, 2)
	attacked, err := h.handler.Attack(otherCtx, &sessionpb.AttackRequest{Session: castSessionID, Attacker: "alice", Target: id, DeclarationId: currentDeclarationID(otherCtx, t, h.handler, castSessionID, "alice", sessionpb.Verb_VERB_ATTACK)})
	s.Require().NoError(err)
	s.Require().True(attacked.GetPaused(), "the swing waits on the cleric's window")

	row := reactRow(ctx, t, h, castSessionID, id)
	s.Require().NotNil(row, "the Light cleric is offered Warding Flare")
	s.Equal(statusRef(wardingFlareStatusID), row.GetReaction().GetRef())
	s.Equal([]*sessionpb.CostComponent{
		{Currency: sessionpb.Currency_CURRENCY_REACTION, Needed: 1},
		{Currency: sessionpb.Currency_CURRENCY_CHARGES, Needed: 1, Label: "Warding Flare"},
	}, row.GetCost(), "the price line reads a reaction and one Warding Flare use")

	_, err = h.handler.React(ctx, &sessionpb.ReactRequest{Session: castSessionID, Member: id, DeclarationId: row.GetId(), Choice: sessionpb.ReactChoice_REACT_CHOICE_STRIKE})
	s.Require().NoError(err)
	s.Equal(before-1, storedUses(), "taking it stores the sheet with warding_flare one lower")
	s.Equal(int32(before-1), usesOnSheet(ctx, &s.Suite, sheetHandler, id), "the view the player reads shows that count")
}
