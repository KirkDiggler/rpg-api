package session_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/currency"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
	storypb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha2"
	"github.com/KirkDiggler/rpg-api/internal/auth"
	"github.com/KirkDiggler/rpg-api/internal/dungeons/dungeonstest"
	"github.com/KirkDiggler/rpg-api/internal/entities"
	characterrepo "github.com/KirkDiggler/rpg-api/internal/repositories/character"
	"github.com/KirkDiggler/rpg-api/internal/sessionworld"
)

// A GAME TABLE, SERVED (rpg-project#1458, S6): a site that authors a table
// launches with it, a player sits, deals and plays a hand through
// SessionService, and every step the table takes reaches her story as its
// own act. The api computes none of it: every number asserted here is the
// session's, read back off the wire.

const (
	tableWalkFile  = "testdata/table-games-walk.yaml"
	messHallTable  = "mess-hall-table"
	keepSiteFile   = "reference-keep.yaml"
	tableGambler1  = "off-duty-gambler-1"
	tableGambler2  = "off-duty-gambler-2"
	tableStakeCopp = 20
	tablePurseCopp = 300
)

// gamblerWithCoins is alice with ten silver in her wallet.
func gamblerWithCoins(ctx context.Context, t *testing.T, h *acceptanceHarness) {
	t.Helper()
	alice := armedFighter("alice", "player-alice")
	alice.Wallet = currency.FromSilver(10)
	_, err := h.charRepo.Create(ctx, characterrepo.CreateInput{Character: &entities.Character{Data: alice}})
	require.NoError(t, err)
}

func tableMove(
	ctx context.Context, t *testing.T, h *acceptanceHarness, run string, req *sessionpb.TableMoveRequest,
) *storypb.GameTable {
	t.Helper()
	req.Session, req.Member, req.TableId = run, "alice", messHallTable
	resp, err := h.handler.TableMove(ctx, req)
	require.NoError(t, err)
	require.NotNil(t, resp.GetTable())
	return resp.GetTable()
}

// tableSteps is every table step in acts, in order.
func tableSteps(acts []*storypb.Act) []*storypb.TableStepAct {
	var out []*storypb.TableStepAct
	for _, a := range acts {
		if step := a.GetTableStep(); step != nil {
			out = append(out, step)
		}
	}
	return out
}

func handSeatOf(t *testing.T, table *storypb.GameTable, member string) *storypb.TableHandSeat {
	t.Helper()
	for _, seat := range table.GetHand().GetSeats() {
		if seat.GetMemberId() == member {
			return seat
		}
	}
	require.Failf(t, "no hand seat", "%s has no seat in the hand: %v", member, table.GetHand())
	return nil
}

