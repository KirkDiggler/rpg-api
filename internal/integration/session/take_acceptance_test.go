package session_test

import (
	"bytes"
	"context"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/refs"
	sdk "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/session"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
	storypb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha2"
	characterpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/v1alpha2/character"
	"github.com/KirkDiggler/rpg-api/internal/auth"
	"github.com/KirkDiggler/rpg-api/internal/entities"
	recordhandler "github.com/KirkDiggler/rpg-api/internal/handlers/dnd5e/session/v1alpha2"
	characterhandler "github.com/KirkDiggler/rpg-api/internal/handlers/dnd5e/v2/character"
	characterrepo "github.com/KirkDiggler/rpg-api/internal/repositories/character"
	"github.com/KirkDiggler/rpg-api/internal/sandboxseed"
	"github.com/KirkDiggler/rpg-api/internal/sessionworld"
)

const (
	takeSite = "a-take-lands-on-the-sheet-site"
	takeRun  = "a-take-lands-run"
	handOver = "You hand over: "
	received = "You receive: "
)

// takeSiteYAML is the session module's own small site for a row that takes a
// thing, read from the pinned module as test data.
func takeSiteYAML(t *testing.T) []byte {
	t.Helper()
	out, err := exec.CommandContext(context.Background(), "go", "list", "-m", "-f", "{{.Dir}}", sessionModule).Output()
	require.NoError(t, err, "the session module is pinned")
	raw, err := os.ReadFile(filepath.Join(strings.TrimSpace(string(out)), "testdata", takeSite+".yaml"))
	require.NoError(t, err)
	return raw
}

type takeScene struct {
	t       *testing.T
	h       *acceptanceHarness
	high    *atomic.Bool
	players map[string]string
	cleric  string
}

// newTakeScene launches the site for alice and bob; withCleric seats the
// seeded cleric (created as the seed creates it) in place of bob.
func newTakeScene(t *testing.T, withCleric bool) *takeScene {
	t.Helper()
	high := &atomic.Bool{}
	h := newAcceptanceHarnessWithDice(t, switchableDice{high: high})
	s := &takeScene{t: t, h: h, high: high, players: map[string]string{"alice": givenAlice, "bob": givenBob}}
	_, err := h.charRepo.Create(auth.WithPlayerID(context.Background(), givenAlice), characterrepo.CreateInput{
		Character: &entities.Character{Data: armedFighter("alice", givenAlice)},
	})
	require.NoError(t, err)
	second := "bob"
	if withCleric {
		made, createErr := sandboxseed.CreateSandboxCleric(auth.WithPlayerID(context.Background(), givenBob), &sandboxseed.CreateSandboxClericInput{
			Client: &handlerCharacterRPC{h: newCharacterCreationHandler(t, h)}, Identity: "toolkit-sandbox-cleric", Name: "Toolkit Sandbox Cleric",
		})
		require.NoError(t, createErr)
		second, s.cleric = made.CharacterID, made.CharacterID
		s.players[second] = givenBob
	} else {
		_, err = h.charRepo.Create(auth.WithPlayerID(context.Background(), givenBob), characterrepo.CreateInput{
			Character: &entities.Character{Data: armedFighter("bob", givenBob)},
		})
		require.NoError(t, err)
	}
	dungeon, err := sessionworld.Compile(takeSiteYAML(t))
	require.NoError(t, err)
	_, err = h.manager.Manager.Launch(context.Background(), &sdk.LaunchInput{
		Session: takeRun, Dungeon: dungeon.Spec, DungeonKey: takeSite, Party: []string{"alice", second},
	})
	require.NoError(t, err)
	return s
}

func (s *takeScene) ctx(member string) context.Context {
	return auth.WithPlayerID(context.Background(), s.players[member])
}

func (s *takeScene) say(member, line string) {
	s.t.Helper()
	_, err := speakAsOffered(s.ctx(member), s.t, s.h, takeRun, member, "guard-1", line)
	require.NoError(s.t, err, "%s says %s", member, line)
}

func (s *takeScene) offered(member, line string) bool {
	s.t.Helper()
	options := speakRowOf(s.t, s.h, takeRun, member, s.players[member]).GetSpeakOptions()
	require.NotEmpty(s.t, options, "%s is offered lines", member)
	for _, o := range options {
		if o.GetMemberId() == "guard-1" && o.GetOptionId() == line && o.GetAvailable() {
			return true
		}
	}
	return false
}

