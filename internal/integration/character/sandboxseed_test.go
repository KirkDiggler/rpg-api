// Copyright (C) 2024 Kirk Diggler
// SPDX-License-Identifier: GPL-3.0-or-later

package characterintegration

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	lobbyv1alpha1 "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/lobby/v1alpha1"
	dnd5ev1alpha1 "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/v1alpha1"
	characterv2pb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/v1alpha2/character"
	encounterv2pb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/v1alpha2/encounter"
	"github.com/KirkDiggler/rpg-api/internal/integration/harness"
	"github.com/KirkDiggler/rpg-api/internal/sandboxseed"
)

const (
	sandboxFighterID   = "toolkit-sandbox-fighter"
	sandboxBarbarianID = "toolkit-sandbox-barbarian"
	sandboxClericID    = "toolkit-sandbox-cleric"

	levelUpFighterID    = "level-up-fighter"
	levelUpBardID       = "level-up-bard"
	levelThreeFighterID = "level-three-fighter"
)

// SandboxSeedSuite exercises the default seed over the real CharacterService
// and Redis: every one of its seven identities is reset through the
// production RPCs under its own Dev identity, the level-up fixtures read back
// the experience written for them, and the sandbox fighter and barbarian bind
// only to their own authenticated lobby identities.
type SandboxSeedSuite struct {
	suite.Suite
	ctx     context.Context
	cancel  context.CancelFunc
	server  *harness.TestServer
	release func()
}

func TestSandboxSeedSuite(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	suite.Run(t, new(SandboxSeedSuite))
}

func (s *SandboxSeedSuite) SetupTest() {
	s.ctx, s.cancel = context.WithTimeout(context.Background(), 3*time.Minute)
	s.release = sharedRedis.Lease()

	var err error
	s.server, err = harness.NewWithRedis(s.ctx, characterServerConfig(), sharedRedis.Addr)
	s.Require().NoError(err, "failed to create test server")
	s.Require().NoError(s.server.FlushRedis(s.ctx), "failed to flush redis")
}

func (s *SandboxSeedSuite) TearDownTest() {
	if s.server != nil {
		s.server.Close()
	}
	if s.cancel != nil {
		s.cancel()
	}
	if s.release != nil {
		s.release()
	}
}

func (s *SandboxSeedSuite) authCtx(playerID string) context.Context {
	return metadata.AppendToOutgoingContext(s.ctx, "authorization", "Dev "+playerID)
}

func (s *SandboxSeedSuite) listExactlyOne(identity string) *dnd5ev1alpha1.Character {
	s.T().Helper()
	response, err := s.server.CharacterClient.ListCharacters(s.authCtx(identity), &dnd5ev1alpha1.ListCharactersRequest{
		PageSize: 100,
	})
	require.NoError(s.T(), err)
	require.Empty(s.T(), response.GetNextPageToken())
	require.Len(s.T(), response.GetCharacters(), 1)
	return response.GetCharacters()[0]
}

func (s *SandboxSeedSuite) seed(client sandboxseed.CharacterRPC) error {
	return sandboxseed.Seed(s.ctx, &sandboxseed.SeedInput{
		Client: client,
		// The real repository over the harness's real Redis. Experience has
		// no service call that writes it (design R4.12), so the fixture tool
		// reaches the store directly -- and this test proves the number it
		// wrote comes back out of the served API.
		Store: s.server.CharacterRepo,
	})
}

