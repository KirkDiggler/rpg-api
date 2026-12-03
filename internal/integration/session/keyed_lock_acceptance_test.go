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

	sdk "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/session"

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
	// The two-way door (a dex check or the brass key) and the key-only gate.
	twoWayDoor  = keyedSite + "/26369b41-e58f-475d-963a-95086d4cd868"
	keyOnlyGate = keyedSite + "/gate-wall-door"
)

// keyedSiteYAML is the session module's own small site for a lock that opens to
// a key, read from the pinned module as test data (no site of this repository
// has one), with each old/new pair applied.
func keyedSiteYAML(t *testing.T, pairs ...string) []byte {
	t.Helper()
	out, err := exec.CommandContext(context.Background(), "go", "list", "-m", "-f", "{{.Dir}}", sessionModule).Output()
	require.NoError(t, err, "the session module is pinned")
	raw, err := os.ReadFile(filepath.Join(strings.TrimSpace(string(out)), "testdata", keyedSite+".yaml"))
	require.NoError(t, err)
	text := string(raw)
	for i := 0; i < len(pairs); i += 2 {
		require.Contains(t, text, pairs[i], "the site has the text being changed")
		text = strings.Replace(text, pairs[i], pairs[i+1], 1)
	}
	return []byte(text)
}

type keyedScene struct {
	t *testing.T
	h *acceptanceHarness
}

func newKeyedScene(t *testing.T) *keyedScene {
	t.Helper()
	dungeon, err := sessionworld.Compile(keyedSiteYAML(t))
	require.NoError(t, err)
	h := newAcceptanceHarness(t)
	for _, c := range []struct{ id, player string }{{"alice", givenAlice}, {"bob", givenBob}} {
		_, err = h.charRepo.Create(auth.WithPlayerID(context.Background(), c.player), characterrepo.CreateInput{
			Character: &entities.Character{Data: armedFighter(c.id, c.player)},
		})
		require.NoError(t, err)
	}
	_, err = h.manager.Manager.Launch(context.Background(), &sdk.LaunchInput{
		Session: keyedRun, Dungeon: dungeon.Spec, DungeonKey: keyedSite, Party: []string{"alice", "bob"},
	})
	require.NoError(t, err)
	return &keyedScene{t: t, h: h}
}

func (s *keyedScene) ctx(member string) context.Context {
	return auth.WithPlayerID(context.Background(), playerOf(member))
}

// giveKey has member say the line that gives the brass key: the key arrives
// through the wire's own door.
func (s *keyedScene) giveKey(member string) {
	s.t.Helper()
	_, err := speakAsOffered(s.ctx(member), s.t, s.h, keyedRun, member, "guard-1", "hand-key")
	require.NoError(s.t, err, "%s is given the key", member)
}

// walkToGate walks member north between the two guards to the cell below the
// gate's doorway, the way the party reaches a lock that is not beside its seat.
func (s *keyedScene) walkToGate(member string) {
	s.t.Helper()
	path := []*sessionpb.Position{{X: -4, Y: 10}, {X: -4, Y: 9}, {X: -4, Y: 8}, {X: -4, Y: 7}}
	moved := walkAs(s.t, s.h, keyedRun, member, playerOf(member), path)
	require.Equal(s.t, sessionpb.MovementStatus_MOVEMENT_STATUS_COMPLETED, moved.GetStatus(), "%s", moved.GetStopReason())
}

// stepToTheServantsDoor takes alice one step toward the south wall, beside the
// two-way door's doorway.
func (s *keyedScene) stepToTheServantsDoor(member string) {
	s.t.Helper()
	moved := walkAs(s.t, s.h, keyedRun, member, playerOf(member), []*sessionpb.Position{{X: -5, Y: 12}})
	require.Equal(s.t, sessionpb.MovementStatus_MOVEMENT_STATUS_COMPLETED, moved.GetStatus(), "%s", moved.GetStopReason())
}

func (s *keyedScene) unlock(member, door string) (*sessionpb.UnlockResponse, error) {
	return s.h.handler.Unlock(s.ctx(member), &sessionpb.UnlockRequest{Session: keyedRun, Member: member, Door: door})
}

func (s *keyedScene) door(member, id string) *sessionpb.DoorInfo {
	s.t.Helper()
	doors, err := s.h.handler.GetDoors(s.ctx(member), &sessionpb.GetDoorsRequest{Session: keyedRun, Member: member})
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
	s.giveKey("alice")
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
	for _, a := range storyOf(s.ctx("bob"), t, s.h.story, keyedRun, "bob") {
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
	s.giveKey("alice")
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
