package character

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	goredis "github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/suite"

	sdk "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/session"

	"github.com/KirkDiggler/rpg-api/internal/apierr"
	sessionorch "github.com/KirkDiggler/rpg-api/internal/orchestrators/session"
	"github.com/KirkDiggler/rpg-api/internal/pkg/idgen"
	characterrepo "github.com/KirkDiggler/rpg-api/internal/repositories/character"
	"github.com/KirkDiggler/rpg-api/internal/repositories/worldstatuses"
)

// mustStatusGames is the production StatusGames over a session's door.
func mustStatusGames(t *testing.T, worlds Worlds) StatusGames {
	t.Helper()
	games, err := NewStatusGames(&StatusGamesConfig{Worlds: worlds})
	if err != nil {
		t.Fatalf("status games: %v", err)
	}
	return games
}

// StatusGamesSuite reads a character's game through the session's door
// (Manager.WorldOf) over Redis (miniredis): the seat names the run, the run
// names its world, and the world's list is the one the run's verbs read. The
// scene is seeded straight into the session's own repositories.
type StatusGamesSuite struct {
	suite.Suite
	ctx      context.Context
	mini     *miniredis.Miniredis
	seats    sdk.SeatRepository
	worlds   worldstatuses.Repository
	sessions sdk.SessionRepository
	games    StatusGames
}

func TestStatusGamesSuite(t *testing.T) {
	suite.Run(t, new(StatusGamesSuite))
}

const (
	statusGamesRun       = "run-1"
	statusGamesWorld     = "world-1"
	statusGamesCharacter = "char-1"
	statusGamesTTL       = 24 * time.Hour
)

func (s *StatusGamesSuite) SetupTest() {
	s.ctx = context.Background()
	s.mini = miniredis.RunT(s.T())
	client := goredis.NewClient(&goredis.Options{Addr: s.mini.Addr()})
	s.T().Cleanup(func() { _ = client.Close() })
	repo, err := characterrepo.NewRedis(&characterrepo.RedisConfig{Client: client})
	s.Require().NoError(err)
	s.worlds, err = worldstatuses.NewRedis(&worldstatuses.RedisConfig{Client: client})
	s.Require().NoError(err)
	sess, err := sessionorch.New(sessionorch.Config{
		Redis: client, Characters: repo, TTL: statusGamesTTL, WorldStatuses: s.worlds,
		PresentationIDs: idgen.NewSequential("presentation"),
	})
	s.Require().NoError(err)
	s.seats = sessionorch.NewSeatRepository(client)
	s.sessions = sessionorch.NewSessionRepository(client, statusGamesTTL)
	s.games = mustStatusGames(s.T(), sess.Manager)
}

// seatInWorld seats the character in a run playing in world, whose list
// holds feasted.
func (s *StatusGamesSuite) seatInWorld(world string) {
	s.Require().NoError(s.sessions.SaveSession(s.ctx, &sdk.SessionData{ID: statusGamesRun, World: world}))
	s.Require().NoError(s.seats.SaveSeat(s.ctx, &sdk.SeatData{Character: statusGamesCharacter, Session: statusGamesRun}))
}

// gatherFeasted puts feasted on world's list, the world-keyed store the
// session is configured with.
func (s *StatusGamesSuite) gatherFeasted(world string) {
	_, err := s.worlds.Import(s.ctx, &worldstatuses.ImportInput{
		WorldID: world, Owner: "test-author",
		Entries: []worldstatuses.Entry{{ID: feastedID, Text: feastedWords, Words: json.RawMessage(feastedWords)}},
	})
	s.Require().NoError(err)
}

func (s *StatusGamesSuite) gameOf() *GameOfOutput {
	out, err := s.games.GameOf(s.ctx, &GameOfInput{CharacterID: statusGamesCharacter})
	s.Require().NoError(err)
	s.Require().NotNil(out)
	s.Require().NotNil(out.Game)
	return out
}

func (s *StatusGamesSuite) TestASeatedCharacterIsReadInItsRunsWorld() {
	s.gatherFeasted(statusGamesWorld)
	s.seatInWorld(statusGamesWorld)

	game := s.gameOf().Game
	s.True(game.Has(feastedID), "the world's status is in the game")
	s.True(game.Has(fightingStyleDefenseID), "and the rulebook's")
}

func (s *StatusGamesSuite) TestAnUnseatedCharacterIsReadInTheRulebooksGame() {
	s.gatherFeasted(statusGamesWorld)

	game := s.gameOf().Game
	s.False(game.Has(feastedID), "no run holds it: no world's list")
	s.True(game.Has(fightingStyleDefenseID))
}

func (s *StatusGamesSuite) TestAClearedSeatIsNoWorld() {
	s.gatherFeasted(statusGamesWorld)
	s.seatInWorld(statusGamesWorld)
	s.Require().NoError(s.seats.SaveSeat(s.ctx, &sdk.SeatData{Character: statusGamesCharacter}))

	s.False(s.gameOf().Game.Has(feastedID))
}

func (s *StatusGamesSuite) TestALapsedRunIsNoWorld() {
	s.gatherFeasted(statusGamesWorld)
	s.seatInWorld(statusGamesWorld)
	s.mini.Del("session:v1alpha1:" + statusGamesRun)

	s.False(s.gameOf().Game.Has(feastedID))
}

func (s *StatusGamesSuite) TestARunWithNoWorldIDPlaysNoList() {
	s.gatherFeasted(statusGamesWorld)
	s.seatInWorld("")

	s.False(s.gameOf().Game.Has(feastedID))
}

// TestAWorldsListOutlivesItsRuns: the list is the world's, kept with no
// expiry, so a character seated in a later run of the same world reads it.
func (s *StatusGamesSuite) TestAWorldsListOutlivesItsRuns() {
	s.gatherFeasted(statusGamesWorld)
	s.seatInWorld(statusGamesWorld)
	s.mini.FastForward(statusGamesTTL + time.Hour)
	s.seatInWorld(statusGamesWorld)

	s.True(s.gameOf().Game.Has(feastedID))
}

func (s *StatusGamesSuite) TestRefusesAMissingCharacter() {
	_, err := s.games.GameOf(s.ctx, &GameOfInput{})
	s.True(apierr.IsInvalidArgument(err), "%v", err)
	_, err = s.games.GameOf(s.ctx, nil)
	s.True(apierr.IsInvalidArgument(err), "%v", err)
}

func (s *StatusGamesSuite) TestNewRefusesAMissingDoor() {
	for name, cfg := range map[string]*StatusGamesConfig{
		"nil":       nil,
		"no worlds": {},
	} {
		s.Run(name, func() {
			_, err := NewStatusGames(cfg)
			s.True(apierr.IsInvalidArgument(err), "%v", err)
		})
	}
}

// TestASessionFailureFailsTheRead: a world the session cannot answer is the
// read failing, never a guess at the rulebook's game.
func (s *StatusGamesSuite) TestASessionFailureFailsTheRead() {
	games := mustStatusGames(s.T(), failingWorlds{err: errors.New("seat store down")})
	out, err := games.GameOf(s.ctx, &GameOfInput{CharacterID: statusGamesCharacter})
	s.Nil(out)
	s.ErrorContains(err, "seat store down")
}

type failingWorlds struct{ err error }

func (f failingWorlds) WorldOf(context.Context, *sdk.WorldOfInput) (*sdk.WorldOfOutput, error) {
	return nil, f.err
}
