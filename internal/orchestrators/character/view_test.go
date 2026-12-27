package character

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	grpcstatus "google.golang.org/grpc/status"

	"github.com/KirkDiggler/rpg-api/internal/apierr"
	"github.com/KirkDiggler/rpg-api/internal/testsupport/levelfixture"
	coreResources "github.com/KirkDiggler/rpg-toolkit/core/resources"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/abilities"
	tkcharacter "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/character"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/classes"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/currency"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/features"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/fightingstyles"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/races"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/refs"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/resources"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/shared"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/status"
)

func TestProjectView_StrictLevel3Fighter(t *testing.T) {
	data := level3FighterData(t, "fighter-3")

	out, err := rulebookViews().ProjectView(context.Background(), &ProjectViewInput{Data: data})
	require.NoError(t, err)
	require.NotNil(t, out)
	require.NotNil(t, out.View)
	require.NotNil(t, out.View.Equipment)
	require.NotNil(t, out.View.Status)

	view := out.View
	require.Equal(t, "player-1", view.Identity.PlayerID)
	require.Equal(t, classes.Fighter, view.Identity.ClassID)
	require.Equal(t, races.Human, view.Identity.RaceID)
	require.Equal(t, 3, view.Status.Level)
	require.Equal(t, 24, view.Status.HitPoints.Current)
	require.Equal(t, 30, view.Status.HitPoints.Maximum)
	require.Equal(t, 30, view.Status.BaseSpeedFeet)
	require.Len(t, view.Status.Features, 2)
	require.Equal(t, refs.Features.ActionSurge().String(), view.Status.Features[0].Ref.String())
	require.Equal(t, refs.Features.SecondWind().String(), view.Status.Features[1].Ref.String())
	statusRefs := statusRowRefs(view.Statuses)
	require.Contains(t, statusRefs, status.RefOf(fightingStyleDefenseID).String())
	require.NotContains(t, statusRefs, status.RefOf(shillelaghID).String(), "nothing the fighter never held is projected")
	require.Equal(t,
		[]coreResources.ResourceKey{resources.ActionSurge, resources.HitDice, resources.SecondWind},
		statusResourceKeys(view.Status.Resources),
	)
	require.Len(t, view.Equipment.Items, 3)
	require.Equal(t, "longsword", view.Equipment.Items[0].ItemID)
	require.Equal(t, currency.FromGold(15), view.Wallet)

	// Both projections are detached values. Mutating persistence after the
	// projection cannot rewrite a response already handed to a caller.
	data.Level = 99
	data.Inventory[0].ID = "greatsword"
	require.Equal(t, 3, view.Status.Level)
	require.Equal(t, "longsword", view.Equipment.Items[0].ItemID)
}

// TestProjectView_AMonksEquipmentCarriesTheWisdomInclusiveAC pins the character
// view's AC to the toolkit's resolution door: Unarmored Defense reads WIS
// through the cast only resolution installs, so a host-attached sheet's
// EquipmentView refuses for this monk (gamectx.ErrNotInCast) and, before that
// refusal existed, answered 13 (rpg-toolkit#1276, #1965).
func TestProjectView_AMonksEquipmentCarriesTheWisdomInclusiveAC(t *testing.T) {
	data := level3FighterData(t, "monk-3")
	data.ClassID = classes.Monk
	data.Levels = levelfixture.Synthetic(classes.Monk, 3)
	data.AbilityScores = shared.AbilityScores{
		abilities.STR: 10,
		abilities.DEX: 16,
		abilities.CON: 12,
		abilities.INT: 10,
		abilities.WIS: 14,
		abilities.CHA: 8,
	}
	data.Inventory = []tkcharacter.InventoryItemData{{Type: "weapon", ID: "quarterstaff", Quantity: 1}}
	data.EquipmentSlots = tkcharacter.EquipmentSlots{tkcharacter.SlotMainHand: "quarterstaff"}
	data.Features = nil
	delete(data.Resources, resources.SecondWind) // a monk has no fighter pool
	delete(data.Resources, resources.ActionSurge)
	data.Statuses = statusesAtLevel(t, &tkcharacter.StatusesAtLevelInput{
		Class: classes.Monk, Level: 3, Scores: data.AbilityScores, Race: races.Human,
	})
	require.Contains(t, statusRowIDs(t, data.Statuses), unarmoredDefenseID, "precondition: a monk holds Unarmored Defense")

	out, err := rulebookViews().ProjectView(context.Background(), &ProjectViewInput{Data: data})
	require.NoError(t, err)
	require.NotNil(t, out.View.Equipment)
	require.Equal(t, 15, out.View.Equipment.ACTotal, "10 base + 3 DEX + 2 WIS")
}

