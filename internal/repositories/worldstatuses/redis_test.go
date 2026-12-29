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

const (
	alice = "alice"
	bob   = "bob"
)

func (s *RedisSuite) imp(world string, statuses map[string]json.RawMessage) *ImportOutput {
	out, err := s.repo.Import(s.ctx, &ImportInput{WorldID: world, Owner: alice, Entries: entries(statuses)})
	s.Require().NoError(err)
	return out
}

// entries are statuses as import entries, each Text its JSON (JSON is YAML).
func entries(statuses map[string]json.RawMessage) []Entry {
	out := make([]Entry, 0, len(statuses))
	for _, id := range sortedKeys(statuses) {
		out = append(out, Entry{ID: id, Text: string(statuses[id]), Words: statuses[id]})
	}
	return out
}

func (s *RedisSuite) TestAWorldWithNoListIsEmpty() {
	got, err := s.repo.GetWorldStatuses(s.ctx, worldOne)
	s.Require().NoError(err)
	s.NotNil(got)
	s.Empty(got)
	listed, err := s.repo.List(s.ctx, &ListInput{WorldID: worldOne})
	s.Require().NoError(err)
	s.Empty(listed.Entries)
}

func (s *RedisSuite) TestImportsWhatTheListLacksAndReadsItBack() {
	out := s.imp(worldOne, map[string]json.RawMessage{feasted: feastedWords, warmedUp: warmedUpWords})
	s.Equal([]string{feasted, warmedUp}, out.Added)

	got, err := s.repo.GetWorldStatuses(s.ctx, worldOne)
	s.Require().NoError(err)
	s.JSONEq(string(feastedWords), string(got[feasted]))
	s.JSONEq(string(warmedUpWords), string(got[warmedUp]))
	listed, err := s.repo.List(s.ctx, &ListInput{WorldID: worldOne})
	s.Require().NoError(err)
	s.Require().Len(listed.Entries, 2)
	s.Equal(Entry{ID: feasted, Owner: alice, Text: string(feastedWords), Words: listed.Entries[0].Words}, listed.Entries[0],
		"sorted, owned by the importer, the text kept verbatim")
}

// The same words, however spaced, are unchanged; other words refuse the
// whole import, naming the id, and nothing is written.
func (s *RedisSuite) TestImportNeverOverwritesAnEntry() {
	s.imp(worldOne, map[string]json.RawMessage{feasted: feastedWords})

	out := s.imp(worldOne, map[string]json.RawMessage{feasted: json.RawMessage(`{ "title" : "Feasted" }`)})
	s.Equal([]string{feasted}, out.Unchanged)
	s.Empty(out.Added)

	_, err := s.repo.Import(s.ctx, &ImportInput{WorldID: worldOne, Owner: alice,
		Entries: entries(map[string]json.RawMessage{feasted: otherWords, warmedUp: warmedUpWords})})
	s.Require().ErrorIs(err, ErrWrittenOtherwise)
	s.Contains(err.Error(), feasted)
	got, err := s.repo.GetWorldStatuses(s.ctx, worldOne)
	s.Require().NoError(err)
	s.JSONEq(string(feastedWords), string(got[feasted]), "the entry keeps its words")
	s.NotContains(got, warmedUp, "and nothing else was written")
}

func (s *RedisSuite) TestPutReplacesOnlyTheOwnersOwn() {
	s.Require().NoError(s.put(worldOne, Entry{ID: feasted, Owner: alice, Words: feastedWords}))
	s.Require().NoError(s.put(worldOne, Entry{ID: feasted, Owner: alice, Words: otherWords}))
	got, err := s.repo.GetWorldStatuses(s.ctx, worldOne)
	s.Require().NoError(err)
	s.JSONEq(string(otherWords), string(got[feasted]))

	err = s.put(worldOne, Entry{ID: feasted, Owner: bob, Words: feastedWords})
	s.Require().ErrorIs(err, ErrOwnedByOther)
	got, err = s.repo.GetWorldStatuses(s.ctx, worldOne)
	s.Require().NoError(err)
	s.JSONEq(string(otherWords), string(got[feasted]), "bob wrote nothing")
}

