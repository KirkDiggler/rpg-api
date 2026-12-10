package sessionv1alpha1

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	sdk "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/session"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/tableplay"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
	"github.com/KirkDiggler/rpg-api/internal/auth"
	sessionv1alpha1mock "github.com/KirkDiggler/rpg-api/internal/handlers/dnd5e/session/v1alpha1/mock"
)

// table_play_test.go is rpg-project#1661 (S22e): a game's move is made by its
// NAME. The names here ("drink") are placeholders of ours; the API reads none.

func playRequest(move string) *sessionpb.TableMoveRequest {
	return &sessionpb.TableMoveRequest{
		Session: tableSession, Member: tableMember, TableId: tableID,
		Move: &sessionpb.TableMoveRequest_Play{Play: &sessionpb.TablePlay{Move: move}},
	}
}

func TestTableMove_APlayNamingAMoveReachesTheSDKAsPlayWithThatName(t *testing.T) {
	ctrl := gomock.NewController(t)
	mgr := sessionv1alpha1mock.NewMockManager(ctrl)
	var got *sdk.TableMoveInput
	mgr.EXPECT().TableMove(gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, in *sdk.TableMoveInput) (*sdk.TableMoveOutput, error) {
			got = in
			return &sdk.TableMoveOutput{Table: tableMidTurn()}, nil
		})

	h := &Handler{manager: mgr, characters: anyMemberOwnedBy(ctrl, "alice"), now: func() time.Time { return tableClock }}
	_, err := h.TableMove(auth.WithPlayerID(context.Background(), "alice"), playRequest("drink"))
	require.NoError(t, err)

	require.NotNil(t, got)
	require.Equal(t, sdk.TableMovePlay, got.Kind)
	require.Equal(t, "drink", got.Move, "the name goes as sent: the handler judges nothing")
	require.Equal(t, tableMember, got.Member)
	require.Equal(t, tableID, got.Table)
	require.True(t, tableClock.Equal(got.At), "the time is the server's")
}

func TestTableMove_AnEmptyPlayIsInvalidArgumentAndNeverReachesTheSDK(t *testing.T) {
	ctrl := gomock.NewController(t)
	mgr := sessionv1alpha1mock.NewMockManager(ctrl)
	mgr.EXPECT().TableMove(gomock.Any(), gomock.Any()).Return(&sdk.TableMoveOutput{Table: tableMidTurn()}, nil).Times(1)

	h := &Handler{manager: mgr, characters: anyMemberOwnedBy(ctrl, "alice"), now: func() time.Time { return tableClock }}
	ctx := auth.WithPlayerID(context.Background(), "alice")
	_, err := h.TableMove(ctx, playRequest("drink"))
	require.NoError(t, err, "positive first: a named play is taken")

	for name, req := range map[string]*sessionpb.TableMoveRequest{
		"an empty name": playRequest(""),
		"no play body": {
			Session: tableSession, Member: tableMember, TableId: tableID,
			Move: &sessionpb.TableMoveRequest_Play{},
		},
	} {
		_, err := h.TableMove(ctx, req)
		requireCode(t, err, codes.InvalidArgument)
		require.Equal(t, errTableMoveNamesNoMove, status.Convert(err).Message(), name)
	}
}

func TestTableMove_ANameNotOfferedIsRefusedWithTheToolkitsSentence(t *testing.T) {
	ctrl := gomock.NewController(t)
	mgr := sessionv1alpha1mock.NewMockManager(ctrl)
	reason := fmt.Errorf(`play: "wink" is not a move you are offered (placeholder sentence): %w`, sdk.ErrBadTableMove)
	mgr.EXPECT().TableMove(gomock.Any(), gomock.Any()).Return(nil, reason)

	h := &Handler{manager: mgr, characters: anyMemberOwnedBy(ctrl, "alice"), now: func() time.Time { return tableClock }}
	_, err := h.TableMove(auth.WithPlayerID(context.Background(), "alice"), playRequest("wink"))

	requireCode(t, err, codes.InvalidArgument)
	require.Equal(t, reason.Error(), status.Convert(err).Message(), "the toolkit's sentence, unchanged")
	require.True(t, errors.Is(reason, sdk.ErrBadTableMove))
}

// rpg-project#1668: the mark is on the answers built for one viewer (TableMove and
// ListTables) from that viewer's own view, and nowhere else.
func TestListTables_TheWatchNextMarkIsTheReadersOwn(t *testing.T) {
	ctrl := gomock.NewController(t)
	mgr := sessionv1alpha1mock.NewMockManager(ctrl)
	marked := tableMidTurn()
	marked.WatchingNext = true
	mgr.EXPECT().Tables(gomock.Any(), gomock.Any()).Return(&sdk.TablesOutput{Tables: []tableplay.View{marked}}, nil)
	mgr.EXPECT().Tables(gomock.Any(), gomock.Any()).Return(&sdk.TablesOutput{Tables: []tableplay.View{tableMidTurn()}}, nil)

	h := &Handler{manager: mgr, characters: anyMemberOwnedBy(ctrl, "alice"), now: func() time.Time { return tableClock }}
	ctx := auth.WithPlayerID(context.Background(), "alice")
	holder, err := h.ListTables(ctx, &sessionpb.ListTablesRequest{Session: tableSession, Member: tableMember})
	require.NoError(t, err)
	require.True(t, holder.GetTables()[0].GetWatchingNext(), "positive first: the holder reads her own mark")
	other, err := h.ListTables(ctx, &sessionpb.ListTablesRequest{Session: tableSession, Member: tableMember})
	require.NoError(t, err)
	require.False(t, other.GetTables()[0].GetWatchingNext(), "a reader whose view carries none is sent none")
}