// TestProjectView_RefusesAHeldStatusThatDoesNotLoad is the rpg-api#1078 gate
// on statuses: an inspiration held with no die (the hole its giving must fill)
// does not load in the game, and the projection refuses rather than fold
// around it. The cause names the status. rpg-api loads nothing itself: the
// refusal is the toolkit's.
func TestProjectView_RefusesAHeldStatusThatDoesNotLoad(t *testing.T) {
	data := level3FighterData(t, "fighter-inspired")
	data.Statuses = append(data.Statuses, status.Data{ID: inspiredID})

	out, err := rulebookViews().ProjectView(context.Background(), &ProjectViewInput{Data: data})
	require.Error(t, err)
	require.Nil(t, out)
	require.Equal(t, codes.Internal, grpcstatus.Code(apierr.ToGRPCError(err)))
	require.Contains(t, err.Error(), inspiredID, "the refusal names the status that would not load")
}

// TestProjectView_ReadsAWorldStatusInTheCharactersGame: a status a site's line
// gave (the castle's feasted: +2 maximum hit points) is read in the game of
// the character's world, so the sheet's maximum and its row are the world's
// status's. The same sheet read in the rulebook's game alone holds it inert,
// as gone: the toolkit's answer, passed through, never an error.
func TestProjectView_ReadsAWorldStatusInTheCharactersGame(t *testing.T) {
	data := level3FighterData(t, "fighter-feasted")
	data.Statuses = append(data.Statuses, status.Data{ID: feastedID})

	world, err := status.RulebookGame().WithWorld(map[string]json.RawMessage{feastedID: json.RawMessage(feastedWords)})
	require.NoError(t, err)
	out, err := viewsIn(world).ProjectView(context.Background(), &ProjectViewInput{Data: data})
	require.NoError(t, err)
	feasted := statusRowOf(t, out.View.Statuses, feastedID)
	require.Equal(t, "Feasted", feasted.Title)
	require.Empty(t, feasted.Inert, "the world's status plays in its world")
	require.Equal(t, 32, out.View.Status.HitPoints.Maximum, "30 on the sheet + 2 feasted")

	out, err = rulebookViews().ProjectView(context.Background(), &ProjectViewInput{Data: data})
	require.NoError(t, err)
	require.Equal(t, status.InertGone, statusRowOf(t, out.View.Statuses, feastedID).Inert)
	require.Equal(t, 30, out.View.Status.HitPoints.Maximum, "an inert status adds nothing")
}

// TestProjectView_AsksTheCharactersGame: the game is the one the character is in,
// asked by its id; a failure to find it is the read failing, never a guess.
func TestProjectView_AsksTheCharactersGame(t *testing.T) {
	data := level3FighterData(t, "fighter-asked")
	games := &recordingStatusGames{game: status.RulebookGame()}
	o := &Orchestrator{projectLoaded: projectLoadedCharacter, foldAC: projectArmorClass, statusGames: games}

	_, err := o.ProjectView(context.Background(), &ProjectViewInput{Data: data})
	require.NoError(t, err)
	require.Equal(t, []string{"fighter-asked"}, games.asked, "the game asked for is the character's")

	games.err = errors.New("seat store down")
	_, err = o.ProjectView(context.Background(), &ProjectViewInput{Data: data})
	require.ErrorContains(t, err, "seat store down")
}

func TestCharacterDataUnavailableRetainsDetailedCause(t *testing.T) {
	const secret = "PRIVATE_CHARACTER_JSON_MARKER"
	wrapped := characterDataUnavailable(errors.New("malformed feature: " + secret))

	require.Equal(t, CharacterDataUnavailableMessage, wrapped.Message)
	require.Error(t, wrapped.Cause)
	require.Contains(t, wrapped.Cause.Error(), secret)
}

func TestProjectView_RejectsMissingOwnerIdentity(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*tkcharacter.Data)
	}{
		{name: "player id", mutate: func(data *tkcharacter.Data) { data.PlayerID = "" }},
		{name: "class id", mutate: func(data *tkcharacter.Data) { data.ClassID = "" }},
		{name: "race id", mutate: func(data *tkcharacter.Data) { data.RaceID = "" }},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			data := level3FighterData(t, "fighter-missing-identity")
			tc.mutate(data)

			out, err := rulebookViews().ProjectView(context.Background(), &ProjectViewInput{Data: data})
			require.Error(t, err)
			require.Nil(t, out)
		})
	}
}

