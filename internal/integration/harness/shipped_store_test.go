package harness_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/stretchr/testify/suite"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	lobbypb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/lobby/v1alpha1"
	characterpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/v1alpha1"
	"github.com/KirkDiggler/rpg-api/internal/dungeons"
	"github.com/KirkDiggler/rpg-api/internal/dungeons/dungeonstest"
	"github.com/KirkDiggler/rpg-api/internal/integration/harness"
)

type ShippedStoreSuite struct{ suite.Suite }

func TestShippedStoreSuite(t *testing.T) { suite.Run(t, new(ShippedStoreSuite)) }

func (s *ShippedStoreSuite) stageShelf() string {
	s.T().Helper()
	dir := s.T().TempDir()
	raw := dungeonstest.AsKey(s.T(), dungeonstest.WorkshopRoomYAML(s.T()),
		dungeonstest.WorkshopRoomKey, dungeons.DefaultKey)
	s.Require().NoError(os.WriteFile(filepath.Join(dir, dungeons.DefaultKey+".yaml"), raw, 0o600))
	return dir
}

func (s *ShippedStoreSuite) compileShelf(dir string) *dungeons.FileRegistry {
	s.T().Helper()
	store, closeShelf, err := dungeonstest.CompileShelf(dir)
	s.Require().NoError(err)
	s.T().Cleanup(closeShelf)
	return store
}

func (s *ShippedStoreSuite) server(cfg *harness.Config) *harness.TestServer {
	s.T().Helper()
	redis := miniredis.RunT(s.T())
	server, err := harness.NewWithRedis(context.Background(), cfg, redis.Addr())
	s.Require().NoError(err)
	s.T().Cleanup(server.Close)
	return server
}

func (s *ShippedStoreSuite) caller() context.Context {
	s.T().Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	s.T().Cleanup(cancel)
	return metadata.AppendToOutgoingContext(ctx, "authorization", "Dev shelf-reader")
}

func (s *ShippedStoreSuite) requireShelf(server *harness.TestServer) {
	s.T().Helper()
	out, err := server.LobbyClient.ListDungeons(s.caller(), &lobbypb.ListDungeonsRequest{})
	s.Require().NoError(err)
	s.Require().Len(out.GetDungeons(), 1)
	s.Equal(dungeons.DefaultKey, out.GetDungeons()[0].GetKey())
	s.Equal("Workshop", out.GetDungeons()[0].GetName())
}

func (s *ShippedStoreSuite) TestBorrowedShelfOutlivesSourceAndServer() {
	dir := s.stageShelf()
	store := s.compileShelf(dir)
	s.Require().NoError(os.RemoveAll(dir)) // This test's own temporary source only.
	s.T().Chdir(s.T().TempDir())           // No repository content directory to fall back to.
	cfg := harness.DefaultConfig()
	cfg.ShippedStore = store

	first := s.server(cfg)
	s.requireShelf(first)
	first.Close()
	// A later server borrows the same shelf after the first has closed. Neither
	// file access nor a Redis connection owned by the first server may be needed.
	second := s.server(cfg)
	s.requireShelf(second)
}

func (s *ShippedStoreSuite) TestSharedShelfDoesNotShareDraftsOrConnections() {
	cfg := harness.DefaultConfig()
	cfg.ShippedStore = s.compileShelf(s.stageShelf())
	first, second := s.server(cfg), s.server(cfg)
	ctx := s.caller()

	created, err := first.CharacterClient.CreateDraft(ctx, &characterpb.CreateDraftRequest{})
	s.Require().NoError(err)
	s.Require().NotEmpty(created.GetDraft().GetId())
	request := &characterpb.GetDraftRequest{DraftId: created.GetDraft().GetId()}
	_, err = second.CharacterClient.GetDraft(ctx, request)
	s.Equal(codes.NotFound, status.Code(err), "a fresh server/store must not inherit the other draft")

	other, err := second.CharacterClient.CreateDraft(ctx, &characterpb.CreateDraftRequest{})
	s.Require().NoError(err)
	first.Close()
	read, err := second.CharacterClient.GetDraft(ctx, &characterpb.GetDraftRequest{DraftId: other.GetDraft().GetId()})
	s.Require().NoError(err, "closing another borrower cannot close this server's connection")
	s.Equal(other.GetDraft().GetId(), read.GetDraft().GetId())
	s.requireShelf(second)
}

func (s *ShippedStoreSuite) TestConflictingContentSourcesAreRefused() {
	cfg := harness.DefaultConfig()
	cfg.ContentDir = s.stageShelf()
	cfg.ShippedStore = s.compileShelf(cfg.ContentDir)
	redis := miniredis.RunT(s.T())
	server, err := harness.NewWithRedis(context.Background(), cfg, redis.Addr())
	if server != nil {
		server.Close()
	}
	s.Require().ErrorContains(err, "ContentDir and ShippedStore")
	s.Nil(server)
}

func (s *ShippedStoreSuite) TestExplicitDirectoryStillLoadsAndRefusesChangedBadContent() {
	cfg := harness.DefaultConfig()
	cfg.ContentDir = s.stageShelf()
	server := s.server(cfg)
	s.requireShelf(server)
	server.Close()

	// No process-global path cache: a constructor without a borrowed shelf
	// must still read and validate the directory it was handed.
	s.Require().NoError(os.WriteFile(filepath.Join(cfg.ContentDir, dungeons.DefaultKey+".yaml"), []byte("not: [valid"), 0o600))
	redis := miniredis.RunT(s.T())
	bad, err := harness.NewWithRedis(context.Background(), cfg, redis.Addr())
	if bad != nil {
		bad.Close()
	}
	s.Require().ErrorContains(err, "content registry")
	s.Nil(bad)
}
