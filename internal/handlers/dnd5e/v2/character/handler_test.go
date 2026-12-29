package character

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/stretchr/testify/suite"
	"go.uber.org/mock/gomock"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
	characterpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/v1alpha2/character"
	encounterv2pb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/v1alpha2/encounter"
	"github.com/KirkDiggler/rpg-api/internal/apierr"
	"github.com/KirkDiggler/rpg-api/internal/auth"
	"github.com/KirkDiggler/rpg-api/internal/entities"
	orchcharacter "github.com/KirkDiggler/rpg-api/internal/orchestrators/character"
	charactermock "github.com/KirkDiggler/rpg-api/internal/orchestrators/character/mock"
	dicemock "github.com/KirkDiggler/rpg-api/internal/orchestrators/dice/mock"
	idgenmock "github.com/KirkDiggler/rpg-api/internal/pkg/idgen/mock"
	characterrepomock "github.com/KirkDiggler/rpg-api/internal/repositories/character/mock"
	draftmock "github.com/KirkDiggler/rpg-api/internal/repositories/character_draft/mock"
	"github.com/KirkDiggler/rpg-api/internal/testsupport/levelfixture"
	coreResources "github.com/KirkDiggler/rpg-toolkit/core/resources"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/abilities"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/character"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/classes"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/combat"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/currency"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/equipment"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/features"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/fightingstyles"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/races"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/refs"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/resources"
	sdk "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/session"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/shared"
	tkstatus "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/status"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/weapons"
)

// HandlerTestSuite proves the v1alpha2 character handler is a thin proto<->
// orchestrator wrapper (rpg-api#680): validation, delegation to the shared
// characterService.EquipItem/UnequipItem, error propagation as gRPC status
// codes, and the recomputed CharacterData response — no business logic.
type HandlerTestSuite struct {
	suite.Suite
	ctrl        *gomock.Controller
	mockService *charactermock.MockService
	handler     *Handler
	viewer      *orchcharacter.Orchestrator
	ctx         context.Context

	testCharacterID string
	testPlayerID    string
}

func TestHandlerSuite(t *testing.T) {
	suite.Run(t, new(HandlerTestSuite))
}

func (s *HandlerTestSuite) SetupTest() {
	s.ctrl = gomock.NewController(s.T())
	s.mockService = charactermock.NewMockService(s.ctrl)
	s.ctx = context.Background()
	s.testCharacterID = "char-fighter-1"
	s.testPlayerID = "alice"

	var err error
	s.handler, err = New(&HandlerConfig{CharacterService: s.mockService})
	s.Require().NoError(err)

	// The projection is the orchestrator's (a character no run holds reads in
	// the rulebook's game); the handler is tested as the translator around it.
	s.viewer, err = orchcharacter.New(&orchcharacter.Config{
		DraftRepo:        draftmock.NewMockRepository(s.ctrl),
		CharacterRepo:    characterrepomock.NewMockRepository(s.ctrl),
		DiceService:      dicemock.NewMockService(s.ctrl),
		IDGenerator:      idgenmock.NewMockGenerator(s.ctrl),
		DraftIDGenerator: idgenmock.NewMockGenerator(s.ctrl),
		Equipment:        unusedEquipment{},
		StatusGames:      rulebookStatusGames{},
	})
	s.Require().NoError(err)
	s.mockService.EXPECT().ProjectView(gomock.Any(), gomock.Any()).DoAndReturn(s.viewer.ProjectView).AnyTimes()
}

// rulebookStatusGames reads every character in the rulebook's game.
type rulebookStatusGames struct{}

func (rulebookStatusGames) GameOf(context.Context, *orchcharacter.GameOfInput) (*orchcharacter.GameOfOutput, error) {
	return &orchcharacter.GameOfOutput{Game: tkstatus.RulebookGame()}, nil
}

// unusedEquipment is the viewer's required equipment capability; the viewer
// only projects, so it is never asked.
type unusedEquipment struct{}

func (unusedEquipment) Equip(context.Context, *sdk.EquipInput) (*sdk.EquipOutput, error) {
	return nil, errors.New("viewer never equips")
}

func (unusedEquipment) Unequip(context.Context, *sdk.UnequipInput) (*sdk.UnequipOutput, error) {
	return nil, errors.New("viewer never unequips")
}

func (s *HandlerTestSuite) TearDownTest() {
	s.ctrl.Finish()
}

func (s *HandlerTestSuite) TestNew_MissingConfig() {
	_, err := New(nil)
	s.Require().Error(err)

	_, err = New(&HandlerConfig{})
	s.Require().Error(err)
}