// TestProjectView_RefusesASheetStillHoldingConditions: a sheet saved before
// statuses holds `conditions`, which the strict loader refuses
// (character.ErrHoldsCondition, naming the first ref). The projection refuses
// it rather than show the sheet without them.
func TestProjectView_RefusesASheetStillHoldingConditions(t *testing.T) {
	var data tkcharacter.Data
	raw, err := json.Marshal(level3FighterData(t, "fighter-old"))
	require.NoError(t, err)
	var fields map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(raw, &fields))
	fields["conditions"] = json.RawMessage(`[{"ref":{"module":"dnd5e","type":"conditions","id":"raging"}}]`)
	raw, err = json.Marshal(fields)
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(raw, &data))

	out, err := rulebookViews().ProjectView(context.Background(), &ProjectViewInput{Data: &data})
	require.Error(t, err)
	require.Nil(t, out)
	require.ErrorIs(t, err, tkcharacter.ErrHoldsCondition)
}

func TestProjectView_RejectsEveryUnprojectablePersistedShape(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*testing.T, *tkcharacter.Data)
	}{
		{
			name: "a status held twice that is never kept twice",
			mutate: func(_ *testing.T, data *tkcharacter.Data) {
				data.Statuses = append(data.Statuses, status.Data{ID: fightingStyleDefenseID})
			},
		},
		{
			name: "malformed feature",
			mutate: func(_ *testing.T, data *tkcharacter.Data) {
				data.Features = []json.RawMessage{json.RawMessage(`{"ref":`)}
			},
		},
		{
			name: "unknown inventory item",
			mutate: func(_ *testing.T, data *tkcharacter.Data) {
				data.Inventory = append(data.Inventory, tkcharacter.InventoryItemData{Type: "item", ID: "vorpal-spork", Quantity: 1})
			},
		},
		{
			name: "malformed resource",
			mutate: func(_ *testing.T, data *tkcharacter.Data) {
				data.Resources[resources.HitDice] = tkcharacter.RecoverableResourceData{Current: 4, Maximum: 3}
			},
		},
		{
			name: "a held status missing its hole",
			mutate: func(_ *testing.T, data *tkcharacter.Data) {
				data.Statuses = append(data.Statuses, status.Data{ID: inspiredID})
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			data := level3FighterData(t, "fighter-bad")
			tc.mutate(t, data)

			out, err := rulebookViews().ProjectView(context.Background(), &ProjectViewInput{Data: data})
			require.Error(t, err)
			require.Nil(t, out)
		})
	}
}

func level3FighterData(t *testing.T, id string) *tkcharacter.Data {
	t.Helper()
	defense := fightingstyles.Defense

	return &tkcharacter.Data{
		ID:               id,
		PlayerID:         "player-1",
		Name:             "Arthur",
		Level:            3,
		Levels:           levelfixture.Synthetic(classes.Fighter, 3),
		ProficiencyBonus: 2,
		RaceID:           races.Human,
		ClassID:          classes.Fighter,
		AbilityScores: shared.AbilityScores{
			abilities.STR: 16,
			abilities.DEX: 12,
			abilities.CON: 14,
			abilities.INT: 10,
			abilities.WIS: 10,
			abilities.CHA: 10,
		},
		HitPoints:    24,
		MaxHitPoints: 30,
		Wallet:       currency.FromGold(15),
		Inventory: []tkcharacter.InventoryItemData{
			{Type: "weapon", ID: "longsword", Quantity: 1},
			{Type: "armor", ID: "shield", Quantity: 1},
			{Type: "weapon", ID: "greatsword", Quantity: 1},
		},
		EquipmentSlots: tkcharacter.EquipmentSlots{
			tkcharacter.SlotMainHand: "longsword",
			tkcharacter.SlotOffHand:  "shield",
		},
		Features: []json.RawMessage{
			mustJSON(t, features.SecondWindData{
				Ref: refs.Features.SecondWind(), ID: "second-wind", Name: "Second Wind",
				CharacterID: id,
			}),
			mustJSON(t, features.ActionSurgeData{
				Ref: refs.Features.ActionSurge(), ID: "action-surge", Name: "Action Surge",
				CharacterID: id,
			}),
		},
		Statuses: statusesAtLevel(t, &tkcharacter.StatusesAtLevelInput{
			Class: classes.Fighter, Level: 3, FightingStyle: &defense, Race: races.Human,
			Scores: shared.AbilityScores{
				abilities.STR: 16, abilities.DEX: 12, abilities.CON: 14,
				abilities.INT: 10, abilities.WIS: 10, abilities.CHA: 10,
			},
		}),
		Resources: map[coreResources.ResourceKey]tkcharacter.RecoverableResourceData{
			resources.ActionSurge: {
				Current: 1, Maximum: 1, ResetType: coreResources.ResetShortRest,
			},
			resources.HitDice: {
				Current: 2, Maximum: 3, ResetType: coreResources.ResetLongRest,
			},
			resources.SecondWind: {
				Current: 1, Maximum: 1, ResetType: coreResources.ResetShortRest,
			},
		},
	}
}

