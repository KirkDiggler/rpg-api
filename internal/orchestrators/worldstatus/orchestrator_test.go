package worldstatus_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"
	"gopkg.in/yaml.v3"

	"github.com/KirkDiggler/rpg-api/internal/dungeons"
	"github.com/KirkDiggler/rpg-api/internal/dungeons/dungeonstest"
	"github.com/KirkDiggler/rpg-api/internal/orchestrators/worldstatus"
	"github.com/KirkDiggler/rpg-api/internal/repositories/worlddungeons"
	"github.com/KirkDiggler/rpg-api/internal/repositories/worldstatuses"
	"github.com/KirkDiggler/rpg-api/internal/sessionworld"
)

const (
	world      = "w1"
	otherWorld = "w2"
	alice      = "alice"
	bob        = "bob"
	// siteKey is the suite's one shipped site: the castle kitchen under the
	// default key, naming held (dungeonstest.KitchenNamingStatus), sized so
	// the suite never compiles the whole castle.
	siteKey   = dungeons.DefaultKey
	marched   = "marched-to-the-cells"
	held      = "held"
	ownStatus = "sung-to"
	badStatus = "luckier-by-far"
)

var (
	castleFive = []string{"feasted", held, marched, "prayed", "warmed-up"}
	asAlice    = dungeons.Caller{WorldID: world, PlayerID: alice}
	asBob      = dungeons.Caller{WorldID: world, PlayerID: bob}
	// A world's own entry the rules take, in YAML as an author writes it.
	ownWords = "name: Sung to\nchanges:\n  - initiative: 1\nmaintenance:\n  - ends_on: run\nagain: refused\n"
	// One the rules refuse: no such change word.
	badWords = "name: Luckier by far\nchanges:\n  - luckier: 1\n"
)

type OrchestratorSuite struct {
	suite.Suite
	ctx       context.Context
	projector dungeons.AtlasProjector
	shipped   *dungeons.FileRegistry
	export    []byte
	statuses  worldstatuses.Repository
	world     worlddungeons.Repository
	orch      *worldstatus.Orchestrator
	sites     dungeons.Registry
}

func TestOrchestratorSuite(t *testing.T) { suite.Run(t, new(OrchestratorSuite)) }

// SetupSuite boots the one small shipped store once; each test gets fresh
// world stores over it.
func (s *OrchestratorSuite) SetupSuite() {
	s.projector = dungeonstest.Projector(s.T())
	var err error
	s.shipped, err = dungeons.NewFileRegistry(dungeonstest.KitchenNamingStatusDir(s.T(), held), s.projector)
	s.Require().NoError(err)
	path, err := dungeonstest.CastleExportPath()
	s.Require().NoError(err)
	s.export, err = os.ReadFile(path) //nolint:gosec // repository fixture
	s.Require().NoError(err)
}

func (s *OrchestratorSuite) SetupTest() {
	s.ctx = context.Background()
	s.statuses = dungeonstest.WorldStatuses(s.T())
	s.world = dungeonstest.WorldStore(s.T())
	sites, err := dungeons.NewRegistry(&dungeons.RegistryConfig{
		Shipped: s.shipped, World: s.world, Authoring: true,
		Projector: s.projector, WorldStatuses: s.statuses,
	})
	s.Require().NoError(err)
	s.orch, err = worldstatus.New(&worldstatus.Config{Statuses: s.statuses, Sites: sites})
	s.Require().NoError(err)
	s.sites = sites
}

// A world plays a site naming a world status only once its list has it: a
// copy saved in a brand-new world is refused, naming the status, and taken
// once the castle's export is imported.
func (s *OrchestratorSuite) TestASiteSavesInAWorldOnlyOnceItsStatusIsImported() {
	mine := dungeonstest.AsKey(s.T(), dungeonstest.KitchenNamingStatus(s.T(), held), siteKey, "my-kitchen")

	out, err := s.sites.Put(s.ctx, &dungeons.PutInput{Caller: asAlice, Key: "my-kitchen", YAML: mine, ValidateOnly: true})
	s.Require().NoError(err)
	s.Require().Len(out.Errors, 1, "a brand-new world has no held")
	s.Contains(fmt.Sprint(out.Errors), `there is no status "`+held+`"`)

	s.importCastle(asAlice)
	out, err = s.sites.Put(s.ctx, &dungeons.PutInput{Caller: asAlice, Key: "my-kitchen", YAML: mine, ValidateOnly: true})
	s.Require().NoError(err)
	s.Empty(out.Errors, "imported, the world plays it")
}

