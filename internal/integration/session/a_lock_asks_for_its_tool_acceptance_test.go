package session_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
	"github.com/KirkDiggler/rpg-api/internal/sessionworld"
)

const (
	toolSite = "a-lock-asks-for-its-tool-site"
	// thievesTools is the rulebook's id for the tool, as a lock's `tool:` and a
	// sheet's inventory row both write it.
	thievesTools = "thieves-tools"
	// The servants' door rolls dex only for one whose sheet holds thieves' tools.
	toolDoor = toolSite + "/26369b41-e58f-475d-963a-95086d4cd868"
	// The tool the site's door writes, as the one line the publish test edits.
	toolLockLine = "tool: thieves-tools"
)

// TestAcceptance_AMemberWhoHoldsThievesToolsUnlocksTheToolDoor: the positive
// first. Alice's sheet holds thieves' tools; she rolls the servants' door open,
// in the answer and in a fresh read.
func TestAcceptance_AMemberWhoHoldsThievesToolsUnlocksTheToolDoor(t *testing.T) {
	s := newKeyedSceneOn(t, toolSite, "alice")
	s.stepToTheServantsDoor("alice")

	got, err := s.unlock("alice", toolDoor)

	require.NoError(t, err)
	require.True(t, got.GetBeaten())
	require.NotZero(t, got.GetTotal(), "a roll was made")
	require.Equal(t, sessionpb.DoorState_DOOR_STATE_OPEN, got.GetDoor().GetState())
	require.Equal(t, sessionpb.DoorState_DOOR_STATE_OPEN, s.door("alice", toolDoor).GetState(), "and in a fresh read")
}

// TestAcceptance_AMemberWithoutThievesToolsIsRefusedTheToolDoor: on a fresh
// run bob's sheet holds nothing; the only way through the servants' door needs
// thieves' tools. He is refused with the engine's sentence in the code a
// key-only lock gets, never Internal, and the door stays locked.
func TestAcceptance_AMemberWithoutThievesToolsIsRefusedTheToolDoor(t *testing.T) {
	s := newKeyedSceneOn(t, toolSite, "alice")

	_, err := s.unlock("bob", toolDoor)

	require.Error(t, err, "refused")
	require.NotEqual(t, codes.Internal, status.Code(err), "a refusal, not a fault: %v", err)
	require.Equal(t, codes.FailedPrecondition, status.Code(err), "the code a key-only lock gives: %v", err)
	require.Contains(t, status.Convert(err).Message(), "needs")
	require.Contains(t, status.Convert(err).Message(), "Thieves' Tools")
	require.Equal(t, sessionpb.DoorState_DOOR_STATE_LOCKED, s.door("bob", toolDoor).GetState(), "still locked")
}

// TestAcceptance_ASiteWhoseLockNamesAToolTheRulebookLacksIsRefused: the
// positive first, the pinned site with the rulebook's id compiles; the same
// site with a misspelled tool is refused at compile, naming the word.
func TestAcceptance_ASiteWhoseLockNamesAToolTheRulebookLacksIsRefused(t *testing.T) {
	_, err := sessionworld.Compile(siteYAMLOf(t, toolSite))
	require.NoError(t, err, "thieves-tools is the rulebook's id")

	_, err = sessionworld.Compile(siteYAMLOf(t, toolSite, toolLockLine, "tool: lockpiks"))

	require.Error(t, err)
	require.True(t, strings.Contains(err.Error(), "lockpiks"), "names the word: %v", err)
}
