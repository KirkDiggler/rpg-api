package sessionworld_test

import (
	"os"
	"testing"

	"github.com/stretchr/testify/require"

	tkdungeonspec "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/encounter/dungeonspec"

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

// The world's beats are served with no sender and none that stands. (The
// table's own moments are served beside them once the session offers its
// senders with no site: SendersFor of no tables builds none, so a studio that
// wants them needs the session's helper; see the PR.)
func TestMachineWordsServeTheWorldsBeatsWithNoSender(t *testing.T) {
	words, err := sessionworld.MachineWords()
	require.NoError(t, err)
	require.NotEmpty(t, words.Beats, "positive first: the beats are served")
	for _, b := range words.Beats {
		if b.Sender != "" {
			continue
		}
		require.False(t, b.StepStands, "the world's moment %q never stands", b.Word)
	}
}