// requireNotShown is the absence of a hand-over or receipt in member's story,
// asserted over the list it is about: the story is required to be read and to
// hold acts (member is in the run and sees the line said) before it is asked
// whether any of them is the sentence.
func (s *takeScene) requireNotShown(member string) {
	s.t.Helper()
	acts := storyOf(s.ctx(member), s.t, s.h.story, takeRun, member)
	require.NotEmpty(s.t, acts, "%s's story is read and holds acts", member)
	for _, a := range acts {
		if show := a.GetShow(); show != nil {
			require.False(s.t, strings.HasPrefix(show.GetWords(), handOver) || strings.HasPrefix(show.GetWords(), received),
				"%s is shown %q", member, show.GetWords())
		}
	}
}

// shown is the words of the show acts in member's own story, in order.
func (s *takeScene) shown(member string) []string {
	s.t.Helper()
	var words []string
	for _, a := range storyOf(s.ctx(member), s.t, s.h.story, takeRun, member) {
		if show := a.GetShow(); show != nil && (strings.HasPrefix(show.GetWords(), handOver) || strings.HasPrefix(show.GetWords(), received)) {
			words = append(words, show.GetWords())
		}
	}
	return words
}

// sheet is what the page reads of a character: the names on its v2 inventory
// list (the list is required) and its wallet in copper.
func (s *takeScene) sheet(member string) (names []string, copper int32) {
	s.t.Helper()
	doors, err := characterhandler.New(&characterhandler.HandlerConfig{CharacterService: newAcceptanceCharacterService(s.t, s.h)})
	require.NoError(s.t, err)
	got, err := doors.GetCharacterData(s.ctx(member), &characterpb.GetCharacterDataRequest{CharacterId: member})
	require.NoError(s.t, err)
	require.NotEmpty(s.t, got.GetCharacter().GetInventory(), "%s's inventory list is read", member)
	for _, row := range got.GetCharacter().GetInventory() {
		names = append(names, row.GetName())
	}
	return names, got.GetCharacter().GetWallet().GetCopper()
}

func count(names []string, want string) int {
	n := 0
	for _, name := range names {
		if name == want {
			n++
		}
	}
	return n
}

// TestAcceptance_ATradeHandsTheToyOverBeforeTheKeyArrives: alice is given the toy
// and trades it for the key. She is shown what she handed over and then what she
// received, in that order; her sheet has the key and no toy; bob is shown neither.
func TestAcceptance_ATradeHandsTheToyOverBeforeTheKeyArrives(t *testing.T) {
	s := newTakeScene(t, false)

	s.say("alice", "give-toy")
	names, _ := s.sheet("alice")
	require.Equal(t, 1, count(names, "Toy soldier"), "precondition: she holds the toy")
	s.say("alice", "trade-toy")

	require.Equal(t, []string{received + "Toy soldier.", handOver + "Toy soldier.", received + "Brass key."}, s.shown("alice"),
		"the toy was handed over, then the key received")
	names, _ = s.sheet("alice")
	require.Zero(t, count(names, "Toy soldier"), "no toy")
	require.Equal(t, 1, count(names, "Brass key"), "and the key")
	s.requireNotShown("bob")
}

// TestAcceptance_AFinishedTradeIsNoLongerOfferedAndAForgedOneIsARefusal: after
// the trade alice is not offered trade-toy; saying it anyway is a readable
// refusal and nothing moves.
func TestAcceptance_AFinishedTradeIsNoLongerOfferedAndAForgedOneIsARefusal(t *testing.T) {
	s := newTakeScene(t, false)
	s.say("alice", "give-toy")
	require.True(t, s.offered("alice", "trade-toy"), "offered while she holds the toy")
	require.False(t, s.offered("bob", "trade-toy"), "never to bob, who holds none")
	var revision uint64
	for _, o := range speakRowOf(t, s.h, takeRun, "alice", givenAlice).GetSpeakOptions() {
		if o.GetMemberId() == "guard-1" && o.GetOptionId() == "trade-toy" {
			revision = o.GetRevision()
		}
	}
	s.say("alice", "trade-toy")
	require.False(t, s.offered("alice", "trade-toy"), "no longer offered")

	sheet := storedSheetOf(t, s.h.charRepo, "alice")
	story := len(storyOf(s.ctx("alice"), t, s.h.story, takeRun, "alice"))
	_, err := s.h.handler.Speak(s.ctx("alice"), &sessionpb.SpeakRequest{
		Session: takeRun, Member: "alice", Target: &sessionpb.SpeakRequest_MemberId{MemberId: "guard-1"},
		OptionId: "trade-toy", Revision: revision,
	})
	require.Error(t, err, "the forged trade is refused")
	require.NotEqual(t, codes.Internal, status.Code(err), "a refusal, not a fault: %v", err)
	require.Equal(t, codes.FailedPrecondition, status.Code(err))
	require.NotEmpty(t, status.Convert(err).Message())
	require.Equal(t, sheet, storedSheetOf(t, s.h.charRepo, "alice"), "her sheet is unchanged")
	require.Len(t, storyOf(s.ctx("alice"), t, s.h.story, takeRun, "alice"), story, "and so is her story")
}

