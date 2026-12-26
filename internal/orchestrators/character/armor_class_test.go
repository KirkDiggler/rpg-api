package character

import (
	"fmt"

	"github.com/KirkDiggler/rpg-api/internal/apierr"
	"github.com/KirkDiggler/rpg-api/internal/entities"
	characterrepo "github.com/KirkDiggler/rpg-api/internal/repositories/character"
	"github.com/KirkDiggler/rpg-api/internal/testsupport/levelfixture"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/abilities"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/character"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/classes"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/resolution"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/shared"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/status"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/weapons"
)

// The armour class every read response carries is the resolution door's fold
// of the stored sheet, asked at that read (rpg-project#538 slice 5). These
// tests ride EquipItemTestSuite's fixtures: a monk whose fold is 15 only when
// WIS is read through the cast, and a fighter.

// unarmouredBarbarian carries Unarmored Defense (barbarian) with DEX 14 and
// CON 16, so its folded AC is 15 = 10 + DEX 2 + CON 3.
func (s *EquipItemTestSuite) unarmouredBarbarian(id string) *entities.Character {
	entity := s.fighterWithLongswordAndShield()
	entity.Data.ID = id
	entity.Data.Name = "Test Barbarian"
	entity.Data.ClassID = "barbarian"
	entity.Data.AbilityScores = shared.AbilityScores{
		abilities.STR: 16,
		abilities.DEX: 14,
		abilities.CON: 16,
		abilities.INT: 8,
		abilities.WIS: 10,
		abilities.CHA: 10,
	}
	entity.Data.Statuses = []status.Data{giveStatus(s.T(), unarmoredDefenseID, map[string]any{"mod": "con_mod", "with_shield": "yes"})}
	return entity
}

// unprojectable is a sheet the door refuses: an inspiration held with no die
// does not load in the game (resolution.ProjectCharacter is strict).
func (s *EquipItemTestSuite) unprojectable(id string) *entities.Character {
	entity := s.fighterWithLongswordAndShield()
	entity.Data.ID = id
	entity.Data.Statuses = []status.Data{{ID: inspiredID}}
	return entity
}

func (s *EquipItemTestSuite) TestGetCharacter_AMonkReturnsTheWisdomInclusiveAC() {
	entity := s.unarmouredMonk()
	s.mockCharacterRepo.EXPECT().
		Get(s.ctx, characterrepo.GetInput{ID: s.testCharacterID}).
		Return(&characterrepo.GetOutput{Character: entity, Version: testCharacterRepositoryVersion}, nil)

	out, err := s.orchestrator.GetCharacter(s.ctx, &GetCharacterInput{CharacterID: s.testCharacterID})
	s.Require().NoError(err)
	s.Require().NotNil(out.ArmorClass)
	s.Equal(15, out.ArmorClass.Total, "10 base + 3 DEX + 2 WIS")
}

func (s *EquipItemTestSuite) TestGetCharacter_ASheetTheDoorRefusesFailsTheRead() {
	s.mockCharacterRepo.EXPECT().
		Get(s.ctx, characterrepo.GetInput{ID: "char-broken"}).
		Return(&characterrepo.GetOutput{Character: s.unprojectable("char-broken"), Version: testCharacterRepositoryVersion}, nil)

	out, err := s.orchestrator.GetCharacter(s.ctx, &GetCharacterInput{CharacterID: "char-broken"})
	s.Require().Error(err)
	s.Nil(out)
	s.True(apierr.IsInternal(err), "%v", err)
	s.Contains(err.Error(), inspiredID)
}

func (s *EquipItemTestSuite) TestListCharacters_ReturnsEachCharactersFoldedAC() {
	monk := s.unarmouredMonk()
	barbarian := s.unarmouredBarbarian("char-barbarian")
	fighter := s.fighterWithLongswordAndShield()
	fighter.Data.ID = "char-fighter-shield"
	fighter.Data.EquipmentSlots = character.EquipmentSlots{character.SlotOffHand: "shield"}
	s.mockCharacterRepo.EXPECT().
		ListByPlayerID(s.ctx, characterrepo.ListByPlayerIDInput{PlayerID: "player-1"}).
		Return(&characterrepo.ListByPlayerIDOutput{Characters: []*entities.Character{monk, barbarian, fighter}}, nil)

	out, err := s.orchestrator.ListCharacters(s.ctx, &ListCharactersInput{PlayerID: "player-1"})
	s.Require().NoError(err)
	s.Require().Contains(out.ArmorClasses, s.testCharacterID)
	s.Equal(15, out.ArmorClasses[s.testCharacterID].Total, "monk: 10 + DEX 3 + WIS 2")
	s.Require().Contains(out.ArmorClasses, "char-barbarian")
	s.Equal(15, out.ArmorClasses["char-barbarian"].Total, "barbarian: 10 + DEX 2 + CON 3")
	s.Require().Contains(out.ArmorClasses, "char-fighter-shield")
	s.Equal(13, out.ArmorClasses["char-fighter-shield"].Total, "fighter: 10 + DEX 1 + shield 2")
}