// castleExport is the castle's five as the repository ships their export.
func (s *OrchestratorSuite) castleExport() []byte {
	return append([]byte(nil), s.export...)
}

func (s *OrchestratorSuite) importCastle(caller dungeons.Caller) *worldstatus.ImportOutput {
	out, err := s.orch.Import(s.ctx, &worldstatus.ImportInput{Caller: caller, Text: s.castleExport()})
	s.Require().NoError(err)
	s.Require().Empty(out.Errors)
	return out
}

func (s *OrchestratorSuite) ids(list []worldstatus.Status) []string {
	out := make([]string, 0, len(list))
	for _, st := range list {
		out = append(out, st.ID)
	}
	return out
}

func (s *OrchestratorSuite) list() []worldstatus.Status {
	out, err := s.orch.List(s.ctx, &worldstatus.ListInput{Caller: asAlice})
	s.Require().NoError(err)
	return out.Statuses
}

// A brand-new world's list is empty until something is imported or put.
func (s *OrchestratorSuite) TestANewWorldHasNoStatuses() {
	s.Empty(s.list())
}

// The castle's export imports into a world: the five are added, owned by the
// importer, each with its name, and the shipped site names the one it names.
func (s *OrchestratorSuite) TestTheCastlesExportImports() {
	out := s.importCastle(asAlice)
	s.Equal(castleFive, out.Added)
	s.Empty(out.Unchanged)

	list := s.list()
	s.Equal(castleFive, s.ids(list))
	for _, st := range list {
		s.Equal(alice, st.Owner)
		if st.ID == held {
			s.Equal([]string{siteKey}, st.NamedBy, "the shipped site names held")
			continue
		}
		s.Empty(st.NamedBy, "%s is named by no site here", st.ID)
	}
	s.Equal("Marched to the cells", list[2].Name)
}

// The same words imported again are unchanged and write nothing.
func (s *OrchestratorSuite) TestReimportingTheSameWordsIsANoOp() {
	s.importCastle(asAlice)
	out := s.importCastle(asBob)
	s.Empty(out.Added)
	s.Equal(castleFive, out.Unchanged)
	for _, st := range s.list() {
		s.Equal(alice, st.Owner, "the entry keeps its owner")
	}
}

// An id the world writes otherwise is refused and named, at its path, and
// nothing of the import is written; never overwritten.
func (s *OrchestratorSuite) TestAnImportWrittenOtherwiseIsRefusedAndNamed() {
	s.importCastle(asAlice)
	text := "statuses:\n  held:\n    name: Held fast\n    changes:\n      - cannot: [move]\n  " + ownStatus + ":\n" + indent(ownWords)

	out, err := s.orch.Import(s.ctx, &worldstatus.ImportInput{Caller: asAlice, Text: []byte(text)})
	s.Require().NoError(err, "a refusal is an answer")
	s.Require().Len(out.Errors, 1)
	s.Equal("statuses.held", out.Errors[0].Path)
	s.Contains(out.Errors[0].Message, `"held", written otherwise; it is not overwritten`)
	s.Equal([]string{ownStatus}, out.Added, "a refusal still says what would have been added")
	s.Empty(out.Unchanged)
	s.NotContains(s.ids(s.list()), ownStatus, "nothing was written")
	s.Equal("Held", s.list()[1].Name, "the entry keeps its words")
}

// Each new entry is checked with status.CheckWorld; a refusal is in the
// rules' words at the entry's path, and nothing is written.
func (s *OrchestratorSuite) TestAnImportTheRulesRefuseWritesNothing() {
	text := "statuses:\n  " + badStatus + ":\n" + indent(badWords) + "  " + ownStatus + ":\n" + indent(ownWords)
	out, err := s.orch.Import(s.ctx, &worldstatus.ImportInput{Caller: asAlice, Text: []byte(text)})
	s.Require().NoError(err)
	s.Require().NotEmpty(out.Errors)
	s.Equal("statuses."+badStatus, out.Errors[0].Path)
	s.Contains(out.Errors[0].Message, "luckier")
	s.Empty(s.list(), "nothing was written")
}

