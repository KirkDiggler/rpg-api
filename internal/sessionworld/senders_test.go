package sessionworld_test

import (
	"os"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/encounter"
	tkdungeonspec "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/encounter/dungeonspec"
	sdk "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/session"

	"github.com/KirkDiggler/rpg-api/internal/sessionworld"
)

const tableListSite = "testdata/table-list-site.yaml"

func readTableListSite(t *testing.T) []byte {
	t.Helper()
	raw, err := os.ReadFile(tableListSite)
	require.NoError(t, err)

	return raw
}

// A site whose list states the table as its sender loads through the API's own
// entry points, and is refused by a load that was given no senders: the proof
// the senders are what let it through.
func TestASiteWithATableListLoadsWithTheSessionsSenders(t *testing.T) {
	raw := readTableListSite(t)

	d, err := sessionworld.Compile(raw)
	require.NoError(t, err, "positive first: Compile loads the site with the session's senders")
	require.NotNil(t, d.Spec)

	_, err = sessionworld.Load(raw)
	require.NoError(t, err)

	_, err = tkdungeonspec.Load(raw)
	require.Error(t, err, "a load with no senders refuses the same file")
}

func TestASiteWithATableListIsReadBackInTheTablesWords(t *testing.T) {
	raw := readTableListSite(t)

	rb, err := sessionworld.ReadBack(raw)
	require.NoError(t, err, "positive first: the read-back is given the session's senders")
	require.NotEmpty(t, rb.Text())
}

// The machine words serve the table's moments beside the world's: the six
// moments with their sender and a standing step, the world's with neither.
func TestMachineWordsServeTheTablesMomentsWithTheirSender(t *testing.T) {
	words, err := sessionworld.MachineWords()
	require.NoError(t, err)

	var world int
	table := map[string]bool{}
	for _, b := range words.Beats {
		switch b.Sender {
		case "":
			world++
			require.False(t, b.StepStands, "the world's moment %q never stands", b.Word)
		case "table":
			table[b.Word] = true
			require.True(t, b.StepStands, "the table's moment %q lets his step stand", b.Word)
		}
	}
	require.Positive(t, world, "positive first: the world's beats are served with no sender")
	for _, word := range []string{"dealing", "dealt", "rolled", "table-turn", "caught", "sat"} {
		require.True(t, table[word], "the table's moment %q is served", word)
	}
	require.Len(t, table, 6)
}

// The vocabulary senders only name moments: a load, a read-back or a row check
// that was handed them would judge nothing and refuse by reason. The call sites
// take the real factory (the tests above load, read back and Put a `from: table`
// site), and a load given the vocabulary senders instead refuses the same file.
func TestTheVocabularySendersAreNotWhatASiteIsLoadedWith(t *testing.T) {
	raw := readTableListSite(t)
	_, err := sessionworld.Load(raw)
	require.NoError(t, err, "positive first: the site loads with the real factory")

	_, err = tkdungeonspec.LoadWith(&tkdungeonspec.LoadInput{Raw: raw, SendersFor: func([]tkdungeonspec.CompiledGameTable) ([]encounter.Sender, error) {
		return sdk.VocabularySenders()
	}})
	require.Error(t, err, "a load given the vocabulary senders cannot judge the table's rows")
	require.Contains(t, err.Error(), "does not judge rows")
}
