package session_test

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	tkcharacter "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/character"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/magicitems"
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

// A THING'S EFFECT WRITTEN IN PLACE HEALS OVER THE WIRE (rpg-project#1548,
// story #1448): the session module's own small site
// testdata/a-thing-gives-an-effect-walk.yaml is read from the pinned module as
// test data and played through the handlers.
//
// Every scene builds its sheets (and, in the fight, the salve on alice's
// sheet) and launches BEFORE its first door. After that, state changes only
// through doors: a line said (Speak), a decided blow (Attack), a thing used
// (Activate). No hit points, charges or items are written by a test.

const (
	effectRun   = "a-thing-gives-an-effect-run"
	effectSite  = "a-thing-gives-an-effect-walk"
	effectGuard = "guard-1"

	potionHeal = "Heal · Potion of healing"
	salveHeal  = "Heal · Salve"
	cloakHeal  = "Heal · Mender's cloak"

	potionUsedUp = "You use up: Potion of healing."
	potionGot    = "You receive: Potion of healing."
)

type effectScene struct {
	t    *testing.T
	h    *acceptanceHarness
	dice *usedUpDice
}

func effectSiteText(t *testing.T) string {
	t.Helper()
	out, err := exec.CommandContext(context.Background(), "go", "list", "-m", "-f", "{{.Dir}}", sessionModule).Output()
	require.NoError(t, err, "the session module is pinned")
	raw, err := os.ReadFile(filepath.Join(strings.TrimSpace(string(out)), "testdata", effectSite+".yaml"))
	require.NoError(t, err)
	return string(raw)
}

// newEffectScene saves the sheets (40 of 40 hit points) and launches the site
// under its key. changes are text replacements of the site (old, new pairs).
func newEffectScene(t *testing.T, sheets []*tkcharacter.Data, changes ...string) *effectScene {
	t.Helper()
	text := effectSiteText(t)
	for i := 0; i+1 < len(changes); i += 2 {
		require.Contains(t, text, changes[i], "the site has the text being changed")
		text = strings.Replace(text, changes[i], changes[i+1], 1)
	}
	dungeon, err := sessionworld.Compile([]byte(text))
	require.NoError(t, err)

	dice := &usedUpDice{}
	h := newAcceptanceHarnessWithDice(t, dice)
	party := make([]string, 0, len(sheets))
	for _, sheet := range sheets {
		_, err = h.charRepo.Create(context.Background(), characterrepo.CreateInput{Character: &entities.Character{Data: sheet}})
		require.NoError(t, err)
		party = append(party, sheet.ID)
	}
	_, err = h.manager.Manager.Launch(context.Background(), &sdk.LaunchInput{
		Session: effectRun, Dungeon: dungeon.Spec, DungeonKey: effectSite, Party: party,
	})
	require.NoError(t, err)
	return &effectScene{t: t, h: h, dice: dice}
}

func effectFighter(id string) *tkcharacter.Data {
	sheet := armedFighter(id, playerOf(id))
	sheet.HitPoints, sheet.MaxHitPoints = 40, 40
	return sheet
}

func (s *effectScene) ctx(member string) context.Context {
	return auth.WithPlayerID(context.Background(), playerOf(member))
}

func (s *effectScene) say(member, line string) {
	s.t.Helper()
	_, err := speakAsOffered(s.ctx(member), s.t, s.h, effectRun, member, effectGuard, line)
	require.NoError(s.t, err, "%s says %s", member, line)
}

func (s *effectScene) afford(member string) []*sessionpb.Declaration {
	s.t.Helper()
	out, err := s.h.handler.Afford(s.ctx(member), &sessionpb.AffordRequest{Session: effectRun, Member: member})
	require.NoError(s.t, err)
	return out.GetDeclarations()
}

// row is the Activate declaration Afford carries under the ability's name.
func (s *effectScene) row(member, name string) *sessionpb.Declaration {
	s.t.Helper()
	for _, d := range s.afford(member) {
		if d.GetVerb() == sessionpb.Verb_VERB_ACTIVATE && d.GetAbility().GetName() == name {
			return d
		}
	}
	return nil
}

func (s *effectScene) activateErr(member, name string) error {
	s.t.Helper()
	d := s.row(member, name)
	require.NotNil(s.t, d, "%s is offered %q", member, name)
	_, err := s.h.handler.Activate(s.ctx(member), &sessionpb.ActivateRequest{
		Session: effectRun, Member: member, DeclarationId: d.GetId(),
	})
	return err
}

func (s *effectScene) activate(member, name string) {
	s.t.Helper()
	require.NoError(s.t, s.activateErr(member, name))
}

// hurt is bob's decided critical longsword on alice through the Attack door,
// 19 off her 40.
func (s *effectScene) hurt() {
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
		Session: effectRun, Attacker: "bob", Target: "alice", DeclarationId: id,
	})
	s.dice.setStrike(false)
	require.NoError(s.t, err)
	require.Equal(s.t, int32(19), out.GetDamage(), "a critical longsword: two d8 of 8 and 3")
}