// Validate-only answers as the import would, and writes nothing.
func (s *OrchestratorSuite) TestAValidateOnlyImportWritesNothing() {
	out, err := s.orch.Import(s.ctx, &worldstatus.ImportInput{Caller: asAlice, Text: s.castleExport(), ValidateOnly: true})
	s.Require().NoError(err)
	s.Empty(out.Errors)
	s.Equal(castleFive, out.Added)
	s.Empty(s.list())
}

// Text that is not a world's list is refused, saying what a list is.
func (s *OrchestratorSuite) TestTextThatIsNoListIsRefused() {
	for _, text := range []string{"held:\n  name: Held\n", "statuses:\n  held: 3\n", "statuses: [held]\n", "statuses: {}\nexits: []\n"} {
		out, err := s.orch.Import(s.ctx, &worldstatus.ImportInput{Caller: asAlice, Text: []byte(text)})
		s.Require().NoError(err, text)
		s.Require().Len(out.Errors, 1, text)
		s.Equal("statuses", out.Errors[0].Path, text)
	}
}

// Put checks the words against the list as it would read with the entry,
// and writes them owned by the caller; YAML and JSON both read.
func (s *OrchestratorSuite) TestPutChecksAndWrites() {
	out, err := s.orch.Put(s.ctx, &worldstatus.PutInput{Caller: asAlice, ID: badStatus, Words: []byte(badWords)})
	s.Require().NoError(err)
	s.Require().NotEmpty(out.Errors)
	s.Equal("", out.Errors[0].Path, "a put's path is relative to the words; the check names the words whole")
	s.Empty(s.list(), "a refusal writes nothing")

	out, err = s.orch.Put(s.ctx, &worldstatus.PutInput{Caller: asAlice, ID: ownStatus, Words: []byte(ownWords), ValidateOnly: true})
	s.Require().NoError(err)
	s.Empty(out.Errors)
	s.Equal("Sung to", out.Status.Name)
	s.Empty(s.list(), "validate-only writes nothing")

	out, err = s.orch.Put(s.ctx, &worldstatus.PutInput{Caller: asAlice, ID: ownStatus, Words: []byte(`{"name":"Sung to","changes":[{"initiative":1}],"maintenance":[{"ends_on":"run"}],"again":"refused"}`)})
	s.Require().NoError(err)
	s.Empty(out.Errors)
	list := s.list()
	s.Require().Len(list, 1)
	s.Equal(alice, list[0].Owner)
	s.Empty(list[0].NamedBy, "no site names it")
}

// Only the owner overwrites an entry; another member is refused, for
// validate-only too, and nothing is written.
func (s *OrchestratorSuite) TestPutOverwritesOnlyTheOwnersOwn() {
	_, err := s.orch.Put(s.ctx, &worldstatus.PutInput{Caller: asAlice, ID: ownStatus, Words: []byte(ownWords)})
	s.Require().NoError(err)
	changed := strings.Replace(ownWords, "Sung to", "Sung to twice", 1)

	for _, validateOnly := range []bool{true, false} {
		_, err = s.orch.Put(s.ctx, &worldstatus.PutInput{Caller: asBob, ID: ownStatus, Words: []byte(changed), ValidateOnly: validateOnly})
		s.Require().ErrorIs(err, worldstatus.ErrOwnedByOther, "validate-only %v", validateOnly)
	}
	_, err = s.orch.Put(s.ctx, &worldstatus.PutInput{Caller: asAlice, ID: ownStatus, Words: []byte(changed)})
	s.Require().NoError(err)
	s.Equal("Sung to twice", s.list()[0].Name)
}

// A status a site names cannot be deleted; the refusal names the site.
func (s *OrchestratorSuite) TestDeleteIsRefusedWhileASiteNamesIt() {
	s.importCastle(asAlice)
	_, err := s.orch.Delete(s.ctx, &worldstatus.DeleteInput{Caller: asAlice, ID: held})
	s.Require().ErrorIs(err, worldstatus.ErrNamedBySites)
	s.Contains(err.Error(), siteKey)
	s.Contains(s.ids(s.list()), held, "nothing was deleted")
}

