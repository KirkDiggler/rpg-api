package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRun_OutThroughASymlinkToAnInputIsRefused(t *testing.T) {
	dir := t.TempDir()
	people := filepath.Join(dir, "people.yaml")
	props := filepath.Join(dir, "props.yaml")
	for _, p := range []string{people, props} {
		raw, err := os.ReadFile(filepath.Join("testdata", filepath.Base(p)[:len(filepath.Base(p))-len(".yaml")]+"-small.yaml"))
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(p, raw, 0o600))
	}

	// Positive first: a distinct -out succeeds.
	require.Equal(t, 0, run([]string{"-people", people, "-props", props, "-identity", identityPeople, "-out", filepath.Join(dir, "out.yaml")}))

	for name, target := range map[string]string{"people": people, "props": props} {
		t.Run(name, func(t *testing.T) {
			link := filepath.Join(dir, "link-to-"+name+".yaml")
			require.NoError(t, os.Symlink(target, link))
			before, err := os.ReadFile(target)
			require.NoError(t, err)

			require.Equal(t, exitUsage, run([]string{"-people", people, "-props", props, "-identity", identityPeople, "-out", link}))

			after, err := os.ReadFile(target)
			require.NoError(t, err)
			require.Equal(t, before, after)
		})
	}
}
