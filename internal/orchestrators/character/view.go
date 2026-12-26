package character

import (
	"context"
	"errors"
	"fmt"
	"maps"

	"github.com/KirkDiggler/rpg-api/internal/apierr"
	tkcharacter "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/character"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/classes"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/combat"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/currency"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/races"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/resolution"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/status"
)

const (
	// CharacterDataUnavailableMessage is the API-safe wording for a strict
	// private character projection failure. The detailed cause stays wrapped
	// internally and is never used as transport text.
	CharacterDataUnavailableMessage = "character data unavailable"

	errViewPlayerIDMissing = "project character identity: player ID is required"
	errViewClassIDMissing  = "project character identity: class ID is required"
	errViewRaceIDMissing   = "project character identity: race ID is required"
	errViewFoldMissing     = "project character equipment: toolkit returned no armour class or equipment view"
	errViewGameMissing     = "status game is required"
)

// IdentityView is the detached owner and typed class/race identity needed by
// the existing CharacterData contract.
type IdentityView struct {
	PlayerID string
	ClassID  classes.Class
	RaceID   races.Race
}

// View is the detached, owner-private character projection returned across the
// orchestrator boundary. It deliberately exposes no live Character and no
// persistence JSON.
type View struct {
	Identity  IdentityView
	Equipment *tkcharacter.EquipmentView
	Status    *tkcharacter.StatusView

	// Wallet is the character's persistent coin purse (rpg-toolkit#1533),
	// carried straight off Data.Wallet rather than through StatusView -- the
	// toolkit's own StatusView does not project it (same shape as
	// npcs.StockEntryView not carrying a vendor price), so this is the raw
	// persisted field, not a toolkit computation.
	Wallet currency.Money

	// Statuses is one row per status the sheet holds, read in the game the
	// character is in (status.View over the game's LoadHeld): the toolkit's
	// rows, passed through. A world's status the game cannot play is a row
	// marked inert by the toolkit, never left out here.
	Statuses []status.StatusRow
}

// ProjectViewInput contains persisted character data to project strictly.
type ProjectViewInput struct {
	Data *tkcharacter.Data
}

// ProjectViewOutput contains the detached projection.
type ProjectViewOutput struct {
	View *View
}

// ProjectLoadedCharacterInput contains an already strictly loaded character.
// Equip and unequip use this after mutating their in-memory sheet so the
// complete post-state is projected before persistence.
type ProjectLoadedCharacterInput struct {
	Character *tkcharacter.Character
	// Game is the game of statuses the sheet is read in (StatusGames).
	// REQUIRED: the toolkit loads a sheet's statuses from it.
	Game *status.Game
}

// ProjectLoadedCharacterOutput contains the detached projection and the folded
// armour class it was computed with.
type ProjectLoadedCharacterOutput struct {
	View *View

	// ArmorClass is the toolkit's folded armour class for the projected sheet —
	// the number every response carries; nothing persists it. View.Equipment's AC total is a second
	// fold of the same sheet under the same installed context (EquipmentView
	// folds again); the two agree because the AC chain is deterministic, not
	// because one value feeds both.
	ArmorClass *combat.ACBreakdown
}

type projectArmorClassInput struct {
	Data *tkcharacter.Data
	// Game is the game of statuses the sheet is read in (StatusGames).
	// REQUIRED.
	Game *status.Game
}

type projectArmorClassOutput struct {
	ArmorClass *combat.ACBreakdown
	// Statuses is the sheet's held status rows, read in the same game.
	Statuses []status.StatusRow
}

// projectArmorClass is every stored sheet's armour class on its way into a
// response, folded through the resolution door -- the same door equip and
// unequip fold through. rpg-api stores no armour class, so this is the only
// answer there is. The door attaches the sheet strictly, so an unreadable
// sheet is refused, and a refusal is an error: no fallback number exists to
// send instead (rpg-project#538 R7, R11).
//
// It asks the door alone, not projectLoadedCharacter: the status half of that
// view is a separate toolkit question with its own refusals, and a response
// carrying only the legacy CombatStats must not fail on a question it never
// asked.
func projectArmorClass(
	ctx context.Context,
	input *projectArmorClassInput,
) (*projectArmorClassOutput, error) {
	if input == nil {
		return nil, apierr.InvalidArgument("input is required")
	}
	if input.Data == nil {
		return nil, apierr.InvalidArgument("character data is required")
	}
	if input.Game == nil {
		return nil, apierr.InvalidArgument(errViewGameMissing)
	}

	projected, err := resolution.ProjectCharacter(ctx, &resolution.ProjectCharacterInput{
		Character: input.Data,
		Game:      input.Game,
	})
	if err != nil {
		return nil, fmt.Errorf("project armour class: %w", err)
	}
	if projected == nil || projected.ArmorClass == nil {
		return nil, errors.New(errViewFoldMissing)
	}
	rows, err := heldStatusRows(&heldStatusRowsInput{Data: input.Data, Game: input.Game})
	if err != nil {
		return nil, err
	}

	return &projectArmorClassOutput{ArmorClass: projected.ArmorClass, Statuses: rows.Statuses}, nil
}

