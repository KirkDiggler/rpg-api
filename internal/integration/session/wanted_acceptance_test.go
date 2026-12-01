package session_test

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/encoding/protojson"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
	storypb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha2"
	"github.com/KirkDiggler/rpg-api/internal/auth"
)

// cube is a cube cell as the wire carries it.
func cube(x, y float64) *sessionpb.Position { return &sessionpb.Position{X: x, Y: y} }

// stepInto stands member one step from to in the stored world and walks
// that step, so the step is a verb the world refreshes on: a placement for
// the getting there, a walk for the arriving.
func stepInto(t *testing.T, h *acceptanceHarness, run, member, player string, from, to *sessionpb.Position) *sessionpb.MoveResponse {
	t.Helper()
	placeInTheStoredWorld(t, h, run, member, from)
	moved, err := h.handler.Move(auth.WithPlayerID(context.Background(), player),
		&sessionpb.MoveRequest{Session: run, Member: member, Path: []*sessionpb.Position{to}})
	require.NoError(t, err, "%s steps to %v", member, to)
	return moved
}

// requireNoWanted requires no act in acts to say anything of `wanted`: the
// guards' memory of whom they mean to arrest is theirs alone.
func requireNoWanted(t *testing.T, acts []*storypb.Act, whose string) {
	t.Helper()
	for _, a := range acts {
		raw, err := protojson.Marshal(a)
		require.NoError(t, err)
		require.NotContains(t, strings.ToLower(string(raw)), "wanted", "%s: act %s", whose, a.GetId())
	}
}
