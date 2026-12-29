package session_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	authoringpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/authoring/v1alpha1"
	lobbyv1alpha1 "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/lobby/v1alpha1"
	"github.com/KirkDiggler/rpg-api/internal/auth"
	"github.com/KirkDiggler/rpg-api/internal/dungeons"
	"github.com/KirkDiggler/rpg-api/internal/dungeons/dungeonstest"
	"github.com/KirkDiggler/rpg-api/internal/entities"
	authoringhandler "github.com/KirkDiggler/rpg-api/internal/handlers/dnd5e/authoring/v1alpha1"
	lobbyhandler "github.com/KirkDiggler/rpg-api/internal/handlers/dnd5e/lobby/v1alpha1"
	authoringorch "github.com/KirkDiggler/rpg-api/internal/orchestrators/authoring"
	lobbyorch "github.com/KirkDiggler/rpg-api/internal/orchestrators/lobby"
	worldstatusorch "github.com/KirkDiggler/rpg-api/internal/orchestrators/worldstatus"
	"github.com/KirkDiggler/rpg-api/internal/pkg/idgen"
	characterrepo "github.com/KirkDiggler/rpg-api/internal/repositories/character"
	lobbyrepo "github.com/KirkDiggler/rpg-api/internal/repositories/lobby"
	"github.com/KirkDiggler/rpg-api/internal/sessionworld"
	"github.com/KirkDiggler/rpg-api/internal/worldcontext"
)

const badSumKey = "my-gift-site"

// badSumScene is the real authoring handler and the real lobby handler over one
// registry (the module's giving site as the shipped default) and one session
// manager, for a site whose row gives a sum.
type badSumScene struct {
	t         *testing.T
	h         *acceptanceHarness
	authoring *authoringhandler.Handler
	lobby     *lobbyhandler.Handler
	lobbies   lobbyrepo.Repository
	ctx       context.Context
}

func newBadSumScene(t *testing.T, registryFor func(dungeons.Registry) dungeons.Registry) *badSumScene {
	t.Helper()
	h := newAcceptanceHarnessWithDice(t, alwaysTheLowestFace{})
	projector := dungeonstest.ProjectorFor(h.manager.Manager)
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, dungeons.DefaultKey+".yaml"),
		dungeonstest.AsKey(t, givenSiteYAML(t), givenSite, dungeons.DefaultKey), 0o600))
	shipped, err := dungeons.NewFileRegistry(dir, projector)
	require.NoError(t, err)
	registry, err := dungeons.NewRegistry(&dungeons.RegistryConfig{
		WorldStatuses: worldStatusesOn(h.redis),
		Shipped:       shipped, World: dungeonstest.WorldStore(t), Authoring: true, Projector: projector,
	})
	require.NoError(t, err)

	aOrch, err := authoringorch.New(&authoringorch.Config{Dungeons: registry})
	require.NoError(t, err)
	wsOrch, err := worldstatusorch.New(&worldstatusorch.Config{Statuses: worldStatusesOn(h.redis), Sites: registry})
	require.NoError(t, err)
	authoring, err := authoringhandler.New(&authoringhandler.HandlerConfig{Orchestrator: aOrch, WorldStatuses: wsOrch})
	require.NoError(t, err)

	broker := lobbyorch.NewBroker()
	lobbies := lobbyrepo.NewInMemory()
	orch, err := lobbyorch.New(&lobbyorch.Config{
		LobbyRepo: lobbies, LobbyBroker: broker, CharacterRepo: h.charRepo,
		LobbyIDGenerator: idgen.NewSequential("lobby"), JoinRefGenerator: idgen.NewSequential("ref"),
		EncounterIDGenerator: idgen.NewSequential("enc"), SessionManager: h.manager.Manager,
		Dungeons: registryFor(registry),
	})
	require.NoError(t, err)
	lobby, err := lobbyhandler.New(&lobbyhandler.HandlerConfig{Orchestrator: orch, Broker: broker})
	require.NoError(t, err)

	return &badSumScene{t: t, h: h, authoring: authoring, lobby: lobby, lobbies: lobbies,
		ctx: worldcontext.With(auth.WithPlayerID(context.Background(), dungeonstest.Caller.PlayerID),
			worldcontext.Value{WorldID: dungeonstest.Caller.WorldID})}
}

func (s *badSumScene) site(coins string) string {
	return string(dungeonstest.AsKey(s.t, givenSiteYAML(s.t, "coins: 5 gp", "coins: "+coins), givenSite, badSumKey))
}

