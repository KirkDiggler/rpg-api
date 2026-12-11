package session_test

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	sdk "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/session"

	"github.com/KirkDiggler/rpg-api/internal/auth"
	"github.com/KirkDiggler/rpg-api/internal/sessionworld"
)

// THE GATE, THROUGH A RUN (session v0.276.13, which checks a status a game gives at
// launch). A site whose status is written with a word the rules hold back from sites
// (`turns_halve_when_given`, an example held-back word that moves to another when it is released) is still not refused at site compile, but a run from it is
// REFUSED AT LAUNCH with the gate's own sentence, so the held-back ending is never
// live. (Before session v0.276.13 the run launched and the giving was refused
// silently, with the table's fixed reason.)

func heldBackEnding(site string) string {
	site = contestSite(site)
	return strings.Replace(site, "    maintenance: [ { ends_on: rest } ]\n", "    maintenance: [ { turns_halve_when_given: other } ]\n", 1)
}

func TestStatusGate_AHeldBackWordInASiteIsRefusedAtLaunchWithTheGatesReason(t *testing.T) {
	// positive first: the same site with a released ending compiles and launches.
	s := seatedCheatScene(t, "gate-released-run", contestSite, bystander)
	require.NotNil(t, s.read("alice"), "the released site launched and a table is read")

	// the held-back site is accepted by site compile (the gate is not there at this pin).
	dungeon, err := sessionworld.Compile([]byte(heldBackEnding(readCheatSite(t))))
	require.NoError(t, err)

	// and refused at launch, with the gate's sentence and the status it was written on.
	h := newAcceptanceHarness(t)
	gamblerWithCoins(auth.WithPlayerID(context.Background(), "player-alice"), t, h)
	_, err = h.manager.Manager.Launch(context.Background(), &sdk.LaunchInput{
		Session: "gate-held-run", Dungeon: dungeon.Spec, Party: []string{"alice"},
	})
	require.Error(t, err)
	require.Contains(t, err.Error(), `status "tipsy"`)
	require.Contains(t, err.Error(), `"turns_halve_when_given" is built in the rules and not yet released to sites`)
}

// readCheatSite is the cheat site's text.
func readCheatSite(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile(cheatSiteFile)
	require.NoError(t, err)

	return string(raw)
}