// fighterCharacterEntity is a persisted level-3 Fighter carrying equipment,
// feature-private resources, a condition, and legacy/magic rows that the
// no-magic StatusView must exclude.
func (s *HandlerTestSuite) fighterCharacterEntity() *entities.Character {
	return &entities.Character{
		Data: &character.Data{
			ID:               s.testCharacterID,
			PlayerID:         s.testPlayerID,
			Name:             "Test Fighter",
			Level:            3,
			Levels:           levelfixture.Synthetic(classes.Fighter, 3),
			RaceID:           races.Human,
			ClassID:          classes.Fighter,
			ProficiencyBonus: 2,
			HitPoints:        20,
			MaxHitPoints:     30,
			Wallet:           currency.FromGold(15),
			AbilityScores: shared.AbilityScores{
				abilities.STR: 16,
				abilities.DEX: 12,
				abilities.CON: 14,
				abilities.INT: 10,
				abilities.WIS: 10,
				abilities.CHA: 10,
			},
			Inventory: []character.InventoryItemData{
				{Type: "weapon", ID: "longsword", Quantity: 1},
				{Type: "armor", ID: "shield", Quantity: 1},
			},
			EquipmentSlots: character.EquipmentSlots{
				character.SlotMainHand: "longsword",
				character.SlotOffHand:  "shield",
			},
			Features: []json.RawMessage{
				s.mustJSON(features.SecondWindData{
					Ref: refs.Features.SecondWind(), ID: "second-wind", Name: "Second Wind",
					CharacterID: s.testCharacterID,
				}),
				s.mustJSON(features.ActionSurgeData{
					Ref: refs.Features.ActionSurge(), ID: "action-surge", Name: "Action Surge",
					CharacterID: s.testCharacterID,
				}),
			},
			Statuses: s.fightingStyleDefense(),
			Resources: map[coreResources.ResourceKey]character.RecoverableResourceData{
				resources.ActionSurge: {Current: 1, Maximum: 1, ResetType: coreResources.ResetShortRest},
				resources.HitDice:     {Current: 2, Maximum: 3, ResetType: coreResources.ResetLongRest},
				resources.SecondWind:  {Current: 1, Maximum: 1, ResetType: coreResources.ResetShortRest},
			},
		},
	}
}

// fightingStyleDefense is what a level-3 defense fighter holds, made the way
// creation makes it.
func (s *HandlerTestSuite) fightingStyleDefense() []tkstatus.Data {
	defense := fightingstyles.Defense
	out, err := character.StatusesAtLevel(&character.StatusesAtLevelInput{
		Class: classes.Fighter, Level: 3, FightingStyle: &defense, Race: races.Human,
		Scores: shared.AbilityScores{
			abilities.STR: 16, abilities.DEX: 12, abilities.CON: 14,
			abilities.INT: 10, abilities.WIS: 10, abilities.CHA: 10,
		},
	})
	s.Require().NoError(err)
	return out.Statuses
}

func (s *HandlerTestSuite) mustJSON(value any) json.RawMessage {
	raw, err := json.Marshal(value)
	s.Require().NoError(err)
	return raw
}

func (s *HandlerTestSuite) project(data *character.Data) *orchcharacter.View {
	out, err := s.viewer.ProjectView(s.ctx, &orchcharacter.ProjectViewInput{Data: data})
	s.Require().NoError(err)
	s.Require().NotNil(out)
	return out.View
}

func (s *HandlerTestSuite) TestEquipItem_ValidationErrors() {
	tests := []struct {
		name string
		req  *characterpb.EquipItemRequest
	}{
		{
			name: "missing character_id",
			req: &characterpb.EquipItemRequest{
				Item:    &encounterv2pb.Ref{Id: "longsword"},
				SlotKey: "main_hand",
			},
		},
		{
			name: "missing item",
			req: &characterpb.EquipItemRequest{
				CharacterId: s.testCharacterID,
				SlotKey:     "main_hand",
			},
		},
		{
			name: "missing slot_key",
			req: &characterpb.EquipItemRequest{
				CharacterId: s.testCharacterID,
				Item:        &encounterv2pb.Ref{Id: "longsword"},
			},
		},
	}

	for _, tc := range tests {
		s.Run(tc.name, func() {
			_, err := s.handler.EquipItem(s.ctx, tc.req)
			s.Require().Error(err)
			s.Assert().Equal(codes.InvalidArgument, status.Code(err))
		})
	}
}

func (s *HandlerTestSuite) TestEquipItem_Success() {
	ctx := auth.WithPlayerID(s.ctx, s.testPlayerID)
	charEntity := s.fighterCharacterEntity()

	// Ownership is fetched once before the write. The orchestrator returns the
	// already-composed post-view, so no post-write reload can fail.
	s.mockService.EXPECT().
		GetCharacterRecord(ctx, &orchcharacter.GetCharacterRecordInput{CharacterID: s.testCharacterID}).
		Return(&orchcharacter.GetCharacterRecordOutput{Character: charEntity}, nil)

	postView := s.project(charEntity.Data)
	s.mockService.EXPECT().
		EquipItem(ctx, &orchcharacter.EquipItemInput{
			CharacterID: s.testCharacterID,
			ItemID:      "longsword",
			Slot:        character.SlotMainHand,
		}).
		Return(&orchcharacter.EquipItemOutput{Character: charEntity, View: postView}, nil)

	resp, err := s.handler.EquipItem(ctx, &characterpb.EquipItemRequest{
		CharacterId: s.testCharacterID,
		Item:        &encounterv2pb.Ref{Module: "dnd5e", Type: "item", Id: "longsword"},
		SlotKey:     "main_hand",
	})
	s.Require().NoError(err)
	s.Require().NotNil(resp.GetCharacter())

	cd := resp.GetCharacter()
	s.assertOwnerIdentity(cd, classes.Fighter, races.Human)
	s.Require().NotNil(cd.GetArmorClassDetail(), "armor_class_detail is the only AC total on this response")
	s.Assert().NotZero(cd.GetArmorClassDetail().GetTotal(), "AC must be the real toolkit-computed total, not zero")
	s.Assert().Contains(cd.GetEquipped(), "main_hand")
	s.Assert().Equal("longsword", cd.GetEquipped()["main_hand"].GetId())
	s.Assert().Len(cd.GetInventory(), 2, "inventory includes equipped items, per the wire contract")
}

