package sessionv1alpha1

import (
	"context"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"
	"go.uber.org/mock/gomock"
	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/proto"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
	"github.com/KirkDiggler/rpg-api/internal/auth"
	sessionmock "github.com/KirkDiggler/rpg-api/internal/handlers/dnd5e/session/v1alpha1/mock"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/encounter"
	sdk "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/session"
)

type lootPreviewSuite struct {
	suite.Suite
	ctrl *gomock.Controller
	mgr  *sessionmock.MockManager
}

func TestLootPreviewSuite(t *testing.T) { suite.Run(t, new(lootPreviewSuite)) }

func (s *lootPreviewSuite) SetupTest() {
	s.ctrl = gomock.NewController(s.T())
	s.mgr = sessionmock.NewMockManager(s.ctrl)
}

func (s *lootPreviewSuite) TestUnauthenticated() {
	h := &Handler{manager: s.mgr, characters: anyMemberOwnedBy(s.ctrl, "alice")}
	_, err := h.GetLoot(context.Background(), &sessionpb.GetLootRequest{Session: "run", Member: "alice", Target: "body"})
	requireCode(s.T(), err, codes.Unauthenticated)
}

func (s *lootPreviewSuite) TestEmptyMember() {
	h := &Handler{manager: s.mgr, characters: anyMemberOwnedBy(s.ctrl, "alice")}
	ctx := auth.WithPlayerID(context.Background(), "alice")
	_, err := h.GetLoot(ctx, &sessionpb.GetLootRequest{Session: "run", Target: "body"})
	requireCode(s.T(), err, codes.InvalidArgument)
}

func (s *lootPreviewSuite) TestForeignMemberRefusedBeforeTheSDK() {
	// No manager expectation: a foreign member must never reach the read.
	h := &Handler{manager: s.mgr, characters: ownedCharacterRepo(s.ctrl, "char-bob", "bob")}
	ctx := auth.WithPlayerID(context.Background(), "alice")
	_, err := h.GetLoot(ctx, &sessionpb.GetLootRequest{Session: "run", Member: "char-bob", Target: "body"})
	requireCode(s.T(), err, codes.PermissionDenied)
}

func (s *lootPreviewSuite) TestRoutesVerbatimAndMapsEveryField() {
	ctx := auth.WithPlayerID(context.Background(), "alice")
	s.mgr.EXPECT().LootPreview(ctx, &sdk.LootPreviewInput{
		Session: "my-run", Member: "my-member", Target: "target-1", Range: 4,
	}).Return(&sdk.LootPreviewOutput{
		Items: []sdk.LootPreviewItem{
			{ID: "dnd5e:equipment:arrows-20", Name: "Arrow bundle", Count: 3},
			{ID: "cloak-1a2b", Name: "Watch cloak", Count: 1, Owned: true},
		},
		Held: []sdk.LootPreviewHeld{{ID: "hall/key-2", Words: "Copper key"}},
	}, nil)
	h := &Handler{manager: s.mgr, characters: ownedCharacterRepo(s.ctrl, "my-member", "alice")}
	got, err := h.GetLoot(ctx, &sessionpb.GetLootRequest{
		Session: "my-run", Member: "my-member", Target: "target-1", Range: 4,
	})
	s.Require().NoError(err)
	want := &sessionpb.GetLootResponse{
		Items: []*sessionpb.LootItem{
			{Id: "dnd5e:equipment:arrows-20", Name: "Arrow bundle", Count: 3},
			{Id: "cloak-1a2b", Name: "Watch cloak", Count: 1, Owned: true},
		},
		Held: []*sessionpb.LootHeld{{Id: "hall/key-2", Name: "Copper key"}},
	}
	s.True(proto.Equal(want, got), "want %v; got %v", want, got)
}

func (s *lootPreviewSuite) TestRefusalsMapLikeLoot() {
	for _, tc := range []struct {
		name string
		err  error
		code codes.Code
	}{
		{"missing target ID", sdk.ErrNoMemberID, codes.InvalidArgument},
		{"missing session", sdk.ErrNoSession, codes.NotFound},
		{"unshown placement", sdk.ErrNoMember, codes.NotFound},
		{"standing target", sdk.ErrNotDown, codes.FailedPrecondition},
		{"out of reach", sdk.ErrOutOfRange, codes.FailedPrecondition},
		{"cannot act", sdk.ErrCannotAct, codes.FailedPrecondition},
		{"already taken", sdk.ErrAlreadyHeld, codes.FailedPrecondition},
		{"not an item", encounter.ErrNotAnItem, codes.FailedPrecondition},
	} {
		s.Run(tc.name, func() {
			ctrl := gomock.NewController(s.T())
			mgr := sessionmock.NewMockManager(ctrl)
			refusal := fmt.Errorf("refusal: %w", tc.err)
			mgr.EXPECT().Loot(gomock.Any(), gomock.Any()).Return(nil, refusal)
			mgr.EXPECT().LootPreview(gomock.Any(), gomock.Any()).Return(nil, refusal)
			h := &Handler{manager: mgr, characters: anyMemberOwnedBy(ctrl, "alice")}
			ctx := auth.WithPlayerID(context.Background(), "alice")
			_, lootErr := h.Loot(ctx, &sessionpb.LootRequest{Session: "run", Member: "alice", Target: "target"})
			requireCode(s.T(), lootErr, tc.code)
			_, lookErr := h.GetLoot(ctx, &sessionpb.GetLootRequest{Session: "run", Member: "alice", Target: "target"})
			requireCode(s.T(), lookErr, tc.code)
		})
	}
}

func (s *lootPreviewSuite) TestLootForwardsLeaveVerbatim() {
	// Include order and a duplicate so the handler cannot normalize the list.
	s.requireLootLeave([]string{"dnd5e:armor:chain-shirt", "site-item-1", "dnd5e:armor:chain-shirt"},
		[]string{"dnd5e:armor:chain-shirt", "site-item-1", "dnd5e:armor:chain-shirt"})
}

func (s *lootPreviewSuite) TestLootForwardsNoneWhenLeaveIsEmpty() {
	s.requireLootLeave(nil, nil)
	s.requireLootLeave([]string{}, []string{})
}

func (s *lootPreviewSuite) requireLootLeave(leave, want []string) {
	s.T().Helper()
	ctx := auth.WithPlayerID(context.Background(), "alice")
	s.mgr.EXPECT().Loot(ctx, &sdk.LootInput{Session: "run", Member: "alice", Target: "body", Range: 4, Leave: want}).
		Return(&sdk.LootOutput{}, nil)
	h := &Handler{manager: s.mgr, characters: anyMemberOwnedBy(s.ctrl, "alice")}
	_, err := h.Loot(ctx, &sessionpb.LootRequest{Session: "run", Member: "alice", Target: "body", Range: 4, Leave: leave})
	require.NoError(s.T(), err)
}
