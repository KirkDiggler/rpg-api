package character

import (
	"context"
	"encoding/json"
	"errors"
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
// for every verb. This service asks no rule of it: it fetches the world's list
// by the world id the session saved, hands it to the toolkit, and passes the
// game through.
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

// StatusGamesConfig is the stores a character's world is found through: the
// same seat, session and world-list repositories the session Manager is given,
// so a sheet read outside a verb reads the list the run's verbs read.
type StatusGamesConfig struct {
	// Seats says which run holds the character.
	Seats sdk.SeatRepository
	// Sessions is the run's record, whose World is the id of the world the run
	// plays in (sdk.SessionData.World, saved by Launch).
	Sessions sdk.SessionRepository
	// WorldStatuses is the world's list of statuses, by world id.
	WorldStatuses sdk.WorldStatusRepository
}

// NewStatusGames returns the StatusGames over the session's stores. Every
// store is required.
func NewStatusGames(cfg *StatusGamesConfig) (StatusGames, error) {
	if cfg == nil {
		return nil, apierr.InvalidArgument("status games config is required")
	}
	if cfg.Seats == nil {
		return nil, apierr.InvalidArgument("status games: seat repository is required")
	}
	if cfg.Sessions == nil {
		return nil, apierr.InvalidArgument("status games: session repository is required")
	}
	if cfg.WorldStatuses == nil {
		return nil, apierr.InvalidArgument("status games: world statuses repository is required")
	}
	return &seatedStatusGames{seats: cfg.Seats, sessions: cfg.Sessions, worlds: cfg.WorldStatuses}, nil
}

// seatedStatusGames is StatusGames found through the character's seat.
type seatedStatusGames struct {
	seats    sdk.SeatRepository
	sessions sdk.SessionRepository
	worlds   sdk.WorldStatusRepository
}

// GameOf is the rulebook's statuses with the list of the world the character
// is seated in. A character no run holds (never seated, its seat cleared, or
// its run lapsed) is in no world, and its game is the rulebook's alone: the
// toolkit then loads a world's status it holds inert, as gone.
func (g *seatedStatusGames) GameOf(ctx context.Context, input *GameOfInput) (*GameOfOutput, error) {
	if input == nil {
		return nil, apierr.InvalidArgument("input is required")
	}
	if input.CharacterID == "" {
		return nil, apierr.InvalidArgument("character ID is required")
	}

	list, err := g.worldList(ctx, input.CharacterID)
	if err != nil {
		return nil, err
	}
	game, err := status.RulebookGame().WithWorld(list)
	if err != nil {
		return nil, fmt.Errorf("status game of character %s: %w", input.CharacterID, err)
	}
	return &GameOfOutput{Game: game}, nil
}

// noWorld is the list of no world: empty, never nil, so a caller never holds
// a nil it must read as "no list".
func noWorld() map[string]json.RawMessage {
	return map[string]json.RawMessage{}
}

// worldList is the list of the world the character's run plays in, or empty
// when no run holds it or the run names no world. A missing seat or session
// is a storage fact (sdk.ErrNotFound), not a failure.
func (g *seatedStatusGames) worldList(ctx context.Context, characterID string) (map[string]json.RawMessage, error) {
	seat, err := g.seats.GetSeat(ctx, characterID)
	if errors.Is(err, sdk.ErrNotFound) {
		return noWorld(), nil // unseated: no world, an empty list
	}
	if err != nil {
		return nil, fmt.Errorf("seat of character %s: %w", characterID, err)
	}
	if seat == nil || seat.Session == "" {
		return noWorld(), nil // seat cleared: no world, an empty list
	}

	run, err := g.sessions.GetSession(ctx, seat.Session)
	if errors.Is(err, sdk.ErrNotFound) {
		return noWorld(), nil // run lapsed: no world, an empty list
	}
	if err != nil {
		return nil, fmt.Errorf("run %s of character %s: %w", seat.Session, characterID, err)
	}
	if run == nil || run.World == "" {
		return noWorld(), nil // a run with no world id plays no world's list
	}

	list, err := g.worlds.GetWorldStatuses(ctx, run.World)
	if err != nil {
		return nil, fmt.Errorf("statuses of world %s for character %s: %w", run.World, characterID, err)
	}
	return list, nil
}