type heldStatusRowsInput struct {
	Data *tkcharacter.Data
	Game *status.Game
}

type heldStatusRowsOutput struct {
	Statuses []status.StatusRow
}

// heldStatusRows is the sheet's held statuses as the toolkit shows them, read
// in the character's game: the game loads what the sheet holds
// (status.Game.LoadHeld) and the toolkit makes the rows (status.View).
//
// INTERIM: (*character.Character).HeldStatusView reads over the rulebook
// alone and fails on a world's status (warmed-up, feasted), so this calls the
// two public toolkit steps it would call in the character's game. Once the
// toolkit's HeldStatusView reads over the game the host set
// (Character.ReadStatusesIn), this becomes that one call.
func heldStatusRows(input *heldStatusRowsInput) (*heldStatusRowsOutput, error) {
	if input == nil || input.Data == nil {
		return nil, apierr.InvalidArgument("character data is required")
	}
	if input.Game == nil {
		return nil, apierr.InvalidArgument(errViewGameMissing)
	}
	held, err := input.Game.LoadHeld(input.Data.Statuses)
	if err != nil {
		return nil, fmt.Errorf("load held statuses of character %s: %w", input.Data.ID, err)
	}
	return &heldStatusRowsOutput{Statuses: status.View(held)}, nil
}

type loadCharacterInput struct {
	Data *tkcharacter.Data
	// Game is the game of statuses the sheet is read in (StatusGames).
	// REQUIRED: the loaded sheet reads its statuses' limits in it.
	Game *status.Game
}

type loadCharacterOutput struct {
	Character *tkcharacter.Character
	Data      *tkcharacter.Data
}

type projectArmorClassFunc func(
	context.Context,
	*projectArmorClassInput,
) (*projectArmorClassOutput, error)

type projectLoadedCharacterFunc func(
	context.Context,
	*ProjectLoadedCharacterInput,
) (*ProjectLoadedCharacterOutput, error)

// ProjectView is the one persisted-data projection path. Strict Load refuses
// malformed status, feature, item, and resource data instead of silently
// dropping it; the folded halves of the view come from the toolkit's
// resolution door, never from a sheet this package attached itself. The sheet
// is read in the game of the world its character is in (StatusGames).
func (o *Orchestrator) ProjectView(ctx context.Context, input *ProjectViewInput) (*ProjectViewOutput, error) {
	if input == nil {
		return nil, apierr.InvalidArgument("input is required")
	}
	if input.Data == nil {
		return nil, apierr.InvalidArgument("character data is required")
	}

	game, err := o.statusGames.GameOf(ctx, &GameOfInput{CharacterID: input.Data.ID})
	if err != nil {
		return nil, characterDataUnavailable(err)
	}
	loaded, err := loadCharacter(ctx, &loadCharacterInput{Data: input.Data, Game: game.Game})
	if err != nil {
		return nil, characterDataUnavailable(err)
	}
	projected, err := o.projectLoaded(ctx, &ProjectLoadedCharacterInput{Character: loaded.Character, Game: game.Game})
	if err != nil {
		return nil, characterDataUnavailable(err)
	}

	return &ProjectViewOutput{View: projected.View}, nil
}

func characterDataUnavailable(cause error) *apierr.Error {
	return apierr.WrapWithCode(cause, apierr.CodeInternal, CharacterDataUnavailableMessage)
}