func mustJSON(t *testing.T, value any) json.RawMessage {
	t.Helper()
	raw, err := json.Marshal(value)
	require.NoError(t, err)
	return raw
}

func statusResourceKeys(views []tkcharacter.ResourceView) []coreResources.ResourceKey {
	keys := make([]coreResources.ResourceKey, 0, len(views))
	for _, view := range views {
		keys = append(keys, view.Key)
	}
	return keys
}

// The status ids the fixtures name: the rulebook's (a status id is its ref's
// id, "dnd5e:statuses:<id>") and the castle's feasted.
const (
	fightingStyleDefenseID = "fighting_style_defense"
	shillelaghID           = "shillelagh"
	unarmoredDefenseID     = "unarmored_defense"
	inspiredID             = "inspired"
	martialArtsID          = "martial_arts"
	feastedID              = "feasted"
	// feastedWords is the castle's feasted (content/the-mad-king.yaml) in the
	// author's words, as a world's list holds it.
	feastedWords = `{"name":"Feasted","changes":[{"max_hit_points":2}],"when_given":[{"heal":2}],` +
		`"maintenance":[{"ends_on":"run"}],"again":"refused"}`
)

// fixedStatusGames answers every character with one game.
type fixedStatusGames struct{ game *status.Game }

func (f fixedStatusGames) GameOf(_ context.Context, _ *GameOfInput) (*GameOfOutput, error) {
	return &GameOfOutput{Game: f.game}, nil
}

// recordingStatusGames answers one game, or err, and records who was asked.
type recordingStatusGames struct {
	game  *status.Game
	err   error
	asked []string
}

func (r *recordingStatusGames) GameOf(_ context.Context, in *GameOfInput) (*GameOfOutput, error) {
	r.asked = append(r.asked, in.CharacterID)
	if r.err != nil {
		return nil, r.err
	}
	return &GameOfOutput{Game: r.game}, nil
}

// viewsIn is an orchestrator that reads every sheet in game.
func viewsIn(game *status.Game) *Orchestrator {
	return &Orchestrator{projectLoaded: projectLoadedCharacter, foldAC: projectArmorClass, statusGames: fixedStatusGames{game: game}}
}

// rulebookViews reads every sheet in the rulebook's game, as a character no
// run holds is read.
func rulebookViews() *Orchestrator { return viewsIn(status.RulebookGame()) }

// statusesAtLevel is what such a character holds, made the way creation makes
// it (character.StatusesAtLevel).
func statusesAtLevel(t *testing.T, in *tkcharacter.StatusesAtLevelInput) []status.Data {
	t.Helper()
	out, err := tkcharacter.StatusesAtLevel(in)
	require.NoError(t, err)
	return out.Statuses
}

func statusRowIDs(t *testing.T, held []status.Data) []string {
	t.Helper()
	ids := make([]string, 0, len(held))
	for _, d := range held {
		ids = append(ids, d.ID)
	}
	return ids
}

func statusRowRefs(rows []status.StatusRow) []string {
	refs := make([]string, 0, len(rows))
	for _, row := range rows {
		refs = append(refs, row.Ref.String())
	}
	return refs
}

func statusRowOf(t *testing.T, rows []status.StatusRow, id string) status.StatusRow {
	t.Helper()
	for _, row := range rows {
		if row.Ref != nil && row.Ref.ID == id {
			return row
		}
	}
	require.Failf(t, "no row", "no status row %q in %v", id, statusRowRefs(rows))
	return status.StatusRow{}
}

// giveStatus is a rulebook status given with with, as it is saved.
func giveStatus(t *testing.T, id string, with map[string]any) status.Data {
	t.Helper()
	given, err := status.RulebookGame().Give(&status.GiveInput{ID: id, With: with})
	require.NoError(t, err)
	data, err := status.ToData(given.Status)
	require.NoError(t, err)
	return data
}
