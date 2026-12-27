package worldstatus_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"

	"github.com/KirkDiggler/rpg-api/internal/dungeons"
	"github.com/KirkDiggler/rpg-api/internal/dungeons/dungeonstest"
	"github.com/KirkDiggler/rpg-api/internal/orchestrators/worldstatus"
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
	sites, err := dungeons.NewRegistry(&dungeons.RegistryConfig{
		Shipped: s.shipped, World: dungeonstest.WorldStore(s.T()), Authoring: true,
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
	s.Equal("statuses:\n  "+ownStatus+":\n"+indent(written), string(exported.Text))

	text := "statuses:\n  # the bard's\n  " + ownStatus + ":\n" + indent(written) + "\n  # the next one\n  " + held + ":\n" +
		"      name: Held\n      changes:\n        - cannot: [move]   # flow kept\n      maintenance:\n        - ends_on: run\n      again: refused\n"
	imported, err := s.orch.Import(s.ctx, &worldstatus.ImportInput{Caller: dungeons.Caller{WorldID: otherWorld, PlayerID: bob}, Text: []byte(text)})
	s.Require().NoError(err)
	s.Require().Empty(imported.Errors)
	listed, err := s.orch.List(s.ctx, &worldstatus.ListInput{Caller: dungeons.Caller{WorldID: otherWorld, PlayerID: bob}})
	s.Require().NoError(err)
	s.Require().Len(listed.Statuses, 2)
	s.Equal("name: Held\nchanges:\n  - cannot: [move]   # flow kept\nmaintenance:\n  - ends_on: run\nagain: refused\n",
		listed.Statuses[0].Words, "cut verbatim and dedented")
	s.Equal(written, listed.Statuses[1].Words, "the next id's comment is its own, not this entry's")
}

// An id a request names outside [a-z0-9-] is refused before anything is read.
func (s *OrchestratorSuite) TestAnIDOutsideTheGrammarIsRefused() {
	for _, id := range []string{"", "Sung-To", "sung_to", "sung to"} {
		_, err := s.orch.Put(s.ctx, &worldstatus.PutInput{Caller: asAlice, ID: id, Words: []byte(ownWords)})
		s.Require().ErrorIs(err, worldstatus.ErrInvalidID, id)
		_, err = s.orch.Delete(s.ctx, &worldstatus.DeleteInput{Caller: asAlice, ID: id})
		s.Require().ErrorIs(err, worldstatus.ErrInvalidID, id)
		_, err = s.orch.Export(s.ctx, &worldstatus.ExportInput{Caller: asAlice, IDs: []string{id}})
		s.Require().ErrorIs(err, worldstatus.ErrInvalidID, id)
	}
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
