package dungeons_test

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/KirkDiggler/rpg-api/internal/dungeons"
	"github.com/KirkDiggler/rpg-api/internal/dungeons/dungeonstest"
)

const tableListSiteFile = "../sessionworld/testdata/table-list-site.yaml"

// tableListSiteKey is the key the fixture's own `key:` line names.
const tableListSiteKey = "table-list-site"

// A site whose list states the table as its sender is saved and read back
// through the registry's own entry points: both the compile and the read-back
// are given the session's senders, so the read-back says the table's rows.
func TestPutTakesASiteWithATableListAndReadsItBackInTheTablesWords(t *testing.T) {
	raw, err := os.ReadFile(tableListSiteFile)
	require.NoError(t, err)
	ctx := context.Background()
	r := joinShelf(t, dungeonstest.WorldStore(t), true)

	out, err := r.Put(ctx, &dungeons.PutInput{Caller: alice, Key: tableListSiteKey, YAML: raw, ValidateOnly: true})
	require.NoError(t, err)
	require.Empty(t, out.Errors, "positive first: the site is accepted")
	require.NotNil(t, out.ReadBack, "and the read-back was made: it was given the senders")

	var said bool
	for _, st := range out.ReadBack.Statements() {
		said = said || strings.Contains(st.Sentence, "keep")
	}
	require.True(t, said, "a statement says the table's row in the table's words")

	saved, err := r.Put(ctx, &dungeons.PutInput{Caller: alice, Key: tableListSiteKey, YAML: raw})
	require.NoError(t, err)
	require.Empty(t, saved.Errors)
	require.NotNil(t, saved.Entry, "the save stored the site")
}
