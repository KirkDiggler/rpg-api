package session_test

import (
	"context"
	"os"
	"testing"

	"github.com/stretchr/testify/require"

	sdk "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/session"

	"github.com/KirkDiggler/rpg-api/internal/auth"
	"github.com/KirkDiggler/rpg-api/internal/sessionworld"
)

// THE GATE, WHERE A STATUS IS WRITTEN (rpg-project#1932). A site names a
// status and writes none of its words, so a word the rules hold back from
// authors (`turns_halve_when_given`, an example held-back word that moves to
// another when it is released) can be written only on a world's list, and
// the server's write of a world entry refuses it there with the gate's own
// sentence (status.CheckWorld): the held-back ending never reaches a run.

// gateHeldWorld is a world whose own tipsy is written with the held-back word.
const gateHeldWorld = "gate-held-world"

func TestStatusGate_AHeldBackWordInAWorldEntryIsRefusedWhereItIsWritten(t *testing.T) {
	// positive first: the site naming tipsy launches in a world whose tipsy
	// is written with a released ending.
	s := seatedCheatScene(t, "gate-released-run", contestSite, bystander)
	require.NotNil(t, s.read("alice"), "the released site launched and a table is read")

	// the held-back entry is refused at the write, with the gate's sentence
	// and the status it was written on, and nothing is written.
	h := newAcceptanceHarness(t)
	err := h.listInWorld(gateHeldWorld, []byte("statuses:\n  tipsy:\n    name: Tipsy (placeholder)\n    maintenance: [ { turns_halve_when_given: other } ]\n"))
	require.Error(t, err)
	require.Contains(t, err.Error(), `"tipsy"`)
	require.Contains(t, err.Error(), `"turns_halve_when_given" is built in the rules and not yet released to sites`)
	list, err := worldStatusesOn(h.redis).GetWorldStatuses(context.Background(), gateHeldWorld)
	require.NoError(t, err)
	require.NotContains(t, list, "tipsy", "nothing was written")

	// so the site naming tipsy is refused at launch in that world: the world
	// has no tipsy.
	dungeon, err := sessionworld.Compile([]byte(contestSite(readCheatSite(t))))
	require.NoError(t, err)
	gamblerWithCoins(auth.WithPlayerID(context.Background(), "player-alice"), t, h)
	_, err = h.manager.Manager.Launch(context.Background(), &sdk.LaunchInput{
		Session: "gate-held-run", World: gateHeldWorld, Dungeon: dungeon.Spec, Party: []string{"alice"},
	})
	require.ErrorIs(t, err, sdk.ErrNotOnWorldList)
	require.Contains(t, err.Error(), `"tipsy"`)
}

// readCheatSite is the cheat site's text.
func readCheatSite(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile(cheatSiteFile)
	require.NoError(t, err)

	return string(raw)
}
