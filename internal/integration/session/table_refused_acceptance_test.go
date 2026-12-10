package session_test

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"

	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/tableplay"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
	"github.com/KirkDiggler/rpg-api/internal/auth"
	sessionorch "github.com/KirkDiggler/rpg-api/internal/orchestrators/session"
	"github.com/KirkDiggler/rpg-api/internal/sessionworld"
)

// rpg-project#1683: a table saved in the old shape does not stop the run's other
// tables from being listed: the list carries it in `refused`, with the session's
// sentence verbatim, and a move at it is refused by name. The far table and its
// guard are a placeholder of ours.

// twoTables is the walk site with a third gambler and a second table for him.
func twoTables(site string) string {
	replace := func(old, repl string) {
		if !strings.Contains(site, old) {
			panic("the walk site no longer says " + old)
		}
		site = strings.Replace(site, old, repl, 1)
	}
	replace("      - {id: off-duty-gambler-2, ref: 'dnd5e:monsters:guard', startingCell: {location: {q: 1, r: 0}}}\n",
		"      - {id: off-duty-gambler-2, ref: 'dnd5e:monsters:guard', startingCell: {location: {q: 1, r: 0}}}\n      - {id: off-duty-gambler-3, ref: 'dnd5e:monsters:guard', startingCell: {location: {q: 2, r: 1}}}\n")
	replace("      off-duty-gambler-2: {faction: off-duty}\n", "      off-duty-gambler-2: {faction: off-duty}\n      off-duty-gambler-3: {faction: off-duty}\n")
	replace("      - {npc: off-duty-gambler-2, purse: \"3 gp\"}\n", "      - {npc: off-duty-gambler-2, purse: \"3 gp\"}\n  - id: far-table\n    name: The far table\n    game: ladys-favor\n    payout: pot\n    stake: \"2 sp\"\n    seats:\n      - {npc: off-duty-gambler-3, purse: \"3 gp\"}\n")

	return site
}

func TestRefused_AnOldTableIsListedAsRefusedBesideAGoodOne(t *testing.T) {
	const run = "refused-run"
	ctx := auth.WithPlayerID(context.Background(), "player-alice")
	h := newAcceptanceHarness(t)
	gamblerWithCoins(ctx, t, h)
	raw, err := os.ReadFile(tableWalkFile)
	require.NoError(t, err)
	dungeon, err := sessionworld.Compile([]byte(twoTables(string(raw))))
	require.NoError(t, err)
	h.launchAtStart(t, run, dungeon.Spec, "alice")

	listed, err := h.handler.ListTables(ctx, &sessionpb.ListTablesRequest{Session: run, Member: "alice"})
	require.NoError(t, err)
	require.Len(t, listed.GetTables(), 2, "positive first: both tables list")
	require.Empty(t, listed.GetRefused(), "and none is refused")

	// the mess hall table as an older server saved it: a real old-shape sitting.
	fixture, err := os.ReadFile(oldRunFixture)
	require.NoError(t, err)
	var old tableplay.SittingData
	require.NoError(t, json.Unmarshal(fixture, &old))
	require.Equal(t, messHallTable, old.Settings.ID)
	repo := sessionorch.NewSessionRepository(h.redis, time.Hour)
	stored, err := repo.GetSession(context.Background(), run)
	require.NoError(t, err)
	require.Len(t, stored.Tables, 2)
	stored.Tables[0] = old
	require.NoError(t, repo.SaveSession(context.Background(), stored))

	const sentence = "This table was saved before the table changed; start a new run to play at it."
	listed, err = h.handler.ListTables(ctx, &sessionpb.ListTablesRequest{Session: run, Member: "alice"})
	require.NoError(t, err, "an old table no longer stops the list")
	require.Len(t, listed.GetTables(), 1, "the good table lists")
	require.Equal(t, "far-table", listed.GetTables()[0].GetId())
	require.Len(t, listed.GetRefused(), 1, "the old one is refused")
	require.Equal(t, messHallTable, listed.GetRefused()[0].GetTableId())
	require.Equal(t, sentence, listed.GetRefused()[0].GetWords(), "the session's sentence, verbatim")

	// the good table plays; a move at the old one is refused by name.
	_, err = h.handler.TableMove(ctx, &sessionpb.TableMoveRequest{Session: run, Member: "alice", TableId: "far-table",
		Move: &sessionpb.TableMoveRequest_Sit{Sit: &sessionpb.TableSit{}}})
	require.NoError(t, err, "the good table plays")
	_, err = h.handler.TableMove(ctx, &sessionpb.TableMoveRequest{Session: run, Member: "alice", TableId: messHallTable,
		Move: &sessionpb.TableMoveRequest_Sit{Sit: &sessionpb.TableSit{}}})
	refusedAs(t, "a move at the old table", err, codes.FailedPrecondition, sentence)
}
