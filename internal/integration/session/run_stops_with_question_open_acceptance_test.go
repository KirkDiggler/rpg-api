package session_test

import (
	"context"
	"encoding/json"
	"os"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/KirkDiggler/rpg-toolkit/core"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
	"github.com/KirkDiggler/rpg-api/internal/sessionworld"
)

// storedConditionIDs is the ids of the conditions a member's STORED sheet holds.
func storedConditionIDs(t *testing.T, h *acceptanceHarness, id string) []string {
	t.Helper()
	var ids []string
	for _, raw := range storedSheetOf(t, h.charRepo, id).Conditions {
		var peek struct {
			Ref *core.Ref `json:"ref"`
		}
		if json.Unmarshal(raw, &peek) == nil && peek.Ref != nil {
			ids = append(ids, peek.Ref.ID)
		}
	}
	return ids
}

// requireCleanSheets fails unless both stored sheets are read and hold no cast.
func requireCleanSheets(t *testing.T, s *spentDieScene) {
	t.Helper()
	cleric := storedConditionIDs(t, s.h, s.cleric)
	require.NotEmpty(t, cleric, "the cleric's stored sheet is read")
	require.NotContains(t, cleric, "linked-effects", "the cleric's sheet holds no cast")
	for _, id := range cleric {
		require.NotContains(t, id, "concentrat", "and she is not concentrating")
	}
	alice := storedConditionIDs(t, s.h, "alice")
	require.NotEmpty(t, alice, "alice's stored sheet is read")
	require.NotContains(t, alice, "guided", "alice holds no die")
}

func (s *spentDieScene) leaveAs(ctx context.Context, t *testing.T, member string) {
	t.Helper()
	_, err := s.h.handler.Exit(ctx, &sessionpb.ExitRequest{Session: spentDieRun, Member: member})
	require.NoError(t, err, "%s leaves", member)
}

// TestAcceptance_TheAskedMemberLeavesAndTheOthersPlayOn: alice is asked about
// Guidance's die and leaves without answering; the cleric moves and leaves.
func TestAcceptance_TheAskedMemberLeavesAndTheOthersPlayOn(t *testing.T) {
	s := newSpentDieScene(t)
	require.NotNil(t, reactRow(s.aliceCtx, t, s.h, spentDieRun, "alice"), "precondition: alice is asked")

	s.leaveAs(s.aliceCtx, t, "alice")
	s.clericMoves(t)
	s.leaveAs(s.clericCtx, t, s.cleric)
	requireCleanSheets(t, s)
}

// TestAcceptance_TheLastMemberLeavesWhileAsked: the cleric leaves first, then
// alice, still asked, leaves the run; both are free and both sheets are clean.
func TestAcceptance_TheLastMemberLeavesWhileAsked(t *testing.T) {
	s := newSpentDieScene(t)
	require.NotNil(t, reactRow(s.aliceCtx, t, s.h, spentDieRun, "alice"), "precondition: alice is asked")

	s.leaveAs(s.clericCtx, t, s.cleric)
	s.leaveAs(s.aliceCtx, t, "alice")
	requireCleanSheets(t, s)

	// Free: the same two launch again on the same site.
	raw, err := os.ReadFile(gateOfThreeSiteFile) //nolint:gosec // repository fixture
	require.NoError(t, err)
	dungeon, err := sessionworld.Compile(raw)
	require.NoError(t, err)
	out := s.h.launchAtStart(t, spentDieRun+"-again", dungeon.Spec, s.cleric, "alice")
	require.Empty(t, out.Formed, "both members are free to launch again")
}