// TestSandboxSeed_ResetsEveryDefaultIdentityThroughRPCs pins the call
// sequence of a reseed: each of the seven default identities lists, deletes
// and recreates its character through the RPCs under its own identity.
func (s *SandboxSeedSuite) TestSandboxSeed_ResetsEveryDefaultIdentityThroughRPCs() {
	require.NoError(s.T(), s.seed(s.server.CharacterClient))
	require.NoError(s.T(), s.seed(s.server.CharacterClient))

	recordingClient := &recordingCharacterClient{CharacterRPC: s.server.CharacterClient}
	require.NoError(s.T(), s.seed(recordingClient))
	require.Equal(s.T(), []string{
		"toolkit-sandbox-fighter:ListCharacters",
		"toolkit-sandbox-fighter:DeleteCharacter",
		"toolkit-sandbox-fighter:CreateDraft",
		"toolkit-sandbox-fighter:UpdateName",
		"toolkit-sandbox-fighter:UpdateRace",
		"toolkit-sandbox-fighter:UpdateClass",
		"toolkit-sandbox-fighter:UpdateBackground",
		"toolkit-sandbox-fighter:UpdateAbilityScores",
		"toolkit-sandbox-fighter:GetDraft",
		"toolkit-sandbox-fighter:FinalizeDraft",
		"toolkit-sandbox-fighter:ListCharacters",
		"toolkit-sandbox-fighter:GetCharacter",
		"toolkit-sandbox-fighter:EquipItem",
		"toolkit-sandbox-fighter:ListCharacters",
		"toolkit-sandbox-barbarian:ListCharacters",
		"toolkit-sandbox-barbarian:DeleteCharacter",
		"toolkit-sandbox-barbarian:CreateDraft",
		"toolkit-sandbox-barbarian:UpdateName",
		"toolkit-sandbox-barbarian:UpdateRace",
		"toolkit-sandbox-barbarian:UpdateClass",
		"toolkit-sandbox-barbarian:UpdateBackground",
		"toolkit-sandbox-barbarian:UpdateAbilityScores",
		"toolkit-sandbox-barbarian:GetDraft",
		"toolkit-sandbox-barbarian:FinalizeDraft",
		"toolkit-sandbox-barbarian:ListCharacters",
		"toolkit-sandbox-barbarian:GetCharacter",
		"toolkit-sandbox-barbarian:ListCharacters",
		// The bard equips nothing, so it lists twice rather than three times
		// and never calls EquipItem.
		"toolkit-sandbox-bard:ListCharacters",
		"toolkit-sandbox-bard:DeleteCharacter",
		"toolkit-sandbox-bard:CreateDraft",
		"toolkit-sandbox-bard:UpdateName",
		"toolkit-sandbox-bard:UpdateRace",
		"toolkit-sandbox-bard:UpdateClass",
		"toolkit-sandbox-bard:UpdateBackground",
		"toolkit-sandbox-bard:UpdateAbilityScores",
		"toolkit-sandbox-bard:GetDraft",
		"toolkit-sandbox-bard:FinalizeDraft",
		"toolkit-sandbox-bard:ListCharacters",
		"toolkit-sandbox-bard:GetCharacter",
		// The cleric equips nothing either: it lists twice, never EquipItem.
		"toolkit-sandbox-cleric:ListCharacters",
		"toolkit-sandbox-cleric:DeleteCharacter",
		"toolkit-sandbox-cleric:CreateDraft",
		"toolkit-sandbox-cleric:UpdateName",
		"toolkit-sandbox-cleric:UpdateRace",
		"toolkit-sandbox-cleric:UpdateClass",
		"toolkit-sandbox-cleric:UpdateBackground",
		"toolkit-sandbox-cleric:UpdateAbilityScores",
		"toolkit-sandbox-cleric:GetDraft",
		"toolkit-sandbox-cleric:FinalizeDraft",
		"toolkit-sandbox-cleric:ListCharacters",
		"toolkit-sandbox-cleric:GetCharacter",
		// The two level-up fixtures: created the same way, then read back
		// once each to confirm the experience the repository wrote is what
		// the wire reports.
		"level-up-fighter:ListCharacters",
		"level-up-fighter:DeleteCharacter",
		"level-up-fighter:CreateDraft",
		"level-up-fighter:UpdateName",
		"level-up-fighter:UpdateRace",
		"level-up-fighter:UpdateClass",
		"level-up-fighter:UpdateBackground",
		"level-up-fighter:UpdateAbilityScores",
		"level-up-fighter:GetDraft",
		"level-up-fighter:FinalizeDraft",
		"level-up-fighter:ListCharacters",
		"level-up-fighter:GetCharacter",
		"level-up-bard:ListCharacters",
		"level-up-bard:DeleteCharacter",
		"level-up-bard:CreateDraft",
		"level-up-bard:UpdateName",
		"level-up-bard:UpdateRace",
		"level-up-bard:UpdateClass",
		"level-up-bard:UpdateBackground",
		"level-up-bard:UpdateAbilityScores",
		"level-up-bard:GetDraft",
		"level-up-bard:FinalizeDraft",
		"level-up-bard:ListCharacters",
		"level-up-bard:GetCharacter",
		// The level-three fighter: created the same way, read back at the
		// experience for 2, taken to 2 through LevelUp, read back at the
		// experience for 3.
		"level-three-fighter:ListCharacters",
		"level-three-fighter:DeleteCharacter",
		"level-three-fighter:CreateDraft",
		"level-three-fighter:UpdateName",
		"level-three-fighter:UpdateRace",
		"level-three-fighter:UpdateClass",
		"level-three-fighter:UpdateBackground",
		"level-three-fighter:UpdateAbilityScores",
		"level-three-fighter:GetDraft",
		"level-three-fighter:FinalizeDraft",
		"level-three-fighter:ListCharacters",
		"level-three-fighter:GetCharacter",
		"level-three-fighter:LevelUp",
		"level-three-fighter:GetCharacter",
	}, recordingClient.calls)

	fighter := s.listExactlyOne("toolkit-sandbox-fighter")
	require.Equal(s.T(), "Toolkit Sandbox Fighter", fighter.GetName())
	require.Contains(s.T(), fighter.GetFightingStyles(), dnd5ev1alpha1.FightingStyle_FIGHTING_STYLE_PROTECTION)
	require.Equal(s.T(), "shield", fighter.GetEquipmentSlots().GetOffHand().GetItemId())
	require.EqualValues(s.T(), 16, fighter.GetAbilityScores().GetStrength())
	require.Equal(s.T(), dnd5ev1alpha1.Race_RACE_HUMAN, fighter.GetRace())
	require.Equal(s.T(), dnd5ev1alpha1.Class_CLASS_FIGHTER, fighter.GetClass())
	require.Equal(s.T(), int32(14), fighter.GetAbilityScores().GetDexterity())
	require.Equal(s.T(), int32(15), fighter.GetAbilityScores().GetConstitution())
	require.Equal(s.T(), int32(11), fighter.GetAbilityScores().GetIntelligence())
	require.Equal(s.T(), int32(13), fighter.GetAbilityScores().GetWisdom())
	require.Equal(s.T(), int32(9), fighter.GetAbilityScores().GetCharisma())

	barbarian := s.listExactlyOne("toolkit-sandbox-barbarian")
	require.Equal(s.T(), "Toolkit Sandbox Barbarian", barbarian.GetName())
	require.Equal(s.T(), dnd5ev1alpha1.Race_RACE_HUMAN, barbarian.GetRace())
	require.Equal(s.T(), dnd5ev1alpha1.Class_CLASS_BARBARIAN, barbarian.GetClass())
	require.EqualValues(s.T(), 16, barbarian.GetAbilityScores().GetStrength())
	require.Equal(s.T(), int32(14), barbarian.GetAbilityScores().GetDexterity())
	require.Equal(s.T(), int32(15), barbarian.GetAbilityScores().GetConstitution())
	require.Equal(s.T(), int32(9), barbarian.GetAbilityScores().GetIntelligence())
	require.Equal(s.T(), int32(13), barbarian.GetAbilityScores().GetWisdom())
	require.Equal(s.T(), int32(11), barbarian.GetAbilityScores().GetCharisma())

	_, err := s.server.LobbyClient.CreateLobby(s.authCtx(sandboxBarbarianID), &lobbyv1alpha1.CreateLobbyRequest{
		CampaignId:  "toolkit-sandbox-wrong-owner-create",
		CharacterId: fighter.GetId(),
	})
	require.Equal(s.T(), codes.PermissionDenied, status.Code(err))

	wrongOwnerHost, err := s.server.LobbyClient.CreateLobby(s.authCtx(sandboxFighterID), &lobbyv1alpha1.CreateLobbyRequest{
		CampaignId:  "toolkit-sandbox-wrong-owner-join",
		CharacterId: fighter.GetId(),
	})
	require.NoError(s.T(), err)
	_, err = s.server.LobbyClient.JoinLobby(s.authCtx(sandboxBarbarianID), &lobbyv1alpha1.JoinLobbyRequest{
		JoinRef:     wrongOwnerHost.GetJoinRef(),
		CharacterId: fighter.GetId(),
	})
	require.Equal(s.T(), codes.PermissionDenied, status.Code(err))

	s.assertPartyOrder("toolkit-sandbox-fighter-then-barbarian", sandboxFighterID, fighter.GetId(), sandboxBarbarianID, barbarian.GetId())
	s.assertPartyOrder("toolkit-sandbox-barbarian-then-fighter", sandboxBarbarianID, barbarian.GetId(), sandboxFighterID, fighter.GetId())
}