// TestAcceptance_AHandAtTheTableIsPlayedThrough: alice reads the table, sits,
// deals, rolls and keeps all five. The harness roller always rolls the top
// face, so every seat finishes on five sixes and the three-way tie pays each
// seat its stake back.
func TestAcceptance_AHandAtTheTableIsPlayedThrough(t *testing.T) {
	const run = "table-run"
	ctx := auth.WithPlayerID(context.Background(), "player-alice")
	h := newAcceptanceHarness(t)
	gamblerWithCoins(ctx, t, h)

	raw, err := os.ReadFile(tableWalkFile)
	require.NoError(t, err)
	dungeon, err := sessionworld.Compile(raw)
	require.NoError(t, err)
	out := h.launchAtStart(t, run, dungeon.Spec, "alice")
	require.Empty(t, out.Formed, "precondition: nobody fights")

	// The read: one table, its two guards seated with their purses.
	listed, err := h.handler.ListTables(ctx, &sessionpb.ListTablesRequest{Session: run, Member: "alice"})
	require.NoError(t, err)
	require.Len(t, listed.GetTables(), 1)
	table := listed.GetTables()[0]
	require.Equal(t, messHallTable, table.GetId())
	require.Equal(t, int32(tableStakeCopp), table.GetStakeCopper())
	require.Len(t, table.GetSeats(), 2)
	for i, want := range []string{tableGambler1, tableGambler2} {
		require.Equal(t, want, table.GetSeats()[i].GetMemberId())
		require.True(t, table.GetSeats()[i].GetGuard())
		require.Equal(t, int32(tablePurseCopp), table.GetSeats()[i].GetPurseCopper())
	}

	// Sit: three seats, alice last.
	table = tableMove(ctx, t, h, run, &sessionpb.TableMoveRequest{Move: &sessionpb.TableMoveRequest_Sit{Sit: &sessionpb.TableSit{}}})
	require.Len(t, table.GetSeats(), 3)
	require.Equal(t, "alice", table.GetSeats()[2].GetMemberId())
	require.False(t, table.GetSeats()[2].GetGuard())
	require.Zero(t, table.GetSeats()[2].GetPurseCopper(), "a player's purse is her wallet, never a seat purse on the wire")

	// Deal: three stakes in the pot, the guards have played, alice is up.
	tableMove(ctx, t, h, run, &sessionpb.TableMoveRequest{Move: &sessionpb.TableMoveRequest_Deal{Deal: &sessionpb.TableDeal{}}})
	table = playOn(ctx, t, h, run, "alice")
	require.NotNil(t, table.GetHand())
	require.Equal(t, int32(60), table.GetHand().GetPotCopper())
	require.Equal(t, "alice", table.GetHand().GetActiveMemberId())
	require.Equal(t, 80, storedSheetOf(t, h.charRepo, "alice").Wallet.Copper, "her stake left her wallet")

	// Roll: the faces are under the cup, told to the roller alone. Her own
	// view shows them with the cup down.
	table = tableMove(ctx, t, h, run, &sessionpb.TableMoveRequest{Move: &sessionpb.TableMoveRequest_Roll{Roll: &sessionpb.TableRoll{}}})
	require.Equal(t, []int32{6, 6, 6, 6, 6}, handSeatOf(t, table, "alice").GetRolled(), "the roller sees her faces")
	require.True(t, handSeatOf(t, table, "alice").GetUnderCup())

	// Show too early: refused in the session's words, the cup stays down.
	h.clock.Advance(2 * time.Second)
	_, err = h.handler.TableMove(ctx, &sessionpb.TableMoveRequest{
		Session: run, Member: "alice", TableId: messHallTable,
		Move: &sessionpb.TableMoveRequest_Show{Show: &sessionpb.TableShow{}},
	})
	st, ok := status.FromError(err)
	require.True(t, ok)
	require.Equal(t, codes.FailedPrecondition, st.Code())
	require.Contains(t, st.Message(), "The roll has not been under the cup long enough to show yet.")

	// Show at the beat: the faces go in front of the table.
	h.clock.Advance(time.Second)
	table = tableMove(ctx, t, h, run, &sessionpb.TableMoveRequest{Move: &sessionpb.TableMoveRequest_Show{Show: &sessionpb.TableShow{}}})
	require.Equal(t, []int32{6, 6, 6, 6, 6}, handSeatOf(t, table, "alice").GetRolled())
	require.False(t, handSeatOf(t, table, "alice").GetUnderCup())

	// Keep all five: the hand settles.
	table = tableMove(ctx, t, h, run, &sessionpb.TableMoveRequest{
		Move: &sessionpb.TableMoveRequest_Keep{Keep: &sessionpb.TableKeep{Picks: []int32{0, 1, 2, 3, 4}}},
	})
	require.Nil(t, table.GetHand(), "the hand is settled")
	require.Equal(t, int32(0), table.GetCarryCopper())
	require.Equal(t, int32(1), table.GetHandsPlayed())
	require.Len(t, table.GetSeats(), 3)
	require.Equal(t, int32(tablePurseCopp), table.GetSeats()[0].GetPurseCopper())
	require.Equal(t, int32(tablePurseCopp), table.GetSeats()[1].GetPurseCopper())
	require.Equal(t, 100, storedSheetOf(t, h.charRepo, "alice").Wallet.Copper, "a three-way tie pays her stake back")

	// The settled hand stays on the table: its result, as the toolkit spelled it.
	last := table.GetLastHand()
	require.NotNil(t, last, "the table keeps the settled hand's result")
	require.Equal(t, int32(1), last.GetHandNumber())
	require.Equal(t, int32(60), last.GetPotCopper())
	require.Equal(t, int32(0), last.GetCarryCopper())
	require.False(t, last.GetVoided())
	require.Equal(t, []string{tableGambler1, tableGambler2, "alice"}, last.GetWinnerMemberIds(), "three tied winners, in play order")
	require.Len(t, last.GetPaid(), 3)
	for i, want := range []string{tableGambler1, tableGambler2, "alice"} {
		require.Equal(t, want, last.GetPaid()[i].GetMemberId())
		require.Equal(t, int32(tableStakeCopp), last.GetPaid()[i].GetAmountCopper())
	}
	require.Len(t, last.GetSeats(), 3)
	aliceShown := last.GetSeats()[2]
	require.Equal(t, "alice", aliceShown.GetMemberId())
	require.Equal(t, []int32{6, 6, 6, 6, 6}, aliceShown.GetKept())
	require.True(t, aliceShown.GetDone())
	require.Equal(t, int32(30), aliceShown.GetTotal(), "the server's number: five sixes score thirty")
	require.Len(t, table.GetPastHands(), 1, "the move's response is a read: it carries the sitting's hands")

	// A second read: the same result, and the sitting keeps the hand.
	again, err := h.handler.ListTables(ctx, &sessionpb.ListTablesRequest{Session: run, Member: "alice"})
	require.NoError(t, err)
	require.Len(t, again.GetTables(), 1)
	require.Equal(t, last.String(), again.GetTables()[0].GetLastHand().String())
	require.Len(t, again.GetTables()[0].GetPastHands(), 1)
	require.Equal(t, last.String(), again.GetTables()[0].GetPastHands()[0].String())

	// The story: every step the table took, as its own act.
	story := storyOf(ctx, t, h.story, run, "alice")
	requireNothingRefused(t, story, "alice")
	steps := tableSteps(story)
	require.NotEmpty(t, steps)

	var firstSeen []storypb.TableStepKind
	seen := map[storypb.TableStepKind]bool{}
	var paid []*storypb.TableStepAct
	for _, step := range steps {
		require.Equal(t, messHallTable, step.GetTableId())
		require.NotNil(t, step.GetTable(), "each step carries the whole table after it")
		wantBy := step.GetSeatMemberId()
		if wantBy == "" {
			wantBy = "alice"
		}
		require.Equal(t, wantBy, step.GetBy().GetId(), "step %s is by its seat, or by the mover", step.GetKind())
		if !seen[step.GetKind()] {
			seen[step.GetKind()] = true
			firstSeen = append(firstSeen, step.GetKind())
		}
		if step.GetKind() == storypb.TableStepKind_TABLE_STEP_KIND_PAID {
			paid = append(paid, step)
		}
		require.Empty(t, step.GetTable().GetPastHands(), "step %s carries the last result only", step.GetKind())
		switch step.GetKind() {
		case storypb.TableStepKind_TABLE_STEP_KIND_PAID, storypb.TableStepKind_TABLE_STEP_KIND_SETTLED, storypb.TableStepKind_TABLE_STEP_KIND_BUTTON:
			require.NotNil(t, step.GetTable().GetLastHand(), "step %s closes the hand and shows its result", step.GetKind())
		case storypb.TableStepKind_TABLE_STEP_KIND_DEALT:
			require.Nil(t, step.GetTable().GetLastHand(), "a dealt hand has no result on the table")
		}
	}
	require.Equal(t, []storypb.TableStepKind{
		storypb.TableStepKind_TABLE_STEP_KIND_SAT,
		storypb.TableStepKind_TABLE_STEP_KIND_DEALT,
		storypb.TableStepKind_TABLE_STEP_KIND_TURN,
		// A guard plays first: his roll goes under the cup and is told to
		// alice as a cupped step (his faces are his alone), then lifts as a
		// public shown step, and he keeps. Her own rolled step comes when she
		// rolls, after both guards.
		storypb.TableStepKind_TABLE_STEP_KIND_CUPPED,
		storypb.TableStepKind_TABLE_STEP_KIND_SHOWN,
		storypb.TableStepKind_TABLE_STEP_KIND_KEPT,
		storypb.TableStepKind_TABLE_STEP_KIND_ROLLED,
		storypb.TableStepKind_TABLE_STEP_KIND_PAID,
		storypb.TableStepKind_TABLE_STEP_KIND_SETTLED,
		storypb.TableStepKind_TABLE_STEP_KIND_BUTTON,
	}, firstSeen, "the kinds of step, in order of first appearance")
	// A guard's roll reaches alice cupped, never as a rolled step with his
	// faces: positive first (both guards cupped), then no rolled step is his.
	cuppedBy := map[string]bool{}
	for _, step := range steps {
		switch step.GetKind() {
		case storypb.TableStepKind_TABLE_STEP_KIND_CUPPED:
			cuppedBy[step.GetSeatMemberId()] = true
			require.Empty(t, step.GetFaces(), "a cupped step hides the faces")
		case storypb.TableStepKind_TABLE_STEP_KIND_ROLLED:
			require.Equal(t, "alice", step.GetSeatMemberId(), "alice is told only her own roll's faces")
		}
	}
	require.True(t, cuppedBy[tableGambler1] && cuppedBy[tableGambler2], "each guard's roll was told to alice as cupped")
	require.Len(t, paid, 3, "each of the three tied seats is paid")
	for _, step := range paid {
		require.Equal(t, int32(tableStakeCopp), step.GetAmountCopper())
	}
}

