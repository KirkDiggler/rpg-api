package sessionv1alpha1

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
	"google.golang.org/grpc/codes"

	sdk "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/session"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/tableplay"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
	"github.com/KirkDiggler/rpg-api/internal/auth"
	sessionv1alpha1mock "github.com/KirkDiggler/rpg-api/internal/handlers/dnd5e/session/v1alpha1/mock"
)

// TestListTables_ForeignMember_IsRefusedBeforeTheSDK: a client cannot read
// the tables as another player's character. The manager mock expects nothing.
func TestListTables_ForeignMember_IsRefusedBeforeTheSDK(t *testing.T) {
	ctrl := gomock.NewController(t)
	mgr := sessionv1alpha1mock.NewMockManager(ctrl)

	h := &Handler{manager: mgr, characters: ownedCharacterRepo(ctrl, "char-bob", "bob")}
	ctx := auth.WithPlayerID(context.Background(), "alice")
	_, err := h.ListTables(ctx, &sessionpb.ListTablesRequest{Session: tableSession, Member: "char-bob"})
	requireCode(t, err, codes.PermissionDenied)
}

// TestListTables_ACharacterNotInTheRunIsRefused: the caller owns the
// character, but the run's view says it is no member; the read answers
// NOT_FOUND and shows no table (rpg-project#1505).
func TestListTables_ACharacterNotInTheRunIsRefused(t *testing.T) {
	ctrl := gomock.NewController(t)
	mgr := sessionv1alpha1mock.NewMockManager(ctrl)
	mgr.EXPECT().Tables(gomock.Any(), &sdk.TablesInput{Session: tableSession, Member: "char-outsider"}).
		Return(nil, fmt.Errorf("tables: %w", sdk.ErrNoMember))

	h := &Handler{manager: mgr, characters: ownedCharacterRepo(ctrl, "char-outsider", "alice")}
	ctx := auth.WithPlayerID(context.Background(), "alice")
	resp, err := h.ListTables(ctx, &sessionpb.ListTablesRequest{Session: tableSession, Member: "char-outsider"})
	requireCode(t, err, codes.NotFound)
	require.Nil(t, resp)
}

func TestListTables_EveryTableInOrder(t *testing.T) {
	ctrl := gomock.NewController(t)
	mgr := sessionv1alpha1mock.NewMockManager(ctrl)
	mgr.EXPECT().Tables(gomock.Any(), &sdk.TablesInput{Session: tableSession, Member: tableMember}).
		Return(&sdk.TablesOutput{Tables: []tableplay.View{{ID: "mess-hall-table"}, {ID: "barracks-table"}}}, nil)

	h := &Handler{manager: mgr, characters: anyMemberOwnedBy(ctrl, "alice")}
	ctx := auth.WithPlayerID(context.Background(), "alice")
	resp, err := h.ListTables(ctx, &sessionpb.ListTablesRequest{Session: tableSession, Member: tableMember})
	require.NoError(t, err)
	require.Len(t, resp.GetTables(), 2)
	require.Equal(t, "mess-hall-table", resp.GetTables()[0].GetId())
	require.Equal(t, "barracks-table", resp.GetTables()[1].GetId())
}

// TestListTables_ARunWithNoTableAnswersAnEmptyList: no table is an empty
// answer, never an error.
func TestListTables_ARunWithNoTableAnswersAnEmptyList(t *testing.T) {
	ctrl := gomock.NewController(t)
	mgr := sessionv1alpha1mock.NewMockManager(ctrl)
	mgr.EXPECT().Tables(gomock.Any(), &sdk.TablesInput{Session: tableSession, Member: tableMember}).
		Return(&sdk.TablesOutput{}, nil)

	h := &Handler{manager: mgr, characters: anyMemberOwnedBy(ctrl, "alice")}
	ctx := auth.WithPlayerID(context.Background(), "alice")
	resp, err := h.ListTables(ctx, &sessionpb.ListTablesRequest{Session: tableSession, Member: tableMember})
	require.NoError(t, err)
	require.Empty(t, resp.GetTables())
}