// TestSandboxSeed_SeedsAHumanClericUnderItsOwnIdentity (rpg-project#989):
// the fourth sandbox character exists after Seed, found by its own identity.
func (s *SandboxSeedSuite) TestSandboxSeed_SeedsAHumanClericUnderItsOwnIdentity() {
	require.NoError(s.T(), s.seed(s.server.CharacterClient))

	cleric := s.listExactlyOne(sandboxClericID)
	require.Equal(s.T(), "Toolkit Sandbox Cleric", cleric.GetName())
	require.Equal(s.T(), dnd5ev1alpha1.Class_CLASS_CLERIC, cleric.GetClass())
	require.Equal(s.T(), dnd5ev1alpha1.Race_RACE_HUMAN, cleric.GetRace())
}

// TestSandboxSeed_TheSeededClericKnowsGuidance (rpg-project#989): the sheet the
// server serves lists Guidance among the cleric's known cantrips.
func (s *SandboxSeedSuite) TestSandboxSeed_TheSeededClericKnowsGuidance() {
	require.NoError(s.T(), s.seed(s.server.CharacterClient))

	listed := s.listExactlyOne(sandboxClericID)
	served, err := s.server.CharacterClient.GetCharacter(s.authCtx(sandboxClericID),
		&dnd5ev1alpha1.GetCharacterRequest{CharacterId: listed.GetId()})
	require.NoError(s.T(), err)
	require.Contains(s.T(), served.GetCharacter().GetKnownCantrips(), "dnd5e:spells:guidance")
}

