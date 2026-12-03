package session_test

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	sdk "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/session"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
	storypb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha2"
	"github.com/KirkDiggler/rpg-api/internal/auth"
	"github.com/KirkDiggler/rpg-api/internal/entities"
	sessionorch "github.com/KirkDiggler/rpg-api/internal/orchestrators/session"
	characterrepo "github.com/KirkDiggler/rpg-api/internal/repositories/character"
	"github.com/KirkDiggler/rpg-api/internal/sessionworld"
)

const (
	lootSite = "lieutenants-cloak-walk"
	lootRun  = "a-looted-thing-run"
)

// lootScene is the session module's own lieutenant's-cloak site, read as test
// data and changed in the test (not a new file) so the lieutenant holds a
// holdable brass key from the first moment, launched for alice and bob. Alice
// fells him with one decided blow through the Attack RPC and bob stands by.
type lootScene struct {
	t *testing.T
	h *acceptanceHarness
}

func holdsTheKey() []string {
	return []string{
		"    items: []\n",
		"    items:\n      - id: brass-key\n        kind: prop\n        assetRef: dnd5e:props:dark-fortress:altar_01\n        label: Brass key\n        transform: {x: 0, y: 0, z: 6, rotationY: 0}\n",
		"    propDeclarations: {}\n",
		"    propDeclarations:\n      brass-key:\n        blocksMovement: false\n        blocksLineOfSight: false\n        footprint: {width: 0.3, depth: 0.3, offsetX: 0, offsetZ: 0}\n",
		"    doorBindings:\n      gate-wall-door: {}\n",
		"    propBindings:\n      brass-key:\n        holdable: true\n    doorBindings:\n      gate-wall-door: {}\n",
		"        equipment: [lieutenants-cloak]\n",
		"        equipment: [lieutenants-cloak]\n        holds: [brass-key]\n",
	}
}

// newLootScene launches the site (with the pairs applied) and fells the
// lieutenant: his hit points are set to one (fixture state standing in for a
// fight the scene is not about, as the holdings scenes do), then alice's Attack
// lands as a decided critical hit.
func newLootScene(t *testing.T, pairs ...string) *lootScene {
	t.Helper()
	high := &atomic.Bool{}
	h := newAcceptanceHarnessWithDice(t, switchableDice{high: high})
	for _, c := range []struct{ id, player string }{{"alice", givenAlice}, {"bob", givenBob}} {
		_, err := h.charRepo.Create(auth.WithPlayerID(context.Background(), c.player), characterrepo.CreateInput{
			Character: &entities.Character{Data: armedFighter(c.id, c.player)},
		})
		require.NoError(t, err)
	}
	dungeon, err := sessionworld.Compile(siteYAMLOf(t, lootSite, pairs...))
	require.NoError(t, err)
	_, err = h.manager.Manager.Launch(context.Background(), &sdk.LaunchInput{
		Session: lootRun, Dungeon: dungeon.Spec, DungeonKey: lootSite, Party: []string{"alice", "bob"},
	})
	require.NoError(t, err)

	sessions := sessionorch.NewSessionRepository(h.redis, time.Hour)
	stored, err := sessions.GetSession(context.Background(), lootRun)
	require.NoError(t, err)
	var felled bool
	for i := range stored.NPCs {
		if stored.NPCs[i].ID == "guard" {
			stored.NPCs[i].HitPoints = 1
			felled = true
		}
	}
	require.True(t, felled, "the site's lieutenant is in the run")
	require.NoError(t, sessions.SaveSession(context.Background(), stored))

	s := &lootScene{t: t, h: h}
	ctx := auth.WithPlayerID(context.Background(), givenAlice)
	turn, err := h.handler.Turn(ctx, &sessionpb.TurnRequest{Session: lootRun, Member: "alice"})
	require.NoError(t, err)
	require.Equal(t, "alice", turn.GetActive(), "alice acts first")
	high.Store(true)
	_, err = h.handler.Attack(ctx, &sessionpb.AttackRequest{
		Session: lootRun, Attacker: "alice", Target: "guard", DeclarationId: attackRow(ctx, t, h, lootRun, "alice").GetId(),
	})
	require.NoError(t, err, "alice's blow lands")
	high.Store(false)
	return s
}

func (s *lootScene) ctx(member string) context.Context {
	return auth.WithPlayerID(context.Background(), playerOf(member))
}

func (s *lootScene) loot() {
	s.t.Helper()
	_, err := s.h.handler.Loot(s.ctx("alice"), &sessionpb.LootRequest{Session: lootRun, Member: "alice", Target: "guard", Range: 4})
	require.NoError(s.t, err, "alice loots the body")
}

// lootAndHold is the loot act and the hold acts in member's own story.
func (s *lootScene) lootAndHold(member string) (loot *storypb.LootAct, holds []*storypb.HoldAct) {
	s.t.Helper()
	acts := storyOf(s.ctx(member), s.t, s.h.story, lootRun, member)
	require.NotEmpty(s.t, acts, "%s's story is read", member)
	for _, a := range acts {
		if l := a.GetLoot(); l != nil {
			loot = l
		}
		if hold := a.GetHold(); hold != nil {
			holds = append(holds, hold)
		}
	}
	return loot, holds
}

// TestAcceptance_ALootedKeyReachesTheLooterAndAWitnessAsAHoldAct: a lieutenant who
// starts the run holding the key is felled by alice's decided blow and looted;
// alice and bob, who saw it, each receive the loot's own act and a hold act with
// alice as the holder, the key as the prop and the lieutenant as who it came from.
func TestAcceptance_ALootedKeyReachesTheLooterAndAWitnessAsAHoldAct(t *testing.T) {
	s := newLootScene(t, holdsTheKey()...)
	s.loot()

	for _, member := range []string{"alice", "bob"} {
		loot, holds := s.lootAndHold(member)
		require.NotNil(t, loot, "%s receives the loot's own act", member)
		require.Equal(t, "alice", loot.GetBy().GetId())
		require.Len(t, holds, 1, "%s receives one hold act", member)
		require.Equal(t, "alice", holds[0].GetBy().GetId(), "%s: the looter holds it", member)
		require.Equal(t, heldKeyProp, holds[0].GetProp().GetId(), "%s: the key", member)
		require.NotNil(t, holds[0].GetFrom(), "%s: it says who it came from", member)
		require.Equal(t, "guard", holds[0].GetFrom().GetId(), "%s: from the lieutenant", member)
	}
}

// TestAcceptance_ALootOfABodyHoldingNothingGivesNoHoldAct: the same felling on the
// unchanged site (the lieutenant holds only his cloak): the witness receives the
// loot's own act and no hold act.
func TestAcceptance_ALootOfABodyHoldingNothingGivesNoHoldAct(t *testing.T) {
	s := newLootScene(t)
	s.loot()

	loot, holds := s.lootAndHold("bob")
	require.NotNil(t, loot, "bob receives the loot's own act (the positive)")
	require.Equal(t, "alice", loot.GetBy().GetId())
	require.Empty(t, holds, "and no hold act: the body held no thing")
}
