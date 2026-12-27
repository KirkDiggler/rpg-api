package authoringv1alpha1_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"
	"go.uber.org/mock/gomock"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	authoringpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/authoring/v1alpha1"
	"github.com/KirkDiggler/rpg-api/internal/auth"
	"github.com/KirkDiggler/rpg-api/internal/dungeons"
	"github.com/KirkDiggler/rpg-api/internal/dungeons/dungeonstest"
	dungeonsmock "github.com/KirkDiggler/rpg-api/internal/dungeons/mock"
	authoringhandler "github.com/KirkDiggler/rpg-api/internal/handlers/dnd5e/authoring/v1alpha1"
	authoringorch "github.com/KirkDiggler/rpg-api/internal/orchestrators/authoring"
	"github.com/KirkDiggler/rpg-api/internal/orchestrators/worldstatus"
	"github.com/KirkDiggler/rpg-api/internal/repositories/worldstatuses"
	worldstatusesmock "github.com/KirkDiggler/rpg-api/internal/repositories/worldstatuses/mock"
	"github.com/KirkDiggler/rpg-api/internal/worldcontext"
)

const (
	wsWorld = "status-world"
	wsAlice = "alice"
	wsBob   = "bob"
	// wsSite is the suite's one shipped site: the castle kitchen under the
	// default key, naming held (dungeonstest.KitchenNamingStatus), so the
	// suite never compiles the whole castle.
	wsSite    = dungeons.DefaultKey
	wsHeld    = "held"
	wsOwnID   = "sung-to"
	wsOwnText = "# the bard's\nname: Sung to\nchanges:\n  - initiative: 1\nmaintenance:\n  - ends_on: run\nagain: refused\n"
)

var wsCastleFive = []string{"feasted", wsHeld, "marched-to-the-cells", "prayed", "warmed-up"}

// WorldStatusesWireSuite drives the five world-status RPCs through the real
// handler, orchestrator, registry (one small shipped site) and a Redis list.
type WorldStatusesWireSuite struct {
	suite.Suite
	projector dungeons.AtlasProjector
	shipped   *dungeons.FileRegistry
	export    string
	handler   *authoringhandler.Handler
	alice     context.Context
	bob       context.Context
}

func TestWorldStatusesWireSuite(t *testing.T) { suite.Run(t, new(WorldStatusesWireSuite)) }

// SetupSuite boots the one small shipped store once; each test gets fresh
// world stores over it.
func (s *WorldStatusesWireSuite) SetupSuite() {
	s.projector = dungeonstest.Projector(s.T())
	var err error
	s.shipped, err = dungeons.NewFileRegistry(dungeonstest.KitchenNamingStatusDir(s.T(), wsHeld), s.projector)
	s.Require().NoError(err)
	path, err := dungeonstest.CastleExportPath()
	s.Require().NoError(err)
	raw, err := os.ReadFile(path) //nolint:gosec // repository fixture
	s.Require().NoError(err)
	s.export = string(raw)
}

func (s *WorldStatusesWireSuite) SetupTest() {
	statuses := dungeonstest.WorldStatuses(s.T())
	registry, err := dungeons.NewRegistry(&dungeons.RegistryConfig{
		Shipped: s.shipped, World: dungeonstest.WorldStore(s.T()), Authoring: true,
		Projector: s.projector, WorldStatuses: statuses,
	})
	s.Require().NoError(err)
	aOrch, err := authoringorch.New(&authoringorch.Config{Dungeons: registry})
	s.Require().NoError(err)
	wsOrch, err := worldstatus.New(&worldstatus.Config{Statuses: statuses, Sites: registry})
	s.Require().NoError(err)
	s.handler, err = authoringhandler.New(&authoringhandler.HandlerConfig{Orchestrator: aOrch, WorldStatuses: wsOrch})
	s.Require().NoError(err)
	s.alice = inWorld(wsAlice)
	s.bob = inWorld(wsBob)
}

func inWorld(player string) context.Context {
	return worldcontext.With(auth.WithPlayerID(context.Background(), player), worldcontext.Value{WorldID: wsWorld})
}

