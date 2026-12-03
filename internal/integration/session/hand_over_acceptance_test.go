package session_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
	storypb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha2"
	characterpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/v1alpha2/character"
	characterhandler "github.com/KirkDiggler/rpg-api/internal/handlers/dnd5e/v2/character"
)

const (
	handOverSite = "a-held-thing-is-handed-over-site"
	handOverGate = handOverSite + "/gate-wall-door"
	guardOne     = "guard-1"
)

func newHandOverScene(t *testing.T) *keyedScene { return newKeyedSceneOn(t, handOverSite) }

func (s *keyedScene) sayToGuard(member, line string) {
	s.t.Helper()
	_, err := speakAsOffered(s.ctx(member), s.t, s.h, s.run, member, guardOne, line)
	require.NoError(s.t, err, "%s says %s", member, line)
}

// offeredLines is the guard's lines member is offered now (the list is
// required non-empty).
func (s *keyedScene) offeredLines(member string) []string {
	s.t.Helper()
	var ids []string
	for _, o := range speakRowOf(s.t, s.h, s.run, member, playerOf(member)).GetSpeakOptions() {
		if o.GetMemberId() == guardOne && o.GetAvailable() {
			ids = append(ids, o.GetOptionId())
		}
	}
	require.NotEmpty(s.t, ids, "%s is offered lines at the guard", member)
	return ids
}

// holdActs is the hold acts in member's own story, in order (the story is
// required to be read and non-empty).
func (s *keyedScene) holdActs(member string) []*storypb.HoldAct {
	s.t.Helper()
	acts := storyOf(s.ctx(member), s.t, s.h.story, s.run, member)
	require.NotEmpty(s.t, acts, "%s's story is read", member)
	var out []*storypb.HoldAct
	for _, a := range acts {
		if hold := a.GetHold(); hold != nil {
			out = append(out, hold)
		}
	}
	return out
}

func (s *keyedScene) holdPurse(member string) {
	s.t.Helper()
	_, err := s.h.handler.Hold(s.ctx(member), &sessionpb.HoldRequest{Session: s.run, Member: member, Target: "purse", Range: 4})
	require.NoError(s.t, err, "%s picks the purse up", member)
}

func (s *keyedScene) copper(member string) int32 {
	s.t.Helper()
	doors, err := characterhandler.New(&characterhandler.HandlerConfig{CharacterService: newAcceptanceCharacterService(s.t, s.h)})
	require.NoError(s.t, err)
	got, err := doors.GetCharacterData(s.ctx(member), &characterpb.GetCharacterDataRequest{CharacterId: member})
	require.NoError(s.t, err)
	require.NotEmpty(s.t, got.GetCharacter().GetInventory(), "%s's inventory list is read", member)
	return got.GetCharacter().GetWallet().GetCopper()
}

func (s *keyedScene) handedOverWords(member string) []string {
	s.t.Helper()
	acts := storyOf(s.ctx(member), s.t, s.h.story, s.run, member)
	require.NotEmpty(s.t, acts, "%s's story is read", member)
	var words []string
	for _, a := range acts {
		if show := a.GetShow(); show != nil && strings.HasPrefix(show.GetWords(), "You hand over: ") {
			words = append(words, show.GetWords())
		}
	}
	return words
}

// TestAcceptance_AKeyTheGuardHandsOverIsHeldByTheSpeakerAndSaysFromWhom: alice
// says the line that gives the key. Bob, who sees it, receives a hold act with
// alice as the holder, the key as the prop and guard-1 as who it came from; alice
// then opens the key-only gate with it.
func TestAcceptance_AKeyTheGuardHandsOverIsHeldByTheSpeakerAndSaysFromWhom(t *testing.T) {
	s := newHandOverScene(t)
	require.Contains(t, s.offeredLines("alice"), "give-key", "the giving line is offered")

	s.sayToGuard("alice", "give-key")

	acts := s.holdActs("bob")
	require.Len(t, acts, 1, "bob saw one hold")
	require.Equal(t, "alice", acts[0].GetBy().GetId())
	require.Equal(t, heldKeyProp, acts[0].GetProp().GetId())
	require.NotNil(t, acts[0].GetFrom(), "it says who it came from")
	require.Equal(t, guardOne, acts[0].GetFrom().GetId())

	s.walkToGate("alice")
	got, err := s.unlock("alice", handOverGate)
	require.NoError(t, err, "the key opens the gate")
	require.True(t, got.GetBeaten())
	require.Equal(t, "Brass key", got.GetKey().GetName())
}

