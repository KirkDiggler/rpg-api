package sessionv1alpha1

import (
	"context"
	"fmt"
	"testing"
	"time"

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

// tableClock is the server's time in these tests.
var tableClock = time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)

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
		set         func(req *sessionpb.TableMoveRequest)
		kind        sdk.TableMoveKind
		picks       []int
		index, face int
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
		"show": {
			set: func(req *sessionpb.TableMoveRequest) {
				req.Move = &sessionpb.TableMoveRequest_Show{Show: &sessionpb.TableShow{}}
			},
			kind: sdk.TableMoveShow,
		},
		"watch": {
			set: func(req *sessionpb.TableMoveRequest) {
				req.Move = &sessionpb.TableMoveRequest_Watch{Watch: &sessionpb.TableWatch{}}
			},
			kind: sdk.TableMoveWatch,
		},
		"turn": {
			set: func(req *sessionpb.TableMoveRequest) {
				req.Move = &sessionpb.TableMoveRequest_Turn{Turn: &sessionpb.TableTurn{Index: 2, Face: 1}}
			},
			kind:  sdk.TableMoveTurn,
			index: 2, face: 1,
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
			// Every move is stamped with the server's own clock, whatever its
			// kind: a roll or a show with no time would be refused, so the
			// zero time must be unreachable from a client.
			mgr.EXPECT().TableMove(gomock.Any(), &sdk.TableMoveInput{
				Session: tableSession, Member: tableMember, Table: tableID, Kind: tc.kind, Picks: tc.picks,
				Index: tc.index, Face: tc.face, At: tableClock,
			}).Return(&sdk.TableMoveOutput{}, nil)

			h := &Handler{manager: mgr, characters: anyMemberOwnedBy(ctrl, "alice"), now: func() time.Time { return tableClock }}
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

	h := &Handler{manager: mgr, characters: anyMemberOwnedBy(ctrl, "alice"), now: func() time.Time { return tableClock }}
	ctx := auth.WithPlayerID(context.Background(), "alice")
	resp, err := h.TableMove(ctx, sitRequest())
	require.NoError(t, err)
	require.Equal(t, tableID, resp.GetTable().GetId())
	require.True(t, proto.Equal(tableconv.StampPerViewer(tableconv.GameTableToProto(view), tableClock), resp.GetTable()), "the table is the one converter's spelling, stamped with the server's now")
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
		"no cup":        {sdk.ErrNoCup, codes.FailedPrecondition},
		"beat":          {sdk.ErrBeatNotPassed, codes.FailedPrecondition},
		"not shown":     {sdk.ErrNotShown, codes.FailedPrecondition},
		"watching":      {sdk.ErrAlreadyWatching, codes.FailedPrecondition},
		"turned":        {sdk.ErrAlreadyTurned, codes.FailedPrecondition},
		"no cheat":      {sdk.ErrCheatNotAllowed, codes.FailedPrecondition},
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

// TestTableMove_WithoutAnInjectedClockTheWallClockStampsEveryMove: a handler
// built with no clock still stamps the move, so the session's "no time for
// this move" refusal is unreachable from a client.
func TestTableMove_WithoutAnInjectedClockTheWallClockStampsEveryMove(t *testing.T) {
	ctrl := gomock.NewController(t)
	mgr := sessionv1alpha1mock.NewMockManager(ctrl)
	var got time.Time
	mgr.EXPECT().TableMove(gomock.Any(), gomock.Any()).DoAndReturn(
		func(_ context.Context, in *sdk.TableMoveInput) (*sdk.TableMoveOutput, error) {
			got = in.At
			return &sdk.TableMoveOutput{}, nil
		})

	h := &Handler{manager: mgr, characters: anyMemberOwnedBy(ctrl, "alice")}
	ctx := auth.WithPlayerID(context.Background(), "alice")
	before := time.Now()
	_, err := h.TableMove(ctx, &sessionpb.TableMoveRequest{
		Session: tableSession, Member: tableMember, TableId: tableID,
		Move: &sessionpb.TableMoveRequest_Show{Show: &sessionpb.TableShow{}},
	})
	require.NoError(t, err)
	require.False(t, got.IsZero(), "a show always carries a time")
	require.False(t, got.Before(before))
}

// TestTableMove_TheCupRefusalsKeepTheirSentence: each refusal reaches the
// player in the words the session wrote.
func TestTableMove_TheCupRefusalsKeepTheirSentence(t *testing.T) {
	for name, tc := range map[string]struct {
		sentinel error
		sentence string
	}{
		"no cup":    {sdk.ErrNoCup, "You have no roll under the cup to show."},
		"beat":      {sdk.ErrBeatNotPassed, "The roll has not been under the cup long enough to show yet."},
		"not shown": {sdk.ErrNotShown, "Show the roll under the cup to the table first."},
		"dealt out": {sdk.ErrNotAtTable, "You were not dealt in to this hand, so you cannot do that."},
		"watching":  {sdk.ErrAlreadyWatching, "You are already watching this hand."},
		"turned":    {sdk.ErrAlreadyTurned, "You have turned 2 dice this hand, the most this table's game allows."},
		"turned 1":  {sdk.ErrAlreadyTurned, "You have turned 1 die this hand, the most this table's game allows."},
		"no cheat":  {sdk.ErrCheatNotAllowed, "This table does not allow that."},
	} {
		t.Run(name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			mgr := sessionv1alpha1mock.NewMockManager(ctrl)
			mgr.EXPECT().TableMove(gomock.Any(), gomock.Any()).
				Return(nil, fmt.Errorf("table move: %w: %s", tc.sentinel, tc.sentence))

			h := &Handler{manager: mgr, characters: anyMemberOwnedBy(ctrl, "alice")}
			ctx := auth.WithPlayerID(context.Background(), "alice")
			_, err := h.TableMove(ctx, sitRequest())
			requireCode(t, err, codes.FailedPrecondition)
			require.Contains(t, err.Error(), tc.sentence)
		})
	}
}