// TestSandboxSeed_LevelUpFixturesHoldTheLevelTwoThreshold is design done-when 8
// end to end: "Seeding a leveled character means seeding experience on the
// persisted sheet, not writing a level and not calling anything."
//
// Both fixtures are LEVEL 1 holding 300 experience. That gap -- entitled to 2,
// standing at 1 -- is the whole level-up signal (R4.10), and a fixture that had
// been written straight to level 2 would have nothing left to walk.
func (s *SandboxSeedSuite) TestSandboxSeed_LevelUpFixturesHoldTheLevelTwoThreshold() {
	require.NoError(s.T(), s.seed(s.server.CharacterClient))

	for _, tc := range []struct {
		identity string
		name     string
		class    dnd5ev1alpha1.Class
	}{
		{levelUpFighterID, "Arthur", dnd5ev1alpha1.Class_CLASS_FIGHTER},
		{levelUpBardID, "Scanlan", dnd5ev1alpha1.Class_CLASS_BARD},
	} {
		s.Run(tc.identity, func() {
			character := s.listExactlyOne(tc.identity)
			require.Equal(s.T(), tc.name, character.GetName())
			require.Equal(s.T(), tc.class, character.GetClass())
			require.Equal(s.T(), int32(1), character.GetLevel())
			require.Equal(s.T(), int32(300), character.GetExperiencePoints())
			require.Equal(s.T(), int32(2), character.GetEntitledLevel())
			require.Equal(s.T(), int32(900), character.GetNextLevelThreshold())
		})
	}

	// The level-three fighter took level 2 through LevelUp and holds the
	// experience for 3: level 2, entitled to 3, 2700 to level 4.
	levelThree := s.listExactlyOne(levelThreeFighterID)
	require.Equal(s.T(), "Gawain", levelThree.GetName())
	require.Equal(s.T(), dnd5ev1alpha1.Class_CLASS_FIGHTER, levelThree.GetClass())
	require.Equal(s.T(), int32(2), levelThree.GetLevel())
	require.Equal(s.T(), int32(900), levelThree.GetExperiencePoints())
	require.Equal(s.T(), int32(3), levelThree.GetEntitledLevel())
	require.Equal(s.T(), int32(2700), levelThree.GetNextLevelThreshold())

	// And the fixtures that were NOT seeded still read as a game that awards
	// no experience yet (done-when 7).
	sandboxFighter := s.listExactlyOne(sandboxFighterID)
	require.Equal(s.T(), int32(0), sandboxFighter.GetExperiencePoints())
	require.Equal(s.T(), int32(1), sandboxFighter.GetEntitledLevel())
	require.Equal(s.T(), int32(300), sandboxFighter.GetNextLevelThreshold())
}

