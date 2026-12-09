package session_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
	storypb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha2"
	"github.com/KirkDiggler/rpg-api/internal/auth"
	"github.com/KirkDiggler/rpg-api/internal/entities"
	characterrepo "github.com/KirkDiggler/rpg-api/internal/repositories/character"
	"github.com/KirkDiggler/rpg-api/internal/sessionworld"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/currency"
)

var cupFaces = []int32{6, 6, 6, 6, 6}

func tableMoveBy(
	ctx context.Context, t *testing.T, h *acceptanceHarness, run, member string, move *sessionpb.TableMoveRequest,
) *storypb.GameTable {
	t.Helper()
	move.Session, move.Member, move.TableId = run, member, messHallTable
	resp, err := h.handler.TableMove(ctx, move)
	require.NoError(t, err)
	return resp.GetTable()
}

// playOnOffer is the nudge a table offers its viewer, or nil when none is.
func playOnOffer(table *storypb.GameTable) *storypb.TableMoveOffer {
	for _, move := range table.GetOffers().GetMoves() {
		if move.GetSends() == storypb.TableMoveSend_TABLE_MOVE_SEND_PLAY_ON {
			return move
		}
	}
	return nil
}

// playOn sends the nudge as a seated player until the table offers none: a
// guard's step waits for it (rpg-project#1639), so a hand with guards in it
// moves on only when a player sends play_on at the offered time. The
// server's clock is the harness's, moved to the offered not_before when it is
// not there yet. It answers the table as the last nudge (or the first read)
// left it, so a table with no guard waiting is read, not changed.
func playOn(ctx context.Context, t *testing.T, h *acceptanceHarness, run, member string) *storypb.GameTable {
	t.Helper()
	table := readTable(ctx, t, h, run, member)
	for sent := 0; ; sent++ {
		offer := playOnOffer(table)
		if offer == nil {
			return table
		}
		require.Less(t, sent, 40, "the table keeps offering play_on")
		if at := offer.GetNotBefore(); at != nil && h.clock.Now().Before(at.AsTime()) {
			h.clock.Advance(at.AsTime().Sub(h.clock.Now()))
		}
		table = tableMoveBy(ctx, t, h, run, member, &sessionpb.TableMoveRequest{
			Move: &sessionpb.TableMoveRequest_PlayOn{PlayOn: &sessionpb.TablePlayOn{}},
		})
	}
}

func readTable(ctx context.Context, t *testing.T, h *acceptanceHarness, run, member string) *storypb.GameTable {
	t.Helper()
	listed, err := h.handler.ListTables(ctx, &sessionpb.ListTablesRequest{Session: run, Member: member})
	require.NoError(t, err)
	require.Len(t, listed.GetTables(), 1)
	return listed.GetTables()[0]
}

// facesOfAliceIn lists every face of alice's seat in the hand of each table
// the acts carry (a step's table is the table after that step).
func facesOfAliceIn(acts []*storypb.Act) [][]int32 {
	var out [][]int32
	for _, step := range tableSteps(acts) {
		for _, seat := range step.GetTable().GetHand().GetSeats() {
			if seat.GetMemberId() == "alice" && len(seat.GetRolled()) > 0 {
				out = append(out, seat.GetRolled())
			}
		}
		if step.GetSeatMemberId() == "alice" && len(step.GetFaces()) > 0 {
			out = append(out, step.GetFaces())
		}
	}
	return out
}

func kindsOf(acts []*storypb.Act) []storypb.TableStepKind {
	var out []storypb.TableStepKind
	for _, step := range tableSteps(acts) {
		if step.GetSeatMemberId() == "alice" || step.GetKind() == storypb.TableStepKind_TABLE_STEP_KIND_CUPPED {
			out = append(out, step.GetKind())
		}
	}
	return out
}

