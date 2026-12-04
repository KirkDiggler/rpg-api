package session_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	sdk "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/session"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
	characterpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/v1alpha2/character"
	encounterv2pb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/v1alpha2/encounter"
	"github.com/KirkDiggler/rpg-api/internal/auth"
	"github.com/KirkDiggler/rpg-api/internal/entities"
	characterhandler "github.com/KirkDiggler/rpg-api/internal/handlers/dnd5e/v2/character"
	characterrepo "github.com/KirkDiggler/rpg-api/internal/repositories/character"
	"github.com/KirkDiggler/rpg-api/internal/sessionworld"
)

// A THING USED FROM THE PACK IS GONE WHEN SPENT, OVER THE WIRE
// (rpg-project#1542, story #1448): the session module's own small site
// testdata/a-thing-is-used-up-walk.yaml is read from the pinned module as test
// data and played through the handlers. Free roam: no fight, no turn clock.
//
// Every scene saves its two sheets (full hit points) and launches BEFORE its
// first door. After that, state changes only through doors: a line said
// (Speak), a prop used (Interact), a decided blow (Attack), a thing used
// (Activate). No hit points or items are written by the test.

const (
	usedUpRun   = "a-thing-is-used-up-run"
	usedUpSite  = "a-thing-is-used-up-walk"
	usedUpGuard = "guard-1"

	draughtRow = "Second Wind · Healing draught"
	cloakRow   = "Second Wind · Lieutenant's cloak"
	tonicRow   = "Second Wind · Tonic"

	usedUpWords = "You use up: Healing draught."
	receiveWord = "You receive: Healing draught."
)

// usedUpDice decides the blow: while strike is set every d20 is a 20 (a
// critical hit), so a longsword of two d8 at 8 and +3 takes 19. Every other
// die larger than ten rolls 10 (the draught's d10 heals 10), and the rest roll
// their maximum.
type usedUpDice struct {
	mu     sync.Mutex
	strike bool
}

func (d *usedUpDice) Roll(_ context.Context, size int) (int, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if size == 20 && d.strike {
		return 20, nil
	}
	if size > 10 {
		return 10, nil
	}
	return size, nil
}

func (d *usedUpDice) setStrike(on bool) {
	d.mu.Lock()
	d.strike = on
	d.mu.Unlock()
}

type usedUpScene struct {
	t    *testing.T
	h    *acceptanceHarness
	dice *usedUpDice
}

// newUsedUpScene is the fixture: alice and bob, 40 of 40 hit points, saved
// and launched on the session module's site.
func newUsedUpScene(t *testing.T) *usedUpScene {
	t.Helper()
	out, err := exec.CommandContext(context.Background(), "go", "list", "-m", "-f", "{{.Dir}}", sessionModule).Output()
	require.NoError(t, err, "the session module is pinned")
	raw, err := os.ReadFile(filepath.Join(strings.TrimSpace(string(out)), "testdata", "a-thing-is-used-up-walk.yaml"))
	require.NoError(t, err)
	dungeon, err := sessionworld.Compile(raw)
	require.NoError(t, err)

	dice := &usedUpDice{}
	h := newAcceptanceHarnessWithDice(t, dice)
	for _, c := range []struct{ id, player string }{{"alice", givenAlice}, {"bob", givenBob}} {
		sheet := armedFighter(c.id, c.player)
		sheet.HitPoints, sheet.MaxHitPoints = 40, 40
		_, err = h.charRepo.Create(auth.WithPlayerID(context.Background(), c.player), characterrepo.CreateInput{
			Character: &entities.Character{Data: sheet},
		})
		require.NoError(t, err)
	}
	// Launched under its site key, as the lobby launches a served site: a given
	// item is stamped with the key and the site's version.
	_, err = h.manager.Manager.Launch(context.Background(), &sdk.LaunchInput{
		Session: usedUpRun, Dungeon: dungeon.Spec, DungeonKey: usedUpSite, Party: []string{"alice", "bob"},
	})
	require.NoError(t, err)
	return &usedUpScene{t: t, h: h, dice: dice}
}

func (s *usedUpScene) ctx(member string) context.Context {
	return auth.WithPlayerID(context.Background(), playerOf(member))
}

func (s *usedUpScene) say(member, line string) {
	s.t.Helper()
	_, err := speakAsOffered(s.ctx(member), s.t, s.h, usedUpRun, member, usedUpGuard, line)
	require.NoError(s.t, err, "%s says %s", member, line)
}