func (s *HandlerTestSuite) TestEquipItem_Unauthenticated_Errors() {
	// No auth.WithPlayerID on the context, and no mock expectations at all:
	// the ownership gate must refuse before GetCharacter or EquipItem are
	// ever called.
	_, err := s.handler.EquipItem(s.ctx, &characterpb.EquipItemRequest{
		CharacterId: s.testCharacterID,
		Item:        &encounterv2pb.Ref{Id: "longsword"},
		SlotKey:     "main_hand",
	})
	s.Require().Error(err)
	s.Assert().Equal(codes.Unauthenticated, status.Code(err))
}

// TestEquipItem_ForeignCharacter_NotFound pins rpg-api#814's ruling: a caller
// naming a character it does not control never reaches the write. No
// EquipItem mock expectation is set, so gomock fails the test if the guard
// lets the call through.
func (s *HandlerTestSuite) TestEquipItem_ForeignCharacter_NotFound() {
	ctx := auth.WithPlayerID(s.ctx, s.testPlayerID)
	charEntity := s.fighterCharacterEntity()
	charEntity.Data.PlayerID = "someone-else"

	s.mockService.EXPECT().
		GetCharacterRecord(ctx, &orchcharacter.GetCharacterRecordInput{CharacterID: s.testCharacterID}).
		Return(&orchcharacter.GetCharacterRecordOutput{Character: charEntity}, nil)

	_, err := s.handler.EquipItem(ctx, &characterpb.EquipItemRequest{
		CharacterId: s.testCharacterID,
		Item:        &encounterv2pb.Ref{Id: "longsword"},
		SlotKey:     "main_hand",
	})
	s.Require().Error(err)
	s.Assert().Equal(codes.NotFound, status.Code(err))
}

func (s *HandlerTestSuite) TestEquipItem_OrchestratorError_PropagatesAsNotFound() {
	ctx := auth.WithPlayerID(s.ctx, s.testPlayerID)
	charEntity := s.fighterCharacterEntity()

	s.mockService.EXPECT().
		GetCharacterRecord(ctx, &orchcharacter.GetCharacterRecordInput{CharacterID: s.testCharacterID}).
		Return(&orchcharacter.GetCharacterRecordOutput{Character: charEntity}, nil)

	s.mockService.EXPECT().
		EquipItem(ctx, gomock.Any()).
		Return(nil, apierr.NotFound("item not found in inventory"))

	_, err := s.handler.EquipItem(ctx, &characterpb.EquipItemRequest{
		CharacterId: s.testCharacterID,
		Item:        &encounterv2pb.Ref{Id: "not-owned"},
		SlotKey:     "main_hand",
	})
	s.Require().Error(err)
	s.Assert().Equal(codes.NotFound, status.Code(err))
}

func (s *HandlerTestSuite) TestEquipItem_OrchestratorGenericError_PropagatesAsInternal() {
	ctx := auth.WithPlayerID(s.ctx, s.testPlayerID)
	charEntity := s.fighterCharacterEntity()

	s.mockService.EXPECT().
		GetCharacterRecord(ctx, &orchcharacter.GetCharacterRecordInput{CharacterID: s.testCharacterID}).
		Return(&orchcharacter.GetCharacterRecordOutput{Character: charEntity}, nil)

	s.mockService.EXPECT().
		EquipItem(ctx, gomock.Any()).
		Return(nil, errors.New("boom"))

	_, err := s.handler.EquipItem(ctx, &characterpb.EquipItemRequest{
		CharacterId: s.testCharacterID,
		Item:        &encounterv2pb.Ref{Id: "longsword"},
		SlotKey:     "main_hand",
	})
	s.Require().Error(err)
	s.Assert().Equal(codes.Internal, status.Code(err))
}

func (s *HandlerTestSuite) TestUnequipItem_ValidationErrors() {
	tests := []struct {
		name string
		req  *characterpb.UnequipItemRequest
	}{
		{name: "missing character_id", req: &characterpb.UnequipItemRequest{SlotKey: "main_hand"}},
		{name: "missing slot_key", req: &characterpb.UnequipItemRequest{CharacterId: s.testCharacterID}},
	}

	for _, tc := range tests {
		s.Run(tc.name, func() {
			_, err := s.handler.UnequipItem(s.ctx, tc.req)
			s.Require().Error(err)
			s.Assert().Equal(codes.InvalidArgument, status.Code(err))
		})
	}
}

