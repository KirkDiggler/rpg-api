package session_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
)

const clericPlayerID = "player-cleric"

// weighedScene is the gate of three with the seeded cleric's REAL Guidance
// standing on alice, and alice asked about the die on her guest claim to the
// captain: the roll waits on that line.
func weighedScene(t *testing.T) *castKeptUpScene {
	t.Helper()
	s := newCastKeptUpScene(t)
	_, err := sayTo(t, s.h, castKeptUpRun, "alice", staleAlicePlayer, gateOfThreeCaptain, gateOfThreeGuest)
	require.NoError(t, err, "alice says guest to the captain (DC 30: it misses)")
	require.NotNil(t, reactRow(s.aliceCtx, t, s.h, castKeptUpRun, "alice"), "precondition: alice is asked about the die")
	return s
}

// clericLinesAt is the speak options the cleric is offered at one speaker.
func clericLinesAt(t *testing.T, s *castKeptUpScene, speaker string) []*sessionpb.SpeakOption {
	t.Helper()
	var out []*sessionpb.SpeakOption
	for _, o := range speakRowOf(t, s.h, castKeptUpRun, s.cleric, clericPlayerID).GetSpeakOptions() {
		if o.GetMemberId() == speaker {
			out = append(out, o)
		}
	}
	return out
}

// TestAcceptance_ALineBeingWeighedIsNotOfferedToTheOtherMember: while alice's
// roll waits on guest, the cleric is not offered guest at the captain, and is
// offered his other lines.
func TestAcceptance_ALineBeingWeighedIsNotOfferedToTheOtherMember(t *testing.T) {
	s := weighedScene(t)
	lines := clericLinesAt(t, s, gateOfThreeCaptain)
	require.NotEmpty(t, lines, "the cleric is offered lines at the captain")
	ids := make([]string, 0, len(lines))
	for _, o := range lines {
		ids = append(ids, o.GetOptionId())
	}
	require.NotContains(t, ids, gateOfThreeGuest, "guest is being weighed")
	require.ElementsMatch(t, []string{"troupe", "sparring"}, ids, "his other lines are still offered")
}

// TestAcceptance_SayingALineBeingWeighedIsRefusedNotBroken: the cleric says
// guest anyway; the answer is a refusal with the sentence, never an internal
// error, nothing is delivered and no second question opens.
func TestAcceptance_SayingALineBeingWeighedIsRefusedNotBroken(t *testing.T) {
	s := weighedScene(t)
	lines := clericLinesAt(t, s, gateOfThreeCaptain)
	require.NotEmpty(t, lines, "the cleric is offered lines at the captain")
	revision := lines[0].GetRevision()
	question := reactRow(s.aliceCtx, t, s.h, castKeptUpRun, "alice")

	var err error
	acts := watchActs(s.clericCtx, t, s.h, castKeptUpRun, s.cleric, func() {
		_, err = s.h.handler.Speak(s.clericCtx, &sessionpb.SpeakRequest{
			Session: castKeptUpRun, Member: s.cleric,
			Target:   &sessionpb.SpeakRequest_MemberId{MemberId: gateOfThreeCaptain},
			OptionId: gateOfThreeGuest, Revision: revision,
		})
	})
	require.Error(t, err, "the cleric's guest is refused")
	require.Equal(t, codes.FailedPrecondition, status.Code(err), "a refusal, not a fault: %v", err)
	require.Contains(t, err.Error(), "is being weighed")
	require.Contains(t, err.Error(), "alice")
	for _, a := range acts {
		if sp := a.GetSpeech(); sp != nil {
			require.NotEqual(t, s.cleric, sp.GetSpeaker().GetId(), "nothing of the cleric's is delivered")
		}
	}
	require.Nil(t, reactRow(s.clericCtx, t, s.h, castKeptUpRun, s.cleric), "no second question opens")
	again := reactRow(s.aliceCtx, t, s.h, castKeptUpRun, "alice")
	require.NotNil(t, again)
	require.Equal(t, question.GetId(), again.GetId(), "alice's question is the same one")
}

// TestAcceptance_ALineWeighedFollowsItsOrdinaryRuleOnceAnswered: alice keeps
// her die; the miss lands; guest is gone for the cleric because tried-guest is
// noted, as it is for any miss, and his other lines are offered.
func TestAcceptance_ALineWeighedFollowsItsOrdinaryRuleOnceAnswered(t *testing.T) {
	s := weighedScene(t)
	question := reactRow(s.aliceCtx, t, s.h, castKeptUpRun, "alice")
	acts := watchActs(s.aliceCtx, t, s.h, castKeptUpRun, "alice", func() {
		_, err := s.h.handler.React(s.aliceCtx, &sessionpb.ReactRequest{
			Session: castKeptUpRun, Member: "alice", DeclarationId: question.GetId(),
			Choice: sessionpb.ReactChoice_REACT_CHOICE_HOLD,
		})
		require.NoError(t, err)
	})
	require.Len(t, checkedSpeechOf(acts, "alice"), 1, "the miss lands once")

	lines := clericLinesAt(t, s, gateOfThreeCaptain)
	require.NotEmpty(t, lines, "the cleric is offered lines at the captain")
	ids := make([]string, 0, len(lines))
	for _, o := range lines {
		ids = append(ids, o.GetOptionId())
	}
	require.ElementsMatch(t, []string{"troupe", "sparring"}, ids, "guest is gone by tried-guest, as for any miss")
}
