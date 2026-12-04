package session_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	storypb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha2"
	recordhandler "github.com/KirkDiggler/rpg-api/internal/handlers/dnd5e/session/v1alpha2"
)

func (s *cheatScene) records(enabled bool) *recordhandler.Handler {
	s.t.Helper()
	h, err := recordhandler.New(&recordhandler.HandlerConfig{
		Manager: s.h.manager.Manager, Broker: s.h.manager.RecordBroker, Enabled: enabled,
	})
	require.NoError(s.t, err)
	return h
}

// TestAcceptance_TheRecordCarriesEachTableStepsAudienceAndTypedStep
// (rpg-project#1529): bob watches, alice rolls, turns (bob beats the cheat)
// and shows. The record read, served only in development mode, names who each
// entry was told to and carries the typed step; a step told to one member
// equals what that member's act stream gave her.
func TestAcceptance_TheRecordCarriesEachTableStepsAudienceAndTypedStep(t *testing.T) {
	s := newCheatScene(t, "record-run", nil)
	s.dice.queue(bobWatch)
	s.move("bob", watchReq())
	s.move("alice", rollReq())
	s.dice.queue(aliceCheat, aliceCheat)
	s.move("alice", turnReq(0, 1))
	s.h.clock.Advance(3 * time.Second)
	s.move("alice", showReq())

	page, err := s.records(true).GetRecord(ctxFor("alice"), &storypb.GetRecordRequest{Session: s.run, Limit: 500})
	require.NoError(t, err)
	byKind := map[storypb.TableStepKind][]*storypb.RecordEvent{}
	var untyped []*storypb.RecordEvent
	for _, evt := range page.GetEvents() {
		if evt.GetBeat() != "table_step" {
			require.Nil(t, evt.GetTableStep(), "a beat that is no table step carries no typed step")
			continue
		}
		if evt.GetTableStep() == nil {
			untyped = append(untyped, evt)
			continue
		}
		byKind[evt.GetTableStep().GetKind()] = append(byKind[evt.GetTableStep().GetKind()], evt)
	}

	// Told to one member: the audience names her, and the typed step is the
	// one her act stream gave her (positive first, then no one else).
	for kind, who := range map[storypb.TableStepKind]string{
		storypb.TableStepKind_TABLE_STEP_KIND_WATCHED: "bob",
		storypb.TableStepKind_TABLE_STEP_KIND_TURNED:  "alice",
		storypb.TableStepKind_TABLE_STEP_KIND_SPOTTED: "bob",
	} {
		events := byKind[kind]
		require.Len(t, events, 1, "one %s entry", kind)
		require.Equal(t, []string{who}, events[0].GetAudience(), "%s is told to %s alone", kind, who)
		matched := false
		for _, act := range tableSteps(s.story(who)) {
			if proto.Equal(act, events[0].GetTableStep()) {
				matched = true
			}
		}
		require.True(t, matched, "the typed %s step equals what %s's act stream gave her", kind, who)
	}
	rolled := false
	for _, evt := range byKind[storypb.TableStepKind_TABLE_STEP_KIND_ROLLED] {
		if len(evt.GetAudience()) == 1 && evt.GetAudience()[0] == "alice" {
			rolled = true
			require.Equal(t, cupFaces, evt.GetTableStep().GetFaces(), "the author's record holds her faces under the cup")
		}
	}
	require.True(t, rolled, "alice's own roll is told to her alone")

	// A public step names every member at the table, and the record does not
	// work out "the whole table" or any sharing: the list is only the list.
	shown := byKind[storypb.TableStepKind_TABLE_STEP_KIND_SHOWN]
	require.Len(t, shown, 1)
	table := s.read("alice")
	seats := make([]string, 0, len(table.GetSeats()))
	for _, seat := range table.GetSeats() {
		seats = append(seats, seat.GetMemberId())
	}
	require.ElementsMatch(t, seats, shown[0].GetAudience(), "a public step names every member at the table")

	// The compare is told to no one. The wire has no kind for it, so it is
	// untyped here: no audience, raw fields kept, nothing invented.
	require.NotEmpty(t, untyped, "the compare is in the record")
	for _, evt := range untyped {
		require.Empty(t, evt.GetAudience(), "the compare is in the record only")
		require.Contains(t, string(evt.GetFieldsJson()), `"compared"`)
	}

	// Outside development mode no record call answers, with these entries
	// in the run.
	off := s.records(false)
	resp, err := off.GetRecord(ctxFor("alice"), &storypb.GetRecordRequest{Session: s.run})
	require.Nil(t, resp)
	require.Equal(t, codes.PermissionDenied, status.Code(err))
}
