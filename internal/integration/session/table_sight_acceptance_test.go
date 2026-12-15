package session_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/status"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
	storypb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha2"
	"github.com/KirkDiggler/rpg-api/internal/entities"
	characterrepo "github.com/KirkDiggler/rpg-api/internal/repositories/character"
	"github.com/KirkDiggler/rpg-api/internal/sessionworld"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/currency"
)

const tableSightSite = "testdata/table-sight-site.yaml"

// tableActIDs is the ids of every table step act in acts, in order.
func tableActIDs(acts []*storypb.Act) []string {
	var out []string
	for _, a := range acts {
		if a.GetTableStep() != nil {
			out = append(out, a.GetId())
		}
	}
	return out
}

// TestAcceptance_ATableIsToldToItsSeatsAndToThoseWhoCanSeeIt (rpg-project#1544,
// ruling 16): alice (seated) and bob (in the table's room, never sat) are in
// sight of the two guards' seats; carol is behind the wall and is not. Carol
// is not told the table's public steps, is not shown the table by ListTables,
// and any move of hers at it answers as an unknown table; once she walks to
// the line of the wall's gap she is told from the NEXT step and shown the
// table, but is told nothing of the past. The record, which is the author's,
// shows the narrower audience, then the wider one.
// Hand-break: telling every member of the run (the old rule) fails the "not
// told" lines.
func TestAcceptance_ATableIsToldToItsSeatsAndToThoseWhoCanSeeIt(t *testing.T) {
	const run = "sight-run"
	dice := &cupDice{}
	h := newAcceptanceHarnessWithDice(t, dice)
	for _, who := range []string{"alice", "bob", "carol"} {
		data := armedFighter(who, "player-"+who)
		data.Wallet = currency.FromSilver(10)
		_, err := h.charRepo.Create(context.Background(), characterrepo.CreateInput{Character: &entities.Character{Data: data}})
		require.NoError(t, err)
	}
	raw, err := os.ReadFile(tableSightSite)
	require.NoError(t, err)
	dungeon, err := sessionworld.Compile(raw)
	require.NoError(t, err)
	h.launch(t, run, dungeon.Spec, seatAt("alice", 1, 0), seatAt("bob", -2, 0), seatAt("carol", 2, 2))
	s := &cheatScene{t: t, h: h, dice: dice, run: run}

	reads := &checkpointReads{}
	h.redis.AddHook(reads)
	// The table read, before any step. Positive first: a member in sight of a
	// seat is shown the table, seated or not; the far one is not.
	require.Len(t, listedTables(t, s, "alice"), 1, "alice sees the guards' seats")
	require.Len(t, listedTables(t, s, "bob"), 1, "bob sees them too, and never sat")
	require.Empty(t, listedTables(t, s, "carol"), "carol, behind the wall, is shown no table")
	require.Zero(t, reads.ranges.Load(), "neither visible nor hidden tables require story segments")
	require.Equal(t, int32(3), reads.lengths.Load(), "all three viewers read current state, even behind the wall")

	// A move at the table by someone who cannot see it answers exactly as a
	// move at a table that does not exist.
	unknown := tableMoveErr(s, "carol", "no-such-table", sitReq())
	seen := tableMoveErr(s, "carol", messHallTable, sitReq())
	require.Error(t, unknown)
	require.Error(t, seen)
	us, _ := status.FromError(unknown)
	ss, _ := status.FromError(seen)
	require.Equal(t, us.Code(), ss.Code(), "the same code as an unknown table")
	require.Equal(t, us.Message(), ss.Message(), "the same words as an unknown table")

	// Alice sits and deals; her public steps go to her and to bob, not to carol.
	firstActs := s.watchEach(func() {
		s.move("alice", sitReq())
		s.move("alice", dealReq())
		playOn(ctxFor("alice"), t, h, run, "alice")
	})
	for _, who := range []string{"alice", "bob"} {
		require.NotEmpty(t, tableActIDs(firstActs[who]), "%s is told the table's public steps", who)
	}
	require.Empty(t, tableActIDs(firstActs["carol"]), "carol, out of sight, is told none on her stream")
	require.Empty(t, tableActIDs(s.story("carol")), "nor in her story")

	// The record shows who each public step was told to: the seats and bob,
	// not carol.
	for _, evt := range tableRecord(t, s, storypb.TableStepKind_TABLE_STEP_KIND_DEALT) {
		require.ElementsMatch(t, []string{"alice", "bob", "off-duty-gambler-1", "off-duty-gambler-2"}, evt.GetAudience(),
			"a public step is told to the seats and to those who see one")
	}

	// Carol walks to the line of the wall's gap. The table is now listed for
	// her, and she is told from the next step on, not the earlier ones.
	moved, err := h.handler.Move(ctxFor("carol"), &sessionpb.MoveRequest{
		Session: run, Member: "carol", Path: []*sessionpb.Position{pbAt(2, 1), pbAt(2, 0)},
	})
	require.NoError(t, err)
	require.Equal(t, sessionpb.MovementStatus_MOVEMENT_STATUS_COMPLETED, moved.GetStatus(), moved.GetStopReason())
	// The preceding writes load history. Measure only these reads of the dealt hand.
	ranges, lengths := reads.ranges.Load(), reads.lengths.Load()
	require.Len(t, listedTables(t, s, "alice"), 1, "the seated player sees the hand")
	require.Len(t, listedTables(t, s, "carol"), 1, "now she sees a seat, so the table is listed")
	require.Equal(t, ranges, reads.ranges.Load(), "the dealt hand needs no story segments")
	require.Equal(t, lengths+2, reads.lengths.Load(), "both the seated player and the new observer read current state")
	before := tableActIDs(s.story("alice"))

	later := s.watchEach(func() {
		s.move("alice", rollReq())
		dice.queue(0) // no cheat: nothing queued is used
		s.h.clock.Advance(3 * time.Second)
		s.move("alice", showReq())
		s.move("alice", keepAllReq())
		playOn(ctxFor("alice"), t, h, run, "alice")
	})
	laterIDs := map[string]bool{}
	for _, id := range tableActIDs(s.story("alice")) {
		laterIDs[id] = true
	}
	for _, id := range before {
		delete(laterIDs, id)
	}
	require.NotEmpty(t, laterIDs, "precondition: the hand went on")
	carols := tableActIDs(later["carol"])
	require.NotEmpty(t, carols, "carol is told the public steps that came after she saw")
	for _, id := range tableActIDs(s.story("carol")) {
		require.True(t, laterIDs[id], "carol holds only steps after she walked into sight: %s is from before", id)
	}

	// The record, last: a public step after the walk names carol too.
	settled := tableRecord(t, s, storypb.TableStepKind_TABLE_STEP_KIND_SETTLED)
	require.NotEmpty(t, settled)
	require.Contains(t, settled[len(settled)-1].GetAudience(), "carol", "the author's record names her once she sees")
}

