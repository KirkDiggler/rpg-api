package session_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"

	sdk "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/session"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
	storypb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha2"
	"github.com/KirkDiggler/rpg-api/internal/auth"
	"github.com/KirkDiggler/rpg-api/internal/entities"
	characterrepo "github.com/KirkDiggler/rpg-api/internal/repositories/character"
	"github.com/KirkDiggler/rpg-api/internal/sessionworld"
)

const (
	lootableRun   = "server-tells-lootable-run"
	lootableSword = "sword-on-the-floor"
	lootObserver  = "alice"
	unseenMember  = "bob"
	lootWitness   = "cara"
)

type lootablePlacementSuite struct {
	suite.Suite
	h *acceptanceHarness
}

func TestAcceptanceLootablePlacementSuite(t *testing.T) {
	suite.Run(t, new(lootablePlacementSuite))
}

func (s *lootablePlacementSuite) SetupTest() {
	s.h = newAcceptanceHarness(s.T())
	for _, member := range []string{lootObserver, unseenMember, lootWitness} {
		_, err := s.h.charRepo.Create(s.memberCtx(member), characterrepo.CreateInput{
			Character: &entities.Character{Data: armedFighter(member, "player-"+member)},
		})
		s.Require().NoError(err)
	}

	// Use the existing small store, with only the sword bound to an item.
	// The quiver is fixed and the divider has no opening to the far seats.
	dungeon, err := sessionworld.Compile(siteYAMLOf(s.T(), placedLootSite,
		"          start: {x: -2.5, z: 0.75}\n          end: {x: 2.5, z: 0.75}",
		"          start: {x: -5, z: 0.75}\n          end: {x: 5, z: 0.75}",
		"width: 5, depth: 0.5", "width: 10, depth: 0.5",
		"        openings:\n          - id: store-opening\n            position: 2.5\n            width: 2\n            door: {id: store-door, assetRef: 'dnd5e:env:dark-fortress:wall_door_double_01'}\n",
		"        openings: []\n",
		"      quiver-on-the-floor:\n        item: dnd5e:equipment:arrows-20\n        count: 2\n    doorBindings:\n      store-door:\n        locked:\n          - {ability: dex, dc: 1, tool: dnd5e:tools:thieves-tools}\n",
		"    doorBindings: {}\n",
	))
	s.Require().NoError(err)
	_, err = s.h.manager.Manager.Launch(context.Background(), &sdk.LaunchInput{
		Session: lootableRun, Dungeon: dungeon.Spec, DungeonKey: placedLootSite, Party: []string{lootObserver},
	})
	s.Require().NoError(err)

	for _, seat := range []struct {
		member string
		pos    *sessionpb.Position
	}{
		{unseenMember, &sessionpb.Position{Y: 2}}, // across the divider from the start
		{lootWitness, &sessionpb.Position{X: 1}},  // in sight of Alice and the sword
	} {
		_, err := s.h.handler.Join(s.memberCtx(seat.member), &sessionpb.JoinRequest{
			Session: lootableRun, Member: seat.member, Position: seat.pos,
		})
		s.Require().NoError(err)
	}
}

func (s *lootablePlacementSuite) memberCtx(member string) context.Context {
	return auth.WithPlayerID(context.Background(), "player-"+member)
}

func (s *lootablePlacementSuite) atlas(member string) map[string]*sessionpb.AtlasPlacedProp {
	atlas, err := s.h.handler.GetAtlas(s.memberCtx(member), &sessionpb.GetAtlasRequest{Session: lootableRun, Member: member})
	s.Require().NoError(err)
	return placedByID(atlas)
}

func (s *lootablePlacementSuite) sighting(member string) *sessionpb.PropSighting {
	view := readPropView(s.memberCtx(member), s.T(), s.h, lootableRun, member)
	return placedSighting(view, lootableSword)
}

func readPropView(ctx context.Context, t *testing.T, h *acceptanceHarness, run, member string) *sessionpb.GetViewResponse {
	t.Helper()
	view, err := h.handler.GetView(ctx, &sessionpb.GetViewRequest{Session: run, Member: member})
	require.NoError(t, err)
	return view
}

func placedSighting(view *sessionpb.GetViewResponse, id string) *sessionpb.PropSighting {
	for _, sighting := range view.GetProps() {
		if sighting.GetPlaced().GetId() == id {
			return sighting
		}
	}
	return nil
}

func (s *lootablePlacementSuite) takeSword() {
	_, err := s.h.handler.Loot(s.memberCtx(lootObserver), &sessionpb.LootRequest{
		Session: lootableRun, Member: lootObserver, Target: lootableSword,
	})
	s.Require().NoError(err)
}

func (s *lootablePlacementSuite) TestSeenItemIsALootablePlacedSightingNotFixedLayout() {
	fixed := s.atlas(lootObserver)
	s.NotContains(fixed, lootableSword, "the item is not fixed layout")
	s.Require().Contains(fixed, lootQuiver, "the unbound quiver remains fixed")
	s.False(fixed[lootQuiver].GetLootable(), "scenery does not offer Loot")

	sword := s.sighting(lootObserver)
	s.Require().NotNil(sword, "Alice sees the sword as a placed prop")
	s.NotEmpty(sword.GetCurrentVia())
	s.False(sword.GetObservedEmpty())
	s.NotNil(sword.GetPlaced().GetPlacement())
	s.NotEmpty(sword.GetPlaced().GetCells())
	s.True(sword.GetPlaced().GetLootable(), "the wire offers Loot for the sword")
}

func (s *lootablePlacementSuite) TestNeverSeenItemIsNotDisclosedToAnotherMember() {
	s.Require().NotNil(s.sighting(lootObserver), "Alice must get the sighting we check is withheld from Bob")
	s.Nil(s.sighting(unseenMember))
	s.NotContains(s.atlas(unseenMember), lootableSword)
}

func (s *lootablePlacementSuite) TestPlacedLootLeavesObservedEmptyAndStreamsPropSource() {
	type subscription struct {
		stream   *actStream
		baseline int
	}
	streams := make(map[string]subscription, 2)
	for _, member := range []string{lootObserver, lootWitness} {
		ctx, cancel := context.WithCancel(s.memberCtx(member))
		s.T().Cleanup(cancel)
		stream, baseline := subscribe(ctx, s.T(), s.h, lootableRun, member)
		streams[member] = subscription{stream, baseline}
	}

	s.takeSword()
	// Check independently so a missing sighting does not hide a dropped act source.
	s.Run("observed empty", func() {
		empty := s.sighting(lootObserver)
		s.Require().NotNil(empty, "Alice sees the sword's place become empty")
		s.True(empty.GetObservedEmpty())
		s.Nil(empty.GetPlaced().GetPlacement())
		s.Empty(empty.GetPlaced().GetCells())
	})
	for _, member := range []string{lootObserver, lootWitness} {
		s.Run(member, func() {
			sub := streams[member]
			var loot *storypb.LootAct
			s.Require().Eventually(func() bool {
				for _, act := range sub.stream.snapshot()[sub.baseline:] {
					if loot = act.GetLoot(); loot != nil {
						return true
					}
				}
				return false
			}, 2*time.Second, 10*time.Millisecond, "the live stream delivers the loot act")
			s.Equal(lootObserver, loot.GetBy().GetId())
			s.Equal(storypb.PartyKind_PARTY_KIND_PROP, loot.GetFrom().GetKind())
			s.Equal(lootableSword, loot.GetFrom().GetId())
		})
	}
}
