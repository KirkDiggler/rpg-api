package session_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/KirkDiggler/rpg-api/internal/auth"
	"github.com/KirkDiggler/rpg-api/internal/entities"
	recordhandler "github.com/KirkDiggler/rpg-api/internal/handlers/dnd5e/session/v1alpha2"
	sessionorch "github.com/KirkDiggler/rpg-api/internal/orchestrators/session"
	characterrepo "github.com/KirkDiggler/rpg-api/internal/repositories/character"
	"github.com/KirkDiggler/rpg-api/internal/sessionworld"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/currency"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
	storypb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha2"
)

// rpg-project#1717 (S27d): a guard decides by the first row that holds, through the real handler
// and manager. The game here is a toast with no pieces: two moves on a turn that each ask a
// save, `drink` and `second` (once a hand), the bar `dc` at 13 and rising by 1 a round, a
// failed ask gives `tipsy`. EVERY NAME AND NUMBER IS A PLACEHOLDER OF OURS (the moves, the
// lists `steady-go` and `drunk-go`, the status `tipsy`, the bar of 14).

const toastGame = `games:
  ladys-favor:
    name: The site's own toast (placeholder)
    scores:
      kitty:  { shared: true }
      dc:     { perHand: true, start: 13 }
      drinks: { perPlayer: true, perHand: true }
    steps:
      - open: { cost: stake, into: kitty }
      - repeat:
          until: [{ playersLeft: 1 }]
          raise: { dc: 1 }
          steps:
            - round: { moves: [drink, second] }
      - settle: { from: kitty }
    moves:
      drink:
        onYourTurn: true
        asks: { save: constitution }
        sets: drinks
        outBelow: dc
      second:
        onYourTurn: true
        oncePerHand: true
        asks: { save: charisma }
        sets: drinks
        outBelow: dc
    on:
      - { moment: ask_failed, move: drink, to: the_player, give: { status: tipsy } }
      - { moment: ask_failed, move: second, to: the_player, give: { status: tipsy } }
    winner: { highest: total }
    tie: split

`

// drinkerRoutine is a guard whose machine goes steady, then drunk when tipsy is given to him.
// Steady he drinks; drunk, his list says what the first row that holds makes: `second` once the
// bar is 14 or more, else `drink`. selectFirst is the `select: first` line, or none for the control.
func drinkerRoutine(selectFirst bool) string {
	sel := ""
	if selectFirst {
		sel = "  select: first\n"
	}

	return `behaviorDefinitions:
  drinker:
    recipe:
      ref: site:behaviors:drinker
      initial: steady
      states:
        steady:
          transitions:
            - { on: "status_given:tipsy", to: drunk }
            - { on: table-turn, do: [ { pick: steady-go } ] }
        drunk:
          transitions:
            - { on: table-turn, do: [ { pick: drunk-go } ] }
    table:
      steady-go: { from: table, rows: [ { make: { drink: {} } } ] }
      drunk-go:
        from: table
` + strings.ReplaceAll(sel, "  select", "        select") + `        rows:
          - { when: [{ number: { name: dc, at_least: 14 } }], make: { second: {} } }
          - { make: { drink: {} } }

`
}

// toastSiteWith is the cheat site with the toast, the status tipsy declared, and guard-1 bound
// to the drinker routine as given. The guards keep their purses, so both are dealt in.
func toastSiteWith(routine string) func(string) string {
	return func(site string) string {
		replace := func(old, repl string) {
			if !strings.Contains(site, old) {
				panic("the cheat site no longer says " + old)
			}
			site = strings.Replace(site, old, repl, 1)
		}
		start := strings.Index(site, "games:\n  ladys-favor:")
		end := strings.Index(site, "gameTables:")
		site = site[:start] + "statuses:\n  tipsy:\n    name: Tipsy (placeholder)\n    maintenance: [ { ends_on: rest } ]\n" + routine + toastGame + site[end:]
		replace("      off-duty-gambler-1: {faction: off-duty}\n", "      off-duty-gambler-1: {faction: off-duty, behaviors: [ { id: drinker, use: drinker } ]}\n")

		return site
	}
}

