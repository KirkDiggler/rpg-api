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
	s := newCheatSceneWith(t, "record-run", nil, "dan")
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
	// Alice's own roll is told to her alone, equals her act, and holds her
	// faces (the author sees them); the cupped entry that tells everyone else
	// names the other seats, not her.
	table := s.read("alice")
	seats := make([]string, 0, len(table.GetSeats()))
	for _, seat := range table.GetSeats() {
		seats = append(seats, seat.GetMemberId())
	}
	rolled := false
	for _, evt := range byKind[storypb.TableStepKind_TABLE_STEP_KIND_ROLLED] {
		if len(evt.GetAudience()) != 1 || evt.GetAudience()[0] != "alice" {
			continue
		}
		{
			rolled = true
			require.Equal(t, cupFaces, evt.GetTableStep().GetFaces(), "the author's record holds her faces under the cup")
			matched := false
			for _, act := range tableSteps(s.story("alice")) {
				matched = matched || proto.Equal(act, evt.GetTableStep())
			}
			require.True(t, matched, "alice's rolled entry equals the step her act stream gave her")
		}
	}
	require.True(t, rolled, "alice's own roll is told to her alone")
	// Every roll at the table goes under the cup, a guard's too (the guards
	// roll before her, each into a cupped entry of his own): positive first,
	// the guards' cupped entries exist, then hers is the one that names her seat.
	var cupped []*storypb.RecordEvent
	guardCupped := map[string]int{}
	for _, evt := range byKind[storypb.TableStepKind_TABLE_STEP_KIND_CUPPED] {
		switch evt.GetTableStep().GetSeatMemberId() {
		case "alice":
			cupped = append(cupped, evt)
		case tableGambler1, tableGambler2:
			guardCupped[evt.GetTableStep().GetSeatMemberId()]++
			require.Contains(t, evt.GetAudience(), "alice", "a guard's cupped roll is told to her")
			require.Empty(t, evt.GetTableStep().GetFaces(), "a cupped entry holds no faces")
		}
	}
	// Each guard's five dice are rolled and kept one at a time on this site's
	// fixed dice: five rolls, five cupped entries, each.
	require.Equal(t, map[string]int{tableGambler1: 5, tableGambler2: 5}, guardCupped, "each guard's rolls are cupped entries")
	require.Len(t, cupped, 1, "alice's roll is one cupped entry")
	others := make([]string, 0, len(seats))
	for _, member := range seats {
		if member != "alice" {
			others = append(others, member)
		}
	}
	require.ElementsMatch(t, others, cupped[0].GetAudience(), "the cupped entry is told to every other seat, and not to her")

	// A public step names the seats and every member who sees one (ruling 16).
	// Dan is in the run and never sat, and he stands in sight: the walk site is
	// one open room, so the public shown step names him. A member out of sight
	// is not named; TestAcceptance_ATableIsToldToItsSeatsAndToThoseWhoCanSeeIt
	// places one behind a wall and reads the record. The
	// audience alone cannot say "everyone at the table"; the screen reads
	// that by comparing it with the table's seats. The record works out no
	// "whole table" and no sharing.
	// A guard's roll lifts from the cup as a public shown step too, so the
	// shown entries are the guards' (positive first) and her one.
	var shown []*storypb.RecordEvent
	guardShown := map[string]int{}
	for _, evt := range byKind[storypb.TableStepKind_TABLE_STEP_KIND_SHOWN] {
		require.ElementsMatch(t, append(append([]string{}, seats...), "dan"), evt.GetAudience(),
			"a public step names the seats and an unseated member who sees one")
		require.Contains(t, evt.GetAudience(), "dan")
		if evt.GetTableStep().GetSeatMemberId() == "alice" {
			shown = append(shown, evt)
		} else {
			require.Contains(t, []string{tableGambler1, tableGambler2}, evt.GetTableStep().GetSeatMemberId())
			guardShown[evt.GetTableStep().GetSeatMemberId()]++
		}
	}
	require.Equal(t, map[string]int{tableGambler1: 5, tableGambler2: 5}, guardShown, "each guard's rolls are shown publicly too")
	require.Len(t, shown, 1, "alice's roll is one shown entry")

	// The compare is told to no one, and the record, the author's view, types
	// it: the turner, the cheat total, every score and who beat it.
	compared := byKind[storypb.TableStepKind_TABLE_STEP_KIND_COMPARED]
	require.Len(t, compared, 1, "the compare is in the record")
	require.Empty(t, compared[0].GetAudience(), "told to no one")
	cmp := compared[0].GetTableStep()
	require.Equal(t, "alice", cmp.GetSeatMemberId(), "the turner")
	require.Positive(t, cmp.GetTotal(), "the cheat total")
	require.NotEmpty(t, cmp.GetScores())
	require.Equal(t, []string{"bob"}, cmp.GetBeatenMemberIds(), "bob's watch beat it; carol's passive Perception did not")
	require.Empty(t, untyped, "every table step entry here is typed")

	// Outside development mode no record call answers, with these entries
	// in the run.
	off := s.records(false)
	resp, err := off.GetRecord(ctxFor("alice"), &storypb.GetRecordRequest{Session: s.run})
	require.Nil(t, resp)
	require.Equal(t, codes.PermissionDenied, status.Code(err))
}
