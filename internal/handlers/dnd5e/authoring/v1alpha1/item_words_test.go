package authoringv1alpha1_test

import (
	"reflect"
	"testing"

	"github.com/stretchr/testify/suite"
	"go.uber.org/mock/gomock"

	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/magicitems"

	authoringpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/authoring/v1alpha1"
	dungeonsmock "github.com/KirkDiggler/rpg-api/internal/dungeons/mock"
	authoringhandler "github.com/KirkDiggler/rpg-api/internal/handlers/dnd5e/authoring/v1alpha1"
	authoringorch "github.com/KirkDiggler/rpg-api/internal/orchestrators/authoring"
)

// ItemWordsSuite proves the item words cross the wire as the rules publish
// them: every word, every field, nothing reworded (rpg-project#850).
type ItemWordsSuite struct {
	wordsReflect

	handler *authoringhandler.Handler
}

func TestItemWordsSuite(t *testing.T) { suite.Run(t, new(ItemWordsSuite)) }

// SetupSuite builds one handler; the registry is a mock that expects no call
// because the words read no dungeon.
func (s *ItemWordsSuite) SetupSuite() {
	orch, err := authoringorch.New(&authoringorch.Config{Dungeons: dungeonsmock.NewMockRegistry(gomock.NewController(s.T()))})
	s.Require().NoError(err)
	s.handler, err = authoringhandler.New(&authoringhandler.HandlerConfig{Orchestrator: orch, WorldStatuses: untouchedWorldStatuses(s.T())})
	s.Require().NoError(err)
}

func (s *ItemWordsSuite) words() *authoringpb.GetItemWordsResponse {
	resp, err := s.handler.GetItemWords(worldCtx("alice"), &authoringpb.GetItemWordsRequest{})
	s.Require().NoError(err)
	return resp
}

// find is the word of a name written in a place: the table has a `charges` in
// two places, and `charges.max` is the word `max` of place `charges`.
func (s *ItemWordsSuite) find(words []*authoringpb.ItemWord, place, name string) *authoringpb.ItemWord {
	for _, w := range words {
		if w.GetWord() == name && w.GetPlace() == place {
			return w
		}
	}
	s.FailNowf("no such word", "%q in %q", name, place)
	return nil
}

// TestEveryWordAndEveryFieldCrosses: the response equals magicitems.Words,
// field by field, by reflection over magicitems.Word, Value and Bounds,
// through Value.With to the words inside it.
func (s *ItemWordsSuite) TestEveryWordAndEveryFieldCrosses() {
	resp := s.words()

	table := magicitems.Words(&magicitems.WordsInput{}).Words
	s.Require().NotEmpty(table)
	field := resp.ProtoReflect().Descriptor().Fields().ByName("words")
	s.Require().NotNil(field)
	s.requireValue("Words", reflect.ValueOf(table), resp.ProtoReflect().Get(field), field)
}

// TestTheTableIsTheRulesOwn: the words the studio's form leans on, by content.
func (s *ItemWordsSuite) TestTheTableIsTheRulesOwn() {
	resp := s.words()

	slot := s.find(resp.GetWords(), "item", "slot")
	s.Equal("item", slot.GetPlace())
	slots := make([]string, 0, len(slot.GetValues()))
	for _, v := range slot.GetValues() {
		slots = append(slots, v.GetWord())
	}
	s.Equal([]string{"cloak", "amulet", "ring", "belt", "helm", "boots"}, slots)

	use := s.find(resp.GetWords(), "lets entry", "use")
	s.Equal("lets entry", use.GetPlace())
	var secondWind *authoringpb.ItemWordValue
	for _, v := range use.GetValues() {
		if v.GetWord() == "second wind" {
			secondWind = v
		}
	}
	s.Require().NotNil(secondWind, "use has the value second wind")
	s.Require().Len(secondWind.GetWith(), 1)
	level := secondWind.GetWith()[0]
	s.Equal("level", level.GetWord())
	s.Equal("with", level.GetPlace())
	s.Require().NotNil(level.GetBounds())
	s.Equal(int32(1), level.GetBounds().GetMin())
	s.True(level.GetBounds().GetNoMax())

	charges := s.find(resp.GetWords(), "charges", "max")
	s.Require().NotNil(charges.GetBounds())
	s.Equal(int32(1), charges.GetBounds().GetMin())
	s.Equal(int32(1000), charges.GetBounds().GetMax())
	s.False(charges.GetBounds().GetNoMax())

	// An entry's own count (rpg-project#1131): the word `uses` of a lets
	// entry holds the place `uses`, whose `max` runs from 1 to 1000.
	entryUses := s.find(resp.GetWords(), "lets entry", "uses")
	s.Equal("lets entry", entryUses.GetPlace())
	s.Equal("uses", entryUses.GetHolds(), "the word uses holds the place uses")
	entryMax := s.find(resp.GetWords(), "uses", "max")
	s.Equal("uses", entryMax.GetPlace())
	s.Require().NotNil(entryMax.GetBounds())
	s.Equal(int32(1), entryMax.GetBounds().GetMin())
	s.Equal(int32(1000), entryMax.GetBounds().GetMax())
}

