package session_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	tkcharacter "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/character"
	sdk "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/session"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/shared"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
	storypb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha2"
	"github.com/KirkDiggler/rpg-api/internal/auth"
	"github.com/KirkDiggler/rpg-api/internal/entities"
	characterrepo "github.com/KirkDiggler/rpg-api/internal/repositories/character"
	"github.com/KirkDiggler/rpg-api/internal/sessionworld"
)

const (
	keyedSite = "a-lock-opens-for-its-key-site"
	keyedRun  = "a-lock-opens-for-its-key-run"
	// The key is a holdable prop, and its placement id.
	heldKeyProp = "brass-key"
	// The two-way door (a dex check or the brass key) and the key-only gate.
	twoWayDoor  = keyedSite + "/26369b41-e58f-475d-963a-95086d4cd868"
	keyOnlyGate = keyedSite + "/gate-wall-door"
)

// siteYAMLOf is a named site of the pinned session module for a lock that opens
// to a key, read from the pinned module as test data (no site of this repository
// has one), with each old/new pair applied.
func siteYAMLOf(t *testing.T, site string, pairs ...string) []byte {
	t.Helper()
	out, err := exec.CommandContext(context.Background(), "go", "list", "-m", "-f", "{{.Dir}}", sessionModule).Output()
	require.NoError(t, err, "the session module is pinned")
	raw, err := os.ReadFile(filepath.Join(strings.TrimSpace(string(out)), "testdata", site+".yaml"))
	require.NoError(t, err)
	text := string(raw)
	for i := 0; i < len(pairs); i += 2 {
		require.Contains(t, text, pairs[i], "the site has the text being changed")
		text = strings.Replace(text, pairs[i], pairs[i+1], 1)
	}
	return []byte(text)
}

type keyedScene struct {
	t    *testing.T
	h    *acceptanceHarness
	site string
	run  string
}

func newKeyedScene(t *testing.T) *keyedScene { return newKeyedSceneOn(t, keyedSite) }

// newKeyedSceneOn launches a named site of the pinned session module for alice
// and bob. A member named in withToolsFor carries thieves' tools on their
// sheet.
func newKeyedSceneOn(t *testing.T, site string, withToolsFor ...string) *keyedScene {
	t.Helper()
	h := newAcceptanceHarness(t)
	for _, c := range []struct{ id, player string }{{"alice", givenAlice}, {"bob", givenBob}} {
		data := armedFighter(c.id, c.player)
		for _, id := range withToolsFor {
			if id == c.id {
				data.Inventory = append(data.Inventory, tkcharacter.InventoryItemData{
					Type: shared.EquipmentTypeTool, ID: thievesTools, Quantity: 1,
				})
			}
		}
		_, err := h.charRepo.Create(auth.WithPlayerID(context.Background(), c.player), characterrepo.CreateInput{
			Character: &entities.Character{Data: data},
		})
		require.NoError(t, err)
	}
	s := &keyedScene{t: t, h: h, site: site}
	s.launch(keyedRun)
	return s
}

// launch starts the scene's site as run for alice and bob, the way a new run
// starts on the same site with the same characters.
func (s *keyedScene) launch(run string) {
	s.t.Helper()
	dungeon, err := sessionworld.Compile(siteYAMLOf(s.t, s.site))
	require.NoError(s.t, err)
	_, err = s.h.manager.Manager.Launch(context.Background(), &sdk.LaunchInput{
		Session: run, Dungeon: dungeon.Spec, DungeonKey: s.site, Party: []string{"alice", "bob"},
	})
	require.NoError(s.t, err)
	s.run = run
}

func (s *keyedScene) ctx(member string) context.Context {
	return auth.WithPlayerID(context.Background(), playerOf(member))
}

// holdKey has member pick the brass key up with the wire's hold verb: the key
// is a holdable prop lying beside the party, and the encounter, not the sheet,
// says who holds it. The hold is read back from the member's own story.
func (s *keyedScene) holdKey(member string) {
	s.t.Helper()
	_, err := s.h.handler.Hold(s.ctx(member), &sessionpb.HoldRequest{Session: s.run, Member: member, Target: heldKeyProp, Range: 2})
	require.NoError(s.t, err, "%s picks the key up", member)
	require.True(s.t, s.holds(member), "%s's story says they hold the key", member)
}

// holds reports whether member's own story holds the act of member picking the
// key up (the story is required to be read and non-empty first).
func (s *keyedScene) holds(member string) bool {
	s.t.Helper()
	acts := storyOf(s.ctx(member), s.t, s.h.story, s.run, member)
	require.NotEmpty(s.t, acts, "%s's story is read", member)
	for _, a := range acts {
		if hold := a.GetHold(); hold != nil && hold.GetProp().GetId() == heldKeyProp && hold.GetBy().GetId() == member {
			return true
		}
	}
	return false
}