func (s *HandlerTestSuite) TestUnequipItem_Success() {
	ctx := auth.WithPlayerID(s.ctx, s.testPlayerID)
	preEntity := s.fighterCharacterEntity()
	postEntity := s.fighterCharacterEntity()
	postEntity.Data.EquipmentSlots = character.EquipmentSlots{}

	s.mockService.EXPECT().
		GetCharacterRecord(ctx, &orchcharacter.GetCharacterRecordInput{CharacterID: s.testCharacterID}).
		Return(&orchcharacter.GetCharacterRecordOutput{Character: preEntity}, nil)

	s.mockService.EXPECT().
		UnequipItem(ctx, &orchcharacter.UnequipItemInput{
			CharacterID: s.testCharacterID,
			Slot:        character.SlotMainHand,
		}).
		Return(&orchcharacter.UnequipItemOutput{
			UnequippedItemID: "longsword",
			Character:        postEntity,
			View:             s.project(postEntity.Data),
		}, nil)

	resp, err := s.handler.UnequipItem(ctx, &characterpb.UnequipItemRequest{
		CharacterId: s.testCharacterID,
		SlotKey:     "main_hand",
	})
	s.Require().NoError(err)
	s.assertOwnerIdentity(resp.GetCharacter(), classes.Fighter, races.Human)
	s.Assert().NotContains(resp.GetCharacter().GetEquipped(), "main_hand")
}

func (s *HandlerTestSuite) TestUnequipItem_Unauthenticated_Errors() {
	_, err := s.handler.UnequipItem(s.ctx, &characterpb.UnequipItemRequest{
		CharacterId: s.testCharacterID,
		SlotKey:     "main_hand",
	})
	s.Require().Error(err)
	s.Assert().Equal(codes.Unauthenticated, status.Code(err))
}

// TestUnequipItem_ForeignCharacter_NotFound is UnequipItem's half of
// rpg-api#814's ruling -- see TestEquipItem_ForeignCharacter_NotFound.
func (s *HandlerTestSuite) TestUnequipItem_ForeignCharacter_NotFound() {
	ctx := auth.WithPlayerID(s.ctx, s.testPlayerID)
	charEntity := s.fighterCharacterEntity()
	charEntity.Data.PlayerID = "someone-else"

	s.mockService.EXPECT().
		GetCharacterRecord(ctx, &orchcharacter.GetCharacterRecordInput{CharacterID: s.testCharacterID}).
		Return(&orchcharacter.GetCharacterRecordOutput{Character: charEntity}, nil)

	_, err := s.handler.UnequipItem(ctx, &characterpb.UnequipItemRequest{
		CharacterId: s.testCharacterID,
		SlotKey:     "main_hand",
	})
	s.Require().Error(err)
	s.Assert().Equal(codes.NotFound, status.Code(err))
}

func (s *HandlerTestSuite) TestGetCharacterData_MissingCharacterID_InvalidArgument() {
	ctx := auth.WithPlayerID(s.ctx, s.testPlayerID)
	_, err := s.handler.GetCharacterData(ctx, &characterpb.GetCharacterDataRequest{})
	s.Require().Error(err)
	s.Assert().Equal(codes.InvalidArgument, status.Code(err))
}

func (s *HandlerTestSuite) TestGetCharacterData_Unauthenticated_Errors() {
	// No auth.WithPlayerID on the context, and no mock expectation: the
	// entitlement gate must refuse before the orchestrator is ever called.
	_, err := s.handler.GetCharacterData(s.ctx, &characterpb.GetCharacterDataRequest{
		CharacterId: s.testCharacterID,
	})
	s.Require().Error(err)
	s.Assert().Equal(codes.Unauthenticated, status.Code(err))
}