// TestAcceptance_APaymentTakesTheSumAndIsNotOfferedBelowIt: alice is given 5 gp
// and pays the toll: shown the words, wallet zero, no longer offered it; bob,
// given 499 cp, is not offered it.
func TestAcceptance_APaymentTakesTheSumAndIsNotOfferedBelowIt(t *testing.T) {
	s := newTakeScene(t, false)
	require.False(t, s.offered("alice", "pay-toll"), "an empty wallet is not offered the toll")

	s.say("bob", "pay-499")
	require.False(t, s.offered("bob", "pay-toll"), "499 cp is one copper short")

	s.say("alice", "ask-pay")
	_, copper := s.sheet("alice")
	require.Equal(t, int32(500), copper)
	require.True(t, s.offered("alice", "pay-toll"))
	s.say("alice", "pay-toll")

	require.Equal(t, []string{received + "5 gp.", handOver + "5 gp."}, s.shown("alice"))
	_, copper = s.sheet("alice")
	require.Zero(t, copper, "the wallet reads zero copper")
	require.False(t, s.offered("alice", "pay-toll"), "and the toll is no longer offered")
}

// haggleScene is alice holding 5 gp with the seeded cleric's real Guidance on
// her, who says haggle (persuasion DC 11) while the dice are set as the test
// wants, and is asked about the die.
func haggleScene(t *testing.T, high bool) (*takeScene, *sessionpb.Declaration) {
	t.Helper()
	s := newTakeScene(t, true)
	s.say("alice", "ask-pay")
	want := refs.Spells.Guidance().String()
	afford, err := s.h.handler.Afford(s.ctx(s.cleric), &sessionpb.AffordRequest{Session: takeRun, Member: s.cleric})
	require.NoError(t, err)
	var row *sessionpb.Declaration
	for _, d := range afford.GetDeclarations() {
		if d.GetVerb() == sessionpb.Verb_VERB_CAST && d.GetSpell().GetRef() == want {
			row = d
		}
	}
	require.NotNil(t, row, "the cleric is offered a Guidance cast row")
	_, err = s.h.handler.Cast(s.ctx(s.cleric), &sessionpb.CastRequest{
		Session: takeRun, Member: s.cleric, DeclarationId: row.GetId(), Targets: []string{"alice"},
	})
	require.NoError(t, err, "the cleric casts Guidance on alice")

	s.high.Store(high)
	s.say("alice", "haggle")
	question := reactRow(s.ctx("alice"), t, s.h, takeRun, "alice")
	require.NotNil(t, question, "alice is asked about the die: the roll waits")
	_, copper := s.sheet("alice")
	require.Equal(t, int32(500), copper, "while the roll waits the wallet is unchanged")
	return s, question
}

func (s *takeScene) keep(question *sessionpb.Declaration) {
	s.t.Helper()
	_, err := s.h.handler.React(s.ctx("alice"), &sessionpb.ReactRequest{
		Session: takeRun, Member: "alice", DeclarationId: question.GetId(), Choice: sessionpb.ReactChoice_REACT_CHOICE_HOLD,
	})
	require.NoError(s.t, err)
}

// TestAcceptance_AMissedHaggleTakesTheCoinWhenTheVerdictLands: the roll waits
// (wallet unchanged), alice keeps her die, the d20 misses, and the 5 gp goes.
func TestAcceptance_AMissedHaggleTakesTheCoinWhenTheVerdictLands(t *testing.T) {
	s, question := haggleScene(t, false)
	s.keep(question)

	_, copper := s.sheet("alice")
	require.Zero(t, copper, "the missed roll took the 5 gp")
	require.Equal(t, []string{received + "5 gp.", handOver + "5 gp."}, s.shown("alice"))
}