// TestTableMove_PlayOnReachesTheSDK: the nudge arm is the SDK's play_on kind. It
// carries nothing but who, which table and the server's time: no pick, index
// or face is read for it.
func TestTableMove_PlayOnReachesTheSDK(t *testing.T) {
	ctrl := gomock.NewController(t)
	mgr := sessionv1alpha1mock.NewMockManager(ctrl)
	mgr.EXPECT().TableMove(gomock.Any(), &sdk.TableMoveInput{
		Session: tableSession, Member: tableMember, Table: tableID, Kind: sdk.TableMovePlayOn, At: tableClock,
	}).Return(&sdk.TableMoveOutput{}, nil)

	h := &Handler{manager: mgr, characters: anyMemberOwnedBy(ctrl, "alice"), now: func() time.Time { return tableClock }}
	ctx := auth.WithPlayerID(context.Background(), "alice")
	_, err := h.TableMove(ctx, &sessionpb.TableMoveRequest{
		Session: tableSession, Member: tableMember, TableId: tableID,
		Move: &sessionpb.TableMoveRequest_PlayOn{PlayOn: &sessionpb.TablePlayOn{}},
	})
	require.NoError(t, err)
}

// TestTableMove_ANudgeWithNothingDueIsASuccessWithTheTableUnchanged: the session
// answers a nudge that has nothing due with the table as it was and an empty
// save and delivery report. That is a 200, never an error: two clients nudging at
// once must both be answered. Its mutant: the handler refusing an answer whose
// save report is empty (InvalidArgument) makes this fail on the NoError line.
func TestTableMove_ANudgeWithNothingDueIsASuccessWithTheTableUnchanged(t *testing.T) {
	ctrl := gomock.NewController(t)
	mgr := sessionv1alpha1mock.NewMockManager(ctrl)
	view := tableMidTurn()
	mgr.EXPECT().TableMove(gomock.Any(), gomock.Any()).Return(&sdk.TableMoveOutput{Table: view}, nil)

	h := &Handler{manager: mgr, characters: anyMemberOwnedBy(ctrl, "alice"), now: func() time.Time { return tableClock }}
	ctx := auth.WithPlayerID(context.Background(), "alice")
	resp, err := h.TableMove(ctx, &sessionpb.TableMoveRequest{
		Session: tableSession, Member: tableMember, TableId: tableID,
		Move: &sessionpb.TableMoveRequest_PlayOn{PlayOn: &sessionpb.TablePlayOn{}},
	})
	require.NoError(t, err)
	require.True(t, proto.Equal(tableconv.StampPerViewer(tableconv.GameTableToProto(view), tableClock), resp.GetTable()), "the table is as it was")
	require.Empty(t, resp.GetSaved().GetWritten(), "nothing was saved")
	require.Empty(t, resp.GetSaved().GetFailed())
	require.False(t, resp.GetDelivery().GetFailed(), "nothing was told")
}
