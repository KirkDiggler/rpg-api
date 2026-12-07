package dungeons_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/encounter/dungeonspec"

	"github.com/KirkDiggler/rpg-api/internal/dungeons/dungeonstest"
)

// encounterModule is the toolkit module whose dungeonspec testdata holds the
// castle its route tests play.
const encounterModule = "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/encounter"

// TestCastleCopiesAgree is THE QA CASTLE, ONE CASTLE (rpg-project#639): the
// shipped the-mad-king and the toolkit's castle — the copy the toolkit's
// `TestMadKingScript*` route tests play, read from the encounter module this
// one pins — are the same castle. A content change lands in the toolkit's copy
// first, under its tests, and is copied here; a shipped file that drifts from
// what was tested fails here.
//
// SAME CASTLE MEANS SAME COMPILED CASTLE, content hash and all
// (rpg-project#1025). The shipped file writes the lines several creatures say
// alike once, under `conversations:`, where the toolkit's copy writes each
// carrier's copy out; both compile to the same world, so the documents are
// compared as the engine runs them, not as they are written.
func TestCastleCopiesAgree(t *testing.T) {
	out, err := exec.CommandContext(context.Background(), "go", "list", "-m", "-f", "{{.Dir}}", encounterModule).Output()
	require.NoError(t, err, "the encounter module is pinned")
	toolkit, err := os.ReadFile(filepath.Join(strings.TrimSpace(string(out)),
		"dungeonspec", "testdata", "world-builder-v4-castle.yaml"))
	require.NoError(t, err)
	shipped, err := os.ReadFile(filepath.Join(dungeonstest.ContentDir(t), "the-mad-king.yaml"))
	require.NoError(t, err)

	want, err := dungeonspec.Load(toolkit)
	require.NoError(t, err, "the toolkit's castle compiles")
	got, err := dungeonspec.Load(shipped)
	require.NoError(t, err, "content/the-mad-king.yaml compiles")
	// Both copies can agree and still accidentally soften the guard's hint.
	t.Run("gate-1 shouts the friends-inside hint", func(t *testing.T) {
		for _, monster := range got.Monsters {
			if monster.ID != "gate-1" {
				continue
			}
			for _, option := range monster.Options {
				if option.ID == "friends-inside" {
					require.NotEmpty(t, option.Success)
					for _, reply := range option.Success {
						require.Equal(t, "shout", reply.Loudness)
					}
					return
				}
			}
		}
		t.Fatal("the shipped gate-1 must offer friends-inside")
	})
	require.Equal(t, want, got, "content/the-mad-king.yaml compiles to the toolkit's castle")
	wantHash, err := want.ContentHash()
	require.NoError(t, err)
	gotHash, err := got.ContentHash()
	require.NoError(t, err)
	require.Equal(t, wantHash, gotHash, "content/the-mad-king.yaml has the toolkit's castle's content hash")
}