// TestSandboxSeed_TheLevelUpFighterArrivesAtLevelTwoWithHerActionSurge is
// rpg-project#1131 slice 6d: the seeded level-up fighter takes level 2 through
// the production LevelUp RPC, and the pool her Action Surge is counted in
// arrives with the level. The response names the feature and reports the pool's
// maximum going 0 to 1, and the sheet the server then serves holds the pool
// full, 1 of 1 -- where before the level it held none.
func (s *SandboxSeedSuite) TestSandboxSeed_TheLevelUpFighterArrivesAtLevelTwoWithHerActionSurge() {
	require.NoError(s.T(), s.seed(s.server.CharacterClient))
	ctx := s.authCtx(levelUpFighterID)
	fighter := s.listExactlyOne(levelUpFighterID)

	poolOf := func() []*encounterv2pb.ResourceView {
		data, err := s.server.CharacterClientV2.GetCharacterData(ctx,
			&characterv2pb.GetCharacterDataRequest{CharacterId: fighter.GetId()})
		require.NoError(s.T(), err)
		return data.GetCharacter().GetResources()
	}
	surgeOf := func(views []*encounterv2pb.ResourceView) *encounterv2pb.ResourceView {
		for _, view := range views {
			if view.GetKey() == "action_surge" {
				return view
			}
		}
		return nil
	}
	require.Nil(s.T(), surgeOf(poolOf()), "a level-1 fighter holds no Action Surge pool")

	out, err := s.server.CharacterClient.LevelUp(ctx, &dnd5ev1alpha1.LevelUpRequest{
		CharacterId:    fighter.GetId(),
		HitPointMethod: dnd5ev1alpha1.HitPointMethod_HIT_POINT_METHOD_AVERAGE,
	})
	require.NoError(s.T(), err)
	require.Equal(s.T(), int32(2), out.GetGained().GetLevel())

	gained := make([]string, 0, len(out.GetGained().GetFeatures()))
	for _, feature := range out.GetGained().GetFeatures() {
		gained = append(gained, feature.GetName())
	}
	require.Contains(s.T(), gained, "Action Surge", "the level's gained features name it, as before")

	var change *dnd5ev1alpha1.ResourceMaximumChange
	changes := make([]string, 0, len(out.GetGained().GetResourceChanges()))
	for _, c := range out.GetGained().GetResourceChanges() {
		changes = append(changes, fmt.Sprintf("%s %d to %d", c.GetKey(), c.GetPreviousMaximum(), c.GetNewMaximum()))
		if c.GetKey() == "action_surge" {
			change = c
		}
	}
	s.T().Logf("wire: gained features %v, resource changes %v", gained, changes)
	require.NotNil(s.T(), change, "the level's resource changes include the pool: %v", changes)
	require.Equal(s.T(), int32(0), change.GetPreviousMaximum())
	require.Equal(s.T(), int32(1), change.GetNewMaximum())

	surge := surgeOf(poolOf())
	require.NotNil(s.T(), surge, "the sheet the server now serves shows the pool")
	require.Equal(s.T(), int32(1), surge.GetCurrent(), "it arrives full")
	require.Equal(s.T(), int32(1), surge.GetMaximum(), "1 of 1")
}