// An unnamed entry is retired by its owner: off the list, and a put brings
// it back. Another member and an unknown id are refused.
func (s *OrchestratorSuite) TestDeleteRetiresTheOwnersUnnamedEntry() {
	_, err := s.orch.Put(s.ctx, &worldstatus.PutInput{Caller: asAlice, ID: ownStatus, Words: []byte(ownWords)})
	s.Require().NoError(err)

	_, err = s.orch.Delete(s.ctx, &worldstatus.DeleteInput{Caller: asBob, ID: ownStatus})
	s.Require().ErrorIs(err, worldstatus.ErrOwnedByOther)
	_, err = s.orch.Delete(s.ctx, &worldstatus.DeleteInput{Caller: asAlice, ID: badStatus})
	s.Require().ErrorIs(err, worldstatus.ErrNotFound)

	_, err = s.orch.Delete(s.ctx, &worldstatus.DeleteInput{Caller: asAlice, ID: ownStatus})
	s.Require().NoError(err)
	s.Empty(s.list())
	got, err := s.statuses.GetWorldStatuses(s.ctx, world)
	s.Require().NoError(err)
	s.Empty(got, "the session no longer reads it")

	_, err = s.orch.Put(s.ctx, &worldstatus.PutInput{Caller: asAlice, ID: ownStatus, Words: []byte(ownWords)})
	s.Require().NoError(err)
	s.Equal([]string{ownStatus}, s.ids(s.list()), "restored")
}

// An export is list text another world imports as the same entries.
func (s *OrchestratorSuite) TestAnExportImportsIntoAnotherWorld() {
	s.importCastle(asAlice)
	out, err := s.orch.Export(s.ctx, &worldstatus.ExportInput{Caller: asAlice})
	s.Require().NoError(err)
	s.Contains(string(out.Text), "statuses:\n")
	s.Contains(string(out.Text), "- relocate\n", "the march relocates with no place: the place is the giving's")

	other := dungeons.Caller{WorldID: otherWorld, PlayerID: bob}
	imported, err := s.orch.Import(s.ctx, &worldstatus.ImportInput{Caller: other, Text: out.Text})
	s.Require().NoError(err)
	s.Empty(imported.Errors)
	s.Equal(castleFive, imported.Added)
	back, err := s.orch.Import(s.ctx, &worldstatus.ImportInput{Caller: asAlice, Text: out.Text})
	s.Require().NoError(err)
	s.Equal(castleFive, back.Unchanged, "the export reads back as the same words")

	one, err := s.orch.Export(s.ctx, &worldstatus.ExportInput{Caller: asAlice, IDs: []string{held}})
	s.Require().NoError(err)
	s.NotContains(string(one.Text), marched, "one entry exports alone")

	_, err = s.orch.Export(s.ctx, &worldstatus.ExportInput{Caller: asAlice, IDs: []string{held, badStatus}})
	s.Require().ErrorIs(err, worldstatus.ErrNotFound)
	s.Contains(err.Error(), badStatus)
}

// The words are kept as the author wrote them: comments, order and spacing
// come back from the list and the export, from a put and from an import.
func (s *OrchestratorSuite) TestTheAuthorsTextComesBackAsWritten() {
	written := "# sung by the bard\nname: Sung to\nagain: refused   # once is enough\nchanges:\n  - initiative: 1\nmaintenance:\n  - ends_on: run\n"
	out, err := s.orch.Put(s.ctx, &worldstatus.PutInput{Caller: asAlice, ID: ownStatus, Words: []byte(written)})
	s.Require().NoError(err)
	s.Require().Empty(out.Errors)
	s.Equal(written, out.Status.Words)
	s.Equal(written, s.list()[0].Words)

	exported, err := s.orch.Export(s.ctx, &worldstatus.ExportInput{Caller: asAlice})
	s.Require().NoError(err)
	// The words' leading comment is written above the id, where an import
	// reads it back as the entry's own.
	wordsBody := strings.TrimPrefix(written, "# sung by the bard\n")
	s.Equal("statuses:\n  # sung by the bard\n  "+ownStatus+":\n"+indent(wordsBody), string(exported.Text))

	text := "statuses:\n  # the bard's\n  " + ownStatus + ":\n" + indent(written) + "\n  # the next one\n  " + held + ":\n" +
		"      name: Held\n      changes:\n        - cannot: [move]   # flow kept\n      maintenance:\n        - ends_on: run\n      again: refused\n"
	imported, err := s.orch.Import(s.ctx, &worldstatus.ImportInput{Caller: dungeons.Caller{WorldID: otherWorld, PlayerID: bob}, Text: []byte(text)})
	s.Require().NoError(err)
	s.Require().Empty(imported.Errors)
	listed, err := s.orch.List(s.ctx, &worldstatus.ListInput{Caller: dungeons.Caller{WorldID: otherWorld, PlayerID: bob}})
	s.Require().NoError(err)
	s.Require().Len(listed.Statuses, 2)
	s.Equal("# the next one\nname: Held\nchanges:\n  - cannot: [move]   # flow kept\nmaintenance:\n  - ends_on: run\nagain: refused\n",
		listed.Statuses[0].Words, "cut verbatim and dedented, with the comment block above its id")
	s.Equal("# the bard's\n"+written, listed.Statuses[1].Words, "the comment above an id is that entry's, not the one before")

	again, err := s.orch.Export(s.ctx, &worldstatus.ExportInput{Caller: dungeons.Caller{WorldID: otherWorld, PlayerID: bob}})
	s.Require().NoError(err)
	s.Equal("statuses:\n  # the next one\n  "+held+":\n    name: Held\n    changes:\n      - cannot: [move]   # flow kept\n"+
		"    maintenance:\n      - ends_on: run\n    again: refused\n  # the bard's\n  # sung by the bard\n  "+ownStatus+":\n"+indent(wordsBody),
		string(again.Text), "each comment block exports above its id")
}

