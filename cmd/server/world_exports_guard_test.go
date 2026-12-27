package main

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// worldExportsPackage is the package that embeds world-list exports for the
// seed tool.
const worldExportsPackage = "github.com/KirkDiggler/rpg-api/world-exports"

// TestTheServerNeverReadsAWorldExport: the game ships no statuses
// (rpg-project#1932). A world's list is filled by an import, so the server
// binary must never come to depend on the package that embeds the exports;
// only the seed tool does.
func TestTheServerNeverReadsAWorldExport(t *testing.T) {
	out, err := exec.CommandContext(t.Context(), "go", "list", "-deps", "-f", "{{.ImportPath}}", ".").Output() //nolint:gosec // fixed arguments
	require.NoError(t, err)
	deps := strings.Fields(string(out))
	require.NotEmpty(t, deps)
	require.NotContains(t, deps, worldExportsPackage)
}