func TestTableMove_TheWatchNextMarkIsTheMoversOwn(t *testing.T) {
	ctrl := gomock.NewController(t)
	mgr := sessionv1alpha1mock.NewMockManager(ctrl)
	marked := tableMidTurn()
	marked.WatchingNext = true
	mgr.EXPECT().TableMove(gomock.Any(), gomock.Any()).Return(&sdk.TableMoveOutput{Table: marked}, nil)
	mgr.EXPECT().TableMove(gomock.Any(), gomock.Any()).Return(&sdk.TableMoveOutput{Table: tableMidTurn()}, nil)

	h := &Handler{manager: mgr, characters: anyMemberOwnedBy(ctrl, "alice"), now: func() time.Time { return tableClock }}
	ctx := auth.WithPlayerID(context.Background(), "alice")
	holder, err := h.TableMove(ctx, sitRequest())
	require.NoError(t, err)
	require.True(t, holder.GetTable().GetWatchingNext())
	other, err := h.TableMove(ctx, sitRequest())
	require.NoError(t, err)
	require.False(t, other.GetTable().GetWatchingNext())
}

// rpg-project#1683: the session's refused tables are copied to the list's `refused`,
// table id and words verbatim, in the order given.
func TestListTables_RefusedTablesAreCopiedVerbatim(t *testing.T) {
	ctrl := gomock.NewController(t)
	mgr := sessionv1alpha1mock.NewMockManager(ctrl)
	mgr.EXPECT().Tables(gomock.Any(), gomock.Any()).Return(&sdk.TablesOutput{
		Tables: []tableplay.View{tableMidTurn()},
		Refused: []sdk.TableRefused{
			{Table: "old-one", Words: "words as the session gave them (placeholder)"},
			{Table: "old-two", Words: "other words (placeholder)"},
		},
	}, nil)

	h := &Handler{manager: mgr, characters: anyMemberOwnedBy(ctrl, "alice"), now: func() time.Time { return tableClock }}
	got, err := h.ListTables(auth.WithPlayerID(context.Background(), "alice"), &sessionpb.ListTablesRequest{Session: tableSession, Member: tableMember})
	require.NoError(t, err)
	require.Len(t, got.GetTables(), 1, "positive first: the good table lists")
	require.Len(t, got.GetRefused(), 2)
	require.Equal(t, "old-one", got.GetRefused()[0].GetTableId())
	require.Equal(t, "words as the session gave them (placeholder)", got.GetRefused()[0].GetWords())
	require.Equal(t, "old-two", got.GetRefused()[1].GetTableId())
}

// rpg-project#1683: a turn names the face-turning move it is made by; the name goes to
// the session as sent (judged there); an empty name is today's turn.
func TestTableMove_ATurnPassesItsMoveNameToTheSDK(t *testing.T) {
	ctrl := gomock.NewController(t)
	mgr := sessionv1alpha1mock.NewMockManager(ctrl)
	var got []*sdk.TableMoveInput
	mgr.EXPECT().TableMove(gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, in *sdk.TableMoveInput) (*sdk.TableMoveOutput, error) {
			got = append(got, in)
			return &sdk.TableMoveOutput{Table: tableMidTurn()}, nil
		}).Times(2)

	h := &Handler{manager: mgr, characters: anyMemberOwnedBy(ctrl, "alice"), now: func() time.Time { return tableClock }}
	ctx := auth.WithPlayerID(context.Background(), "alice")
	turn := func(move string) *sessionpb.TableMoveRequest {
		return &sessionpb.TableMoveRequest{Session: tableSession, Member: tableMember, TableId: tableID,
			Move: &sessionpb.TableMoveRequest_Turn{Turn: &sessionpb.TableTurn{Index: 2, Face: 3, Move: move}}}
	}
	_, err := h.TableMove(ctx, turn("palm (placeholder)"))
	require.NoError(t, err)
	_, err = h.TableMove(ctx, turn(""))
	require.NoError(t, err)

	require.Len(t, got, 2)
	require.Equal(t, sdk.TableMoveTurn, got[0].Kind)
	require.Equal(t, 2, got[0].Index)
	require.Equal(t, 3, got[0].Face)
	require.Equal(t, "palm (placeholder)", got[0].Move, "the name goes as sent")
	require.Empty(t, got[1].Move, "an empty name is today's turn")
}