// toastSite is the site the story writes: the drunk list says `select: first`.
func toastSite(site string) string { return toastSiteWith(drinkerRoutine(true))(site) }

const toastGuard = "off-duty-gambler-1"

// nudge sends one play_on as alice, with the next d20 chosen by whose go it is: dice maps a
// member to the d20 he rolls now (20 when absent). It reports false when no nudge is offered.
func (s *cheatScene) nudge(def int) bool {
	s.t.Helper()
	table := s.read("alice")
	offer := playOnOffer(table)
	if offer == nil || table.GetHand() == nil {
		return false
	}
	s.dice.queue(def)
	if at := offer.GetNotBefore(); at != nil && s.h.clock.Now().Before(at.AsTime()) {
		s.h.clock.Advance(at.AsTime().Sub(s.h.clock.Now()) + time.Millisecond)
	}
	s.move("alice", &sessionpb.TableMoveRequest{Move: &sessionpb.TableMoveRequest_PlayOn{PlayOn: &sessionpb.TablePlayOn{}}})
	return true
}

// deal deals a hand with the guards' goes that follow the deal rolling def: the dice are
// emptied first, so nothing left from the hand before is rolled.
func (s *cheatScene) deal(def int) {
	s.t.Helper()
	s.dice.mu.Lock()
	s.dice.d20s = nil
	s.dice.mu.Unlock()
	s.dice.queue(def, def, def, def, def, def)
	s.move("alice", dealReq())
}

// playTheHand drives a hand to its end or until stop says so: a player in the seat drinks
// with the d20 dice gives for him, a guard is nudged.
func (s *cheatScene) playTheHand(def int, stop func(table *storypb.GameTable) bool) {
	s.t.Helper()
	for i := 0; i < 120; i++ {
		table := s.read("alice")
		if table.GetHand() == nil || stop(table) {
			return
		}
		active := table.GetHand().GetActiveMemberId()
		switch active {
		case "alice", "bob", "carol":
			s.dice.queue(def)
			s.move(active, playReq(contestMoveName))
		default:
			require.True(s.t, s.nudge(def), "a guard's go is nudged")
		}
	}
	s.t.Fatalf("the hand did not end")
}

// guardOneSteps are the saved steps of guard-1 in a member's story, each with the bar the
// step's own table showed.
type guardSave struct {
	Move string
	DC   int32
}

func guardOneSaves(s *cheatScene, who string) []guardSave {
	var out []guardSave
	for _, step := range stepsOfKind(s.story(who), storypb.TableStepKind_TABLE_STEP_KIND_SAVED) {
		if step.GetSeatMemberId() != toastGuard {
			continue
		}
		var dc int32
		for _, sc := range step.GetTable().GetScores() {
			if sc.GetName() == "dc" {
				dc = sc.GetValue()
			}
		}
		out = append(out, guardSave{Move: step.GetMove(), DC: dc})
	}

	return out
}

// guardState is the state guard-1's machine is in, read from the stored run.
func guardState(s *cheatScene) string {
	s.t.Helper()
	enc, err := sessionorch.NewEncounterRepository(s.h.redis, time.Hour).GetEncounter(context.Background(), s.run)
	require.NoError(s.t, err)
	for _, m := range enc.Members {
		if string(m.ID) != toastGuard || m.Behaviors == nil {
			continue
		}
		for _, instance := range m.Behaviors.Progress.Instances {
			if instance.ID == m.Behaviors.BodyInstance {
				return instance.Blob.State
			}
		}
	}
	require.FailNow(s.t, "guard-1 has no machine")

	return ""
}

// drunkGoes is how many goes of guard-1 the drunk hand is played for: the bar reads 13, 14, 15.
const drunkGoes = 3