// TestAcceptance_ARollUnderTheCupIsToldOnlyToTheRoller (rpg-project#1523):
// alice and bob sit; carol is in the run and not at the table. Alice rolls.
// Three paths hand a table to a player -- the act stream, ListTables and the
// TableMove response -- and each is proved the same way: the roller first
// gets her faces, then bob (seated) does not, then carol (not seated) does
// not.
func TestAcceptance_ARollUnderTheCupIsToldOnlyToTheRoller(t *testing.T) {
	const run = "cup-run"
	ctxOf := func(p string) context.Context { return auth.WithPlayerID(context.Background(), p) }
	h := newAcceptanceHarness(t)
	for _, c := range []struct{ id, player string }{{"alice", "player-alice"}, {"bob", "player-bob"}, {"carol", "player-carol"}} {
		data := armedFighter(c.id, c.player)
		data.Wallet = currency.FromSilver(10)
		_, err := h.charRepo.Create(ctxOf("player-alice"), characterrepo.CreateInput{Character: &entities.Character{Data: data}})
		require.NoError(t, err)
	}
	raw, err := os.ReadFile(tableWalkFile)
	require.NoError(t, err)
	dungeon, err := sessionworld.Compile(raw)
	require.NoError(t, err)
	h.launchAtStart(t, run, dungeon.Spec, "alice", "bob", "carol")

	alice, bob, carol := ctxOf("player-alice"), ctxOf("player-bob"), ctxOf("player-carol")
	sit := func() *sessionpb.TableMoveRequest {
		return &sessionpb.TableMoveRequest{Move: &sessionpb.TableMoveRequest_Sit{Sit: &sessionpb.TableSit{}}}
	}
	tableMoveBy(alice, t, h, run, "alice", sit())
	tableMoveBy(bob, t, h, run, "bob", sit())
	tableMoveBy(alice, t, h, run, "alice", &sessionpb.TableMoveRequest{
		Move: &sessionpb.TableMoveRequest_Deal{Deal: &sessionpb.TableDeal{}},
	})
	dealt := playOn(alice, t, h, run, "alice")
	require.Equal(t, "alice", dealt.GetHand().GetActiveMemberId(), "precondition: alice is up")
	require.Equal(t, int32(3), dealt.GetGame().GetRollBeatSeconds(), "the author's beat reaches the wire")

	var rollResp *storypb.GameTable
	streams := map[string][]*storypb.Act{}
	streams["carol"] = watchActs(carol, t, h, run, "carol", func() {
		streams["bob"] = watchActs(bob, t, h, run, "bob", func() {
			streams["alice"] = watchActs(alice, t, h, run, "alice", func() {
				rollResp = tableMoveBy(alice, t, h, run, "alice", &sessionpb.TableMoveRequest{
					Move: &sessionpb.TableMoveRequest_Roll{Roll: &sessionpb.TableRoll{}},
				})
			})
		})
	})

	// Path 1: the act stream.
	// Positive first: the roller's stream holds her `rolled` step with the faces.
	var aliceRolled *storypb.TableStepAct
	for _, step := range tableSteps(streams["alice"]) {
		if step.GetKind() == storypb.TableStepKind_TABLE_STEP_KIND_ROLLED && step.GetSeatMemberId() == "alice" {
			aliceRolled = step
		}
	}
	require.NotNil(t, aliceRolled, "the roller is told her roll")
	require.Equal(t, cupFaces, aliceRolled.GetFaces())
	// Then bob: a cup is down, and no faces of alice's anywhere in what he is sent.
	require.Contains(t, kindsOf(streams["bob"]), storypb.TableStepKind_TABLE_STEP_KIND_CUPPED, "bob is told a cup is down")
	require.NotContains(t, kindsOf(streams["bob"]), storypb.TableStepKind_TABLE_STEP_KIND_ROLLED, "bob is never sent alice's rolled step")
	require.Empty(t, facesOfAliceIn(streams["bob"]), "no face of alice's reaches bob's stream")
	// Then carol, who is not seated: no faces either. Carol stands in sight of
	// the table: the walk site is one open room, so the table is hers to read
	// (ruling 16: a table is told to its seats and to those who see one), and
	// the outcome shows it, her read below lists the table and carries the cup.
	// A member out of sight is not shown the table at all, which
	// TestAcceptance_ATableIsToldToItsSeatsAndToThoseWhoCanSeeIt reads.
	require.NotContains(t, kindsOf(streams["carol"]), storypb.TableStepKind_TABLE_STEP_KIND_ROLLED)
	require.Empty(t, facesOfAliceIn(streams["carol"]), "no face of alice's reaches carol's stream")
	// The same holds for the catch-up read of each story.
	require.NotEmpty(t, facesOfAliceIn(storyOf(alice, t, h.story, run, "alice")), "alice's story holds her faces")
	require.Empty(t, facesOfAliceIn(storyOf(bob, t, h.story, run, "bob")), "bob's whole story holds none of them")
	require.Empty(t, facesOfAliceIn(storyOf(carol, t, h.story, run, "carol")), "carol's whole story holds none of them")

	// Path 3: the TableMove response. Positive first: alice's own.
	require.Equal(t, cupFaces, handSeatOf(t, rollResp, "alice").GetRolled())
	require.True(t, handSeatOf(t, rollResp, "alice").GetUnderCup())
	// Then bob's response to a move of his own while the cup is down.
	bobSees := tableMoveBy(bob, t, h, run, "bob", &sessionpb.TableMoveRequest{
		Move: &sessionpb.TableMoveRequest_SitOut{SitOut: &sessionpb.TableSitOut{Out: true}},
	})
	require.True(t, handSeatOf(t, bobSees, "alice").GetUnderCup(), "bob is shown a cup")
	require.Empty(t, handSeatOf(t, bobSees, "alice").GetRolled(), "bob's response holds no faces")

	// Path 2: ListTables. Positive first: alice.
	seen := readTable(alice, t, h, run, "alice")
	require.Equal(t, cupFaces, handSeatOf(t, seen, "alice").GetRolled())
	require.True(t, handSeatOf(t, seen, "alice").GetUnderCup())
	seen = readTable(bob, t, h, run, "bob")
	require.True(t, handSeatOf(t, seen, "alice").GetUnderCup())
	require.Empty(t, handSeatOf(t, seen, "alice").GetRolled(), "bob's read holds no faces")
	seen = readTable(carol, t, h, run, "carol") // fails if she is shown no table: she stands in sight
	require.True(t, handSeatOf(t, seen, "alice").GetUnderCup(), "carol is shown a cup")
	require.Empty(t, handSeatOf(t, seen, "alice").GetRolled(), "carol's read holds no faces")

	// Show: refused early and nothing changes; at the beat, both stories hold
	// the same `shown` step with the faces.
	h.clock.Advance(2 * time.Second)
	_, err = h.handler.TableMove(alice, &sessionpb.TableMoveRequest{
		Session: run, Member: "alice", TableId: messHallTable,
		Move: &sessionpb.TableMoveRequest_Show{Show: &sessionpb.TableShow{}},
	})
	st, _ := status.FromError(err)
	require.Equal(t, codes.FailedPrecondition, st.Code())
	require.Contains(t, st.Message(), "The roll has not been under the cup long enough to show yet.")
	require.Empty(t, handSeatOf(t, readTable(bob, t, h, run, "bob"), "alice").GetRolled(), "an early show shows nothing")

	h.clock.Advance(time.Second)
	shown := map[string][]*storypb.Act{}
	shown["bob"] = watchActs(bob, t, h, run, "bob", func() {
		shown["alice"] = watchActs(alice, t, h, run, "alice", func() {
			tableMoveBy(alice, t, h, run, "alice", &sessionpb.TableMoveRequest{
				Move: &sessionpb.TableMoveRequest_Show{Show: &sessionpb.TableShow{}},
			})
		})
	})
	for _, who := range []string{"alice", "bob"} {
		var got *storypb.TableStepAct
		for _, step := range tableSteps(shown[who]) {
			if step.GetKind() == storypb.TableStepKind_TABLE_STEP_KIND_SHOWN {
				got = step
			}
		}
		require.NotNil(t, got, "%s is shown the roll", who)
		require.Equal(t, cupFaces, got.GetFaces())
		require.False(t, got.GetSlow(), "a show at the beat is not slow")
		require.Equal(t, cupFaces, handSeatOf(t, got.GetTable(), "alice").GetRolled())
		require.False(t, handSeatOf(t, got.GetTable(), "alice").GetUnderCup())
	}
	require.Equal(t, cupFaces, handSeatOf(t, readTable(bob, t, h, run, "bob"), "alice").GetRolled(), "after the show bob reads the faces")
}
