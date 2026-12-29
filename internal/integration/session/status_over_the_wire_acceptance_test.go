package session_test

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	sdk "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/session"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
	storypb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha2"
	characterpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/v1alpha2/character"
	encounterv2pb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/v1alpha2/encounter"
	"github.com/KirkDiggler/rpg-api/internal/auth"
	"github.com/KirkDiggler/rpg-api/internal/entities"
	characterhandler "github.com/KirkDiggler/rpg-api/internal/handlers/dnd5e/v2/character"
	characterrepo "github.com/KirkDiggler/rpg-api/internal/repositories/character"
	"github.com/KirkDiggler/rpg-api/internal/sessionworld"
)

// A THING GIVES A STATUS THAT STAYS, AND A STATUS GIVES DISADVANTAGE, OVER THE
// WIRE (rpg-project#1558, story #1448): the session module's two small sites
// testdata/a-thing-gives-a-status-walk.yaml and
// testdata/a-status-gives-disadvantage-walk.yaml are read from the pinned
// module as test data and played through the handlers.
//
// Every scene builds its sheets and launches BEFORE its first door. After that,
// state changes only through doors: a line said (Speak), a thing used
// (Activate), a lock tried (Unlock), a turn ended (EndTurn). Nothing stored is
// written by a test. The only thing a test decides is the d20: the dice arm
// a queue of faces just before the door that rolls them.

const (
	statusRun      = "a-thing-gives-a-status-run"
	statusTonicSit = "a-thing-gives-a-status-walk"
	statusCurseSit = "a-status-gives-disadvantage-walk"
	statusGuard    = "guard-1"
	statusLockedID = "26369b41-e58f-475d-963a-95086d4cd868"

	tonicBull    = "Bull's strength · Bull's tonic"
	bullStrength = "Bull's strength"
	tonicUsedUp  = "You use up: Bull's tonic."
	tonicGot     = "You receive: Bull's tonic."
)

// statusDice decides d20s from a queue armed by the test and otherwise rolls
// what usedUpDice rolls (a d20 comes up 10, a small die its maximum).
type statusDice struct {
	mu    sync.Mutex
	d20s  []int
	spent []int
}

func (d *statusDice) Roll(ctx context.Context, size int) (int, error) {
	d.mu.Lock()
	if size == 20 && len(d.d20s) > 0 {
		face := d.d20s[0]
		d.d20s = d.d20s[1:]
		d.spent = append(d.spent, face)
		d.mu.Unlock()
		return face, nil
	}
	d.mu.Unlock()
	return (&usedUpDice{}).Roll(ctx, size)
}

// arm decides the next d20s, in order.
func (d *statusDice) arm(faces ...int) {
	d.mu.Lock()
	d.d20s, d.spent = faces, nil
	d.mu.Unlock()
}

// left is how many armed faces nobody has rolled.
func (d *statusDice) left() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return len(d.d20s)
}

type statusScene struct {
	t    *testing.T
	h    *acceptanceHarness
	dice *statusDice
}

// statusWorldText is the world's list the session's testdata site plays in,
// `<site>.world.yaml` beside it (rpg-project#1932); an empty list when the
// site has none.
func statusWorldText(t *testing.T, site string) []byte {
	t.Helper()
	out, err := exec.CommandContext(context.Background(), "go", "list", "-m", "-f", "{{.Dir}}", sessionModule).Output()
	require.NoError(t, err, "the session module is pinned")
	raw, err := os.ReadFile(filepath.Join(strings.TrimSpace(string(out)), "testdata", site+".world.yaml"))
	if errors.Is(err, fs.ErrNotExist) {
		return []byte("statuses:\n")
	}
	require.NoError(t, err)
	return raw
}

func statusSiteText(t *testing.T, site string) string {
	t.Helper()
	out, err := exec.CommandContext(context.Background(), "go", "list", "-m", "-f", "{{.Dir}}", sessionModule).Output()
	require.NoError(t, err, "the session module is pinned")
	raw, err := os.ReadFile(filepath.Join(strings.TrimSpace(string(out)), "testdata", site+".yaml"))
	require.NoError(t, err)
	return string(raw)
}