func (s *HandlerTestSuite) TestGetCharacterData_Success() {
	ctx := auth.WithPlayerID(s.ctx, s.testPlayerID)
	charEntity := s.fighterCharacterEntity()

	s.mockService.EXPECT().
		GetCharacterRecord(ctx, &orchcharacter.GetCharacterRecordInput{CharacterID: s.testCharacterID}).
		Return(&orchcharacter.GetCharacterRecordOutput{Character: charEntity}, nil)

	resp, err := s.handler.GetCharacterData(ctx, &characterpb.GetCharacterDataRequest{
		CharacterId: s.testCharacterID,
	})
	s.Require().NoError(err)

	cd := resp.GetCharacter()
	s.Require().NotNil(cd)
	s.assertOwnerIdentity(cd, classes.Fighter, races.Human)
	s.Require().NotNil(cd.GetArmorClassDetail(), "armor_class_detail is the only AC total on this response")
	s.Assert().NotZero(cd.GetArmorClassDetail().GetTotal(), "AC must be the real toolkit-computed total, not zero")
	s.Assert().Contains(cd.GetEquipped(), "main_hand")
	s.Assert().Equal("longsword", cd.GetEquipped()["main_hand"].GetId())
	s.Assert().Len(cd.GetInventory(), 2, "inventory includes equipped items, per the wire contract")
	s.Assert().Equal(int32(3), cd.GetLevel())
	s.Require().NotNil(cd.GetHitPoints())
	s.Assert().Equal(int32(20), cd.GetHitPoints().GetCurrent())
	s.Assert().Equal(int32(30), cd.GetHitPoints().GetMax())
	s.Assert().Zero(cd.GetHitPoints().GetTemp())
	s.Assert().Equal(int32(30), cd.GetBaseSpeedFeet())

	// Wallet visibility (rpg-toolkit#1533): the owner's persistent purse
	// reaches this owner-private response, gated by the same
	// verifyCallerOwnsCharacter check every field here already runs through.
	s.Require().NotNil(cd.GetWallet())
	s.Assert().Equal(int32(1500), cd.GetWallet().GetCopper(), "15 gp")

	s.Require().Len(cd.GetFeatures(), 2)
	s.Assert().Equal("dnd5e", cd.GetFeatures()[0].GetRef().GetModule())
	s.Assert().Equal("features", cd.GetFeatures()[0].GetRef().GetType())
	s.Assert().Equal("action_surge", cd.GetFeatures()[0].GetRef().GetId())
	s.Require().NotNil(cd.GetFeatures()[0].ResourceKey)
	s.Assert().Equal(string(resources.ActionSurge), cd.GetFeatures()[0].GetResourceKey())

	// The sheet also records its free reactions, so the fighting style is
	// found by ref rather than by position.
	var defense *encounterv2pb.ConditionView
	for _, c := range cd.GetConditions() {
		if c.GetRef().GetId() == "fighting_style_defense" {
			defense = c
		}
	}
	s.Require().NotNil(defense, "the fighting style rides the character data")
	s.Assert().Equal("dnd5e", defense.GetRef().GetModule())
	s.Assert().Equal("statuses", defense.GetRef().GetType())
	s.Assert().Nil(defense.SourceMember)

	s.Require().Len(cd.GetResources(), 3)
	for _, resource := range cd.GetResources() {
		s.Assert().NotEqual("spell_slots", resource.GetKey())
		s.Assert().NotEqual("legacy-resource", resource.GetKey())
	}
}

func (s *HandlerTestSuite) TestBuildCharacterData_MapsQuantityAndAuthoritativeEquipmentSlots() {
	cd, err := BuildCharacterData(&orchcharacter.View{
		Equipment: &character.EquipmentView{
			Items: []character.EquippedItemView{{
				ItemID:   weapons.Handaxe,
				Name:     "Handaxe",
				Kind:     "weapon",
				SlotKeys: []string{string(character.SlotMainHand), string(character.SlotOffHand)},
				StatLine: "1d6 slashing",
				Quantity: 2,
			}},
			Equipped: character.EquipmentSlots{
				character.SlotMainHand: weapons.Handaxe,
				character.SlotOffHand:  weapons.Handaxe,
			},
		},
	})
	s.Require().NoError(err)

	s.Require().Len(cd.GetInventory(), 1)
	s.Equal(int32(2), cd.GetInventory()[0].GetQuantity())
	s.Equal(weapons.Handaxe, cd.GetEquipped()[string(character.SlotMainHand)].GetId())
	s.Equal(weapons.Handaxe, cd.GetEquipped()[string(character.SlotOffHand)].GetId())

	// Item.price (rpg-api-protos#298) is server-computed via
	// equipment.PriceOf, the inventory-side mirror of
	// VendorStockEntry.price -- computed here from the real catalog rather
	// than hardcoded, so this pins the wiring, not a number.
	wantPrice, err := equipment.PriceOf(weapons.Handaxe)
	s.Require().NoError(err)
	s.Equal(int32(wantPrice.Copper), cd.GetInventory()[0].GetPrice().GetCopper())

	// Item.equipment_type (rpg-api-protos#301) mirrors the toolkit's real
	// shared.EquipmentType, distinct from the narrower Kind above -- also
	// computed from the real catalog, not hardcoded.
	wantType := equipment.ResolveEquipmentDetail(weapons.Handaxe).Type
	s.Equal(string(wantType), cd.GetInventory()[0].GetEquipmentType())
}