// loadCharacter strictly loads persisted data into an inert sheet: no bus, no
// subscriptions. The sheet is what the equip verbs mutate and what StatusView
// reads; anything folded (armour class, the equipment view) is asked of
// resolution.ProjectCharacter, which installs the game context a fold needs.
// Attaching here instead would be a host building rules truth on its own bus,
// and Unarmored Defense refuses that fold outright (gamectx.ErrNotInCast).
func loadCharacter(
	ctx context.Context,
	input *loadCharacterInput,
) (*loadCharacterOutput, error) {
	if input == nil {
		return nil, apierr.InvalidArgument("input is required")
	}
	if input.Game == nil {
		return nil, apierr.InvalidArgument(errViewGameMissing)
	}

	// The toolkit retains Data.EquipmentSlots on the loaded sheet and its
	// Equip/Unequip verbs mutate that map in place. Load from a working struct
	// copy with an isolated slots map so a failed projection or repository
	// patch cannot mutate a cached/pointer-returning repository entity. Every
	// other field stays a direct struct copy: opaque JSON, slices, and unrelated
	// maps are preserved without a serialization round trip or reinterpretation
	// because this mutation path does not write them.
	workingData := input.Data
	if input.Data != nil {
		workingCopy := *input.Data
		workingCopy.EquipmentSlots = maps.Clone(input.Data.EquipmentSlots)
		workingData = &workingCopy
	}

	char, err := tkcharacter.Load(ctx, workingData)
	if err != nil {
		return nil, fmt.Errorf("strictly load character: %w", err)
	}
	// The sheet reads its statuses' limits (maximum hit points, what it
	// cannot do) in the character's game, where a world's status plays;
	// with none it would read over the rulebook alone and refuse one.
	char.ReadStatusesIn(input.Game)

	return &loadCharacterOutput{Character: char, Data: workingData}, nil
}

// projectLoadedCharacter composes both detached views from one loaded sheet:
// the equipment view and armour class from the sheet's record through
// resolution.ProjectCharacter, the status view from the sheet itself. Every
// half is fallible and completes before any caller may persist or return a
// partial projection.
func projectLoadedCharacter(
	ctx context.Context,
	input *ProjectLoadedCharacterInput,
) (*ProjectLoadedCharacterOutput, error) {
	if input == nil {
		return nil, apierr.InvalidArgument("input is required")
	}
	if input.Character == nil {
		return nil, apierr.InvalidArgument("character is required")
	}
	if input.Game == nil {
		return nil, apierr.InvalidArgument(errViewGameMissing)
	}

	data, err := input.Character.ToData()
	if err != nil {
		return nil, fmt.Errorf("serialize character: %w", err)
	}
	if data.PlayerID == "" {
		return nil, errors.New(errViewPlayerIDMissing)
	}
	if data.ClassID == "" {
		return nil, errors.New(errViewClassIDMissing)
	}
	if data.RaceID == "" {
		return nil, errors.New(errViewRaceIDMissing)
	}

	// The equipment view carries a FOLDED armour class rather than the scalar on
	// the sheet, and a fold needs the game context only resolution installs: a
	// monk's Unarmored Defense reads WIS through the cast. A refusal surfaces;
	// the alternative is a projection reporting 10+DEX as though it were the
	// whole answer, which is the bug this path exists to close
	// (rpg-toolkit#1276, #1965).
	projected, err := resolution.ProjectCharacter(ctx, &resolution.ProjectCharacterInput{Character: data, Game: input.Game})
	if err != nil {
		return nil, fmt.Errorf("project character equipment: %w", err)
	}
	rows, err := heldStatusRows(&heldStatusRowsInput{Data: data, Game: input.Game})
	if err != nil {
		return nil, err
	}
	if projected.ArmorClass == nil || projected.Equipment == nil {
		return nil, errors.New(errViewFoldMissing)
	}

	status, err := input.Character.StatusView(&tkcharacter.StatusViewInput{})
	if err != nil {
		return nil, fmt.Errorf("project character status: %w", err)
	}
	if status == nil || status.View == nil {
		return nil, fmt.Errorf("project character status: toolkit returned no view")
	}

	return &ProjectLoadedCharacterOutput{View: &View{
		Identity: IdentityView{
			PlayerID: data.PlayerID,
			ClassID:  data.ClassID,
			RaceID:   data.RaceID,
		},
		Equipment: projected.Equipment,
		Status:    status.View,
		Wallet:    data.Wallet,
		Statuses:  rows.Statuses,
	}, ArmorClass: projected.ArmorClass}, nil
}
