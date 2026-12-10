package session_test

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// rpg-project#1668: the watch-next mark, on a real manager. A Watch sent when no
// hand is open marks the seat instead of rolling; only the holder's own answer
// says so; the deal rolls the watch and clears the mark.
func TestWatchNext_OnlyTheMarkedSeatReadsItAndTheDealClearsIt(t *testing.T) {
	s := seatedCheatScene(t, "watch-next-run", nil, bystander)
	require.False(t, s.read("alice").GetWatchingNext(), "positive first: nothing is marked yet")

	s.move("alice", watchReq())
	require.True(t, s.read("alice").GetWatchingNext(), "the holder reads her own mark")
	require.False(t, s.read("bob").GetWatchingNext(), "another seat does not")
	require.False(t, s.read("carol").GetWatchingNext(), "nor a third")
	require.False(t, s.read(bystander).GetWatchingNext(), "nor a bystander in the run")

	s.dice.queue(20)
	s.move("alice", dealReq())
	require.False(t, s.read("alice").GetWatchingNext(), "the deal rolled the watch and the mark is gone")
}