// walkToGate walks member north between the two guards to the cell below the
// gate's doorway, the way the party reaches a lock that is not beside its seat.
func (s *keyedScene) walkToGate(member string) {
	s.t.Helper()
	path := []*sessionpb.Position{{X: -4, Y: 10}, {X: -4, Y: 9}, {X: -4, Y: 8}, {X: -4, Y: 7}}
	moved := walkAs(s.t, s.h, s.run, member, playerOf(member), path)
	require.Equal(s.t, sessionpb.MovementStatus_MOVEMENT_STATUS_COMPLETED, moved.GetStatus(), "%s", moved.GetStopReason())
}

// stepToTheServantsDoor takes alice one step toward the south wall, beside the
// two-way door's doorway.
func (s *keyedScene) stepToTheServantsDoor(member string) {
	s.t.Helper()
	moved := walkAs(s.t, s.h, s.run, member, playerOf(member), []*sessionpb.Position{{X: -5, Y: 12}})
	require.Equal(s.t, sessionpb.MovementStatus_MOVEMENT_STATUS_COMPLETED, moved.GetStatus(), "%s", moved.GetStopReason())
}

func (s *keyedScene) unlock(member, door string) (*sessionpb.UnlockResponse, error) {
	return s.h.handler.Unlock(s.ctx(member), &sessionpb.UnlockRequest{Session: s.run, Member: member, Door: door})
}

func (s *keyedScene) door(member, id string) *sessionpb.DoorInfo {
	s.t.Helper()
	doors, err := s.h.handler.GetDoors(s.ctx(member), &sessionpb.GetDoorsRequest{Session: s.run, Member: member})
	require.NoError(s.t, err)
	require.NotEmpty(s.t, doors.GetDoors(), "the doors are read")
	for _, d := range doors.GetDoors() {
		if d.GetDoor() == id {
			return d
		}
	}
	require.FailNow(s.t, "no such door", id)
	return nil
}

// TestAcceptance_AKeyHoldersUnlocksTheTwoWayDoorWithNoRollAndSaysWhichKey:
// alice is given the key and unlocks the door that opens to a check or the key:
// no roll, the key named, the door open in the answer and in a fresh read, and
// bob, who sees the door, receives a door act that carries the key and no roll.
func TestAcceptance_AKeyHolderUnlocksTheTwoWayDoorWithNoRollAndSaysWhichKey(t *testing.T) {
	s := newKeyedScene(t)
	s.holdKey("alice")
	s.stepToTheServantsDoor("alice")

	got, err := s.unlock("alice", twoWayDoor)
	require.NoError(t, err)
	require.True(t, got.GetBeaten())
	require.Zero(t, got.GetTotal(), "no roll")
	require.Zero(t, got.GetDc())
	require.NotNil(t, got.GetKey(), "the key is named")
	require.Equal(t, "Brass key", got.GetKey().GetName())
	require.True(t, strings.HasPrefix(got.GetKey().GetItem(), "brass-key"), "%s", got.GetKey().GetItem())
	require.Equal(t, sessionpb.DoorState_DOOR_STATE_OPEN, got.GetDoor().GetState())
	require.Equal(t, sessionpb.DoorState_DOOR_STATE_OPEN, s.door("alice", twoWayDoor).GetState(), "and in a fresh read")

	var acts []*storypb.DoorAct
	for _, a := range storyOf(s.ctx("bob"), t, s.h.story, s.run, "bob") {
		if d := a.GetDoor(); d != nil && d.GetDoor() == twoWayDoor {
			acts = append(acts, d)
		}
	}
	require.NotEmpty(t, acts, "bob receives the door act")
	var keyed int
	for _, d := range acts {
		if d.GetKey() != "" {
			keyed++
			require.Nil(t, d.GetRoll(), "a key carries no roll")
		}
	}
	require.Equal(t, 1, keyed, "one door act carries the key")
}

// TestAcceptance_WithoutTheKeyTheTwoWayDoorIsARollAsToday: bob, with no key,
// tries the same door: a roll against the check's DC, no key.
func TestAcceptance_WithoutTheKeyTheTwoWayDoorIsARollAsToday(t *testing.T) {
	s := newKeyedScene(t)

	got, err := s.unlock("bob", twoWayDoor)
	require.NoError(t, err)
	require.Nil(t, got.GetKey(), "no key opened it")
	require.Equal(t, int32(13), got.GetDc(), "the check's DC")
	require.NotZero(t, got.GetTotal(), "a roll was made")
}

