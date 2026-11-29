package session_test

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
	storypb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha2"
	"github.com/KirkDiggler/rpg-api/internal/auth"
	"github.com/KirkDiggler/rpg-api/internal/entities"
	characterrepo "github.com/KirkDiggler/rpg-api/internal/repositories/character"
	"github.com/KirkDiggler/rpg-api/internal/sessionworld"
)

// A GUARD'S OWN MACHINE MARCHES A PLAYER (rpg-project#989, slice 6k): a state
// of a creature's own machine gives a status (`apply_status`); the guard sees
// alice, his machine hears it at the next round of the world and steps into
// `seizing`, and the session gives the status through the code a line's status
// goes through. Built on status_pieces_acceptance_test.go (a fixture launched,
// acts watched, the story read) and on the handler's own Move and Wait. The
// fixture is the toolkit's a-guard-marches-you-walk.yaml, as it stands.
//
// The pieces of one giving are NOT one delivery unit: each is its own record
// entry with its own act id; what they share is the act tag.

const (
	guardSiteFile = "testdata/a-guard-marches-you.yaml"
	aliceMaxHP    = 28
)

func guardSite(t *testing.T) []byte {
	t.Helper()
	raw, err := os.ReadFile(guardSiteFile) //nolint:gosec // repository fixture
	require.NoError(t, err)
	return raw
}

// crossTheGuardsSight is the fixture's path from the yard past the doorway:
// the third step is seen from the hall.
func crossTheGuardsSight() []*sessionpb.Position {
	return []*sessionpb.Position{
		{X: -4, Y: 8}, {X: -4, Y: 7}, {X: -3, Y: 7},
	}
}

// aGuardRun launches the fixture with alice seated, her stored hit points
// brought down to hp after admission (a launch long-rests), and returns the
// harness and her context.
func aGuardRun(t *testing.T, run string, hp int) (*acceptanceHarness, context.Context) {
	t.Helper()
	ctx := auth.WithPlayerID(context.Background(), "player-alice")
	h := newAcceptanceHarness(t)
	_, err := h.charRepo.Create(ctx, characterrepo.CreateInput{
		Character: &entities.Character{Data: armedFighter("alice", "player-alice")},
	})
	require.NoError(t, err)
	dungeon, err := sessionworld.Compile(guardSite(t))
	require.NoError(t, err)
	out := h.launchAtStart(t, run, dungeon.Spec, "alice")
	require.Empty(t, out.Formed, "precondition: nobody fights")

	stored, err := h.charRepo.Get(ctx, characterrepo.GetInput{ID: "alice"})
	require.NoError(t, err)
	stored.Character.Data.HitPoints = hp
	stored.Character.Data.MaxHitPoints = aliceMaxHP
	_, err = h.charRepo.Update(ctx, characterrepo.UpdateInput{Character: stored.Character})
	require.NoError(t, err)
	return h, ctx
}

// requireTheMarchTold fails unless acts hold the march's four pieces for
// alice in order, as four acts of four different ids sharing ONE act tag, and
// returns that tag.
func requireTheMarchTold(t *testing.T, acts []*storypb.Act) string {
	t.Helper()
	marched := pieceActs(acts, "alice")
	require.Len(t, marched, 4, "four pieces of the march reach alice: %v", marched)
	require.Equal(t, storypb.ShowKind_SHOW_KIND_FADE_OUT, marched[0].GetShow().GetShow())
	require.Equal(t, storypb.ShowKind_SHOW_KIND_WORDS, marched[1].GetShow().GetShow())
	require.Equal(t, marchWordsText, marched[1].GetShow().GetWords())
	r := marched[2].GetRelocate()
	require.NotNil(t, r, "the third piece is her relocation")
	require.Equal(t, storypb.RelocateEnd_RELOCATE_END_BOTH, r.GetEnd())
	require.Equal(t, marchCause, r.GetCause())
	require.NotNil(t, r.GetTo(), "she is set down somewhere")
	require.Empty(t, r.GetWords(), "the relocation has no words of its own")
	require.Equal(t, storypb.ShowKind_SHOW_KIND_FADE_IN, marched[3].GetShow().GetShow())

	ids := map[string]bool{}
	tag := marched[0].GetAct()
	require.NotEmpty(t, tag, "the pieces carry an act tag")
	for i, a := range marched {
		ids[a.GetId()] = true
		require.Equal(t, tag, a.GetAct(), "piece %d shares the act tag of the first", i)
		if a.GetShow() != nil {
			require.Equal(t, "alice", a.GetShow().GetMember().GetId(), "piece %d is shown to her", i)
			require.Equal(t, marchStatusRef, a.GetShow().GetCause(), "piece %d is the status's", i)
		}
	}
	require.Len(t, ids, 4, "each piece is its own act: four different ids")
	return tag
}

// Test 1: alice crosses the guard's sight (a walk of three cells pays no
// round), then waits; the Wait pays the round that wakes the guard, and in
// that verb his machine marches her.
func TestAcceptance_AGuardsOwnMachineMarchesAPlayerPieceByPiece(t *testing.T) {
	const run = "a-guard-marches-run"
	h, ctx := aGuardRun(t, run, 10)

	moved, err := h.handler.Move(ctx, &sessionpb.MoveRequest{Session: run, Member: "alice", Path: crossTheGuardsSight()})
	require.NoError(t, err)
	require.Equal(t, sessionpb.MovementStatus_MOVEMENT_STATUS_COMPLETED, moved.GetStatus(), "the short walk pays no round: %s", moved.GetStopReason())
	require.Empty(t, pieceActs(storyOf(ctx, t, h.story, run, "alice"), "alice"), "precondition: nothing is given before the round")

	live := watchActs(ctx, t, h, run, "alice", func() {
		_, waitErr := h.handler.Wait(ctx, &sessionpb.WaitRequest{Session: run, Member: "alice"})
		require.NoError(t, waitErr)
	})
	requireNothingRefused(t, live, "alice")
	tag := requireTheMarchTold(t, live)
	require.True(t, strings.HasPrefix(tag, "wait:"), "the Wait paid the round, so the pieces carry its act tag: %q", tag)
	requireCaughtUp(t, live, storyOf(ctx, t, h.story, run, "alice"), "alice")
}

// Test 3: a walk that pays its round on the sixth cell stops there, short of
// its end, where the status was given.
func TestAcceptance_AWalkStopsWhereAGuardsMachineMarchedIt(t *testing.T) {
	const run = "a-guard-marches-walk-run"
	h, ctx := aGuardRun(t, run, aliceMaxHP)
	path := append(crossTheGuardsSight(),
		&sessionpb.Position{X: -2, Y: 7}, &sessionpb.Position{X: -1, Y: 7}, &sessionpb.Position{X: 0, Y: 7},
		&sessionpb.Position{X: 0, Y: 8}, &sessionpb.Position{X: -1, Y: 8})
	var moved *sessionpb.MoveResponse
	live := watchActs(ctx, t, h, run, "alice", func() {
		var err error
		moved, err = h.handler.Move(ctx, &sessionpb.MoveRequest{Session: run, Member: "alice", Path: path})
		require.NoError(t, err)
	})
	requireNothingRefused(t, live, "alice")
	require.Less(t, len(moved.GetSteps()), len(path), "the walk stopped short of its end")
	require.Equal(t, sessionpb.MovementStatus_MOVEMENT_STATUS_STOPPED, moved.GetStatus())
	tag := requireTheMarchTold(t, live)
	require.True(t, strings.HasPrefix(tag, "move:"), "the Move paid the round: %q", tag)
}
