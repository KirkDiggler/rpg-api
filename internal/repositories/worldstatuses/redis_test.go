package worldstatuses

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/alicebob/miniredis/v2"
	goredis "github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/suite"

	"github.com/KirkDiggler/rpg-api/internal/apierr"
)

const (
	worldOne = "w1"
	worldTwo = "w2"
	feasted  = "feasted"
	warmedUp = "warmed-up"
)

var (
	feastedWords   = json.RawMessage(`{"title":"Feasted"}`)
	otherWords     = json.RawMessage(`{"title":"Feasted otherwise"}`)
	warmedUpWords  = json.RawMessage(`{"title":"Warmed up"}`)
	worldOneHashOf = worldKeyPrefix + worldOne
)

type RedisSuite struct {
	suite.Suite
	mini *miniredis.Miniredis
	repo Repository
	ctx  context.Context
}

func TestRedisSuite(t *testing.T) { suite.Run(t, new(RedisSuite)) }

func (s *RedisSuite) SetupTest() {
	s.ctx = context.Background()
	s.mini = miniredis.RunT(s.T())
	client := goredis.NewClient(&goredis.Options{Addr: s.mini.Addr()})
	s.T().Cleanup(func() { _ = client.Close() })
	repo, err := NewRedis(&RedisConfig{Client: client})
	s.Require().NoError(err)
	s.repo = repo
}

func (s *RedisSuite) add(world string, statuses map[string]json.RawMessage) *AddMissingOutput {
	out, err := s.repo.AddMissing(s.ctx, &AddMissingInput{WorldID: world, Statuses: statuses})
	s.Require().NoError(err)
	return out
}

func (s *RedisSuite) TestAWorldWithNoListIsEmpty() {
	got, err := s.repo.GetWorldStatuses(s.ctx, worldOne)
	s.Require().NoError(err)
	s.NotNil(got)
	s.Empty(got)
}

func (s *RedisSuite) TestAddsWhatTheListLacksAndReadsItBack() {
	out := s.add(worldOne, map[string]json.RawMessage{feasted: feastedWords, warmedUp: warmedUpWords})
	s.Equal([]string{feasted, warmedUp}, out.Added)

	got, err := s.repo.GetWorldStatuses(s.ctx, worldOne)
	s.Require().NoError(err)
	s.JSONEq(string(feastedWords), string(got[feasted]))
	s.JSONEq(string(warmedUpWords), string(got[warmedUp]))
}

func (s *RedisSuite) TestNeverOverwritesAnEntry() {
	s.add(worldOne, map[string]json.RawMessage{feasted: feastedWords})

	out := s.add(worldOne, map[string]json.RawMessage{feasted: otherWords, warmedUp: warmedUpWords})
	s.Equal([]string{warmedUp}, out.Added, "only the missing id is added")

	got, err := s.repo.GetWorldStatuses(s.ctx, worldOne)
	s.Require().NoError(err)
	s.JSONEq(string(feastedWords), string(got[feasted]), "the entry keeps its first words")
}

func (s *RedisSuite) TestEachWorldKeepsItsOwnList() {
	s.add(worldOne, map[string]json.RawMessage{feasted: feastedWords})

	got, err := s.repo.GetWorldStatuses(s.ctx, worldTwo)
	s.Require().NoError(err)
	s.Empty(got)
}

func (s *RedisSuite) TestTheListHasNoExpiry() {
	s.add(worldOne, map[string]json.RawMessage{feasted: feastedWords})
	s.Zero(s.mini.TTL(worldOneHashOf), "the list is the world's, kept as long as the world")
}

func (s *RedisSuite) TestAnEmptyAddWritesNothing() {
	out := s.add(worldOne, nil)
	s.Empty(out.Added)
	s.False(s.mini.Exists(worldOneHashOf))
}

func (s *RedisSuite) TestRefusesAMissingWorldOrID() {
	_, err := s.repo.GetWorldStatuses(s.ctx, "")
	s.True(apierr.IsInvalidArgument(err), "%v", err)
	_, err = s.repo.AddMissing(s.ctx, &AddMissingInput{Statuses: map[string]json.RawMessage{feasted: feastedWords}})
	s.True(apierr.IsInvalidArgument(err), "%v", err)
	_, err = s.repo.AddMissing(s.ctx, &AddMissingInput{WorldID: worldOne, Statuses: map[string]json.RawMessage{"": feastedWords}})
	s.True(apierr.IsInvalidArgument(err), "%v", err)
	_, err = s.repo.AddMissing(s.ctx, nil)
	s.True(apierr.IsInvalidArgument(err), "%v", err)
}

func (s *RedisSuite) TestNewRefusesAConfigWithoutAClient() {
	_, err := NewRedis(nil)
	s.True(apierr.IsInvalidArgument(err), "%v", err)
	_, err = NewRedis(&RedisConfig{})
	s.True(apierr.IsInvalidArgument(err), "%v", err)
}
