package session_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/KirkDiggler/rpg-api/internal/auth"
	recordhandler "github.com/KirkDiggler/rpg-api/internal/handlers/dnd5e/session/v1alpha2"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
	storypb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha2"
)

// THE GATE, THROUGH A RUN (rules v0.298.1, encounter v0.332.7). A site whose status
// is written with a word the rules hold back from sites (`ends_when_given`) is NOT
// refused at site compile at this pin, and a run from it LAUNCHES. What the gate
// does is at the GIVING: a failed drink asks for the status, the rules refuse it,
// the table records a status_refused step (not on the wire) and the creature holds
// nothing, so the held-back ending is never live. The refusal is the table's fixed
// "its definition is not one the rules accept", not the gate's own sentence.
// This pins what is true today; it is not a fix.

func heldBackEnding(site string) string {
	site = contestSite(site)
	return strings.Replace(site, "    maintenance: [ { ends_on: rest } ]\n", "    maintenance: [ { ends_when_given: other } ]\n", 1)
}

// recordedRefusals is the status_refused steps of the run's record, as their data.
func recordedRefusals(t *testing.T, s *cheatScene) []map[string]any {
	t.Helper()
	rh, err := recordhandler.New(&recordhandler.HandlerConfig{Manager: s.h.manager.Manager, Broker: s.h.manager.RecordBroker, Enabled: true})
	require.NoError(t, err)
	page, err := rh.GetRecord(auth.WithPlayerID(context.Background(), "player-onlooker"), &storypb.GetRecordRequest{Session: s.run})
	require.NoError(t, err)
	var out []map[string]any
	for _, e := range page.GetEvents() {
		var f struct {
			Data map[string]any `json:"data"`
		}
		require.NoError(t, json.Unmarshal(e.GetFieldsJson(), &f))
		if f.Data["kind"] == "status_refused" {
			delete(f.Data, "view")
			out = append(out, f.Data)
		}
	}

	return out
}

func TestStatusGate_AHeldBackWordInASiteLaunchesAndTheGivingIsRefused(t *testing.T) {
	// positive first: the same site with a released word gives the status.
	ok := seatedCheatScene(t, "gate-released-run", func(site string) string { return contestSite(site) }, bystander)
	ok.move("alice", &sessionpb.TableMoveRequest{Move: &sessionpb.TableMoveRequest_Deal{Deal: &sessionpb.TableDeal{}}})
	ok.dice.queue(1)
	ok.move("alice", playReq(contestMoveName))
	require.Positive(t, conditionsNamed(t, ok, "alice", "Tipsy (placeholder)"), "positive first: a released ending is given (its coordinator and recipient)")
	require.Empty(t, recordedRefusals(t, ok))

	// (a) the site is accepted and (b) a run from it launches (seatedCheatScene compiles and launches).
	s := seatedCheatScene(t, "gate-held-run", heldBackEnding, bystander)
	s.move("alice", &sessionpb.TableMoveRequest{Move: &sessionpb.TableMoveRequest_Deal{Deal: &sessionpb.TableDeal{}}})

	// (c) the failed drink asks for the status; the move is made, the giving is refused.
	s.dice.queue(1)
	s.move("alice", playReq(contestMoveName))
	require.Zero(t, conditionsNamed(t, s, "alice", "Tipsy (placeholder)"), "the held-back ending is never live: she holds nothing")
	refusals := recordedRefusals(t, s)
	require.Len(t, refusals, 1, "the table records the refusal")
	require.Equal(t, "alice", refusals[0]["seat"])
	require.Equal(t, contestMoveName, refusals[0]["move"])
	require.Equal(t, []any{"its definition is not one the rules accept"}, refusals[0]["detail"],
		"the table's fixed reason, not the gate's sentence")
}

// conditionsNamed is how many conditions of that name the member's stored sheet holds.
func conditionsNamed(t *testing.T, s *cheatScene, member, name string) int {
	t.Helper()
	n := 0
	for _, c := range storedSheetOf(t, s.h.charRepo, member).Conditions {
		if strings.Contains(string(c), name) {
			n++
		}
	}

	return n
}
