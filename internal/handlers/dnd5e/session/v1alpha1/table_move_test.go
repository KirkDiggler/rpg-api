package sessionv1alpha1

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/proto"

	"github.com/KirkDiggler/rpg-toolkit/play/tablegame"
	sdk "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/session"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/tableplay"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
	"github.com/KirkDiggler/rpg-api/internal/auth"
	"github.com/KirkDiggler/rpg-api/internal/handlers/dnd5e/session/tableconv"
	sessionv1alpha1mock "github.com/KirkDiggler/rpg-api/internal/handlers/dnd5e/session/v1alpha1/mock"
)

const (
	tableSession = "sess-1"
	tableMember  = "char-alice"
	tableID      = "mess-hall-table"
)

// tableMidTurn is a Lady's Favor table with a hand open and the player active.
func tableMidTurn() tableplay.View {
	return tableplay.View{
		ID:   tableID,
		Name: "The mess hall table",
		Game: tableplay.Game{
			ID:   "ladys-favor",
			Name: "Lady's Favor",
			Rules: tablegame.Rules{
				Dice: 5, Sides: 6, KeepAtLeast: 1, FaceScores: []int{1, 2, 0, 4, 5, 6}, Low: true,
			},
			Slots: []string{"Wish", "Wager", "Leap", "Favor", "Fortune"},
		},
		Stake: 20,
		Seats: []tableplay.SeatView{
			{Member: "off-duty-gambler-1", Guard: true, Purse: 300},
			{Member: "off-duty-gambler-2", Guard: true, Purse: 280},
			{Member: tableMember},
		},
		Button: "off-duty-gambler-1",
		Carry:  1,
		Hands:  2,
		Hand: &tableplay.HandView{
			Pot:    61,
			Active: tableMember,
			Seats: []tableplay.HandSeatView{
				{Member: "off-duty-gambler-1", Kept: []int{3, 1, 1, 3, 3}, Done: true, Total: 2},
				{Member: tableMember, Kept: []int{1}, Rolled: []int{6, 5, 3, 2}, Total: 1},
			},
		},
	}
}

func sitRequest() *sessionpb.TableMoveRequest {
	return &sessionpb.TableMoveRequest{
		Session: tableSession, Member: tableMember, TableId: tableID,
		Move: &sessionpb.TableMoveRequest_Sit{Sit: &sessionpb.TableSit{}},
	}
}

func TestTableMove_Unauthenticated_Errors(t *testing.T) {
	ctrl := gomock.NewController(t)
	h := &Handler{characters: anyMemberOwnedBy(ctrl, "alice")}
	_, err := h.TableMove(context.Background(), sitRequest())
	requireCode(t, err, codes.Unauthenticated)
}

func TestTableMove_EmptyMember_IsRefused(t *testing.T) {
	ctrl := gomock.NewController(t)
	mgr := sessionv1alpha1mock.NewMockManager(ctrl)

	h := &Handler{manager: mgr, characters: anyMemberOwnedBy(ctrl, "alice")}
	ctx := auth.WithPlayerID(context.Background(), "alice")
	req := sitRequest()
	req.Member = ""
	_, err := h.TableMove(ctx, req)
	requireCode(t, err, codes.InvalidArgument)
}

// TestTableMove_ForeignMember_IsRefusedBeforeTheSDK is the binding: the
// member reaches the SDK only when the caller owns it. The manager mock
// expects nothing.
func TestTableMove_ForeignMember_IsRefusedBeforeTheSDK(t *testing.T) {
	ctrl := gomock.NewController(t)
	mgr := sessionv1alpha1mock.NewMockManager(ctrl)

	h := &Handler{manager: mgr, characters: ownedCharacterRepo(ctrl, "char-bob", "bob")}
	ctx := auth.WithPlayerID(context.Background(), "alice")
	req := sitRequest()
	req.Member = "char-bob"
	_, err := h.TableMove(ctx, req)
	requireCode(t, err, codes.PermissionDenied)
}

