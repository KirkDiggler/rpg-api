package dungeons

import (
	"os"
	"testing"

	"github.com/stretchr/testify/require"
)

// activationReadBack places a refused activation in the file, so it too is
// given the session's senders: a site that states the table as a list's sender
// reads back, and a read-back with no senders would refuse it (nil).
func TestActivationReadBackIsGivenTheSessionsSenders(t *testing.T) {
	raw, err := os.ReadFile("../sessionworld/testdata/table-list-site.yaml")
	require.NoError(t, err)
	require.NotNil(t, activationReadBack(raw), "positive first: the site reads back with the senders")
	require.Nil(t, activationReadBack([]byte("version: 5\nnot: a site\n")), "and a file that is no site yields none")
}