// An id outside [a-z0-9-] is refused: a request's before anything is read,
// an imported entry's at its path, saying the grammar, so nothing is staged
// that Put, Delete and Export cannot name.
func (s *OrchestratorSuite) TestAnIDOutsideTheGrammarIsRefused() {
	for _, id := range []string{"sung_to", "Bull_Strength"} {
		text := "statuses:\n  " + id + ":\n" + indent(ownWords)
		out, err := s.orch.Import(s.ctx, &worldstatus.ImportInput{Caller: asAlice, Text: []byte(text)})
		s.Require().NoError(err, "a refusal is an answer")
		s.Require().Len(out.Errors, 1, id)
		s.Equal("statuses."+id, out.Errors[0].Path)
		s.Contains(out.Errors[0].Message, "lowercase letters, digits and hyphens ([a-z0-9-]+)")
		s.Empty(out.Added, "an id never staged is not one it would add")
		s.Empty(s.list(), "nothing was written")
	}
	out, err := s.orch.Import(s.ctx, &worldstatus.ImportInput{Caller: asAlice, Text: []byte("statuses:\n  sung_to:\n" + indent(ownWords))})
	s.Require().NoError(err)
	s.Contains(out.Errors[0].Message, `such as "sung-to"`, "an author who wrote snake_case reads the id to write")

	for _, id := range []string{"", "Sung-To", "sung_to", "sung to"} {
		_, err := s.orch.Put(s.ctx, &worldstatus.PutInput{Caller: asAlice, ID: id, Words: []byte(ownWords)})
		s.Require().ErrorIs(err, worldstatus.ErrInvalidID, id)
		_, err = s.orch.Delete(s.ctx, &worldstatus.DeleteInput{Caller: asAlice, ID: id})
		s.Require().ErrorIs(err, worldstatus.ErrInvalidID, id)
		_, err = s.orch.Export(s.ctx, &worldstatus.ExportInput{Caller: asAlice, IDs: []string{id}})
		s.Require().ErrorIs(err, worldstatus.ErrInvalidID, id)
	}
}

