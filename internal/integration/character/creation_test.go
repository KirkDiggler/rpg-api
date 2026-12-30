// Copyright (C) 2024 Kirk Diggler
// SPDX-License-Identifier: GPL-3.0-or-later

// Package characterintegration provides integration tests for character creation.
// These tests verify the full character creation flow through the gRPC API.
package characterintegration

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"

	customizationpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/customization/v1alpha1"
	dnd5ev1alpha1 "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/v1alpha1"
	characterv2pb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/v1alpha2/character"
	encounterv2pb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/v1alpha2/encounter"
	"github.com/KirkDiggler/rpg-api/internal/integration/harness"
	"github.com/KirkDiggler/rpg-api/internal/pkg/clock"
	"github.com/KirkDiggler/rpg-api/internal/pkg/idgen"
	redisclient "github.com/KirkDiggler/rpg-api/internal/redis"
	characterrepo "github.com/KirkDiggler/rpg-api/internal/repositories/character"
	characterdraft "github.com/KirkDiggler/rpg-api/internal/repositories/character_draft"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/armor"
	tkcharacter "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/character"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/resources"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/shared"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/tools"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/weapons"
)

// CharacterCreationSuite tests character creation for all classes.
type CharacterCreationSuite struct {
	suite.Suite
	ctx     context.Context
	cancel  context.CancelFunc
	server  *harness.TestServer
	release func()
}

func TestCharacterCreationSuite(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}
	suite.Run(t, new(CharacterCreationSuite))
}

func (s *CharacterCreationSuite) SetupTest() {
	s.ctx, s.cancel = context.WithTimeout(context.Background(), 3*time.Minute)

	// Lease this package's shared Redis container (rpg-api#699) — see
	// main_test.go. Released in TearDownTest. Each test still gets its
	// own fresh TestServer (gRPC server, repos, brokers, clients); only
	// the Redis endpoint and compiled read-only shelf are shared.
	s.release = sharedRedis.Lease()

	var err error
	s.server, err = harness.NewWithRedis(s.ctx, characterServerConfig(), sharedRedis.Addr)
	s.Require().NoError(err, "failed to create test server")
	s.Require().NoError(s.server.FlushRedis(s.ctx), "failed to flush redis")
}

