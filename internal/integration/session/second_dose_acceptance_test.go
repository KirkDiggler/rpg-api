package session_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
	storypb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha2"
)

// A SECOND DOSE STARTS OVER, AND A STATUS THAT ENDS AT A REST IS TOLD BY ITS
// OWN NAME, OVER THE WIRE (rpg-project#1575, story #1448): the session
// module's site testdata/a-second-giving-starts-over-walk.yaml is read from
// the pinned module as test data and played through the handlers. Sheets are
// saved and the site launched BEFORE the first door; after that only doors
// change state: Speak (lines), Activate, Rest. The helpers are
// status_over_the_wire_acceptance_test.go's.

const (
	doseSite    = "a-second-giving-starts-over-walk"
	strongTonic = "Bull's strength · Bull's tonic"
	hardTonic   = "Stone skin · Stone tonic"
	oakWords    = "Your arms feel like oak."
	// another shown sentence of the kind a member's stream carries.
	dosePassing = "You receive: Bull's tonic."
)

// Test 1. A second "strong" tonic while the status is held is not refused: it
// is gone from the inventory and the user is shown the words twice.
func TestAcceptance_ASecondStrongTonicWhileHeldStartsOverAndShowsTheWordsAgain(t *testing.T) {
	s := newStatusScene(t, doseSite, []string{"alice", "bob"})
	s.say("alice", "give-bulls-tonic")
	s.say("alice", "give-bulls-tonic-again")
	s.say("bob", "give-bulls-tonic")
	require.Len(t, s.items("alice", "Bull's tonic"), 2, "two tonics before")

	require.NoError(t, s.activateErr("alice", strongTonic))
	require.Len(t, s.held("alice", bullStrength), 1, "the status is held")
	require.Len(t, s.items("alice", "Bull's tonic"), 1, "the first tonic is gone")
	require.Equal(t, 1, countOf(s.shown("alice"), oakWords), "the words once after the first")

	// A FRESH declaration, read after the status is held.
	require.NoError(t, s.activateErr("alice", strongTonic), "the second is not refused")
	require.Len(t, s.held("alice", bullStrength), 1, "still held once")
	require.Empty(t, s.items("alice", "Bull's tonic"), "the second tonic is gone from the inventory")

	require.Equal(t, 2, countOf(s.shown("alice"), oakWords), "the user is shown the words exactly twice")
	// bob: the same reader counted another shown sentence first.
	require.Equal(t, 1, countOf(s.shown("bob"), dosePassing), "bob's stream carries his own receipt")
	require.Equal(t, 0, countOf(s.shown("bob"), oakWords), "and the words zero times")
}

// Test 2. The status that says `ignored`: its second tonic is refused with
// the exact text, and is not spent.
func TestAcceptance_AnIgnoredStatusSecondTonicIsRefusedWithItsSentence(t *testing.T) {
	s := newStatusScene(t, doseSite, []string{"alice"})
	s.say("alice", "give-stone-tonic")
	s.say("alice", "give-stone-tonic-again")
	require.Len(t, s.items("alice", "Stone tonic"), 2, "two tonics before")

	require.NoError(t, s.activateErr("alice", hardTonic))
	require.Len(t, s.held("alice", "Stone skin"), 1, "the status is held")
	left := s.items("alice", "Stone tonic")
	require.Len(t, left, 1, "the first tonic is gone")
	require.Contains(t, left[0].GetStatLine(), "1 of 1 charges")

	d := s.row("alice", hardTonic)
	require.NotNil(t, d, "the second tonic is offered")
	_, err := s.h.handler.Activate(s.ctx("alice"), &sessionpb.ActivateRequest{
		Session: statusRun, Member: "alice", DeclarationId: d.GetId(),
	})
	require.Error(t, err)
	st, ok := status.FromError(err)
	require.True(t, ok, "a refusal is a status error")
	require.Equal(t, codes.FailedPrecondition, st.Code())
	require.Equal(t, "Already holding Stone skin.", st.Message())

	after := s.items("alice", "Stone tonic")
	require.Len(t, after, 1, "the tonic is still in the inventory, by the reader that showed the first gone")
	require.Contains(t, after[0].GetStatLine(), "1 of 1 charges", "with its charge")
}