// Each shape whose text under its id is not a status on its own (a flow
// mapping across lines, an anchor on the id's line, a merge of another
// entry's anchor, a flow list of entries) imports as its words written as
// YAML, and its world's export imports into another world unchanged.
func (s *OrchestratorSuite) TestTextThatDoesNotStandAloneIsStoredAsItsWords() {
	words := "name: Sung to\nchanges:\n  - initiative: 1\nmaintenance:\n  - ends_on: run\nagain: refused\n"
	for name, text := range map[string]string{
		"a flow mapping across lines": "statuses:\n  sung-to: {\n    name: Sung to,\n    changes: [{initiative: 1}],\n" +
			"    maintenance: [{ends_on: run}],\n    again: refused\n  }\n",
		"an anchor on the id's line": "statuses:\n  sung-to: &base\n" + indent(words),
		"a merge of another entry's anchor": "statuses:\n  base: &base\n" + indent(words) +
			"  sung-to:\n    <<: *base\n    name: Sung to again\n",
		"a flow list of entries": "statuses: {sung-to: {name: Sung to, changes: [{initiative: 1}], maintenance: [{ends_on: run}], again: refused}}\n",
	} {
		first := dungeons.Caller{WorldID: "w-" + strings.ReplaceAll(name, " ", "-"), PlayerID: alice}
		imported, err := s.orch.Import(s.ctx, &worldstatus.ImportInput{Caller: first, Text: []byte(text)})
		s.Require().NoError(err, name)
		s.Require().Empty(imported.Errors, name)
		s.Contains(imported.Added, ownStatus, name)
		listed, err := s.orch.List(s.ctx, &worldstatus.ListInput{Caller: first})
		s.Require().NoError(err, name)
		for _, st := range listed.Statuses {
			var alone any
			s.Require().NoError(yaml.Unmarshal([]byte(st.Words), &alone), "%s: %s stands alone", name, st.ID)
			s.Require().IsType(map[string]any{}, alone, "%s: %s", name, st.ID)
		}

		exported, err := s.orch.Export(s.ctx, &worldstatus.ExportInput{Caller: first})
		s.Require().NoError(err, name)
		second := dungeons.Caller{WorldID: first.WorldID + "-2", PlayerID: bob}
		again, err := s.orch.Import(s.ctx, &worldstatus.ImportInput{Caller: second, Text: exported.Text})
		s.Require().NoError(err, name)
		s.Require().Empty(again.Errors, "%s: the export imports\n%s", name, exported.Text)
		s.Equal(imported.Added, again.Added, name)
		back, err := s.orch.Import(s.ctx, &worldstatus.ImportInput{Caller: first, Text: exported.Text})
		s.Require().NoError(err, name)
		s.Empty(back.Errors, name)
		s.Equal(imported.Added, back.Unchanged, "%s: the export is the same words", name)
	}
}

// Put stores its text as written, so text that would not read back as the
// same words under its id in an export (a second YAML document) is refused,
// and nothing is written.
func (s *OrchestratorSuite) TestPutRefusesTextThatWouldNotExport() {
	for _, text := range []string{
		ownWords + "---\nname: Another\n",
		"---\n" + ownWords,
	} {
		out, err := s.orch.Put(s.ctx, &worldstatus.PutInput{Caller: asAlice, ID: ownStatus, Words: []byte(text)})
		s.Require().NoError(err, "a refusal is an answer")
		s.Require().Len(out.Errors, 1, text)
		s.Equal(worldstatus.ErrNotAlone.Error(), out.Errors[0].Message, text)
		s.Empty(s.list(), "nothing was written")
	}
}

// The castle's export keeps every comment under `statuses:` through an
// import and an export (the file's header, above `statuses:`, is no
// entry's): each block above an id travels with that entry, and the export
// writes the entries in id order.
func (s *OrchestratorSuite) TestTheCastlesCommentsSurviveARoundTrip() {
	s.importCastle(asAlice)
	exported, err := s.orch.Export(s.ctx, &worldstatus.ExportInput{Caller: asAlice})
	s.Require().NoError(err)
	body := s.castleExport()[strings.Index(string(s.castleExport()), "\nstatuses:\n"):]
	s.ElementsMatch(commentLines(string(body)), commentLines(string(exported.Text)), "every comment under `statuses:`, in id order")
	s.NotEmpty(commentLines(string(body)))
}

// commentLines is each comment line of text, trimmed, in order.
func commentLines(text string) []string {
	var out []string
	for _, line := range strings.Split(text, "\n") {
		if t := strings.TrimSpace(line); strings.HasPrefix(t, "#") {
			out = append(out, t)
		}
	}
	return out
}

// An id named twice in an export request is exported once.
func (s *OrchestratorSuite) TestAnExportNamesEachIDOnce() {
	s.importCastle(asAlice)
	out, err := s.orch.Export(s.ctx, &worldstatus.ExportInput{Caller: asAlice, IDs: []string{held, held}})
	s.Require().NoError(err)
	s.Equal(1, strings.Count(string(out.Text), "  "+held+":\n"))
	again, err := s.orch.Import(s.ctx, &worldstatus.ImportInput{Caller: dungeons.Caller{WorldID: otherWorld, PlayerID: bob}, Text: out.Text})
	s.Require().NoError(err)
	s.Empty(again.Errors)
}

