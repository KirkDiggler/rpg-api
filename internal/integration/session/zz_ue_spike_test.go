package session_test

// The engine side of the Unreal-client spike. To run it in an rpg-api worktree:
//
//	UE_SPIKE_ADDR=127.0.0.1:50151 UE_SPIKE_INFO=<spike>/run/engine.json \
//	  go test -count=1 -v -run '^TestUESpikeServe$' \
//	  ./internal/integration/session -timeout 3h
//
// Skipped unless UE_SPIKE_ADDR and UE_SPIKE_INFO are set. When set, it serves
// Record, Session, Story, Lobby and Character on a real TCP listener behind
// the production auth interceptors with the Dev scheme allowed. The listener
// forwards to the suite's in-process bufconn listener.
//
// Teardown note: `go test` spawns the test binary (session.test); killing the
// `go test` pid alone leaves that binary serving the port. Kill by port:
//	ss -ltnp | grep ':50151 '   → pid=…

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
	"google.golang.org/protobuf/encoding/protojson"

	"github.com/KirkDiggler/rpg-api/internal/auth"
	"github.com/KirkDiggler/rpg-api/internal/dungeons"
	"github.com/KirkDiggler/rpg-api/internal/dungeons/dungeonstest"
	"github.com/KirkDiggler/rpg-api/internal/entities"
	lobbyhandler "github.com/KirkDiggler/rpg-api/internal/handlers/dnd5e/lobby/v1alpha1"
	recordhandler "github.com/KirkDiggler/rpg-api/internal/handlers/dnd5e/session/v1alpha2"
	characterhandler "github.com/KirkDiggler/rpg-api/internal/handlers/dnd5e/v1alpha1/character"
	lobbyorch "github.com/KirkDiggler/rpg-api/internal/orchestrators/lobby"
	"github.com/KirkDiggler/rpg-api/internal/pkg/idgen"
	characterrepo "github.com/KirkDiggler/rpg-api/internal/repositories/character"
	lobbyrepo "github.com/KirkDiggler/rpg-api/internal/repositories/lobby"

	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/character/choices"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/refs"

	lobbypb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/lobby/v1alpha1"
	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
	recordpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha2"
	characterpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/v1alpha1"
)

const ueSpikeCastleKey = "the-mad-king"