// newStatusScene saves the sheets (40 of 40 hit points) and launches the site
// under its key. changes are text replacements of the site (old, new pairs).
func newStatusScene(t *testing.T, site string, members []string, changes ...string) *statusScene {
	t.Helper()
	text := statusSiteText(t, site)
	for i := 0; i+1 < len(changes); i += 2 {
		require.Contains(t, text, changes[i], "the site has the text being changed")
		text = strings.Replace(text, changes[i], changes[i+1], 1)
	}
	dungeon, err := sessionworld.Compile([]byte(text))
	require.NoError(t, err)

	dice := &statusDice{}
	h := newAcceptanceHarnessWithDice(t, dice)
	for _, id := range members {
		sheet := armedFighter(id, playerOf(id))
		sheet.HitPoints, sheet.MaxHitPoints = 40, 40
		_, err = h.charRepo.Create(context.Background(), characterrepo.CreateInput{Character: &entities.Character{Data: sheet}})
		require.NoError(t, err)
	}
	// The session's site plays in the world its author wrote beside it: a
	// world of its own, since another site's world may write an id otherwise.
	siteWorld := "status-world-" + site
	require.NoError(t, h.listInWorld(siteWorld, statusWorldText(t, site)))
	_, err = h.manager.Manager.Launch(context.Background(), &sdk.LaunchInput{
		Session: statusRun, World: siteWorld, Dungeon: dungeon.Spec, DungeonKey: site, Party: members,
	})
	require.NoError(t, err)
	return &statusScene{t: t, h: h, dice: dice}
}

func (s *statusScene) ctx(member string) context.Context {
	return auth.WithPlayerID(context.Background(), playerOf(member))
}

func (s *statusScene) say(member, line string) {
	s.t.Helper()
	_, err := speakAsOffered(s.ctx(member), s.t, s.h, statusRun, member, statusGuard, line)
	require.NoError(s.t, err, "%s says %s", member, line)
}

func (s *statusScene) afford(member string) []*sessionpb.Declaration {
	s.t.Helper()
	out, err := s.h.handler.Afford(s.ctx(member), &sessionpb.AffordRequest{Session: statusRun, Member: member})
	require.NoError(s.t, err)
	return out.GetDeclarations()
}

// row is the Activate declaration Afford carries under the ability's name.
func (s *statusScene) row(member, name string) *sessionpb.Declaration {
	s.t.Helper()
	for _, d := range s.afford(member) {
		if d.GetVerb() == sessionpb.Verb_VERB_ACTIVATE && d.GetAbility().GetName() == name {
			return d
		}
	}
	return nil
}

// activateRow is Activate on the declaration the row carries, fresh.
func (s *statusScene) activateErr(member, name string) error {
	s.t.Helper()
	d := s.row(member, name)
	require.NotNil(s.t, d, "%s is offered %q", member, name)
	_, err := s.h.handler.Activate(s.ctx(member), &sessionpb.ActivateRequest{
		Session: statusRun, Member: member, DeclarationId: d.GetId(),
	})
	return err
}

func (s *statusScene) character(member string) *encounterv2pb.CharacterData {
	s.t.Helper()
	doors, err := characterhandler.New(&characterhandler.HandlerConfig{CharacterService: newAcceptanceCharacterService(s.t, s.h)})
	require.NoError(s.t, err)
	got, err := doors.GetCharacterData(s.ctx(member), &characterpb.GetCharacterDataRequest{CharacterId: member})
	require.NoError(s.t, err)
	return got.GetCharacter()
}

// held is the condition rows the character read carries under that name: how
// a member's held statuses cross the wire.
func (s *statusScene) held(member, name string) []*encounterv2pb.ConditionView {
	s.t.Helper()
	var rows []*encounterv2pb.ConditionView
	for _, c := range s.character(member).GetConditions() {
		if c.GetName() == name {
			rows = append(rows, c)
		}
	}
	return rows
}

// items is the inventory rows of that name the character read carries.
func (s *statusScene) items(member, name string) []*encounterv2pb.Item {
	s.t.Helper()
	var rows []*encounterv2pb.Item
	for _, row := range s.character(member).GetInventory() {
		if row.GetName() == name {
			rows = append(rows, row)
		}
	}
	return rows
}