func (s *effectScene) character(member string) *encounterv2pb.CharacterData {
	s.t.Helper()
	doors, err := characterhandler.New(&characterhandler.HandlerConfig{CharacterService: newAcceptanceCharacterService(s.t, s.h)})
	require.NoError(s.t, err)
	got, err := doors.GetCharacterData(s.ctx(member), &characterpb.GetCharacterDataRequest{CharacterId: member})
	require.NoError(s.t, err)
	return got.GetCharacter()
}

func (s *effectScene) hitPoints(member string) int32 {
	s.t.Helper()
	return s.character(member).GetHitPoints().GetCurrent()
}

// statLine is the words the character read's inventory row of that name
// carries ("" when the character holds none).
func (s *effectScene) statLine(member, name string) string {
	s.t.Helper()
	for _, row := range s.character(member).GetInventory() {
		if row.GetName() == name {
			return row.GetStatLine()
		}
	}
	return ""
}

func (s *effectScene) shown(member string) []string {
	s.t.Helper()
	var words []string
	for _, a := range storyOf(s.ctx(member), s.t, s.h.story, effectRun, member) {
		if show := a.GetShow(); show != nil {
			words = append(words, show.GetWords())
		}
	}
	return words
}

// healResults is every activation result in the member's own story, in order.
func (s *effectScene) healResults(member string) []*storypb.ActivationResult {
	s.t.Helper()
	var out []*storypb.ActivationResult
	for _, a := range storyOf(s.ctx(member), s.t, s.h.story, effectRun, member) {
		if act := a.GetActivate(); act != nil {
			out = append(out, act.GetResults()...)
		}
	}
	return out
}

func effectItem(t *testing.T, id, item, block string) magicitems.Data {
	t.Helper()
	compiled, err := magicitems.Compile(&magicitems.CompileInput{ID: item, Authored: json.RawMessage(block)})
	require.NoError(t, err)
	made, err := magicitems.New(id, compiled.Description, magicitems.Stamp{Site: effectSite, Item: item, Version: "v1"})
	require.NoError(t, err)
	return made
}

// Test 1. Given the potion by the guard's line with nothing equipped, Afford
// carries its row, available, costing no action; the cloak, owned and not
// worn, has no row.
func TestAcceptance_AGivenPotionIsOfferedAsAHealRowAndAnUnwornCloakIsNot(t *testing.T) {
	s := newEffectScene(t, []*tkcharacter.Data{effectFighter("alice"), effectFighter("bob")})
	s.say("alice", "give-potion")
	s.say("alice", "give-cloak")

	potion := s.row("alice", potionHeal)
	require.NotNil(t, potion, "Afford carries the potion's row with nothing worn")
	require.True(t, potion.GetAvailable())
	require.Equal(t, "dnd5e:actions:heal", potion.GetAbility().GetRef(), "the heal is an ordinary ability, named Heal")
	// What the wire says of cost is the declaration's slot (the cost list is
	// empty for a thing's ability): no action is SLOT_NONE.
	t.Logf("potion row: slot=%v cost=%v", potion.GetSlot(), potion.GetCost())
	require.Equal(t, sessionpb.Slot_SLOT_NONE, potion.GetSlot(), "it costs no action")

	// Absence: the same reader (s.row, Activate rows by ability name) returned
	// the potion's row above; the cloak is owned (the character read lists it).
	require.NotEmpty(t, s.statLine("alice", "Mender's cloak"), "she owns the cloak")
	require.Nil(t, s.row("alice", cloakHeal), "an unworn cloak has no heal row")
}

// Test 2. Hurt through the Attack door, Activate heals exactly the decided
// dice plus the bonus; both streams carry the activation with its roll; only
// the user's stream carries the used-up sentence.
func TestAcceptance_UsingAPotionHealsTheDecidedRollAndTellsTheUserAlone(t *testing.T) {
	s := newEffectScene(t, []*tkcharacter.Data{effectFighter("alice"), effectFighter("bob")})
	s.say("alice", "give-potion")
	s.say("bob", "give-potion")
	s.hurt()
	require.Equal(t, int32(21), s.hitPoints("alice"), "40 less the blow's 19")

	s.activate("alice", potionHeal)

	// d4 rolls its maximum (4, 4) under this harness: 2d4+2 is 10.
	require.Equal(t, int32(31), s.hitPoints("alice"), "21 plus 2d4+2 decided as 4, 4 and 2")
	for _, member := range []string{"alice", "bob"} {
		results := s.healResults(member)
		require.Len(t, results, 1, "%s's stream carries the activation's one result", member)
		r := results[0]
		require.Equal(t, int32(10), r.GetAmount())
		roll := r.GetRoll()
		require.NotNil(t, roll, "with its roll")
		t.Logf("%s roll: expr=%s dice=%v total=%d terms=%v modifiers=%v", member, roll.GetExpression(), roll.GetDice(), roll.GetTotal(), roll.GetTerms(), roll.GetModifiers())
		require.Equal(t, []int32{4, 4}, roll.GetDice())
		require.Equal(t, int32(10), roll.GetTotal())
	}

	// Alice's stream says it, once; bob's stream is first shown to carry a
	// shown sentence of the same kind (his own receipt), then not hers.
	require.Equal(t, 1, countOf(s.shown("alice"), potionUsedUp), "alice's stream says she used it up")
	require.Contains(t, s.shown("bob"), potionGot, "bob's stream carries a shown sentence of the same kind")
	require.Zero(t, countOf(s.shown("bob"), potionUsedUp), "and not alice's used-up sentence")
}