// TestAcceptance_AMadeHaggleTakesNothing: the same scene with the d20 landing.
func TestAcceptance_AMadeHaggleTakesNothing(t *testing.T) {
	s, question := haggleScene(t, true)
	s.keep(question)

	_, copper := s.sheet("alice")
	require.Equal(t, int32(500), copper, "a made roll takes nothing")
	require.Equal(t, []string{received + "5 gp."}, s.shown("alice"), "and hands nothing over")
}

// TestAcceptance_ADrawerTakesThreeGoldFromItsPayerAlone: the shelf's pay-drawer
// through the interact door takes 3 gp and shows the words to that member alone.
func TestAcceptance_ADrawerTakesThreeGoldFromItsPayerAlone(t *testing.T) {
	s := newTakeScene(t, false)
	s.say("alice", "ask-pay")
	require.NotNil(t, interactOption(t, s.h, takeRun, "alice", givenAlice, "shelf", "pay-drawer"), "the drawer is offered")

	_, err := interactWith(t, s.h, takeRun, "alice", givenAlice, "shelf", "pay-drawer")
	require.NoError(t, err)

	_, copper := s.sheet("alice")
	require.Equal(t, int32(200), copper, "3 gp of 5 gp")
	require.Equal(t, []string{received + "5 gp.", handOver + "3 gp."}, s.shown("alice"))
	s.requireNotShown("bob")
}

// capturedLog collects what the default slog handler is told while a test runs.
type capturedLog struct{ buf *bytes.Buffer }

func (c capturedLog) Enabled(context.Context, slog.Level) bool { return true }
func (c capturedLog) Handle(_ context.Context, r slog.Record) error {
	c.buf.WriteString(r.Message + "\n")
	r.Attrs(func(a slog.Attr) bool { c.buf.WriteString(a.String() + "\n"); return true })
	return nil
}
func (c capturedLog) WithAttrs([]slog.Attr) slog.Handler { return c }
func (c capturedLog) WithGroup(string) slog.Handler      { return c }

// TestAcceptance_ATakeLeavesTheRecordTheRecord: after a take no member's act
// stream carries a bodiless act (what a beat nobody maps would become), the
// record still holds the handed_over beat, and nothing is logged as unknown or
// undecodable.
func TestAcceptance_ATakeLeavesTheRecordTheRecord(t *testing.T) {
	logged := &bytes.Buffer{}
	previous := slog.Default()
	slog.SetDefault(slog.New(capturedLog{buf: logged}))
	t.Cleanup(func() { slog.SetDefault(previous) })

	s := newTakeScene(t, false)
	s.say("alice", "ask-pay")
	s.say("alice", "pay-toll")
	require.Equal(t, []string{received + "5 gp.", handOver + "5 gp."}, s.shown("alice"))

	for _, member := range []string{"alice", "bob"} {
		acts := storyOf(s.ctx(member), t, s.h.story, takeRun, member)
		require.NotEmpty(t, acts, "%s's story is read", member)
		for _, a := range acts {
			require.NotNil(t, a.GetBody(), "every act of %s has a body", member)
		}
	}

	var handed int
	for _, e := range recordOfRun(t, s) {
		if e.GetBeat() == "handed_over" {
			handed++
		}
	}
	require.Equal(t, 1, handed, "the record keeps the handed_over beat once")

	log := strings.ToLower(logged.String())
	require.NotEmpty(t, log, "the run logged something: the capture is reading the list it is asked about")
	require.NotContains(t, log, "unknown beat")
	require.NotContains(t, log, "undecodable")
}

// recordOfRun is alice's whole record of the run as the watch reads it.
func recordOfRun(t *testing.T, s *takeScene) []*storypb.RecordEvent {
	t.Helper()
	record, err := recordhandler.New(&recordhandler.HandlerConfig{
		Manager: s.h.manager.Manager, Broker: s.h.manager.RecordBroker, Enabled: true,
	})
	require.NoError(t, err)
	page, err := record.GetRecord(s.ctx("alice"), &storypb.GetRecordRequest{Session: takeRun, Member: "alice", Limit: 500})
	require.NoError(t, err)
	require.False(t, page.GetMore())
	require.NotEmpty(t, page.GetEvents(), "the record is read")
	return page.GetEvents()
}