func (s *statusScene) shown(member string) []string {
	s.t.Helper()
	var words []string
	for _, a := range storyOf(s.ctx(member), s.t, s.h.story, statusRun, member) {
		if show := a.GetShow(); show != nil {
			words = append(words, show.GetWords())
		}
	}
	return words
}

// doorRolls is every door act's roll in the member's story, in order.
func (s *statusScene) doorRolls(member string) []*storypb.Roll {
	s.t.Helper()
	var out []*storypb.Roll
	for _, a := range storyOf(s.ctx(member), s.t, s.h.story, statusRun, member) {
		if d := a.GetDoor(); d != nil && d.GetRoll() != nil {
			out = append(out, d.GetRoll())
		}
	}
	return out
}

// unlock tries the locked servants' door with the d20s decided.
// lockedDoor is the id the doors read gives the locked servants' door.
func (s *statusScene) lockedDoor(member string) string {
	s.t.Helper()
	out, err := s.h.handler.GetDoors(s.ctx(member), &sessionpb.GetDoorsRequest{Session: statusRun, Member: member})
	require.NoError(s.t, err)
	for _, d := range out.GetDoors() {
		if strings.HasSuffix(d.GetDoor(), "/"+statusLockedID) {
			return d.GetDoor()
		}
	}
	require.FailNow(s.t, "the doors read lists the locked door")
	return ""
}

func (s *statusScene) unlock(member string, faces ...int) *sessionpb.UnlockResponse {
	s.t.Helper()
	door := s.lockedDoor(member)
	s.dice.arm(faces...)
	out, err := s.h.handler.Unlock(s.ctx(member), &sessionpb.UnlockRequest{Session: statusRun, Member: member, Door: door})
	require.NoError(s.t, err)
	require.Zero(s.t, s.dice.left(), "every decided face was rolled")
	return out
}

func logRoll(t *testing.T, who string, r *storypb.Roll) {
	t.Helper()
	t.Logf("%s roll: expr=%s dice=%v total=%d against=%d terms=%v influences=%v", who, r.GetExpression(), r.GetDice(), r.GetTotal(), r.GetAgainst(), r.GetTerms(), r.GetInfluences())
}

// Test 1. Given the tonic by the guard's line, in a fight, Afford carries the
// declaration named for the status and the thing, available, in the bonus slot.
func TestAcceptance_AGivenTonicIsOfferedAsAStatusRowCostingABonusAction(t *testing.T) {
	s := newStatusScene(t, statusTonicSit, []string{"alice"}, "stance: neutral # sparrers", "stance: hostile # sparrers")
	s.say("alice", "give-tonic")
	_, err := s.h.handler.Turn(s.ctx("alice"), &sessionpb.TurnRequest{Session: statusRun, Member: "alice"})
	require.NoError(t, err)

	row := s.row("alice", tonicBull)
	require.NotNil(t, row, "Afford carries the tonic's row")
	require.True(t, row.GetAvailable())
	t.Logf("tonic row: slot=%v cost=%v ref=%s", row.GetSlot(), row.GetCost(), row.GetAbility().GetRef())
	require.Equal(t, sessionpb.Slot_SLOT_BONUS, row.GetSlot(), "it costs a bonus action")
}

// Test 2. Activate holds the status (the character read's condition row, the
// reader first shown to return a status a line gave); the user's stream alone
// says the tonic is used up.
func TestAcceptance_UsingATonicHoldsTheStatusAndTellsTheUserAlone(t *testing.T) {
	s := newStatusScene(t, statusTonicSit, []string{"alice", "bob"})
	s.say("alice", "give-tonic")
	s.say("bob", "give-tonic")
	s.say("bob", "bull-me")

	bobHeld := s.held("bob", bullStrength)
	require.Len(t, bobHeld, 1, "a line gave bob the status and the character read carries it")
	require.Equal(t, "guard-1", bobHeld[0].GetSourceMember())
	// Absence: the same reader (s.held, by name) returned bob's row above.
	require.Empty(t, s.held("alice", bullStrength), "alice holds none before she uses the tonic")

	require.NoError(t, s.activateErr("alice", tonicBull))

	aliceHeld := s.held("alice", bullStrength)
	require.Len(t, aliceHeld, 1, "the tonic's status is held, by the same reader")
	require.Equal(t, "alice", aliceHeld[0].GetSourceMember())
	t.Logf("alice's held row (rounds left are not carried): %v", aliceHeld[0])

	require.Equal(t, 1, countOf(s.shown("alice"), tonicUsedUp), "alice's stream says she used it up")
	require.Contains(t, s.shown("bob"), tonicGot, "bob's stream carries a shown sentence of the same kind")
	require.Zero(t, countOf(s.shown("bob"), tonicUsedUp), "and not alice's used-up sentence")
}

