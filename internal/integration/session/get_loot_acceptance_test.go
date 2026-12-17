package session_test

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
	storypb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha2"
	"github.com/KirkDiggler/rpg-api/internal/auth"
	tkcharacter "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/character"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/shared"
)

const (
	bodySwordRef = "dnd5e:weapons:longsword"
	bodyArmorRef = "dnd5e:armor:chain-shirt"
)

func serveLootSession(t *testing.T, h *acceptanceHarness) *grpc.ClientConn {
	t.Helper()
	lis := bufconn.Listen(1 << 20)
	cfg := &auth.InterceptorConfig{DevMode: true}
	srv := grpc.NewServer(
		grpc.UnaryInterceptor(auth.UnaryAuthInterceptor(nil, nil, cfg)),
		grpc.StreamInterceptor(auth.StreamAuthInterceptor(nil, nil, cfg)),
	)
	sessionpb.RegisterSessionServiceServer(srv, h.handler)
	storypb.RegisterStoryServiceServer(srv, h.story)
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)
	conn, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return lis.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

func lootPlayer(t *testing.T, member string) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	t.Cleanup(cancel)
	return metadata.AppendToOutgoingContext(ctx, "authorization", "Dev "+playerOf(member))
}

func (s *bodyArmsSuite) TestGetLootIsPrivateAndDoesNotSave() {
	h, high := s.launchBody(false)
	s.downBody(h, high)
	conn := serveLootSession(s.T(), h)
	looter := lootPlayer(s.T(), bodyLooter)
	witness := lootPlayer(s.T(), bodyWitness)
	story := storypb.NewStoryServiceClient(conn)
	sheet := storedSheetOf(s.T(), h.charRepo, bodyLooter)
	version := checkpointVersion(s.T(), h)
	runKey := "session:v1alpha1:" + bodyArmsRun
	runBefore, err := h.redis.Get(s.T().Context(), runKey).Result()
	s.Require().NoError(err)

	page, err := story.GetStory(witness, &storypb.GetStoryRequest{Session: bodyArmsRun, Member: bodyWitness})
	s.Require().NoError(err)
	s.Require().NotEmpty(page.GetActs(), "the witness has a replay to establish the subscription")
	stream, err := story.StreamEvents(witness, &storypb.StreamEventsRequest{Session: bodyArmsRun, Member: bodyWitness})
	s.Require().NoError(err)
	for _, replay := range page.GetActs() {
		envelope, recvErr := stream.Recv()
		s.Require().NoError(recvErr)
		s.Require().Equal(replay.GetId(), envelope.GetAct().GetId())
	}

	look, err := sessionpb.NewSessionServiceClient(conn).GetLoot(looter, &sessionpb.GetLootRequest{
		Session: bodyArmsRun, Member: bodyLooter, Target: bodyArmsTarget, Range: 4,
	})
	s.Require().NoError(err)
	s.Require().Len(look.GetItems(), 2)
	s.ElementsMatch([]string{bodySwordRef, bodyArmorRef}, []string{look.GetItems()[0].GetId(), look.GetItems()[1].GetId()})
	next := make(chan string, 1)
	go func() {
		envelope, recvErr := stream.Recv()
		if recvErr != nil {
			next <- recvErr.Error()
			return
		}
		next <- envelope.String()
	}()
	select {
	case got := <-next:
		s.Fail("witness stream must stay quiet for the look", "%s", got)
	case <-time.After(50 * time.Millisecond):
	}
	s.Equal(sheet, storedSheetOf(s.T(), h.charRepo, bodyLooter))
	s.Equal(version, checkpointVersion(s.T(), h), "no encounter checkpoint save")
	runAfter, err := h.redis.Get(s.T().Context(), runKey).Result()
	s.Require().NoError(err)
	s.Equal(runBefore, runAfter)
}