func (s *badSumScene) put(yaml string, validateOnly bool) *authoringpb.PutDungeonResponse {
	s.t.Helper()
	resp, err := s.authoring.PutDungeon(s.ctx, &authoringpb.PutDungeonRequest{Key: badSumKey, Yaml: yaml, ValidateOnly: validateOnly})
	require.NoError(s.t, err)
	return resp
}

// start is the lobby handler's own StartEncounter for the author's one fighter.
func (s *badSumScene) start(key string) error {
	s.t.Helper()
	const member = "gifted"
	player := dungeonstest.Caller.PlayerID
	_, err := s.h.charRepo.Create(context.Background(), characterrepo.CreateInput{
		Character: &entities.Character{Data: armedFighter(member, player)},
	})
	require.NoError(s.t, err)
	require.NoError(s.t, s.lobbies.Save(context.Background(), &lobbyrepo.Data{
		ID: "lobby-gifted", HostPlayerID: player, Status: lobbyrepo.StatusWaiting,
		Members:     map[string]*lobbyrepo.Member{player: {PlayerID: player, CharacterID: member, IsHost: true, IsReady: true}},
		MemberOrder: []string{player},
	}))
	_, err = s.lobby.StartEncounter(s.ctx, &lobbyv1alpha1.StartEncounterRequest{LobbyId: "lobby-gifted", DungeonKey: key})
	return err
}

// stubbedRegistry hands the lobby the compiled site as the registry would if
// validation had let it through: the real registry refuses it at Get now.
type stubbedRegistry struct {
	dungeons.Registry
	entry *dungeons.Entry
}

func (r stubbedRegistry) Get(context.Context, dungeons.Caller, string) (*dungeons.Entry, error) {
	return r.entry, nil
}

// TestAcceptance_ARefusedLaunchIsAReadableRefusalThroughTheLobbysStart: a site
// whose row gives `coins: 5 zz` is refused by the launch, and the lobby's start
// answers it as a refusal naming the amount, never as an internal error.
func TestAcceptance_ARefusedLaunchIsAReadableRefusalThroughTheLobbysStart(t *testing.T) {
	raw := dungeonstest.AsKey(t, givenSiteYAML(t, "coins: 5 gp", "coins: 5 zz"), givenSite, badSumKey)
	compiled, err := sessionworld.Compile(raw)
	require.NoError(t, err, "the site compiles: the unit is the session's to refuse")
	s := newBadSumScene(t, func(real dungeons.Registry) dungeons.Registry {
		return stubbedRegistry{Registry: real, entry: &dungeons.Entry{
			Key: badSumKey, Name: "gifts", YAML: raw, Dungeon: compiled, SingleRoom: true,
		}}
	})

	err = s.start(badSumKey)
	require.Error(t, err, "the launch is refused")
	refusal := status.Convert(err)
	require.NotEqual(t, codes.Internal, refusal.Code(), "a refusal, not a fault: %s", refusal.Message())
	require.Contains(t, refusal.Message(), "5 zz", "the message names the amount")
}

// TestAcceptance_AnAuthorIsToldABadSumWhenTheSiteIsValidated: PutDungeon with
// validate_only on a site whose row gives `coins: 5 zz` is refused, at its place
// in the file's own shape, naming the line and the amount.
func TestAcceptance_AnAuthorIsToldABadSumWhenTheSiteIsValidated(t *testing.T) {
	s := newBadSumScene(t, func(r dungeons.Registry) dungeons.Registry { return r })

	for _, validateOnly := range []bool{true, false} {
		resp := s.put(s.site("5 zz"), validateOnly)
		require.NotEmpty(t, resp.GetErrors(), "refused (validate_only %v)", validateOnly)
		var told bool
		for _, e := range resp.GetErrors() {
			if strings.Contains(e.GetMessage(), "5 zz") && strings.Contains(e.GetMessage(), "ask-pay") {
				told = true
			}
		}
		require.True(t, told, "the message names the line and the amount: %v", resp.GetErrors())
		require.Empty(t, resp.GetContentHash(), "nothing is hashed or stored for a refused site")
	}
}

// TestAcceptance_TheSameSiteWithRealCoinsValidatesAndLaunches: with `5 gp` the
// site validates, saves, and the lobby's start launches it.
func TestAcceptance_TheSameSiteWithRealCoinsValidatesAndLaunches(t *testing.T) {
	s := newBadSumScene(t, func(r dungeons.Registry) dungeons.Registry { return r })

	require.Empty(t, s.put(s.site("5 gp"), true).GetErrors(), "it validates")
	require.Empty(t, s.put(s.site("5 gp"), false).GetErrors(), "it saves")
	require.NoError(t, s.start(badSumKey), "and it launches")
}
