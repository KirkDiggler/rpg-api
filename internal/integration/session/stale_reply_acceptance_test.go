package session_test

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/KirkDiggler/rpg-toolkit/tools/spatial"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
	"github.com/KirkDiggler/rpg-api/internal/auth"
	"github.com/KirkDiggler/rpg-api/internal/entities"
	characterrepo "github.com/KirkDiggler/rpg-api/internal/repositories/character"
	"github.com/KirkDiggler/rpg-api/internal/sessionworld"
)

// A STALE REPLY IS REFUSED, OVER THE WIRE (rpg-project#989, slice 8c): a line
// said to a creature is offered at a revision made from what that creature has
// noted about the asker, conversation or not. A reply that carries another is
// refused before anything is rolled, with the sentence a player is shown. Built
// on going_quietly_acceptance_test.go (the front gate, a line said, a move
// refused) and march_together_acceptance_test.go (two players seated, each
// one's story read). The toolkit's own test is front_gate_stale_test.go at
// session v0.235.0.

const (
	staleReplySentence = "They see you differently than when you looked; look again."
	staleAlicePlayer   = "player-alice"
	staleBobPlayer     = "player-bob"
	staleGuard         = "gate-1"
)

// staleReplyRun launches the front gate for alice and bob, both beside the
// guards, and returns the harness.
func staleReplyRun(t *testing.T, run string) *acceptanceHarness {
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

	// Alice to the yard cell beside both guards, bob to the one before it.
	road := frontGateRoadToYard()
	walkMember(t, h, run, "alice", staleAlicePlayer, road)
	walkMember(t, h, run, "bob", staleBobPlayer, road[:len(road)-1])
	require.Equal(t, spatial.Position{X: -4, Y: 9}, whereIs(t, h, run, "alice"), "alice stands beside both guards")
	require.Equal(t, spatial.Position{X: -5, Y: 10}, whereIs(t, h, run, "bob"), "bob stands beside them too")

	return h
}

// walkMember walks member along path, clicked again each time a hail stops it
// short (a hail is how a guard stops a walk within two cells of him).
func walkMember(t *testing.T, h *acceptanceHarness, run, member, player string, path []*sessionpb.Position) {
	t.Helper()
	ctx := auth.WithPlayerID(context.Background(), player)
	for range path {
		moved, err := h.handler.Move(ctx, &sessionpb.MoveRequest{Session: run, Member: member, Path: path})
		require.NoError(t, err)
		if moved.GetStatus() == sessionpb.MovementStatus_MOVEMENT_STATUS_COMPLETED {
			return
		}
		require.Equal(t, sessionpb.MovementStatus_MOVEMENT_STATUS_STOPPED, moved.GetStatus(), moved.GetStopReason())
		require.Empty(t, moved.GetStopReason(), "only a hail stops this walk")
		require.NotEmpty(t, moved.GetSteps(), "a hail lands after at least a step")
		path = path[len(moved.GetSteps()):]
	}
	require.FailNow(t, "the walk never completed")
}

// readLine is the row member is offered now for one line said to target: what
// a client reads off its menu and keeps.
func readLine(t *testing.T, h *acceptanceHarness, run, member, player, target, option string) *sessionpb.SpeakOption {
	t.Helper()
	for _, o := range speakRowOf(t, h, run, member, player).GetSpeakOptions() {
		if o.GetMemberId() == target && o.GetOptionId() == option {
			return o
		}
	}
	require.FailNowf(t, "line not listed", "%s has no %q for %s", member, option, target)

	return nil
}

// sendReply sends a kept reply at the revision it was read at.
func sendReply(ctx context.Context, h *acceptanceHarness, run, member string, kept *sessionpb.SpeakOption, revision uint64) error {
	_, err := h.handler.Speak(ctx, &sessionpb.SpeakRequest{
		Session: run, Member: member, Target: &sessionpb.SpeakRequest_MemberId{MemberId: kept.GetMemberId()},
		OptionId: kept.GetOptionId(), Revision: revision,
	})

	return err
}