// TestAcceptance_APickUpHasNoFromAndAHandOverHasOne: in one run bob picks the
// purse up off the floor (a hold act with no `from`) and alice is handed the key
// by the guard (a hold act whose `from` is the guard), both read from alice's own
// story.
func TestAcceptance_APickUpHasNoFromAndAHandOverHasOne(t *testing.T) {
	s := newHandOverScene(t)
	s.holdPurse("bob")
	s.sayToGuard("alice", "give-key")

	acts := s.holdActs("alice")
	require.Len(t, acts, 2, "alice saw both holds")
	var pickUp, handOver *storypb.HoldAct
	for _, a := range acts {
		switch a.GetProp().GetId() {
		case "purse":
			pickUp = a
		case heldKeyProp:
			handOver = a
		}
	}
	require.NotNil(t, handOver, "the hand-over is read")
	require.NotNil(t, handOver.GetFrom(), "a hand-over has a from")
	require.Equal(t, guardOne, handOver.GetFrom().GetId())
	require.NotNil(t, pickUp, "the pick-up is read")
	require.Equal(t, "bob", pickUp.GetBy().GetId())
	require.Nil(t, pickUp.GetFrom(), "a pick-up has no from")
}

// TestAcceptance_TheGivingLineIsGoneOnceTheKeyIsHandedOver: after the hand-over
// give-key is no longer offered to alice while another line of the same guard is.
func TestAcceptance_TheGivingLineIsGoneOnceTheKeyIsHandedOver(t *testing.T) {
	s := newHandOverScene(t)
	before := s.offeredLines("alice")
	require.Contains(t, before, "give-key")
	require.Contains(t, before, "give-coins")

	s.sayToGuard("alice", "give-key")

	after := s.offeredLines("alice")
	require.Contains(t, after, "give-coins", "another line of the guard is still offered")
	require.NotContains(t, after, "give-key", "the guard no longer holds the key to give")
}

// TestAcceptance_ThePurseLineIsOfferedOnlyToTheOneHoldingThePurse: take-purse is
// absent for alice, who holds none, and present for bob once he picked the purse
// up; said, a hold act goes out with the guard as the holder and bob as who it
// came from.
func TestAcceptance_ThePurseLineIsOfferedOnlyToTheOneHoldingThePurse(t *testing.T) {
	s := newHandOverScene(t)
	require.NotContains(t, s.offeredLines("bob"), "take-purse", "bob holds no purse yet")
	s.holdPurse("bob")
	require.Contains(t, s.offeredLines("bob"), "take-purse", "bob holds the purse")
	require.NotContains(t, s.offeredLines("alice"), "take-purse", "alice holds none")

	s.sayToGuard("bob", "take-purse")

	acts := s.holdActs("alice")
	var handed *storypb.HoldAct
	for _, a := range acts {
		if a.GetBy().GetId() == guardOne {
			handed = a
		}
	}
	require.NotNil(t, handed, "alice saw the guard take the purse")
	require.Equal(t, "purse", handed.GetProp().GetId())
	require.NotNil(t, handed.GetFrom())
	require.Equal(t, "bob", handed.GetFrom().GetId())
}

// TestAcceptance_APurchaseTakesTheCoinsAndSaysWhoSoldTheKey: alice is given 5 gp
// by a line and buys the key: she is shown what she handed over, her wallet is
// down by exactly that, and the hold act names her and the guard.
func TestAcceptance_APurchaseTakesTheCoinsAndSaysWhoSoldTheKey(t *testing.T) {
	s := newHandOverScene(t)
	s.sayToGuard("alice", "give-coins")
	before := s.copper("alice")
	require.Equal(t, int32(500), before, "she holds 5 gp")
	require.Contains(t, s.offeredLines("alice"), "buy-key")

	s.sayToGuard("alice", "buy-key")

	require.Equal(t, int32(0), s.copper("alice"), "her coins are down by exactly 5 gp")
	require.Equal(t, []string{"You hand over: 5 gp."}, s.handedOverWords("alice"))
	acts := s.holdActs("alice")
	require.Len(t, acts, 1)
	require.Equal(t, "alice", acts[0].GetBy().GetId())
	require.Equal(t, heldKeyProp, acts[0].GetProp().GetId())
	require.Equal(t, guardOne, acts[0].GetFrom().GetId())
}
