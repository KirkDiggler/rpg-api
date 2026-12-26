package session_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	storypb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha2"
	"github.com/KirkDiggler/rpg-api/internal/auth"
	"github.com/KirkDiggler/rpg-api/internal/dungeons"
	"github.com/KirkDiggler/rpg-api/internal/dungeons/dungeonstest"
	"github.com/KirkDiggler/rpg-api/internal/entities"
	characterrepo "github.com/KirkDiggler/rpg-api/internal/repositories/character"
	"github.com/KirkDiggler/rpg-api/internal/sessionworld"
)

// THE PIECES OF A STATUS CROSS THE WIRE (rpg-project#989, slice 6f): a status
// written as pieces (fade out, words, rounds, relocate, fade in) is carried
// out in the order written, and the member's own screen is told each piece as
// its own act. Built on arrest_acceptance_test.go's way of saying a line and
// reading the story, over the toolkit's own small site for it.

const (
	marchSiteFile  = "testdata/marched-to-the-cells.yaml"
	marchSiteKey   = "marched-to-the-cells-walk"
	marchStatusRef = "site:statuses:marched-to-the-cells"
	marchLine      = "march"
	marchCause     = "dnd5e:consequences:relocate"
	marchWordsText = "The guards march you to the cells."
)

func marchSite(t *testing.T) []byte {
	t.Helper()
	raw, err := os.ReadFile(marchSiteFile) //nolint:gosec // repository fixture
	require.NoError(t, err)
	return raw
}

// pieceActs is the acts of a status's pieces in acts, in order: every show
// act, and every relocation of mover.
func pieceActs(acts []*storypb.Act, mover string) []*storypb.Act {
	var out []*storypb.Act
	for _, a := range acts {
		if a.GetShow() != nil || a.GetRelocate().GetMover().GetId() == mover {
			out = append(out, a)
		}
	}
	return out
}

// TestAcceptance_TheMarchIsToldPieceByPiece: alice says the line; her story
// holds the fade out, the words, her own relocation (both ends, the
// relocate's cause, no words of its own) and the fade in, in that order, as
// one run. Bob, seated beside her, is shown no show act. Alice's sheet gains no condition.
func TestAcceptance_TheMarchIsToldPieceByPiece(t *testing.T) {
	const run = "march-run"
	aliceCtx := auth.WithPlayerID(context.Background(), "player-alice")
	bobCtx := auth.WithPlayerID(context.Background(), "player-bob")
	h := newAcceptanceHarness(t)
	for _, c := range []struct{ id, player string }{{"alice", "player-alice"}, {"bob", "player-bob"}} {
		_, err := h.charRepo.Create(aliceCtx, characterrepo.CreateInput{
			Character: &entities.Character{Data: armedFighter(c.id, c.player)},
		})
		require.NoError(t, err)
	}
	dungeon, err := sessionworld.Compile(marchSite(t))
	require.NoError(t, err)
	out := h.launchAtStart(t, run, dungeon.Spec, "alice", "bob")
	require.Empty(t, out.Formed, "precondition: nobody fights")
	before := storedSheetOf(t, h.charRepo, "alice").Statuses

	var bobLive []*storypb.Act
	aliceLive := watchActs(aliceCtx, t, h, run, "alice", func() {
		bobLive = watchActs(bobCtx, t, h, run, "bob", func() {
			_, sayErr := sayTo(t, h, run, "alice", "player-alice", "warden", marchLine)
			require.NoError(t, sayErr, "alice says the line")
		})
	})
	requireNothingRefused(t, aliceLive, "alice")
	requireNothingRefused(t, bobLive, "bob")

	// Test 3: the four pieces, in order, one run.
	mine := pieceActs(storyOf(aliceCtx, t, h.story, run, "alice"), "alice")
	require.Len(t, mine, 4, "four pieces reach alice: %v", mine)
	require.Equal(t, storypb.ShowKind_SHOW_KIND_FADE_OUT, mine[0].GetShow().GetShow())
	require.Equal(t, storypb.ShowKind_SHOW_KIND_WORDS, mine[1].GetShow().GetShow())
	require.Equal(t, marchWordsText, mine[1].GetShow().GetWords())
	r := mine[2].GetRelocate()
	require.NotNil(t, r, "the third piece is her relocation")
	require.Equal(t, storypb.RelocateEnd_RELOCATE_END_BOTH, r.GetEnd())
	require.Equal(t, marchCause, r.GetCause())
	require.NotNil(t, r.GetTo(), "she is set down somewhere")
	require.Empty(t, r.GetWords(), "the relocation has no words of its own")
	require.Equal(t, storypb.ShowKind_SHOW_KIND_FADE_IN, mine[3].GetShow().GetShow())
	pieceIDs := map[string]bool{}
	for _, a := range mine {
		pieceIDs[a.GetId()] = true
	}
	require.Len(t, pieceIDs, 4, "each piece is its own act: four different ids")
	for i, a := range mine {
		require.Equal(t, mine[0].GetAct(), a.GetAct(), "piece %d shares the act tag of the first", i)
		if a.GetShow() != nil {
			require.Equal(t, "alice", a.GetShow().GetMember().GetId(), "piece %d is shown to her", i)
			require.Equal(t, marchStatusRef, a.GetShow().GetCause(), "piece %d is the status's", i)
		}
	}
	require.Empty(t, mine[0].GetShow().GetWords(), "a fade carries no words")
	require.Empty(t, mine[3].GetShow().GetWords(), "a fade carries no words")
	requireCaughtUp(t, aliceLive, storyOf(aliceCtx, t, h.story, run, "alice"), "alice")

	// A second member of the run is shown no show act: a screen is shown to
	// its own member only. (Bob shares alice's view here, so he is told of
	// her move through her; a watcher outside her party, who would be told
	// the leaving end only, is not seated by these helpers.)
	for _, a := range bobLive {
		require.Nil(t, a.GetShow(), "bob is shown no show act")
	}
	require.Len(t, relocationsOf(bobLive, "alice"), 1, "bob is told of her move once")

	require.Equal(t, before, storedSheetOf(t, h.charRepo, "alice").Statuses, "the status holds nothing on her sheet")
}

