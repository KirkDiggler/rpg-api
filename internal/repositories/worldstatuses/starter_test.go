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
	marched   = "marched-to-the-cells"
	ownStatus = "sung-to"
	badStatus = "luckier-by-far"
)

var (
	// The starter ids the game ships (world-statuses.yaml).
	shippedIDs = []string{"feasted", "held", marched, "prayed", warmedUp}
	// A world's own entry the rules take.
	ownWords = json.RawMessage(`{"name":"Sung to","changes":[{"initiative":1}],"maintenance":[{"ends_on":"run"}],"again":"refused"}`)
	// A world's own entry the rules refuse: no such change word.
	badWords = json.RawMessage(`{"name":"Luckier by far","changes":[{"luckier":1}]}`)
)

type StarterSuite struct {
	suite.Suite
	stored Repository
	list   Repository
	ctx    context.Context
}

func TestStarterSuite(t *testing.T) { suite.Run(t, new(StarterSuite)) }

func (s *StarterSuite) SetupTest() {
	s.ctx = context.Background()
	mini := miniredis.RunT(s.T())
	client := goredis.NewClient(&goredis.Options{Addr: mini.Addr()})
	s.T().Cleanup(func() { _ = client.Close() })
	stored, err := NewRedis(&RedisConfig{Client: client})
	s.Require().NoError(err)
	s.stored = stored
	list, err := NewStarter(&StarterConfig{Store: stored})
	s.Require().NoError(err)
	s.list = list
}

func (s *StarterSuite) ids(list map[string]json.RawMessage) []string {
	return sortedIDs(list)
}

// The list the game ships checks, and holds the castle's five statuses.
func (s *StarterSuite) TestTheShippedListChecks() {
	out, err := LoadStarter(&LoadStarterInput{})
	s.Require().NoError(err)
	s.Equal(shippedIDs, s.ids(out.Statuses))
}

// A shipped entry the rules refuse fails the load, naming the status: the
// server does not start on it.
func (s *StarterSuite) TestABrokenShippedEntryFailsTheLoad() {
	raw := []byte("statuses:\n  " + badStatus + ":\n    name: Luckier by far\n    changes:\n      - luckier: 1\n")
	_, err := LoadStarter(&LoadStarterInput{Raw: raw})
	s.Require().Error(err)
	s.Contains(err.Error(), badStatus)

	_, err = NewStarter(&StarterConfig{Store: s.stored, Raw: raw})
	s.Require().Error(err, "and the wrapper refuses it too")
}

// A world's list is the starter list plus the world's own entries; the
// starter is read live, never copied into the world's store.
func (s *StarterSuite) TestAWorldReadsTheStarterAndItsOwn() {
	got, err := s.list.GetWorldStatuses(s.ctx, worldOne)
	s.Require().NoError(err)
	s.Equal(shippedIDs, s.ids(got), "a brand-new world has the starter list")

	_, err = s.list.AddMissing(s.ctx, &AddMissingInput{WorldID: worldOne, Statuses: map[string]json.RawMessage{ownStatus: ownWords}})
	s.Require().NoError(err)
	got, err = s.list.GetWorldStatuses(s.ctx, worldOne)
	s.Require().NoError(err)
	s.Equal(append([]string{"feasted", "held", marched, "prayed", ownStatus}, warmedUp), s.ids(got))

	own, err := s.stored.GetWorldStatuses(s.ctx, worldOne)
	s.Require().NoError(err)
	s.Equal([]string{ownStatus}, s.ids(own), "only the world's own entry is stored")
	other, err := s.list.GetWorldStatuses(s.ctx, worldTwo)
	s.Require().NoError(err)
	s.Equal(shippedIDs, s.ids(other), "another world has only the starter list")
}

// A world may not write its own entry under a starter id: refused in plain
// words, and nothing is written.
func (s *StarterSuite) TestAWorldCannotWriteAStarterID() {
	_, err := s.list.AddMissing(s.ctx, &AddMissingInput{WorldID: worldOne, Statuses: map[string]json.RawMessage{
		marched: json.RawMessage(`{"name":"Marched elsewhere"}`), ownStatus: ownWords,
	}})
	s.Require().ErrorIs(err, ErrStarterOwnsID)
	s.True(apierr.IsInvalidArgument(err))
	s.Contains(err.Error(), marched)
	own, err := s.stored.GetWorldStatuses(s.ctx, worldOne)
	s.Require().NoError(err)
	s.Empty(own, "nothing was written")
}

// Each new entry is checked with status.CheckWorld when it is written: an
// entry the rules refuse is refused, naming it, and nothing is written.
func (s *StarterSuite) TestAWorldEntryIsCheckedWhenWritten() {
	_, err := s.list.AddMissing(s.ctx, &AddMissingInput{WorldID: worldOne, Statuses: map[string]json.RawMessage{
		badStatus: badWords, ownStatus: ownWords,
	}})
	s.Require().ErrorIs(err, ErrEntryRefused)
	s.True(apierr.IsInvalidArgument(err))
	s.Contains(err.Error(), badStatus)
	own, err := s.stored.GetWorldStatuses(s.ctx, worldOne)
	s.Require().NoError(err)
	s.Empty(own, "nothing was written")
}

// A stored entry under a starter id (written before the starter owned it)
// is not read: the starter's words are, so a fix to the shipped list
// reaches every world.
func (s *StarterSuite) TestTheStarterWinsOverAStoredEntryOfItsID() {
	_, err := s.stored.AddMissing(s.ctx, &AddMissingInput{WorldID: worldOne, Statuses: map[string]json.RawMessage{
		marched: json.RawMessage(`{"name":"Marched elsewhere"}`),
	}})
	s.Require().NoError(err)
	got, err := s.list.GetWorldStatuses(s.ctx, worldOne)
	s.Require().NoError(err)
	starter, err := LoadStarter(&LoadStarterInput{})
	s.Require().NoError(err)
	s.JSONEq(string(starter.Statuses[marched]), string(got[marched]))
}

func (s *StarterSuite) TestRefusesAMissingStoreOrWorld() {
	_, err := NewStarter(nil)
	s.Error(err)
	_, err = NewStarter(&StarterConfig{})
	s.Error(err)
	_, err = s.list.AddMissing(s.ctx, &AddMissingInput{Statuses: map[string]json.RawMessage{ownStatus: ownWords}})
	s.Error(err)
	_, err = s.list.AddMissing(s.ctx, nil)
	s.Error(err)
}
