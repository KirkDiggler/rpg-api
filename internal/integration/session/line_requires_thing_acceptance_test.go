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
	"github.com/KirkDiggler/rpg-api/internal/auth"
	"github.com/KirkDiggler/rpg-api/internal/dungeons"
	"github.com/KirkDiggler/rpg-api/internal/dungeons/dungeonstest"
	"github.com/KirkDiggler/rpg-api/internal/entities"
	characterrepo "github.com/KirkDiggler/rpg-api/internal/repositories/character"
	"github.com/KirkDiggler/rpg-api/internal/sessionworld"
)

const (
	hasSite = "a-line-requires-a-thing-site"
	hasRun  = "a-line-requires-a-thing-run"
	hasGate = "guard-1"
)

// hasSiteYAML is the session module's own small site for a line that requires
// a carried thing or a sum, read from the pinned module as test data, with each
// old/new pair applied.
func hasSiteYAML(t *testing.T, pairs ...string) []byte {
	t.Helper()
	out, err := exec.CommandContext(context.Background(), "go", "list", "-m", "-f", "{{.Dir}}", sessionModule).Output()
	require.NoError(t, err, "the session module is pinned")
	raw, err := os.ReadFile(filepath.Join(strings.TrimSpace(string(out)), "testdata", hasSite+".yaml"))
	require.NoError(t, err)
	text := string(raw)
	for i := 0; i < len(pairs); i += 2 {
		require.Contains(t, text, pairs[i], "the site has the text being changed")
		text = strings.Replace(text, pairs[i], pairs[i+1], 1)
	}
	return []byte(text)
}

type hasScene struct {
	t *testing.T
	h *acceptanceHarness
}

func newHasScene(t *testing.T) *hasScene {
	t.Helper()
	dungeon, err := sessionworld.Compile(hasSiteYAML(t))
	require.NoError(t, err)
	h := newAcceptanceHarness(t)
	for _, c := range []struct{ id, player string }{{"alice", givenAlice}, {"bob", givenBob}} {
		_, err = h.charRepo.Create(auth.WithPlayerID(context.Background(), c.player), characterrepo.CreateInput{
			Character: &entities.Character{Data: armedFighter(c.id, c.player)},
		})
		require.NoError(t, err)
	}
	_, err = h.manager.Manager.Launch(context.Background(), &sdk.LaunchInput{
		Session: hasRun, Dungeon: dungeon.Spec, DungeonKey: hasSite, Party: []string{"alice", "bob"},
	})
	require.NoError(t, err)
	return &hasScene{t: t, h: h}
}

func (s *hasScene) ctx(member string) context.Context {
	return auth.WithPlayerID(context.Background(), playerOf(member))
}

// offers is the line ids the guard offers member now, as the page reads them: the
// speak options of the member's Afford.
func (s *hasScene) offers(member string) []string {
	s.t.Helper()
	var ids []string
	for _, o := range speakRowOf(s.t, s.h, hasRun, member, playerOf(member)).GetSpeakOptions() {
		if o.GetMemberId() == hasGate && o.GetAvailable() {
			ids = append(ids, o.GetOptionId())
		}
	}
	require.NotEmpty(s.t, ids, "%s is offered lines at the guard", member)
	return ids
}

func (s *hasScene) say(member, line string) {
	s.t.Helper()
	_, err := speakAsOffered(s.ctx(member), s.t, s.h, hasRun, member, hasGate, line)
	require.NoError(s.t, err, "%s says %s", member, line)
}

// TestAcceptance_ALineRequiringTheKeyIsOfferedOnlyToTheMemberWhoHoldsIt: neither
// member is offered the line that requires the key; one says the line that
// gives it, and now only that member is offered the requiring line.
func TestAcceptance_ALineRequiringTheKeyIsOfferedOnlyToTheMemberWhoHoldsIt(t *testing.T) {
	s := newHasScene(t)
	require.NotContains(t, s.offers("alice"), "open-servants-door")
	require.NotContains(t, s.offers("bob"), "open-servants-door")
	require.Contains(t, s.offers("alice"), "hand-key", "the line that gives the key is offered")

	s.say("alice", "hand-key")

	require.Contains(t, s.offers("alice"), "open-servants-door", "now alice, who holds the key, is offered it")
	require.NotContains(t, s.offers("bob"), "open-servants-door", "bob still is not")
}