// TestAcceptance_TheKeepsMessHallHasATable: the served keep, compiled the way
// the server compiles it, holds its Lady's Favor table as authored: the game,
// the stake and the purses as written, and the four off-duty gamblers seated,
// each one placed in the keep.
//
// It reads the compiled site and does not launch the keep: a launch of the
// whole keep costs about 3 s of sight work under -race for nothing this test
// reads (it was 10 s of CI's test budget). What a launch makes of an authored
// table on the wire -- the table id, the stake in copper, a guard seat and its
// purse -- is read by TestAcceptance_AHandAtTheTableIsPlayedThrough on the walk
// site, and every keep scene launches the keep itself.
func TestAcceptance_TheKeepsMessHallHasATable(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(dungeonstest.ContentDir(t), keepSiteFile)) //nolint:gosec // the shipped content directory
	require.NoError(t, err)
	dungeon, err := sessionworld.Compile(raw)
	require.NoError(t, err)

	tables := dungeon.Spec.GameTables
	require.Len(t, tables, 1)
	table := tables[0]
	require.Equal(t, messHallTable, table.ID)
	require.Equal(t, "The mess hall table", table.Name)
	require.Equal(t, "Lady's Favor", table.Game.Name)
	// the game is written in keys: the lowest total of what is kept wins, and the
	// die's faces are worth what the old face scores said, in face order.
	require.NotNil(t, table.Game.Written)
	game := table.Game.Written
	require.Equal(t, 2, game.ShowBeatSeconds)
	require.Len(t, game.Steps, 3)
	require.NotNil(t, game.Steps[1].Turns)
	require.Contains(t, game.Steps[1].Turns.Moves, "palm")
	palm := game.Moves["palm"]
	require.Len(t, palm.When, 1)
	require.Equal(t, "cup", palm.When[0].Place)
	require.NotNil(t, palm.When[0].Empty)
	require.False(t, *palm.When[0].Empty)
	require.NotNil(t, palm.Does)
	require.Equal(t, "cup", palm.Does.Turn)
	require.Equal(t, "any", palm.Does.Pick)
	require.NotNil(t, palm.Asks)
	require.Equal(t, "sleight-of-hand", palm.Asks.Skill)
	require.Equal(t, "total", table.Game.Written.Winner.Lowest)
	require.Equal(t, "kept", table.Game.Written.Winner.Of)
	faces := table.Game.Written.Pieces["d6"].Faces
	values := make([]int, 0, len(faces))
	for _, face := range faces {
		values = append(values, face.Value)
	}
	require.Equal(t, []int{1, 2, 0, 4, 5, 6}, values)
	require.Equal(t, "2 sp", table.Stake, "twenty copper, as the walk site's table")
	require.Equal(t, "pot", table.Payout)

	placed := map[string]bool{}
	for _, m := range dungeon.Spec.Monsters {
		placed[m.MemberID] = true
	}
	require.Len(t, table.Seats, 4)
	for i, want := range []string{tableGambler1, tableGambler2, "off-duty-gambler-3", "off-duty-gambler-4"} {
		require.Equal(t, want, table.Seats[i].Member)
		require.Equal(t, "3 gp", table.Seats[i].Purse, "three hundred copper, as the walk site's guards")
		require.True(t, placed[want], "%s is placed in the keep", want)
	}
}