// Test 3. The salve heals exactly 5 with no die in its result, after the same
// reader showed a die for the potion's; it stays with two charges.
func TestAcceptance_ASalveHealsFiveWithNoDieAndKeepsTwoCharges(t *testing.T) {
	s := newEffectScene(t, []*tkcharacter.Data{effectFighter("alice"), effectFighter("bob")})
	s.say("alice", "give-potion")
	s.say("alice", "give-salve")
	s.hurt()
	require.Contains(t, s.statLine("alice", "Salve"), "3 of 3 charges", "three charges before")

	s.activate("alice", potionHeal)
	require.Equal(t, int32(31), s.hitPoints("alice"), "21 plus the potion's 10")
	s.activate("alice", salveHeal)

	require.Equal(t, int32(36), s.hitPoints("alice"), "and exactly 5 more")
	results := s.healResults("alice")
	require.Len(t, results, 2)
	require.Equal(t, []int32{4, 4}, results[0].GetRoll().GetDice(), "the reader shows a die for the potion's result")
	salve := results[1]
	require.Equal(t, int32(5), salve.GetAmount())
	t.Logf("salve roll: %v", salve.GetRoll())
	require.Empty(t, salve.GetRoll().GetDice(), "the salve's result carries no die")
	require.Contains(t, s.statLine("alice", "Salve"), "2 of 3 charges", "the wire carries two charges left")
	require.Equal(t, 1, countOf(s.shown("alice"), potionUsedUp), "the same stream does say the potion is used up")
	require.Zero(t, countOf(s.shown("alice"), "You use up: Salve."), "it is not used up")
}

// Test 4. In a fight, on the member's turn, the salve says it costs a bonus
// action and a second use on the turn is refused over the wire.
func TestAcceptance_InAFightASalveCostsABonusActionAndASecondUseIsRefused(t *testing.T) {
	alice := effectFighter("alice")
	require.NoError(t, tkcharacter.AddItem(alice, effectItem(t, "salve-1", "salve",
		`{"name":"Salve","charges":{"max":3},"lets":[{"give":{"heal":5},"cost":{"charges":1,"action":"bonus"}}]}`)))
	s := newEffectScene(t, []*tkcharacter.Data{alice}, "stance: neutral # sparrers", "stance: hostile # sparrers")

	turn, err := s.h.handler.Turn(s.ctx("alice"), &sessionpb.TurnRequest{Session: effectRun, Member: "alice"})
	require.NoError(t, err)
	t.Logf("turn: %v", turn)
	row := s.row("alice", salveHeal)
	require.NotNil(t, row, "the salve's row is offered in the fight")
	require.True(t, row.GetAvailable())
	t.Logf("salve row: slot=%v cost=%v", row.GetSlot(), row.GetCost())
	require.Equal(t, sessionpb.Slot_SLOT_BONUS, row.GetSlot())

	s.activate("alice", salveHeal)

	// The fresh row, read after the use: unavailable, and its why says why.
	second := s.row("alice", salveHeal)
	require.NotNil(t, second, "the row is still carried")
	require.False(t, second.GetAvailable(), "but it cannot be paid")
	why := second.GetWhy()
	require.NotNil(t, why, "the fresh row carries a reason")
	t.Logf("fresh why: reason=%v currency=%v left=%d text=%q", why.GetReason(), why.GetCurrency(), why.GetLeft(), why.GetText())
	require.Equal(t, sessionpb.Currency_CURRENCY_BONUS, why.GetCurrency(), "the bonus action is what is short")
	require.Equal(t, sessionpb.ShortfallReason_SHORTFALL_REASON_NO_BUDGET, why.GetReason())
	require.Equal(t, "bonus: 1 needed, 0 left", why.GetText(), "the engine's sentence: the bonus action is spent")
	require.Contains(t, s.statLine("alice", "Salve"), "2 of 3 charges", "the first use spent one charge")

	// The second Activate carries that FRESH declaration's id.
	_, err = s.h.handler.Activate(s.ctx("alice"), &sessionpb.ActivateRequest{
		Session: effectRun, Member: "alice", DeclarationId: second.GetId(),
	})
	require.Error(t, err)
	st, ok := status.FromError(err)
	require.True(t, ok, "a refusal is a status error")
	t.Logf("second use (fresh declaration): code=%v text=%q", st.Code(), st.Message())
	require.Equal(t, codes.Aborted, st.Code())
	require.NotEqual(t, codes.Internal, st.Code(), "not an internal error")
	require.Contains(t, s.statLine("alice", "Salve"), "2 of 3 charges", "and the refused use spent no charge")
}