func (s *bodyArmsSuite) TestLootLeavesArmorForTheNextLook() {
	h, high := s.launchBody(false)
	s.downBody(h, high)
	client := sessionpb.NewSessionServiceClient(serveLootSession(s.T(), h))
	ctx := lootPlayer(s.T(), bodyLooter)
	_, err := client.Loot(ctx, &sessionpb.LootRequest{
		Session: bodyArmsRun, Member: bodyLooter, Target: bodyArmsTarget, Range: 4, Leave: []string{bodyArmorRef},
	})
	s.Require().NoError(err)
	s.Require().ElementsMatch([]tkcharacter.InventoryItemData{
		{Type: shared.EquipmentTypeWeapon, ID: "longsword", Quantity: 2},
	}, storedSheetOf(s.T(), h.charRepo, bodyLooter).Inventory, "only the weapon joined Alice's starting inventory")
	look, err := client.GetLoot(ctx, &sessionpb.GetLootRequest{
		Session: bodyArmsRun, Member: bodyLooter, Target: bodyArmsTarget, Range: 4,
	})
	s.Require().NoError(err)
	s.Require().Len(look.GetItems(), 1)
	s.Equal(bodyArmorRef, look.GetItems()[0].GetId())
}

func (s *bodyArmsSuite) TestGetLootRefusesForeignMemberLikeLoot() {
	h, high := s.launchBody(false)
	s.downBody(h, high)
	client := sessionpb.NewSessionServiceClient(serveLootSession(s.T(), h))
	ctx := lootPlayer(s.T(), bodyLooter)
	_, takeErr := client.Loot(ctx, &sessionpb.LootRequest{Session: bodyArmsRun, Member: bodyWitness, Target: bodyArmsTarget, Range: 4})
	s.Require().Equal(codes.PermissionDenied, status.Code(takeErr), "%v", takeErr)
	_, lookErr := client.GetLoot(ctx, &sessionpb.GetLootRequest{Session: bodyArmsRun, Member: bodyWitness, Target: bodyArmsTarget, Range: 4})
	s.Require().Equal(status.Code(takeErr), status.Code(lookErr), "%v", lookErr)
	s.Equal(status.Convert(takeErr).Message(), status.Convert(lookErr).Message())
}

func (s *bodyArmsSuite) TestGetLootRefusesStandingTargetLikeLoot() {
	h, _ := s.launchBody(false)
	client := sessionpb.NewSessionServiceClient(serveLootSession(s.T(), h))
	ctx := lootPlayer(s.T(), bodyLooter)
	_, takeErr := client.Loot(ctx, &sessionpb.LootRequest{Session: bodyArmsRun, Member: bodyLooter, Target: bodyArmsTarget, Range: 4})
	s.Require().Equal(codes.FailedPrecondition, status.Code(takeErr), "%v", takeErr)
	_, lookErr := client.GetLoot(ctx, &sessionpb.GetLootRequest{Session: bodyArmsRun, Member: bodyLooter, Target: bodyArmsTarget, Range: 4})
	s.Equal(status.Code(takeErr), status.Code(lookErr), "%v", lookErr)
}

func (s *lootablePlacementSuite) TestGetLootRefusesUnshownPlacementAsNotFound() {
	s.Require().NotNil(s.sighting(lootObserver), "the placement exists on the other side of the divider")
	s.Require().Nil(s.sighting(unseenMember), "Bob was never shown it")
	client := sessionpb.NewSessionServiceClient(serveLootSession(s.T(), s.h))
	ctx := lootPlayer(s.T(), unseenMember)
	_, takeErr := client.Loot(ctx, &sessionpb.LootRequest{Session: lootableRun, Member: unseenMember, Target: lootableSword})
	s.Require().Equal(codes.NotFound, status.Code(takeErr), "%v", takeErr)
	_, lookErr := client.GetLoot(ctx, &sessionpb.GetLootRequest{Session: lootableRun, Member: unseenMember, Target: lootableSword})
	s.Equal(codes.NotFound, status.Code(lookErr), "%v", lookErr)
}
