package character

import (
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/KirkDiggler/rpg-toolkit/core"
	toolkitchar "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/character"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/classes"
	dnd5ecombat "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/combat"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/magicitems"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/shared"

	dnd5ev1alpha1 "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/v1alpha1"
	"github.com/KirkDiggler/rpg-api/internal/entities"
	"github.com/KirkDiggler/rpg-api/internal/orchestrators/character"
)

const authoredCloakID = "lieutenants-cloak"

// sheetWithTwoShapes is a sheet whose ONE inventory list holds a rulebook row
// and an authored row (rpg-project#1448): the row of the old shape and the
// row the old wire shape cannot say.
func sheetWithTwoShapes(t require.TestingT) *toolkitchar.Data {
	authored, err := magicitems.New(authoredCloakID, magicitems.Description{
		Ref:  core.Ref{Module: "site", Type: "items", ID: authoredCloakID},
		Name: "Lieutenant's cloak",
	}, magicitems.Stamp{Site: "site", Item: authoredCloakID, Version: "1"})
	require.NoError(t, err)
	return &toolkitchar.Data{
		ID: "char-two-shapes", Name: "Shen", Level: 1, ClassID: classes.Fighter,
		Inventory: []toolkitchar.InventoryItemData{
			{Type: shared.EquipmentTypeWeapon, ID: "longsword", Quantity: 1},
			{Authored: &authored},
		},
	}
}

// requireHonestInventory fails on an item the wire would lie about: one with
// no id, or no count.
func (s *ConvertersTestSuite) requireHonestInventory(items []*dnd5ev1alpha1.InventoryItem) {
	s.T().Helper()
	s.Require().Len(items, 2, "both rows are said")
	for _, item := range items {
		s.NotEmpty(item.GetItemId(), "no item is sent with an empty id")
		s.Positive(item.GetQuantity(), "no item is sent with a count of zero")
	}
	s.Equal("longsword", items[0].GetItemId())
	s.Equal(int32(1), items[0].GetQuantity())
	s.Empty(items[0].GetCustomName(), "a rulebook row carries no custom name")
	s.Equal(authoredCloakID, items[1].GetItemId())
	s.Equal(int32(1), items[1].GetQuantity(), "an authored thing is one thing")
	s.Equal("Lieutenant's cloak", items[1].GetCustomName(), "and the message carries its name")
}

// TestConvertCharacterDataToProto_AnAuthoredRowIsOneNamedThing: the character
// message says an authored row with its own id, a count of one and its name.
func (s *ConvertersTestSuite) TestConvertCharacterDataToProto_AnAuthoredRowIsOneNamedThing() {
	got, err := ConvertCharacterDataToProto(&CharacterProtoInput{
		Data:       sheetWithTwoShapes(s.T()),
		ArmorClass: &dnd5ecombat.ACBreakdown{Total: 13},
	})
	s.Require().NoError(err)
	s.requireHonestInventory(got.GetInventory())
}

// TestGetCharacterInventory_AnAuthoredRowIsOneNamedThing: the inventory read
// says it the same way.
func (s *HandlerTestSuite) TestGetCharacterInventory_AnAuthoredRowIsOneNamedThing() {
	s.mockService.EXPECT().
		GetCharacterRecord(gomock.Any(), &character.GetCharacterRecordInput{CharacterID: "char-two-shapes"}).
		Return(&character.GetCharacterRecordOutput{Character: &entities.Character{Data: sheetWithTwoShapes(s.T())}}, nil)

	got, err := s.handler.GetCharacterInventory(s.ctx, &dnd5ev1alpha1.GetCharacterInventoryRequest{CharacterId: "char-two-shapes"})
	s.Require().NoError(err)
	items := got.GetInventory()
	s.Require().Len(items, 2, "both rows are said")
	for _, item := range items {
		s.NotEmpty(item.GetItemId(), "no item is sent with an empty id")
		s.Positive(item.GetQuantity(), "no item is sent with a count of zero")
	}
	s.Equal("longsword", items[0].GetItemId())
	s.Equal(authoredCloakID, items[1].GetItemId())
	s.Equal(int32(1), items[1].GetQuantity())
	s.Equal("Lieutenant's cloak", items[1].GetCustomName())
}