// Test 3. A short rest ends the status once, told by its own name with the
// reason "rested".
func TestAcceptance_AShortRestTellsTheEndedStatusOnceByItsName(t *testing.T) {
	s := newStatusScene(t, doseSite, []string{"alice", "bob"})
	s.say("alice", "bull-me")
	require.Len(t, s.held("alice", bullStrength), 1, "a line gave the status")
	before := map[string]int{}
	for _, member := range []string{"alice", "bob"} {
		story := storyOf(s.ctx(member), t, s.h.story, statusRun, member)
		if len(story) > 0 {
			require.True(t, story[len(story)-1].GetRunEnd())
		}
		before[member] = len(story)
	}

	_, err := s.h.handler.Rest(s.ctx("alice"), &sessionpb.RestRequest{
		Session: statusRun, Member: "alice", Kind: sessionpb.RestKind_REST_KIND_SHORT,
	})
	require.NoError(t, err)
	for _, member := range []string{"alice", "bob"} {
		story := storyOf(s.ctx(member), t, s.h.story, statusRun, member)
		require.Greater(t, len(story), before[member])
		require.True(t, story[len(story)-1].GetRunEnd())
		var rest, removal *storypb.Act
		restAt, removalAt := -1, -1
		for i, a := range story[before[member]:] {
			require.False(t, a.GetRefused())
			if a.GetRest() != nil {
				require.Nil(t, rest)
				rest, restAt = a, i
			}
			if c := a.GetState().GetCondition(); c != nil && c.GetName() == bullStrength {
				require.Nil(t, removal)
				removal, removalAt = a, i
			}
		}
		require.NotNil(t, rest, member)
		require.NotNil(t, removal, member)
		require.Less(t, restAt, removalAt)
		require.Equal(t, "alice", rest.GetRest().GetBy().GetId())
		require.Equal(t, "short", rest.GetRest().GetKind())
		require.Equal(t, rest.GetId(), removal.GetId())
		require.Equal(t, rest.GetAct(), removal.GetAct())
		require.False(t, rest.GetRunEnd())
		require.True(t, removal.GetRunEnd())
		require.Equal(t, "alice", removal.GetState().GetParty().GetId())
		require.Equal(t, "rested", removal.GetState().GetCondition().GetReason())
		if member == "alice" {
			require.Equal(t, int32(40), rest.GetRest().GetHitPoints())
			require.Zero(t, rest.GetRest().GetHitPointsRestored())
			require.Zero(t, rest.GetRest().GetHitDiceSpent())
			require.Zero(t, rest.GetRest().GetHitDiceReturned())
			require.Equal(t, int32(3), rest.GetRest().GetHitDiceRemaining())
			require.Empty(t, rest.GetRest().GetResourcesRefilled())
			require.Nil(t, rest.GetRest().GetRoll())
		}
	}

	var lifted []*storypb.ConditionLifted
	for _, a := range storyOf(s.ctx("alice"), t, s.h.story, statusRun, "alice") {
		if c := a.GetState().GetCondition(); c != nil {
			lifted = append(lifted, c)
		}
	}
	t.Logf("condition-removed entries: %v", lifted)
	require.Len(t, lifted, 1, "exactly one condition-removed entry")
	require.Equal(t, bullStrength, lifted[0].GetName())
	require.Equal(t, "rested", lifted[0].GetReason())

	named := 0
	for _, c := range lifted { // the same reader and list that returned the one entry
		if c.GetName() == "Linked effects" {
			named++
		}
	}
	require.Equal(t, 0, named, "none is named Linked effects")
	require.Empty(t, s.held("alice", bullStrength), "and the status is no longer held")
}