// TestRulebookVersionIsFilled: the rulebook release comes from the binary's
// build info, as the status words' does, which a test binary carries too.
func (s *ItemWordsSuite) TestRulebookVersionIsFilled() {
	s.Regexp(`^v\d+\.\d+\.\d+`, s.words().GetRulebookVersion())
}

// TestGatedOnSignIn: like every RPC on this service, a caller with no player
// is refused.
func (s *ItemWordsSuite) TestGatedOnSignIn() {
	_, err := s.handler.GetItemWords(s.T().Context(), &authoringpb.GetItemWordsRequest{})
	s.Require().Error(err)
}

// TestAValueSaysWhetherItNeedsACount (rpg-project#1131, slice 5d-3): the word
// `use` of a lets entry has the value `action surge`, which must be paid from
// a count and has no words of its own; `second wind` needs none and keeps its
// one `level`.
func (s *ItemWordsSuite) TestAValueSaysWhetherItNeedsACount() {
	use := s.find(s.words().GetWords(), "lets entry", "use")
	values := map[string]*authoringpb.ItemWordValue{}
	for _, v := range use.GetValues() {
		values[v.GetWord()] = v
	}

	surge := values["action surge"]
	s.Require().NotNil(surge, "use has the value action surge")
	s.True(surge.GetNeedsCount(), "action surge must be paid from a count")
	s.Empty(surge.GetWith(), "action surge has no words of its own")

	wind := values["second wind"]
	s.Require().NotNil(wind, "use has the value second wind")
	s.False(wind.GetNeedsCount(), "second wind needs no count")
	s.Require().Len(wind.GetWith(), 1)
	s.Equal("level", wind.GetWith()[0].GetWord())
}

// TestRageIsAValueWithOneWord (rpg-project#1131, slice 8f): the word `use` of
// a lets entry has the value `rage`, which needs no count and has one word of
// its own, `damage_bonus`: required, at least 1, with no top. The other two
// values are as they were.
func (s *ItemWordsSuite) TestRageIsAValueWithOneWord() {
	use := s.find(s.words().GetWords(), "lets entry", "use")
	values := map[string]*authoringpb.ItemWordValue{}
	order := make([]string, 0, len(use.GetValues()))
	for _, v := range use.GetValues() {
		values[v.GetWord()] = v
		order = append(order, v.GetWord())
	}
	s.Equal([]string{"action surge", "rage", "second wind"}, order, "the values, in the rules' order")

	rage := values["rage"]
	s.Require().NotNil(rage, "use has the value rage")
	s.False(rage.GetNeedsCount(), "rage needs no count")
	s.Require().Len(rage.GetWith(), 1, "rage has exactly one word of its own")
	bonus := rage.GetWith()[0]
	s.Equal("damage_bonus", bonus.GetWord())
	s.True(bonus.GetRequired(), "damage_bonus is required")
	s.Require().NotNil(bonus.GetBounds())
	s.Equal(int32(1), bonus.GetBounds().GetMin())
	s.True(bonus.GetBounds().GetNoMax(), "damage_bonus has no top")
	s.T().Logf("rage: label %q, with %q label %q", rage.GetLabel(), bonus.GetWord(), bonus.GetLabel())

	s.True(values["action surge"].GetNeedsCount(), "action surge is as it was")
	s.Empty(values["action surge"].GetWith())
	s.False(values["second wind"].GetNeedsCount(), "second wind is as it was")
	s.Require().Len(values["second wind"].GetWith(), 1)
	s.Equal("level", values["second wind"].GetWith()[0].GetWord())
}
