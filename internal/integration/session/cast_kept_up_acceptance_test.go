package session_test

import (
	"context"
	"encoding/json"
	"os"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/KirkDiggler/rpg-toolkit/core"
	tkcharacter "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/character"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/refs"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
	pb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/v1alpha1"
	"github.com/KirkDiggler/rpg-api/internal/auth"
	"github.com/KirkDiggler/rpg-api/internal/entities"
	characterrepo "github.com/KirkDiggler/rpg-api/internal/repositories/character"
	"github.com/KirkDiggler/rpg-api/internal/sandboxseed"
	"github.com/KirkDiggler/rpg-api/internal/sessionworld"
)

const castKeptUpRun = "gate-of-three-cast-kept-up-run"

// castKeptUpScene is the gate of three with the seeded cleric keeping a REAL
// Guidance cast up on alice, through the Cast handler, after the launch. Nobody
// is asked about the die: the cast simply stands between the two members.
type castKeptUpScene struct {
	h         *acceptanceHarness
	cleric    string
	aliceCtx  context.Context
	clericCtx context.Context
}

func newCastKeptUpScene(t *testing.T) *castKeptUpScene {
	t.Helper()
	const clericPlayer = "player-cleric"
	h := newAcceptanceHarness(t)
	aliceCtx := auth.WithPlayerID(context.Background(), staleAlicePlayer)
	_, err := h.charRepo.Create(aliceCtx, characterrepo.CreateInput{
		Character: &entities.Character{Data: armedFighter("alice", staleAlicePlayer)},
	})
	require.NoError(t, err)

	clericCtx := auth.WithPlayerID(context.Background(), clericPlayer)
	made, err := sandboxseed.CreateSandboxCleric(clericCtx, &sandboxseed.CreateSandboxClericInput{
		Client:   &handlerCharacterRPC{h: newCharacterCreationHandler(t, h)},
		Identity: "toolkit-sandbox-cleric",
		Name:     "Toolkit Sandbox Cleric",
	})
	require.NoError(t, err)
	cleric := made.CharacterID
	require.NotEmpty(t, cleric)

	raw, err := os.ReadFile(gateOfThreeSiteFile) //nolint:gosec // repository fixture
	require.NoError(t, err)
	dungeon, err := sessionworld.Compile(raw)
	require.NoError(t, err)
	out := h.launchAtStart(t, castKeptUpRun, dungeon.Spec, cleric, "alice")
	require.Empty(t, out.Formed, "precondition: nobody fights")

	road := frontGateRoadToYard()
	walkMember(t, h, castKeptUpRun, "alice", staleAlicePlayer, road)
	walkMember(t, h, castKeptUpRun, cleric, clericPlayer, road[:len(road)-1])

	want := refs.Spells.Guidance().String()
	afford, err := h.handler.Afford(clericCtx, &sessionpb.AffordRequest{Session: castKeptUpRun, Member: cleric})
	require.NoError(t, err)
	var row *sessionpb.Declaration
	for _, d := range afford.GetDeclarations() {
		if d.GetVerb() == sessionpb.Verb_VERB_CAST && d.GetSpell().GetRef() == want {
			row = d
		}
	}
	require.NotNil(t, row, "the cleric is offered a Guidance cast row")
	_, err = h.handler.Cast(clericCtx, &sessionpb.CastRequest{
		Session: castKeptUpRun, Member: cleric, DeclarationId: row.GetId(), Targets: []string{"alice"},
	})
	require.NoError(t, err, "the cleric casts Guidance on alice")

	s := &castKeptUpScene{h: h, cleric: cleric, aliceCtx: aliceCtx, clericCtx: clericCtx}
	require.Contains(t, s.stored(t, "alice"), "guided", "precondition: the cast stands on alice")
	return s
}

// stored is the ids of the conditions a member's STORED sheet holds.
func (s *castKeptUpScene) stored(t *testing.T, id string) []string {
	t.Helper()
	var ids []string
	for _, raw := range storedSheetOf(t, s.h.charRepo, id).Conditions {
		var peek struct {
			Ref *core.Ref `json:"ref"`
		}
		if json.Unmarshal(raw, &peek) == nil && peek.Ref != nil {
			ids = append(ids, peek.Ref.ID)
		}
	}
	return ids
}