func (s *WorldStatusesWireSuite) requireCode(err error, want codes.Code) string {
	s.T().Helper()
	s.Require().Error(err)
	st, ok := status.FromError(err)
	s.Require().True(ok, "not a status error: %v", err)
	s.Require().Equal(want, st.Code(), st.Message())
	return st.Message()
}

func (s *WorldStatusesWireSuite) castleExport() string { return s.export }

// No trusted world is FailedPrecondition on every verb, writes and reads.
func (s *WorldStatusesWireSuite) TestEveryVerbNeedsATrustedWorld() {
	noWorld := auth.WithPlayerID(context.Background(), wsAlice)
	_, err := s.handler.ListWorldStatuses(noWorld, &authoringpb.ListWorldStatusesRequest{})
	s.Equal(worldcontext.RequiredMessage, s.requireCode(err, codes.FailedPrecondition))
	_, err = s.handler.PutWorldStatus(noWorld, &authoringpb.PutWorldStatusRequest{Id: wsOwnID, Words: wsOwnText})
	s.requireCode(err, codes.FailedPrecondition)
	_, err = s.handler.DeleteWorldStatus(noWorld, &authoringpb.DeleteWorldStatusRequest{Id: wsOwnID})
	s.requireCode(err, codes.FailedPrecondition)
	_, err = s.handler.ExportWorldStatuses(noWorld, &authoringpb.ExportWorldStatusesRequest{})
	s.requireCode(err, codes.FailedPrecondition)
	_, err = s.handler.ImportWorldStatuses(noWorld, &authoringpb.ImportWorldStatusesRequest{Text: s.castleExport()})
	s.requireCode(err, codes.FailedPrecondition)
}

// An id outside [a-z0-9-] is InvalidArgument, no body.
func (s *WorldStatusesWireSuite) TestAnIDOutsideTheGrammarIsInvalidArgument() {
	_, err := s.handler.PutWorldStatus(s.alice, &authoringpb.PutWorldStatusRequest{Id: "Sung To", Words: wsOwnText})
	s.requireCode(err, codes.InvalidArgument)
	_, err = s.handler.DeleteWorldStatus(s.alice, &authoringpb.DeleteWorldStatusRequest{Id: ""})
	s.requireCode(err, codes.InvalidArgument)
	_, err = s.handler.ExportWorldStatuses(s.alice, &authoringpb.ExportWorldStatusesRequest{Ids: []string{"sung_to"}})
	s.requireCode(err, codes.InvalidArgument)
}

// The castle's export imports into an empty world; the list says which site
// names which; the export reads back as unchanged.
func (s *WorldStatusesWireSuite) TestTheCastlesExportImportsListsAndExports() {
	list, err := s.handler.ListWorldStatuses(s.alice, &authoringpb.ListWorldStatusesRequest{})
	s.Require().NoError(err)
	s.Empty(list.GetStatuses(), "a new world has no statuses")

	check, err := s.handler.ImportWorldStatuses(s.alice, &authoringpb.ImportWorldStatusesRequest{Text: s.castleExport(), ValidateOnly: true})
	s.Require().NoError(err)
	s.Equal(wsCastleFive, check.GetAdded())
	list, err = s.handler.ListWorldStatuses(s.alice, &authoringpb.ListWorldStatusesRequest{})
	s.Require().NoError(err)
	s.Empty(list.GetStatuses(), "validate-only writes nothing")

	imported, err := s.handler.ImportWorldStatuses(s.alice, &authoringpb.ImportWorldStatusesRequest{Text: s.castleExport()})
	s.Require().NoError(err)
	s.Empty(imported.GetErrors())
	s.Equal(wsCastleFive, imported.GetAdded())

	list, err = s.handler.ListWorldStatuses(s.bob, &authoringpb.ListWorldStatusesRequest{})
	s.Require().NoError(err)
	s.Require().Len(list.GetStatuses(), 5)
	for _, st := range list.GetStatuses() {
		s.Equal(wsAlice, st.GetOwner())
		s.NotEmpty(st.GetWords())
		if st.GetId() == wsHeld {
			s.Equal([]string{wsSite}, st.GetNamedBy())
			continue
		}
		s.Empty(st.GetNamedBy(), st.GetId())
	}
	s.Equal("Marched to the cells", list.GetStatuses()[2].GetName())
	s.Equal("# The walk to the cells (rpg-project#989): a fade, the words, five rounds,\n"+
		"# and the cells. Where it sets its holder down is the giving's `place`.\n"+
		"name: Marched to the cells\nwhen_given:\n  - fade_out\n  - words: The guards march you to the cells.\n  - rounds: 5\n  - relocate\n  - fade_in\n",
		list.GetStatuses()[2].GetWords(), "cut from the export as written, with the comment block above its id")

	exported, err := s.handler.ExportWorldStatuses(s.bob, &authoringpb.ExportWorldStatusesRequest{})
	s.Require().NoError(err)
	again, err := s.handler.ImportWorldStatuses(s.bob, &authoringpb.ImportWorldStatusesRequest{Text: exported.GetText()})
	s.Require().NoError(err)
	s.Empty(again.GetErrors())
	s.Equal(wsCastleFive, again.GetUnchanged())

	_, err = s.handler.ExportWorldStatuses(s.alice, &authoringpb.ExportWorldStatusesRequest{Ids: []string{wsHeld, "nowhere"}})
	s.Contains(s.requireCode(err, codes.NotFound), "nowhere")
}

