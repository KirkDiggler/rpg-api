package session_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
	"github.com/KirkDiggler/rpg-api/internal/auth"
)

// TestAcceptance_OnlyTheAskedMemberWaitsOnAFreeRoamCheck: in free roam bob's
// checked line to the posted guard pauses on his Guidance die. Bob's panel is
// the frozen panel; alice, who is not being asked, is not held, so her step
// is accepted and every row of hers is whole (rpg-project#989).
func TestAcceptance_OnlyTheAskedMemberWaitsOnAFreeRoamCheck(t *testing.T) {
	const run = "gate-asked-member-run"
	h := admittedWithBobComingUp(t, run, true, 2)

	_, err := sayTo(t, h, run, "bob", "player-bob", gatePosted, stragglerLine)
	require.NoError(t, err, "bob makes his own case and the check pauses on his die")

	bobCtx := auth.WithPlayerID(context.Background(), "player-bob")
	require.NotNil(t, reactRow(bobCtx, t, h, run, "bob"), "bob is the one being asked")
	requireFrozenRows(bobCtx, t, h, run, "bob")

	aliceCtx := auth.WithPlayerID(context.Background(), "player-alice")
	require.Nil(t, reactRow(aliceCtx, t, h, run, "alice"), "alice is not asked")
	aff, err := h.handler.Afford(aliceCtx, &sessionpb.AffordRequest{Session: run, Member: "alice"})
	require.NoError(t, err)
	for _, d := range aff.GetDeclarations() {
		require.NotEqual(t, sessionpb.ShortfallReason_SHORTFALL_REASON_WINDOW_OPEN, d.GetWhy().GetReason(),
			"verb %s of alice is not held by bob's question", d.GetVerb())
	}

	moved := walkAs(t, h, run, "alice", "player-alice", []*sessionpb.Position{pbAt(0, 4)})
	require.Equal(t, sessionpb.MovementStatus_MOVEMENT_STATUS_COMPLETED, moved.GetStatus(), "%s", moved.GetStopReason())
}
