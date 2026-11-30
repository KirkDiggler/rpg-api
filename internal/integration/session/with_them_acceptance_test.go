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

// THE ONE WHO COMES AFTER IS OFFERED A LINE BECAUSE SOMEONE WAS LET THROUGH,
// OVER THE WIRE (rpg-project#989, slice 8k): the front gate's `with-them` line
// asks `requires: noted: { topic: admitted, about: anyone }`, so a creature is
// offered it only when the guard has noted that SOMEONE was let through. Built
// on stale_reply_acceptance_test.go; the toolkit's own scenes are
// front_gate_with_them_test.go at session v0.236.0.

const (
	frontGateWithThem    = "with-them"
	frontGateSparring    = "sparring"
	frontGateWithThemYes = "Go on, then. Keep up with your own next time."
)

func withThemPos(x, y int) *sessionpb.Position {
	return &sessionpb.Position{X: float64(x), Y: float64(y)}
}

// withThemToTheDoor is from the yard cell beside the guards, round them to the
// door and through it to the doorway.
func withThemToTheDoor() []*sessionpb.Position {
	return []*sessionpb.Position{withThemPos(-3, 9), withThemPos(-2, 8), withThemPos(-2, 7), withThemPos(-3, 7), withThemPos(-3, 6)}
}

// withThemLaunch launches the front gate for alice and bob at the file's own
// seats: both on the road, out of the guards' sight.
func withThemLaunch(t *testing.T, run string) *acceptanceHarness {
	t.Helper()
	ctx := auth.WithPlayerID(context.Background(), staleAlicePlayer)
	h := newAcceptanceHarness(t)
	for _, c := range []struct{ id, player string }{{"alice", staleAlicePlayer}, {"bob", staleBobPlayer}} {
		_, err := h.charRepo.Create(ctx, characterrepo.CreateInput{
			Character: &entities.Character{Data: armedFighter(c.id, c.player)},
		})
		require.NoError(t, err)
	}
	raw, err := os.ReadFile(frontGateSiteFile) //nolint:gosec // repository fixture
	require.NoError(t, err)
	dungeon, err := sessionworld.Compile(raw)
	require.NoError(t, err)
	out := h.launchAtStart(t, run, dungeon.Spec, "alice", "bob")
	require.Empty(t, out.Formed, "precondition: nobody fights")

	return h
}

// withThemAliceLetThrough is the scene up to her claim: bob stays on the road;
// alice walks into the yard and says `sparring` to gate-1, and it holds.
func withThemAliceLetThrough(t *testing.T, run string) *acceptanceHarness {
	t.Helper()
	h := withThemLaunch(t, run)
	walkMember(t, h, run, "alice", staleAlicePlayer, frontGateRoadToYard())
	require.Equal(t, spatial.Position{X: -4, Y: 9}, whereIs(t, h, run, "alice"), "alice stands beside both guards")
	_, err := sayTo(t, h, run, "alice", staleAlicePlayer, staleGuard, frontGateSparring)
	require.NoError(t, err, "alice says sparring to gate-1")
	require.Contains(t, linesOf(storyOf(auth.WithPlayerID(context.Background(), staleAlicePlayer), t, h.story, run, "alice"), staleGuard),
		"Through to the hall, then. Don’t dawdle.", "the claim holds: the guard lets her through")

	return h
}

// withThemOffered is whether member is offered line by gate-1 right now.
func withThemOffered(t *testing.T, h *acceptanceHarness, run, member, player string) bool {
	t.Helper()
	for _, o := range speakRowOf(t, h, run, member, player).GetSpeakOptions() {
		if o.GetMemberId() == staleGuard && o.GetOptionId() == frontGateWithThem && o.GetAvailable() {
			return true
		}
	}

	return false
}

// bobWalksUp walks bob from the road to the yard cell beside the guards
// (a hail stops the walk and it is walked on from there).
func bobWalksUp(t *testing.T, h *acceptanceHarness, run string) {
	t.Helper()
	road := frontGateRoadToYard()
	path := append(append([]*sessionpb.Position{}, road[:4]...), withThemPos(-5, 9))
	walkMember(t, h, run, "bob", staleBobPlayer, path)
	require.Equal(t, spatial.Position{X: -5, Y: 9}, whereIs(t, h, run, "bob"), "bob stands beside the guards")
}

// Test 1: nobody has been let through, so the line is not served.
func TestAcceptance_WithThemIsNotServedWhenNobodyWasLetThrough(t *testing.T) {
	const run = "with-them-nobody-run"
	h := staleReplyRun(t, run)
	require.False(t, withThemOffered(t, h, run, "alice", staleAlicePlayer), "alice is not offered with-them: nobody was let through")
	require.False(t, withThemOffered(t, h, run, "bob", staleBobPlayer), "bob is not offered with-them: nobody was let through")
}

// Test 2: someone else was let through, so the one who comes after is served
// the line and the one who was let through is not.
func TestAcceptance_TheOneWhoComesAfterIsServedWithThem(t *testing.T) {
	const run = "with-them-offer-run"
	h := withThemAliceLetThrough(t, run)
	bobWalksUp(t, h, run)

	require.True(t, withThemOffered(t, h, run, "bob", staleBobPlayer), "bob is offered with-them at gate-1")
	require.False(t, withThemOffered(t, h, run, "alice", staleAlicePlayer), "alice, who was let through, is not offered it")
}

// Test 3: they say it and are let through.
func TestAcceptance_TheOneWhoComesAfterSaysWithThemAndIsLetThrough(t *testing.T) {
	const run = "with-them-says-run"
	bobCtx := auth.WithPlayerID(context.Background(), staleBobPlayer)
	h := withThemAliceLetThrough(t, run)
	// alice goes into the hall first; she then stands one cell on from the doorway.
	walkMember(t, h, run, "alice", staleAlicePlayer, append(withThemToTheDoor(), withThemPos(-3, 5)))
	require.Equal(t, spatial.Position{X: -3, Y: 5}, whereIs(t, h, run, "alice"), "alice is in the hall")

	walkMember(t, h, run, "bob", staleBobPlayer, frontGateRoadToYard())
	require.True(t, withThemOffered(t, h, run, "bob", staleBobPlayer), "bob is offered the line")

	_, err := sayTo(t, h, run, "bob", staleBobPlayer, staleGuard, frontGateWithThem)
	require.NoError(t, err, "bob says with-them to gate-1")
	require.Contains(t, linesOf(storyOf(bobCtx, t, h.story, run, "bob"), staleGuard), frontGateWithThemYes, "the guard answers the claim that held")

	walkMember(t, h, run, "bob", staleBobPlayer, withThemToTheDoor())
	require.Equal(t, spatial.Position{X: -3, Y: 6}, whereIs(t, h, run, "bob"), "bob stands in the doorway")
}