// TestAcceptance_AKeyOnlyGateWithoutTheKeyIsAReadableRefusalThatChangesNothing:
// the gate lists no check; bob without the key is refused with the engine's
// sentence, in the code a worked lock gets, never Internal; the door stays
// locked and bob's sheet is unchanged.
func TestAcceptance_AKeyOnlyGateWithoutTheKeyIsAReadableRefusalThatChangesNothing(t *testing.T) {
	s := newKeyedScene(t)
	s.walkToGate("bob")
	before := storedSheetOf(t, s.h.charRepo, "bob")
	require.NotEmpty(t, before.Inventory, "bob's sheet is read")

	_, err := s.unlock("bob", keyOnlyGate)

	require.Error(t, err, "refused")
	require.NotEqual(t, codes.Internal, status.Code(err), "a refusal, not a fault: %v", err)
	require.Equal(t, codes.FailedPrecondition, status.Code(err), "the code a worked lock gets")
	require.Contains(t, status.Convert(err).Message(), "opens only to its key")
	require.Equal(t, sessionpb.DoorState_DOOR_STATE_LOCKED, s.door("bob", keyOnlyGate).GetState(), "still locked")
	require.Equal(t, before, storedSheetOf(t, s.h.charRepo, "bob"), "his sheet is unchanged")
}

// TestAcceptance_AKeyOnlyGateOpensToItsKey: alice, given the key, opens it.
func TestAcceptance_AKeyOnlyGateOpensToItsKey(t *testing.T) {
	s := newKeyedScene(t)
	s.holdKey("alice")
	s.walkToGate("alice")

	got, err := s.unlock("alice", keyOnlyGate)
	require.NoError(t, err)
	require.True(t, got.GetBeaten())
	require.NotNil(t, got.GetKey())
	require.Equal(t, sessionpb.DoorState_DOOR_STATE_OPEN, s.door("alice", keyOnlyGate).GetState())
}

// TestAcceptance_TheDoorsReadSaysTheKeyWayAndTheCheckWay: the message the page
// reads a lock's ways from: the key way carries the key, with an empty ability
// and no DC; the check way is as before.
func TestAcceptance_TheDoorsReadSaysTheKeyWayAndTheCheckWay(t *testing.T) {
	s := newKeyedScene(t)

	two := s.door("alice", twoWayDoor).GetLock().GetApproaches()
	require.Len(t, two, 2, "the two-way door lists two ways")
	var check, key int
	for _, a := range two {
		if a.GetKey() != "" {
			key++
			require.Equal(t, "brass-key", a.GetKey())
			require.Empty(t, a.GetAbility())
			require.Zero(t, a.GetDc())
		} else {
			check++
			require.NotEmpty(t, a.GetAbility())
			require.Equal(t, int32(13), a.GetDc())
		}
	}
	require.Equal(t, 1, key)
	require.Equal(t, 1, check)

	only := s.door("alice", keyOnlyGate).GetLock().GetApproaches()
	require.Len(t, only, 1, "the gate lists the key alone")
	require.Equal(t, "brass-key", only[0].GetKey())
}

// TestAcceptance_OnlyTheHolderOfTheKeyOpensTheGate: alice holds the key and bob
// does not. Bob's unlock of the key-only gate is refused and the gate stays
// locked; alice's opens it. The opener must be the holder.
func TestAcceptance_OnlyTheHolderOfTheKeyOpensTheGate(t *testing.T) {
	s := newKeyedScene(t)
	s.holdKey("alice")
	require.False(t, s.holds("bob"), "bob's story is read and says he holds nothing")

	s.walkToGate("bob")
	_, err := s.unlock("bob", keyOnlyGate)
	require.Error(t, err, "bob does not hold the key")
	require.Equal(t, codes.FailedPrecondition, status.Code(err), "%v", err)
	require.Contains(t, status.Convert(err).Message(), "opens only to its key")
	require.Equal(t, sessionpb.DoorState_DOOR_STATE_LOCKED, s.door("bob", keyOnlyGate).GetState(), "still locked")

	moved := walkAs(t, s.h, s.run, "alice", playerOf("alice"),
		[]*sessionpb.Position{{X: -4, Y: 10}, {X: -4, Y: 9}, {X: -4, Y: 8}, {X: -3, Y: 7}})
	require.Equal(t, sessionpb.MovementStatus_MOVEMENT_STATUS_COMPLETED, moved.GetStatus(), "%s", moved.GetStopReason())
	got, err := s.unlock("alice", keyOnlyGate)
	require.NoError(t, err, "alice, the holder, opens it")
	require.True(t, got.GetBeaten())
	require.Equal(t, heldKeyProp, got.GetKey().GetItem())
	require.Equal(t, sessionpb.DoorState_DOOR_STATE_OPEN, s.door("alice", keyOnlyGate).GetState())
}

