package session_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/currency"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
	"github.com/KirkDiggler/rpg-api/internal/auth"
	"github.com/KirkDiggler/rpg-api/internal/dungeons/dungeonstest"
	"github.com/KirkDiggler/rpg-api/internal/entities"
	characterrepo "github.com/KirkDiggler/rpg-api/internal/repositories/character"
	"github.com/KirkDiggler/rpg-api/internal/sessionworld"
)

// A GAME TABLE, SERVED (rpg-project#1458, S6): a site that authors a table
// launches with it and SessionService reads it back. The api computes none of
// it: every number asserted here is the session's, read back off the wire.

const (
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