// Test 3. A second tonic while the status is held is refused because it is
// held, with its code and its text; the tonic is not spent.
func TestAcceptance_ASecondTonicWhileHeldIsRefusedBecauseHeldAndNotSpent(t *testing.T) {
	s := newStatusScene(t, statusTonicSit, []string{"alice"})
	s.say("alice", "give-tonic")
	s.say("alice", "give-second-tonic")
	require.Len(t, s.items("alice", "Bull's tonic"), 2, "two tonics before")

	require.NoError(t, s.activateErr("alice", tonicBull))
	require.Len(t, s.held("alice", bullStrength), 1, "the status is held")
	left := s.items("alice", "Bull's tonic")
	require.Len(t, left, 1, "the first tonic is gone from the inventory")
	require.Contains(t, left[0].GetStatLine(), "1 of 1 charges")

	// A FRESH declaration, read after the status is held.
	d := s.row("alice", tonicBull)
	require.NotNil(t, d, "the second tonic is still offered")
	t.Logf("second row: available=%v why=%v", d.GetAvailable(), d.GetWhy())
	_, err := s.h.handler.Activate(s.ctx("alice"), &sessionpb.ActivateRequest{
		Session: statusRun, Member: "alice", DeclarationId: d.GetId(),
	})
	require.Error(t, err)
	st, ok := status.FromError(err)
	require.True(t, ok, "a refusal is a status error")
	require.Equal(t, codes.FailedPrecondition, st.Code())
	require.Equal(t, "Already holding Bull's strength.", st.Message(), "the reason is the held status, as its sentence")

	after := s.items("alice", "Bull's tonic")
	require.Len(t, after, 1, "the second tonic is still in the inventory, by the reader that showed the first gone")
	require.Contains(t, after[0].GetStatLine(), "1 of 1 charges", "with its charge")
}

// rollOf is the one d20 term of a check's or an attack's told roll.
func rollOf(t *testing.T, r *storypb.Roll) *storypb.RollDiceTerm {
	t.Helper()
	require.NotNil(t, r)
	require.Len(t, r.GetTerms(), 1, "one d20 pool")
	require.Equal(t, int32(20), r.GetTerms()[0].GetDieSize())
	return r.GetTerms()[0]
}

