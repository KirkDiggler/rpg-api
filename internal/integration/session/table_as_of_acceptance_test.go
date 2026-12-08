package session_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
	storypb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha2"
)

// TestAcceptance_AsOfRidesOnlyThePerViewerAnswers (rpg-project#1620 S12a):
// a real table move is answered with the server's now, a tables read is
// answered with it, and the step that same move tells the whole table carries
// neither as_of nor offers. No answer anywhere carries offers.
func TestAcceptance_AsOfRidesOnlyThePerViewerAnswers(t *testing.T) {
	s := newCheatScene(t, "run-as-of", nil)
	now := s.h.clock.Now()

	var moved *storypb.GameTable
	streams := s.watchEach(func() {
		moved = s.move("alice", rollReq())
	})

	// Positive first: the per-viewer answers do carry the server's now.
	require.NotNil(t, moved.GetAsOf(), "the move's answer says when the server built it")
	require.True(t, now.Equal(moved.GetAsOf().AsTime()), "as_of is the server clock: %v", moved.GetAsOf().AsTime())
	read := s.read("alice")
	require.NotNil(t, read.GetAsOf())
	require.True(t, now.Equal(read.GetAsOf().AsTime()))

	// A step IS produced by that move for every watcher, and none carries either field.
	require.NotEmpty(t, stepsOfKind(streams["alice"], storypb.TableStepKind_TABLE_STEP_KIND_ROLLED), "precondition: the roller was told her roll step")
	told := 0
	for who, acts := range streams {
		told += len(tableSteps(acts))
		for _, step := range tableSteps(acts) {
			require.NotNil(t, step.GetTable(), "precondition: %s's step has a table", who)
			require.Nil(t, step.GetTable().GetAsOf(), "%s: a step's table never carries as_of", who)
			require.Nil(t, step.GetTable().GetOffers(), "%s: a step's table never carries offers", who)
		}
	}
	require.Positive(t, told, "precondition: steps reached the table")
	require.NotEmpty(t, tableSteps(s.story("alice")), "precondition: alice's catch-up holds steps")
	for _, step := range tableSteps(s.story("alice")) {
		require.Nil(t, step.GetTable().GetAsOf(), "a caught-up step's table never carries as_of")
		require.Nil(t, step.GetTable().GetOffers())
	}

	// The per-viewer answers carry that viewer's own offers (rpg-project#1632):
	// the session's list, present. (Before S8c they were absent.)
	requireSpelled(t, sessionOffers(t, s, "alice"), moved.GetOffers(), "alice's move answer")
	requireSpelled(t, sessionOffers(t, s, "alice"), read.GetOffers(), "alice's read")
	listed, err := s.h.handler.ListTables(ctxFor("bob"), &sessionpb.ListTablesRequest{Session: s.run, Member: "bob"})
	require.NoError(t, err)
	require.NotEmpty(t, listed.GetTables(), "precondition: bob's list has a table")
	for _, table := range listed.GetTables() {
		require.NotNil(t, table.GetAsOf())
		requireSpelled(t, sessionOffers(t, s, "bob"), table.GetOffers(), "bob's list")
	}
}