// drunkLastBar is the bar at guard-1's last go in the drunk hand.
const drunkLastBar = 15

// toastRun is two hands at the toast with guard-1 on a routine.
type toastRun struct {
	scene *cheatScene
	// hand1 and hand2 are guard-1's saves in the first and second hand, in order.
	hand1, hand2 []guardSave
	// stateAfterHand1 is guard-1's machine when the first hand is over.
	stateAfterHand1 string
	// stateBeforeHand1 is his machine before anything is dealt.
	stateBeforeHand1 string
	// hand1Other and hand2Other are the dice asked that were not d20s (a saves are d20s; a
	// weighted draw asks a die of another size), in the first hand and from the second hand's deal.
	hand1Other, hand2Other []int
}

// aliceSeatedCheatScene is seatedCheatScene with alice the only one who sits: bob, carol and the
// bystander are in the run, to read their stories, but every round is one player's drink and the
// guards' goes, not three players' (each go loads and saves the whole world).
func aliceSeatedCheatScene(t *testing.T, run string, edit func(string) string) *cheatScene {
	t.Helper()
	dice := &cupDice{}
	h := newAcceptanceHarnessWithDice(t, dice)
	members := []string{"alice", "bob", "carol", bystander}
	for _, who := range members {
		data := armedFighter(who, "player-"+who)
		data.Wallet = currency.FromSilver(10)
		_, err := h.charRepo.Create(context.Background(), characterrepo.CreateInput{Character: &entities.Character{Data: data}})
		require.NoError(t, err)
	}
	raw, err := os.ReadFile(cheatSiteFile)
	require.NoError(t, err)
	dungeon, err := sessionworld.Compile([]byte(edit(string(raw))))
	require.NoError(t, err)
	h.launchAtStart(t, run, dungeon.Spec, members...)
	s := &cheatScene{t: t, h: h, dice: dice, run: run}
	s.move("alice", &sessionpb.TableMoveRequest{Move: &sessionpb.TableMoveRequest_Sit{Sit: &sessionpb.TableSit{}}})

	return s
}

// playToast plays two hands. HAND ONE: every d20 is a 1, so every drink fails and tipsy is given
// to guard-1; he is steady. HAND TWO: every d20 is a 20, nothing fails, and the bar rises
// 13, 14, 15 across guard-1's goes. otherInHand2 answers every die that is not a d20 from the
// second hand's deal on (nil: the test FAILS if one is asked).
func playToast(t *testing.T, site func(string) string, run string, otherInHand2 func(size int) int) *toastRun {
	t.Helper()
	s := aliceSeatedCheatScene(t, run, site)
	r := &toastRun{scene: s}
	var mu sync.Mutex
	var asked []int
	s.dice.other = func(size int) (int, error) {
		mu.Lock()
		asked = append(asked, size)
		mu.Unlock()

		return size, nil
	}
	require.NotNil(t, s.read("alice").GetGame(), "positive first: the toast table reads")

	r.stateBeforeHand1 = guardState(s)
	s.deal(1)
	require.Contains(t, offeredNames(s.read("alice")), "drink", "positive first: alice is offered the toast's moves by name")
	s.playTheHand(1, func(*storypb.GameTable) bool { return false })
	r.hand1 = guardOneSaves(s, "alice")
	r.stateAfterHand1 = guardState(s)
	mu.Lock()
	r.hand1Other = append([]int(nil), asked...)
	asked = nil
	mu.Unlock()

	s.dice.mu.Lock()
	s.dice.other = func(size int) (int, error) {
		mu.Lock()
		asked = append(asked, size)
		mu.Unlock()
		if otherInHand2 == nil {
			t.Errorf("a d%d was asked in the drunk hand of a list that says select: first: saves are d20s and nothing else may be rolled", size)

			return 0, fmt.Errorf("a d%d was asked under select: first", size)
		}

		return otherInHand2(size), nil
	}
	s.dice.mu.Unlock()
	s.deal(20)
	s.playTheHand(20, func(table *storypb.GameTable) bool {
		// a story read folds the whole log, so it is read only once the bar is where guard-1's last go is made.
		if dc, ok := scoreIn(table, "dc", ""); !ok || dc.GetValue() < drunkLastBar {
			return false
		}

		return len(guardOneSaves(s, "alice")) >= len(r.hand1)+drunkGoes
	})
	all := guardOneSaves(s, "alice")
	require.GreaterOrEqual(t, len(all), len(r.hand1)+drunkGoes, "the second hand ran to three goes of guard-1")
	r.hand2 = all[len(r.hand1) : len(r.hand1)+drunkGoes]
	mu.Lock()
	r.hand2Other = append([]int(nil), asked...)
	mu.Unlock()

	return r
}