// Test 4. A strength check at the locked door: the tonic holder's is told with
// two faces and the higher kept; a plain member's carries one face; a cursed
// member's, on the other site, the lower kept.
func TestAcceptance_AStrengthCheckAtTheLockedDoorIsToldWithTwoFacesAndWhichWasKept(t *testing.T) {
	t.Run("holder and plain", func(t *testing.T) {
		s := newStatusScene(t, statusTonicSit, []string{"alice", "bob"})
		s.say("alice", "give-tonic")
		require.NoError(t, s.activateErr("alice", tonicBull))

		s.unlock("alice", 4, 9)
		rolls := s.doorRolls("alice")
		require.Len(t, rolls, 1)
		held := rolls[0]
		logRoll(t, "holder", held)
		term := rollOf(t, held)
		require.Equal(t, []int32{4, 9}, term.GetRolled(), "both faces")
		require.Equal(t, []int32{1}, term.GetKeptIndices(), "the second, the higher, kept")
		require.Equal(t, []int32{9}, term.GetFaces())
		require.Equal(t, int32(12), held.GetTotal(), "9 and strength 3")
		require.Len(t, held.GetInfluences(), 1)
		require.Equal(t, storypb.InfluenceKind_INFLUENCE_KIND_ADVANTAGE, held.GetInfluences()[0].GetKind())
		require.Equal(t, bullStrength, held.GetInfluences()[0].GetName())

		// bob: the same readers (doorRolls, the term's kept indices and the
		// roll's influences) returned something for alice above.
		s.unlock("bob", 6)
		rolls = s.doorRolls("bob")
		require.Len(t, rolls, 2, "bob's story carries both tries")
		plain := rolls[1]
		logRoll(t, "plain", plain)
		pterm := rollOf(t, plain)
		require.Equal(t, []int32{6}, pterm.GetRolled(), "one face")
		require.Empty(t, pterm.GetKeptIndices(), "no kept record")
		require.Empty(t, plain.GetInfluences(), "no influence")
		require.Equal(t, int32(9), plain.GetTotal())
	})
	t.Run("cursed", func(t *testing.T) {
		s := newStatusScene(t, statusCurseSit, []string{"alice"})
		s.say("alice", "curse-me")
		s.unlock("alice", 17, 5)
		rolls := s.doorRolls("alice")
		require.Len(t, rolls, 1)
		cursed := rolls[0]
		logRoll(t, "cursed", cursed)
		term := rollOf(t, cursed)
		require.Equal(t, []int32{17, 5}, term.GetRolled(), "both faces")
		require.Equal(t, []int32{1}, term.GetKeptIndices(), "the second, the lower, kept")
		require.Equal(t, []int32{5}, term.GetFaces())
		require.Equal(t, int32(8), cursed.GetTotal(), "5 and strength 3")
		require.Len(t, cursed.GetInfluences(), 1)
		require.Equal(t, storypb.InfluenceKind_INFLUENCE_KIND_DISADVANTAGE, cursed.GetInfluences()[0].GetKind())
		require.Equal(t, "Cursed", cursed.GetInfluences()[0].GetName())
	})
}

// Test 5. A member a line marked is attacked by the creature: two faces, the
// lower kept, told with the status as the disadvantage's source.
func TestAcceptance_AMarkedMemberIsAttackedWithTwoFacesAndTheLowerKept(t *testing.T) {
	s := newStatusScene(t, statusCurseSit, []string{"alice"}, "stance: neutral # sparrers", "stance: hostile # sparrers")
	s.say("alice", "mark-me")
	require.Len(t, s.held("alice", "Marked"), 1, "the line's status is held")

	_, err := s.h.handler.Turn(s.ctx("alice"), &sessionpb.TurnRequest{Session: statusRun, Member: "alice"})
	require.NoError(t, err)
	s.dice.arm(17, 4)
	_, err = s.h.handler.EndTurn(s.ctx("alice"), &sessionpb.EndTurnRequest{
		Session: statusRun, Member: "alice",
		DeclarationId: currentDeclarationID(s.ctx("alice"), t, s.h.handler, statusRun, "alice", sessionpb.Verb_VERB_END_TURN),
	})
	require.NoError(t, err)
	require.Zero(t, s.dice.left(), "both decided faces were rolled")

	var swings []*storypb.AttackAct
	for _, a := range storyOf(s.ctx("alice"), t, s.h.story, statusRun, "alice") {
		if at := a.GetAttack(); at != nil && at.GetBy().GetId() == "sparrer" {
			swings = append(swings, at)
		}
	}
	require.Len(t, swings, 1, "the creature swings once")
	require.Equal(t, "alice", swings[0].GetTo().GetId())
	roll := swings[0].GetRoll()
	logRoll(t, "attack", roll)
	term := rollOf(t, roll)
	require.Equal(t, []int32{17, 4}, term.GetRolled(), "both faces")
	require.Equal(t, []int32{1}, term.GetKeptIndices(), "the second, the lower, kept")
	require.Equal(t, []int32{4}, term.GetFaces())
	require.Len(t, roll.GetInfluences(), 1)
	require.Equal(t, storypb.InfluenceKind_INFLUENCE_KIND_DISADVANTAGE, roll.GetInfluences()[0].GetKind())
	require.Equal(t, "Marked", roll.GetInfluences()[0].GetName())
}
