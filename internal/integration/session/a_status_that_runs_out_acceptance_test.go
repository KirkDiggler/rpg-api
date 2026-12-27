package session_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
	storypb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha2"
)

// A STATUS THAT RUNS OUT IS TOLD, OVER THE WIRE (rpg-project#1579, story
// #1448): the session module's site testdata/a-status-that-runs-out-walk.yaml
// is read from the pinned module as test data and played through the handlers.
// The sheets are saved and the site launched BEFORE the first door; after that
// only doors change state: Speak (the guard's line), Activate (the tonic) and
// Wait (a round passes). The helpers are status_over_the_wire_acceptance_test.go's.

const (
	runsOutSite = "a-status-that-runs-out-walk"
	quickTonic  = "Bull's strength · Quick tonic"
	maxWaits    = 12 // a bound on the loop, not a count the test pins
	// statusExpired is the reason the toolkit gives a status whose rounds ran out.
	statusExpired = "expired"
)

// A quick tonic's status (two rounds) runs out as rounds pass: the member's
// story carries exactly one condition-removed entry, by the status's name,
// with the reason rounds_passed, and the status is no longer held.
func TestAcceptance_AStatusThatRunsOutIsToldOnceWithRoundsPassed(t *testing.T) {
	s := newStatusScene(t, runsOutSite, []string{"alice"})
	s.say("alice", "give-quick-tonic")
	require.NoError(t, s.activateErr("alice", quickTonic))
	// The positive first: the reader that must later find nothing held finds it held now.
	require.Len(t, s.held("alice", bullStrength), 1, "the tonic's status is held")

	lifted := func() []*storypb.ConditionLifted {
		var out []*storypb.ConditionLifted
		for _, a := range storyOf(s.ctx("alice"), t, s.h.story, statusRun, "alice") {
			if c := a.GetState().GetCondition(); c != nil {
				out = append(out, c)
			}
		}
		return out
	}

	// Rounds pass through the wire's own door; how many it takes is not pinned.
	waits := 0
	for len(s.held("alice", bullStrength)) > 0 && waits < maxWaits {
		_, err := s.h.handler.Wait(s.ctx("alice"), &sessionpb.WaitRequest{Session: statusRun, Member: "alice"})
		require.NoError(t, err, "a wait passes a round")
		waits++
	}
	t.Logf("waits it took (logged, not asserted): %d", waits)

	entries := lifted()
	t.Logf("condition-removed entries: %v", entries)
	require.Len(t, entries, 1, "exactly one condition-removed entry")
	require.Equal(t, bullStrength, entries[0].GetName())
	require.Equal(t, statusExpired, entries[0].GetReason())
	// Absence, after the same reader (s.held, by name) returned the row above.
	require.Empty(t, s.held("alice", bullStrength), "the status is no longer held")
}