// TestListCharacters_OneUnprojectableSheetFailsTheWholeList pins R11: the
// list does not drop the row, default it, or return the others.
func (s *EquipItemTestSuite) TestListCharacters_OneUnprojectableSheetFailsTheWholeList() {
	s.mockCharacterRepo.EXPECT().
		ListBySessionID(s.ctx, characterrepo.ListBySessionIDInput{SessionID: "session-1"}).
		Return(&characterrepo.ListBySessionIDOutput{Characters: []*entities.Character{
			s.unarmouredMonk(),
			s.unprojectable("char-broken"),
		}}, nil)

	out, err := s.orchestrator.ListCharacters(s.ctx, &ListCharactersInput{SessionID: "session-1"})
	s.Require().Error(err)
	s.Nil(out)
	var coded *apierr.Error
	s.Require().ErrorAs(err, &coded)
	s.Equal(apierr.CodeInternal, coded.Code)
	s.Contains(coded.Message, `"char-broken"`, "the refusal names the character")
}

// TestProjectArmorClass_IsTheDoorsFold: the helper every read response goes
// through answers exactly what the resolution door answers, for both
// Unarmored Defense shapes.
func (s *EquipItemTestSuite) TestProjectArmorClass_IsTheDoorsFold() {
	for _, entity := range []*entities.Character{s.unarmouredMonk(), s.unarmouredBarbarian("char-barbarian")} {
		game := status.RulebookGame()
		got, err := projectArmorClass(s.ctx, &projectArmorClassInput{Data: entity.Data, Game: game})
		s.Require().NoError(err)
		want, err := resolution.ProjectCharacter(s.ctx, &resolution.ProjectCharacterInput{Character: entity.Data, Game: game})
		s.Require().NoError(err)
		s.Equal(want.ArmorClass.Total, got.ArmorClass.Total, fmt.Sprintf("%s: one door, one answer", entity.Data.ClassID))
	}
}

// clubMonk is a monk whose Shillelagh club sits in slot beside Martial Arts:
// the club is a monk weapon, so two uses compete for that hand's swing.
// The pairing is constructed: no multiclassing or feat grants a monk
// Shillelagh today, so it exists only to reach that conflict.
func (s *EquipItemTestSuite) clubMonk(slot character.InventorySlot, withShillelagh bool) *entities.Character {
	entity := s.unarmouredMonk()
	data := entity.Data
	data.Inventory = []character.InventoryItemData{{Type: "weapon", ID: weapons.Club, Quantity: 1}}
	data.EquipmentSlots = character.EquipmentSlots{slot: weapons.Club}

	data.Levels = levelfixture.Synthetic(classes.Monk, 1)
	data.Statuses = append(data.Statuses, giveStatus(s.T(), martialArtsID, nil))

	if withShillelagh {
		data.Statuses = append(data.Statuses, giveStatus(s.T(), shillelaghID, map[string]any{
			"slot": string(slot), "item": weapons.Club, "ability": string(abilities.WIS),
		}))
	}

	return entity
}

// TestGetCharacter_CompetingUsesOfAHandStillRead: Martial Arts and
// Shillelagh both offer a use of the club in one hand. Before statuses the
// read compiled both hands and refused the sheet (rpg-toolkit#1965). On
// statuses the conflict is the attack's, not the sheet's: the toolkit refuses
// only a swing with that hand (status.ErrUseConflict, a ShortfallUnavailable
// row), so the sheet reads in either hand and nothing here decides otherwise.
func (s *EquipItemTestSuite) TestGetCharacter_CompetingUsesOfAHandStillRead() {
	for _, slot := range []character.InventorySlot{character.SlotMainHand, character.SlotOffHand} {
		for _, withShillelagh := range []bool{false, true} {
			s.Run(fmt.Sprintf("%s, shillelagh %v", slot, withShillelagh), func() {
				s.mockCharacterRepo.EXPECT().
					Get(s.ctx, characterrepo.GetInput{ID: s.testCharacterID}).
					Return(&characterrepo.GetOutput{Character: s.clubMonk(slot, withShillelagh), Version: testCharacterRepositoryVersion}, nil)

				out, err := s.orchestrator.GetCharacter(s.ctx, &GetCharacterInput{CharacterID: s.testCharacterID})
				s.Require().NoError(err)
				s.NotNil(out.ArmorClass)
				if withShillelagh {
					s.Contains(statusRowRefs(out.Statuses), status.RefOf(shillelaghID).String())
				}
			})
		}
	}
}