// TestAcceptance_AKeyIsNotCarriedIntoANewRun is the operator's ruling: "restarting
// the encounter means you do not have the key anymore". Alice picks the key up and
// is given a cloak by a line. Both members then leave the first run by Exit, the
// page's door; that does not end it (the site's guards stay, so it stays open).
// A new run is launched on the same site with the same characters, through the
// harness's launch (the session manager's Launch, which the lobby's start calls
// too), as every scene's setup in this package does. In the new run the key lies
// on the floor again, alice holds nothing and the gate refuses her; her stored
// character has the cloak and no key. What the test proves is that a new run is a
// new encounter with a new record of who holds what.
func TestAcceptance_AKeyIsNotCarriedIntoANewRun(t *testing.T) {
	s := newKeyedScene(t)
	s.holdKey("alice")
	_, err := speakAsOffered(s.ctx("alice"), t, s.h, s.run, "alice", "guard-1", "give-cloak")
	require.NoError(t, err, "a line gives alice the cloak")

	// Both leave the first run, which stays open with its guards.
	for _, member := range []string{"alice", "bob"} {
		_, err = s.h.handler.Exit(s.ctx(member), &sessionpb.ExitRequest{Session: s.run, Member: member})
		require.NoError(t, err, "%s leaves", member)
	}
	s.launch(keyedRun + "-again")

	// The key lies on the floor again: bob picks it up in the new run, and
	// alice, who sees him do it, holds nothing.
	s.holdKey("bob")
	require.False(t, s.holds("alice"), "alice holds nothing in the new run, though she saw bob pick the key up")
	s.walkToGate("alice")
	_, err = s.unlock("alice", keyOnlyGate)
	require.Error(t, err, "the gate refuses her")
	require.Equal(t, codes.FailedPrecondition, status.Code(err), "%v", err)

	inventory := storedSheetOf(t, s.h.charRepo, "alice").Inventory
	require.NotEmpty(t, inventory, "her stored character is read")
	var cloaks int
	for _, row := range inventory {
		if row.Authored != nil && row.Authored.Description.Name == "Lieutenant's cloak" {
			cloaks++
		}
		require.False(t, row.Authored != nil && strings.Contains(strings.ToLower(row.Authored.Description.Name), "key"), "no key on the record")
		require.NotContains(t, strings.ToLower(row.ID), "key")
	}
	require.Equal(t, 1, cloaks, "the cloak the line gave is on the record, once")
}

// TestAcceptance_AKeyAGuardHoldsCannotBePickedUp: on the site where guard-1 starts
// the run holding the key, a member's hold of the key is refused as a refusal the
// player can read, a lantern lying on the floor can be held (the verb works), and
// the gate refuses the member.
func TestAcceptance_AKeyAGuardHoldsCannotBePickedUp(t *testing.T) {
	const guardSite = "a-creature-holds-a-thing-site"
	s := newKeyedSceneOn(t, guardSite)

	_, err := s.h.handler.Hold(s.ctx("alice"), &sessionpb.HoldRequest{Session: s.run, Member: "alice", Target: heldKeyProp, Range: 4})
	require.Error(t, err, "the guard's key cannot be picked up")
	require.NotEqual(t, codes.Internal, status.Code(err), "a refusal, not a fault: %v", err)
	require.NotEmpty(t, status.Convert(err).Message(), "with a sentence")

	_, err = s.h.handler.Hold(s.ctx("alice"), &sessionpb.HoldRequest{Session: s.run, Member: "alice", Target: "lantern", Range: 4})
	require.NoError(t, err, "a lantern on the floor can be held")
	var lantern, key bool
	for _, a := range storyOf(s.ctx("alice"), t, s.h.story, s.run, "alice") {
		if hold := a.GetHold(); hold != nil && hold.GetBy().GetId() == "alice" {
			lantern = lantern || hold.GetProp().GetId() == "lantern"
			key = key || hold.GetProp().GetId() == heldKeyProp
		}
	}
	require.True(t, lantern, "her story says she holds the lantern")
	require.False(t, key, "and not the key")

	s.walkToGate("alice")
	_, err = s.unlock("alice", guardSite+"/gate-wall-door")
	require.Error(t, err, "the gate refuses her")
	require.Equal(t, codes.FailedPrecondition, status.Code(err), "%v", err)
	require.Contains(t, status.Convert(err).Message(), "opens only to its key")
}
