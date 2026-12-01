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

// THE GATE OF THREE PLAYS OVER THE WIRE (rpg-project#989, slice 8t): the
// castle's gate, cut small onto a site of its own, played through the
// handlers. ONE scene, to show the pieces are connected: a line's note heard
// by those who caught its words, and a creature's second routine giving on
// entering its states. The engine's own scenes are gate_of_three_test.go at
// session v0.237.0. Built on stale_reply_acceptance_test.go.

const (
	gateOfThreeSiteFile = "testdata/the-gate-of-three.yaml"
	gateOfThreeCaptain  = "captain"
	gateOfThreeGuest    = "guest"
)

// gateOfThreeOffered is whether member is offered line by speaker right now.
func gateOfThreeOffered(t *testing.T, h *acceptanceHarness, run, member, player, speaker, line string) bool {
	t.Helper()
	for _, o := range speakRowOf(t, h, run, member, player).GetSpeakOptions() {
		if o.GetMemberId() == speaker && o.GetOptionId() == line && o.GetAvailable() {
			return true
		}
	}

	return false
}

// TestAcceptance_TwoFalseClaimsAtTwoSpeakersHoldHer: alice walks up (hailed on
// the way), fails troupe at gate-1, and nobody at the gate serves troupe to
// her any more (gate-2 and the captain caught the words); she fails guest at
// the captain, and her step is refused: the gate's second routine gave Held.
func TestAcceptance_TwoFalseClaimsAtTwoSpeakersHoldHer(t *testing.T) {
	const run = "gate-of-three-false-claims-run"
	ctx := auth.WithPlayerID(context.Background(), staleAlicePlayer)
	h := newAcceptanceHarness(t)
	_, err := h.charRepo.Create(ctx, characterrepo.CreateInput{
		Character: &entities.Character{Data: armedFighter("alice", staleAlicePlayer)},
	})
	require.NoError(t, err)
	raw, err := os.ReadFile(gateOfThreeSiteFile) //nolint:gosec // repository fixture
	require.NoError(t, err)
	dungeon, err := sessionworld.Compile(raw)
	require.NoError(t, err)
	out := h.launchAtStart(t, run, dungeon.Spec, "alice")
	require.Empty(t, out.Formed, "precondition: nobody fights")

	walkMember(t, h, run, "alice", staleAlicePlayer, frontGateRoadToYard())
	require.Equal(t, spatial.Position{X: -4, Y: 9}, whereIs(t, h, run, "alice"), "alice stands in the yard")
	for _, speaker := range []string{staleGuard, "gate-2"} {
		require.True(t, gateOfThreeOffered(t, h, run, "alice", staleAlicePlayer, speaker, frontGateTroupe),
			"precondition: %s serves troupe to her", speaker)
	}

	_, err = sayTo(t, h, run, "alice", staleAlicePlayer, staleGuard, frontGateTroupe)
	require.NoError(t, err, "alice says troupe to gate-1 (DC 30: it fails)")
	for _, speaker := range []string{staleGuard, "gate-2", gateOfThreeCaptain} {
		require.False(t, gateOfThreeOffered(t, h, run, "alice", staleAlicePlayer, speaker, frontGateTroupe),
			"%s no longer serves troupe to her: the note was heard", speaker)
	}

	_, err = sayTo(t, h, run, "alice", staleAlicePlayer, gateOfThreeCaptain, gateOfThreeGuest)
	require.NoError(t, err, "alice says guest to the captain (DC 30: it fails)")
	here := whereIs(t, h, run, "alice")
	requireMoveRefused(ctx, t, h, run, &sessionpb.Position{X: here.X + 1, Y: here.Y}, heldMarchedSentence)
}