// TestAcceptance_ARequiringLineForgedWithoutTheKeyIsAReadableRefusal: bob says
// the line anyway; the answer is a refusal with the engine's sentence, never an
// internal error, and neither his sheet nor his story moves.
func TestAcceptance_ARequiringLineForgedWithoutTheKeyIsAReadableRefusal(t *testing.T) {
	s := newHasScene(t)
	offered := speakRowOf(t, s.h, hasRun, "bob", givenBob).GetSpeakOptions()
	var revision uint64
	for _, o := range offered {
		if o.GetMemberId() == hasGate && o.GetOptionId() == "hand-key" {
			revision = o.GetRevision()
		}
	}
	sheetBefore := storedSheetOf(t, s.h.charRepo, "bob")
	storyBefore := len(storyOf(s.ctx("bob"), t, s.h.story, hasRun, "bob"))
	require.NotEmpty(t, sheetBefore.Inventory, "bob's sheet is read")

	_, err := s.h.handler.Speak(s.ctx("bob"), &sessionpb.SpeakRequest{
		Session: hasRun, Member: "bob",
		Target:   &sessionpb.SpeakRequest_MemberId{MemberId: hasGate},
		OptionId: "open-servants-door", Revision: revision,
	})
	require.Error(t, err, "bob's forged line is refused")
	require.NotEqual(t, codes.Internal, status.Code(err), "a refusal, not a fault: %v", err)
	require.Equal(t, codes.FailedPrecondition, status.Code(err))
	require.NotEmpty(t, status.Convert(err).Message(), "with the engine's sentence")

	require.Equal(t, sheetBefore, storedSheetOf(t, s.h.charRepo, "bob"), "his sheet is unchanged")
	require.Len(t, storyOf(s.ctx("bob"), t, s.h.story, hasRun, "bob"), storyBefore, "and so is his story")
}

// TestAcceptance_ALineRequiringASumIsOfferedOnceTheWalletHoldsIt: pay-toll needs
// 5 gp. A member with an empty wallet is not offered it; pay-499 leaves them one
// copper short; ask-pay gives 5 gp and then it is offered.
func TestAcceptance_ALineRequiringASumIsOfferedOnceTheWalletHoldsIt(t *testing.T) {
	s := newHasScene(t)
	require.NotContains(t, s.offers("alice"), "pay-toll", "an empty wallet")

	s.say("alice", "pay-499")
	require.NotContains(t, s.offers("alice"), "pay-toll", "one copper short")

	s.say("alice", "ask-pay")
	require.Contains(t, s.offers("alice"), "pay-toll", "the wallet holds the sum")
	require.NotContains(t, s.offers("bob"), "pay-toll", "bob's wallet is his own")
}

// TestAcceptance_ANotHasLineIsOfferedUntilTheMemberHoldsTheThing: not-wanted is
// for a member who does NOT hold the key.
func TestAcceptance_ANotHasLineIsOfferedUntilTheMemberHoldsTheThing(t *testing.T) {
	s := newHasScene(t)
	require.Contains(t, s.offers("alice"), "not-wanted")

	s.say("alice", "hand-key")

	require.NotContains(t, s.offers("alice"), "not-wanted", "she holds the key now")
	require.Contains(t, s.offers("bob"), "not-wanted", "bob does not")
}

// TestAcceptance_ABadSumInARequirementIsToldToItsAuthorAndRefusedAtTheLobby: the
// site with the requirement's amount changed to `5 zz` is refused at validation
// naming the line and the amount, and a lobby start of it is a readable refusal.
func TestAcceptance_ABadSumInARequirementIsToldToItsAuthorAndRefusedAtTheLobby(t *testing.T) {
	bad := hasSiteYAML(t, "has: { coins: 5 gp }", "has: { coins: 5 zz }")
	raw := dungeonstest.AsKey(t, bad, hasSite, badSumKey)

	s := newBadSumScene(t, func(r dungeons.Registry) dungeons.Registry { return r })
	resp := s.put(string(raw), true)
	require.NotEmpty(t, resp.GetErrors(), "validation refuses it")
	var told bool
	for _, e := range resp.GetErrors() {
		if strings.Contains(e.GetMessage(), "pay-toll") && strings.Contains(e.GetMessage(), "5 zz") {
			told = true
		}
	}
	require.True(t, told, "the message names the line and the amount: %v", resp.GetErrors())

	compiled, err := sessionworld.Compile(raw)
	require.NoError(t, err, "the site compiles: the unit is the session's to refuse")
	launch := newBadSumScene(t, func(real dungeons.Registry) dungeons.Registry {
		return stubbedRegistry{Registry: real, entry: &dungeons.Entry{
			Key: badSumKey, Name: "requires", YAML: raw, Dungeon: compiled, SingleRoom: true,
		}}
	})
	err = launch.start(badSumKey)
	require.Error(t, err, "the launch is refused")
	require.NotEqual(t, codes.Internal, status.Code(err), "a refusal, not a fault: %v", err)
	require.Contains(t, status.Convert(err).Message(), "5 zz")
}
