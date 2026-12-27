package character

import (
	"context"
	"fmt"

	sdk "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/session"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/status"

	"github.com/KirkDiggler/rpg-api/internal/apierr"
)

// StatusGames finds the game of statuses a character's sheet is read in out
// of a session verb: the character list, the sheet, equip and unequip, and the
// in-run character panel.
//
// THE TOOLKIT'S, NOT THIS SERVICE'S. A sheet's statuses are loaded from a
// game (resolution.ProjectCharacterInput.Game is required, and a world's
// status reads only in a game that has its world's list). The game is the
// rulebook's statuses with the character's world's list beside them
// (status.RulebookGame().WithWorld), which is exactly what the session builds
// for every verb. This service asks no rule of it: it asks the session for the
// character's world's list (sdk.Manager.WorldOf), hands it to the toolkit, and
// passes the game through.
type StatusGames interface {
	GameOf(ctx context.Context, input *GameOfInput) (*GameOfOutput, error)
}

// GameOfInput names the character whose game is asked for.
type GameOfInput struct {
	CharacterID string
}

// GameOfOutput is the game the character's sheet is read in. Never nil when
// the error is nil.
type GameOfOutput struct {
	Game *status.Game
}

// Worlds is the session's door to the world a character's sheet is read in:
// the seat names the run, the run names its world, and the world's list is
// asked from the list the session is configured with (sdk.Manager.WorldOf).
// *sdk.Manager is the production Worlds.
type Worlds interface {
	WorldOf(ctx context.Context, in *sdk.WorldOfInput) (*sdk.WorldOfOutput, error)
}

var _ Worlds = (*sdk.Manager)(nil)

// StatusGamesConfig is the session door a character's world is found through.
type StatusGamesConfig struct {
	// Worlds answers the world's list a character's sheet is read over.
	Worlds Worlds
}

// NewStatusGames returns the StatusGames over the session's door. Worlds is
// required.
func NewStatusGames(cfg *StatusGamesConfig) (StatusGames, error) {
	if cfg == nil {
		return nil, apierr.InvalidArgument("status games config is required")
	}
	if cfg.Worlds == nil {
		return nil, apierr.InvalidArgument("status games: worlds is required")
	}
	return &worldStatusGames{worlds: cfg.Worlds}, nil
}

// worldStatusGames is StatusGames over the session's WorldOf door.
type worldStatusGames struct {
	worlds Worlds
}

// GameOf is the rulebook's statuses with the list of the character's world,
// as the session answers it. A character no run holds gets an empty list from
// the session, and its game is the rulebook's alone: the toolkit then loads a
// world's status it holds inert, as gone. The one call composed here,
// status.RulebookGame().WithWorld, is the toolkit's; *status.Game does not
// cross the session's boundary.
func (g *worldStatusGames) GameOf(ctx context.Context, input *GameOfInput) (*GameOfOutput, error) {
	if input == nil {
		return nil, apierr.InvalidArgument("input is required")
	}
	if input.CharacterID == "" {
		return nil, apierr.InvalidArgument("character ID is required")
	}

	world, err := g.worlds.WorldOf(ctx, &sdk.WorldOfInput{Character: input.CharacterID})
	if err != nil {
		return nil, fmt.Errorf("world of character %s: %w", input.CharacterID, err)
	}
	if world == nil {
		return nil, fmt.Errorf("world of character %s: the session answered nothing", input.CharacterID)
	}
	game, err := status.RulebookGame().WithWorld(world.Statuses)
	if err != nil {
		return nil, fmt.Errorf("status game of character %s: %w", input.CharacterID, err)
	}
	return &GameOfOutput{Game: game}, nil
}
