package session_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	sdk "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/session"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
	pb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/v1alpha1"
	"github.com/KirkDiggler/rpg-api/internal/auth"
	"github.com/KirkDiggler/rpg-api/internal/entities"
	sessionorch "github.com/KirkDiggler/rpg-api/internal/orchestrators/session"
	characterrepo "github.com/KirkDiggler/rpg-api/internal/repositories/character"
	"github.com/KirkDiggler/rpg-api/internal/sessionworld"
)

const (
	lootedCloakRun    = "lieutenants-cloak-run"
	lootedCloakPlayer = "player-alice"
	sessionModule     = "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/session"
)

// TestAcceptance_ALootedAuthoredItemIsOneRowOnTheOneInventory (rpg-project#1448):
// alice loots an authored cloak from a downed lieutenant and reads her
// character. The site is the session module's own small test site, read from
// the pinned module as test data (no site of this repository has an authored
// item): one lieutenant carrying one custom cloak.
func TestAcceptance_ALootedAuthoredItemIsOneRowOnTheOneInventory(t *testing.T) {
	out, err := exec.CommandContext(context.Background(), "go", "list", "-m", "-f", "{{.Dir}}", sessionModule).Output()
	require.NoError(t, err, "the session module is pinned")
	raw, err := os.ReadFile(filepath.Join(strings.TrimSpace(string(out)), "testdata", "lieutenants-cloak-walk.yaml"))
	require.NoError(t, err)
	dungeon, err := sessionworld.Compile(raw)
	require.NoError(t, err)

	h := newAcceptanceHarness(t)
	ctx := auth.WithPlayerID(context.Background(), lootedCloakPlayer)
	_, err = h.charRepo.Create(ctx, characterrepo.CreateInput{
		Character: &entities.Character{Data: armedFighter("alice", lootedCloakPlayer)},
	})
	require.NoError(t, err)
	// Launched under its site key, as the lobby launches a served site: the
	// copy a loot makes is stamped with the key and the site's version.
	_, err = h.manager.Manager.Launch(context.Background(), &sdk.LaunchInput{
		Session: lootedCloakRun, Dungeon: dungeon.Spec, DungeonKey: "lieutenants-cloak-walk", Party: []string{"alice"},
	})
	require.NoError(t, err)

	// The lieutenant is down (fixture state standing in for the fight, as the
	// holdings scenes do), and the fight the launch formed is ended.
	sessions := sessionorch.NewSessionRepository(h.redis, time.Hour)
	stored, err := sessions.GetSession(context.Background(), lootedCloakRun)
	require.NoError(t, err)
	require.NotEmpty(t, stored.NPCs, "the site spawned its lieutenant")
	for i := range stored.NPCs {
		stored.NPCs[i].HitPoints = 0
	}
	require.NoError(t, sessions.SaveSession(context.Background(), stored))
	_, err = h.handler.Dissolve(ctx, &sessionpb.DissolveRequest{
		Session: lootedCloakRun, Member: "alice", Cause: sessionpb.DissolveKind_DISSOLVE_KIND_BY_DECISION,
	})
	require.NoError(t, err)

	_, err = h.handler.Loot(ctx, &sessionpb.LootRequest{
		Session: lootedCloakRun, Member: "alice", Target: "guard", Range: 4,
	})
	require.NoError(t, err, "alice loots the lieutenant")

	// Her saved sheet has ONE inventory list, and the cloak is one row of it.
	var authored int
	for _, row := range storedSheetOf(t, h.charRepo, "alice").Inventory {
		if row.Authored != nil {
			authored++
			require.Equal(t, "Lieutenant's cloak", row.Authored.Description.Name)
			require.Empty(t, row.ID, "an authored row names no rulebook id")
		}
	}
	require.Equal(t, 1, authored, "the looted cloak is on her one inventory list, once")

	// And the server says it once, with its id, a count of one and its name.
	doors := newCharacterCreationHandler(t, h)
	inventory, err := doors.GetCharacterInventory(ctx, &pb.GetCharacterInventoryRequest{CharacterId: "alice"})
	require.NoError(t, err)
	require.NotEmpty(t, inventory.GetInventory(), "alice's inventory is read")
	var cloaks int
	for _, item := range inventory.GetInventory() {
		require.NotEmpty(t, item.GetItemId(), "no item is sent with an empty id")
		require.Positive(t, item.GetQuantity(), "no item is sent with a count of zero")
		if item.GetCustomName() == "Lieutenant's cloak" {
			cloaks++
			require.Equal(t, int32(1), item.GetQuantity())
		}
	}
	require.Equal(t, 1, cloaks, "the looted cloak is said once")
}