// TestAcceptance_AReplyIsRefusedWhenTheyNowSeeYouDifferently: alice reads her
// lines at gate-1 and keeps troupe with its revision (every line said to a
// guard carries one, none carries an interaction); bob fails guest to gate-1;
// alice's kept reply is ABORTED with the sentence, nothing is spent (her story
// gains no act, a step of hers succeeds, she is not held).
func TestAcceptance_AReplyIsRefusedWhenTheyNowSeeYouDifferently(t *testing.T) {
	const run = "stale-reply-run"
	aliceCtx := auth.WithPlayerID(context.Background(), staleAlicePlayer)
	h := staleReplyRun(t, run)

	var kept *sessionpb.SpeakOption
	for _, o := range speakRowOf(t, h, run, "alice", staleAlicePlayer).GetSpeakOptions() {
		if o.GetMemberId() == staleGuard || o.GetMemberId() == "gate-2" {
			require.NotZero(t, o.GetRevision(), "%s to %s: a line said to a creature always has a revision", o.GetOptionId(), o.GetMemberId())
			require.Empty(t, o.GetInteractionId(), "%s to %s: no conversation to read", o.GetOptionId(), o.GetMemberId())
		}
		if o.GetMemberId() == staleGuard && o.GetOptionId() == frontGateTroupe {
			kept = o
		}
	}
	require.NotNil(t, kept, "alice is offered troupe at gate-1")

	_, err := sayTo(t, h, run, "bob", staleBobPlayer, staleGuard, frontGateGuest)
	require.NoError(t, err, "bob says guest to gate-1 (DC 30: it fails)")

	toldBefore := len(storyOf(aliceCtx, t, h.story, run, "alice"))
	err = sendReply(aliceCtx, h, run, "alice", kept, kept.GetRevision())
	st, ok := status.FromError(err)
	require.True(t, ok, "a refused reply is a gRPC status: %v", err)
	require.Equal(t, codes.Aborted, st.Code())
	require.True(t, strings.HasSuffix(st.Message(), staleReplySentence), "the message ends with the sentence: %q", st.Message())
	require.Equal(t, "speak: "+staleReplySentence, st.Message(),
		"the whole text: the verb in front is added below the handler; a change of the prefix is decided, not silent")
	require.Len(t, storyOf(aliceCtx, t, h.story, run, "alice"), toldBefore, "she was told nothing new")

	before := whereIs(t, h, run, "alice")
	_, err = h.handler.Move(aliceCtx, &sessionpb.MoveRequest{
		Session: run, Member: "alice", Path: []*sessionpb.Position{{X: before.X + 1, Y: before.Y}},
	})
	require.NoError(t, err, "nothing was rolled, so she is not held")
	require.NotEqual(t, before, whereIs(t, h, run, "alice"), "she has moved")
}

// TestAcceptance_LookedAgainAReplyIsAsThingsAreNow: after the refusal alice
// reads her lines again, troupe is offered at another revision, she sends it,
// it fails, and her step is refused: she is Held.
func TestAcceptance_LookedAgainAReplyIsAsThingsAreNow(t *testing.T) {
	const run = "stale-reply-look-again-run"
	aliceCtx := auth.WithPlayerID(context.Background(), staleAlicePlayer)
	h := staleReplyRun(t, run)

	kept := readLine(t, h, run, "alice", staleAlicePlayer, staleGuard, frontGateTroupe)
	_, err := sayTo(t, h, run, "bob", staleBobPlayer, staleGuard, frontGateGuest)
	require.NoError(t, err, "bob says guest to gate-1 (DC 30: it fails)")
	err = sendReply(aliceCtx, h, run, "alice", kept, kept.GetRevision())
	require.Equal(t, codes.Aborted, status.Code(err), "the kept reply is stale")

	again := readLine(t, h, run, "alice", staleAlicePlayer, staleGuard, frontGateTroupe)
	require.NotEqual(t, kept.GetRevision(), again.GetRevision(), "it is offered at what is true now")
	require.NoError(t, sendReply(aliceCtx, h, run, "alice", again, again.GetRevision()),
		"the reply at the revision it was offered is taken (DC 30: it fails)")

	here := whereIs(t, h, run, "alice")
	requireMoveRefused(aliceCtx, t, h, run, &sessionpb.Position{X: here.X + 1, Y: here.Y}, heldMarchedSentence)
}
