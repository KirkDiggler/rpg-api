package session_test

import (
	"strconv"
	"testing"

	"github.com/stretchr/testify/suite"

	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/refs"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/resources"
	sdk "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/session"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/spells"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
	storypb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha2"
	characterrepo "github.com/KirkDiggler/rpg-api/internal/repositories/character"
)

type DivineFavorSuite struct{ suite.Suite }

func TestDivineFavorSuite(t *testing.T) { suite.Run(t, new(DivineFavorSuite)) }

func (s *DivineFavorSuite) TestNativeWarGrantPaymentReloadDamageAndReplay() {
	for _, roll := range []int{1, 18, 20} {
		s.Run(strconv.Itoa(roll), func() {
			t := s.T()
			h, ctx, id := nativeClericCombatSceneAt(t, 2, 1, spells.DivineFavor)
			row := castRowFor(ctx, t, h, id, spells.DivineFavor)
			s.Require().True(row.GetAvailable(), row.GetWhy())
			live := watchCastActs(ctx, t, h, id, func() {
				_, err := h.handler.Cast(ctx, &sessionpb.CastRequest{Session: castSessionID, Member: id, DeclarationId: row.GetId()})
				s.Require().NoError(err)
			})
			stored, err := h.charRepo.Get(ctx, characterrepo.GetInput{ID: id})
			s.Require().NoError(err)
			s.Equal(1, stored.Character.Data.ActionEconomy.ActionsRemaining)
			s.Zero(stored.Character.Data.ActionEconomy.BonusActionsRemaining)
			s.Equal(1, stored.Character.Data.Resources[resources.SpellSlotLevel1].Current)
			applied := 0
			for _, act := range live {
				for _, result := range act.GetActivate().GetResults() {
					if result.GetKind() == statusGivenKind {
						applied++
						s.Equal(id, result.GetTarget().GetId())
						s.Equal(id, result.GetSourceId())
					}
				}
				s.Nil(act.GetAttack())
				for _, result := range act.GetCast().GetResults() {
					s.Nil(result.GetSave(), "Divine Favor asks no save")
				}
			}
			s.Equal(1, applied)
			reopenClericHost(t, h, sdk.StaleTargetRefuse)
			requireLiveIsStory(ctx, t, h, castSessionID, id, live)
			useGuidingBoltDice(t, h, roll)
			attacked, err := h.handler.Attack(ctx, &sessionpb.AttackRequest{Session: castSessionID, Attacker: id, Target: "skel-1", DeclarationId: currentDeclarationID(ctx, t, h.handler, castSessionID, id, sessionpb.Verb_VERB_ATTACK)})
			s.Require().NoError(err)
			s.Equal(roll != 1, attacked.GetHit())
			if roll == 1 {
				s.Zero(attacked.GetDamage())
			} else {
				s.Positive(attacked.GetDamage())
				// The Divine Favor part is the one radiant source in this scene, and
				// it names the spell, on the component and on its dice
				// (rpg-project#643 A, C).
				var extra *storypb.DamageComponent
				for _, act := range storyOf(ctx, t, h.story, castSessionID, id) {
					if act.GetAttack().GetOutcome() != storypb.AttackOutcome_ATTACK_OUTCOME_HIT {
						continue
					}
					for _, component := range act.GetAttack().GetDamageComponents() {
						if component.GetDamageType() == storypb.DamageType_DAMAGE_TYPE_RADIANT {
							s.Nil(extra, "one Divine Favor part per strike")
							extra = component
						}
					}
				}
				s.Require().NotNil(extra, "weapon strike must expose the Divine Favor component in persisted Story")
				// The part names the status it stands on; the spell is the
				// status's origin, read through the session's types until the
				// wire carries it.
				favor := statusRef(refs.Statuses.DivineFavor().ID)
				s.Equal(statusSourceKind, extra.GetSource())
				s.Equal(favor, extra.GetSourceRef())
				s.Require().Len(extra.GetRoll().GetTerms(), 1)
				s.Equal(favor, extra.GetRoll().GetTerms()[0].GetSourceRef())
				var origin *sdk.RollSource
				for _, a := range sdkAttackActs(ctx, t, h, castSessionID, id) {
					for i := range a.DamageComponents {
						if a.DamageComponents[i].Roll.Source.Ref == favor {
							origin = &a.DamageComponents[i].Roll.Source
						}
					}
				}
				s.Require().NotNil(origin, "the Divine Favor part reaches the session's act")
				s.Equal(originRef, origin.OriginKind)
				s.Equal(refs.Spells.DivineFavor().String(), origin.OriginID, "it came from the Divine Favor spell")
				s.Equal("Divine Favor", extra.GetRoll().GetTerms()[0].GetSourceName())
				count := 1
				if roll == 20 {
					count = 2
				}
				s.Len(extra.GetRoll().GetDice(), count)
			}
		})
	}
}

func (s *DivineFavorSuite) TestReplacementRemovesFavorAndLeveledActionIsBlocked() {
	t := s.T()
	h, ctx, id := nativeClericCombatScene(t, spells.DivineFavor)
	stale := castRowFor(ctx, t, h, id, spells.Bane)
	row := castRowFor(ctx, t, h, id, spells.DivineFavor)
	_, err := h.handler.Cast(ctx, &sessionpb.CastRequest{Session: castSessionID, Member: id, DeclarationId: row.GetId()})
	s.Require().NoError(err)
	reopenClericHost(t, h, sdk.StaleTargetRefuse)
	blocked := castRowFor(ctx, t, h, id, spells.Bane)
	s.False(blocked.GetAvailable())
	before, err := h.charRepo.Get(ctx, characterrepo.GetInput{ID: id})
	s.Require().NoError(err)
	_, err = h.handler.Cast(ctx, &sessionpb.CastRequest{Session: castSessionID, Member: id, DeclarationId: stale.GetId(), Targets: []string{"skel-1"}})
	s.Require().Error(err)
	after, err := h.charRepo.Get(ctx, characterrepo.GetInput{ID: id})
	s.Require().NoError(err)
	s.Equal(before.Character.Data, after.Character.Data)
	guidance := castRowFor(ctx, t, h, id, spells.Guidance)
	s.Require().True(guidance.GetAvailable(), guidance.GetWhy())
	_, err = h.handler.Cast(ctx, &sessionpb.CastRequest{Session: castSessionID, Member: id, DeclarationId: guidance.GetId(), Targets: []string{id}})
	s.Require().NoError(err)
	after, err = h.charRepo.Get(ctx, characterrepo.GetInput{ID: id})
	s.Require().NoError(err)
	for _, held := range after.Character.Data.Statuses {
		s.NotEqual(refs.Statuses.DivineFavor().ID, held.ID)
	}
}
