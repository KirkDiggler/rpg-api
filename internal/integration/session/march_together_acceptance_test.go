package session_test

import (
	"context"
	"os"
	"testing"

	"github.com/stretchr/testify/require"

	storypb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha2"
	"github.com/KirkDiggler/rpg-api/internal/auth"
	"github.com/KirkDiggler/rpg-api/internal/entities"
	characterrepo "github.com/KirkDiggler/rpg-api/internal/repositories/character"
	"github.com/KirkDiggler/rpg-api/internal/sessionworld"
)

// A MARCH OF SEVERAL IS TOLD TOGETHER, OVER THE WIRE (rpg-project#989, slice
// 7j): one line gives a status to two players at once, and the pieces are told
// together: everyone fades out and is shown the words, then everyone is set
// down, then everyone fades in. Built on status_pieces_acceptance_test.go
// (two players seated, one line said, each one's story read) over
// held-then-marched.yaml's `march-all` line.

const marchAllLine = "march-all"

// TestAcceptance_AMarchOfSeveralIsToldTogether: alice and bob stand by the
// warden and alice says march-all. For each of them, their own fade out and
// words come before any relocation they receive (their own or the other's),
// their own relocation has both ends, and their own fade in comes after their
// own relocation; the four pieces of each share the tag of the verb that said
// the line and are four different acts.
func TestAcceptance_AMarchOfSeveralIsToldTogether(t *testing.T) {
	const run = "march-together-run"
	aliceCtx := auth.WithPlayerID(context.Background(), "player-alice")
	bobCtx := auth.WithPlayerID(context.Background(), "player-bob")
	h := newAcceptanceHarness(t)
	for _, c := range []struct{ id, player string }{{"alice", "player-alice"}, {"bob", "player-bob"}} {
		_, err := h.charRepo.Create(aliceCtx, characterrepo.CreateInput{
			Character: &entities.Character{Data: armedFighter(c.id, c.player)},
		})
		require.NoError(t, err)
	}
	raw, err := os.ReadFile(heldMarchedSiteFile) //nolint:gosec // repository fixture
	require.NoError(t, err)
	dungeon, err := sessionworld.Compile(raw)
	require.NoError(t, err)
	out := h.launchAtStart(t, run, dungeon.Spec, "alice", "bob")
	require.Empty(t, out.Formed, "precondition: nobody fights")

	var bobLive []*storypb.Act
	aliceLive := watchActs(aliceCtx, t, h, run, "alice", func() {
		bobLive = watchActs(bobCtx, t, h, run, "bob", func() {
			_, sayErr := sayTo(t, h, run, "alice", "player-alice", "warden", marchAllLine)
			require.NoError(t, sayErr, "alice says the line")
		})
	})
	requireNothingRefused(t, aliceLive, "alice")
	requireNothingRefused(t, bobLive, "bob")

	for _, who := range []struct {
		id  string
		ctx context.Context
	}{{"alice", aliceCtx}, {"bob", bobCtx}} {
		story := storyOf(who.ctx, t, h.story, run, who.id)
		var fadeOut, words, fadeIn, own *storypb.Act
		var fadeOuts, wordses, fadeIns int
		firstRelocate, ownAt, fadeInAt, lastOfOwnBefore := -1, -1, -1, -1
		for i, a := range story {
			if s := a.GetShow(); s != nil && s.GetMember().GetId() == who.id {
				switch s.GetShow() {
				case storypb.ShowKind_SHOW_KIND_FADE_OUT:
					fadeOuts++
					fadeOut = a
					lastOfOwnBefore = max(lastOfOwnBefore, i)
				case storypb.ShowKind_SHOW_KIND_WORDS:
					wordses++
					words = a
					lastOfOwnBefore = max(lastOfOwnBefore, i)
				case storypb.ShowKind_SHOW_KIND_FADE_IN:
					fadeIns++
					fadeIn = a
					fadeInAt = i
				}
			}
			if r := a.GetRelocate(); r != nil {
				if firstRelocate < 0 {
					firstRelocate = i
				}
				if r.GetMover().GetId() == who.id {
					own = a
					ownAt = i
				}
			}
		}
		require.Equal(t, 1, fadeOuts, "%s receives one fade out of their own", who.id)
		require.Equal(t, 1, wordses, "%s receives one words of their own", who.id)
		require.Equal(t, 1, fadeIns, "%s receives one fade in of their own", who.id)
		require.NotNil(t, own, "%s receives their own relocation", who.id)
		require.GreaterOrEqual(t, firstRelocate, 0)
		require.Less(t, lastOfOwnBefore, firstRelocate,
			"%s: their fade out and words come before any relocation they receive, their own or the other's", who.id)
		require.Equal(t, storypb.RelocateEnd_RELOCATE_END_BOTH, own.GetRelocate().GetEnd(), "%s is set down, both ends", who.id)
		require.Greater(t, fadeInAt, ownAt, "%s fades in after their own set down", who.id)

		pieces := []*storypb.Act{fadeOut, words, own, fadeIn}
		ids := map[string]bool{}
		for _, a := range pieces {
			ids[a.GetId()] = true
			require.Equal(t, fadeOut.GetAct(), a.GetAct(), "%s: the four pieces share one act tag", who.id)
		}
		require.Len(t, ids, 4, "%s: four different ids", who.id)
		require.NotEmpty(t, fadeOut.GetAct(), "%s: the tag is the verb that said the line", who.id)
	}
}
