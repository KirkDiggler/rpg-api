package sessionv1alpha1

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	sdk "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/session"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/tableplay"

	storypb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha2"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
	"github.com/KirkDiggler/rpg-api/internal/auth"
	sessionv1alpha1mock "github.com/KirkDiggler/rpg-api/internal/handlers/dnd5e/session/v1alpha1/mock"
)

// offersOf is a table's offered moves by name.
func offersOf(table *storypb.GameTable) []string {
	names := make([]string, 0, len(table.GetOffers().GetMoves()))
	for _, move := range table.GetOffers().GetMoves() {
		names = append(names, move.GetMove())
	}
	return names
}

// TestTableMoveAnswerCarriesTheMoversOffers (rpg-project#1632): the answer to a
// move carries the offers the session built for the mover, in its order, every
// field of the first as the session set it.
func TestTableMoveAnswerCarriesTheMoversOffers(t *testing.T) {
	ctrl := gomock.NewController(t)
	mgr := sessionv1alpha1mock.NewMockManager(ctrl)
	notBefore := tableClock.Add(3 * time.Second)
	offers := &sdk.TableOffers{Moves: []tableplay.OfferedMove{
		{Name: "show", Sends: "show", NotBefore: notBefore},
		{Name: "leave", Sends: "leave"},
	}}
	mgr.EXPECT().TableMove(gomock.Any(), gomock.Any()).Return(&sdk.TableMoveOutput{Table: tableMidTurn(), Offers: offers}, nil)

	h := &Handler{manager: mgr, characters: anyMemberOwnedBy(ctrl, "alice"), now: func() time.Time { return tableClock }}
	resp, err := h.TableMove(auth.WithPlayerID(context.Background(), "alice"), sitRequest())
	require.NoError(t, err)

	require.NotNil(t, resp.GetTable().GetOffers(), "the mover's offers are on the answer")
	require.Equal(t, []string{"show", "leave"}, offersOf(resp.GetTable()))
	first := resp.GetTable().GetOffers().GetMoves()[0]
	require.Equal(t, storypb.TableMoveSend_TABLE_MOVE_SEND_SHOW, first.GetSends())
	require.True(t, notBefore.Equal(first.GetNotBefore().AsTime()), "not_before is the session's instant")
	require.NotNil(t, resp.GetTable().GetAsOf(), "and as_of is still there beside it")
}

// TestTableMoveAnswerSaysNoMoveAsPresentAndEmpty: a mover who may make no move
// gets offers PRESENT with no moves, and a session that said nothing leaves
// them absent, and the view's own list is never what is read.
func TestTableMoveAnswerSaysNoMoveAsPresentAndEmpty(t *testing.T) {
	ctrl := gomock.NewController(t)
	mgr := sessionv1alpha1mock.NewMockManager(ctrl)
	viewWithOwnList := tableMidTurn()
	viewWithOwnList.Offered = []tableplay.OfferedMove{{Name: "roll", Sends: "roll"}}
	mgr.EXPECT().TableMove(gomock.Any(), gomock.Any()).Return(&sdk.TableMoveOutput{Table: viewWithOwnList, Offers: &sdk.TableOffers{}}, nil)
	mgr.EXPECT().TableMove(gomock.Any(), gomock.Any()).Return(&sdk.TableMoveOutput{Table: viewWithOwnList}, nil)

	h := &Handler{manager: mgr, characters: anyMemberOwnedBy(ctrl, "alice"), now: func() time.Time { return tableClock }}
	ctx := auth.WithPlayerID(context.Background(), "alice")

	none, err := h.TableMove(ctx, sitRequest())
	require.NoError(t, err)
	require.NotNil(t, none.GetTable().GetOffers(), "no move is a PRESENT message")
	require.Empty(t, none.GetTable().GetOffers().GetMoves(), "with nothing in it, not the view's own list")

	unsaid, err := h.TableMove(ctx, sitRequest())
	require.NoError(t, err)
	require.Nil(t, unsaid.GetTable().GetOffers(), "a session that said nothing is not read as no move")
}

// TestListTablesCarriesTheReadersOffersAtEachTable: each table of the list
// carries the offers keyed by ITS id, never another table's, and an empty list
// for a table where the reader may do nothing is present.
func TestListTablesCarriesTheReadersOffersAtEachTable(t *testing.T) {
	ctrl := gomock.NewController(t)
	mgr := sessionv1alpha1mock.NewMockManager(ctrl)
	other := tableMidTurn()
	other.ID = "second-table"
	mgr.EXPECT().Tables(gomock.Any(), gomock.Any()).Return(&sdk.TablesOutput{
		Tables: []tableplay.View{tableMidTurn(), other},
		Offers: map[string]*sdk.TableOffers{
			tableID:        {Moves: []tableplay.OfferedMove{{Name: "roll", Sends: "roll"}, {Name: "leave", Sends: "leave"}}},
			"second-table": {},
		},
	}, nil)

	h := &Handler{manager: mgr, characters: anyMemberOwnedBy(ctrl, "alice"), now: func() time.Time { return tableClock }}
	resp, err := h.ListTables(auth.WithPlayerID(context.Background(), "alice"), &sessionpb.ListTablesRequest{Session: tableSession, Member: tableMember})
	require.NoError(t, err)
	require.Len(t, resp.GetTables(), 2)

	require.Equal(t, []string{"roll", "leave"}, offersOf(resp.GetTables()[0]), "the first table's own list")
	require.Equal(t, storypb.TableMoveSend_TABLE_MOVE_SEND_ROLL, resp.GetTables()[0].GetOffers().GetMoves()[0].GetSends())
	require.NotNil(t, resp.GetTables()[1].GetOffers(), "the second table: no move is present")
	require.Empty(t, resp.GetTables()[1].GetOffers().GetMoves(), "and empty, never the first table's list")
}