// Delete fails closed: while a site in the world cannot be read it might name
// the status, so the delete is refused, naming the site.
func (s *OrchestratorSuite) TestDeleteIsRefusedWhileASiteCannotBeRead() {
	_, err := s.world.Put(s.ctx, &worlddungeons.PutInput{
		WorldID: world, Owner: alice, Key: "broken", Name: "Broken", YAML: []byte(": : not a site\n"),
	})
	s.Require().NoError(err)
	_, err = s.orch.Put(s.ctx, &worldstatus.PutInput{Caller: asAlice, ID: ownStatus, Words: []byte(ownWords)})
	s.Require().NoError(err)

	_, err = s.orch.Delete(s.ctx, &worldstatus.DeleteInput{Caller: asAlice, ID: ownStatus})
	s.Require().ErrorIs(err, worldstatus.ErrNamedBySites)
	s.Contains(err.Error(), "may be named by broken, which could not be read")
	s.Equal([]string{ownStatus}, s.ids(s.list()), "nothing was deleted")
}

// Import answers what the store's transaction did: an entry another write
// landed with the same words after the import's read is unchanged, not
// added, and stays the other writer's.
func (s *OrchestratorSuite) TestImportAnswersWhatTheStoreDid() {
	_, err := s.orch.Put(s.ctx, &worldstatus.PutInput{Caller: asBob, ID: ownStatus, Words: []byte(ownWords)})
	s.Require().NoError(err)
	racing, err := worldstatus.New(&worldstatus.Config{Statuses: readBefore{Repository: s.statuses, hide: ownStatus}, Sites: s.sites})
	s.Require().NoError(err)

	out, err := racing.Import(s.ctx, &worldstatus.ImportInput{Caller: asAlice, Text: []byte("statuses:\n  " + ownStatus + ":\n" + indent(ownWords))})
	s.Require().NoError(err)
	s.Empty(out.Errors)
	s.Empty(out.Added, "the store added nothing")
	s.Equal([]string{ownStatus}, out.Unchanged)
	s.Equal(bob, s.list()[0].Owner, "the first writer keeps it")
}

// readBefore is the list as an import read it before another write landed
// hide: its reads leave hide out; its writes reach the real store.
type readBefore struct {
	worldstatuses.Repository
	hide string
}

func (r readBefore) GetWorldStatuses(ctx context.Context, worldID string) (map[string]json.RawMessage, error) {
	list, err := r.Repository.GetWorldStatuses(ctx, worldID)
	delete(list, r.hide)
	return list, err
}

func (s *OrchestratorSuite) TestNewRefusesAMissingDependency() {
	_, err := worldstatus.New(nil)
	s.Error(err)
	_, err = worldstatus.New(&worldstatus.Config{Statuses: s.statuses})
	s.Error(err)
}

// indent puts words under an id in list text.
func indent(words string) string {
	lines := strings.Split(strings.TrimSuffix(words, "\n"), "\n")
	for i, l := range lines {
		lines[i] = "    " + l
	}
	return strings.Join(lines, "\n") + "\n"
}

// TestTheCastleNamesExactlyItsExport: the castle's export holds exactly the
// world statuses the shipped castle names, so a world that imports it plays
// the castle. The one test here that compiles the castle.
func TestTheCastleNamesExactlyItsExport(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(dungeonstest.ContentDir(t), "the-mad-king.yaml")) //nolint:gosec // repository fixture
	require.NoError(t, err)
	spec, err := sessionworld.Load(raw)
	require.NoError(t, err)
	named := map[string]bool{}
	for _, n := range spec.Statuses {
		named[n.ID] = true
	}
	ids := make([]string, 0, len(named))
	for id := range named {
		ids = append(ids, id)
	}
	sort.Strings(ids)

	statuses := dungeonstest.WorldStatuses(t)
	orch, err := worldstatus.New(&worldstatus.Config{Statuses: statuses, Sites: noSites{}})
	require.NoError(t, err)
	path, err := dungeonstest.CastleExportPath()
	require.NoError(t, err)
	export, err := os.ReadFile(path) //nolint:gosec // repository fixture
	require.NoError(t, err)
	out, err := orch.Import(context.Background(), &worldstatus.ImportInput{Caller: asAlice, Text: export, ValidateOnly: true})
	require.NoError(t, err)
	require.Empty(t, out.Errors)
	require.Equal(t, ids, out.Added)
	require.Equal(t, castleFive, ids)
}

// noSites is a content registry with no sites.
type noSites struct{ dungeons.Registry }

func (noSites) List(context.Context, dungeons.Caller) ([]dungeons.Summary, error) { return nil, nil }
