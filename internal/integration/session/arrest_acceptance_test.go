package session_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
	storypb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha2"
	sessionorch "github.com/KirkDiggler/rpg-api/internal/orchestrators/session"
	tkencounter "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/encounter"
)

// placeInTheStoredWorld stands member on cell in the run's stored world: a
// placement, not a walk, where how they got there is not what is asserted.
func placeInTheStoredWorld(t *testing.T, h *acceptanceHarness, run, member string, cell *sessionpb.Position) {
	t.Helper()
	repo := sessionorch.NewEncounterRepository(h.redis, 0)
	data, err := repo.GetEncounter(context.Background(), run)
	require.NoError(t, err)
	for i := range data.Members {
		if string(data.Members[i].ID) == member {
			data.Members[i].Cell = &tkencounter.PositionData{X: cell.GetX(), Y: cell.GetY()}
			require.NoError(t, repo.SaveEncounter(context.Background(), run, data))
			return
		}
	}
	require.FailNowf(t, "not in the record", "%s", member)
}

// relocationsOf is every RelocateAct in acts moving mover, with its act.
func relocationsOf(acts []*storypb.Act, mover string) []*storypb.Act {
	var out []*storypb.Act
	for _, a := range acts {
		if r := a.GetRelocate(); r != nil && r.GetMover().GetId() == mover {
			out = append(out, a)
		}
	}
	return out
}

// requireCaughtUp requires every act in live to appear, unchanged, in the
// member's catch-up story.
func requireCaughtUp(t *testing.T, live, story []*storypb.Act, whose string) {
	t.Helper()
	byID := map[string]*storypb.Act{}
	for _, a := range story {
		byID[a.GetId()] = a
	}
	for _, a := range live {
		got, ok := byID[a.GetId()]
		require.True(t, ok, "%s: act %s (%s) is in the catch-up read", whose, a.GetId(), a.GetAct())
		require.True(t, proto.Equal(a, got), "%s: act %s reads the same caught up as live", whose, a.GetId())
	}
}