// recordingCharacterClient proves Seed keeps each call under its fixed Dev
// identity and obtains the post-finalize ID from that identity's list before
// GetCharacter or EquipItem.
type recordingCharacterClient struct {
	sandboxseed.CharacterRPC
	calls []string
}

func (c *recordingCharacterClient) record(ctx context.Context, method string) {
	metadataValues, ok := metadata.FromOutgoingContext(ctx)
	if !ok {
		c.calls = append(c.calls, "missing-metadata:"+method)
		return
	}
	values := metadataValues.Get("authorization")
	if len(values) != 1 {
		c.calls = append(c.calls, "invalid-metadata:"+method)
		return
	}
	c.calls = append(c.calls, values[0][len("Dev "):]+":"+method)
}

func (c *recordingCharacterClient) ListCharacters(ctx context.Context, req *dnd5ev1alpha1.ListCharactersRequest, opts ...grpc.CallOption) (*dnd5ev1alpha1.ListCharactersResponse, error) {
	c.record(ctx, "ListCharacters")
	return c.CharacterRPC.ListCharacters(ctx, req, opts...)
}

func (c *recordingCharacterClient) DeleteCharacter(ctx context.Context, req *dnd5ev1alpha1.DeleteCharacterRequest, opts ...grpc.CallOption) (*dnd5ev1alpha1.DeleteCharacterResponse, error) {
	c.record(ctx, "DeleteCharacter")
	return c.CharacterRPC.DeleteCharacter(ctx, req, opts...)
}

func (c *recordingCharacterClient) CreateDraft(ctx context.Context, req *dnd5ev1alpha1.CreateDraftRequest, opts ...grpc.CallOption) (*dnd5ev1alpha1.CreateDraftResponse, error) {
	c.record(ctx, "CreateDraft")
	return c.CharacterRPC.CreateDraft(ctx, req, opts...)
}

func (c *recordingCharacterClient) UpdateName(ctx context.Context, req *dnd5ev1alpha1.UpdateNameRequest, opts ...grpc.CallOption) (*dnd5ev1alpha1.UpdateNameResponse, error) {
	c.record(ctx, "UpdateName")
	return c.CharacterRPC.UpdateName(ctx, req, opts...)
}

func (c *recordingCharacterClient) UpdateRace(ctx context.Context, req *dnd5ev1alpha1.UpdateRaceRequest, opts ...grpc.CallOption) (*dnd5ev1alpha1.UpdateRaceResponse, error) {
	c.record(ctx, "UpdateRace")
	return c.CharacterRPC.UpdateRace(ctx, req, opts...)
}

func (c *recordingCharacterClient) UpdateClass(ctx context.Context, req *dnd5ev1alpha1.UpdateClassRequest, opts ...grpc.CallOption) (*dnd5ev1alpha1.UpdateClassResponse, error) {
	c.record(ctx, "UpdateClass")
	return c.CharacterRPC.UpdateClass(ctx, req, opts...)
}

