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

	pb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/v1alpha1"
	characterpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/v1alpha2/character"
	"github.com/KirkDiggler/rpg-api/internal/auth"
	"github.com/KirkDiggler/rpg-api/internal/entities"
	"github.com/KirkDiggler/rpg-api/internal/handlers/dnd5e/sdkerr"
	characterhandler "github.com/KirkDiggler/rpg-api/internal/handlers/dnd5e/v2/character"
	characterrepo "github.com/KirkDiggler/rpg-api/internal/repositories/character"
	"github.com/KirkDiggler/rpg-api/internal/sessionworld"
)

const (
	givenRun    = "a-given-thing-run"
	givenSite   = "a-given-thing-lands-site"
	givenAlice  = "player-alice"
	givenBob    = "player-bob"
	givenKeyID  = "brass-key"
	givenKeyBy  = "guard-1"
	givenKeyLn  = "hand-key"
	givenPayLn  = "ask-pay"
	givenKeyMsg = "You receive: Brass key."
)

// givenSiteYAML is the session module's own small site for a row that gives a
// thing, read from the pinned module as test data (no site of this repository
// gives one), with each old/new pair applied.
func givenSiteYAML(t *testing.T, pairs ...string) []byte {
	t.Helper()
	out, err := exec.CommandContext(context.Background(), "go", "list", "-m", "-f", "{{.Dir}}", sessionModule).Output()
	require.NoError(t, err, "the session module is pinned")
	raw, err := os.ReadFile(filepath.Join(strings.TrimSpace(string(out)), "testdata", givenSite+".yaml"))
	require.NoError(t, err)
	text := string(raw)
	for i := 0; i < len(pairs); i += 2 {
		require.Contains(t, text, pairs[i], "the site has the text being changed")
		text = strings.Replace(text, pairs[i], pairs[i+1], 1)
	}
	return []byte(text)
}

type givenScene struct {
	h *acceptanceHarness
}

func newGivenScene(t *testing.T) *givenScene {
	t.Helper()
	dungeon, err := sessionworld.Compile(givenSiteYAML(t))
	require.NoError(t, err)
	h := newAcceptanceHarness(t)
	for _, c := range []struct{ id, player string }{{"alice", givenAlice}, {"bob", givenBob}} {
		_, err = h.charRepo.Create(auth.WithPlayerID(context.Background(), c.player), characterrepo.CreateInput{
			Character: &entities.Character{Data: armedFighter(c.id, c.player)},
		})
		require.NoError(t, err)
	}
	// Launched under its site key, as the lobby launches a served site: a
	// given item is stamped with the key and the site's version.
	_, err = h.manager.Manager.Launch(context.Background(), &sdk.LaunchInput{
		Session: givenRun, Dungeon: dungeon.Spec, DungeonKey: givenSite, Party: []string{"alice", "bob"},
	})
	require.NoError(t, err)
	return &givenScene{h: h}
}

func playerOf(member string) string {
	if member == "alice" {
		return givenAlice
	}
	return givenBob
}

func (s *givenScene) say(t *testing.T, member, line string) {
	t.Helper()
	_, err := speakAsOffered(auth.WithPlayerID(context.Background(), playerOf(member)), t, s.h, givenRun, member, givenKeyBy, line)
	require.NoError(t, err, "%s says %s", member, line)
}

// shown is the words of the show acts in member's own story.
func (s *givenScene) shown(t *testing.T, member string) []string {
	t.Helper()
	var words []string
	for _, a := range storyOf(auth.WithPlayerID(context.Background(), playerOf(member)), t, s.h.story, givenRun, member) {
		if show := a.GetShow(); show != nil && strings.HasPrefix(show.GetWords(), "You receive") {
			words = append(words, show.GetWords())
		}
	}
	return words
}

// keysAndWallet is what the page reads of a character: the key rows of the v2
// inventory list (it requires the list) and the wallet in copper.
func (s *givenScene) keysAndWallet(t *testing.T, member string) (keys []*struct{ Name string }, wallet int32) {
	t.Helper()
	doors, err := characterhandler.New(&characterhandler.HandlerConfig{CharacterService: newAcceptanceCharacterService(t, s.h)})
	require.NoError(t, err)
	got, err := doors.GetCharacterData(auth.WithPlayerID(context.Background(), playerOf(member)),
		&characterpb.GetCharacterDataRequest{CharacterId: member})
	require.NoError(t, err)
	require.NotEmpty(t, got.GetCharacter().GetInventory(), "%s's inventory list is read", member)
	for _, row := range got.GetCharacter().GetInventory() {
		// A given item's own id is the site's id and a stamp of the copy
		// ("brass-key-<hash>"); the row is found by its custom ref and name.
		if row.GetRef().GetModule() == "site" && row.GetName() == "Brass key" {
			require.True(t, strings.HasPrefix(row.GetRef().GetId(), givenKeyID), "a custom row of the site's key: %s", row.GetRef().GetId())
			keys = append(keys, &struct{ Name string }{row.GetName()})
		}
	}
	return keys, got.GetCharacter().GetWallet().GetCopper()
}

