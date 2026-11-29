package session_test

import (
	"context"
	"os"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/KirkDiggler/rpg-toolkit/tools/spatial"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
	storypb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha2"
	"github.com/KirkDiggler/rpg-api/internal/auth"
	"github.com/KirkDiggler/rpg-api/internal/entities"
	characterrepo "github.com/KirkDiggler/rpg-api/internal/repositories/character"
	"github.com/KirkDiggler/rpg-api/internal/sessionworld"
)

// GOING QUIETLY MARCHES THE HELD INSIDE THE LINE, OVER THE WIRE
// (rpg-project#989, slice 7l): on the front gate in the new pieces, a held
// player who says "We'll come quietly." is marched to the cells by the verb
// that said it, with no Wait, and walks on in the cells. Built on
// hold_ends_on_relocation_acceptance_test.go (a refused step, the pieces of a
// march) and gate_direction_acceptance_test.go (a walk that a hail stops).
// The site is the toolkit's own (session module testdata/the-front-gate-walk.yaml).

const (
	frontGateSiteFile = "testdata/the-front-gate.yaml"
	frontGateGuest    = "guest"
	frontGateTroupe   = "troupe"
	frontGateQuietly  = "come-quietly"
)

// frontGateCellsRows is region-cells of the site: axial row r to its q range.
var frontGateCellsRows = map[int][2]int{13: {-10, -7}, 14: {-11, -8}}

// frontGateRoadToYard walks from the road, through the gap in the wall, to the
// yard cell beside both guards.
func frontGateRoadToYard() []*sessionpb.Position {
	return []*sessionpb.Position{{X: -8, Y: 11}, {X: -7, Y: 11}, {X: -6, Y: 11}, {X: -5, Y: 10}, {X: -4, Y: 9}}
}

// TestAcceptance_GoingQuietlyMarchesTheHeldInsideTheLine: alice fails two
// claims to gate-1 and is held (her step is refused); she says come-quietly
// and, with no Wait and no other verb, the verb itself gave her the fade out,
// the words, her own relocation (both ends) and the fade in, under its own
// act tag; a step in the cells then succeeds.
func TestAcceptance_GoingQuietlyMarchesTheHeldInsideTheLine(t *testing.T) {
	const run = "going-quietly-run"
	ctx := auth.WithPlayerID(context.Background(), statusPlayer)
	h := newAcceptanceHarness(t)
	_, err := h.charRepo.Create(ctx, characterrepo.CreateInput{
		Character: &entities.Character{Data: armedFighter("alice", statusPlayer)},
	})
	require.NoError(t, err)
	raw, err := os.ReadFile(frontGateSiteFile) //nolint:gosec // repository fixture
	require.NoError(t, err)
	dungeon, err := sessionworld.Compile(raw)
	require.NoError(t, err)
	out := h.launchAtStart(t, run, dungeon.Spec, "alice")
	require.Empty(t, out.Formed, "precondition: nobody fights")

	walkThroughHails(ctx, t, h, run, frontGateRoadToYard())
	require.Equal(t, spatial.Position{X: -4, Y: 9}, whereIs(t, h, run, "alice"), "alice stands beside both guards")

	for _, claim := range []string{frontGateGuest, frontGateTroupe} {
		_, sayErr := sayTo(t, h, run, "alice", statusPlayer, "gate-1", claim)
		require.NoError(t, sayErr, "alice says %s (DC 30, every d20 a 20: it fails)", claim)
	}
	requireMoveRefused(ctx, t, h, run, &sessionpb.Position{X: -3, Y: 9}, heldMarchedSentence)

	_, err = sayTo(t, h, run, "alice", statusPlayer, "gate-1", frontGateQuietly)
	require.NoError(t, err, "alice goes quietly")

	// No Wait, no other verb: the march is in the acts the line gave.
	mine := pieceActs(storyOf(ctx, t, h.story, run, "alice"), "alice")
	require.Len(t, mine, 4, "four pieces reach alice from the one verb: %v", mine)
	require.Equal(t, storypb.ShowKind_SHOW_KIND_FADE_OUT, mine[0].GetShow().GetShow())
	require.Equal(t, storypb.ShowKind_SHOW_KIND_WORDS, mine[1].GetShow().GetShow())
	require.Equal(t, marchWordsText, mine[1].GetShow().GetWords())
	require.NotNil(t, mine[2].GetRelocate(), "the third piece is her relocation")
	require.Equal(t, "alice", mine[2].GetRelocate().GetMover().GetId())
	require.Equal(t, storypb.RelocateEnd_RELOCATE_END_BOTH, mine[2].GetRelocate().GetEnd())
	require.Equal(t, storypb.ShowKind_SHOW_KIND_FADE_IN, mine[3].GetShow().GetShow())
	ids := map[string]bool{}
	for i, a := range mine {
		ids[a.GetId()] = true
		require.NotEmpty(t, a.GetAct(), "piece %d carries the tag of the verb that said the line", i)
		require.Equal(t, mine[0].GetAct(), a.GetAct(), "piece %d shares the act tag of the come-quietly verb", i)
	}
	require.Len(t, ids, 4, "four different ids")

	to := oneStepInFrontGateCells(t, h, run, "alice")
	before := whereIs(t, h, run, "alice")
	_, err = h.handler.Move(ctx, &sessionpb.MoveRequest{Session: run, Member: "alice", Path: []*sessionpb.Position{to}})
	require.NoError(t, err, "the relocation freed her: she walks in the cells")
	require.NotEqual(t, before, whereIs(t, h, run, "alice"), "she has moved")
}

// walkThroughHails walks alice along path, clicked again each time a hail
// stops it short with no reason given (a hail is how a guard stops a walk
// within two cells of him), and requires every step taken.
func walkThroughHails(ctx context.Context, t *testing.T, h *acceptanceHarness, run string, path []*sessionpb.Position) {
	t.Helper()
	for range path {
		moved, err := h.handler.Move(ctx, &sessionpb.MoveRequest{Session: run, Member: "alice", Path: path})
		require.NoError(t, err)
		if moved.GetStatus() == sessionpb.MovementStatus_MOVEMENT_STATUS_COMPLETED {
			return
		}
		require.Equal(t, sessionpb.MovementStatus_MOVEMENT_STATUS_STOPPED, moved.GetStatus(), moved.GetStopReason())
		require.Empty(t, moved.GetStopReason(), "only a hail stops this walk")
		require.NotEmpty(t, moved.GetSteps(), "a hail lands after at least a step")
		require.Less(t, len(moved.GetSteps()), len(path))
		path = path[len(moved.GetSteps()):]
	}
	require.FailNow(t, "the walk never completed")
}

// oneStepInFrontGateCells is a position beside where member stands that is a
// cell of the front gate's cells region.
func oneStepInFrontGateCells(t *testing.T, h *acceptanceHarness, run, member string) *sessionpb.Position {
	t.Helper()
	in := func(q, r int) bool {
		span, ok := frontGateCellsRows[r]
		return ok && q >= span[0] && q <= span[1]
	}
	here := whereIs(t, h, run, member)
	require.Truef(t, in(int(here.X), int(here.Y)), "precondition: %s stands in the cells, at %v", member, here)
	for _, d := range [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}, {1, -1}, {-1, 1}} {
		q, r := int(here.X)+d[0], int(here.Y)+d[1]
		if in(q, r) {
			return &sessionpb.Position{X: float64(q), Y: float64(r)}
		}
	}
	require.FailNow(t, "no neighboring cell in the cells")
	return nil
}
