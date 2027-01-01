package session_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
	storypb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha2"
	pb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/v1alpha1"
	"github.com/KirkDiggler/rpg-api/internal/auth"
	"github.com/KirkDiggler/rpg-api/internal/entities"
	characterrepo "github.com/KirkDiggler/rpg-api/internal/repositories/character"
	tkcharacter "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/character"
	tkencounter "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/encounter"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/refs"
)

// actionSuffix rejects incomplete or refused personal testimony and reads all pages.
func actionSuffix(ctx context.Context, t *testing.T, h *acceptanceHarness, run, member, cursor string) []*storypb.Act {
	t.Helper()
	acts := movementSuffix(ctx, t, h, run, member, cursor)
	for _, a := range acts {
		require.False(t, a.GetRefused())
	}
	return acts
}

func requireNoActorWalk(t *testing.T, acts []*storypb.Act, actor string) {
	t.Helper()
	for _, a := range acts {
		if a.GetWalk() != nil {
			require.NotEqual(t, actor, a.GetWalk().GetMover().GetId())
		}
	}
}

func TestAcceptance_PersonalEquipStory(t *testing.T) {
	s := newCastKeptUpScene(t)
	doors := newCharacterCreationHandler(t, s.h)
	for _, change := range []string{"draw", "stow"} {
		ca := movementCursor(s.clericCtx, t, s.h, castKeptUpRun, s.cleric)
		cb := movementCursor(s.aliceCtx, t, s.h, castKeptUpRun, "alice")
		if change == "draw" {
			out, err := doors.EquipItem(s.clericCtx, &pb.EquipItemRequest{CharacterId: s.cleric, ItemId: "mace", Slot: pb.EquipmentSlot_EQUIPMENT_SLOT_MAIN_HAND})
			require.NoError(t, err)
			require.Equal(t, "mace", out.GetCharacter().GetEquipmentSlots().GetMainHand().GetItemId())
			require.Equal(t, "mace", storedSheetOf(t, s.h.charRepo, s.cleric).EquipmentSlots.Get(tkcharacter.SlotMainHand))
		} else {
			_, err := doors.UnequipItem(s.clericCtx, &pb.UnequipItemRequest{CharacterId: s.cleric, Slot: pb.EquipmentSlot_EQUIPMENT_SLOT_MAIN_HAND})
			require.NoError(t, err)
		}
		for _, seat := range []struct {
			ctx            context.Context
			member, cursor string
		}{{s.clericCtx, s.cleric, ca}, {s.aliceCtx, "alice", cb}} {
			acts := actionSuffix(seat.ctx, t, s.h, castKeptUpRun, seat.member, seat.cursor)
			requireNoActorWalk(t, acts, s.cleric)
			var found []*storypb.EquipAct
			for _, a := range acts {
				if a.GetEquip() != nil {
					found = append(found, a.GetEquip())
				}
			}
			require.Len(t, found, 1, "%s receives the %s", seat.member, change)
			require.Equal(t, s.cleric, found[0].GetBy().GetId())
			require.Equal(t, "main_hand", found[0].GetSlot())
			require.Equal(t, refs.Weapons.Mace().String(), found[0].GetItem())
			require.Equal(t, change, found[0].GetChange())
		}
	}
}

func TestAcceptance_PersonalVoluntaryWaitStory(t *testing.T) {
	h := newAcceptanceHarness(t)
	const run = "personal-wait"
	for _, m := range []string{"alice", "bob"} {
		_, err := h.charRepo.Create(context.Background(), characterrepo.CreateInput{Character: &entities.Character{Data: armedFighter(m, "player-"+m)}})
		require.NoError(t, err)
	}
	out := h.launch(t, run, buildOpenRoom(t, 12, 6), seatAt("alice", 1, 1), seatAt("bob", 4, 1))
	require.Empty(t, out.Formed)
	a := auth.WithPlayerID(context.Background(), "player-alice")
	b := auth.WithPlayerID(context.Background(), "player-bob")
	ca, cb := movementCursor(a, t, h, run, "alice"), movementCursor(b, t, h, run, "bob")
	response, err := h.handler.Wait(a, &sessionpb.WaitRequest{Session: run, Member: "alice"})
	require.NoError(t, err)
	require.False(t, response.GetDelivery().GetFailed())
	for _, seat := range []struct {
		ctx            context.Context
		member, cursor string
	}{{a, "alice", ca}, {b, "bob", cb}} {
		acts := actionSuffix(seat.ctx, t, h, run, seat.member, seat.cursor)
		requireNoActorWalk(t, acts, "alice")
		var stays []*storypb.StayAct
		for _, act := range acts {
			if act.GetStay() != nil {
				stays = append(stays, act.GetStay())
			}
		}
		require.Len(t, stays, 1)
		require.Equal(t, "alice", stays[0].GetMember().GetId())
		require.Equal(t, "encounter:intent:wait", stays[0].GetCause())
	}
}

type actionTen struct{}