// THE ACCEPTANCE: while he is steady he drinks; given Tipsy his machine is in drunk; drunk he
// drinks at 13, makes `second` at 14; his next go that hand `second` is spent, so the record
// says it was skipped and the default was played. THE DICE FAIL THE TEST if a die that is not a d20
// is asked in the drunk hand: under `select: first` nothing but saves is rolled.
func TestGuardChoice_AGuardDecidesByTheFirstRowThatHolds(t *testing.T) {
	r := playToast(t, toastSite, "guard-choice-run", nil)
	s := r.scene

	require.NotEmpty(t, r.hand1, "positive first: guard-1 made a save in the first hand")
	for _, g := range r.hand1 {
		require.Equal(t, "drink", g.Move, "steady, he drinks")
	}
	require.Equal(t, "steady", r.stateBeforeHand1, "he starts steady")
	require.Equal(t, "drunk", r.stateAfterHand1, "given Tipsy, his machine turns to drunk")
	// the cause is in the record: his machine was told tipsy was given and went steady -> drunk,
	// and in the first hand his steady list answered.
	turned := 0
	for _, f := range recordedBeats(t, r.scene) {
		if f.Beat != "behavior_decision" || f.All["on"] != "status_given:tipsy" || f.All["member"] != toastGuard {
			continue
		}
		outcomes, _ := f.All["outcomes"].([]any)
		require.NotEmpty(t, outcomes)
		first, _ := outcomes[0].(map[string]any)
		require.Equal(t, "steady", first["before"])
		require.Equal(t, "drunk", first["after"])
		turned++
	}
	require.Equal(t, 1, turned, "the record holds the one transition on status_given:tipsy, steady to drunk")
	require.NotEmpty(t, recordedAnswered(t, r.scene, "steady-go"), "and his steady list answered in the first hand")
	require.Len(t, r.hand2, drunkGoes)
	require.Equal(t, []guardSave{{"drink", 13}, {"second", 14}, {"drink", 15}}, r.hand2,
		"drunk, he drinks at 13 (below the threshold), makes second at 14, and at 15 (second spent) the default is played")
	// the dice: the first hand's weighted draw rolled a die that is not a d20 (positive: the
	// detector sees one); the drunk hand's did not.
	require.NotEmpty(t, r.hand1Other, "positive first: while he was steady his list drew by weight, and the dice saw the draw")
	require.Empty(t, r.hand2Other, "no die but d20s in the drunk hand")

	// THE RECORD says what happened: a pick that decided by first, the skip with its reason, the default.
	skipped := 0
	moved := recordedMoved(t, s)
	require.NotEmpty(t, moved, "positive first: the record holds the guards' moved steps")
	for _, m := range moved {
		detail := fmt.Sprint(m["detail"])
		if strings.Contains(detail, "skipped second") && strings.Contains(detail, "played the default: drink") {
			skipped++
		}
	}
	require.Equal(t, 1, skipped, "the record says second was skipped at 15 and the default played")
	picks := recordedAnswered(t, s, "drunk-go")
	require.Len(t, picks, drunkGoes, "one pick a go")
	for _, p := range picks {
		require.Equal(t, "first", p["method"])
		require.NotContains(t, p, "roll", "decided by first: no die")
	}

	// WHAT A PLAYER SEES (a subtest: it reads the one played run above, so the two hands are played once): the steps a story carries show the guard's moves and saves; the record-only
	// steps (`played the default`, `skipped`) and the pick's record reach no story and no table read.
	t.Run("TheRecordOnlyStepsReachNoPlayer", func(t *testing.T) {
		s := r.scene

		// positive first: the record holds what the players must not see.
		moved := recordedMoved(t, s)
		require.NotEmpty(t, moved)
		recorded := make([]string, 0, len(moved))
		for _, m := range moved {
			recorded = append(recorded, fmt.Sprint(m["detail"]))
		}
		require.Contains(t, strings.Join(recorded, "\n"), "played the default", "positive first: the record says the default was played")
		require.Contains(t, strings.Join(recorded, "\n"), "skipped second", "positive first: and that second was skipped")
		require.Len(t, recordedAnswered(t, s, "drunk-go"), drunkGoes, "positive first: and the pick's own beat is there")

		require.NotEmpty(t, recordedAnswered(t, s, "steady-go"), "positive first: the steady list's answer is in the record too")
		recordedSaves, recordedWorkings := 0, 0
		for _, f := range recordedBeats(t, s) {
			if f.Beat == "table_step" && f.Data["kind"] == "saved" && f.Data["seat"] == toastGuard {
				recordedSaves++
			}
			if f.Beat == "table_step" && f.Data["kind"] == "save_working" && f.Data["seat"] == toastGuard {
				recordedWorkings++
			}
		}
		require.Positive(t, recordedWorkings, "positive first: the record holds the working of the guard's saves")
		require.Equal(t, len(guardOneSaves(s, "alice")), recordedSaves, "positive first: the record holds guard-1's saves")

		// the same record, read as a player's story: the steps are the guard's saves.
		for _, who := range []string{"alice", "bob", "carol", bystander} {
			acts := s.story(who)
			steps := tableSteps(acts)
			require.NotEmpty(t, steps, "positive first: %s's story can hold a table step", who)
			saved := 0
			moves := map[string]bool{}
			for _, step := range steps {
				require.NotEqual(t, storypb.TableStepKind_TABLE_STEP_KIND_UNSPECIFIED, step.GetKind(),
					"%s's story holds no step the wire has no kind for: a record-only step would arrive as one", who)
				if step.GetSeatMemberId() == toastGuard && step.GetKind() == storypb.TableStepKind_TABLE_STEP_KIND_SAVED {
					saved++
					moves[step.GetMove()] = true
				}
			}
			require.True(t, moves["drink"] && moves["second"], "%s's story shows the guard's moves, both of them: %v", who, moves)
			require.Equal(t, recordedSaves, saved, "%s's story holds each save of guard-1 the record holds, once", who)
			// the real shape of what a story carries: no table answer (the pick), nothing refused,
			// and no working of the guard's save (a guard's working is the record's alone).
			for _, act := range acts {
				require.False(t, act.GetRefused(), "%s's story holds no refused act", who)
				require.NotEqual(t, storypb.Family_FAMILY_TABLE_ANSWER, act.GetFamily(), "%s's story holds no table answer: the pick reaches no one", who)
				require.Nil(t, act.GetTableAnswer(), "%s's story holds no table answer", who)
			}
			for _, step := range steps {
				if step.GetSeatMemberId() == toastGuard {
					require.NotEqual(t, storypb.TableStepKind_TABLE_STEP_KIND_SAVE_WORKING, step.GetKind(), "%s is not told guard-1's working", who)
				}
			}
		}
		// and a table read is a table: it reads, and holds the scores the moves are made at.
		for _, who := range []string{"alice", "bob", "carol", bystander} {
			_, ok := scoreIn(s.read(who), "dc", "")
			require.True(t, ok, "positive first: %s's table read holds the table's bar", who)
		}
	})
}