// TestTableMove_EachMoveReachesTheSDKAsItsKind: the request's move arm is the
// SDK's kind, and a keep's picks arrive in the order sent.
func TestTableMove_EachMoveReachesTheSDKAsItsKind(t *testing.T) {
	for name, tc := range map[string]struct {
		set   func(req *sessionpb.TableMoveRequest)
		kind  sdk.TableMoveKind
		picks []int
	}{
		"sit": {
			set: func(req *sessionpb.TableMoveRequest) {
				req.Move = &sessionpb.TableMoveRequest_Sit{Sit: &sessionpb.TableSit{}}
			},
			kind: sdk.TableMoveSit,
		},
		"leave": {
			set: func(req *sessionpb.TableMoveRequest) {
				req.Move = &sessionpb.TableMoveRequest_Leave{Leave: &sessionpb.TableLeave{}}
			},
			kind: sdk.TableMoveLeave,
		},
		"sit out": {
			set: func(req *sessionpb.TableMoveRequest) {
				req.Move = &sessionpb.TableMoveRequest_SitOut{SitOut: &sessionpb.TableSitOut{Out: true}}
			},
			kind: sdk.TableMoveSitOut,
		},
		"sit in": {
			set: func(req *sessionpb.TableMoveRequest) {
				req.Move = &sessionpb.TableMoveRequest_SitOut{SitOut: &sessionpb.TableSitOut{Out: false}}
			},
			kind: sdk.TableMoveSitIn,
		},
		"deal": {
			set: func(req *sessionpb.TableMoveRequest) {
				req.Move = &sessionpb.TableMoveRequest_Deal{Deal: &sessionpb.TableDeal{}}
			},
			kind: sdk.TableMoveDeal,
		},
		"roll": {
			set: func(req *sessionpb.TableMoveRequest) {
				req.Move = &sessionpb.TableMoveRequest_Roll{Roll: &sessionpb.TableRoll{}}
			},
			kind: sdk.TableMoveRoll,
		},
		"keep": {
			set: func(req *sessionpb.TableMoveRequest) {
				req.Move = &sessionpb.TableMoveRequest_Keep{Keep: &sessionpb.TableKeep{Picks: []int32{2, 0}}}
			},
			kind:  sdk.TableMoveKeep,
			picks: []int{2, 0},
		},
	} {
		t.Run(name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			mgr := sessionv1alpha1mock.NewMockManager(ctrl)
			mgr.EXPECT().TableMove(gomock.Any(), &sdk.TableMoveInput{
				Session: tableSession, Member: tableMember, Table: tableID, Kind: tc.kind, Picks: tc.picks,
			}).Return(&sdk.TableMoveOutput{}, nil)

			h := &Handler{manager: mgr, characters: anyMemberOwnedBy(ctrl, "alice")}
			ctx := auth.WithPlayerID(context.Background(), "alice")
			req := &sessionpb.TableMoveRequest{Session: tableSession, Member: tableMember, TableId: tableID}
			tc.set(req)
			_, err := h.TableMove(ctx, req)
			require.NoError(t, err)
		})
	}
}

// TestTableMove_NoMove_IsRefusedBeforeTheSDK: a request that names no move is
// the request's own defect. The manager mock expects nothing.
func TestTableMove_NoMove_IsRefusedBeforeTheSDK(t *testing.T) {
	ctrl := gomock.NewController(t)
	mgr := sessionv1alpha1mock.NewMockManager(ctrl)

	h := &Handler{manager: mgr, characters: anyMemberOwnedBy(ctrl, "alice")}
	ctx := auth.WithPlayerID(context.Background(), "alice")
	_, err := h.TableMove(ctx, &sessionpb.TableMoveRequest{
		Session: tableSession, Member: tableMember, TableId: tableID,
	})
	requireCode(t, err, codes.InvalidArgument)
}

func TestTableMove_AnswersTheTableAndTheTwoReports(t *testing.T) {
	ctrl := gomock.NewController(t)
	mgr := sessionv1alpha1mock.NewMockManager(ctrl)
	view := tableMidTurn()
	mgr.EXPECT().TableMove(gomock.Any(), gomock.Any()).Return(&sdk.TableMoveOutput{
		Table: view,
		Saved: sdk.SaveReport{Written: []string{"encounter"}},
	}, nil)

	h := &Handler{manager: mgr, characters: anyMemberOwnedBy(ctrl, "alice")}
	ctx := auth.WithPlayerID(context.Background(), "alice")
	resp, err := h.TableMove(ctx, sitRequest())
	require.NoError(t, err)
	require.Equal(t, tableID, resp.GetTable().GetId())
	require.True(t, proto.Equal(tableconv.GameTableToProto(view), resp.GetTable()), "the table is the one converter's spelling")
	require.Equal(t, []string{"encounter"}, resp.GetSaved().GetWritten())
	require.False(t, resp.GetDelivery().GetFailed())
}

func TestTableMove_ARefusalMapsThroughSdkerr(t *testing.T) {
	for name, tc := range map[string]struct {
		refusal error
		want    codes.Code
	}{
		"not your turn": {sdk.ErrNotYourTurn, codes.FailedPrecondition},
		"no table":      {sdk.ErrNoTable, codes.NotFound},
		"bad move":      {sdk.ErrBadTableMove, codes.InvalidArgument},
	} {
		t.Run(name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			mgr := sessionv1alpha1mock.NewMockManager(ctrl)
			mgr.EXPECT().TableMove(gomock.Any(), gomock.Any()).
				Return(nil, fmt.Errorf("table move: %w", tc.refusal))

			h := &Handler{manager: mgr, characters: anyMemberOwnedBy(ctrl, "alice")}
			ctx := auth.WithPlayerID(context.Background(), "alice")
			_, err := h.TableMove(ctx, sitRequest())
			requireCode(t, err, tc.want)
		})
	}
}