// TestAcceptance_AListTablesByACharacterNotInTheRunIsRefused: the caller owns
// the character, but it never joined this run, so the run's view refuses the
// read and no table is shown (rpg-project#1505).
func TestAcceptance_AListTablesByACharacterNotInTheRunIsRefused(t *testing.T) {
	const run = "table-run-outsider"
	ctx := auth.WithPlayerID(context.Background(), "player-alice")
	h := newAcceptanceHarness(t)
	gamblerWithCoins(ctx, t, h)
	outsider := armedFighter("outsider", "player-alice")
	_, err := h.charRepo.Create(ctx, characterrepo.CreateInput{Character: &entities.Character{Data: outsider}})
	require.NoError(t, err)

	raw, err := os.ReadFile(tableWalkFile)
	require.NoError(t, err)
	dungeon, err := sessionworld.Compile(raw)
	require.NoError(t, err)
	h.launchAtStart(t, run, dungeon.Spec, "alice")

	resp, err := h.handler.ListTables(ctx, &sessionpb.ListTablesRequest{Session: run, Member: "outsider"})
	require.Error(t, err)
	require.Nil(t, resp)
	st, ok := status.FromError(err)
	require.True(t, ok)
	t.Logf("refused as %s: %s", st.Code(), st.Message())
	require.Equal(t, codes.NotFound, st.Code(), "a member outside the run is no such member")
}