func TestUESpikeServe(t *testing.T) {
	addr, infoPath := os.Getenv("UE_SPIKE_ADDR"), os.Getenv("UE_SPIKE_INFO")
	if addr == "" || infoPath == "" {
		t.Skip("ue spike: set UE_SPIKE_ADDR and UE_SPIKE_INFO")
	}
	if err := os.MkdirAll(filepath.Dir(infoPath), 0o700); err != nil {
		t.Fatal(err)
	}

	// The record-reader suite's setup, verbatim in shape.
	h := newAcceptanceHarnessWithDice(t, alwaysTheLowestFace{})
	projector := dungeonstest.ProjectorFor(h.manager.Manager)
	raw, readErr := os.ReadFile(dungeonstest.SitePath(t, hashSiteKey)) //nolint:gosec // repository fixture
	if readErr != nil {
		t.Fatal(readErr)
	}
	dir := t.TempDir()
	if writeErr := os.WriteFile(filepath.Join(dir, dungeons.DefaultKey+".yaml"),
		dungeonstest.AsKey(t, raw, hashSiteKey, dungeons.DefaultKey), 0o600); writeErr != nil {
		t.Fatal(writeErr)
	}
	shipped, registryErr := dungeons.NewFileRegistry(dir, projector)
	if registryErr != nil {
		t.Fatal(registryErr)
	}
	lobbies := lobbyrepo.NewInMemory()
	lobby, lobbyErr := lobbyorch.New(&lobbyorch.Config{
		WorldStatuses: worldStatusesOn(h.redis),
		LobbyRepo:     lobbies, LobbyBroker: lobbyorch.NewBroker(), CharacterRepo: h.charRepo,
		LobbyIDGenerator: idgen.NewSequential("lobby"), JoinRefGenerator: idgen.NewSequential("ref"),
		EncounterIDGenerator: idgen.NewSequential("enc"), SessionManager: h.manager.Manager,
		Dungeons: dungeonstest.Join(t, shipped, false),
	})
	if lobbyErr != nil {
		t.Fatal(lobbyErr)
	}
	member, host := "reader-alice", "player-reader-alice"
	if _, createErr := h.charRepo.Create(context.Background(), characterrepo.CreateInput{
		Character: &entities.Character{Data: armedFighter(member, host)},
	}); createErr != nil {
		t.Fatal(createErr)
	}
	if saveErr := lobbies.Save(context.Background(), &lobbyrepo.Data{
		ID: "lobby-reader", HostPlayerID: host, Status: lobbyrepo.StatusWaiting,
		Members:     map[string]*lobbyrepo.Member{host: {PlayerID: host, CharacterID: member, IsHost: true, IsReady: true}},
		MemberOrder: []string{host},
	}); saveErr != nil {
		t.Fatal(saveErr)
	}
	out, launchErr := lobby.StartEncounter(context.Background(), &lobbyorch.StartEncounterInput{
		WorldID: dungeonstest.Caller.WorldID, PlayerID: host, LobbyID: "lobby-reader",
	})
	if launchErr != nil {
		t.Fatal(launchErr)
	}
	run := out.EncounterID

	// A second run, from a shipped dungeon, launched by key the way the lobby
	// does it: the castle. Its atlas is what the Unreal scene is built from.
	castleLobby := newUESpikeCastleLobby(t, h)
	castleMember, castleHost := "alice", "player-alice"
	if _, createErr := h.charRepo.Create(context.Background(), characterrepo.CreateInput{
		Character: &entities.Character{Data: armedFighter(castleMember, castleHost)},
	}); createErr != nil {
		t.Fatal(createErr)
	}
	if saveErr := castleLobby.repo.Save(context.Background(), &lobbyrepo.Data{
		ID: "lobby-castle", HostPlayerID: castleHost, Status: lobbyrepo.StatusWaiting,
		Members:     map[string]*lobbyrepo.Member{castleHost: {PlayerID: castleHost, CharacterID: castleMember, IsHost: true, IsReady: true}},
		MemberOrder: []string{castleHost},
	}); saveErr != nil {
		t.Fatal(saveErr)
	}
	castleOut, castleLaunchErr := castleLobby.orch.StartEncounter(context.Background(), &lobbyorch.StartEncounterInput{
		WorldID: dungeonstest.Caller.WorldID, PlayerID: castleHost, LobbyID: "lobby-castle", DungeonKey: ueSpikeCastleKey,
	})
	if castleLaunchErr != nil {
		t.Fatalf("castle launch: %v", castleLaunchErr)
	}
	castle := castleOut.EncounterID
	atlas, atlasErr := h.handler.GetAtlas(auth.WithPlayerID(context.Background(), castleHost),
		&sessionpb.GetAtlasRequest{Session: castle, Member: castleMember})
	if atlasErr != nil {
		t.Fatalf("castle atlas: %v", atlasErr)
	}
	t.Logf("CASTLE %s atlas: grid=%s cells=%d regions=%d boundaries=%d doorways=%d props=%d placed=%d structural walls=%d structural doors=%d exits=%d segments=%d",
		castle, atlas.GetGrid(), len(atlas.GetCells()), len(atlas.GetRegions()), len(atlas.GetBoundaries()),
		len(atlas.GetDoorways()), len(atlas.GetProps()), len(atlas.GetPlaced()), len(atlas.GetStructuralWalls()),
		len(atlas.GetStructuralDoors()), len(atlas.GetExits()), len(atlas.GetSegments()))
	if dumpPath := os.Getenv("UE_SPIKE_ATLAS"); dumpPath != "" {
		document, marshalErr := protojson.MarshalOptions{Multiline: true}.Marshal(atlas)
		if marshalErr != nil {
			t.Fatal(marshalErr)
		}
		if writeErr := os.WriteFile(dumpPath, document, 0o600); writeErr != nil {
			t.Fatal(writeErr)
		}
		t.Logf("castle atlas written to %s", dumpPath)
	}

	// Three runs for the Unreal client's verb tests (ideas/unreal-client/spike/
	// round-verbs.md, Task 1), launched directly with controlled layouts. Each
	// holds exactly the geometry one test needs, and no test ends a turn in a
	// run another test reads, so no test depends on another's leftovers:
	//   ue-tomb   a fighter with a skeleton beside it: a swing that the engine
	//             resolves, and a turn to end;
	//   ue-range  a fighter with a skeleton three cells off: a swing refused;
	//   ue-walk   a fighter alone: the world clock, a step out and back.
	for _, seeded := range []struct{ member, host string }{
		{"ue-fighter", "player-ue-fighter"}, {"ue-archer", "player-ue-archer"}, {"ue-walker", "player-ue-walker"},
	} {
		if _, createErr := h.charRepo.Create(context.Background(), characterrepo.CreateInput{
			Character: &entities.Character{Data: armedFighter(seeded.member, seeded.host)},
		}); createErr != nil {
			t.Fatal(createErr)
		}
	}
	skeleton := refs.Monsters.Skeleton().String()
	if placed := memberIDs(h.launch(t, "ue-tomb",
		withMonsters(buildThreeRoomTomb(t), monsterAt("ue-dummy", skeleton, 2, 1)),
		seatAt("ue-fighter", 1, 1),
	)); len(placed) != 2 {
		t.Fatalf("ue-tomb: want the fighter and the skeleton on the board, got %v", placed)
	}
	h.launch(t, "ue-range",
		withMonsters(buildThreeRoomTomb(t), monsterAt("ue-far", skeleton, 4, 1)),
		seatAt("ue-archer", 1, 1))
	h.launch(t, "ue-walk", buildThreeRoomTomb(t), seatAt("ue-walker", 1, 1))

	srv := newUESpikeServer(t, h, castleLobby)

	lis := bufconn.Listen(1 << 20)
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)

	tcp, listenErr := (&net.ListenConfig{}).Listen(context.Background(), "tcp", addr)
	if listenErr != nil {
		t.Fatal(listenErr)
	}
	t.Cleanup(func() { _ = tcp.Close() })
	go func() {
		for {
			c, err := tcp.Accept()
			if err != nil {
				return
			}
			b, err := lis.Dial()
			if err != nil {
				_ = c.Close()
				continue
			}
			go func() {
				defer c.Close()
				defer b.Close()
				go func() { _, _ = io.Copy(b, c) }()
				_, _ = io.Copy(c, b)
			}()
		}
	}()

	// Live beats: the host ends her turn a few times (Afford → EndTurn, the
	// way a client does on the turn clock; this fixture opens in a fight) so
	// the record grows while a client is watching. Never fatal: the server
	// must outlive a refused beat.
	go func() {
		ctx := auth.WithPlayerID(context.Background(), host)
		for i := 0; i < 12; i++ {
			time.Sleep(20 * time.Second)
			out, err := h.handler.Afford(ctx, &sessionpb.AffordRequest{Session: run, Member: member})
			if err != nil {
				t.Logf("live beat %d: Afford refused: %v", i, err)
				continue
			}
			var decl string
			for _, d := range out.GetDeclarations() {
				if d.GetVerb() == sessionpb.Verb_VERB_END_TURN && d.GetAvailable() {
					decl = d.GetId()
					break
				}
			}
			if decl == "" {
				t.Logf("live beat %d: no available END_TURN declaration (clock=%v)", i, out.GetClock())
				continue
			}
			resp, err := h.handler.EndTurn(ctx, &sessionpb.EndTurnRequest{Session: run, Member: member, DeclarationId: decl})
			if err != nil {
				t.Logf("live beat %d: EndTurn refused: %v", i, err)
				continue
			}
			t.Logf("live beat %d: EndTurn ok, next=%q round_wrapped=%v", i, resp.GetNext(), resp.GetRoundWrapped())
		}
	}()

	info, _ := json.MarshalIndent(map[string]string{
		"addr": addr, "session": run, "member": member, "host": host, "onlooker": readerPlayer,
		"castle": castle, "castle_member": castleMember, "castle_host": castleHost,
		"tomb": "ue-tomb", "fighter": "ue-fighter", "fighter_host": "player-ue-fighter", "dummy": "ue-dummy",
		"range": "ue-range", "archer": "ue-archer", "archer_host": "player-ue-archer", "far": "ue-far",
		"walk": "ue-walk", "walker": "ue-walker", "walker_host": "player-ue-walker",
		"auth": "authorization: Dev <player id>",
	}, "", "  ")
	if err := os.WriteFile(infoPath, info, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Logf("UE SPIKE READY %s", info)

	time.Sleep(2 * time.Hour)
}