// Words the rules refuse are OK with errors set and no status; the author's
// text is kept as written; another member's entry is PermissionDenied.
func (s *WorldStatusesWireSuite) TestPutAnswersRefusalsAsABodyAndKeepsTheText() {
	refused, err := s.handler.PutWorldStatus(s.alice, &authoringpb.PutWorldStatusRequest{
		Id: wsOwnID, Words: "name: Luckier\nchanges:\n  - luckier: 1\n",
	})
	s.Require().NoError(err, "a refusal is a body")
	s.NotEmpty(refused.GetErrors())
	s.Nil(refused.GetStatus())

	put, err := s.handler.PutWorldStatus(s.alice, &authoringpb.PutWorldStatusRequest{Id: wsOwnID, Words: wsOwnText})
	s.Require().NoError(err)
	s.Empty(put.GetErrors())
	s.Equal(wsOwnText, put.GetStatus().GetWords())
	s.Equal("Sung to", put.GetStatus().GetName())
	list, err := s.handler.ListWorldStatuses(s.alice, &authoringpb.ListWorldStatusesRequest{})
	s.Require().NoError(err)
	s.Equal(wsOwnText, list.GetStatuses()[0].GetWords(), "verbatim, the comment kept")

	_, err = s.handler.PutWorldStatus(s.bob, &authoringpb.PutWorldStatusRequest{Id: wsOwnID, Words: wsOwnText})
	s.requireCode(err, codes.PermissionDenied)
	_, err = s.handler.DeleteWorldStatus(s.bob, &authoringpb.DeleteWorldStatusRequest{Id: wsOwnID})
	s.requireCode(err, codes.PermissionDenied)
}

// A refused import writes nothing yet still says what it would have added
// and left.
func (s *WorldStatusesWireSuite) TestARefusedImportStillSaysWhatItWouldDo() {
	_, err := s.handler.ImportWorldStatuses(s.alice, &authoringpb.ImportWorldStatusesRequest{Text: s.castleExport()})
	s.Require().NoError(err)
	text := "statuses:\n  held:\n    name: Held otherwise\n" +
		"  feasted:  # spaced otherwise, the same words\n    name:   Feasted\n    changes: [{max_hit_points: 2}]\n    when_given:\n      - heal: 2\n    maintenance:\n      - ends_on: run\n    again: refused\n" +
		"  " + wsOwnID + ":\n    name: Sung to\n    changes:\n      - initiative: 1\n    maintenance:\n      - ends_on: run\n    again: refused\n"
	out, err := s.handler.ImportWorldStatuses(s.alice, &authoringpb.ImportWorldStatusesRequest{Text: text})
	s.Require().NoError(err)
	s.Require().Len(out.GetErrors(), 1)
	s.Equal("statuses.held", out.GetErrors()[0].GetPath())
	s.Equal([]string{wsOwnID}, out.GetAdded())
	s.Equal([]string{"feasted"}, out.GetUnchanged())
	list, err := s.handler.ListWorldStatuses(s.alice, &authoringpb.ListWorldStatusesRequest{})
	s.Require().NoError(err)
	s.Len(list.GetStatuses(), 5, "nothing was written")
}