// TestAcceptance_AGivenKeyReachesTheOneWhoAskedAndNoOneElse: alice asks for the
// key; she is shown "You receive: Brass key." and bob is not; her character
// shows the key once on the v2 list, by name; saying it again gives nothing
// more; bob's own ask lands his key and only he is shown.
func TestAcceptance_AGivenKeyReachesTheOneWhoAskedAndNoOneElse(t *testing.T) {
	s := newGivenScene(t)
	keys, _ := s.keysAndWallet(t, "alice")
	require.Empty(t, keys, "precondition: alice holds no key")

	s.say(t, "alice", givenKeyLn)
	require.Equal(t, []string{givenKeyMsg}, s.shown(t, "alice"), "alice is shown the words, once")
	require.Empty(t, s.shown(t, "bob"), "bob is shown nothing")
	keys, _ = s.keysAndWallet(t, "alice")
	require.Len(t, keys, 1, "the key is on her list once")
	require.Equal(t, "Brass key", keys[0].Name)
	bobKeys, _ := s.keysAndWallet(t, "bob")
	require.Empty(t, bobKeys, "bob holds none")

	// Said again by the same member: nothing more.
	s.say(t, "alice", givenKeyLn)
	require.Equal(t, []string{givenKeyMsg}, s.shown(t, "alice"), "no second show")
	keys, _ = s.keysAndWallet(t, "alice")
	require.Len(t, keys, 1, "no second key")

	// Said by the second member: theirs lands, and only they are shown.
	s.say(t, "bob", givenKeyLn)
	require.Equal(t, []string{givenKeyMsg}, s.shown(t, "bob"), "bob is shown his own")
	require.Equal(t, []string{givenKeyMsg}, s.shown(t, "alice"), "alice is not shown bob's")
	bobKeys, _ = s.keysAndWallet(t, "bob")
	require.Len(t, bobKeys, 1, "his key landed")
}

// TestAcceptance_GivenCoinsRaiseTheWalletOnceAndOnlyTheirReceiverIsShown: alice
// asks for the coin; her wallet is up by five gold, said again adds nothing.
func TestAcceptance_GivenCoinsRaiseTheWalletOnceAndOnlyTheirReceiverIsShown(t *testing.T) {
	s := newGivenScene(t)
	_, before := s.keysAndWallet(t, "alice")

	s.say(t, "alice", givenPayLn)
	_, after := s.keysAndWallet(t, "alice")
	require.Equal(t, before+500, after, "five gold is 500 copper")
	require.Equal(t, []string{"You receive: 5 gp."}, s.shown(t, "alice"))
	require.Empty(t, s.shown(t, "bob"))

	s.say(t, "alice", givenPayLn)
	_, again := s.keysAndWallet(t, "alice")
	require.Equal(t, after, again, "said again, nothing more")
	require.Len(t, s.shown(t, "alice"), 1)
}

// TestAcceptance_AGivenKeyIsOneNamedThingInTheOlderInventoryMessage: the v1alpha1
// inventory message says the key with its own id, a quantity of one and its name.
func TestAcceptance_AGivenKeyIsOneNamedThingInTheOlderInventoryMessage(t *testing.T) {
	s := newGivenScene(t)
	s.say(t, "alice", givenKeyLn)

	doors := newCharacterCreationHandler(t, s.h)
	got, err := doors.GetCharacterInventory(auth.WithPlayerID(context.Background(), givenAlice),
		&pb.GetCharacterInventoryRequest{CharacterId: "alice"})
	require.NoError(t, err)
	require.NotEmpty(t, got.GetInventory(), "the inventory is read")
	var keys int
	for _, item := range got.GetInventory() {
		require.NotEmpty(t, item.GetItemId(), "no item is sent with an empty id")
		require.Positive(t, item.GetQuantity(), "no item is sent with a count of zero")
		if item.GetCustomName() == "Brass key" {
			keys++
			require.Equal(t, int32(1), item.GetQuantity())
		}
	}
	require.Equal(t, 1, keys, "the key is said once")
}

// TestAcceptance_ABadCoinUnitRefusesTheLaunchWithAReadableRefusal: the site with
// one amount changed to `5 zz` is refused at launch; mapped as the server maps a
// session refusal it is a readable refusal naming the amount, not an internal
// error.
func TestAcceptance_ABadCoinUnitRefusesTheLaunchWithAReadableRefusal(t *testing.T) {
	dungeon, err := sessionworld.Compile(givenSiteYAML(t, "coins: 5 gp", "coins: 5 zz"))
	require.NoError(t, err, "the site compiles: the unit is the session's to refuse")
	h := newAcceptanceHarness(t)
	_, err = h.charRepo.Create(auth.WithPlayerID(context.Background(), givenAlice), characterrepo.CreateInput{
		Character: &entities.Character{Data: armedFighter("alice", givenAlice)},
	})
	require.NoError(t, err)

	_, err = h.manager.Manager.Launch(context.Background(), &sdk.LaunchInput{
		Session: givenRun, Dungeon: dungeon.Spec, DungeonKey: givenSite, Party: []string{"alice"},
	})
	require.Error(t, err, "the launch is refused")

	refusal := status.Convert(sdkerr.StatusErrorFor(err, "alice"))
	require.NotEqual(t, codes.Internal, refusal.Code(), "a refusal, not a fault: %s", refusal.Message())
	require.Contains(t, refusal.Message(), "5 zz", "the message names the amount")
}