// Retire moves the owner's entry off the list, keeps it aside, and a later
// put or import puts it back.
func (s *RedisSuite) TestRetireIsASoftDelete() {
	s.imp(worldOne, map[string]json.RawMessage{feasted: feastedWords})

	_, err := s.repo.Retire(s.ctx, &RetireInput{WorldID: worldOne, ID: feasted, Owner: bob})
	s.Require().ErrorIs(err, ErrOwnedByOther)
	_, err = s.repo.Retire(s.ctx, &RetireInput{WorldID: worldOne, ID: warmedUp, Owner: alice})
	s.Require().ErrorIs(err, ErrNotFound)

	_, err = s.repo.Retire(s.ctx, &RetireInput{WorldID: worldOne, ID: feasted, Owner: alice})
	s.Require().NoError(err)
	got, err := s.repo.GetWorldStatuses(s.ctx, worldOne)
	s.Require().NoError(err)
	s.Empty(got, "off the list the session reads")
	s.True(s.mini.Exists(retiredKeyPrefix+worldOne), "kept aside")

	out := s.imp(worldOne, map[string]json.RawMessage{feasted: feastedWords})
	s.Equal([]string{feasted}, out.Added, "an import puts it back")
	s.False(s.mini.Exists(retiredKeyPrefix+worldOne), "and clears the retired copy")
}

func (s *RedisSuite) TestEachWorldKeepsItsOwnList() {
	s.imp(worldOne, map[string]json.RawMessage{feasted: feastedWords})

	got, err := s.repo.GetWorldStatuses(s.ctx, worldTwo)
	s.Require().NoError(err)
	s.Empty(got)
}

func (s *RedisSuite) TestTheListHasNoExpiry() {
	s.imp(worldOne, map[string]json.RawMessage{feasted: feastedWords})
	s.Zero(s.mini.TTL(worldOneHashOf), "the list is the world's, kept as long as the world")
}

func (s *RedisSuite) TestAnEmptyImportWritesNothing() {
	out := s.imp(worldOne, nil)
	s.Empty(out.Added)
	s.False(s.mini.Exists(worldOneHashOf))
}

func (s *RedisSuite) TestRefusesAMissingWorldOwnerOrID() {
	_, err := s.repo.GetWorldStatuses(s.ctx, "")
	s.True(apierr.IsInvalidArgument(err), "%v", err)
	_, err = s.repo.Import(s.ctx, &ImportInput{Owner: alice, Entries: entries(map[string]json.RawMessage{feasted: feastedWords})})
	s.True(apierr.IsInvalidArgument(err), "%v", err)
	_, err = s.repo.Import(s.ctx, &ImportInput{WorldID: worldOne, Entries: entries(map[string]json.RawMessage{feasted: feastedWords})})
	s.True(apierr.IsInvalidArgument(err), "%v", err)
	_, err = s.repo.Import(s.ctx, &ImportInput{WorldID: worldOne, Owner: alice, Entries: entries(map[string]json.RawMessage{"": feastedWords})})
	s.True(apierr.IsInvalidArgument(err), "%v", err)
	_, err = s.repo.Import(s.ctx, nil)
	s.True(apierr.IsInvalidArgument(err), "%v", err)
	s.True(apierr.IsInvalidArgument(s.put(worldOne, Entry{ID: feasted, Words: feastedWords})))
	_, err = s.repo.List(s.ctx, &ListInput{})
	s.True(apierr.IsInvalidArgument(err), "%v", err)
}

func (s *RedisSuite) TestNewRefusesAConfigWithoutAClient() {
	_, err := NewRedis(nil)
	s.True(apierr.IsInvalidArgument(err), "%v", err)
	_, err = NewRedis(&RedisConfig{})
	s.True(apierr.IsInvalidArgument(err), "%v", err)
}

func (s *RedisSuite) put(world string, e Entry) error {
	_, err := s.repo.Put(s.ctx, &PutInput{WorldID: world, Entry: e})
	return err
}