// Delete: a status a site names is FailedPrecondition naming the site; an id
// the list lacks is NotFound; an unnamed own status goes.
func (s *WorldStatusesWireSuite) TestDeleteRefusesANamedStatusAndAnUnknownID() {
	_, err := s.handler.ImportWorldStatuses(s.alice, &authoringpb.ImportWorldStatusesRequest{Text: s.castleExport()})
	s.Require().NoError(err)
	_, err = s.handler.DeleteWorldStatus(s.alice, &authoringpb.DeleteWorldStatusRequest{Id: wsHeld})
	s.Contains(s.requireCode(err, codes.FailedPrecondition), wsSite)
	_, err = s.handler.DeleteWorldStatus(s.alice, &authoringpb.DeleteWorldStatusRequest{Id: wsOwnID})
	s.requireCode(err, codes.NotFound)

	_, err = s.handler.PutWorldStatus(s.alice, &authoringpb.PutWorldStatusRequest{Id: wsOwnID, Words: wsOwnText})
	s.Require().NoError(err)
	_, err = s.handler.DeleteWorldStatus(s.alice, &authoringpb.DeleteWorldStatusRequest{Id: wsOwnID})
	s.Require().NoError(err)
	list, err := s.handler.ListWorldStatuses(s.alice, &authoringpb.ListWorldStatusesRequest{})
	s.Require().NoError(err)
	s.Len(list.GetStatuses(), 5)
}

// A validate-only put answers the status as it would be listed and writes
// nothing.
func (s *WorldStatusesWireSuite) TestAValidateOnlyPutWritesNothing() {
	out, err := s.handler.PutWorldStatus(s.alice, &authoringpb.PutWorldStatusRequest{Id: wsOwnID, Words: wsOwnText, ValidateOnly: true})
	s.Require().NoError(err)
	s.Empty(out.GetErrors())
	s.Equal(wsOwnText, out.GetStatus().GetWords())
	list, err := s.handler.ListWorldStatuses(s.alice, &authoringpb.ListWorldStatusesRequest{})
	s.Require().NoError(err)
	s.Empty(list.GetStatuses(), "validate-only writes nothing")
}

// An import that loses a race in the store (another write landed an id with
// other words between the check and the write) is Aborted: the caller asks
// again and hears the refusal.
func TestImportWorldStatuses_ALostRaceIsAborted(t *testing.T) {
	ctrl := gomock.NewController(t)
	statuses := worldstatusesmock.NewMockRepository(ctrl)
	statuses.EXPECT().GetWorldStatuses(gomock.Any(), wsWorld).Return(map[string]json.RawMessage{}, nil)
	statuses.EXPECT().Import(gomock.Any(), gomock.Any()).
		Return(nil, fmt.Errorf("status %q: %w", wsOwnID, worldstatuses.ErrWrittenOtherwise))
	wsOrch, err := worldstatus.New(&worldstatus.Config{Statuses: statuses, Sites: dungeonsmock.NewMockRegistry(ctrl)})
	require.NoError(t, err)
	aOrch, err := authoringorch.New(&authoringorch.Config{Dungeons: dungeonsmock.NewMockRegistry(ctrl)})
	require.NoError(t, err)
	h, err := authoringhandler.New(&authoringhandler.HandlerConfig{Orchestrator: aOrch, WorldStatuses: wsOrch})
	require.NoError(t, err)

	_, err = h.ImportWorldStatuses(inWorld(wsAlice), &authoringpb.ImportWorldStatusesRequest{
		Text: "statuses:\n  " + wsOwnID + ":\n    name: Sung to\n    changes:\n      - initiative: 1\n    maintenance:\n      - ends_on: run\n    again: refused\n",
	})
	require.Equal(t, codes.Aborted, status.Code(err), "%v", err)
}