// TestAcceptance_AMisspelledRegionIsRefusedAtTheSave: the site with the
// status's region misspelled is refused on validate-only and on save at
// statuses.<id>, naming the region, and nothing is stored (the content check
// the same way status_check_test.go asks it).
func TestAcceptance_AMisspelledRegionIsRefusedAtTheSave(t *testing.T) {
	h := newAcceptanceHarness(t)
	projector := dungeonstest.ProjectorFor(h.manager.Manager)
	dir := t.TempDir()
	raw := marchSite(t)
	// The shelf's default is the shipped castle, which plays in any world;
	// the march site is saved in the acceptance world, whose list has its
	// statuses.
	require.NoError(t, os.WriteFile(filepath.Join(dir, dungeons.DefaultKey+".yaml"), madKingRaw(t), 0o600))
	shipped, err := dungeons.NewFileRegistry(dir, projector)
	require.NoError(t, err)
	world, err := os.ReadFile(acceptanceWorldFile)
	require.NoError(t, err)
	require.NoError(t, h.listInWorld(acceptanceWorld, world))
	r, err := dungeons.NewRegistry(&dungeons.RegistryConfig{
		Shipped: shipped, World: dungeonstest.WorldStore(t), Authoring: true, Projector: projector,
		WorldStatuses: worldStatusesOn(h.redis),
	})
	require.NoError(t, err)
	caller := dungeons.Caller{WorldID: acceptanceWorld, PlayerID: dungeonstest.Caller.PlayerID}

	good, err := r.Put(context.Background(), &dungeons.PutInput{
		Caller: caller, Key: marchSiteKey, YAML: raw, ValidateOnly: true,
	})
	require.NoError(t, err)
	require.Empty(t, good.Errors, "control: the site as the toolkit wrote it is taken")

	// The place a relocating status sets its holder down in is the giving's
	// (rpg-project#1932): the compiler checks it is a region of the site.
	const right = "apply_status: { status: marched-to-the-cells, to: speaker, place: region-cells }"
	const wrong = "apply_status: { status: marched-to-the-cells, to: speaker, place: region-celss }"
	bad := []byte(string(raw))
	require.Contains(t, string(bad), right, "precondition: the line is written once")
	bad = []byte(replaceOnce(string(bad), right, wrong))
	for _, validateOnly := range []bool{true, false} {
		res, putErr := r.Put(context.Background(), &dungeons.PutInput{
			Caller: caller, Key: marchSiteKey, YAML: bad, ValidateOnly: validateOnly,
		})
		require.NoErrorf(t, putErr, "validate-only %v: a refusal is an answer, not an error", validateOnly)
		require.Lenf(t, res.Errors, 1, "validate-only %v", validateOnly)
		require.Contains(t, res.Errors[0].Path, "apply_status", "at the giving")
		require.Contains(t, res.Errors[0].Message, "region-celss")
		require.Nil(t, res.Entry)
	}
}

// replaceOnce replaces the first occurrence of from in s with to.
func replaceOnce(s, from, to string) string {
	for i := 0; i+len(from) <= len(s); i++ {
		if s[i:i+len(from)] == from {
			return s[:i] + to + s[i+len(from):]
		}
	}
	return s
}
