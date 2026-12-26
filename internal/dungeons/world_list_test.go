package dungeons_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/suite"

	tkdungeonspec "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/encounter/dungeonspec"

	"github.com/KirkDiggler/rpg-api/internal/dungeons"
	"github.com/KirkDiggler/rpg-api/internal/dungeons/dungeonstest"
	"github.com/KirkDiggler/rpg-api/internal/repositories/worldstatuses"
)

const (
	listWorld  = "list-world"
	listedID   = "warmed-up"
	unlistedID = "marched"
)

var (
	listedWords   = json.RawMessage(`{"name":"Warmed up"}`)
	otherWords    = json.RawMessage(`{"name":"Warmed up otherwise"}`)
	unlistedWords = json.RawMessage(`{"name":"Marched"}`)
)

type WorldListSuite struct {
	suite.Suite
	ctx  context.Context
	list worldstatuses.Repository
}

func TestWorldListSuite(t *testing.T) { suite.Run(t, new(WorldListSuite)) }

func (s *WorldListSuite) SetupTest() {
	s.ctx = context.Background()
	s.list = dungeonstest.WorldStatuses(s.T())
}

func (s *WorldListSuite) add(site *tkdungeonspec.Compiled) *dungeons.AddSiteStatusesOutput {
	out, err := dungeons.AddSiteStatuses(s.ctx, &dungeons.AddSiteStatusesInput{List: s.list, WorldID: listWorld, Site: site})
	s.Require().NoError(err)
	return out
}

func (s *WorldListSuite) TestAddsWhatTheWorldLacksAndLeavesWhatItHas() {
	s.add(&tkdungeonspec.Compiled{Key: "first", Statuses: map[string]json.RawMessage{listedID: listedWords}})

	out := s.add(&tkdungeonspec.Compiled{Key: "second", Statuses: map[string]json.RawMessage{
		listedID: otherWords, unlistedID: unlistedWords,
	}})
	s.Equal([]string{unlistedID}, out.Added)

	got, err := s.list.GetWorldStatuses(s.ctx, listWorld)
	s.Require().NoError(err)
	s.JSONEq(string(listedWords), string(got[listedID]), "the server never overwrites; the toolkit refuses the clash")
	s.JSONEq(string(unlistedWords), string(got[unlistedID]))
}

func (s *WorldListSuite) TestASiteListingNothingWritesNothing() {
	out := s.add(&tkdungeonspec.Compiled{Key: "bare"})
	s.Empty(out.Added)
	got, err := s.list.GetWorldStatuses(s.ctx, listWorld)
	s.Require().NoError(err)
	s.Empty(got)
}

func (s *WorldListSuite) TestRefusesWithoutAWorld() {
	_, err := dungeons.AddSiteStatuses(s.ctx, &dungeons.AddSiteStatusesInput{
		List: s.list, Site: &tkdungeonspec.Compiled{Statuses: map[string]json.RawMessage{listedID: listedWords}},
	})
	s.ErrorIs(err, dungeons.ErrNoCaller)
	_, err = dungeons.AddSiteStatuses(s.ctx, nil)
	s.Error(err)
}
