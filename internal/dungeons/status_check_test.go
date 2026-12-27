package dungeons_test

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/KirkDiggler/rpg-api/internal/dungeons"
	"github.com/KirkDiggler/rpg-api/internal/repositories/worlddungeons"
)

// THE CONTENT CHECK ON THE SAVE (rpg-project#1024, #1932): a site names a
// status and writes none of its words. A site naming a status on its world's
// list is taken; a site writing a root `statuses:` section is refused, and
// nothing is stored. A status's own words are checked where they are written:
// on the world's list (worldstatuses, status.CheckWorld).

// kitchenGivingAStatus is the author's kitchen (the default site under key)
// with a plain line on the first cook that gives warmed-up, a status on the
// castle's export (imported in these tests, dungeonstest.CastleImported).
func (s *StoresSuite) kitchenGivingAStatus(key string) []byte {
	raw := s.file(key)
	cook := []byte("      cook-1: {faction: kitchen}\n")
	s.Require().Equal(1, bytes.Count(raw, cook))
	return bytes.Replace(raw, cook, []byte(`      cook-1:
        faction: kitchen
        options:
          - id: help
            say: (lend a hand with the pies)
            success:
              - say: Bless you. Here, eat.
                apply_status: { status: warmed-up, to: speaker }
`), 1)
}

// kitchenWritingItsOwnStatus is the kitchen with a root `statuses:` section
// writing warmed-up's words, as a site could before rpg-project#1932.
func (s *StoresSuite) kitchenWritingItsOwnStatus(key string) []byte {
	raw := s.kitchenGivingAStatus(key)
	room := []byte("\nroom:\n")
	s.Require().Equal(1, bytes.Count(raw, room))
	section := []byte(`
statuses:
  warmed-up:
    name: Warmed up
    changes:
      - initiative: 1
    maintenance:
      - ends_on: run
    again: refused
room:
`)
	return bytes.Replace(raw, room, section, 1)
}

func (s *StoresSuite) TestPutRefusesASiteWritingAStatusAndStoresNothing() {
	r := s.registry(true)
	good, err := r.Put(s.ctx, &dungeons.PutInput{
		Caller: alice, Key: storeMyCastle, YAML: s.kitchenGivingAStatus(storeMyCastle), ValidateOnly: true,
	})
	s.Require().NoError(err)
	s.Require().Empty(good.Errors, "control: a line giving a status on the world's list is taken")

	raw := s.kitchenWritingItsOwnStatus(storeMyCastle)
	for _, validateOnly := range []bool{true, false} {
		out, putErr := r.Put(s.ctx, &dungeons.PutInput{Caller: alice, Key: storeMyCastle, YAML: raw, ValidateOnly: validateOnly})
		s.Require().NoErrorf(putErr, "validate-only %v: a refusal is an answer, not an error", validateOnly)
		s.Require().NotEmptyf(out.Errors, "validate-only %v: a site writes no status", validateOnly)
		s.Contains(fmt.Sprint(out.Errors), "statuses", "the refusal names the section")
		s.Nil(out.Entry)
	}
	_, err = s.world.Get(s.ctx, &worlddungeons.GetInput{WorldID: alice.WorldID, Key: storeMyCastle})
	s.ErrorIs(err, worlddungeons.ErrNotFound, "nothing was stored")
}

// TestTheShippedCastlesStatusPasses: the castle on the shelf, whose cook gives
// warmed-up and feasted, compiled through the same check (the shelf's own compile).
func (s *StoresSuite) TestTheShippedCastlesStatusPasses() {
	entry, err := s.registry(true).Get(s.ctx, alice, "the-mad-king")
	s.Require().NoError(err)
	s.Contains(string(entry.YAML), "apply_status: { status: warmed-up, to: speaker }", "precondition: the castle gives the status")
}

// kitchenGivingAStatusUntil is the author's kitchen giving warmed-up with the
// given `until` written on the line (untilYAML is the flow-map body, such as
// "rounds: 3").
func (s *StoresSuite) kitchenGivingAStatusUntil(key, untilYAML string) []byte {
	raw := s.kitchenGivingAStatus(key)
	line := []byte("apply_status: { status: warmed-up, to: speaker }")
	s.Require().Equal(1, bytes.Count(raw, line), "precondition: the kitchen line gives the status once")
	return bytes.Replace(raw, line, []byte("apply_status: { status: warmed-up, to: speaker, until: { "+untilYAML+" } }"), 1)
}

// putRefusal validates raw and returns the one refusal it must carry; nothing
// is stored.
func (s *StoresSuite) putRefusal(raw []byte) dungeons.FieldError {
	out, err := s.registry(true).Put(s.ctx, &dungeons.PutInput{Caller: alice, Key: storeMyCastle, YAML: raw, ValidateOnly: true})
	s.Require().NoError(err, "a refusal is an answer, not an error")
	s.Require().Len(out.Errors, 1)
	s.Nil(out.Entry)
	_, getErr := s.world.Get(s.ctx, &worlddungeons.GetInput{WorldID: alice.WorldID, Key: storeMyCastle})
	s.ErrorIs(getErr, worlddungeons.ErrNotFound, "nothing was stored")
	return out.Errors[0]
}

func (s *StoresSuite) TestPutRefusesAStatusGivenForNoRounds() {
	got := s.putRefusal(s.kitchenGivingAStatusUntil(storeMyCastle, "rounds: 0"))
	s.True(strings.HasSuffix(got.Path, ".apply_status.until.rounds"), "path %q", got.Path)
	s.Contains(got.Message, "rounds must be a whole number of one or more, at most 1000, such as 3")
}

func (s *StoresSuite) TestPutRefusesAnUntilThatIsNotRounds() {
	got := s.putRefusal(s.kitchenGivingAStatusUntil(storeMyCastle, "turns: 2"))
	s.True(strings.HasSuffix(got.Path, ".apply_status.until.turns"), "path %q", got.Path)
	s.True(strings.HasPrefix(got.Message, "until takes `rounds`, not `turns`"), "message %q", got.Message)
}

func (s *StoresSuite) TestPutAcceptsAStatusGivenForThreeRounds() {
	out, err := s.registry(true).Put(s.ctx, &dungeons.PutInput{
		Caller: alice, Key: storeMyCastle, YAML: s.kitchenGivingAStatusUntil(storeMyCastle, "rounds: 3"), ValidateOnly: true,
	})
	s.Require().NoError(err)
	s.Empty(out.Errors)
}

// TestTheShippedCastlesPrayerPasses: the castle on the shelf (compiled by the
// shelf's own compile when read) gives the status prayed at the altar.
func (s *StoresSuite) TestTheShippedCastlesPrayerPasses() {
	entry, err := s.registry(true).Get(s.ctx, alice, "the-mad-king")
	s.Require().NoError(err, "the shipped castle compiles")
	s.Contains(string(entry.YAML), "apply_status: { status: prayed, to: speaker }", "the altar's prayer gives the status")
}