// THE CONTROL: the same site without `select: first`, the choice die scripted onto each row in
// turn. At 14 both rows hold: the die on the first row makes `second`, on the last drinks. So `first`,
// and not luck, made `second` above; and the detector that fails the test above sees these dice.
func TestGuardChoice_TheSameSiteWithoutFirstIsDrawnByTheDie(t *testing.T) {
	onFirst := playToast(t, toastSiteWith(drinkerRoutine(false)), "guard-choice-control-1", func(int) int { return 1 })
	require.Len(t, onFirst.hand2, drunkGoes)
	require.Equal(t, "drunk", onFirst.stateAfterHand1, "positive first: the same machine turned")
	require.Equal(t, guardSave{"second", 14}, onFirst.hand2[1], "the die on the first row: second at 14")
	require.NotEmpty(t, onFirst.hand2Other, "the choice die was asked: the very roll the test above forbids")

	onLast := playToast(t, toastSiteWith(drinkerRoutine(false)), "guard-choice-control-2", func(size int) int { return size })
	require.Len(t, onLast.hand2, drunkGoes)
	require.Equal(t, []guardSave{{"drink", 13}, {"drink", 14}, {"drink", 15}}, onLast.hand2,
		"the die on the last row: he drinks at 14 as at every bar")
	require.NotEmpty(t, onLast.hand2Other)
}