func listedTables(t *testing.T, s *cheatScene, who string) []*storypb.GameTable {
	t.Helper()
	resp, err := s.h.handler.ListTables(ctxFor(who), &sessionpb.ListTablesRequest{Session: s.run, Member: who})
	require.NoError(t, err)
	return resp.GetTables()
}

func tableMoveErr(s *cheatScene, who, table string, req *sessionpb.TableMoveRequest) error {
	s.t.Helper()
	req.Session, req.Member, req.TableId = s.run, who, table
	_, err := s.h.handler.TableMove(ctxFor(who), req)
	return err
}

func sitReq() *sessionpb.TableMoveRequest {
	return &sessionpb.TableMoveRequest{Move: &sessionpb.TableMoveRequest_Sit{Sit: &sessionpb.TableSit{}}}
}

func dealReq() *sessionpb.TableMoveRequest {
	return &sessionpb.TableMoveRequest{Move: &sessionpb.TableMoveRequest_Deal{Deal: &sessionpb.TableDeal{}}}
}

func keepAllReq() *sessionpb.TableMoveRequest {
	return &sessionpb.TableMoveRequest{Move: &sessionpb.TableMoveRequest_Keep{Keep: &sessionpb.TableKeep{Picks: []int32{0, 1, 2, 3, 4}}}}
}

// tableRecord is the record entries of one table step kind, in order, read in
// development mode.
func tableRecord(t *testing.T, s *cheatScene, kind storypb.TableStepKind) []*storypb.RecordEvent {
	t.Helper()
	page, err := s.records(true).GetRecord(ctxFor("alice"), &storypb.GetRecordRequest{Session: s.run, Limit: 500})
	require.NoError(t, err)
	var out []*storypb.RecordEvent
	for _, evt := range page.GetEvents() {
		if evt.GetTableStep().GetKind() == kind {
			out = append(out, evt)
		}
	}
	return out
}