func (s *HandlerTestSuite) TestBuildCharacterData_FourBuildStatusMapping() {
	source := "party-member-2"
	tests := []struct {
		name       string
		classID    classes.Class
		raceID     races.Race
		status     *character.StatusView
		statuses   []tkstatus.StatusRow
		featureRef string
		resource   string
	}{
		{
			name:    "fighter",
			classID: classes.Fighter,
			raceID:  races.Human,
			status: &character.StatusView{
				Features: []character.FeatureView{{
					Ref: *refs.Features.SecondWind(), Name: "Second Wind",
					ResourceKey: resourceKey(resources.SecondWind),
				}},
				Resources: []character.ResourceView{{Key: resources.SecondWind, Name: "Second Wind", Current: 1, Maximum: 1}},
			},
			statuses:   []tkstatus.StatusRow{{Ref: tkstatus.RefOf("fighting_style_defense"), Title: "Defense"}},
			featureRef: refs.Features.SecondWind().String(),
			resource:   string(resources.SecondWind),
		},
		{
			name:    "barbarian",
			classID: classes.Barbarian,
			raceID:  races.HalfOrc,
			status: &character.StatusView{
				Features:  []character.FeatureView{{Ref: *refs.Features.Rage(), Name: "Rage", ResourceKey: resourceKey(resources.RageCharges)}},
				Resources: []character.ResourceView{{Key: resources.RageCharges, Name: "Rage", Current: 2, Maximum: 3}},
			},
			statuses:   []tkstatus.StatusRow{{Ref: tkstatus.RefOf("raging"), Title: "Raging", Giver: source}},
			featureRef: refs.Features.Rage().String(),
			resource:   string(resources.RageCharges),
		},
		{
			name:    "monk",
			classID: classes.Monk,
			raceID:  races.Human,
			status: &character.StatusView{
				Features:  []character.FeatureView{{Ref: *refs.Features.FlurryOfBlows(), Name: "Flurry of Blows", ResourceKey: resourceKey(resources.Ki)}},
				Resources: []character.ResourceView{{Key: resources.Ki, Name: "Ki", Current: 2, Maximum: 3}},
			},
			statuses:   []tkstatus.StatusRow{{Ref: tkstatus.RefOf("martial_arts"), Title: "Martial Arts"}},
			featureRef: refs.Features.FlurryOfBlows().String(),
			resource:   string(resources.Ki),
		},
		{
			name:    "rogue",
			classID: classes.Rogue,
			raceID:  races.Halfling,
			status: &character.StatusView{
				Resources: []character.ResourceView{{Key: resources.HitDice, Name: "Hit Dice", Current: 2, Maximum: 3}},
			},
			statuses: []tkstatus.StatusRow{{Ref: tkstatus.RefOf("sneak_attack"), Title: "Sneak Attack"}},
			resource: string(resources.HitDice),
		},
	}

	for _, tc := range tests {
		s.Run(tc.name, func() {
			cd, err := BuildCharacterData(&orchcharacter.View{
				Identity: orchcharacter.IdentityView{PlayerID: s.testPlayerID, ClassID: tc.classID, RaceID: tc.raceID},
				Status:   tc.status,
				Statuses: tc.statuses,
			})
			s.Require().NoError(err)
			s.assertOwnerIdentity(cd, tc.classID, tc.raceID)
			if tc.featureRef == "" {
				// A rogue's Sneak Attack is a condition; no feature carries it.
				s.Empty(cd.GetFeatures())
			} else {
				s.Require().Len(cd.GetFeatures(), 1)
				s.Equal(tc.featureRef, protoRefString(cd.GetFeatures()[0].GetRef()))
			}
			s.Require().Len(cd.GetConditions(), 1)
			s.Require().Len(cd.GetResources(), 1)
			s.Equal(tc.resource, cd.GetResources()[0].GetKey())
			if tc.name == "rogue" {
				s.Equal("dnd5e:statuses:sneak_attack", protoRefString(cd.GetConditions()[0].GetRef()))
			}
			if tc.name == "barbarian" {
				s.Require().NotNil(cd.GetConditions()[0].SourceMember)
				s.Equal(source, cd.GetConditions()[0].GetSourceMember())
			} else {
				s.Nil(cd.GetConditions()[0].SourceMember, "no giver, no source member")
			}
		})
	}
}

func (s *HandlerTestSuite) TestStrictProjectionFailuresAreSanitized() {
	const secret = "PRIVATE_CHARACTER_JSON_MARKER"
	ctx := auth.WithPlayerID(s.ctx, s.testPlayerID)

	s.Run("get", func() {
		entity := s.fighterCharacterEntity()
		entity.Data.Features = []json.RawMessage{json.RawMessage(`{"ref":"` + secret)}
		s.mockService.EXPECT().
			GetCharacterRecord(ctx, &orchcharacter.GetCharacterRecordInput{CharacterID: s.testCharacterID}).
			Return(&orchcharacter.GetCharacterRecordOutput{Character: entity}, nil)

		_, err := s.handler.GetCharacterData(ctx, &characterpb.GetCharacterDataRequest{CharacterId: s.testCharacterID})
		s.assertSanitizedCharacterDataError(err, secret)
	})

	s.Run("equip", func() {
		entity := s.fighterCharacterEntity()
		s.mockService.EXPECT().
			GetCharacterRecord(ctx, &orchcharacter.GetCharacterRecordInput{CharacterID: s.testCharacterID}).
			Return(&orchcharacter.GetCharacterRecordOutput{Character: entity}, nil)
		s.mockService.EXPECT().
			EquipItem(ctx, gomock.Any()).
			Return(nil, errors.New("strict projection failed: "+secret))

		_, err := s.handler.EquipItem(ctx, &characterpb.EquipItemRequest{
			CharacterId: s.testCharacterID,
			Item:        &encounterv2pb.Ref{Id: "longsword"},
			SlotKey:     "main_hand",
		})
		s.assertSanitizedCharacterDataError(err, secret)
	})

	s.Run("unequip", func() {
		entity := s.fighterCharacterEntity()
		s.mockService.EXPECT().
			GetCharacterRecord(ctx, &orchcharacter.GetCharacterRecordInput{CharacterID: s.testCharacterID}).
			Return(&orchcharacter.GetCharacterRecordOutput{Character: entity}, nil)
		s.mockService.EXPECT().
			UnequipItem(ctx, gomock.Any()).
			Return(nil, errors.New("strict projection failed: "+secret))

		_, err := s.handler.UnequipItem(ctx, &characterpb.UnequipItemRequest{
			CharacterId: s.testCharacterID,
			SlotKey:     "main_hand",
		})
		s.assertSanitizedCharacterDataError(err, secret)
	})
}

