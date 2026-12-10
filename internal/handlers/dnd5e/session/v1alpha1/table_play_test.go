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