func (s *usedUpScene) takeTonic(member string) {
	s.t.Helper()
	_, err := interactWith(s.t, s.h, usedUpRun, member, playerOf(member), "tonic-shelf", "take-tonic")
	require.NoError(s.t, err, "%s takes the tonic", member)
}

// hurt is a decided blow through the Attack door, bob's critical longsword on
// alice, 19 off her 40.
func (s *usedUpScene) hurt() {
	s.t.Helper()
	id := ""
	for _, d := range s.afford("bob") {
		if d.GetVerb() == sessionpb.Verb_VERB_ATTACK {
			id = d.GetId()
		}
	}
	require.NotEmpty(s.t, id, "bob is offered a swing")
	s.dice.setStrike(true)
	out, err := s.h.handler.Attack(s.ctx("bob"), &sessionpb.AttackRequest{
		Session: usedUpRun, Attacker: "bob", Target: "alice", DeclarationId: id,
	})
	s.dice.setStrike(false)
	require.NoError(s.t, err)
	require.Equal(s.t, int32(19), out.GetDamage(), "a critical longsword: two d8 of 8 and 3")
}

func (s *usedUpScene) afford(member string) []*sessionpb.Declaration {
	s.t.Helper()
	out, err := s.h.handler.Afford(s.ctx(member), &sessionpb.AffordRequest{Session: usedUpRun, Member: member})
	require.NoError(s.t, err)
	return out.GetDeclarations()
}

// abilityRows is the Activate declarations Afford carries, by the ability's name.
func (s *usedUpScene) abilityRows(member string) map[string]*sessionpb.Declaration {
	s.t.Helper()
	rows := map[string]*sessionpb.Declaration{}
	for _, d := range s.afford(member) {
		if d.GetVerb() == sessionpb.Verb_VERB_ACTIVATE && d.GetAbility().GetName() != "" {
			rows[d.GetAbility().GetName()] = d
		}
	}
	return rows
}

func (s *usedUpScene) activate(member, row string) {
	s.t.Helper()
	d, ok := s.abilityRows(member)[row]
	require.True(s.t, ok, "%s is offered %q", member, row)
	_, err := s.h.handler.Activate(s.ctx(member), &sessionpb.ActivateRequest{
		Session: usedUpRun, Member: member, DeclarationId: d.GetId(),
	})
	require.NoError(s.t, err)
}

// character is the character read the page uses (the v2 character data).
func (s *usedUpScene) character(member string) *encounterv2pb.CharacterData {
	s.t.Helper()
	doors, err := characterhandler.New(&characterhandler.HandlerConfig{CharacterService: newAcceptanceCharacterService(s.t, s.h)})
	require.NoError(s.t, err)
	got, err := doors.GetCharacterData(s.ctx(member), &characterpb.GetCharacterDataRequest{CharacterId: member})
	require.NoError(s.t, err)
	return got.GetCharacter()
}

// inventoryNames is the names on the character read's inventory list.
func (s *usedUpScene) inventoryNames(member string) []string {
	s.t.Helper()
	rows := s.character(member).GetInventory()
	names := make([]string, 0, len(rows))
	for _, row := range rows {
		names = append(names, row.GetName())
	}
	return names
}

func (s *usedUpScene) hitPoints(member string) int32 {
	s.t.Helper()
	return s.character(member).GetHitPoints().GetCurrent()
}

// shown is the words of the show acts in the member's own story.
func (s *usedUpScene) shown(member string) []string {
	s.t.Helper()
	var words []string
	for _, a := range storyOf(s.ctx(member), s.t, s.h.story, usedUpRun, member) {
		if show := a.GetShow(); show != nil {
			words = append(words, show.GetWords())
		}
	}
	return words
}

// activations is how many activation acts are in the member's own story.
func (s *usedUpScene) activations(member string) int {
	s.t.Helper()
	n := 0
	for _, a := range storyOf(s.ctx(member), s.t, s.h.story, usedUpRun, member) {
		if a.GetActivate() != nil {
			n++
		}
	}
	return n
}

// Test 1. Given the draught by the guard's line with nothing equipped,
// Afford carries its ability's row, available; the cloak, owned and not worn,
// grants none.
func TestAcceptance_AGivenDraughtIsOfferedFromThePackAndAnUnwornCloakIsNot(t *testing.T) {
	s := newUsedUpScene(t)
	s.say("alice", "give-draught")
	s.say("alice", "give-cloak")

	rows := s.abilityRows("alice")
	draught, ok := rows[draughtRow]
	require.True(t, ok, "Afford carries the draught's row with nothing worn: %v", rows)
	require.True(t, draught.GetAvailable(), "and it is available")
	require.Nil(t, draught.GetWhy(), "an available row carries no refusal")

	// The positive for the absence: the same character read lists the cloak,
	// and the same Afford read carries the draught's row above.
	require.Contains(t, s.inventoryNames("alice"), "Lieutenant's cloak", "she owns the cloak")
	require.NotContains(t, rows, cloakRow, "an unworn cloak grants no row")
}

