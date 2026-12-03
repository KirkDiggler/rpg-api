package session_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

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

	// Deal: three stakes in the pot, the guards have played, alice is up.
	table = tableMove(ctx, t, h, run, &sessionpb.TableMoveRequest{Move: &sessionpb.TableMoveRequest_Deal{Deal: &sessionpb.TableDeal{}}})
	require.NotNil(t, table.GetHand())
	require.Equal(t, int32(60), table.GetHand().GetPotCopper())
	require.Equal(t, "alice", table.GetHand().GetActiveMemberId())
	require.Equal(t, 80, storedSheetOf(t, h.charRepo, "alice").Wallet.Copper, "her stake left her wallet")

	// Roll: five dice on the table.
	table = tableMove(ctx, t, h, run, &sessionpb.TableMoveRequest{Move: &sessionpb.TableMoveRequest_Roll{Roll: &sessionpb.TableRoll{}}})
	require.Equal(t, []int32{6, 6, 6, 6, 6}, handSeatOf(t, table, "alice").GetRolled())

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
	}
	require.Equal(t, []storypb.TableStepKind{
		storypb.TableStepKind_TABLE_STEP_KIND_SAT,
		storypb.TableStepKind_TABLE_STEP_KIND_DEALT,
		storypb.TableStepKind_TABLE_STEP_KIND_TURN,
		storypb.TableStepKind_TABLE_STEP_KIND_ROLLED,
		storypb.TableStepKind_TABLE_STEP_KIND_KEPT,
		storypb.TableStepKind_TABLE_STEP_KIND_PAID,
		storypb.TableStepKind_TABLE_STEP_KIND_SETTLED,
		storypb.TableStepKind_TABLE_STEP_KIND_BUTTON,
	}, firstSeen, "the kinds of step, in order of first appearance")
	require.Len(t, paid, 3, "each of the three tied seats is paid")
	for _, step := range paid {
		require.Equal(t, int32(tableStakeCopp), step.GetAmountCopper())
	}
}

// TestAcceptance_TheKeepsMessHallHasATable: the served keep launches with its
// Lady's Favor table and its four off-duty gamblers seated.
func TestAcceptance_TheKeepsMessHallHasATable(t *testing.T) {
	const run = "keep-table-run"
	ctx := auth.WithPlayerID(context.Background(), "player-alice")
	h := newAcceptanceHarness(t)
	gamblerWithCoins(ctx, t, h)

	raw, err := os.ReadFile(filepath.Join(dungeonstest.ContentDir(t), keepSiteFile)) //nolint:gosec // the shipped content directory
	require.NoError(t, err)
	dungeon, err := sessionworld.Compile(raw)
	require.NoError(t, err)
	h.launchAtStart(t, run, dungeon.Spec, "alice")

	listed, err := h.handler.ListTables(ctx, &sessionpb.ListTablesRequest{Session: run, Member: "alice"})
	require.NoError(t, err)
	require.Len(t, listed.GetTables(), 1)
	table := listed.GetTables()[0]
	require.Equal(t, messHallTable, table.GetId())
	require.Equal(t, "The mess hall table", table.GetName())
	require.Equal(t, "Lady's Favor", table.GetGame().GetName())
	require.True(t, table.GetGame().GetLowWins())
	require.Equal(t, []int32{1, 2, 0, 4, 5, 6}, table.GetGame().GetFaceScores())
	require.Equal(t, int32(tableStakeCopp), table.GetStakeCopper())
	require.Len(t, table.GetSeats(), 4)
	for i, want := range []string{tableGambler1, tableGambler2, "off-duty-gambler-3", "off-duty-gambler-4"} {
		seat := table.GetSeats()[i]
		require.Equal(t, want, seat.GetMemberId())
		require.True(t, seat.GetGuard())
		require.Equal(t, int32(tablePurseCopp), seat.GetPurseCopper())
	}
}