func (s *HandlerTestSuite) assertSanitizedCharacterDataError(err error, secret string) {
	s.Require().Error(err)
	s.Equal(codes.Internal, status.Code(err))
	s.Equal("character data unavailable", status.Convert(err).Message())
	s.NotContains(status.Convert(err).Message(), secret)
}

func (s *HandlerTestSuite) TestGetCharacterData_OwnerMalformedCharacterIsInternal() {
	ctx := auth.WithPlayerID(s.ctx, s.testPlayerID)
	charEntity := s.fighterCharacterEntity()
	charEntity.Data.Inventory = append(charEntity.Data.Inventory,
		character.InventoryItemData{Type: "item", ID: "vorpal-spork", Quantity: 1})

	s.mockService.EXPECT().
		GetCharacterRecord(ctx, &orchcharacter.GetCharacterRecordInput{CharacterID: s.testCharacterID}).
		Return(&orchcharacter.GetCharacterRecordOutput{Character: charEntity}, nil)

	_, err := s.handler.GetCharacterData(ctx, &characterpb.GetCharacterDataRequest{CharacterId: s.testCharacterID})
	s.Require().Error(err)
	s.Equal(codes.Internal, status.Code(err))
}

func (s *HandlerTestSuite) TestGetCharacterData_ForeignMalformedCharacterStillNotFound() {
	ctx := auth.WithPlayerID(s.ctx, s.testPlayerID)
	charEntity := s.fighterCharacterEntity()
	charEntity.Data.PlayerID = "someone-else"
	charEntity.Data.Inventory = append(charEntity.Data.Inventory,
		character.InventoryItemData{Type: "item", ID: "vorpal-spork", Quantity: 1})

	s.mockService.EXPECT().
		GetCharacterRecord(ctx, &orchcharacter.GetCharacterRecordInput{CharacterID: s.testCharacterID}).
		Return(&orchcharacter.GetCharacterRecordOutput{Character: charEntity}, nil)

	_, err := s.handler.GetCharacterData(ctx, &characterpb.GetCharacterDataRequest{CharacterId: s.testCharacterID})
	s.Require().Error(err)
	s.Equal(codes.NotFound, status.Code(err), "ownership must be gated before private projection")
}

// TestGetCharacterData_ForeignCharacter_NotFound pins the deliberate choice
// of NOT_FOUND over PERMISSION_DENIED: this response hands back the
// character's full sheet, so the wrong-owner case must read identically to
// "no such character" on the wire -- a PERMISSION_DENIED would itself leak
// that a character exists at that id.
func (s *HandlerTestSuite) TestGetCharacterData_ForeignCharacter_NotFound() {
	ctx := auth.WithPlayerID(s.ctx, s.testPlayerID)
	charEntity := s.fighterCharacterEntity()
	charEntity.Data.PlayerID = "someone-else"

	s.mockService.EXPECT().
		GetCharacterRecord(ctx, &orchcharacter.GetCharacterRecordInput{CharacterID: s.testCharacterID}).
		Return(&orchcharacter.GetCharacterRecordOutput{Character: charEntity}, nil)

	_, err := s.handler.GetCharacterData(ctx, &characterpb.GetCharacterDataRequest{
		CharacterId: s.testCharacterID,
	})
	s.Require().Error(err)
	s.Assert().Equal(codes.NotFound, status.Code(err))
}

func (s *HandlerTestSuite) TestGetCharacterData_OrchestratorError_PropagatesAsNotFound() {
	ctx := auth.WithPlayerID(s.ctx, s.testPlayerID)
	s.mockService.EXPECT().
		GetCharacterRecord(ctx, gomock.Any()).
		Return(nil, apierr.NotFound("character not found"))

	_, err := s.handler.GetCharacterData(ctx, &characterpb.GetCharacterDataRequest{
		CharacterId: s.testCharacterID,
	})
	s.Require().Error(err)
	s.Assert().Equal(codes.NotFound, status.Code(err))
}

