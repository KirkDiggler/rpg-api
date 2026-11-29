package session_test

import (
	"context"
	"os"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
	storypb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha2"
	"github.com/KirkDiggler/rpg-api/internal/auth"
	"github.com/KirkDiggler/rpg-api/internal/entities"
	characterrepo "github.com/KirkDiggler/rpg-api/internal/repositories/character"
	"github.com/KirkDiggler/rpg-api/internal/sessionworld"
)

// A HOLD THAT ENDS ON A RELOCATION, OVER THE WIRE (rpg-project#989, slice 7f):
// a status written `ends_on: relocated` ends when its holder is set down
// elsewhere; one not written so keeps holding. Built on
// status_pieces_acceptance_test.go (launch, say, watch, story) and
// held_acceptance_test.go (the handler's own Move and what a refusal is).
// The site is the toolkit's own (session module testdata/held-then-marched-walk.yaml).

const (
	heldMarchedSiteFile = "testdata/held-then-marched.yaml"
	heldMarchedHeldLine = "hold"
	heldMarchedFastLine = "hold-fast"
	heldMarchedSentence = "You are Held; you cannot move."
	heldFastSentence    = "You are Held fast; you cannot move."
)

// cellsRegionRows is region-cells of the site: axial row r to its q range.
var cellsRegionRows = map[int][2]int{7: {-7, 0}, 8: {-8, 0}, 9: {-8, -1}, 10: {-9, -1}}

func inCells(q, r int) bool {
	span, ok := cellsRegionRows[r]
	return ok && q >= span[0] && q <= span[1]
}

// oneStepInCells is a position beside where member stands that is a cell of
// the cells region.
func oneStepInCells(t *testing.T, h *acceptanceHarness, run, member string) *sessionpb.Position {
	t.Helper()
	here := whereIs(t, h, run, member)
	require.Truef(t, inCells(int(here.X), int(here.Y)), "precondition: %s stands in the cells, at %v", member, here)
	for _, d := range [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}, {1, -1}, {-1, 1}} {
		q, r := int(here.X)+d[0], int(here.Y)+d[1]
		if inCells(q, r) {
			return &sessionpb.Position{X: float64(q), Y: float64(r)}
		}
	}
	require.FailNow(t, "no neighboring cell in the cells")
	return nil
}

func heldMarchedRun(t *testing.T, run string) (*acceptanceHarness, context.Context) {
	t.Helper()
	ctx := auth.WithPlayerID(context.Background(), statusPlayer)
	h := newAcceptanceHarness(t)
	_, err := h.charRepo.Create(ctx, characterrepo.CreateInput{
		Character: &entities.Character{Data: armedFighter("alice", statusPlayer)},
	})
	require.NoError(t, err)
	raw, err := os.ReadFile(heldMarchedSiteFile) //nolint:gosec // repository fixture
	require.NoError(t, err)
	dungeon, err := sessionworld.Compile(raw)
	require.NoError(t, err)
	out := h.launchAtStart(t, run, dungeon.Spec, "alice")
	require.Empty(t, out.Formed, "precondition: nobody fights")
	return h, ctx
}

func requireMoveRefused(ctx context.Context, t *testing.T, h *acceptanceHarness, run string, to *sessionpb.Position, sentence string) {
	t.Helper()
	before := whereIs(t, h, run, "alice")
	_, err := h.handler.Move(ctx, &sessionpb.MoveRequest{Session: run, Member: "alice", Path: []*sessionpb.Position{to}})
	st, ok := status.FromError(err)
	require.True(t, ok, "a refused step is a gRPC status: %v", err)
	require.Equal(t, codes.FailedPrecondition, st.Code())
	require.Equal(t, sentence, st.Message())
	require.Equal(t, before, whereIs(t, h, run, "alice"), "she has not moved")
}

// TestAcceptance_AHeldPlayerWhoIsMarchedIsFreeToWalk: held, her step is
// refused; marched to the cells, her story holds fade out, the words, her own
// relocation (both ends) and fade in, and her step in the cells succeeds.
func TestAcceptance_AHeldPlayerWhoIsMarchedIsFreeToWalk(t *testing.T) {
	const run = "held-marched-run"
	h, ctx := heldMarchedRun(t, run)
	start := whereIs(t, h, run, "alice")
	_, err := sayTo(t, h, run, "alice", statusPlayer, "warden", heldMarchedHeldLine)
	require.NoError(t, err, "alice is held")
	requireMoveRefused(ctx, t, h, run, &sessionpb.Position{X: start.X + 1, Y: start.Y}, heldMarchedSentence)

	_, err = sayTo(t, h, run, "alice", statusPlayer, "warden", marchLine)
	require.NoError(t, err, "alice is marched")
	mine := pieceActs(storyOf(ctx, t, h.story, run, "alice"), "alice")
	require.Len(t, mine, 4, "four pieces reach alice: %v", mine)
	require.Equal(t, storypb.ShowKind_SHOW_KIND_FADE_OUT, mine[0].GetShow().GetShow())
	require.Equal(t, storypb.ShowKind_SHOW_KIND_WORDS, mine[1].GetShow().GetShow())
	require.Equal(t, marchWordsText, mine[1].GetShow().GetWords())
	require.NotNil(t, mine[2].GetRelocate(), "the third piece is her relocation")
	require.Equal(t, storypb.RelocateEnd_RELOCATE_END_BOTH, mine[2].GetRelocate().GetEnd())
	require.Equal(t, storypb.ShowKind_SHOW_KIND_FADE_IN, mine[3].GetShow().GetShow())

	to := oneStepInCells(t, h, run, "alice")
	before := whereIs(t, h, run, "alice")
	_, err = h.handler.Move(ctx, &sessionpb.MoveRequest{Session: run, Member: "alice", Path: []*sessionpb.Position{to}})
	require.NoError(t, err, "the relocation freed her: she walks in the cells")
	require.NotEqual(t, before, whereIs(t, h, run, "alice"), "she has moved")
}

// TestAcceptance_AHoldNotWrittenToEndOnARelocationStays: held fast, then
// marched, her step in the cells is still refused, naming Held fast.
func TestAcceptance_AHoldNotWrittenToEndOnARelocationStays(t *testing.T) {
	const run = "held-fast-marched-run"
	h, ctx := heldMarchedRun(t, run)
	_, err := sayTo(t, h, run, "alice", statusPlayer, "warden", heldMarchedFastLine)
	require.NoError(t, err, "alice is held fast")
	_, err = sayTo(t, h, run, "alice", statusPlayer, "warden", marchLine)
	require.NoError(t, err, "alice is marched")
	requireMoveRefused(ctx, t, h, run, oneStepInCells(t, h, run, "alice"), heldFastSentence)
}
