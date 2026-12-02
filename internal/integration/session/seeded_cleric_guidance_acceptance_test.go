package session_test

import (
	"context"
	"os"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"

	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/refs"
	"github.com/KirkDiggler/rpg-toolkit/tools/spatial"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
	pb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/v1alpha1"
	"github.com/KirkDiggler/rpg-api/internal/auth"
	"github.com/KirkDiggler/rpg-api/internal/entities"
	characterrepo "github.com/KirkDiggler/rpg-api/internal/repositories/character"
	"github.com/KirkDiggler/rpg-api/internal/sandboxseed"
	"github.com/KirkDiggler/rpg-api/internal/sessionworld"
)

// handlerCharacterRPC is the in-process character handler seen as the seed's
// CharacterRPC: only the creation steps the seed's cleric uses are forwarded,
// each as the player the test names. Every other method is the nil embedded
// interface, so a call the cleric does not make fails loudly.
type handlerCharacterRPC struct {
	sandboxseed.CharacterRPC
	h interface {
		CreateDraft(context.Context, *pb.CreateDraftRequest) (*pb.CreateDraftResponse, error)
		UpdateName(context.Context, *pb.UpdateNameRequest) (*pb.UpdateNameResponse, error)
		UpdateRace(context.Context, *pb.UpdateRaceRequest) (*pb.UpdateRaceResponse, error)
		UpdateClass(context.Context, *pb.UpdateClassRequest) (*pb.UpdateClassResponse, error)
		UpdateBackground(context.Context, *pb.UpdateBackgroundRequest) (*pb.UpdateBackgroundResponse, error)
		UpdateAbilityScores(context.Context, *pb.UpdateAbilityScoresRequest) (*pb.UpdateAbilityScoresResponse, error)
		GetDraft(context.Context, *pb.GetDraftRequest) (*pb.GetDraftResponse, error)
		FinalizeDraft(context.Context, *pb.FinalizeDraftRequest) (*pb.FinalizeDraftResponse, error)
	}
}

func (a *handlerCharacterRPC) CreateDraft(ctx context.Context, r *pb.CreateDraftRequest, _ ...grpc.CallOption) (*pb.CreateDraftResponse, error) {
	return a.h.CreateDraft(ctx, r)
}

func (a *handlerCharacterRPC) UpdateName(ctx context.Context, r *pb.UpdateNameRequest, _ ...grpc.CallOption) (*pb.UpdateNameResponse, error) {
	return a.h.UpdateName(ctx, r)
}

func (a *handlerCharacterRPC) UpdateRace(ctx context.Context, r *pb.UpdateRaceRequest, _ ...grpc.CallOption) (*pb.UpdateRaceResponse, error) {
	return a.h.UpdateRace(ctx, r)
}

func (a *handlerCharacterRPC) UpdateClass(ctx context.Context, r *pb.UpdateClassRequest, _ ...grpc.CallOption) (*pb.UpdateClassResponse, error) {
	return a.h.UpdateClass(ctx, r)
}

func (a *handlerCharacterRPC) UpdateBackground(ctx context.Context, r *pb.UpdateBackgroundRequest, _ ...grpc.CallOption) (*pb.UpdateBackgroundResponse, error) {
	return a.h.UpdateBackground(ctx, r)
}

func (a *handlerCharacterRPC) UpdateAbilityScores(ctx context.Context, r *pb.UpdateAbilityScoresRequest, _ ...grpc.CallOption) (*pb.UpdateAbilityScoresResponse, error) {
	return a.h.UpdateAbilityScores(ctx, r)
}

func (a *handlerCharacterRPC) GetDraft(ctx context.Context, r *pb.GetDraftRequest, _ ...grpc.CallOption) (*pb.GetDraftResponse, error) {
	return a.h.GetDraft(ctx, r)
}

func (a *handlerCharacterRPC) FinalizeDraft(ctx context.Context, r *pb.FinalizeDraftRequest, _ ...grpc.CallOption) (*pb.FinalizeDraftResponse, error) {
	return a.h.FinalizeDraft(ctx, r)
}

// TestAcceptance_ASeededClericsGuidanceAsksAnAlliesFailedCheckAboutTheDie
// (rpg-project#989), on the gate of three in free roam: the seed's own cleric
// casts Guidance on alice through the session's Cast handler, alice's troupe
// line to gate-1 (DC 30) fails and she is asked about the die, and the cleric's
// own step is accepted meanwhile. The Guided condition is never written onto a
// sheet; it comes from the cast.
func TestAcceptance_ASeededClericsGuidanceAsksAnAlliesFailedCheckAboutTheDie(t *testing.T) {
	const (
		run          = "gate-of-three-seeded-cleric-run"
		clericPlayer = "player-cleric"
	)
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
	out := h.launchAtStart(t, run, dungeon.Spec, cleric, "alice")
	require.Empty(t, out.Formed, "precondition: nobody fights")

	road := frontGateRoadToYard()
	walkMember(t, h, run, "alice", staleAlicePlayer, road)
	walkMember(t, h, run, cleric, clericPlayer, road[:len(road)-1])
	require.Equal(t, spatial.Position{X: -4, Y: 9}, whereIs(t, h, run, "alice"))
	require.Equal(t, spatial.Position{X: -5, Y: 10}, whereIs(t, h, run, cleric), "within Guidance's touch")

	// The cast comes after the launch: a launch long-rests every character.
	want := refs.Spells.Guidance().String()
	afford, err := h.handler.Afford(clericCtx, &sessionpb.AffordRequest{Session: run, Member: cleric})
	require.NoError(t, err)
	var row *sessionpb.Declaration
	for _, d := range afford.GetDeclarations() {
		if d.GetVerb() == sessionpb.Verb_VERB_CAST && d.GetSpell().GetRef() == want {
			row = d
		}
	}
	require.NotNil(t, row, "the cleric is offered a Guidance cast row")
	_, err = h.handler.Cast(clericCtx, &sessionpb.CastRequest{
		Session: run, Member: cleric, DeclarationId: row.GetId(), Targets: []string{"alice"},
	})
	require.NoError(t, err, "the cleric casts Guidance on alice")

	_, err = sayTo(t, h, run, "alice", staleAlicePlayer, staleGuard, frontGateTroupe)
	require.NoError(t, err, "alice makes the claim and the check pauses on her die")
	require.NotNil(t, reactRow(aliceCtx, t, h, run, "alice"), "alice is the one being asked about the die")

	step := &sessionpb.Position{X: -5, Y: 9}
	moved, err := h.handler.Move(clericCtx, &sessionpb.MoveRequest{
		Session: run, Member: cleric, Path: []*sessionpb.Position{step},
	})
	require.NoError(t, err, "the cleric's own verb is accepted while alice is asked")
	require.Equal(t, sessionpb.MovementStatus_MOVEMENT_STATUS_COMPLETED, moved.GetStatus(), "%s", moved.GetStopReason())
	require.Equal(t, spatial.Position{X: step.X, Y: step.Y}, whereIs(t, h, run, cleric))
}