func (s *HandlerTestSuite) TestGetCharacterData_OrchestratorGenericError_PropagatesAsInternal() {
	ctx := auth.WithPlayerID(s.ctx, s.testPlayerID)
	s.mockService.EXPECT().
		GetCharacterRecord(ctx, gomock.Any()).
		Return(nil, errors.New("boom"))

	_, err := s.handler.GetCharacterData(ctx, &characterpb.GetCharacterDataRequest{
		CharacterId: s.testCharacterID,
	})
	s.Require().Error(err)
	s.Assert().Equal(codes.Internal, status.Code(err))
}

// TestVerifyCallerOwnsCharacter_MissingAndForeign_IdenticalNotFoundText pins
// the fix for rpg-api#815's Copilot finding: a missing character and a
// foreign one must be BYTE-IDENTICAL on the wire, never distinguishable by
// message text -- the repository's own not-found wording never reaches the
// caller, only this handler's own canonical "character %q not found".
// Exercised through GetCharacterData since verifyCallerOwnsCharacter is the
// one gate all three RPCs share; EquipItem/UnequipItem go through the exact
// same function.
func (s *HandlerTestSuite) TestVerifyCallerOwnsCharacter_MissingAndForeign_IdenticalNotFoundText() {
	ctx := auth.WithPlayerID(s.ctx, s.testPlayerID)

	missingCtrl := gomock.NewController(s.T())
	missingSvc := charactermock.NewMockService(missingCtrl)
	missingSvc.EXPECT().
		GetCharacterRecord(ctx, &orchcharacter.GetCharacterRecordInput{CharacterID: s.testCharacterID}).
		Return(nil, apierr.NotFound("no character with that id in the repository")) // deliberately DIFFERENT wording
	missingHandler, err := New(&HandlerConfig{CharacterService: missingSvc})
	s.Require().NoError(err)
	_, missingErr := missingHandler.GetCharacterData(ctx, &characterpb.GetCharacterDataRequest{CharacterId: s.testCharacterID})

	foreignCtrl := gomock.NewController(s.T())
	foreignSvc := charactermock.NewMockService(foreignCtrl)
	foreignEntity := s.fighterCharacterEntity()
	foreignEntity.Data.PlayerID = "someone-else"
	foreignSvc.EXPECT().
		GetCharacterRecord(ctx, &orchcharacter.GetCharacterRecordInput{CharacterID: s.testCharacterID}).
		Return(&orchcharacter.GetCharacterRecordOutput{Character: foreignEntity}, nil)
	foreignHandler, err := New(&HandlerConfig{CharacterService: foreignSvc})
	s.Require().NoError(err)
	_, foreignErr := foreignHandler.GetCharacterData(ctx, &characterpb.GetCharacterDataRequest{CharacterId: s.testCharacterID})

	s.Require().Error(missingErr)
	s.Require().Error(foreignErr)
	missingSt, ok := status.FromError(missingErr)
	s.Require().True(ok)
	foreignSt, ok := status.FromError(foreignErr)
	s.Require().True(ok)

	s.Assert().Equal(codes.NotFound, missingSt.Code())
	s.Assert().Equal(codes.NotFound, foreignSt.Code())
	s.Assert().Equal(missingSt.Message(), foreignSt.Message(),
		"a missing character and a foreign one must be indistinguishable by message text")
	s.Assert().NotContains(missingSt.Message(), "repository",
		"the repository's own wording must never reach the caller")
}

func (s *HandlerTestSuite) TestBuildCharacterData_MapsExplicitDeadLifeStateAndProviderProgress() {
	cd, err := BuildCharacterData(&orchcharacter.View{Status: &character.StatusView{
		LifeState: combat.LifeStateDead,
		DeathSaves: &character.DeathSaveProgress{
			Successes: 1, Failures: 3, SuccessesNeeded: 2, FailuresRemaining: 0,
			Dead: true,
		},
	}})
	s.Require().NoError(err)

	s.Require().NotNil(cd)
	s.Equal(sessionpb.LifeState_LIFE_STATE_DEAD, cd.GetLifeState())
	s.Require().NotNil(cd.GetDeathSaves(), "owner projection retains Dead progress from the provider view")
	s.Equal(int32(1), cd.GetDeathSaves().GetSuccesses())
	s.Equal(int32(3), cd.GetDeathSaves().GetFailures())
	s.Equal(int32(2), cd.GetDeathSaves().GetSuccessesNeeded())
	s.Zero(cd.GetDeathSaves().GetFailuresRemaining())
	s.True(cd.GetDeathSaves().GetDead())
}

func (s *HandlerTestSuite) assertOwnerIdentity(
	data *encounterv2pb.CharacterData,
	classID classes.Class,
	raceID races.Race,
) {
	s.Require().NotNil(data)
	s.Equal(s.testPlayerID, data.GetPlayerId())
	s.Equal("dnd5e:class:"+classID, protoRefString(data.GetClassRef()))
	s.Equal("dnd5e:race:"+string(raceID), protoRefString(data.GetRaceRef()))
}

func resourceKey(key coreResources.ResourceKey) *coreResources.ResourceKey {
	return &key
}

func protoRefString(ref *encounterv2pb.Ref) string {
	if ref == nil {
		return ""
	}
	return ref.GetModule() + ":" + ref.GetType() + ":" + ref.GetId()
}
