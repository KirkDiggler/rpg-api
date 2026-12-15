package session_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
)

const (
	picksSite = "a-pick-needs-the-picks-site"
	// The Lockpicks are a holdable prop, and the servants' door rolls dex
	// only with them in hand.
	heldPicksProp = "picks"
	picksDoor     = picksSite + "/26369b41-e58f-475d-963a-95086d4cd868"
)

// holdPicks has member pick the Lockpicks up with the wire's hold verb.
func (s *keyedScene) holdPicks(member string) {
	s.t.Helper()
	_, err := s.h.handler.Hold(s.ctx(member), &sessionpb.HoldRequest{
		Session: s.run, Member: member, Target: heldPicksProp, Range: 2,
	})
	require.NoError(s.t, err, "%s picks the Lockpicks up", member)
}

// TestAcceptance_AMemberWhoHoldsThePicksUnlocksTheDoorThatNeedsThem: the
// positive first. Alice picks the Lockpicks up and rolls the servants' door
// open; the door is open in the answer and in a fresh read.
func TestAcceptance_AMemberWhoHoldsThePicksUnlocksTheDoorThatNeedsThem(t *testing.T) {
	s := newKeyedSceneOn(t, picksSite)
	s.holdPicks("alice")
	s.stepToTheServantsDoor("alice")

	got, err := s.unlock("alice", picksDoor)

	require.NoError(t, err)
	require.True(t, got.GetBeaten())
	require.NotZero(t, got.GetTotal(), "a roll was made")
	require.Equal(t, sessionpb.DoorState_DOOR_STATE_OPEN, got.GetDoor().GetState())
	require.Equal(t, sessionpb.DoorState_DOOR_STATE_OPEN, s.door("alice", picksDoor).GetState(), "and in a fresh read")
}

// TestAcceptance_AMemberWhoHoldsNothingIsRefusedTheDoorThatNeedsThePicks: on a
// fresh run bob holds nothing; the only way through the servants' door needs
// the Lockpicks. He is refused with the engine's sentence in the code a worked
// lock gets, never Internal, and the door stays locked.
func TestAcceptance_AMemberWhoHoldsNothingIsRefusedTheDoorThatNeedsThePicks(t *testing.T) {
	s := newKeyedSceneOn(t, picksSite)

	_, err := s.unlock("bob", picksDoor)

	require.Error(t, err, "refused")
	require.NotEqual(t, codes.Internal, status.Code(err), "a refusal, not a fault: %v", err)
	require.Equal(t, codes.FailedPrecondition, status.Code(err), "the code a key-only lock gives: %v", err)
	require.Contains(t, status.Convert(err).Message(), "needs the")
	require.Contains(t, status.Convert(err).Message(), "Lockpicks")
	require.Equal(t, sessionpb.DoorState_DOOR_STATE_LOCKED, s.door("bob", picksDoor).GetState(), "still locked")
}