// recordedMoved is the moved steps of the run's record, as their data.
func recordedMoved(t *testing.T, s *cheatScene) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, f := range recordedBeats(t, s) {
		if f.Beat == "table_step" && f.Data["kind"] == "moved" {
			data := f.Data
			delete(data, "view")
			out = append(out, data)
		}
	}

	return out
}

// recordedAnswered is the record's answered beats of one list: the engine's pick.
func recordedAnswered(t *testing.T, s *cheatScene, list string) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, f := range recordedBeats(t, s) {
		if f.Beat == "answered" && f.All["list"] == list {
			out = append(out, f.All)
		}
	}

	return out
}

type recordedBeat struct {
	Beat string         `json:"beat"`
	Data map[string]any `json:"data"`
	// All is every field of the beat, for a beat that keeps its words beside "beat".
	All map[string]any `json:"-"`
}

// recordedBeats is every beat of the run's record, read through the record handler.
func recordedBeats(t *testing.T, s *cheatScene) []recordedBeat {
	t.Helper()
	// a played run is read many times and never changes after its hands are played: fold the
	// record once per scene (every caller reads after playToast has returned).
	if cached, ok := recordedBeatsOf.Load(s); ok {
		return cached.([]recordedBeat)
	}
	rh, err := recordhandler.New(&recordhandler.HandlerConfig{Manager: s.h.manager.Manager, Broker: s.h.manager.RecordBroker, Enabled: true})
	require.NoError(t, err)
	page, err := rh.GetRecord(auth.WithPlayerID(context.Background(), "player-onlooker"), &storypb.GetRecordRequest{Session: s.run, Limit: 1000})
	require.NoError(t, err)
	out := make([]recordedBeat, 0, len(page.GetEvents()))
	for _, e := range page.GetEvents() {
		var f recordedBeat
		require.NoError(t, json.Unmarshal(e.GetFieldsJson(), &f))
		require.NoError(t, json.Unmarshal(e.GetFieldsJson(), &f.All))
		out = append(out, f)
	}
	recordedBeatsOf.Store(s, out)

	return out
}

// recordedBeatsOf holds each scene's folded record, read once.
var recordedBeatsOf sync.Map

func offeredNames(table *storypb.GameTable) []string {
	out := make([]string, 0, len(table.GetOffers().GetMoves()))
	for _, o := range table.GetOffers().GetMoves() {
		out = append(out, o.GetMove())
	}

	return out
}