func (actionTen) Roll(_ context.Context, size int) (int, error) {
	if size < 10 {
		return size, nil
	}
	return 10, nil
}

func TestAcceptance_PersonalRolledSneakStory(t *testing.T) {
	h := newAcceptanceHarnessWithDice(t, actionTen{})
	const run = "personal-rolled-sneak"
	for _, m := range []string{"alice", "bob"} {
		_, err := h.charRepo.Create(context.Background(), characterrepo.CreateInput{Character: &entities.Character{Data: armedFighter(m, "player-"+m)}})
		require.NoError(t, err)
	}
	dungeon := buildOpenRoom(t, 12, 5)
	dungeon.Field.Regions = []tkencounter.RegionInput{{ID: "hall", Name: "hall", Archetype: "crypt", Lighting: &tkencounter.Lighting{Intensity: 1}, Cells: rect(0, 0, 6, 5)}, {ID: "barracks", Name: "barracks", Archetype: "crypt", Lighting: &tkencounter.Lighting{Intensity: 1}, Cells: rect(6, 0, 6, 5)}}
	dungeon.Field.Walls = seamWall(5, 5, 1)
	dungeon.Field.Doors = []tkencounter.DoorInput{seamDoor("door", 5, 1)}
	dungeon.Field.Factions = []tkencounter.FactionInput{{ID: "neutral"}}
	dungeon.Field.Dispositions = []tkencounter.DispositionInput{{Between: [2]tkencounter.FactionID{"neutral", tkencounter.FactionParty}, Stance: tkencounter.StanceNeutral}}
	guard := monsterAt("guard", refs.Monsters.Goblin().String(), 9, 1)
	guard.Behaviors = nil
	facing := 270.0
	guard.FacingDegrees = &facing
	guard.Faction = "neutral"
	out := h.launch(t, run, withMonsters(dungeon, guard), seatAt("alice", 2, 3), seatAt("bob", 0, 4))
	require.Empty(t, out.Formed)
	a := auth.WithPlayerID(context.Background(), "player-alice")
	b := auth.WithPlayerID(context.Background(), "player-bob")
	ca, cb := movementCursor(a, t, h, run, "alice"), movementCursor(b, t, h, run, "bob")
	toggle, err := h.handler.SetSneaking(a, &sessionpb.SetSneakingRequest{Session: run, Member: "alice", Sneaking: proto.Bool(true)})
	require.NoError(t, err)
	require.True(t, toggle.GetSneaking())
	require.False(t, toggle.GetDelivery().GetFailed())
	require.Empty(t, actionSuffix(a, t, h, run, "alice", ca))
	require.Empty(t, actionSuffix(b, t, h, run, "bob", cb))
	ca, cb = movementCursor(a, t, h, run, "alice"), movementCursor(b, t, h, run, "bob")
	moved, err := h.handler.Move(a, &sessionpb.MoveRequest{Session: run, Member: "alice", Path: []*sessionpb.Position{pbAt(2, 2), pbAt(2, 1), pbAt(3, 1)}})
	require.NoError(t, err)
	require.Equal(t, sessionpb.MovementStatus_MOVEMENT_STATUS_COMPLETED, moved.GetStatus())
	require.False(t, moved.GetDelivery().GetFailed())
	own := actionSuffix(a, t, h, run, "alice", ca)
	peer := actionSuffix(b, t, h, run, "bob", cb)
	var index = -1
	for i, act := range own {
		if act.GetSneak() == nil {
			continue
		}
		{
			require.Equal(t, -1, index)
			index = i
			sn := act.GetSneak()
			require.Equal(t, "alice", sn.GetBy().GetId())
			require.Equal(t, "guard", sn.GetWatcher().GetId())
			require.Equal(t, []int32{10}, sn.GetRoll().GetDice())
			require.EqualValues(t, 12, sn.GetRoll().GetTotal())
			require.EqualValues(t, 9, sn.GetRoll().GetAgainst())
			require.True(t, sn.GetRoll().GetBeaten())
			require.Empty(t, viaIDs(act))
		}
	}
	require.GreaterOrEqual(t, index, 0, "owner receives the rolled Sneak")
	before, after := false, false
	for i, act := range own {
		if act.GetWalk() != nil && act.GetWalk().GetMover().GetId() == "alice" {
			if i < index {
				before = true
			}
			if i > index {
				after = true
			}
		}
	}
	require.True(t, before, "Walk precedes the contest")
	require.True(t, after, "Walk follows the contest")
	// Do not require the peer to receive contest details: whether sharing them is
	// appropriate is a disclosure question. If present, its provenance is explicit.
	for _, act := range peer {
		if act.GetSneak() != nil {
			require.Contains(t, viaIDs(act), "alice")
			require.Equal(t, "alice", act.GetSneak().GetBy().GetId())
			require.Equal(t, "guard", act.GetSneak().GetWatcher().GetId())
			require.True(t, proto.Equal(own[index].GetSneak().GetRoll(), act.GetSneak().GetRoll()))
		}
	}
}
