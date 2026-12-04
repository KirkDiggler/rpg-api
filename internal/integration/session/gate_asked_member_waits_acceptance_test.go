package session_test

import (
	"context"
	"os"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/KirkDiggler/rpg-toolkit/tools/spatial"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
	"github.com/KirkDiggler/rpg-api/internal/auth"
	"github.com/KirkDiggler/rpg-api/internal/entities"
	characterrepo "github.com/KirkDiggler/rpg-api/internal/repositories/character"
	"github.com/KirkDiggler/rpg-api/internal/sessionworld"
)

// TestAcceptance_OnlyTheAskedMemberWaitsOnAFreeRoamCheck (rpg-project#989):
// on the gate of three, in free roam, bob's checked line to gate-1 (DC 30)
// pauses on his Guidance die. Bob's panel is the frozen panel with a REACT
// row; alice, who is not asked, is whole and her step is sent and completes.
func TestAcceptance_OnlyTheAskedMemberWaitsOnAFreeRoamCheck(t *testing.T) {
	const run = "gate-of-three-asked-member-run"
	h := newAcceptanceHarness(t)
	ctx := auth.WithPlayerID(context.Background(), staleAlicePlayer)
	for _, c := range []struct{ id, player string }{{"alice", staleAlicePlayer}, {"bob", staleBobPlayer}} {
		_, err := h.charRepo.Create(ctx, characterrepo.CreateInput{
			Character: &entities.Character{Data: armedFighter(c.id, c.player)},
		})
		require.NoError(t, err)
	}
	raw, err := os.ReadFile(gateOfThreeSiteFile) //nolint:gosec // repository fixture
	require.NoError(t, err)
	dungeon, err := sessionworld.Compile(raw)
	require.NoError(t, err)
	out := h.launchAtStart(t, run, dungeon.Spec, "alice", "bob")
	require.Empty(t, out.Formed, "precondition: nobody fights")

	road := frontGateRoadToYard()
	walkMember(t, h, run, "alice", staleAlicePlayer, road)
	walkMember(t, h, run, "bob", staleBobPlayer, road[:len(road)-1])
	giveGuidance(t, h, "bob")

	_, err = sayTo(t, h, run, "bob", staleBobPlayer, staleGuard, frontGateTroupe)
	require.NoError(t, err, "bob makes the claim and the check pauses on his die")

	bobCtx := auth.WithPlayerID(context.Background(), staleBobPlayer)
	require.NotNil(t, reactRow(bobCtx, t, h, run, "bob"), "bob is the one being asked")
	requireFrozenRows(bobCtx, t, h, run, "bob")

	aliceCtx := auth.WithPlayerID(context.Background(), staleAlicePlayer)
	require.Nil(t, reactRow(aliceCtx, t, h, run, "alice"), "alice is not asked")
	aff, err := h.handler.Afford(aliceCtx, &sessionpb.AffordRequest{Session: run, Member: "alice"})
	require.NoError(t, err)
	for _, d := range aff.GetDeclarations() {
		require.NotEqual(t, sessionpb.ShortfallReason_SHORTFALL_REASON_WINDOW_OPEN, d.GetWhy().GetReason(),
			"verb %s of alice is not held by bob's question", d.GetVerb())
	}

	step := &sessionpb.Position{X: -3, Y: 9}
	moved, err := h.handler.Move(aliceCtx, &sessionpb.MoveRequest{
		Session: run, Member: "alice", Path: []*sessionpb.Position{step},
	})
	require.NoError(t, err, "alice's verb is sent and accepted while bob is asked")
	require.Equal(t, sessionpb.MovementStatus_MOVEMENT_STATUS_COMPLETED, moved.GetStatus(), "%s", moved.GetStopReason())
	require.Equal(t, spatial.Position{X: step.X, Y: step.Y}, whereIs(t, h, run, "alice"))
}
