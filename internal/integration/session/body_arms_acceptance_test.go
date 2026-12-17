package session_test

import (
	"bytes"
	"context"
	"os"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/suite"
	"google.golang.org/protobuf/proto"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
	storypb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha2"
	"github.com/KirkDiggler/rpg-api/internal/auth"
	"github.com/KirkDiggler/rpg-api/internal/entities"
	characterrepo "github.com/KirkDiggler/rpg-api/internal/repositories/character"
	"github.com/KirkDiggler/rpg-api/internal/sessionworld"
	tkcharacter "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/character"
	sdk "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/session"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/shared"
)

const (
	bodyArmsSite   = "body-arms"
	bodyArmsRun    = "body-arms-run"
	bodyArmsTarget = "sparring-body"
	bodyLooter     = "alice"
	bodyWitness    = "bob"
)

type bodyArmsSuite struct {
	suite.Suite
}

func TestAcceptanceBodyArmsSuite(t *testing.T) { suite.Run(t, new(bodyArmsSuite)) }

func (s *bodyArmsSuite) launchBody(plain bool) (*acceptanceHarness, *atomic.Bool) {
	s.T().Helper()
	raw, err := os.ReadFile("testdata/body-arms.yaml")
	s.Require().NoError(err)
	if plain {
		// Seat a stock goblin on the same cells without the template.
		template := []byte("ref: dnd5e:monsters:sparring-lieutenant")
		s.Require().Contains(string(raw), string(template))
		raw = bytes.Replace(raw, template, []byte("ref: dnd5e:monsters:goblin"), 1)
	}
	dungeon, err := sessionworld.Compile(raw)
	s.Require().NoError(err)

	high := &atomic.Bool{}
	h := newAcceptanceHarnessWithDice(s.T(), switchableDice{high: high})
	for _, member := range []string{bodyLooter, bodyWitness} {
		_, err = h.charRepo.Create(auth.WithPlayerID(context.Background(), playerOf(member)), characterrepo.CreateInput{
			Character: &entities.Character{Data: armedFighter(member, playerOf(member))},
		})
		s.Require().NoError(err)
	}
	_, err = h.manager.Manager.Launch(context.Background(), &sdk.LaunchInput{
		Session: bodyArmsRun, Dungeon: dungeon.Spec, DungeonKey: bodyArmsSite,
		Party: []string{bodyLooter, bodyWitness},
	})
	s.Require().NoError(err)
	return h, high
}

func (s *bodyArmsSuite) downBody(h *acceptanceHarness, high *atomic.Bool) {
	s.T().Helper()
	ctx := auth.WithPlayerID(context.Background(), playerOf(bodyLooter))
	turn, err := h.handler.Turn(ctx, &sessionpb.TurnRequest{Session: bodyArmsRun, Member: bodyLooter})
	s.Require().NoError(err)
	s.Require().Equal(bodyLooter, turn.GetActive())
	high.Store(true)
	_, err = h.handler.Attack(ctx, &sessionpb.AttackRequest{
		Session: bodyArmsRun, Attacker: bodyLooter, Target: bodyArmsTarget,
		DeclarationId: attackRow(ctx, s.T(), h, bodyArmsRun, bodyLooter).GetId(),
	})
	s.Require().NoError(err)
	high.Store(false)
}

func (s *bodyArmsSuite) lootBody(plain bool) (before, after []tkcharacter.InventoryItemData) {
	s.T().Helper()
	h, high := s.launchBody(plain)
	s.downBody(h, high)
	ctx := auth.WithPlayerID(context.Background(), playerOf(bodyLooter))
	before = storedSheetOf(s.T(), h.charRepo, bodyLooter).Inventory
	witness := auth.WithPlayerID(context.Background(), playerOf(bodyWitness))
	live := watchActs(witness, s.T(), h, bodyArmsRun, bodyWitness, func() {
		_, lootErr := h.handler.Loot(ctx, &sessionpb.LootRequest{
			Session: bodyArmsRun, Member: bodyLooter, Target: bodyArmsTarget, Range: 4,
		})
		s.Require().NoError(lootErr, "the body's down and Alice can loot it")
	})
	// The witness gets the ordinary Loot act and world clock tick, nothing
	// naming what Alice took in the payload or another act.
	s.Require().Len(live, 2)
	s.Equal(storypb.ClockMark_CLOCK_MARK_TICK, live[1].GetClock().GetMark())
	s.True(proto.Equal(live[0].GetLoot(), &storypb.LootAct{
		By:   &storypb.Party{Kind: storypb.PartyKind_PARTY_KIND_MEMBER, Id: bodyLooter},
		From: &storypb.Party{Kind: storypb.PartyKind_PARTY_KIND_MEMBER, Id: bodyArmsTarget},
	}), "witness received %v", live[0])
	return before, storedSheetOf(s.T(), h.charRepo, bodyLooter).Inventory
}

func (s *bodyArmsSuite) TestAuthoredArmsReachOnlyTheLooter() {
	before, after := s.lootBody(false)
	s.Require().ElementsMatch([]tkcharacter.InventoryItemData{
		{Type: shared.EquipmentTypeWeapon, ID: "longsword", Quantity: 1},
	}, before, "Alice starts with one longsword")
	s.ElementsMatch([]tkcharacter.InventoryItemData{
		{Type: shared.EquipmentTypeWeapon, ID: "longsword", Quantity: 2},
		{Type: shared.EquipmentTypeArmor, ID: "chain-shirt", Quantity: 1},
	}, after, "the reloaded sheet gains exactly one longsword and one chain shirt")
}

func (s *bodyArmsSuite) TestPlainStatBlockGivesNothing() {
	before, after := s.lootBody(true)
	s.Require().NotEmpty(before, "the stored sheet was read")
	s.ElementsMatch(before, after)
}
