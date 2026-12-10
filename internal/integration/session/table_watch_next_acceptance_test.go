package session_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"

	storypb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha2"
)

// rpg-project#1668: the watch-next mark, on a real manager. A Watch sent when no
// hand is open marks the seat instead of rolling; only the holder's own answer
// says so; the deal rolls the watch and clears the mark.
func TestWatchNext_OnlyTheMarkedSeatReadsItAndTheDealClearsIt(t *testing.T) {
	s := seatedCheatScene(t, "watch-next-run", nil, bystander)
	require.False(t, s.read("alice").GetWatchingNext(), "positive first: nothing is marked yet")
	require.Nil(t, s.read("alice").GetHand(), "no hand is open")

	// alice's own move answer says it, and so does her read.
	before := map[string]int{}
	for _, who := range []string{"alice", "bob", "carol", bystander} {
		before[who] = len(stepsOfKind(s.story(who), storypb.TableStepKind_TABLE_STEP_KIND_WATCH_NEXT))
	}
	require.Zero(t, before["alice"], "positive first: nothing is marked in her story yet")
	answer := s.move("alice", watchReq())
	require.True(t, answer.GetWatchingNext(), "her TableMove answer carries the mark")
	require.True(t, s.read("alice").GetWatchingNext(), "the holder reads her own mark")
	require.False(t, s.read("bob").GetWatchingNext(), "another seat does not")
	require.False(t, s.read("carol").GetWatchingNext(), "nor a third")
	require.False(t, s.read(bystander).GetWatchingNext(), "nor a bystander in the run")

	// the marker's story has the mark's step, with no roll, total or move; no one else's does.
	marked := stepsOfKind(s.story("alice"), storypb.TableStepKind_TABLE_STEP_KIND_WATCH_NEXT)
	require.Len(t, marked, 1, "the marker is told her mark")
	require.Equal(t, "alice", marked[0].GetSeatMemberId())
	require.Nil(t, marked[0].GetRoll())
	require.Zero(t, marked[0].GetTotal())
	require.Empty(t, marked[0].GetMove())
	for _, who := range []string{"bob", "carol", bystander} {
		require.Empty(t, stepsOfKind(s.story(who), storypb.TableStepKind_TABLE_STEP_KIND_WATCH_NEXT), "%s is never told whose mark it is", who)
	}

	// no step's table, in any member's story, says whose seat is marked.
	for _, who := range []string{"alice", "bob", "carol", bystander} {
		steps := tableSteps(s.story(who))
		require.NotEmpty(t, steps, "positive first: %s's story holds table steps", who)
		for _, step := range steps {
			require.False(t, step.GetTable().GetWatchingNext(), "%s's story: a shared table never carries the mark", who)
		}
	}

	// a second watch is refused, in the toolkit's reason.
	err := s.moveErr("alice", watchReq())
	refusedAs(t, "a second watch", err, codes.FailedPrecondition, "already watching this hand")

	// the deal rolls the watch and clears the mark.
	s.dice.queue(20)
	s.move("alice", dealReq())
	table := s.read("alice")
	require.False(t, table.GetWatchingNext(), "the deal rolled the watch and the mark is gone")
	require.True(t, handSeatOf(t, table, "alice").GetWatching(), "her seat reads watching in the hand")
	require.False(t, handSeatOf(t, s.read("bob"), "alice").GetWatching(), "no other seat is told it")
}
