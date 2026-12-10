package session_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/KirkDiggler/rpg-api/internal/auth"
	recordhandler "github.com/KirkDiggler/rpg-api/internal/handlers/dnd5e/session/v1alpha2"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
	storypb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha2"
)

// rpg-project#1717 (S27d): an author writes a guard's choice at a game with no pieces. The
// game here is liar's toast: the contest, but a seat chooses between a `drink` and a `bluff`,
// the bluff once a hand. EVERY NAME AND NUMBER IS A PLACEHOLDER OF OURS (the moves, the lists
// `steady-go` and `drunk-go`, the status `tipsy`, the bar of 14).

const toastGame = `games:
  ladys-favor:
    name: The site's own toast (placeholder)
    scores:
      kitty:  { shared: true }
      dc:     { perHand: true, start: 12 }
      drinks: { perPlayer: true, perHand: true }
    steps:
      - open: { cost: stake, into: kitty }
      - repeat:
          until: [{ playersLeft: 1 }]
          raise: { dc: 1 }
          steps:
            - round: { moves: [drink, bluff] }
      - settle: { from: kitty }
    moves:
      drink:
        onYourTurn: true
        asks: { save: constitution }
        sets: drinks
        outBelow: dc
      bluff:
        onYourTurn: true
        oncePerHand: true
        asks: { save: charisma }
        sets: drinks
        outBelow: dc
    on:
      - { moment: ask_failed, move: drink, to: the_player, give: { status: tipsy } }
      - { moment: ask_failed, move: bluff, to: the_player, give: { status: tipsy } }
    winner: { highest: total }
    tie: split

`

// drinkerRoutine is a guard whose machine goes steady, then drunk when tipsy is given to him;
// steady he drinks, drunk he picks the bluff (which a game lets him make once a hand).
const drinkerRoutine = `behaviorDefinitions:
  drinker:
    recipe:
      ref: site:behaviors:drinker
      initial: steady
      states:
        steady:
          transitions:
            - on: status_given:tipsy
              to: drunk
              reason: he is tipsy (placeholder)
            - on: table-turn
              do:
                - pick: steady-go
        drunk:
          transitions:
            - on: table-turn
              do:
                - pick: drunk-go
    table:
      steady-go:
        from: table
        rows:
          - { make: { drink: {} } }
      drunk-go:
        from: table
        rows:
          - { make: { bluff: {} } }

`

// toastSite is the cheat site with liar's toast, the status tipsy declared, and guard-1
// bound to the drinker routine. The guards keep their purses, so both are dealt in.
func toastSite(site string) string {
	replace := func(old, repl string) {
		if !strings.Contains(site, old) {
			panic("the cheat site no longer says " + old)
		}
		site = strings.Replace(site, old, repl, 1)
	}
	start := strings.Index(site, "games:\n  ladys-favor:")
	end := strings.Index(site, "gameTables:")
	site = site[:start] + "statuses:\n  tipsy:\n    name: Tipsy (placeholder)\n    maintenance: [ { ends_on: rest } ]\n" + drinkerRoutine + toastGame + site[end:]
	replace("      off-duty-gambler-1: {faction: off-duty}\n", "      off-duty-gambler-1: {faction: off-duty, behaviors: [ { id: drinker, use: drinker } ]}\n")

	return site
}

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
func (s *cheatScene) playTheHand(def int, stop func() bool) {
	s.t.Helper()
	for i := 0; i < 120; i++ {
		table := s.read("alice")
		if table.GetHand() == nil || stop() {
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

func TestGuardChoice_AGuardsMachineBluffsOnceHeIsTipsyAndTheDefaultFillsTheRest(t *testing.T) {
	s := seatedCheatScene(t, "guard-choice-run", toastSite, bystander)
	require.NotNil(t, s.read("alice").GetGame(), "positive first: the toast table reads")
	// HAND ONE: everyone rolls a 1, so every drink fails and tipsy is given to guard-1;
	// he drinks while steady.
	s.deal(1)
	require.Contains(t, offeredNames(s.read("alice")), "drink", "positive first: alice is offered the toast's moves by name")
	s.playTheHand(1, func() bool { return false })
	first := guardOneSaves(s, "alice")
	require.NotEmpty(t, first, "positive first: guard-1 made a save")
	for _, g := range first {
		require.Equal(t, "drink", g.Move, "steady, he drinks")
	}

	// HAND TWO: everyone passes. Tipsy, his row picks the bluff: he bluffs at his first go; the
	// bluff is once a hand, so at his next go his row names a move he cannot make now and the
	// default is played.
	s.deal(20)
	seen := len(first)
	s.playTheHand(20, func() bool { return len(guardOneSaves(s, "alice")) >= seen+3 })
	second := guardOneSaves(s, "alice")[seen : seen+3]
	require.Equal(t, "bluff", second[0].Move, "tipsy, he bluffs")
	require.Equal(t, "drink", second[1].Move, "the bluff is used: the default is played")
	require.Equal(t, "drink", second[2].Move)
	// the bystander and a seat read the same guard saves.
	require.Equal(t, guardOneSaves(s, "alice"), guardOneSaves(s, bystander))

	// THE RECORD-ONLY STEPS reach no player. Positive first: a player's story holds table
	// steps and the record holds the "played the default" and "skipped" steps.
	require.NotEmpty(t, tableSteps(s.story(bystander)), "positive first: a player's story can hold a table step")
	moved := recordedMoved(t, s)
	require.NotEmpty(t, moved, "positive first: the record holds the guards' moved steps")
	var defaults, skipped int
	for _, m := range moved {
		detail := fmt.Sprint(m["detail"])
		defaults += strings.Count(detail, "played the default")
		skipped += strings.Count(detail, "skipped")
	}
	require.Positive(t, defaults, "the record says the default was played")
	require.Positive(t, skipped, "and that a move was skipped, with its reason")
	for _, who := range []string{"alice", "bob", "carol", bystander} {
		for _, step := range tableSteps(s.story(who)) {
			require.NotEqual(t, storypb.TableStepKind_TABLE_STEP_KIND_UNSPECIFIED, step.GetKind(), "%s's story holds no step the wire has no kind for", who)
		}
	}
}

// recordedMoved is the moved steps of the run's record, as their data.
func recordedMoved(t *testing.T, s *cheatScene) []map[string]any {
	t.Helper()
	rh, err := recordhandler.New(&recordhandler.HandlerConfig{Manager: s.h.manager.Manager, Broker: s.h.manager.RecordBroker, Enabled: true})
	require.NoError(t, err)
	page, err := rh.GetRecord(auth.WithPlayerID(context.Background(), "player-onlooker"), &storypb.GetRecordRequest{Session: s.run, Limit: 500})
	require.NoError(t, err)
	var out []map[string]any
	for _, e := range page.GetEvents() {
		var f struct {
			Beat string         `json:"beat"`
			Data map[string]any `json:"data"`
		}
		require.NoError(t, json.Unmarshal(e.GetFieldsJson(), &f))
		if f.Beat == "table_step" && f.Data["kind"] == "moved" {
			delete(f.Data, "view")
			out = append(out, f.Data)
		}
	}

	return out
}

func offeredNames(table *storypb.GameTable) []string {
	var out []string
	for _, o := range table.GetOffers().GetMoves() {
		out = append(out, o.GetMove())
	}

	return out
}
