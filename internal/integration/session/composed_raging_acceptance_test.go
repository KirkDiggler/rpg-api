package session_test

import (
	"testing"

	"github.com/stretchr/testify/suite"

	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/refs"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/resources"
	tkstatus "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/status"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
)

type ComposedRagingAcceptanceSuite struct{ suite.Suite }

func TestComposedRagingAcceptanceSuite(t *testing.T) {
	suite.Run(t, new(ComposedRagingAcceptanceSuite))
}

func (s *ComposedRagingAcceptanceSuite) TestNativeActivationFirstBoundaryAndInformationReload() {
	h, ctx := inAFightWith(s.T(), ragingBarbarian("alice", "player-alice"))
	rageRef := statusRef(refs.Statuses.Raging().ID)
	offer := activationsFor(ctx, s.T(), h, "alice")[refs.Features.Rage().String()]
	s.Require().NotNil(offer)
	_, err := h.handler.Activate(ctx, &sessionpb.ActivateRequest{
		Session: "acceptance-run", Member: "alice", DeclarationId: offer.GetId(),
	})
	s.Require().NoError(err)
	readStored := func() tkstatus.Data {
		sheet := storedSheetOf(s.T(), h.charRepo, "alice")
		s.Equal(1, sheet.Resources[resources.RageCharges].Current, "reload does not refill or spend again")
		for _, held := range sheet.Statuses {
			if held.ID != refs.Statuses.Raging().ID {
				continue
			}
			s.Contains(held.With, "damage_bonus", "the giving's damage bonus is saved with the status")
			return held
		}
		s.T().Fatal("Raging was not persisted")
		return tkstatus.Data{}
	}
	fresh := readStored()

	// The real handler reloads the sheet and carries each domain's answer.
	panel, err := h.handler.Afford(ctx, &sessionpb.AffordRequest{Session: "acceptance-run", Member: "alice"})
	s.Require().NoError(err)
	var attack *sessionpb.Declaration
	for _, declaration := range panel.GetDeclarations() {
		if declaration.GetVerb() == sessionpb.Verb_VERB_ATTACK {
			attack = declaration
			break
		}
	}
	s.Require().NotNil(attack)
	ids := map[string]bool{}
	applies := 0
	for _, row := range attack.GetEffects() {
		if row.GetRef() != rageRef {
			continue
		}
		s.False(ids[row.GetId()], "each output has its own identity")
		ids[row.GetId()] = true
		s.NotEmpty(row.GetDescription())
		s.Equal("alice", row.GetSourceId(), "native class provenance survives the SDK and wire projection")
		if row.GetState() == sessionpb.EffectState_EFFECT_STATE_APPLIES {
			applies++
			s.Equal("+2 to the damage it deals", row.GetBenefit(), "the rulebook's words: what it does and to what")
		}
	}
	s.Len(ids, 3, "damage, resistance, and Strength checks and saves (one effect) remain distinct")
	s.Equal(1, applies, "only outgoing damage applies to a Strength melee attack")

	// The same rows in the statuses' own shape (Declaration.status_rows):
	// what it does and to what as two strings, where it came from, and the
	// effects this swing asks nothing of as NOT_BEARING.
	states := map[sessionpb.EffectState]int{}
	for _, row := range attack.GetStatusRows() {
		if row.GetRef() != rageRef {
			continue
		}
		s.True(ids[row.GetId()], "the same row ids as the deprecated effects")
		s.Equal("alice", row.GetHolder())
		s.Equal("alice", row.GetGiver())
		s.Equal(originRef, row.GetFromKind())
		s.Equal(refs.Features.Rage().String(), row.GetFromId())
		states[row.GetState()]++
		if row.GetState() == sessionpb.EffectState_EFFECT_STATE_APPLIES {
			s.Equal("+2", row.GetDoes())
			s.Equal("to the damage it deals", row.GetTo())
		}
	}
	s.Equal(map[sessionpb.EffectState]int{
		sessionpb.EffectState_EFFECT_STATE_APPLIES:     1,
		sessionpb.EffectState_EFFECT_STATE_NOT_BEARING: 2,
	}, states, "the advantage and the resistance are not asked by a swing")

	_, err = h.handler.EndTurn(ctx, &sessionpb.EndTurnRequest{
		Session: "acceptance-run", Member: "alice",
		DeclarationId: currentDeclarationID(ctx, s.T(), h.handler, "acceptance-run", "alice", sessionpb.Verb_VERB_END_TURN),
	})
	s.Require().NoError(err)
	after := readStored()
	s.Equal(fresh.Link, after.Link, "the same rage still holds after the first boundary")
	_, err = h.handler.Afford(ctx, &sessionpb.AffordRequest{Session: "acceptance-run", Member: "alice"})
	s.Require().NoError(err)
	s.Equal(after, readStored(), "an information read cannot renew grace or advance progress")
}