func (c *recordingCharacterClient) UpdateBackground(ctx context.Context, req *dnd5ev1alpha1.UpdateBackgroundRequest, opts ...grpc.CallOption) (*dnd5ev1alpha1.UpdateBackgroundResponse, error) {
	c.record(ctx, "UpdateBackground")
	return c.CharacterRPC.UpdateBackground(ctx, req, opts...)
}

func (c *recordingCharacterClient) UpdateAbilityScores(ctx context.Context, req *dnd5ev1alpha1.UpdateAbilityScoresRequest, opts ...grpc.CallOption) (*dnd5ev1alpha1.UpdateAbilityScoresResponse, error) {
	c.record(ctx, "UpdateAbilityScores")
	return c.CharacterRPC.UpdateAbilityScores(ctx, req, opts...)
}

func (c *recordingCharacterClient) GetDraft(ctx context.Context, req *dnd5ev1alpha1.GetDraftRequest, opts ...grpc.CallOption) (*dnd5ev1alpha1.GetDraftResponse, error) {
	c.record(ctx, "GetDraft")
	return c.CharacterRPC.GetDraft(ctx, req, opts...)
}

func (c *recordingCharacterClient) FinalizeDraft(ctx context.Context, req *dnd5ev1alpha1.FinalizeDraftRequest, opts ...grpc.CallOption) (*dnd5ev1alpha1.FinalizeDraftResponse, error) {
	c.record(ctx, "FinalizeDraft")
	return c.CharacterRPC.FinalizeDraft(ctx, req, opts...)
}

func (c *recordingCharacterClient) GetCharacter(ctx context.Context, req *dnd5ev1alpha1.GetCharacterRequest, opts ...grpc.CallOption) (*dnd5ev1alpha1.GetCharacterResponse, error) {
	c.record(ctx, "GetCharacter")
	return c.CharacterRPC.GetCharacter(ctx, req, opts...)
}

func (c *recordingCharacterClient) LevelUp(ctx context.Context, req *dnd5ev1alpha1.LevelUpRequest, opts ...grpc.CallOption) (*dnd5ev1alpha1.LevelUpResponse, error) {
	c.record(ctx, "LevelUp")
	return c.CharacterRPC.LevelUp(ctx, req, opts...)
}

func (c *recordingCharacterClient) EquipItem(ctx context.Context, req *dnd5ev1alpha1.EquipItemRequest, opts ...grpc.CallOption) (*dnd5ev1alpha1.EquipItemResponse, error) {
	c.record(ctx, "EquipItem")
	return c.CharacterRPC.EquipItem(ctx, req, opts...)
}

func (s *SandboxSeedSuite) assertPartyOrder(campaignID, hostIdentity, hostCharacterID, joinIdentity, joinCharacterID string) {
	s.T().Helper()

	created, err := s.server.LobbyClient.CreateLobby(s.authCtx(hostIdentity), &lobbyv1alpha1.CreateLobbyRequest{
		CampaignId:  campaignID,
		CharacterId: hostCharacterID,
	})
	require.NoError(s.T(), err)
	require.Equal(s.T(), hostIdentity, created.GetHostPlayerId())

	joined, err := s.server.LobbyClient.JoinLobby(s.authCtx(joinIdentity), &lobbyv1alpha1.JoinLobbyRequest{
		JoinRef:     created.GetJoinRef(),
		CharacterId: joinCharacterID,
	})
	require.NoError(s.T(), err)
	require.Equal(s.T(), created.GetLobbyId(), joined.GetLobbyId())
	require.Len(s.T(), joined.GetMembers(), 2)

	characterByPlayer := make(map[string]string, len(joined.GetMembers()))
	for _, member := range joined.GetMembers() {
		characterByPlayer[member.GetPlayerId()] = member.GetCharacterId()
	}
	require.Equal(s.T(), hostCharacterID, characterByPlayer[hostIdentity])
	require.Equal(s.T(), joinCharacterID, characterByPlayer[joinIdentity])
}
