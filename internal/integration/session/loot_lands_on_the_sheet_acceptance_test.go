package session_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	tkcharacter "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/character"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/shared"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
	"github.com/KirkDiggler/rpg-api/internal/dungeons/dungeonstest"
	characterrepo "github.com/KirkDiggler/rpg-api/internal/repositories/character"
	"github.com/KirkDiggler/rpg-api/internal/sessionworld"
)

const (
	// The pinned session module's own loot tests use testdata/loot-lands-on-the-sheet.yaml.
	placedLootSite = "loot-lands-on-the-sheet"
	lootDoor       = placedLootSite + "/store-door"
	lootQuiver     = "quiver-on-the-floor"
)

func TestAcceptance_LootSiteDoorNeedsTheNamedTool(t *testing.T) {
	withTools := newKeyedSceneOn(t, placedLootSite, "alice")
	got, err := withTools.unlock("alice", lootDoor)
	require.NoError(t, err)
	require.True(t, got.GetBeaten())
	require.Equal(t, sessionpb.DoorState_DOOR_STATE_OPEN, withTools.door("alice", lootDoor).GetState())

	withoutTools := newKeyedSceneOn(t, placedLootSite)
	_, err = withoutTools.unlock("alice", lootDoor)
	require.Equal(t, codes.FailedPrecondition, status.Code(err), "%v", err)
	require.Contains(t, status.Convert(err).Message(), "needs")
	require.Contains(t, status.Convert(err).Message(), "Thieves' Tools")
	require.Equal(t, sessionpb.DoorState_DOOR_STATE_LOCKED, withoutTools.door("alice", lootDoor).GetState())
}

func TestAcceptance_PlacedLootLandsOnTheStoredSheetAndLeavesTheFloor(t *testing.T) {
	s := newKeyedSceneOn(t, placedLootSite)
	bobQuiver := func() *sessionpb.PropSighting {
		return placedSighting(readPropView(s.ctx("bob"), t, s.h, s.run, "bob"), lootQuiver)
	}
	before := bobQuiver()
	require.NotNil(t, before, "Bob saw the quiver on the floor")
	require.False(t, before.GetObservedEmpty())

	req := &sessionpb.LootRequest{Session: s.run, Member: "alice", Target: lootQuiver}
	_, err := s.h.handler.Loot(s.ctx("alice"), req)
	require.NoError(t, err)
	stored, err := s.h.charRepo.Get(s.ctx("alice"), characterrepo.GetInput{ID: "alice"})
	require.NoError(t, err)
	require.Contains(t, stored.Character.Data.Inventory, tkcharacter.InventoryItemData{
		Type: shared.EquipmentTypeAmmunition, ID: "arrows-20", Quantity: 2,
	})
	after := bobQuiver()
	require.NotNil(t, after, "Bob saw the quiver's place become empty")
	require.True(t, after.GetObservedEmpty(), "Bob no longer sees the quiver on the floor")

	_, err = s.h.handler.Loot(s.ctx("alice"), req)
	require.Equal(t, codes.FailedPrecondition, status.Code(err), "already taken: %v", err)
}

func TestAcceptance_LootOfAnUnknownIDIsNotFound(t *testing.T) {
	s := newKeyedSceneOn(t, placedLootSite)
	_, err := s.h.handler.Loot(s.ctx("alice"), &sessionpb.LootRequest{
		Session: s.run, Member: "alice", Target: "no-such-placement",
	})
	require.Equal(t, codes.NotFound, status.Code(err), "%v", err)
}

func TestAcceptance_LootOfVisibleSceneryIsARefusal(t *testing.T) {
	s := startPlacedTableRun(t)
	require.Contains(t, placedByID(s.placedAtlas(t, "alice")), dungeonstest.PlacedBenchID)
	_, err := s.h.handler.Loot(s.ctxOf("alice"), &sessionpb.LootRequest{
		Session: placedTableSession, Member: "alice", Target: dungeonstest.PlacedBenchID,
	})
	require.Equal(t, codes.FailedPrecondition, status.Code(err), "%v", err)
}

func TestAcceptance_LootSiteRefusesUnknownRulebookRefs(t *testing.T) {
	const swordRef = "dnd5e:weapons:longsword"
	for _, tc := range []struct {
		kind, valid, unknown string
	}{
		{kind: "item", valid: swordRef, unknown: "dnd5e:weapons:nosuch"},
		{kind: "tool", valid: thievesToolsRef, unknown: "dnd5e:tools:lockpiks"},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			_, err := sessionworld.Compile(siteYAMLOf(t, placedLootSite))
			require.NoError(t, err, "the site with known full refs must compile")

			_, err = sessionworld.Compile(siteYAMLOf(t, placedLootSite, tc.valid, tc.unknown))
			require.ErrorContains(t, err, tc.unknown)
		})
	}
}

func TestAcceptance_LootSiteReadBackAcceptsKnownRulebookRefs(t *testing.T) {
	_, err := sessionworld.ReadBack(siteYAMLOf(t, placedLootSite))
	require.NoError(t, err, "the author's read-back also accepts the site's rulebook refs")
}
