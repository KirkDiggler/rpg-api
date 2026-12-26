package session_test

import (
	"context"
	"testing"

	"github.com/KirkDiggler/rpg-api/internal/auth"
	sessionorch "github.com/KirkDiggler/rpg-api/internal/orchestrators/session"

	"github.com/stretchr/testify/suite"
	"google.golang.org/protobuf/proto"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
	storypb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha2"
	characterrepo "github.com/KirkDiggler/rpg-api/internal/repositories/character"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/refs"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/resources"
	sdk "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/session"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/spells"
)

type FaerieFireSuite struct{ suite.Suite }

func TestFaerieFireSuite(t *testing.T) { suite.Run(t, new(FaerieFireSuite)) }

func (s *FaerieFireSuite) TestNativeLightGrantPaidAreaSaveAndReplay() {
	for _, tc := range []struct {
		name    string
		roll    int
		applied int
	}{{"failed-save", 1, 1}, {"successful-save", 20, 0}} {
		s.Run(tc.name, func() {
			t := s.T()
			h, ctx, id := nativeClericCombatSceneAt(t, 8, 2, spells.FaerieFire)
			useGuidingBoltDice(t, h, tc.roll)
			row := castRowFor(ctx, t, h, id, spells.FaerieFire)
			s.Require().True(row.GetAvailable(), row.GetWhy())
			s.Equal(sessionpb.TargetKind_TARGET_KIND_CELL, row.GetTargetKind())
			s.Equal(sessionpb.FootprintShape_FOOTPRINT_SHAPE_BOX, row.GetFootprint().GetShape())
			s.Equal(sessionpb.FootprintOrigin_FOOTPRINT_ORIGIN_POINT, row.GetFootprint().GetOrigin())
			s.Equal(int32(20), row.GetFootprint().GetSizeFeet())
			aim := &sessionpb.Position{X: 8, Y: 2}
			preview, err := h.handler.Afford(ctx, &sessionpb.AffordRequest{Session: castSessionID, Member: id, CastAim: &sessionpb.CastAim{Declaration: row.GetId(), Cell: aim}})
			s.Require().NoError(err)
			s.Require().NotNil(preview.GetCastAim())
			s.True(preview.GetCastAim().GetAvailable())
			s.Equal([]string{"skel-1"}, preview.GetCastAim().GetAffectedMembers())
			s.True(proto.Equal(aim, preview.GetCastAim().GetAim().GetCell()))
			untouched, err := h.charRepo.Get(ctx, characterrepo.GetInput{ID: id})
			s.Require().NoError(err)
			s.Equal(2, untouched.Character.Data.Resources[resources.SpellSlotLevel1].Current)
			live := watchCastActs(ctx, t, h, id, func() {
				_, castErr := h.handler.Cast(ctx, &sessionpb.CastRequest{Session: castSessionID, Member: id, DeclarationId: row.GetId(), Cell: aim})
				s.Require().NoError(castErr)
			})
			stored, err := h.charRepo.Get(ctx, characterrepo.GetInput{ID: id})
			s.Require().NoError(err)
			s.Zero(stored.Character.Data.ActionEconomy.ActionsRemaining)
			s.Equal(1, stored.Character.Data.Resources[resources.SpellSlotLevel1].Current)
			saves, applied := 0, 0
			for _, act := range live {
				for _, result := range act.GetCast().GetResults() {
					if result.GetSave() != nil {
						saves++
						s.Equal(tc.roll == 20, result.GetOutcome() == storypb.CastOutcome_CAST_OUTCOME_SAVED)
					}
				}
				for _, result := range act.GetActivate().GetResults() {
					s.NotEqual("damage-applied", result.GetKind(), "Faerie Fire deals no damage")
					if result.GetKind() == "condition-applied" && result.GetRef() == statusRef(refs.Conditions.FaerieFire().ID) {
						applied++
						s.Equal("skel-1", result.GetTarget().GetId())
						s.Equal(id, result.GetSourceId())
					}
				}
				s.Nil(act.GetAttack(), "a save spell rolls no attack")
			}
			s.Equal(1, saves)
			s.Equal(tc.applied, applied)
			reopenClericHost(t, h, sdk.StaleTargetRefuse)
			requireLiveIsStory(ctx, t, h, castSessionID, id, live)
		})
	}
}

func (s *FaerieFireSuite) TestReloadedConditionBenefitsRepeatedAttacksAndExpiresWithConcentration() {
	t := s.T()
	h, ctx, id := nativeClericCombatSceneAt(t, 2, 1, spells.FaerieFire)
	useGuidingBoltDice(t, h, 1)
	row := castRowFor(ctx, t, h, id, spells.FaerieFire)
	_, err := h.handler.Cast(ctx, &sessionpb.CastRequest{Session: castSessionID, Member: id, DeclarationId: row.GetId(), Cell: &sessionpb.Position{X: 2, Y: 1}})
	s.Require().NoError(err)
	held := func() bool {
		stored, err := sessionorch.NewSessionRepository(h.redis, 0).GetSession(ctx, castSessionID)
		s.Require().NoError(err)
		for _, npc := range stored.NPCs {
			if npc.ID != "skel-1" {
				continue
			}
			for _, held := range npc.Statuses {
				if held.ID == refs.Conditions.FaerieFire().ID {
					return true
				}
			}
		}
		return false
	}
	s.True(held())
	reopenClericHost(t, h, sdk.StaleTargetRefuse)
	useGuidingBoltDice(t, h, 1)
	allyCtx := auth.WithPlayerID(context.Background(), "player-alice")
	end := func(ctx context.Context, member string) {
		_, err := h.handler.EndTurn(ctx, &sessionpb.EndTurnRequest{Session: castSessionID, Member: member, DeclarationId: currentDeclarationID(ctx, t, h.handler, castSessionID, member, sessionpb.Verb_VERB_END_TURN)})
		s.Require().NoError(err)
	}
	// The cast lasts ten rounds of the caster's clock (status spell_lasting,
	// counted in rounds since the statuses flip; the old linked condition
	// counted ten of the caster's turn ends after the casting turn's, one
	// turn longer). The cast was in round one, so the caster's turn end in
	// round ten is the last.
	for round := 0; round < 9; round++ {
		end(ctx, id)
		s.True(held(), "condition remains for its full duration (round %d)", round)
		if round < 2 {
			attacked, err := h.handler.Attack(allyCtx, &sessionpb.AttackRequest{Session: castSessionID, Attacker: "alice", Target: "skel-1", DeclarationId: currentDeclarationID(allyCtx, t, h.handler, castSessionID, "alice", sessionpb.Verb_VERB_ATTACK)})
			s.Require().NoError(err)
			s.Require().NotEmpty(attacked.GetCalculation().GetComponents())
			granted := attacked.GetCalculation().GetComponents()[0].GetDice().GetKeep().GetGranted()
			s.Require().NotEmpty(granted)
			s.Equal(statusRef(refs.Conditions.FaerieFire().ID), granted[0].GetRef())
			s.True(held(), "attacks never consume the condition")
		}
		end(allyCtx, "alice")
	}
	end(ctx, id)
	s.False(held(), "concentration expiry removes the persisted child")
}
