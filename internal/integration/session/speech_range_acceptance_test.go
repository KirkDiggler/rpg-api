package session_test

import (
	"bytes"
	"context"
	"os"
	"testing"

	"github.com/stretchr/testify/require"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
	storypb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha2"
	"github.com/KirkDiggler/rpg-api/internal/auth"
	"github.com/KirkDiggler/rpg-api/internal/entities"
	characterrepo "github.com/KirkDiggler/rpg-api/internal/repositories/character"
	"github.com/KirkDiggler/rpg-api/internal/sessionworld"
)

// admittedTopic is what a gate guard holds about a member he lets through
// (the-mad-king.yaml, rpg-project#928).
const admittedTopic = "admitted"

// TestAcceptance_AVouchFromJustInsideTheGateCarries is the operator's case
// on rpg-project#953 at each their own, the friend WALKED: alice is admitted,
// walks into the yard, and comes back to one step inside the open gate; bob,
// the straggler, comes up beside it. Her ordinary vouch to gate-1 now carries
// a short range through the open doorway, so gate-2 in the gatehouse catches
// it and recognizes bob too, and bob's walk through the gate succeeds.
func TestAcceptance_AVouchFromJustInsideTheGateCarries(t *testing.T) {
	const run = "vouch-inside-run"
	dice := &gateDice{}
	dice.face.Store(20)
	h := admittedWithBobOnTheRoadFrom(t, run, dice, eachTheirOwn(t, madKingRaw(t)))
	walk(t, h, run, []*sessionpb.Position{pbAt(-1, 8), besideTheGate(), pastTheGate(), pbAt(0, 5)}, "alice into the yard")
	bobUpToTheGate(t, h, run)
	back := walkAs(t, h, run, "alice", "player-alice", []*sessionpb.Position{pastTheGate()})
	require.Equal(t, sessionpb.MovementStatus_MOVEMENT_STATUS_COMPLETED, back.GetStatus(), "alice comes back to just inside the gate: %s", back.GetStopReason())
	require.False(t, holds(t, h, run, gateLoop, "bob", admittedTopic), "precondition: gate-2 does not know bob")

	_, err := sayTo(t, h, run, "alice", "player-alice", gatePosted, vouchLine)
	require.NoError(t, err, "alice vouches for bob from just inside the gate")
	require.True(t, holds(t, h, run, gatePosted, "bob", admittedTopic), "gate-1 recognizes bob")
	require.True(t, holds(t, h, run, gateLoop, "bob", admittedTopic), "gate-2, in the gatehouse, caught the vouch and recognizes him too")

	aside := walkAs(t, h, run, "alice", "player-alice", []*sessionpb.Position{pbAt(0, 5)})
	require.Equal(t, sessionpb.MovementStatus_MOVEMENT_STATUS_COMPLETED, aside.GetStatus(), "alice steps aside: %s", aside.GetStopReason())
	through := walkAs(t, h, run, "bob", "player-bob", []*sessionpb.Position{pastTheGate()})
	require.Equal(t, sessionpb.MovementStatus_MOVEMENT_STATUS_COMPLETED, through.GetStatus(), "vouched for, bob walks through: %s", through.GetStopReason())
}

// requireNothingRefused requires no act in acts to have gone out refused or
// undecoded: every beat the stream was sent, this build can spell.
func requireNothingRefused(t *testing.T, acts []*storypb.Act, whose string) {
	t.Helper()
	for _, a := range acts {
		require.False(t, a.GetRefused(), "%s: act %s (%s) went out refused: %s", whose, a.GetId(), a.GetAct(), a.GetRefusal())
	}
}

// TestAcceptance_StatusReadsThePartySharing is rpg-project#935's indicator
// read: GetStatus carries the run's sharing dial -- OWN for a site marked
// own, VIEW for one marked view and for the unmarked site (the default).
func TestAcceptance_StatusReadsThePartySharing(t *testing.T) {
	ctx := auth.WithPlayerID(context.Background(), "player-alice")
	for name, c := range map[string]struct {
		source func(t *testing.T) []byte
		want   sessionpb.PartySharing
	}{
		"own":      {func(t *testing.T) []byte { return eachTheirOwn(t, walledSeatsRaw(t)) }, sessionpb.PartySharing_PARTY_SHARING_OWN},
		"view":     {func(t *testing.T) []byte { return markedView(t, walledSeatsRaw(t)) }, sessionpb.PartySharing_PARTY_SHARING_VIEW},
		"unmarked": {walledSeatsRaw, sessionpb.PartySharing_PARTY_SHARING_VIEW},
	} {
		t.Run(name, func(t *testing.T) {
			h := newAcceptanceHarness(t)
			_, err := h.charRepo.Create(ctx, characterrepo.CreateInput{
				Character: &entities.Character{Data: armedFighter("alice", "player-alice")},
			})
			require.NoError(t, err)
			dungeon, err := sessionworld.Compile(c.source(t))
			require.NoError(t, err)
			h.launchAtStart(t, "status-run", dungeon.Spec, "alice")
			resp, err := h.handler.GetStatus(ctx, &sessionpb.GetStatusRequest{Session: "status-run"})
			require.NoError(t, err)
			require.Equal(t, c.want, resp.GetPartySharing())
		})
	}
}

// walledSeatsRaw is the smallest site in testdata (one room, one wall): the
// sharing dial is read off the run, so it needs no more than a launch.
func walledSeatsRaw(t *testing.T) []byte {
	t.Helper()
	raw, err := os.ReadFile("testdata/walled_seats.yaml") //nolint:gosec // repository fixture
	require.NoError(t, err)

	return raw
}

// markedView is source marked `party: { sharing: view }`.
func markedView(t *testing.T, source []byte) []byte {
	t.Helper()
	require.Equal(t, 1, bytes.Count(source, []byte("\nroom:")), "precondition: one root room key")
	return bytes.Replace(source, []byte("\nroom:"), []byte("\nparty:\n  sharing: view\nroom:"), 1)
}