type ueSpikeLobby struct {
	orch   *lobbyorch.Orchestrator
	repo   lobbyrepo.Repository
	broker *lobbyorch.Broker
}

func newUESpikeCastleLobby(t *testing.T, h *acceptanceHarness) *ueSpikeLobby {
	t.Helper()
	shipped, err := dungeons.NewFileRegistry(dungeonstest.FixtureContentDir(t), dungeonstest.ProjectorFor(h.manager.Manager))
	require.NoError(t, err)
	repo, broker := lobbyrepo.NewInMemory(), lobbyorch.NewBroker()
	orch, err := lobbyorch.New(&lobbyorch.Config{
		WorldStatuses: worldStatusesOn(h.redis),
		LobbyRepo:     repo, LobbyBroker: broker, CharacterRepo: h.charRepo,
		LobbyIDGenerator: idgen.NewSequential("castle-lobby"), JoinRefGenerator: idgen.NewSequential("castle-ref"),
		EncounterIDGenerator: idgen.NewSequential("castle"), SessionManager: h.manager.Manager,
		Dungeons: dungeonstest.Join(t, shipped, false),
	})
	require.NoError(t, err)
	return &ueSpikeLobby{orch: orch, repo: repo, broker: broker}
}

func newUESpikeServer(t *testing.T, h *acceptanceHarness, lobby *ueSpikeLobby) *grpc.Server {
	t.Helper()
	// The production auth boundary, Dev scheme allowed: a client must send
	// `authorization: Dev <player_id>`.
	authCfg := &auth.InterceptorConfig{DevMode: true}
	memberships, err := auth.NewMembershipCache(&auth.MembershipCacheConfig{
		TTL: 30 * time.Second, MaxEntries: 1024, Now: time.Now,
	})
	require.NoError(t, err)
	worlds, err := auth.NewWorldResolver(&auth.WorldResolverConfig{
		MembershipVerifier: auth.NewDiscordClient(), IdentityCache: auth.NewTokenCache(5 * time.Minute),
		MembershipCache: memberships, DevWorldID: dungeonstest.Caller.WorldID,
	})
	require.NoError(t, err)
	srv := grpc.NewServer(
		grpc.ChainUnaryInterceptor(auth.UnaryAuthInterceptor(nil, nil, authCfg), auth.UnaryWorldContextInterceptor(worlds)),
		grpc.ChainStreamInterceptor(auth.StreamAuthInterceptor(nil, nil, authCfg)),
	)
	record, err := recordhandler.New(&recordhandler.HandlerConfig{
		Manager: h.manager.Manager, Broker: h.manager.RecordBroker, Enabled: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	recordpb.RegisterRecordServiceServer(srv, record)
	sessionpb.RegisterSessionServiceServer(srv, h.handler)
	// The acceptance harness builds this handler with the production seat gate
	// and its own manager and act broker (see newStoryHandler).
	recordpb.RegisterStoryServiceServer(srv, h.story)
	characters, err := characterhandler.NewHandler(&characterhandler.HandlerConfig{
		CharacterService: newAcceptanceCharacterService(t, h),
		Sessions:         h.manager.Manager, Preferences: h.manager.Preferences,
	})
	require.NoError(t, err)
	characterpb.RegisterCharacterServiceServer(srv, characters)
	lobbies, err := lobbyhandler.New(&lobbyhandler.HandlerConfig{Orchestrator: lobby.orch, Broker: lobby.broker})
	require.NoError(t, err)
	lobbypb.RegisterLobbyServiceServer(srv, lobbies)

	return srv
}

func TestUESpikeStreamsStoryToSeatedMember(t *testing.T) {
	h := newAcceptanceHarnessWithDice(t, alwaysTheLowestFace{})
	const member, player, run = "alice", "player-alice", "ue-story"
	_, err := h.charRepo.Create(context.Background(), characterrepo.CreateInput{
		Character: &entities.Character{Data: armedFighter(member, player)},
	})
	require.NoError(t, err)
	h.launch(t, run, buildThreeRoomTomb(t), seatAt(member, 1, 1))

	lis := bufconn.Listen(1 << 20)
	srv := newUESpikeServer(t, h, newUESpikeCastleLobby(t, h))
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(srv.Stop)
	conn, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return lis.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ctx = metadata.AppendToOutgoingContext(ctx, "authorization", "Dev "+player)
	stream, err := recordpb.NewStoryServiceClient(conn).StreamEvents(ctx, &recordpb.StreamEventsRequest{
		Session: run, Member: member,
	})
	require.NoError(t, err)
	message, err := stream.Recv()
	require.NoError(t, err)
	act := message.GetAct()
	require.NotNil(t, act)
	require.Equal(t, run, act.GetSession())
	require.NotEmpty(t, act.GetId())
}

func TestUESpikeServesLobbyAndCharacters(t *testing.T) {
	h := newAcceptanceHarnessWithDice(t, alwaysTheLowestFace{})
	srv := newUESpikeServer(t, h, newUESpikeCastleLobby(t, h))
	listener, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })
	go func() { _ = srv.Serve(listener) }()
	t.Cleanup(srv.Stop)
	conn, err := grpc.NewClient(listener.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	checkUESpikeLobbyAndCharacters(t, conn)
}

func checkUESpikeLobbyAndCharacters(t *testing.T, conn *grpc.ClientConn) {
	t.Helper()
	const player, name = "player-alice", "Alice"
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	characters := characterpb.NewCharacterServiceClient(conn)
	_, err := characters.ListCharacters(ctx, &characterpb.ListCharactersRequest{})
	require.Equal(t, codes.Unauthenticated, status.Code(err), "%v", err)
	ctx = metadata.AppendToOutgoingContext(ctx, "authorization", "Dev "+player)
	t.Logf("UE LOBBY LIVE addr=%s player=%s", conn.Target(), player)

	created, err := characters.CreateDraft(ctx, &characterpb.CreateDraftRequest{PlayerId: player})
	require.NoError(t, err)
	draftID := created.GetDraft().GetId()
	require.NotEmpty(t, draftID)
	completeUESpikeDraft(ctx, t, characters, &characterpb.UpdateNameRequest{DraftId: draftID, Name: name})
	finalized, err := characters.FinalizeDraft(ctx, &characterpb.FinalizeDraftRequest{DraftId: draftID})
	require.NoError(t, err)
	characterID := finalized.GetCharacter().GetId()
	require.NotEmpty(t, characterID)
	listed, err := characters.ListCharacters(ctx, &characterpb.ListCharactersRequest{})
	require.NoError(t, err)
	index := slices.IndexFunc(listed.GetCharacters(), func(character *characterpb.Character) bool {
		return character.GetId() == characterID
	})
	require.NotEqual(t, -1, index, "ListCharacters must include the just-finalized character")
	selected := listed.GetCharacters()[index]
	require.Equal(t, name, selected.GetName())
	t.Logf("UE CHARACTER draft=%s finalized=%s listed=%s name=%s", draftID, characterID, selected.GetId(), name)

	lobbies := lobbypb.NewLobbyServiceClient(conn)
	room, err := lobbies.CreateLobby(ctx, &lobbypb.CreateLobbyRequest{CampaignId: "ue-spike", CharacterId: characterID})
	require.NoError(t, err)
	require.NotEmpty(t, room.GetLobbyId())
	require.NotEmpty(t, room.GetJoinRef())
	require.Equal(t, player, room.GetHostPlayerId())
	t.Logf("UE LOBBY created=%s code=%s host=%s", room.GetLobbyId(), room.GetJoinRef(), room.GetHostPlayerId())

	dungeons, err := lobbies.ListDungeons(ctx, &lobbypb.ListDungeonsRequest{})
	require.NoError(t, err)
	var castle *lobbypb.DungeonSummary
	for _, dungeon := range dungeons.GetDungeons() {
		if dungeon.GetKey() == ueSpikeCastleKey {
			castle = dungeon
			break
		}
	}
	require.NotNil(t, castle)
	require.NotEmpty(t, castle.GetName())
	require.Equal(t, lobbypb.DungeonSource_DUNGEON_SOURCE_SHIPPED, castle.GetSource())
	t.Logf("UE LOBBY ListDungeons key=%s name=%q", castle.GetKey(), castle.GetName())

	_, err = lobbies.SetReady(ctx, &lobbypb.SetReadyRequest{LobbyId: room.GetLobbyId(), Ready: true})
	require.NoError(t, err)
	started, err := lobbies.StartEncounter(ctx, &lobbypb.StartEncounterRequest{LobbyId: room.GetLobbyId(), DungeonKey: castle.GetKey()})
	require.NoError(t, err)
	require.NotEmpty(t, started.GetEncounterId())
	t.Logf("UE LOBBY StartEncounter encounter=%s", started.GetEncounterId())

	sessions := sessionpb.NewSessionServiceClient(conn)
	seat, err := sessions.GetSeat(ctx, &sessionpb.GetSeatRequest{Character: characterID})
	require.NoError(t, err)
	require.Equal(t, started.GetEncounterId(), seat.GetSession())
	t.Logf("UE SEAT GetSeat request character=%s response session=%s", characterID, seat.GetSession())
	atlas, err := sessions.GetAtlas(ctx, &sessionpb.GetAtlasRequest{Session: seat.GetSession(), Member: characterID})
	require.NoError(t, err)
	require.Equal(t, ueSpikeCastleKey, atlas.GetDungeonKey())
	require.NotEmpty(t, atlas.GetCells())
	t.Logf("UE CASTLE GetAtlas key=%s cells=%d", atlas.GetDungeonKey(), len(atlas.GetCells()))
}

func completeUESpikeDraft(ctx context.Context, t *testing.T, characters characterpb.CharacterServiceClient, name *characterpb.UpdateNameRequest) {
	t.Helper()
	draftID := name.GetDraftId()
	_, err := characters.UpdateName(ctx, name)
	require.NoError(t, err)
	_, err = characters.UpdateRace(ctx, &characterpb.UpdateRaceRequest{
		DraftId: draftID, Race: characterpb.Race_RACE_HUMAN,
		RaceChoices: []*characterpb.ChoiceData{{
			Category: characterpb.ChoiceCategory_CHOICE_CATEGORY_LANGUAGES,
			Source:   characterpb.ChoiceSource_CHOICE_SOURCE_RACE,
			Selection: &characterpb.ChoiceData_Languages{Languages: &characterpb.LanguageSelection{
				Languages: []characterpb.Language{characterpb.Language_LANGUAGE_ORC},
			}},
		}},
	})
	require.NoError(t, err)
	classChoices := make([]*characterpb.ChoiceData, 0, 4)
	classChoices = append(classChoices, &characterpb.ChoiceData{
		Category: characterpb.ChoiceCategory_CHOICE_CATEGORY_SKILLS,
		Source:   characterpb.ChoiceSource_CHOICE_SOURCE_CLASS,
		Selection: &characterpb.ChoiceData_Skills{Skills: &characterpb.SkillSelection{
			Skills: []characterpb.Skill{characterpb.Skill_SKILL_ATHLETICS, characterpb.Skill_SKILL_INTIMIDATION},
		}},
	})
	for _, option := range []struct {
		choice choices.ChoiceID
		option choices.OptionID
	}{
		{choices.BarbarianWeaponsPrimary, choices.BarbarianWeaponGreataxe},
		{choices.BarbarianWeaponsSecondary, choices.BarbarianSecondaryHandaxes},
		{choices.BarbarianPack, choices.BarbarianPackExplorer},
	} {
		classChoices = append(classChoices, &characterpb.ChoiceData{
			Category: characterpb.ChoiceCategory_CHOICE_CATEGORY_EQUIPMENT,
			Source:   characterpb.ChoiceSource_CHOICE_SOURCE_CLASS,
			ChoiceId: string(option.choice), OptionId: option.option,
			Selection: &characterpb.ChoiceData_Equipment{Equipment: &characterpb.EquipmentSelection{}},
		})
	}
	_, err = characters.UpdateClass(ctx, &characterpb.UpdateClassRequest{
		DraftId: draftID, Class: characterpb.Class_CLASS_BARBARIAN, ClassChoices: classChoices,
	})
	require.NoError(t, err)
	_, err = characters.UpdateBackground(ctx, &characterpb.UpdateBackgroundRequest{
		DraftId: draftID, Background: characterpb.Background_BACKGROUND_HERMIT,
	})
	require.NoError(t, err)
	_, err = characters.UpdateAbilityScores(ctx, &characterpb.UpdateAbilityScoresRequest{
		DraftId: draftID,
		ScoresInput: &characterpb.UpdateAbilityScoresRequest_AbilityScores{AbilityScores: &characterpb.AbilityScores{
			Strength: 15, Dexterity: 13, Constitution: 14, Intelligence: 8, Wisdom: 12, Charisma: 10,
		}},
	})
	require.NoError(t, err)
}