func (s *castKeptUpScene) clericMoves(t *testing.T) {
	t.Helper()
	step := &sessionpb.Position{X: -5, Y: 9}
	moved, err := s.h.handler.Move(s.clericCtx, &sessionpb.MoveRequest{
		Session: castKeptUpRun, Member: s.cleric, Path: []*sessionpb.Position{step},
	})
	require.NoError(t, err, "the cleric's command is accepted")
	require.Equal(t, sessionpb.MovementStatus_MOVEMENT_STATUS_COMPLETED, moved.GetStatus(), "%s", moved.GetStopReason())
}

func (s *castKeptUpScene) leave(ctx context.Context, t *testing.T, member string) {
	t.Helper()
	_, err := s.h.handler.Exit(ctx, &sessionpb.ExitRequest{Session: castKeptUpRun, Member: member})
	require.NoError(t, err, "%s leaves", member)
}

// TestAcceptance_TheCasterEquipsWhileHerCastStandsOnAnAlly: the cleric keeps
// Guidance up on alice and equips, then puts the item away, through the
// character service's equip door (which routes through the run while the
// character is seated). Alice then moves and both leave.
func TestAcceptance_TheCasterEquipsWhileHerCastStandsOnAnAlly(t *testing.T) {
	s := newCastKeptUpScene(t)
	doors := newCharacterCreationHandler(t, s.h)

	equipped, err := doors.EquipItem(s.clericCtx, &pb.EquipItemRequest{
		CharacterId: s.cleric, ItemId: "mace", Slot: pb.EquipmentSlot_EQUIPMENT_SLOT_MAIN_HAND,
	})
	require.NoError(t, err, "the caster equips while her cast stands on alice")
	require.Equal(t, "mace", equipped.GetCharacter().GetEquipmentSlots().GetMainHand().GetItemId())
	require.Equal(t, "mace", storedSheetOf(t, s.h.charRepo, s.cleric).EquipmentSlots.Get(tkcharacter.SlotMainHand), "and it is stored")

	_, err = doors.UnequipItem(s.clericCtx, &pb.UnequipItemRequest{
		CharacterId: s.cleric, Slot: pb.EquipmentSlot_EQUIPMENT_SLOT_MAIN_HAND,
	})
	require.NoError(t, err, "and puts it away")

	moved, err := s.h.handler.Move(s.aliceCtx, &sessionpb.MoveRequest{
		Session: castKeptUpRun, Member: "alice", Path: []*sessionpb.Position{{X: -5, Y: 9}},
	})
	require.NoError(t, err, "alice moves")
	require.Equal(t, sessionpb.MovementStatus_MOVEMENT_STATUS_COMPLETED, moved.GetStatus(), "%s", moved.GetStopReason())
	s.leave(s.aliceCtx, t, "alice")
	s.leave(s.clericCtx, t, s.cleric)
}

// TestAcceptance_TheDieLeavesWithTheMemberTheCastIsOn: alice leaves by Exit
// while the cleric's Guidance stands on her. Her STORED sheet holds no Guided
// condition, the cleric's holds no cast, and the cleric moves and leaves.
func TestAcceptance_TheDieLeavesWithTheMemberTheCastIsOn(t *testing.T) {
	s := newCastKeptUpScene(t)
	before := s.stored(t, s.cleric)
	require.NotEmpty(t, before, "precondition: the cleric's stored sheet is read")
	require.Contains(t, before, "linked-effects", "precondition: the cast stands on the cleric's sheet")

	s.leave(s.aliceCtx, t, "alice")

	alice := s.stored(t, "alice")
	require.NotContains(t, alice, "guided", "alice takes no die with her")
	cleric := s.stored(t, s.cleric)
	require.NotEmpty(t, cleric, "the cleric's stored sheet is read")
	require.NotContains(t, cleric, "linked-effects", "the cleric's sheet holds no cast")
	for _, id := range cleric {
		require.NotContains(t, id, "concentrat", "and she is not concentrating")
	}

	s.clericMoves(t)
	s.leave(s.clericCtx, t, s.cleric)
}
