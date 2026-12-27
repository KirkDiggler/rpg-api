package dungeonstest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"runtime"

	"gopkg.in/yaml.v3"

	"github.com/KirkDiggler/rpg-api/internal/repositories/worldstatuses"
)

// CastleExportFile is the castle's five world statuses as the repository
// ships their export, relative to the repository root.
const CastleExportFile = "world-exports/the-mad-king.statuses.yaml"

// CastleExportPath is CastleExportFile's absolute path, found from this
// source file's place in the repository, so a test that changed its working
// directory still finds it.
func CastleExportPath() (string, error) {
	_, self, _, ok := runtime.Caller(0)
	if !ok {
		return "", errors.New("dungeonstest: cannot find its own source file")
	}
	return filepath.Join(filepath.Dir(self), "..", "..", "..", CastleExportFile), nil
}

// CastleImported is list as every world reads after the castle's export was
// imported into it: GetWorldStatuses answers the export's five plus the
// world's own entries. It is a TEST DOUBLE standing in for the one import a
// world makes before it plays the castle (the dev stack's is
// `make import-world-statuses`), so a test about something else can launch
// or save the castle in any world. Every write goes to list unchanged. A test
// about an empty world uses list itself. It panics on an export it cannot
// read: a broken fixture, not a test's subject.
func CastleImported(list worldstatuses.Repository) worldstatuses.Repository {
	path, err := CastleExportPath()
	if err != nil {
		panic(fmt.Sprintf("dungeonstest: the castle's export: %v", err))
	}
	raw, err := os.ReadFile(path) //nolint:gosec // the repository's own fixture
	if err != nil {
		panic(fmt.Sprintf("dungeonstest: the castle's export: %v", err))
	}
	var text struct {
		Statuses map[string]any `yaml:"statuses"`
	}
	if err := yaml.Unmarshal(raw, &text); err != nil {
		panic(fmt.Sprintf("dungeonstest: the castle's export: %v", err))
	}
	words := make(map[string]json.RawMessage, len(text.Statuses))
	for id, w := range text.Statuses {
		b, err := json.Marshal(w)
		if err != nil {
			panic(fmt.Sprintf("dungeonstest: the castle's export: %s: %v", id, err))
		}
		words[id] = b
	}
	return castleImported{Repository: list, castle: words}
}

type castleImported struct {
	worldstatuses.Repository
	castle map[string]json.RawMessage
}

func (c castleImported) GetWorldStatuses(ctx context.Context, world string) (map[string]json.RawMessage, error) {
	own, err := c.Repository.GetWorldStatuses(ctx, world)
	if err != nil {
		return nil, err
	}
	out := maps.Clone(c.castle)
	maps.Copy(out, own)
	return out, nil
}
