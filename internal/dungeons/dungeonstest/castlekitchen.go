package dungeonstest

import (
	"bytes"
	"path/filepath"
	"testing"

	"github.com/KirkDiggler/rpg-api/internal/dungeons"
)

// CastleKitchenKey is the castle kitchen's own `key:` line. The kitchen left
// the shelf when the castle absorbed it (rpg-project#611); its file stays as
// test content, the one dungeon whose creatures' numbers are authored
// templates (rpg-project#555), under internal/dungeons/testdata.
const CastleKitchenKey = "castle-kitchen"

// CastleKitchenYAML is the kitchen, read from the shared fixture directory.
func CastleKitchenYAML(t testing.TB) []byte {
	t.Helper()
	return roomFixture(t, CastleKitchenKey)
}

// StageCastleKitchen writes the kitchen into dir, a scratch content
// directory, so a registry over dir serves it as a shipped reference, and
// returns the bytes it wrote. A suite about what a reference refuses stages
// it before building its registry.
func StageCastleKitchen(t testing.TB, dir string) []byte {
	t.Helper()

	raw := CastleKitchenYAML(t)
	writeFile(t, filepath.Join(dir, CastleKitchenKey+".yaml"), raw)

	return raw
}

// KitchenNamingStatus is the castle kitchen under the default key with a
// plain line on its first cook that gives status: one small site that names
// one world status, for a test about which sites name a status, sized so it
// need not compile the whole castle.
func KitchenNamingStatus(t testing.TB, status string) []byte {
	t.Helper()

	raw := AsKey(t, CastleKitchenYAML(t), CastleKitchenKey, dungeons.DefaultKey)
	cook := []byte("      cook-1: {faction: kitchen}\n")
	if bytes.Count(raw, cook) != 1 {
		t.Fatalf("dungeonstest: the kitchen's first cook is not where KitchenNamingStatus expects it")
	}
	return bytes.Replace(raw, cook, []byte(`      cook-1:
        faction: kitchen
        options:
          - id: help
            say: (lend a hand with the pies)
            success:
              - say: Bless you. Here, eat.
                apply_status: { status: `+status+`, to: speaker }
`), 1)
}

// KitchenNamingStatusDir is a scratch content directory holding only
// KitchenNamingStatus, a shipped store a registry boots over in a blink.
func KitchenNamingStatusDir(t testing.TB, status string) string {
	t.Helper()

	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, dungeons.DefaultKey+".yaml"), KitchenNamingStatus(t, status))
	return dir
}
