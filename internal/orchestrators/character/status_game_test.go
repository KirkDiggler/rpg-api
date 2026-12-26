package character

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	goredis "github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/suite"

	"github.com/KirkDiggler/rpg-api/internal/apierr"
	sessionorch "github.com/KirkDiggler/rpg-api/internal/orchestrators/session"
	"github.com/KirkDiggler/rpg-api/internal/pkg/idgen"
	characterrepo "github.com/KirkDiggler/rpg-api/internal/repositories/character"
	sdk "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/session"
)

// mustStatusGames is the production StatusGames over a session
// orchestrator's stores.
func mustStatusGames(t *testing.T, stores sessionorch.Stores) StatusGames {
	t.Helper()
	games, err := NewStatusGames(&StatusGamesConfig{
		Seats: stores.Seats, Sessions: stores.Sessions, WorldStatuses: stores.WorldStatuses,
	})
	if err != nil {
		t.Fatalf("status games: %v", err)
	}
	return games
}

// StatusGamesSuite reads a character's game through the session's own stores
// (Redis, via miniredis): the seat names the run, the run names its world, and
// the world's list is the one the run's verbs read.
type StatusGamesSuite struct {
	suite.Suite
	ctx    context.Context
	mini   *miniredis.Miniredis
	stores sessionorch.Stores
	games  StatusGames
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
	sess, err := sessionorch.New(sessionorch.Config{
		Redis: client, Characters: repo, TTL: statusGamesTTL,
		PresentationIDs: idgen.NewSequential("presentation"),
	})
	s.Require().NoError(err)
	s.stores = sess.Stores
	s.games = mustStatusGames(s.T(), s.stores)
}

// seatInWorld seats the character in a run playing in world, whose list
// holds feasted.
func (s *StatusGamesSuite) seatInWorld(world string) {
	s.Require().NoError(s.stores.Sessions.SaveSession(s.ctx, &sdk.SessionData{ID: statusGamesRun, World: world}))
	s.Require().NoError(s.stores.Seats.SaveSeat(s.ctx, &sdk.SeatData{Character: statusGamesCharacter, Session: statusGamesRun}))
}

// gatherFeasted puts feasted on world's interim list the way Launch does: a
// SessionData under the list's own key in the session store.
func (s *StatusGamesSuite) gatherFeasted(world string) {
	s.Require().NoError(s.stores.Sessions.SaveSession(s.ctx, &sdk.SessionData{
		ID: "world-statuses/" + world, Statuses: map[string]json.RawMessage{feastedID: json.RawMessage(feastedWords)},
	}))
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
	s.Require().NoError(s.stores.Seats.SaveSeat(s.ctx, &sdk.SeatData{Character: statusGamesCharacter}))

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

// TestReadingTheListSlidesItsExpiry: the interim list is read with a sliding
// expiry (world_statuses.go), so a character read in a long run keeps the
// list alive as the run's verbs do.
func (s *StatusGamesSuite) TestReadingTheListSlidesItsExpiry() {
	s.gatherFeasted(statusGamesWorld)
	s.seatInWorld(statusGamesWorld)
	key := "session:v1alpha1:world-statuses/" + statusGamesWorld
	s.mini.FastForward(statusGamesTTL - time.Hour)
	s.Require().Equal(time.Hour, s.mini.TTL(key))

	s.True(s.gameOf().Game.Has(feastedID))
	s.Equal(statusGamesTTL, s.mini.TTL(key), "the read set the expiry afresh")
}

func (s *StatusGamesSuite) TestRefusesAMissingCharacter() {
	_, err := s.games.GameOf(s.ctx, &GameOfInput{})
	s.True(apierr.IsInvalidArgument(err), "%v", err)
	_, err = s.games.GameOf(s.ctx, nil)
	s.True(apierr.IsInvalidArgument(err), "%v", err)
}

func (s *StatusGamesSuite) TestNewRefusesAMissingStore() {
	for name, cfg := range map[string]*StatusGamesConfig{
		"nil":            nil,
		"no seats":       {Sessions: s.stores.Sessions, WorldStatuses: s.stores.WorldStatuses},
		"no sessions":    {Seats: s.stores.Seats, WorldStatuses: s.stores.WorldStatuses},
		"no world lists": {Seats: s.stores.Seats, Sessions: s.stores.Sessions},
	} {
		s.Run(name, func() {
			_, err := NewStatusGames(cfg)
			s.True(apierr.IsInvalidArgument(err), "%v", err)
		})
	}
}