func (s *CharacterCreationSuite) TearDownTest() {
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

func (s *CharacterCreationSuite) authCtx(playerID string) context.Context {
	return metadata.AppendToOutgoingContext(s.ctx, "authorization", "Dev "+playerID)
}

func (s *CharacterCreationSuite) assertInventoryCounts(char *dnd5ev1alpha1.Character, expected map[string]int32) {
	s.Require().NotNil(char)

	counts := make(map[string]int32, len(char.GetInventory()))
	for _, item := range char.GetInventory() {
		counts[item.GetItemId()] += item.GetQuantity()
	}

	for itemID, quantity := range expected {
		s.Require().Contains(counts, itemID, "expected %s in inventory", itemID)
		s.Equal(quantity, counts[itemID], "expected %d of %s in inventory", quantity, itemID)
	}
}

func (s *CharacterCreationSuite) assertOwnerItemQuantity(
	data *encounterv2pb.CharacterData,
	itemID string,
	expected int32,
) {
	s.Require().NotNil(data)
	for _, item := range data.GetInventory() {
		if item.GetRef().GetId() == itemID {
			s.Equal(expected, item.GetQuantity(), "owner quantity for %s", itemID)
			return
		}
	}
	s.Failf("missing owner inventory item", "expected %s in CharacterData inventory", itemID)
}

// TestUpdateAppearance_HidesForeignDraftExistence proves the RPC cannot be
// used to distinguish a nonexistent draft from another player's draft.
func TestUpdateAppearance_HidesForeignDraftExistence(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	release := sharedRedis.Lease()
	defer release()

	server, err := harness.NewWithRedis(ctx, characterServerConfig(), sharedRedis.Addr)
	require.NoError(t, err)
	defer server.Close()
	require.NoError(t, server.FlushRedis(ctx))

	ownerCtx := metadata.AppendToOutgoingContext(ctx, "authorization", "Dev appearance-owner")
	foreignCtx := metadata.AppendToOutgoingContext(ctx, "authorization", "Dev appearance-foreign")
	created, err := server.CharacterClient.CreateDraft(ownerCtx, &dnd5ev1alpha1.CreateDraftRequest{})
	require.NoError(t, err)

	appearance := &dnd5ev1alpha1.Appearance{}
	_, missingErr := server.CharacterClient.UpdateAppearance(foreignCtx, &dnd5ev1alpha1.UpdateAppearanceRequest{
		DraftId:    "draft-missing",
		Appearance: appearance,
	})
	_, foreignErr := server.CharacterClient.UpdateAppearance(foreignCtx, &dnd5ev1alpha1.UpdateAppearanceRequest{
		DraftId:    created.GetDraft().GetId(),
		Appearance: appearance,
	})

	require.Error(t, missingErr)
	require.Error(t, foreignErr)
	require.Equal(t, codes.NotFound, status.Code(missingErr))
	require.Equal(t, status.Code(missingErr), status.Code(foreignErr))
	require.Equal(t, status.Convert(missingErr).Message(), status.Convert(foreignErr).Message())
	require.Equal(t, "draft not found", status.Convert(foreignErr).Message())
}

func TestHairCustomization_PersistsDraftFinalizationAndGetCharacter(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping integration test in short mode")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	release := sharedRedis.Lease()
	defer release()

	server, err := harness.NewWithRedis(ctx, characterServerConfig(), sharedRedis.Addr)
	require.NoError(t, err)
	defer server.Close()
	require.NoError(t, server.FlushRedis(ctx))

	s := &CharacterCreationSuite{ctx: ctx, server: server}
	s.SetT(t)
	ctx = s.authCtx("test-player-dwarf-fighter-hair")
	draftID := s.completeDwarfFighterDraft(ctx)
	appearance := hairTestAppearance(0.33)

	updated, err := s.server.CharacterClient.UpdateAppearance(ctx, &dnd5ev1alpha1.UpdateAppearanceRequest{
		DraftId:    draftID,
		Appearance: appearance,
	})
	s.Require().NoError(err)
	requireHairTestAppearance(s.T(), updated.GetDraft().GetAppearance())

	draft, err := s.server.CharacterClient.GetDraft(ctx, &dnd5ev1alpha1.GetDraftRequest{DraftId: draftID})
	s.Require().NoError(err)
	requireHairTestAppearance(s.T(), draft.GetDraft().GetAppearance())

	_, err = s.server.CharacterClient.UpdateAppearance(ctx, &dnd5ev1alpha1.UpdateAppearanceRequest{
		DraftId:    draftID,
		Appearance: hairTestAppearance(1.01),
	})
	s.Require().Error(err)
	s.Equal(codes.InvalidArgument, status.Code(err))

	afterRefusal, err := s.server.CharacterClient.GetDraft(ctx, &dnd5ev1alpha1.GetDraftRequest{DraftId: draftID})
	s.Require().NoError(err)
	requireHairTestAppearance(s.T(), afterRefusal.GetDraft().GetAppearance())

	_, err = s.server.CharacterClient.UpdateName(ctx, &dnd5ev1alpha1.UpdateNameRequest{
		DraftId: draftID,
		Name:    "Dagna Hairkeeper",
	})
	s.Require().NoError(err)

	afterName, err := s.server.CharacterClient.GetDraft(ctx, &dnd5ev1alpha1.GetDraftRequest{DraftId: draftID})
	s.Require().NoError(err)
	s.Equal("Dagna Hairkeeper", afterName.GetDraft().GetName())
	requireHairTestAppearance(s.T(), afterName.GetDraft().GetAppearance())

	finalized, err := s.server.CharacterClient.FinalizeDraft(ctx, &dnd5ev1alpha1.FinalizeDraftRequest{DraftId: draftID})
	s.Require().NoError(err)
	requireHairTestAppearance(s.T(), finalized.GetCharacter().GetAppearance())

	persisted, err := s.server.CharacterClient.GetCharacter(ctx, &dnd5ev1alpha1.GetCharacterRequest{
		CharacterId: finalized.GetCharacter().GetId(),
	})
	s.Require().NoError(err)
	requireHairTestAppearance(s.T(), persisted.GetCharacter().GetAppearance())

	zeroCtx := s.authCtx("test-player-dwarf-fighter-default-zero-hair")
	zeroDraftID := s.completeDwarfFighterDraft(zeroCtx)
	zeroAppearance := &dnd5ev1alpha1.Appearance{Hair: &customizationpb.HairCustomization{
		ColorSrgb: proto.Uint32(0),
		Roughness: proto.Float32(0),
	}}

	zeroUpdated, err := s.server.CharacterClient.UpdateAppearance(zeroCtx, &dnd5ev1alpha1.UpdateAppearanceRequest{
		DraftId:    zeroDraftID,
		Appearance: zeroAppearance,
	})
	s.Require().NoError(err)
	requireDefaultZeroHairAppearance(s.T(), zeroUpdated.GetDraft().GetAppearance())

	zeroDraft, err := s.server.CharacterClient.GetDraft(zeroCtx, &dnd5ev1alpha1.GetDraftRequest{DraftId: zeroDraftID})
	s.Require().NoError(err)
	requireDefaultZeroHairAppearance(s.T(), zeroDraft.GetDraft().GetAppearance())

	zeroFinalized, err := s.server.CharacterClient.FinalizeDraft(zeroCtx, &dnd5ev1alpha1.FinalizeDraftRequest{
		DraftId: zeroDraftID,
	})
	s.Require().NoError(err)
	requireDefaultZeroHairAppearance(s.T(), zeroFinalized.GetCharacter().GetAppearance())

	zeroPersisted, err := s.server.CharacterClient.GetCharacter(zeroCtx, &dnd5ev1alpha1.GetCharacterRequest{
		CharacterId: zeroFinalized.GetCharacter().GetId(),
	})
	s.Require().NoError(err)
	requireDefaultZeroHairAppearance(s.T(), zeroPersisted.GetCharacter().GetAppearance())
}

func (s *CharacterCreationSuite) completeDwarfFighterDraft(ctx context.Context) string {
	created, err := s.server.CharacterClient.CreateDraft(ctx, &dnd5ev1alpha1.CreateDraftRequest{})
	s.Require().NoError(err)
	draftID := created.GetDraft().GetId()

	_, err = s.server.CharacterClient.UpdateName(ctx, &dnd5ev1alpha1.UpdateNameRequest{
		DraftId: draftID,
		Name:    "Dagna Ironbraid",
	})
	s.Require().NoError(err)

	_, err = s.server.CharacterClient.UpdateRace(ctx, &dnd5ev1alpha1.UpdateRaceRequest{
		DraftId: draftID,
		Race:    dnd5ev1alpha1.Race_RACE_DWARF,
		RaceChoices: []*dnd5ev1alpha1.ChoiceData{{
			Category: dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_TOOLS,
			Source:   dnd5ev1alpha1.ChoiceSource_CHOICE_SOURCE_RACE,
			ChoiceId: "dwarf-tools",
			Selection: &dnd5ev1alpha1.ChoiceData_Tools{Tools: &dnd5ev1alpha1.ToolSelection{
				Tools: []dnd5ev1alpha1.Tool{dnd5ev1alpha1.Tool_TOOL_SMITH_TOOLS},
			}},
		}},
	})
	s.Require().NoError(err)

	_, err = s.server.CharacterClient.UpdateClass(ctx, &dnd5ev1alpha1.UpdateClassRequest{
		DraftId: draftID,
		Class:   dnd5ev1alpha1.Class_CLASS_FIGHTER,
		ClassChoices: []*dnd5ev1alpha1.ChoiceData{
			{
				Category: dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_SKILLS,
				Source:   dnd5ev1alpha1.ChoiceSource_CHOICE_SOURCE_CLASS,
				Selection: &dnd5ev1alpha1.ChoiceData_Skills{Skills: &dnd5ev1alpha1.SkillSelection{
					Skills: []dnd5ev1alpha1.Skill{dnd5ev1alpha1.Skill_SKILL_ATHLETICS, dnd5ev1alpha1.Skill_SKILL_PERCEPTION},
				}},
			},
			{
				Category: dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_FIGHTING_STYLE,
				Source:   dnd5ev1alpha1.ChoiceSource_CHOICE_SOURCE_CLASS,
				Selection: &dnd5ev1alpha1.ChoiceData_FightingStyle{FightingStyle: &dnd5ev1alpha1.FightingStyleSelection{
					Style: dnd5ev1alpha1.FightingStyle_FIGHTING_STYLE_DEFENSE,
				}},
			},
			{
				Category:  dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_EQUIPMENT,
				Source:    dnd5ev1alpha1.ChoiceSource_CHOICE_SOURCE_CLASS,
				ChoiceId:  "fighter-armor",
				OptionId:  "fighter-armor-a",
				Selection: &dnd5ev1alpha1.ChoiceData_Equipment{Equipment: &dnd5ev1alpha1.EquipmentSelection{}},
			},
			{
				Category: dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_EQUIPMENT,
				Source:   dnd5ev1alpha1.ChoiceSource_CHOICE_SOURCE_CLASS,
				ChoiceId: "fighter-weapons-primary",
				OptionId: "fighter-weapon-a",
				Selection: &dnd5ev1alpha1.ChoiceData_Equipment{Equipment: &dnd5ev1alpha1.EquipmentSelection{
					Items: []*dnd5ev1alpha1.EquipmentSelectionItem{{
						Equipment: &dnd5ev1alpha1.EquipmentSelectionItem_Weapon{Weapon: dnd5ev1alpha1.Weapon_WEAPON_LONGSWORD},
					}},
				}},
			},
			{
				Category:  dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_EQUIPMENT,
				Source:    dnd5ev1alpha1.ChoiceSource_CHOICE_SOURCE_CLASS,
				ChoiceId:  "fighter-weapons-secondary",
				OptionId:  "fighter-ranged-a",
				Selection: &dnd5ev1alpha1.ChoiceData_Equipment{Equipment: &dnd5ev1alpha1.EquipmentSelection{}},
			},
			{
				Category:  dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_EQUIPMENT,
				Source:    dnd5ev1alpha1.ChoiceSource_CHOICE_SOURCE_CLASS,
				ChoiceId:  "fighter-pack",
				OptionId:  "fighter-pack-a",
				Selection: &dnd5ev1alpha1.ChoiceData_Equipment{Equipment: &dnd5ev1alpha1.EquipmentSelection{}},
			},
		},
	})
	s.Require().NoError(err)

	_, err = s.server.CharacterClient.UpdateBackground(ctx, &dnd5ev1alpha1.UpdateBackgroundRequest{
		DraftId:           draftID,
		Background:        dnd5ev1alpha1.Background_BACKGROUND_SOLDIER,
		BackgroundChoices: soldierBackgroundChoices(),
	})
	s.Require().NoError(err)

	_, err = s.server.CharacterClient.UpdateAbilityScores(ctx, &dnd5ev1alpha1.UpdateAbilityScoresRequest{
		DraftId: draftID,
		ScoresInput: &dnd5ev1alpha1.UpdateAbilityScoresRequest_AbilityScores{AbilityScores: &dnd5ev1alpha1.AbilityScores{
			Strength: 15, Dexterity: 13, Constitution: 14, Intelligence: 10, Wisdom: 12, Charisma: 8,
		}},
	})
	s.Require().NoError(err)
	return draftID
}

func hairTestAppearance(roughness float32) *dnd5ev1alpha1.Appearance {
	return &dnd5ev1alpha1.Appearance{
		BodyRef: "modular-fantasy-hero:body:female",
		Hair: &customizationpb.HairCustomization{
			Scalp: &customizationpb.StyleSelection{Selection: &customizationpb.StyleSelection_StyleRef{
				StyleRef: "modular-fantasy-hero:hair:38",
			}},
			FacialHair: &customizationpb.StyleSelection{Selection: &customizationpb.StyleSelection_None{
				None: &emptypb.Empty{},
			}},
			ColorSrgb: proto.Uint32(0x123456),
			Roughness: proto.Float32(roughness),
		},
		Outfit: &customizationpb.OutfitCustomization{
			PrimaryColorSrgb:   proto.Uint32(0),
			SecondaryColorSrgb: proto.Uint32(0xFFFFFF),
		},
	}
}

func requireHairTestAppearance(t *testing.T, appearance *dnd5ev1alpha1.Appearance) {
	t.Helper()
	require.NotNil(t, appearance)
	require.Equal(t, "modular-fantasy-hero:body:female", appearance.GetBodyRef())
	hair := appearance.GetHair()
	require.NotNil(t, hair)
	require.Equal(t, "modular-fantasy-hero:hair:38", hair.GetScalp().GetStyleRef())
	require.NotNil(t, hair.GetFacialHair().GetNone())
	require.NotNil(t, hair.ColorSrgb)
	require.Equal(t, uint32(0x123456), hair.GetColorSrgb())
	require.NotNil(t, hair.Roughness)
	require.InDelta(t, 0.33, hair.GetRoughness(), 0.000001)
	outfit := appearance.GetOutfit()
	require.NotNil(t, outfit)
	require.NotNil(t, outfit.PrimaryColorSrgb)
	require.Zero(t, outfit.GetPrimaryColorSrgb())
	require.NotNil(t, outfit.SecondaryColorSrgb)
	require.Equal(t, uint32(0xFFFFFF), outfit.GetSecondaryColorSrgb())
}

func requireDefaultZeroHairAppearance(t *testing.T, appearance *dnd5ev1alpha1.Appearance) {
	t.Helper()
	require.NotNil(t, appearance)
	hair := appearance.GetHair()
	require.NotNil(t, hair)
	require.Nil(t, hair.GetScalp())
	require.Nil(t, hair.GetFacialHair())
	require.NotNil(t, hair.ColorSrgb)
	require.Zero(t, hair.GetColorSrgb())
	require.NotNil(t, hair.Roughness)
	require.Zero(t, hair.GetRoughness())
}

// =============================================================================
// FIGHTER - Equipment + Fighting Style
// =============================================================================

func (s *CharacterCreationSuite) TestCreateFighter_BroadCategoryLongbow() {
	s.createFighterWithMartialWeapon(
		s.authCtx("test-player-fighter-longbow"),
		"Sir Roland",
		dnd5ev1alpha1.Weapon_WEAPON_LONGBOW,
		map[string]int32{
			weapons.Longbow: 1,
			armor.Shield:    1,
		},
	)
}

func (s *CharacterCreationSuite) TestCreateFighter_BroadCategoryLongsword() {
	s.createFighterWithMartialWeapon(
		s.authCtx("test-player-fighter-longsword"),
		"Dame Elara",
		dnd5ev1alpha1.Weapon_WEAPON_LONGSWORD,
		map[string]int32{
			weapons.Longsword: 1,
			armor.Shield:      1,
		},
	)
}

func (s *CharacterCreationSuite) TestCreateFighter_DuplicateMartialWeaponQuantityAndEquippedSlots() {
	ctx := s.authCtx("test-player-fighter-two-longswords")
	char := s.createFighterWithPrimaryWeapons(
		ctx,
		"Twin Blade",
		"fighter-weapon-b",
		[]dnd5ev1alpha1.Weapon{
			dnd5ev1alpha1.Weapon_WEAPON_LONGSWORD,
			dnd5ev1alpha1.Weapon_WEAPON_LONGSWORD,
		},
		map[string]int32{weapons.Longsword: 2},
	)

	getResp, err := s.server.CharacterClientV2.GetCharacterData(ctx, &characterv2pb.GetCharacterDataRequest{
		CharacterId: char.GetId(),
	})
	s.Require().NoError(err)
	s.assertOwnerItemQuantity(getResp.GetCharacter(), weapons.Longsword, 2)

	mainHandResp, err := s.server.CharacterClientV2.EquipItem(ctx, &characterv2pb.EquipItemRequest{
		CharacterId: char.GetId(),
		Item: &encounterv2pb.Ref{
			Module: "dnd5e",
			Type:   "item",
			Id:     weapons.Longsword,
		},
		SlotKey: string(tkcharacter.SlotMainHand),
	})
	s.Require().NoError(err)
	s.assertOwnerItemQuantity(mainHandResp.GetCharacter(), weapons.Longsword, 2)

	offHandResp, err := s.server.CharacterClientV2.EquipItem(ctx, &characterv2pb.EquipItemRequest{
		CharacterId: char.GetId(),
		Item: &encounterv2pb.Ref{
			Module: "dnd5e",
			Type:   "item",
			Id:     weapons.Longsword,
		},
		SlotKey: string(tkcharacter.SlotOffHand),
	})
	s.Require().NoError(err)

	data := offHandResp.GetCharacter()
	s.assertOwnerItemQuantity(data, weapons.Longsword, 2)
	s.Equal(weapons.Longsword, data.GetEquipped()[string(tkcharacter.SlotMainHand)].GetId())
	s.Equal(weapons.Longsword, data.GetEquipped()[string(tkcharacter.SlotOffHand)].GetId())
}

func (s *CharacterCreationSuite) createFighterWithMartialWeapon(
	ctx context.Context,
	name string,
	weapon dnd5ev1alpha1.Weapon,
	expectedInventory map[string]int32,
) *dnd5ev1alpha1.Character {
	return s.createFighterWithPrimaryWeapons(
		ctx,
		name,
		"fighter-weapon-a",
		[]dnd5ev1alpha1.Weapon{weapon},
		expectedInventory,
	)
}

func (s *CharacterCreationSuite) createFighterWithPrimaryWeapons(
	ctx context.Context,
	name string,
	optionID string,
	selectedWeapons []dnd5ev1alpha1.Weapon,
	expectedInventory map[string]int32,
) *dnd5ev1alpha1.Character {
	s.T().Logf("Creating Fighter with primary weapon option %s...", optionID)

	selectionItems := make([]*dnd5ev1alpha1.EquipmentSelectionItem, 0, len(selectedWeapons))
	for _, weapon := range selectedWeapons {
		selectionItems = append(selectionItems, &dnd5ev1alpha1.EquipmentSelectionItem{
			Equipment: &dnd5ev1alpha1.EquipmentSelectionItem_Weapon{Weapon: weapon},
		})
	}

	// Create draft
	createResp, err := s.server.CharacterClient.CreateDraft(ctx, &dnd5ev1alpha1.CreateDraftRequest{})
	s.Require().NoError(err)
	draftID := createResp.GetDraft().GetId()

	// Set name
	_, err = s.server.CharacterClient.UpdateName(ctx, &dnd5ev1alpha1.UpdateNameRequest{
		DraftId: draftID,
		Name:    name,
	})
	s.Require().NoError(err)

	// Set Human with language
	_, err = s.server.CharacterClient.UpdateRace(ctx, &dnd5ev1alpha1.UpdateRaceRequest{
		DraftId: draftID,
		Race:    dnd5ev1alpha1.Race_RACE_HUMAN,
		RaceChoices: []*dnd5ev1alpha1.ChoiceData{
			{
				Category: dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_LANGUAGES,
				Source:   dnd5ev1alpha1.ChoiceSource_CHOICE_SOURCE_RACE,
				Selection: &dnd5ev1alpha1.ChoiceData_Languages{
					Languages: &dnd5ev1alpha1.LanguageSelection{
						Languages: []dnd5ev1alpha1.Language{dnd5ev1alpha1.Language_LANGUAGE_DWARVISH},
					},
				},
			},
		},
	})
	s.Require().NoError(err)

	// Set Fighter with skills, fighting style, and equipment
	_, err = s.server.CharacterClient.UpdateClass(ctx, &dnd5ev1alpha1.UpdateClassRequest{
		DraftId: draftID,
		Class:   dnd5ev1alpha1.Class_CLASS_FIGHTER,
		ClassChoices: []*dnd5ev1alpha1.ChoiceData{
			// Skills (choose 2)
			{
				Category: dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_SKILLS,
				Source:   dnd5ev1alpha1.ChoiceSource_CHOICE_SOURCE_CLASS,
				Selection: &dnd5ev1alpha1.ChoiceData_Skills{
					Skills: &dnd5ev1alpha1.SkillSelection{
						Skills: []dnd5ev1alpha1.Skill{
							dnd5ev1alpha1.Skill_SKILL_ATHLETICS,
							dnd5ev1alpha1.Skill_SKILL_PERCEPTION,
						},
					},
				},
			},
			// Fighting Style
			{
				Category: dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_FIGHTING_STYLE,
				Source:   dnd5ev1alpha1.ChoiceSource_CHOICE_SOURCE_CLASS,
				Selection: &dnd5ev1alpha1.ChoiceData_FightingStyle{
					FightingStyle: &dnd5ev1alpha1.FightingStyleSelection{
						Style: dnd5ev1alpha1.FightingStyle_FIGHTING_STYLE_DEFENSE,
					},
				},
			},
			// Armor: Chain mail
			{
				Category: dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_EQUIPMENT,
				Source:   dnd5ev1alpha1.ChoiceSource_CHOICE_SOURCE_CLASS,
				ChoiceId: "fighter-armor",
				OptionId: "fighter-armor-a",
				Selection: &dnd5ev1alpha1.ChoiceData_Equipment{
					Equipment: &dnd5ev1alpha1.EquipmentSelection{},
				},
			},
			// Primary weapons: choose a concrete option from the advertised broad
			// martial category; toolkit owns selection eligibility.
			{
				Category: dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_EQUIPMENT,
				Source:   dnd5ev1alpha1.ChoiceSource_CHOICE_SOURCE_CLASS,
				ChoiceId: "fighter-weapons-primary",
				OptionId: optionID,
				Selection: &dnd5ev1alpha1.ChoiceData_Equipment{
					Equipment: &dnd5ev1alpha1.EquipmentSelection{Items: selectionItems},
				},
			},
			// Secondary: Light crossbow
			{
				Category: dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_EQUIPMENT,
				Source:   dnd5ev1alpha1.ChoiceSource_CHOICE_SOURCE_CLASS,
				ChoiceId: "fighter-weapons-secondary",
				OptionId: "fighter-ranged-a",
				Selection: &dnd5ev1alpha1.ChoiceData_Equipment{
					Equipment: &dnd5ev1alpha1.EquipmentSelection{},
				},
			},
			// Pack: Dungeoneer's
			{
				Category: dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_EQUIPMENT,
				Source:   dnd5ev1alpha1.ChoiceSource_CHOICE_SOURCE_CLASS,
				ChoiceId: "fighter-pack",
				OptionId: "fighter-pack-a",
				Selection: &dnd5ev1alpha1.ChoiceData_Equipment{
					Equipment: &dnd5ev1alpha1.EquipmentSelection{},
				},
			},
		},
	})
	s.Require().NoError(err)

	// Set background
	_, err = s.server.CharacterClient.UpdateBackground(ctx, &dnd5ev1alpha1.UpdateBackgroundRequest{
		DraftId:           draftID,
		Background:        dnd5ev1alpha1.Background_BACKGROUND_SOLDIER,
		BackgroundChoices: soldierBackgroundChoices(),
	})
	s.Require().NoError(err)

	// Set ability scores (STR-focused)
	_, err = s.server.CharacterClient.UpdateAbilityScores(ctx, &dnd5ev1alpha1.UpdateAbilityScoresRequest{
		DraftId: draftID,
		ScoresInput: &dnd5ev1alpha1.UpdateAbilityScoresRequest_AbilityScores{
			AbilityScores: &dnd5ev1alpha1.AbilityScores{
				Strength: 15, Dexterity: 13, Constitution: 14,
				Intelligence: 10, Wisdom: 12, Charisma: 8,
			},
		},
	})
	s.Require().NoError(err)

	// Check validation before finalize
	getDraftResp, err := s.server.CharacterClient.GetDraft(ctx, &dnd5ev1alpha1.GetDraftRequest{DraftId: draftID})
	s.Require().NoError(err)

	if issues := getDraftResp.GetDraft().GetValidation().GetIssues(); len(issues) > 0 {
		s.T().Log("Validation issues:")
		for _, issue := range issues {
			s.T().Logf("  • %s: %s", issue.GetField(), issue.GetMessage())
		}
		s.Fail("Fighter has validation issues")
		return nil
	}

	// Finalize
	finalizeResp, err := s.server.CharacterClient.FinalizeDraft(ctx, &dnd5ev1alpha1.FinalizeDraftRequest{
		DraftId: draftID,
	})
	s.Require().NoError(err)
	s.Require().NotNil(finalizeResp.GetCharacter())

	char := finalizeResp.GetCharacter()
	s.T().Logf("✅ Fighter created: %s", char.GetId())
	s.Assert().Equal(name, char.GetName())
	s.Assert().Equal(dnd5ev1alpha1.Class_CLASS_FIGHTER, char.GetClass())
	s.assertInventoryCounts(char, expectedInventory)

	persisted, err := s.server.CharacterClient.GetCharacter(ctx, &dnd5ev1alpha1.GetCharacterRequest{CharacterId: char.GetId()})
	s.Require().NoError(err)
	s.assertInventoryCounts(persisted.GetCharacter(), expectedInventory)
	return char
}

// =============================================================================
// ROGUE - Skills (4) + Expertise
// =============================================================================

func (s *CharacterCreationSuite) TestCreateRogue() {
	s.T().Log("Creating Rogue character...")
	ctx := s.authCtx("test-player-rogue")

	// ListClasses must advertise Rogue's Expertise requirement - the client
	// otherwise never learns a Rogue needs this choice (rpg-api#625).
	listResp, err := s.server.CharacterClient.ListClasses(ctx, &dnd5ev1alpha1.ListClassesRequest{})
	s.Require().NoError(err)
	var rogueInfo *dnd5ev1alpha1.ClassInfo
	for _, classInfo := range listResp.GetClasses() {
		if classInfo.GetClassId() == dnd5ev1alpha1.Class_CLASS_ROGUE {
			rogueInfo = classInfo
			break
		}
	}
	s.Require().NotNil(rogueInfo, "ListClasses should include Rogue")
	var expertiseChoice *dnd5ev1alpha1.Choice
	for _, choice := range rogueInfo.GetChoices() {
		if choice.GetChoiceType() == dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_EXPERTISE {
			expertiseChoice = choice
			break
		}
	}
	s.Require().NotNil(expertiseChoice, "Rogue ClassInfo should advertise an Expertise choice")
	s.Assert().Equal(int32(2), expertiseChoice.GetChooseCount())
	s.Assert().NotEmpty(expertiseChoice.GetExpertiseOptions().GetAvailableSkills(),
		"Expertise choice should advertise available skills")

	// Create draft
	createResp, err := s.server.CharacterClient.CreateDraft(ctx, &dnd5ev1alpha1.CreateDraftRequest{})
	s.Require().NoError(err)
	draftID := createResp.GetDraft().GetId()

	// Set name
	_, err = s.server.CharacterClient.UpdateName(ctx, &dnd5ev1alpha1.UpdateNameRequest{
		DraftId: draftID,
		Name:    "Shadow",
	})
	s.Require().NoError(err)

	// Set Human with language choice
	_, err = s.server.CharacterClient.UpdateRace(ctx, &dnd5ev1alpha1.UpdateRaceRequest{
		DraftId: draftID,
		Race:    dnd5ev1alpha1.Race_RACE_HUMAN,
		RaceChoices: []*dnd5ev1alpha1.ChoiceData{
			{
				Category: dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_LANGUAGES,
				Source:   dnd5ev1alpha1.ChoiceSource_CHOICE_SOURCE_RACE,
				Selection: &dnd5ev1alpha1.ChoiceData_Languages{
					Languages: &dnd5ev1alpha1.LanguageSelection{
						Languages: []dnd5ev1alpha1.Language{dnd5ev1alpha1.Language_LANGUAGE_ELVISH},
					},
				},
			},
		},
	})
	s.Require().NoError(err)

	// Set Rogue with skills (4) and expertise (2)
	_, err = s.server.CharacterClient.UpdateClass(ctx, &dnd5ev1alpha1.UpdateClassRequest{
		DraftId: draftID,
		Class:   dnd5ev1alpha1.Class_CLASS_ROGUE,
		ClassChoices: []*dnd5ev1alpha1.ChoiceData{
			// Skills (choose 4 from rogue list)
			{
				Category: dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_SKILLS,
				Source:   dnd5ev1alpha1.ChoiceSource_CHOICE_SOURCE_CLASS,
				Selection: &dnd5ev1alpha1.ChoiceData_Skills{
					Skills: &dnd5ev1alpha1.SkillSelection{
						Skills: []dnd5ev1alpha1.Skill{
							dnd5ev1alpha1.Skill_SKILL_ACROBATICS,
							dnd5ev1alpha1.Skill_SKILL_STEALTH,
							dnd5ev1alpha1.Skill_SKILL_PERCEPTION,
							dnd5ev1alpha1.Skill_SKILL_SLEIGHT_OF_HAND,
						},
					},
				},
			},
			// Expertise (choose 2 from proficient skills)
			{
				Category: dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_EXPERTISE,
				Source:   dnd5ev1alpha1.ChoiceSource_CHOICE_SOURCE_CLASS,
				ChoiceId: "rogue-expertise-1",
				Selection: &dnd5ev1alpha1.ChoiceData_Expertise{
					Expertise: &dnd5ev1alpha1.ExpertiseSelection{
						Skills: []dnd5ev1alpha1.Skill{
							dnd5ev1alpha1.Skill_SKILL_STEALTH,
							dnd5ev1alpha1.Skill_SKILL_PERCEPTION,
						},
					},
				},
			},
			// Primary weapon: Rapier
			{
				Category: dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_EQUIPMENT,
				Source:   dnd5ev1alpha1.ChoiceSource_CHOICE_SOURCE_CLASS,
				ChoiceId: "rogue-weapons-primary",
				OptionId: "rogue-weapon-a",
				Selection: &dnd5ev1alpha1.ChoiceData_Equipment{
					Equipment: &dnd5ev1alpha1.EquipmentSelection{},
				},
			},
			// Secondary: Shortbow
			{
				Category: dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_EQUIPMENT,
				Source:   dnd5ev1alpha1.ChoiceSource_CHOICE_SOURCE_CLASS,
				ChoiceId: "rogue-weapons-secondary",
				OptionId: "rogue-secondary-a",
				Selection: &dnd5ev1alpha1.ChoiceData_Equipment{
					Equipment: &dnd5ev1alpha1.EquipmentSelection{},
				},
			},
			// Pack: Burglar's
			{
				Category: dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_EQUIPMENT,
				Source:   dnd5ev1alpha1.ChoiceSource_CHOICE_SOURCE_CLASS,
				ChoiceId: "rogue-pack",
				OptionId: "rogue-pack-a",
				Selection: &dnd5ev1alpha1.ChoiceData_Equipment{
					Equipment: &dnd5ev1alpha1.EquipmentSelection{},
				},
			},
		},
	})
	s.Require().NoError(err)

	// Set background
	_, err = s.server.CharacterClient.UpdateBackground(ctx, &dnd5ev1alpha1.UpdateBackgroundRequest{
		DraftId:           draftID,
		Background:        dnd5ev1alpha1.Background_BACKGROUND_CRIMINAL,
		BackgroundChoices: criminalBackgroundChoices(),
	})
	s.Require().NoError(err)

	// Set ability scores (DEX-focused)
	_, err = s.server.CharacterClient.UpdateAbilityScores(ctx, &dnd5ev1alpha1.UpdateAbilityScoresRequest{
		DraftId: draftID,
		ScoresInput: &dnd5ev1alpha1.UpdateAbilityScoresRequest_AbilityScores{
			AbilityScores: &dnd5ev1alpha1.AbilityScores{
				Strength: 8, Dexterity: 15, Constitution: 14,
				Intelligence: 12, Wisdom: 13, Charisma: 10,
			},
		},
	})
	s.Require().NoError(err)

	// Check validation
	getDraftResp, err := s.server.CharacterClient.GetDraft(ctx, &dnd5ev1alpha1.GetDraftRequest{DraftId: draftID})
	s.Require().NoError(err)

	if issues := getDraftResp.GetDraft().GetValidation().GetIssues(); len(issues) > 0 {
		s.T().Log("Validation issues:")
		for _, issue := range issues {
			s.T().Logf("  • %s: %s", issue.GetField(), issue.GetMessage())
		}
		s.Fail("Rogue has validation issues")
		return
	}

	// Finalize
	finalizeResp, err := s.server.CharacterClient.FinalizeDraft(ctx, &dnd5ev1alpha1.FinalizeDraftRequest{
		DraftId: draftID,
	})
	s.Require().NoError(err)
	s.Require().NotNil(finalizeResp.GetCharacter())

	char := finalizeResp.GetCharacter()
	s.T().Logf("✅ Rogue created: %s", char.GetId())
	s.Assert().Equal("Shadow", char.GetName())
	s.Assert().Equal(dnd5ev1alpha1.Class_CLASS_ROGUE, char.GetClass())

	// Rogue fixed starting equipment must reach both the finalize response and persisted API reads.
	s.assertInventoryCounts(char, map[string]int32{
		armor.Leather:      1,
		weapons.Dagger:     2,
		tools.ThievesTools: 1,
	})

	persisted, err := s.server.CharacterClient.GetCharacter(ctx, &dnd5ev1alpha1.GetCharacterRequest{CharacterId: char.GetId()})
	s.Require().NoError(err)
	s.assertInventoryCounts(persisted.GetCharacter(), map[string]int32{
		armor.Leather:      1,
		weapons.Dagger:     2,
		tools.ThievesTools: 1,
	})
}

// =============================================================================
// BARBARIAN - Already tested, include for completeness
// =============================================================================

func (s *CharacterCreationSuite) TestCreateDwarfBarbarianWithToolChoice() {
	ctx := s.authCtx("test-player-dwarf-barbarian")

	createResp, err := s.server.CharacterClient.CreateDraft(ctx, &dnd5ev1alpha1.CreateDraftRequest{})
	s.Require().NoError(err)
	draftID := createResp.GetDraft().GetId()

	_, err = s.server.CharacterClient.UpdateName(ctx, &dnd5ev1alpha1.UpdateNameRequest{
		DraftId: draftID, Name: "Dagna",
	})
	s.Require().NoError(err)

	_, err = s.server.CharacterClient.UpdateRace(ctx, &dnd5ev1alpha1.UpdateRaceRequest{
		DraftId: draftID,
		Race:    dnd5ev1alpha1.Race_RACE_DWARF,
		RaceChoices: []*dnd5ev1alpha1.ChoiceData{
			{
				Category: dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_TOOLS,
				Source:   dnd5ev1alpha1.ChoiceSource_CHOICE_SOURCE_RACE,
				ChoiceId: "dwarf-tools",
				Selection: &dnd5ev1alpha1.ChoiceData_Tools{
					Tools: &dnd5ev1alpha1.ToolSelection{
						Tools: []dnd5ev1alpha1.Tool{dnd5ev1alpha1.Tool_TOOL_SMITH_TOOLS},
					},
				},
			},
		},
	})
	s.Require().NoError(err)

	_, err = s.server.CharacterClient.UpdateClass(ctx, &dnd5ev1alpha1.UpdateClassRequest{
		DraftId: draftID,
		Class:   dnd5ev1alpha1.Class_CLASS_BARBARIAN,
		ClassChoices: []*dnd5ev1alpha1.ChoiceData{
			{Category: dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_SKILLS, Source: dnd5ev1alpha1.ChoiceSource_CHOICE_SOURCE_CLASS, Selection: &dnd5ev1alpha1.ChoiceData_Skills{Skills: &dnd5ev1alpha1.SkillSelection{Skills: []dnd5ev1alpha1.Skill{dnd5ev1alpha1.Skill_SKILL_ATHLETICS, dnd5ev1alpha1.Skill_SKILL_INTIMIDATION}}}},
			{Category: dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_EQUIPMENT, Source: dnd5ev1alpha1.ChoiceSource_CHOICE_SOURCE_CLASS, ChoiceId: "barbarian-weapons-primary", OptionId: "barbarian-weapon-a", Selection: &dnd5ev1alpha1.ChoiceData_Equipment{Equipment: &dnd5ev1alpha1.EquipmentSelection{}}},
			{Category: dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_EQUIPMENT, Source: dnd5ev1alpha1.ChoiceSource_CHOICE_SOURCE_CLASS, ChoiceId: "barbarian-weapons-secondary", OptionId: "barbarian-secondary-a", Selection: &dnd5ev1alpha1.ChoiceData_Equipment{Equipment: &dnd5ev1alpha1.EquipmentSelection{}}},
			{Category: dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_EQUIPMENT, Source: dnd5ev1alpha1.ChoiceSource_CHOICE_SOURCE_CLASS, ChoiceId: "barbarian-pack", OptionId: "barbarian-pack-a", Selection: &dnd5ev1alpha1.ChoiceData_Equipment{Equipment: &dnd5ev1alpha1.EquipmentSelection{}}},
		},
	})
	s.Require().NoError(err)

	_, err = s.server.CharacterClient.UpdateBackground(ctx, &dnd5ev1alpha1.UpdateBackgroundRequest{
		DraftId: draftID, Background: dnd5ev1alpha1.Background_BACKGROUND_OUTLANDER,
		BackgroundChoices: outlanderBackgroundChoices(),
	})
	s.Require().NoError(err)

	_, err = s.server.CharacterClient.UpdateAbilityScores(ctx, &dnd5ev1alpha1.UpdateAbilityScoresRequest{
		DraftId: draftID,
		ScoresInput: &dnd5ev1alpha1.UpdateAbilityScoresRequest_AbilityScores{
			AbilityScores: &dnd5ev1alpha1.AbilityScores{Strength: 15, Dexterity: 13, Constitution: 14, Intelligence: 8, Wisdom: 12, Charisma: 10},
		},
	})
	s.Require().NoError(err)

	finalizeResp, err := s.server.CharacterClient.FinalizeDraft(ctx, &dnd5ev1alpha1.FinalizeDraftRequest{DraftId: draftID})
	s.Require().NoError(err)
	s.Require().NotNil(finalizeResp.GetCharacter())
	s.Equal(dnd5ev1alpha1.Race_RACE_DWARF, finalizeResp.GetCharacter().GetRace())

	// Armour class is folded at every read and stored nowhere
	// (rpg-project#538 slice 5): unarmoured barbarian, 10 + DEX 1 + CON 3
	// (14 + dwarf 2 = 16).
	const foldedAC = int32(14)
	characterID := finalizeResp.GetCharacter().GetId()
	s.Equal(foldedAC, finalizeResp.GetCharacter().GetCombatStats().GetArmorClass(), "FinalizeDraft")

	got, err := s.server.CharacterClient.GetCharacter(ctx, &dnd5ev1alpha1.GetCharacterRequest{CharacterId: characterID})
	s.Require().NoError(err)
	s.Equal(foldedAC, got.GetCharacter().GetCombatStats().GetArmorClass(), "GetCharacter")

	listed, err := s.server.CharacterClient.ListCharacters(ctx, &dnd5ev1alpha1.ListCharactersRequest{})
	s.Require().NoError(err)
	var listedAC *int32
	for _, c := range listed.GetCharacters() {
		if c.GetId() == characterID {
			ac := c.GetCombatStats().GetArmorClass()
			listedAC = &ac
		}
	}
	s.Require().NotNil(listedAC, "the finalized character is listed")
	s.Equal(foldedAC, *listedAC, "ListCharacters")

	stored, err := s.server.RedisClient().Get(ctx, "character:"+characterID).Result()
	s.Require().NoError(err)
	s.NotContains(stored, "armor_class", "no record rpg-api writes carries an armour class")
}

func (s *CharacterCreationSuite) TestCreateBarbarian() {
	s.T().Log("Creating Barbarian character...")
	ctx := s.authCtx("test-player-barbarian")

	createResp, err := s.server.CharacterClient.CreateDraft(ctx, &dnd5ev1alpha1.CreateDraftRequest{})
	s.Require().NoError(err)
	draftID := createResp.GetDraft().GetId()

	_, err = s.server.CharacterClient.UpdateName(ctx, &dnd5ev1alpha1.UpdateNameRequest{
		DraftId: draftID, Name: "Grog",
	})
	s.Require().NoError(err)

	_, err = s.server.CharacterClient.UpdateRace(ctx, &dnd5ev1alpha1.UpdateRaceRequest{
		DraftId: draftID,
		Race:    dnd5ev1alpha1.Race_RACE_HUMAN,
		RaceChoices: []*dnd5ev1alpha1.ChoiceData{
			{
				Category:  dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_LANGUAGES,
				Source:    dnd5ev1alpha1.ChoiceSource_CHOICE_SOURCE_RACE,
				Selection: &dnd5ev1alpha1.ChoiceData_Languages{Languages: &dnd5ev1alpha1.LanguageSelection{Languages: []dnd5ev1alpha1.Language{dnd5ev1alpha1.Language_LANGUAGE_ORC}}},
			},
		},
	})
	s.Require().NoError(err)

	_, err = s.server.CharacterClient.UpdateClass(ctx, &dnd5ev1alpha1.UpdateClassRequest{
		DraftId: draftID,
		Class:   dnd5ev1alpha1.Class_CLASS_BARBARIAN,
		ClassChoices: []*dnd5ev1alpha1.ChoiceData{
			{Category: dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_SKILLS, Source: dnd5ev1alpha1.ChoiceSource_CHOICE_SOURCE_CLASS, Selection: &dnd5ev1alpha1.ChoiceData_Skills{Skills: &dnd5ev1alpha1.SkillSelection{Skills: []dnd5ev1alpha1.Skill{dnd5ev1alpha1.Skill_SKILL_ATHLETICS, dnd5ev1alpha1.Skill_SKILL_INTIMIDATION}}}},
			{Category: dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_EQUIPMENT, Source: dnd5ev1alpha1.ChoiceSource_CHOICE_SOURCE_CLASS, ChoiceId: "barbarian-weapons-primary", OptionId: "barbarian-weapon-a", Selection: &dnd5ev1alpha1.ChoiceData_Equipment{Equipment: &dnd5ev1alpha1.EquipmentSelection{}}},
			{Category: dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_EQUIPMENT, Source: dnd5ev1alpha1.ChoiceSource_CHOICE_SOURCE_CLASS, ChoiceId: "barbarian-weapons-secondary", OptionId: "barbarian-secondary-a", Selection: &dnd5ev1alpha1.ChoiceData_Equipment{Equipment: &dnd5ev1alpha1.EquipmentSelection{}}},
			{Category: dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_EQUIPMENT, Source: dnd5ev1alpha1.ChoiceSource_CHOICE_SOURCE_CLASS, ChoiceId: "barbarian-pack", OptionId: "barbarian-pack-a", Selection: &dnd5ev1alpha1.ChoiceData_Equipment{Equipment: &dnd5ev1alpha1.EquipmentSelection{}}},
		},
	})
	s.Require().NoError(err)

	_, err = s.server.CharacterClient.UpdateBackground(ctx, &dnd5ev1alpha1.UpdateBackgroundRequest{
		DraftId: draftID, Background: dnd5ev1alpha1.Background_BACKGROUND_OUTLANDER,
		BackgroundChoices: outlanderBackgroundChoices(),
	})
	s.Require().NoError(err)

	_, err = s.server.CharacterClient.UpdateAbilityScores(ctx, &dnd5ev1alpha1.UpdateAbilityScoresRequest{
		DraftId:     draftID,
		ScoresInput: &dnd5ev1alpha1.UpdateAbilityScoresRequest_AbilityScores{AbilityScores: &dnd5ev1alpha1.AbilityScores{Strength: 15, Dexterity: 13, Constitution: 14, Intelligence: 8, Wisdom: 12, Charisma: 10}},
	})
	s.Require().NoError(err)

	finalizeResp, err := s.server.CharacterClient.FinalizeDraft(ctx, &dnd5ev1alpha1.FinalizeDraftRequest{DraftId: draftID})
	s.Require().NoError(err)
	s.Require().NotNil(finalizeResp.GetCharacter())

	char := finalizeResp.GetCharacter()
	s.T().Logf("✅ Barbarian created: %s", char.GetId())
	s.assertInventoryCounts(char, map[string]int32{
		weapons.Javelin: 4,
	})

	persisted, err := s.server.CharacterClient.GetCharacter(ctx, &dnd5ev1alpha1.GetCharacterRequest{CharacterId: char.GetId()})
	s.Require().NoError(err)
	s.assertInventoryCounts(persisted.GetCharacter(), map[string]int32{
		weapons.Javelin: 4,
	})
}

// =============================================================================
// VALIDATION TESTS - Find gaps in character creation
// =============================================================================

func (s *CharacterCreationSuite) TestValidation_MissingName() {
	ctx := s.authCtx("test-validation-name")

	createResp, err := s.server.CharacterClient.CreateDraft(ctx, &dnd5ev1alpha1.CreateDraftRequest{})
	s.Require().NoError(err)
	draftID := createResp.GetDraft().GetId()

	// Set everything except name
	_, _ = s.server.CharacterClient.UpdateRace(ctx, &dnd5ev1alpha1.UpdateRaceRequest{DraftId: draftID, Race: dnd5ev1alpha1.Race_RACE_HUMAN})
	_, _ = s.server.CharacterClient.UpdateClass(ctx, &dnd5ev1alpha1.UpdateClassRequest{DraftId: draftID, Class: dnd5ev1alpha1.Class_CLASS_FIGHTER})

	// Try to finalize without name
	_, err = s.server.CharacterClient.FinalizeDraft(ctx, &dnd5ev1alpha1.FinalizeDraftRequest{DraftId: draftID})
	s.Assert().Error(err, "should fail without name")
	s.T().Logf("✅ Correctly rejected: %v", err)
}

func (s *CharacterCreationSuite) TestValidation_MissingRace() {
	ctx := s.authCtx("test-validation-race")

	createResp, err := s.server.CharacterClient.CreateDraft(ctx, &dnd5ev1alpha1.CreateDraftRequest{})
	s.Require().NoError(err)
	draftID := createResp.GetDraft().GetId()

	_, _ = s.server.CharacterClient.UpdateName(ctx, &dnd5ev1alpha1.UpdateNameRequest{DraftId: draftID, Name: "Test"})
	_, _ = s.server.CharacterClient.UpdateClass(ctx, &dnd5ev1alpha1.UpdateClassRequest{DraftId: draftID, Class: dnd5ev1alpha1.Class_CLASS_FIGHTER})

	_, err = s.server.CharacterClient.FinalizeDraft(ctx, &dnd5ev1alpha1.FinalizeDraftRequest{DraftId: draftID})
	s.Assert().Error(err, "should fail without race")
	s.T().Logf("✅ Correctly rejected: %v", err)
}

func (s *CharacterCreationSuite) TestValidation_MissingClass() {
	ctx := s.authCtx("test-validation-class")

	createResp, err := s.server.CharacterClient.CreateDraft(ctx, &dnd5ev1alpha1.CreateDraftRequest{})
	s.Require().NoError(err)
	draftID := createResp.GetDraft().GetId()

	_, _ = s.server.CharacterClient.UpdateName(ctx, &dnd5ev1alpha1.UpdateNameRequest{DraftId: draftID, Name: "Test"})
	_, _ = s.server.CharacterClient.UpdateRace(ctx, &dnd5ev1alpha1.UpdateRaceRequest{DraftId: draftID, Race: dnd5ev1alpha1.Race_RACE_HUMAN})

	_, err = s.server.CharacterClient.FinalizeDraft(ctx, &dnd5ev1alpha1.FinalizeDraftRequest{DraftId: draftID})
	s.Assert().Error(err, "should fail without class")
	s.T().Logf("✅ Correctly rejected: %v", err)
}

func (s *CharacterCreationSuite) TestListClasses_ProjectsMonkDescription() {
	ctx := s.authCtx("test-list-classes-monk-description")

	listResp, err := s.server.CharacterClient.ListClasses(ctx, &dnd5ev1alpha1.ListClassesRequest{})
	s.Require().NoError(err)

	for _, classInfo := range listResp.GetClasses() {
		if classInfo.GetClassId() == dnd5ev1alpha1.Class_CLASS_MONK {
			s.Assert().Equal(
				"A master of martial arts, harnessing inner power through discipline. "+
					"Monk weapons are shortswords and simple melee weapons without the Heavy or Two-Handed property",
				classInfo.GetDescription(),
			)
			return
		}
	}

	s.Fail("ListClasses should include Monk")
}

func (s *CharacterCreationSuite) TestListClasses_PopulatesEquipmentDetail() {
	ctx := s.authCtx("test-list-classes-equipment-detail")

	listResp, err := s.server.CharacterClient.ListClasses(ctx, &dnd5ev1alpha1.ListClassesRequest{})
	s.Require().NoError(err)

	var fighterInfo *dnd5ev1alpha1.ClassInfo
	for _, classInfo := range listResp.GetClasses() {
		if classInfo.GetClassId() == dnd5ev1alpha1.Class_CLASS_FIGHTER {
			fighterInfo = classInfo
			break
		}
	}
	s.Require().NotNil(fighterInfo, "ListClasses should include Fighter")

	var armorChoice *dnd5ev1alpha1.Choice
	for _, choice := range fighterInfo.GetChoices() {
		if choice.GetId() == "fighter-armor" {
			armorChoice = choice
			break
		}
	}
	s.Require().NotNil(armorChoice, "Fighter should advertise an armor equipment choice")

	bundles := armorChoice.GetEquipmentOptions().GetBundles()
	s.Require().Len(bundles, 2, "fighter-armor should have 2 bundle options")

	// Bundle 0: chain mail (armor item) - assert equipment_detail is populated
	// over the real gRPC path, not just the converter unit.
	chainMailBundle := bundles[0]
	s.Require().Len(chainMailBundle.GetItems(), 1)
	chainMail := chainMailBundle.GetItems()[0]
	s.Assert().Equal("chain-mail", chainMail.GetSelectionId())
	s.Require().NotNil(chainMail.GetEquipmentDetail(),
		"chain mail EquipmentItem should carry equipment_detail over the wire")
	armorData := chainMail.GetEquipmentDetail().GetArmorData()
	s.Require().NotNil(armorData, "chain mail equipment_detail should carry armor data")
	s.Assert().Equal(int32(16), armorData.GetBaseAc())
	s.Assert().True(armorData.GetStealthDisadvantage())

	// Bundle 1 is the legacy concrete path. Keep every published field in
	// order: category-choice conversion must not regress existing bundles.
	leatherBundle := bundles[1]
	legacyItems := leatherBundle.GetItems()
	s.Require().Len(legacyItems, 3)
	s.Assert().Equal([]string{"leather", "longbow", "arrows-20"}, equipmentSelectionIDs(legacyItems))
	s.Assert().Equal([]int32{1, 1, 1}, equipmentItemQuantities(legacyItems))

	leather := legacyItems[0]
	s.Assert().Equal(dnd5ev1alpha1.Armor_ARMOR_LEATHER, leather.GetArmor())
	s.Require().NotNil(leather.GetEquipmentDetail(), "leather should carry resolved detail over the wire")
	s.Assert().Equal("Leather Armor", leather.GetEquipmentDetail().GetName())
	leatherData := leather.GetEquipmentDetail().GetArmorData()
	s.Require().NotNil(leatherData)
	s.Assert().Equal(dnd5ev1alpha1.ArmorCategory_ARMOR_CATEGORY_LIGHT, leatherData.GetArmorCategory())
	s.Assert().Equal(int32(11), leatherData.GetBaseAc())
	s.Assert().True(leatherData.GetDexBonus())

	longbow := legacyItems[1]
	s.Assert().Equal(dnd5ev1alpha1.Weapon_WEAPON_LONGBOW, longbow.GetWeapon())
	s.Require().NotNil(longbow.GetEquipmentDetail(),
		"longbow EquipmentItem should carry equipment_detail over the wire")
	s.Assert().Equal("Longbow", longbow.GetEquipmentDetail().GetName())
	weaponData := longbow.GetEquipmentDetail().GetWeaponData()
	s.Require().NotNil(weaponData, "longbow equipment_detail should carry weapon data")
	s.Assert().Equal("1d8", weaponData.GetDamageDice())
	s.Assert().Equal(dnd5ev1alpha1.DamageType_DAMAGE_TYPE_PIERCING, weaponData.GetDamageType())
	s.Assert().Equal(int32(150), weaponData.GetNormalRange())
	s.Assert().Equal(int32(600), weaponData.GetLongRange())

	arrows := legacyItems[2]
	s.Assert().Nil(arrows.GetTypeHint(), "legacy ammunition type hint must remain absent")
	s.Require().NotNil(arrows.GetEquipmentDetail(), "arrows should carry resolved detail over the wire")
	s.Assert().Equal("Arrows (20)", arrows.GetEquipmentDetail().GetName())
	s.Assert().Equal(dnd5ev1alpha1.EquipmentCategory_EQUIPMENT_CATEGORY_ADVENTURING_GEAR,
		arrows.GetEquipmentDetail().GetCategory())
	s.Assert().Nil(arrows.GetEquipmentDetail().GetEquipmentData())
}

func (s *CharacterCreationSuite) TestListClasses_MapsResolvedCategoryChoiceOptions() {
	ctx := s.authCtx("test-list-classes-category-choice-options")

	response, err := s.server.CharacterClient.ListClasses(ctx, &dnd5ev1alpha1.ListClassesRequest{})
	s.Require().NoError(err)

	classesByID := make(map[dnd5ev1alpha1.Class]*dnd5ev1alpha1.ClassInfo, len(response.GetClasses()))
	for _, classInfo := range response.GetClasses() {
		classesByID[classInfo.GetClassId()] = classInfo
	}

	fighterMartial := categoryChoiceFromClass(s.T(), classesByID[dnd5ev1alpha1.Class_CLASS_FIGHTER], "fighter-weapons-primary", "fighter-weapon-a")
	assertCategoryWeaponOptions(
		s.T(),
		fighterMartial.GetOptions(),
		[]string{
			// "net" dropped: rpg-toolkit#1146 (composable attack damage
			// provider, dnd5e v0.97.0) removed the Net weapon from the
			// toolkit's registry entirely, so the real RPC this suite drives
			// no longer offers it as a martial-ranged option.
			"greatsword", "longsword", "rapier", "shortsword", "battleaxe", "flail", "glaive", "greataxe",
			"halberd", "lance", "maul", "morningstar", "pike", "scimitar", "trident", "war-pick",
			"warhammer", "whip", "heavy-crossbow", "longbow", "blowgun", "hand-crossbow",
		},
	)
	longbow := equipmentItemByID(s.T(), fighterMartial.GetOptions(), "longbow")
	s.Equal(dnd5ev1alpha1.Weapon_WEAPON_LONGBOW, longbow.GetWeapon())
	s.Equal(int32(1), longbow.GetQuantity())
	s.Require().NotNil(longbow.GetEquipmentDetail(), "resolved detail must survive the real RPC")
	s.Equal("Longbow", longbow.GetEquipmentDetail().GetName())
	s.Equal("1d8", longbow.GetEquipmentDetail().GetWeaponData().GetDamageDice())

	monkFixed := equipmentBundleFromClass(s.T(), classesByID[dnd5ev1alpha1.Class_CLASS_MONK], "monk-weapons-primary", "monk-weapon-a")
	s.Require().Empty(monkFixed.GetCategoryChoices(), "fixed Monk alternative must not become a category choice")
	s.Require().Len(monkFixed.GetItems(), 1)
	shortsword := monkFixed.GetItems()[0]
	s.Equal("shortsword", shortsword.GetSelectionId())
	s.Equal(int32(1), shortsword.GetQuantity())
	s.Equal(dnd5ev1alpha1.Weapon_WEAPON_SHORTSWORD, shortsword.GetWeapon())
	s.Require().NotNil(shortsword.GetEquipmentDetail())
	s.Equal("Shortsword", shortsword.GetEquipmentDetail().GetName())
	s.Equal(int32(10), shortsword.GetEquipmentDetail().GetCost().GetQuantity())
	s.Equal("gp", shortsword.GetEquipmentDetail().GetCost().GetUnit())

	monkSimple := categoryChoiceFromClass(s.T(), classesByID[dnd5ev1alpha1.Class_CLASS_MONK], "monk-weapons-primary", "monk-weapon-b")
	assertCategoryWeaponOptions(
		s.T(),
		monkSimple.GetOptions(),
		[]string{
			"club", "dagger", "handaxe", "javelin", "greatclub", "light-hammer", "mace", "quarterstaff",
			"sickle", "spear", "light-crossbow", "shortbow", "dart", "sling",
		},
	)
	monkIDs := equipmentSelectionIDs(monkSimple.GetOptions())
	s.Assert().NotContains(monkIDs, "shortsword", "shortsword remains the separate fixed Monk alternative")
	s.Assert().NotContains(monkIDs, "unarmed-strike", "toolkit special-weapon exclusion must survive the RPC")
}

func equipmentBundleFromClass(t *testing.T, classInfo *dnd5ev1alpha1.ClassInfo, choiceID, bundleID string) *dnd5ev1alpha1.EquipmentBundle {
	t.Helper()
	require.NotNil(t, classInfo)
	for _, choice := range classInfo.GetChoices() {
		if choice.GetId() != choiceID {
			continue
		}
		for _, bundle := range choice.GetEquipmentOptions().GetBundles() {
			if bundle.GetId() == bundleID {
				return bundle
			}
		}
	}
	require.Failf(t, "missing equipment bundle", "choice %q bundle %q", choiceID, bundleID)
	return nil
}

func categoryChoiceFromClass(t *testing.T, classInfo *dnd5ev1alpha1.ClassInfo, choiceID, bundleID string) *dnd5ev1alpha1.EquipmentCategoryChoice {
	t.Helper()
	require.NotNil(t, classInfo)
	for _, choice := range classInfo.GetChoices() {
		if choice.GetId() != choiceID {
			continue
		}
		for _, bundle := range choice.GetEquipmentOptions().GetBundles() {
			if bundle.GetId() == bundleID {
				require.Len(t, bundle.GetCategoryChoices(), 1)
				return bundle.GetCategoryChoices()[0]
			}
		}
	}
	require.Failf(t, "missing category choice", "choice %q bundle %q", choiceID, bundleID)
	return nil
}

func equipmentSelectionIDs(items []*dnd5ev1alpha1.EquipmentItem) []string {
	ids := make([]string, 0, len(items))
	for _, item := range items {
		ids = append(ids, item.GetSelectionId())
	}
	return ids
}

func equipmentItemQuantities(items []*dnd5ev1alpha1.EquipmentItem) []int32 {
	quantities := make([]int32, 0, len(items))
	for _, item := range items {
		quantities = append(quantities, item.GetQuantity())
	}
	return quantities
}

func assertCategoryWeaponOptions(t *testing.T, actual []*dnd5ev1alpha1.EquipmentItem, expectedIDs []string) {
	t.Helper()
	require.Equal(t, expectedIDs, equipmentSelectionIDs(actual), "category option IDs and registry order")
	require.Len(t, actual, len(expectedIDs))
	for index, item := range actual {
		require.NotNil(t, item, "option %d", index)
		require.Equal(t, int32(1), item.GetQuantity(), "option %d quantity", index)
		require.NotEqual(t, dnd5ev1alpha1.Weapon_WEAPON_UNSPECIFIED, item.GetWeapon(), "option %d type hint", index)
		require.NotNil(t, item.GetEquipmentDetail(), "option %d detail", index)
		require.NotNil(t, item.GetEquipmentDetail().GetWeaponData(), "option %d weapon detail", index)
		require.NotEmpty(t, item.GetEquipmentDetail().GetName(), "option %d detail name", index)
	}
}

func equipmentItemByID(t *testing.T, items []*dnd5ev1alpha1.EquipmentItem, selectionID string) *dnd5ev1alpha1.EquipmentItem {
	t.Helper()
	for _, item := range items {
		if item.GetSelectionId() == selectionID {
			return item
		}
	}
	require.Failf(t, "missing equipment item", "selection ID %q", selectionID)
	return nil
}

func (s *CharacterCreationSuite) TestListRaces_PopulatesTraits() {
	ctx := s.authCtx("test-list-races-traits")

	listResp, err := s.server.CharacterClient.ListRaces(ctx, &dnd5ev1alpha1.ListRacesRequest{})
	s.Require().NoError(err)

	var humanInfo, elfInfo, dwarfInfo *dnd5ev1alpha1.RaceInfo
	for _, raceInfo := range listResp.GetRaces() {
		switch raceInfo.GetRaceId() {
		case dnd5ev1alpha1.Race_RACE_HUMAN:
			humanInfo = raceInfo
		case dnd5ev1alpha1.Race_RACE_ELF:
			elfInfo = raceInfo
		case dnd5ev1alpha1.Race_RACE_DWARF:
			dwarfInfo = raceInfo
		}
	}
	s.Require().NotNil(humanInfo, "ListRaces should include Human")
	s.Require().NotNil(elfInfo, "ListRaces should include Elf")
	s.Require().NotNil(dwarfInfo, "ListRaces should include Dwarf")

	// Human has no toolkit traits - assert the real correct-empty behavior,
	// not just "doesn't crash".
	s.Assert().Empty(humanInfo.GetTraits(), "Human should have no racial traits on the wire")

	// Elf and Dwarf have real toolkit traits - assert they travel over the
	// real ListRaces RPC (not a converter-only unit test), with both name
	// and description populated.
	s.Require().NotEmpty(elfInfo.GetTraits(), "Elf should carry racial traits over the wire")
	elfNames := make([]string, 0, len(elfInfo.GetTraits()))
	for _, trait := range elfInfo.GetTraits() {
		elfNames = append(elfNames, trait.GetName())
		s.Assert().NotEmpty(trait.GetDescription(), "trait %q should carry a description over the wire", trait.GetName())
	}
	s.Assert().Contains(elfNames, "Darkvision")
	s.Assert().Contains(elfNames, "Fey Ancestry")

	s.Require().NotEmpty(dwarfInfo.GetTraits(), "Dwarf should carry racial traits over the wire")
	dwarfNames := make([]string, 0, len(dwarfInfo.GetTraits()))
	for _, trait := range dwarfInfo.GetTraits() {
		dwarfNames = append(dwarfNames, trait.GetName())
	}
	s.Assert().Contains(dwarfNames, "Stonecunning")
}

func (s *CharacterCreationSuite) TestCreateMonk_FixedShortsword() {
	ctx := s.authCtx("test-player-monk-shortsword")
	char := s.createMonkWithPrimaryWeapon(ctx, "monk-weapon-a", dnd5ev1alpha1.Weapon_WEAPON_UNSPECIFIED)

	expectedInventory := map[string]int32{
		weapons.Dart:       10,
		weapons.Shortsword: 1,
	}
	s.assertInventoryCounts(char, expectedInventory)

	persisted, err := s.server.CharacterClient.GetCharacter(ctx, &dnd5ev1alpha1.GetCharacterRequest{CharacterId: char.GetId()})
	s.Require().NoError(err)
	s.assertInventoryCounts(persisted.GetCharacter(), expectedInventory)
}

func (s *CharacterCreationSuite) TestCreateMonk_SimpleRangedCategorySelections() {
	testCases := []struct {
		name     string
		weapon   dnd5ev1alpha1.Weapon
		expected map[string]int32
	}{
		{
			name:   "club",
			weapon: dnd5ev1alpha1.Weapon_WEAPON_CLUB,
			expected: map[string]int32{
				weapons.Club: 1,
				weapons.Dart: 10,
			},
		},
		{
			name:   "dart",
			weapon: dnd5ev1alpha1.Weapon_WEAPON_DART,
			expected: map[string]int32{
				weapons.Dart: 11, // 10 class-granted darts + the selected category weapon
			},
		},
		{
			name:   "light-crossbow",
			weapon: dnd5ev1alpha1.Weapon_WEAPON_LIGHT_CROSSBOW,
			expected: map[string]int32{
				weapons.Dart:          10,
				weapons.LightCrossbow: 1,
			},
		},
	}

	for _, testCase := range testCases {
		s.Run(testCase.name, func() {
			ctx := s.authCtx("test-player-monk-" + testCase.name)
			char := s.createMonkWithPrimaryWeapon(ctx, "monk-weapon-b", testCase.weapon)
			s.assertInventoryCounts(char, testCase.expected)

			persisted, err := s.server.CharacterClient.GetCharacter(ctx, &dnd5ev1alpha1.GetCharacterRequest{CharacterId: char.GetId()})
			s.Require().NoError(err)
			s.assertInventoryCounts(persisted.GetCharacter(), testCase.expected)
		})
	}
}

func (s *CharacterCreationSuite) TestCreateMonk_RejectsLiveAndPersistedUnarmedStrikeCategorySelection() {
	ctx := s.authCtx("test-player-monk-unarmed-strike")

	// A live request must fail before the invalid selection is saved.
	createResp, err := s.server.CharacterClient.CreateDraft(ctx, &dnd5ev1alpha1.CreateDraftRequest{})
	s.Require().NoError(err)
	invalidChoices := monkClassChoices("monk-weapon-b", dnd5ev1alpha1.Weapon_WEAPON_UNSPECIFIED)
	invalidChoices[1].GetEquipment().Items = []*dnd5ev1alpha1.EquipmentSelectionItem{{
		Equipment: &dnd5ev1alpha1.EquipmentSelectionItem_OtherEquipmentId{OtherEquipmentId: weapons.UnarmedStrike},
	}}
	_, err = s.server.CharacterClient.UpdateClass(ctx, &dnd5ev1alpha1.UpdateClassRequest{
		DraftId:      createResp.GetDraft().GetId(),
		Class:        dnd5ev1alpha1.Class_CLASS_MONK,
		ClassChoices: invalidChoices,
	})
	s.Require().Error(err)
	s.ErrorContains(err, "Invalid equipment choice 'unarmed-strike'")

	// Seed the serialized shape accepted by v0.70.0, then prove the real
	// FinalizeDraft RPC revalidates persisted selections before creating a character.
	draftID := s.createMonkDraftWithPrimaryWeapon(ctx, "monk-weapon-b", dnd5ev1alpha1.Weapon_WEAPON_CLUB)
	draftRepo := s.newDraftRepository()
	stored, err := draftRepo.Get(ctx, characterdraft.GetInput{ID: draftID})
	s.Require().NoError(err)
	mutated := false
	for i := range stored.Draft.Data.Choices {
		choice := &stored.Draft.Data.Choices[i]
		if choice.ChoiceID == "monk-weapons-primary" && choice.OptionID == "monk-weapon-b" {
			choice.EquipmentSelection = []shared.SelectionID{weapons.UnarmedStrike}
			mutated = true
			break
		}
	}
	s.Require().True(mutated, "valid Monk category selection must be persisted before the regression mutation")
	_, err = draftRepo.Update(ctx, characterdraft.UpdateInput{Draft: stored.Draft})
	s.Require().NoError(err)

	_, err = s.server.CharacterClient.FinalizeDraft(ctx, &dnd5ev1alpha1.FinalizeDraftRequest{DraftId: draftID})
	s.Require().Error(err)
	s.ErrorContains(err, "unarmed-strike")
}

func (s *CharacterCreationSuite) newDraftRepository() characterdraft.Repository {
	client, err := redisclient.NewClient(sharedRedis.Addr, nil)
	s.Require().NoError(err)
	s.T().Cleanup(func() { _ = client.Close() })

	repo, err := characterdraft.NewRedis(&characterdraft.Config{
		Client:      client,
		Clock:       clock.New(),
		IDGenerator: idgen.NewPrefixed("test-draft-"),
	})
	s.Require().NoError(err)
	return repo
}

func (s *CharacterCreationSuite) createMonkWithPrimaryWeapon(
	ctx context.Context,
	optionID string,
	weapon dnd5ev1alpha1.Weapon,
) *dnd5ev1alpha1.Character {
	draftID := s.createMonkDraftWithPrimaryWeapon(ctx, optionID, weapon)

	finalizeResp, err := s.server.CharacterClient.FinalizeDraft(ctx, &dnd5ev1alpha1.FinalizeDraftRequest{
		DraftId: draftID,
	})
	s.Require().NoError(err, "finalize should succeed")
	s.Require().NotNil(finalizeResp.GetCharacter())

	char := finalizeResp.GetCharacter()
	s.Assert().Equal("Shadow", char.GetName())
	s.Assert().Equal(dnd5ev1alpha1.Class_CLASS_MONK, char.GetClass())
	s.T().Logf("✅ Monk created: %s", char.GetId())
	return char
}

func (s *CharacterCreationSuite) createMonkDraftWithPrimaryWeapon(
	ctx context.Context,
	optionID string,
	weapon dnd5ev1alpha1.Weapon,
) string {
	s.T().Logf("Creating Monk with primary weapon option %s...", optionID)

	// Create draft
	createResp, err := s.server.CharacterClient.CreateDraft(ctx, &dnd5ev1alpha1.CreateDraftRequest{})
	s.Require().NoError(err)
	draftID := createResp.GetDraft().GetId()

	// Set name
	_, err = s.server.CharacterClient.UpdateName(ctx, &dnd5ev1alpha1.UpdateNameRequest{
		DraftId: draftID,
		Name:    "Shadow",
	})
	s.Require().NoError(err)

	// Set Human with language choice
	_, err = s.server.CharacterClient.UpdateRace(ctx, &dnd5ev1alpha1.UpdateRaceRequest{
		DraftId: draftID,
		Race:    dnd5ev1alpha1.Race_RACE_HUMAN,
		RaceChoices: []*dnd5ev1alpha1.ChoiceData{
			{
				Category: dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_LANGUAGES,
				Source:   dnd5ev1alpha1.ChoiceSource_CHOICE_SOURCE_RACE,
				Selection: &dnd5ev1alpha1.ChoiceData_Languages{
					Languages: &dnd5ev1alpha1.LanguageSelection{
						Languages: []dnd5ev1alpha1.Language{dnd5ev1alpha1.Language_LANGUAGE_ELVISH},
					},
				},
			},
		},
	})
	s.Require().NoError(err)

	// Set Monk with required choices.
	_, err = s.server.CharacterClient.UpdateClass(ctx, &dnd5ev1alpha1.UpdateClassRequest{
		DraftId:      draftID,
		Class:        dnd5ev1alpha1.Class_CLASS_MONK,
		ClassChoices: monkClassChoices(optionID, weapon),
	})
	s.Require().NoError(err)

	// Set background
	_, err = s.server.CharacterClient.UpdateBackground(ctx, &dnd5ev1alpha1.UpdateBackgroundRequest{
		DraftId:    draftID,
		Background: dnd5ev1alpha1.Background_BACKGROUND_HERMIT,
	})
	s.Require().NoError(err)

	// Set ability scores (Monk-optimized: DEX > WIS > CON)
	_, err = s.server.CharacterClient.UpdateAbilityScores(ctx, &dnd5ev1alpha1.UpdateAbilityScoresRequest{
		DraftId: draftID,
		ScoresInput: &dnd5ev1alpha1.UpdateAbilityScoresRequest_AbilityScores{
			AbilityScores: &dnd5ev1alpha1.AbilityScores{
				Strength:     10,
				Dexterity:    15,
				Constitution: 14,
				Intelligence: 8,
				Wisdom:       13,
				Charisma:     12,
			},
		},
	})
	s.Require().NoError(err)

	return draftID
}

// soldierBackgroundChoices is Soldier's own real choices (rpg-toolkit#1554):
// unlike the other seven backgrounds with a choice, Soldier needs both an
// Equipment pick (bone dice or a deck of cards, two fixed options) and an
// independent Tools proficiency pick (one of four gaming-set types) --
// picking dice for both here, but they are unrelated selection spaces by
// RAW, not a matched pair.
func soldierBackgroundChoices() []*dnd5ev1alpha1.ChoiceData {
	return []*dnd5ev1alpha1.ChoiceData{
		{
			Category:  dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_EQUIPMENT,
			Source:    dnd5ev1alpha1.ChoiceSource_CHOICE_SOURCE_BACKGROUND,
			ChoiceId:  "soldier-gaming-set-item",
			OptionId:  "soldier-gaming-set-a",
			Selection: &dnd5ev1alpha1.ChoiceData_Equipment{Equipment: &dnd5ev1alpha1.EquipmentSelection{}},
		},
		{
			Category: dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_TOOLS,
			Source:   dnd5ev1alpha1.ChoiceSource_CHOICE_SOURCE_BACKGROUND,
			ChoiceId: "soldier-gaming-set-proficiency",
			Selection: &dnd5ev1alpha1.ChoiceData_Tools{Tools: &dnd5ev1alpha1.ToolSelection{
				Tools: []dnd5ev1alpha1.Tool{dnd5ev1alpha1.Tool_TOOL_DICE_SET},
			}},
		},
	}
}

// outlanderBackgroundChoices is Outlander's own real choice (rpg-toolkit#1554):
// one musical instrument proficiency, no physical item.
func outlanderBackgroundChoices() []*dnd5ev1alpha1.ChoiceData {
	return []*dnd5ev1alpha1.ChoiceData{
		{
			Category: dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_TOOLS,
			Source:   dnd5ev1alpha1.ChoiceSource_CHOICE_SOURCE_BACKGROUND,
			ChoiceId: "outlander-instrument",
			Selection: &dnd5ev1alpha1.ChoiceData_Tools{Tools: &dnd5ev1alpha1.ToolSelection{
				Tools: []dnd5ev1alpha1.Tool{dnd5ev1alpha1.Tool_TOOL_LUTE},
			}},
		},
	}
}

// criminalBackgroundChoices is Criminal/Spy's own real choice
// (rpg-toolkit#1554): one gaming-set proficiency, no physical item.
func criminalBackgroundChoices() []*dnd5ev1alpha1.ChoiceData {
	return []*dnd5ev1alpha1.ChoiceData{
		{
			Category: dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_TOOLS,
			Source:   dnd5ev1alpha1.ChoiceSource_CHOICE_SOURCE_BACKGROUND,
			ChoiceId: "criminal-gaming-set",
			Selection: &dnd5ev1alpha1.ChoiceData_Tools{Tools: &dnd5ev1alpha1.ToolSelection{
				Tools: []dnd5ev1alpha1.Tool{dnd5ev1alpha1.Tool_TOOL_DICE_SET},
			}},
		},
	}
}

func monkClassChoices(optionID string, weapon dnd5ev1alpha1.Weapon) []*dnd5ev1alpha1.ChoiceData {
	weaponSelection := &dnd5ev1alpha1.EquipmentSelection{}
	if weapon != dnd5ev1alpha1.Weapon_WEAPON_UNSPECIFIED {
		weaponSelection.Items = []*dnd5ev1alpha1.EquipmentSelectionItem{
			{Equipment: &dnd5ev1alpha1.EquipmentSelectionItem_Weapon{Weapon: weapon}},
		}
	}

	return []*dnd5ev1alpha1.ChoiceData{
		{
			Category: dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_SKILLS,
			Source:   dnd5ev1alpha1.ChoiceSource_CHOICE_SOURCE_CLASS,
			Selection: &dnd5ev1alpha1.ChoiceData_Skills{Skills: &dnd5ev1alpha1.SkillSelection{
				Skills: []dnd5ev1alpha1.Skill{dnd5ev1alpha1.Skill_SKILL_ACROBATICS, dnd5ev1alpha1.Skill_SKILL_STEALTH},
			}},
		},
		{
			Category:  dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_EQUIPMENT,
			Source:    dnd5ev1alpha1.ChoiceSource_CHOICE_SOURCE_CLASS,
			ChoiceId:  "monk-weapons-primary",
			OptionId:  optionID,
			Selection: &dnd5ev1alpha1.ChoiceData_Equipment{Equipment: weaponSelection},
		},
		{
			Category:  dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_EQUIPMENT,
			Source:    dnd5ev1alpha1.ChoiceSource_CHOICE_SOURCE_CLASS,
			ChoiceId:  "monk-pack",
			OptionId:  "monk-pack-a",
			Selection: &dnd5ev1alpha1.ChoiceData_Equipment{Equipment: &dnd5ev1alpha1.EquipmentSelection{}},
		},
		{
			Category: dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_TOOLS,
			Source:   dnd5ev1alpha1.ChoiceSource_CHOICE_SOURCE_CLASS,
			Selection: &dnd5ev1alpha1.ChoiceData_Tools{Tools: &dnd5ev1alpha1.ToolSelection{
				Tools: []dnd5ev1alpha1.Tool{dnd5ev1alpha1.Tool_TOOL_CALLIGRAPHER_SUPPLIES},
			}},
		},
	}
}

// The two cantrips this build can cast, as the canonical refs the wire and
// the sheet both speak. Written out rather than built from the toolkit's own
// refs package on purpose: a test that derived the expected string from the
// same helper the handler uses would agree with itself no matter what the
// string became.
const (
	bladeWardRef         = "dnd5e:spells:blade-ward"
	thunderclapRef       = "dnd5e:spells:thunderclap"
	trueStrikeRef        = "dnd5e:spells:true-strike"
	viciousMockeryRef    = "dnd5e:spells:vicious-mockery"
	baneRef              = "dnd5e:spells:bane"
	thunderwaveRef       = "dnd5e:spells:thunderwave"
	dissonantWhispersRef = "dnd5e:spells:dissonant-whispers"
	commandRef           = "dnd5e:spells:command"
)

// TestCreateBard_FinalizesChoosingTwoCantrips is the creation half of the
// cast door (rpg-project#405), and it REPLACES slice one's assertion that a
// bard finalizes with no spell choice at all.
//
// That assertion was true and is not any more, which is the honest shape of
// this change rather than a test loosened to pass. Slice one removed the
// cantrip requirement because nothing could spend what was chosen: there was
// no Cast verb, no slot pool and no reader for the known-spell list. The cast
// door is the reader, so the question is asked again in the same slice its
// answer becomes reachable, and a level-1 bard now MUST choose exactly two.
//
// The choice travels as canonical refs on spell_refs (R8), never as the
// deprecated Spell enum -- which could not name either cantrip if it tried.
//
// WHAT MAKES IT FAIL. Drop the cantrip choice from this draft and finalize
// refuses with "Choose 2 cantrips required"; keep it and stop converting it
// (the arm this slice wrote) and finalize refuses identically, because a
// selection the handler drops is a selection the toolkit never saw. Break the
// ref conversion in either direction and the refs read back off the character
// stop matching.
func (s *CharacterCreationSuite) TestCreateBard_FinalizesChoosingTwoCantrips() {
	ctx := s.authCtx("test-player-bard")

	createResp, err := s.server.CharacterClient.CreateDraft(ctx, &dnd5ev1alpha1.CreateDraftRequest{})
	s.Require().NoError(err)
	draftID := createResp.GetDraft().GetId()

	_, err = s.server.CharacterClient.UpdateName(ctx, &dnd5ev1alpha1.UpdateNameRequest{
		DraftId: draftID, Name: "Bella",
	})
	s.Require().NoError(err)

	_, err = s.server.CharacterClient.UpdateRace(ctx, &dnd5ev1alpha1.UpdateRaceRequest{
		DraftId: draftID,
		Race:    dnd5ev1alpha1.Race_RACE_HUMAN,
		RaceChoices: []*dnd5ev1alpha1.ChoiceData{
			{
				Category: dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_LANGUAGES,
				Source:   dnd5ev1alpha1.ChoiceSource_CHOICE_SOURCE_RACE,
				Selection: &dnd5ev1alpha1.ChoiceData_Languages{
					Languages: &dnd5ev1alpha1.LanguageSelection{
						Languages: []dnd5ev1alpha1.Language{dnd5ev1alpha1.Language_LANGUAGE_ELVISH},
					},
				},
			},
		},
	})
	s.Require().NoError(err)

	// Three skills from the eighteen the toolkit now enumerates, three
	// instruments, one option from each of the bard's three equipment rows,
	// and the two cantrips this build can actually cast.
	_, err = s.server.CharacterClient.UpdateClass(ctx, &dnd5ev1alpha1.UpdateClassRequest{
		DraftId: draftID,
		Class:   dnd5ev1alpha1.Class_CLASS_BARD,
		ClassChoices: []*dnd5ev1alpha1.ChoiceData{
			{
				Category: dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_SKILLS,
				Source:   dnd5ev1alpha1.ChoiceSource_CHOICE_SOURCE_CLASS,
				ChoiceId: "bard-skills",
				Selection: &dnd5ev1alpha1.ChoiceData_Skills{Skills: &dnd5ev1alpha1.SkillSelection{
					Skills: []dnd5ev1alpha1.Skill{
						dnd5ev1alpha1.Skill_SKILL_PERFORMANCE,
						dnd5ev1alpha1.Skill_SKILL_PERSUASION,
						dnd5ev1alpha1.Skill_SKILL_DECEPTION,
					},
				}},
			},
			{
				Category: dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_TOOLS,
				Source:   dnd5ev1alpha1.ChoiceSource_CHOICE_SOURCE_CLASS,
				ChoiceId: "bard-instruments",
				Selection: &dnd5ev1alpha1.ChoiceData_Tools{Tools: &dnd5ev1alpha1.ToolSelection{
					Tools: []dnd5ev1alpha1.Tool{
						dnd5ev1alpha1.Tool_TOOL_LUTE,
						dnd5ev1alpha1.Tool_TOOL_FLUTE,
						dnd5ev1alpha1.Tool_TOOL_DRUM,
					},
				}},
			},
			{
				Category: dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_EQUIPMENT,
				Source:   dnd5ev1alpha1.ChoiceSource_CHOICE_SOURCE_CLASS,
				ChoiceId: "bard-weapons-primary", OptionId: "bard-weapon-a",
				Selection: &dnd5ev1alpha1.ChoiceData_Equipment{Equipment: &dnd5ev1alpha1.EquipmentSelection{}},
			},
			{
				Category: dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_EQUIPMENT,
				Source:   dnd5ev1alpha1.ChoiceSource_CHOICE_SOURCE_CLASS,
				ChoiceId: "bard-pack", OptionId: "bard-pack-b",
				Selection: &dnd5ev1alpha1.ChoiceData_Equipment{Equipment: &dnd5ev1alpha1.EquipmentSelection{}},
			},
			{
				Category: dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_EQUIPMENT,
				Source:   dnd5ev1alpha1.ChoiceSource_CHOICE_SOURCE_CLASS,
				ChoiceId: "bard-instrument", OptionId: "bard-instrument-a",
				Selection: &dnd5ev1alpha1.ChoiceData_Equipment{Equipment: &dnd5ev1alpha1.EquipmentSelection{}},
			},
			{
				Category: dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_CANTRIPS,
				Source:   dnd5ev1alpha1.ChoiceSource_CHOICE_SOURCE_CLASS,
				ChoiceId: "bard-cantrips-1",
				Selection: &dnd5ev1alpha1.ChoiceData_Spells{Spells: &dnd5ev1alpha1.SpellSelection{
					SpellRefs: []string{trueStrikeRef, viciousMockeryRef},
				}},
			},
			{
				Category: dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_SPELLS,
				Source:   dnd5ev1alpha1.ChoiceSource_CHOICE_SOURCE_CLASS,
				ChoiceId: "bard-spells-1",
				Selection: &dnd5ev1alpha1.ChoiceData_Spells{Spells: &dnd5ev1alpha1.SpellSelection{
					SpellRefs: []string{baneRef, thunderwaveRef, dissonantWhispersRef, commandRef},
				}},
			},
		},
	})
	s.Require().NoError(err)

	// THE MENU SAYS THE SAME WORDS THE ANSWER DOES. A choice list offering a
	// vocabulary the submission cannot speak would let both halves be wrong
	// together, so the refs above are asserted to be the refs the server
	// itself offered, read off the class it offers them for.
	listResp, err := s.server.CharacterClient.ListClasses(ctx, &dnd5ev1alpha1.ListClassesRequest{})
	s.Require().NoError(err)

	var bardInfo *dnd5ev1alpha1.ClassInfo
	for _, classInfo := range listResp.GetClasses() {
		if classInfo.GetClassId() == dnd5ev1alpha1.Class_CLASS_BARD {
			bardInfo = classInfo
			break
		}
	}
	s.Require().NotNil(bardInfo, "ListClasses should include Bard")

	var cantripChoice, spellChoice *dnd5ev1alpha1.Choice
	for _, choice := range bardInfo.GetChoices() {
		switch choice.GetChoiceType() {
		case dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_CANTRIPS:
			cantripChoice = choice
		case dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_SPELLS:
			spellChoice = choice
		}
	}
	s.Require().NotNil(cantripChoice, "a bard is asked for cantrips")
	s.Equal(int32(2), cantripChoice.GetChooseCount())
	s.Equal([]string{bladeWardRef, "dnd5e:spells:light", "dnd5e:spells:mending", trueStrikeRef, viciousMockeryRef, thunderclapRef},
		cantripChoice.GetSpellOptions().GetAvailableRefs(),
		"the shared options include catalog-only Light and Mending without changing the pick count")
	s.Empty(cantripChoice.GetSpellOptions().GetAvailable(), //nolint:staticcheck // Asserting the deprecated field stays unwritten.
		"the deprecated enum field is not written beside the refs")
	s.Require().NotNil(spellChoice, "a bard is asked for the provider's leveled spell choice")
	// THE COUNT TRACKS THE CATALOG (rpg-toolkit#1661): while the supported
	// level-1 spells are fewer than the class progression's four, a bard
	// picks all of them, so the number is not pinned here -- it is the size
	// of the offer, and it stops moving at four.
	s.Equal(int32(4), spellChoice.GetChooseCount(),
		"the provider keeps the level-1 pick at four as Healing Word expands the available pool")
	s.Equal(int32(1), spellChoice.GetSpellOptions().GetSpellLevel())
	// Membership, not the whole list: what the leveled pick offers is the
	// rulebook's to widen, and Thunderwave arrived beside Bane as soon as the
	// toolkit could compile it to a cast profile. How many a bard PICKS is a
	// separate fact and is asserted above, on its own.
	s.Contains(spellChoice.GetSpellOptions().GetAvailableRefs(), baneRef)
	s.Contains(spellChoice.GetSpellOptions().GetAvailableRefs(), thunderwaveRef)
	s.Contains(spellChoice.GetSpellOptions().GetAvailableRefs(), dissonantWhispersRef)
	s.Contains(spellChoice.GetSpellOptions().GetAvailableRefs(), commandRef)
	s.Contains(spellChoice.GetSpellOptions().GetAvailableRefs(), "dnd5e:spells:healing-word")
	s.Equal(dnd5ev1alpha1.SpellSelectionType_SPELL_SELECTION_TYPE_UNSPECIFIED,
		spellChoice.GetSpellOptions().GetSelectionType(),
		"API does not infer Known versus Spellbook until the provider authors that fact")

	_, err = s.server.CharacterClient.UpdateBackground(ctx, &dnd5ev1alpha1.UpdateBackgroundRequest{
		DraftId: draftID, Background: dnd5ev1alpha1.Background_BACKGROUND_OUTLANDER,
		BackgroundChoices: outlanderBackgroundChoices(),
	})
	s.Require().NoError(err)

	_, err = s.server.CharacterClient.UpdateAbilityScores(ctx, &dnd5ev1alpha1.UpdateAbilityScoresRequest{
		DraftId: draftID,
		ScoresInput: &dnd5ev1alpha1.UpdateAbilityScoresRequest_AbilityScores{
			AbilityScores: &dnd5ev1alpha1.AbilityScores{
				Strength: 8, Dexterity: 14, Constitution: 12,
				Intelligence: 10, Wisdom: 12, Charisma: 16,
			},
		},
	})
	s.Require().NoError(err)

	finalizeResp, err := s.server.CharacterClient.FinalizeDraft(ctx, &dnd5ev1alpha1.FinalizeDraftRequest{
		DraftId: draftID,
	})
	s.Require().NoError(err, "a level-1 bard must finalize once cantrips and both leveled spells are chosen")
	s.Require().NotNil(finalizeResp.GetCharacter())
	s.Equal(dnd5ev1alpha1.Class_CLASS_BARD, finalizeResp.GetCharacter().GetClass())

	// The cantrips READ BACK OFF THE CHARACTER, which is the whole point of
	// the round trip: the sheet has held these refs since slice one and no
	// field on the wire said so, so a chosen cantrip vanished between
	// finalize and the next read.
	s.Equal([]string{trueStrikeRef, viciousMockeryRef}, finalizeResp.GetCharacter().GetKnownCantrips())
	s.Contains(finalizeResp.GetCharacter().GetKnownSpells(), baneRef,
		"the leveled choice reaches the finalized character through the normal service")
	s.Contains(finalizeResp.GetCharacter().GetKnownSpells(), thunderwaveRef,
		"both of them, not just the first")

	persisted, err := s.server.CharacterClient.GetCharacter(ctx, &dnd5ev1alpha1.GetCharacterRequest{
		CharacterId: finalizeResp.GetCharacter().GetId(),
	})
	s.Require().NoError(err)
	s.Equal(dnd5ev1alpha1.Class_CLASS_BARD, persisted.GetCharacter().GetClass())
	s.Equal([]string{trueStrikeRef, viciousMockeryRef}, persisted.GetCharacter().GetKnownCantrips(),
		"the refs survive the store, not just the finalize response")
	s.Contains(persisted.GetCharacter().GetKnownSpells(), baneRef,
		"the leveled spells survive the same store/reload path")
	s.Contains(persisted.GetCharacter().GetKnownSpells(), thunderwaveRef)

	// -- and the bard PROJECTS. This is the walk's second finding and the one
	// a creation test alone would never have caught: the bard finalized fine
	// and then could not be looked at. In the dungeon her status read
	// "unavailable" and no equipment showed, because GetCharacterData is one
	// call and a refused status view takes the equipment down with it.
	//
	// The cause was three closed catalogs where the design named one: the
	// resource display name had its bard arm and the status view's feature
	// and owner catalogs did not, so the strict projection refused the
	// inspiration pool it had just been told to carry. Recorded on
	// rpg-project#397; fixed in rpg-toolkit's character/status_view.go.
	//
	// Asserted through the same v2 RPC the dungeon calls, not through the
	// orchestrator, because the whole failure was that this response never
	// arrived. --
	viewResp, err := s.server.CharacterClientV2.GetCharacterData(ctx, &characterv2pb.GetCharacterDataRequest{
		CharacterId: finalizeResp.GetCharacter().GetId(),
	})
	s.Require().NoError(err, "a finalized bard must be viewable in a dungeon")

	pools := map[string]*encounterv2pb.ResourceView{}
	for _, resource := range viewResp.GetCharacter().GetResources() {
		pools[resource.GetKey()] = resource
	}

	inspiration, ok := pools["inspiration"]
	s.Require().True(ok, "the bard's own die must reach the view she is looked at through")
	s.Equal("Bardic Inspiration", inspiration.GetName(), "the server authors the label")
	s.Equal(int32(3), inspiration.GetCurrent())
	s.Equal(int32(3), inspiration.GetMaximum(), "the pool is max(1, CHA mod), and CHA 16 is +3")

	// Hit dice ride the same owner catalog and were refused by the same
	// missing arm, so they are the half that says the fix was not
	// inspiration-shaped special-casing.
	_, hasHitDice := pools["hit_dice"]
	s.True(hasHitDice, "a bard's hit dice come through the same owner catalog")

	// -- and the bard finalized with the thing slice one is about: a pool of
	// inspiration dice sized to their Charisma modifier, and no spell slots.
	//
	// READ OFF THE STORED SHEET, not the response. convertCharacterDataToProto
	// drops class resources and spell slots entirely -- both are TODOs that
	// predate this work and affect every class, Rage included -- so asserting
	// either through the wire would be asserting against an empty list and
	// could not fail. --
	stored, err := s.server.CharacterRepo.Get(s.ctx, characterrepo.GetInput{
		ID: finalizeResp.GetCharacter().GetId(),
	})
	s.Require().NoError(err)

	pool, ok := stored.Character.Data.Resources[resources.Inspiration]
	s.Require().True(ok, "a level-1 bard carries an inspiration pool")
	s.Equal(3, pool.Maximum, "the pool is max(1, CHA mod), and CHA 16 is +3")
	s.Equal(3, pool.Current, "a freshly made bard has spent none of it")

	spellSlots, ok := stored.Character.Data.Resources[resources.SpellSlotLevel1]
	s.Require().True(ok, "Bane's provider-authored level-one pool is stored as a canonical resource")
	s.Equal(2, spellSlots.Maximum)
	s.Equal(2, spellSlots.Current)

	// The stored sheet speaks the same canonical refs the wire does, so the
	// projection is a copy rather than a translation that could drift.
	s.Equal([]string{trueStrikeRef, viciousMockeryRef}, stored.Character.Data.KnownCantrips)
	s.Contains(stored.Character.Data.KnownSpells, baneRef)
	s.Contains(stored.Character.Data.KnownSpells, thunderwaveRef)
}

func (s *CharacterCreationSuite) TestSharedNYISpellCatalog() {
	ctx := s.authCtx("catalog-player")
	entries := map[string]*dnd5ev1alpha1.SpellInfo{}
	for _, level := range []int32{0, 1} {
		result, err := s.server.CharacterClient.ListSpellsByLevel(ctx, &dnd5ev1alpha1.ListSpellsByLevelRequest{Level: level})
		s.Require().NoError(err)
		for _, entry := range result.Spells {
			entries[entry.SpellRef] = entry
		}
	}
	for _, id := range []string{"light", "charm-person", "disguise-self", "identify"} {
		entry := entries["dnd5e:spells:"+id]
		s.Require().NotNil(entry, id)
		s.True(entry.NotYetImplemented, id)
	}
	s.Require().NotNil(entries["dnd5e:spells:command"])
	s.False(entries["dnd5e:spells:command"].NotYetImplemented)
}
