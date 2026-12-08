package sessionv1alpha1

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	sdk "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/session"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/tableplay"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
	"github.com/KirkDiggler/rpg-api/internal/auth"
	sessionv1alpha1mock "github.com/KirkDiggler/rpg-api/internal/handlers/dnd5e/session/v1alpha1/mock"
)

// TestEveryAnsweredTableCarriesTheServersNow: both per-viewer answers (a
// table move and a tables list) carry as_of equal to the handler's clock, on
// every table, and carry NO offers (absent, not an empty message: this server
// does not say yet, rpg-project#1620 S12a).
func TestEveryAnsweredTableCarriesTheServersNow(t *testing.T) {
	ctrl := gomock.NewController(t)
	mgr := sessionv1alpha1mock.NewMockManager(ctrl)
	other := tableMidTurn()
	other.ID = "second-table"
	mgr.EXPECT().TableMove(gomock.Any(), gomock.Any()).Return(&sdk.TableMoveOutput{Table: tableMidTurn()}, nil)
	mgr.EXPECT().Tables(gomock.Any(), gomock.Any()).Return(&sdk.TablesOutput{Tables: []tableplay.View{tableMidTurn(), other}}, nil)

	h := &Handler{manager: mgr, characters: anyMemberOwnedBy(ctrl, "alice"), now: func() time.Time { return tableClock }}
	ctx := auth.WithPlayerID(context.Background(), "alice")

	moved, err := h.TableMove(ctx, sitRequest())
	require.NoError(t, err)
	require.NotNil(t, moved.GetTable().GetAsOf(), "a table move's table says when the server built it")
	require.True(t, tableClock.Equal(moved.GetTable().GetAsOf().AsTime()), "as_of is the handler's clock: %v", moved.GetTable().GetAsOf().AsTime())
	require.Nil(t, moved.GetTable().GetOffers(), "offers are absent, never an empty list")

	listed, err := h.ListTables(ctx, &sessionpb.ListTablesRequest{Session: tableSession, Member: tableMember})
	require.NoError(t, err)
	require.Len(t, listed.GetTables(), 2)
	for _, table := range listed.GetTables() {
		require.NotNil(t, table.GetAsOf(), "table %s", table.GetId())
		require.True(t, tableClock.Equal(table.GetAsOf().AsTime()), "table %s as_of %v", table.GetId(), table.GetAsOf().AsTime())
		require.Nil(t, table.GetOffers(), "table %s offers are absent", table.GetId())
	}
}

// TestAsOfIsTheHandlersClockNotTheClients: the instant follows the handler's
// clock as it moves, and the move's own stamp (At) and the answer's as_of are
// the one reading.
func TestAsOfIsTheHandlersClockNotTheClients(t *testing.T) {
	ctrl := gomock.NewController(t)
	mgr := sessionv1alpha1mock.NewMockManager(ctrl)
	var at time.Time
	mgr.EXPECT().TableMove(gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, in *sdk.TableMoveInput) (*sdk.TableMoveOutput, error) {
			at = in.At
			return &sdk.TableMoveOutput{Table: tableMidTurn()}, nil
		}).Times(2)

	now := tableClock
	h := &Handler{manager: mgr, characters: anyMemberOwnedBy(ctrl, "alice"), now: func() time.Time { now = now.Add(7 * time.Second); return now }}
	ctx := auth.WithPlayerID(context.Background(), "alice")

	for i := 1; i <= 2; i++ {
		resp, err := h.TableMove(ctx, sitRequest())
		require.NoError(t, err)
		require.True(t, tableClock.Add(time.Duration(7*i)*time.Second).Equal(resp.GetTable().GetAsOf().AsTime()), "answer %d as_of", i)
		require.True(t, at.Equal(resp.GetTable().GetAsOf().AsTime()), "the move's stamp and the answer's as_of are one reading")
	}

	// A handler with no injected clock reads the wall clock, never the zero time.
	mgr2 := sessionv1alpha1mock.NewMockManager(ctrl)
	mgr2.EXPECT().TableMove(gomock.Any(), gomock.Any()).Return(&sdk.TableMoveOutput{Table: tableMidTurn()}, nil)
	wall := &Handler{manager: mgr2, characters: anyMemberOwnedBy(ctrl, "alice")}
	before := time.Now()
	resp, err := wall.TableMove(ctx, sitRequest())
	require.NoError(t, err)
	require.NotNil(t, resp.GetTable().GetAsOf())
	require.False(t, resp.GetTable().GetAsOf().AsTime().Before(before.Add(-time.Millisecond)), "wall clock stamps as_of")
}