// Test 2. Hurt through the Attack door, the draught's Activate heals the
// member; the member's own stream says "You use up: Healing draught." and the
// other member's stream carries the activation's act and not that sentence.
func TestAcceptance_UsingADraughtHealsAndTellsTheUserAlone(t *testing.T) {
	s := newUsedUpScene(t)
	s.say("alice", "give-draught")
	s.say("bob", "give-draught")
	require.Contains(t, s.shown("alice"), receiveWord, "alice is shown what she received")
	s.hurt()
	require.Equal(t, int32(21), s.hitPoints("alice"), "40 less the blow's 19, read over the wire")

	s.activate("alice", draughtRow)

	require.Equal(t, int32(32), s.hitPoints("alice"), "21 plus the d10 (a 10) plus the draught's 1")
	require.Equal(t, 1, countOf(s.shown("alice"), usedUpWords), "alice's stream says she used it up, once")
	require.Equal(t, 1, s.activations("alice"), "and carries the activation's act")

	// Bob's stream: the positive first (his own receipt and the activation's
	// act reach him), then the absence of alice's sentence.
	require.Contains(t, s.shown("bob"), receiveWord, "bob's stream carries what he was shown")
	require.Equal(t, 1, s.activations("bob"), "bob's stream carries alice's activation act")
	require.Zero(t, countOf(s.shown("bob"), usedUpWords), "and not the sentence that is alice's alone")
}

// Test 3. After the use the character read no longer lists the draught and
// Afford no longer carries its row.
func TestAcceptance_AUsedUpDraughtIsOffTheCharacterAndNotOffered(t *testing.T) {
	s := newUsedUpScene(t)
	s.say("alice", "give-draught")
	s.say("alice", "give-cloak")
	s.takeTonic("alice")
	require.Contains(t, s.inventoryNames("alice"), "Healing draught", "the character lists the draught before")
	require.Contains(t, s.abilityRows("alice"), draughtRow, "and Afford carries its row")
	s.hurt()

	s.activate("alice", draughtRow)

	// The character read lists what is still hers (positive), then not the
	// draught.
	names := s.inventoryNames("alice")
	require.Contains(t, names, "Lieutenant's cloak", "the character still lists the cloak")
	require.Contains(t, names, "Tonic", "and the tonic")
	require.NotContains(t, names, "Healing draught", "the draught is gone from the character")
	// Afford, the same read before and after: the tonic's row is still there.
	rows := s.abilityRows("alice")
	require.Contains(t, rows, tonicRow, "Afford still carries the tonic's row")
	require.NotContains(t, rows, draughtRow, "and not the draught's")
}

// Test 4. A tonic's one charge refills on a short rest, so the used tonic
// stays on the character and its row is unavailable with the engine's reason.
func TestAcceptance_AUsedTonicStaysAndItsRowSaysItHasNoChargesLeft(t *testing.T) {
	s := newUsedUpScene(t)
	s.takeTonic("alice")
	before := s.abilityRows("alice")[tonicRow]
	require.NotNil(t, before, "Afford carries the tonic's row")
	require.True(t, before.GetAvailable(), "available while it has its charge")
	s.hurt()

	s.activate("alice", tonicRow)

	require.Contains(t, s.inventoryNames("alice"), "Tonic", "the used tonic stays on the character")
	row := s.abilityRows("alice")[tonicRow]
	require.NotNil(t, row, "and Afford still carries its row")
	require.False(t, row.GetAvailable(), "which is unavailable")
	require.NotNil(t, row.GetWhy(), "with a reason")
	t.Logf("why: reason=%v text=%q", row.GetWhy().GetReason(), row.GetWhy().GetText())
	require.Equal(t, "the Tonic has no charges left", row.GetWhy().GetText())
	// The same stream holds a shown sentence of the same kind (positive), then
	// not the used-up sentence.
	require.Equal(t, 1, countOf(s.shown("alice"), "You receive: Tonic."), "alice's stream holds her receipt of the tonic")
	require.Zero(t, countOf(s.shown("alice"), "You use up: Tonic."), "and not that the tonic is used up")
}

func countOf(words []string, want string) int {
	n := 0
	for _, w := range words {
		if w == want {
			n++
		}
	}
	return n
}
