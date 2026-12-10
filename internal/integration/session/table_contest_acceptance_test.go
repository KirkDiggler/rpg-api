package session_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
	storypb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha2"
)

// THE CONTEST, SERVED (rpg-project#1661, S22e): a site names the toolkit's
// built-in contest, a seat makes its move by NAME through TableMove, and what the
// game keeps (its scores, its saves) reaches the screen. EVERY KEY, WORD AND NAME
// HERE IS A PLACEHOLDER OF OURS (the contest's names: the game id, the move
// `drink`, the scores `dc` and `drinks`, the status `tipsy`): the API reads none.

const (
	contestMoveName = "drink" // (placeholder) the built-in's move
	contestBarScore = "dc"    // (placeholder) its shared score
	contestDrinks   = "drinks"
	bystander       = "dave" // in the run, never seated
)

// contestGame is the contest written whole in the author's keys (the spelling page,
// section 5), giving the status tipsy. EVERY NAME AND NUMBER IS A PLACEHOLDER OF OURS.
const contestGame = `games:
  ladys-favor:
    name: The drinking contest (placeholder)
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
            - round: { moves: [drink] }
      - settle: { from: kitty }
    moves:
      drink:
        onYourTurn: true
        asks: { save: constitution }
        sets: drinks
        outBelow: dc
    on:
      - { moment: ask_failed, move: drink, to: the_player, give: { status: tipsy } }
    winner: { highest: total }
    tie: split

`

// contestWords is the contest's words (placeholders of ours): a pot, a hand and its
// plural and article, a button and a turn, each named as the game's own.
const contestWords = `    words:
      pot:    { one: kitty }
      hand:   { one: round, many: rounds, a: a round }
      button: { one: first pour }
      turn:   { one: go }
`

// withContestWords is a site edit: the contest with its `words:` block.
func withContestWords(site string) string {
	site = contestSite(site)
	const name = "    name: The drinking contest (placeholder)\n"
	if !strings.Contains(site, name) {
		panic("the contest site no longer says its name")
	}

	return strings.Replace(site, name, name+contestWords, 1)
}

// contestSite is the cheat site with its game the contest written in keys giving
// tipsy (no line of the site gives it) and the guards' purses too small to be dealt in.
func contestSite(site string) string {
	replace := func(old, repl string) {
		if !strings.Contains(site, old) {
			panic("the cheat site no longer says " + old)
		}
		site = strings.Replace(site, old, repl, 1)
	}
	start := strings.Index(site, "games:\n  ladys-favor:")
	end := strings.Index(site, "gameTables:")
	site = site[:start] + "statuses:\n  tipsy:\n    name: Tipsy (placeholder)\n    maintenance: [ { ends_on: rest } ]\n" + contestGame + site[end:]
	replace(`{npc: off-duty-gambler-1, purse: "3 gp"}`, `{npc: off-duty-gambler-1, purse: "1 cp"}`)
	replace(`{npc: off-duty-gambler-2, purse: "3 gp"}`, `{npc: off-duty-gambler-2, purse: "1 cp"}`)

	return site
}

func playReq(move string) *sessionpb.TableMoveRequest {
	return &sessionpb.TableMoveRequest{Move: &sessionpb.TableMoveRequest_Play{Play: &sessionpb.TablePlay{Move: move}}}
}

func playOffer(table *storypb.GameTable, move string) *storypb.TableMoveOffer {
	for _, offer := range table.GetOffers().GetMoves() {
		if offer.GetMove() == move {
			return offer
		}
	}

	return nil
}

func scoreIn(table *storypb.GameTable, name, member string) (*storypb.TableScore, bool) {
	for _, s := range table.GetScores() {
		if s.GetName() == name && s.GetMemberId() == member {
			return s, true
		}
	}

	return nil, false
}

// aContestHand is alice, bob and carol at a dealt contest, alice up, dave in the run.
func aContestHand(t *testing.T, run string) *cheatScene {
	t.Helper()
	s := seatedCheatScene(t, run, contestSite, bystander)
	s.move("alice", &sessionpb.TableMoveRequest{Move: &sessionpb.TableMoveRequest_Deal{Deal: &sessionpb.TableDeal{}}})
	dealt := s.read("alice")
	require.Equal(t, "alice", dealt.GetHand().GetActiveMemberId(), "precondition: alice is up")

	return s
}

func TestContest_APlayerMakesTheOfferedMoveByNameAndTheScoresCarryThrough(t *testing.T) {
	s := aContestHand(t, "contest-run")
	table := s.read("alice")
	offer := playOffer(table, contestMoveName)
	require.NotNil(t, offer, "positive first: the contest's move is offered to the seat whose go it is")
	require.Equal(t, storypb.TableMoveSend_TABLE_MOVE_SEND_PLAY, offer.GetSends())
	bar, ok := scoreIn(table, contestBarScore, "")
	require.True(t, ok, "the bar is a table-wide score: an empty member id")
	require.Equal(t, int32(12), bar.GetValue())
	_, listed := scoreIn(table, "kitty", "")
	require.False(t, listed, "the pot is Hand.Pot, not listed twice")

	s.dice.queue(20)
	after := s.move("alice", playReq(contestMoveName))
	drank, ok := scoreIn(after, contestDrinks, "alice")
	require.True(t, ok, "alice's drink is on the list, read now")
	require.Greater(t, drank.GetValue(), int32(12), "a 20 and her modifier")
}

func TestContest_ANameNotOfferedIsRefusedWithTheToolkitsReason(t *testing.T) {
	s := aContestHand(t, "contest-refuse-run")
	require.NotNil(t, playOffer(s.read("alice"), contestMoveName), "positive first: the real move is offered")

	err := s.moveErr("alice", playReq("wink"))
	require.Error(t, err)
	require.Equal(t, codes.InvalidArgument, status.Code(err))
	require.Equal(t, "table move: that move cannot be made at this table now: That is not a move you can make at this table right now.",
		status.Convert(err).Message(), "the toolkit's own sentence, passed through unchanged")
	require.NotNil(t, playOffer(s.read("alice"), contestMoveName), "and nothing was made: the real move is still offered")
}

func TestContest_SavedReachesEverySeatAndABystanderAndTheWorkingTheSaverAlone(t *testing.T) {
	s := aContestHand(t, "contest-widen-run")
	s.dice.queue(1)
	got := map[string][]*storypb.Act{}
	got[bystander] = watchActs(ctxFor(bystander), t, s.h, s.run, bystander, func() {
		got["carol"] = watchActs(ctxFor("carol"), t, s.h, s.run, "carol", func() {
			got["bob"] = watchActs(ctxFor("bob"), t, s.h, s.run, "bob", func() {
				got["alice"] = watchActs(ctxFor("alice"), t, s.h, s.run, "alice", func() {
					s.move("alice", playReq(contestMoveName))
				})
			})
		})
	})

	for _, who := range []string{"alice", "bob", "carol"} {
		saved := stepsOfKind(got[who], storypb.TableStepKind_TABLE_STEP_KIND_SAVED)
		require.Len(t, saved, 1, "%s is told alice's save", who)
		require.Equal(t, contestMoveName, saved[0].GetMove())
		require.Nil(t, saved[0].GetRoll(), "a saved step never carries a roll (%s)", who)
	}
	// THE BYSTANDER (in the run, never seated) is told the public step, then none of the working.
	savedForHim := stepsOfKind(got[bystander], storypb.TableStepKind_TABLE_STEP_KIND_SAVED)
	require.Len(t, savedForHim, 1, "positive first: the bystander RECEIVES the public saved act")
	require.Nil(t, savedForHim[0].GetRoll(), "and it carries no roll")
	working := stepsOfKind(got["alice"], storypb.TableStepKind_TABLE_STEP_KIND_SAVE_WORKING)
	require.Len(t, working, 1, "positive first: the saver is told her working")
	require.NotNil(t, working[0].GetRoll(), "the working carries the roll")
	for _, who := range []string{"bob", "carol", bystander} {
		require.Empty(t, stepsOfKind(got[who], storypb.TableStepKind_TABLE_STEP_KIND_SAVE_WORKING),
			"%s is never told alice's working", who)
	}
	// and the scores every viewer reads are the same list.
	want := s.read("alice").GetScores()
	require.NotEmpty(t, want)
	for _, who := range []string{"bob", "carol", bystander} {
		require.Equal(t, len(want), len(s.read(who).GetScores()), who)
		for i := range want {
			require.Equal(t, want[i].GetName(), s.read(who).GetScores()[i].GetName(), "%s reads the same order", who)
			require.Equal(t, want[i].GetValue(), s.read(who).GetScores()[i].GetValue(), who)
		}
	}
}

// rpg-project#1677: a seat put out because its save failed is told OUT with the
// move that failed, to the whole table, and is not told FOLDED.
func TestContest_AFailedSaveReadsOutWithTheMoveNotFolded(t *testing.T) {
	s := aContestHand(t, "contest-out-run")
	s.dice.queue(1)
	got := map[string][]*storypb.Act{}
	got[bystander] = watchActs(ctxFor(bystander), t, s.h, s.run, bystander, func() {
		got["bob"] = watchActs(ctxFor("bob"), t, s.h, s.run, "bob", func() {
			got["alice"] = watchActs(ctxFor("alice"), t, s.h, s.run, "alice", func() {
				s.move("alice", playReq(contestMoveName))
			})
		})
	})
	for _, who := range []string{"alice", "bob", bystander} {
		out := stepsOfKind(got[who], storypb.TableStepKind_TABLE_STEP_KIND_OUT)
		require.Len(t, out, 1, "%s is told alice is out", who)
		require.Equal(t, contestMoveName, out[0].GetMove())
		require.Equal(t, "alice", out[0].GetSeatMemberId())
		require.Nil(t, out[0].GetRoll())
		require.Empty(t, stepsOfKind(got[who], storypb.TableStepKind_TABLE_STEP_KIND_FOLDED), "%s: a failed save is not a fold", who)
	}
}

// a chosen leave in the middle of a dice hand still reads FOLDED.
func TestDiceTable_AChosenLeaveMidHandStillReadsFolded(t *testing.T) {
	s := newCheatScene(t, "dice-leave-run", nil)
	acts := watchActs(ctxFor("bob"), t, s.h, s.run, "bob", func() {
		s.move("alice", &sessionpb.TableMoveRequest{Move: &sessionpb.TableMoveRequest_Leave{Leave: &sessionpb.TableLeave{}}})
	})
	require.NotEmpty(t, stepsOfKind(acts, storypb.TableStepKind_TABLE_STEP_KIND_FOLDED), "positive first: the leave folded her")
	require.Empty(t, stepsOfKind(acts, storypb.TableStepKind_TABLE_STEP_KIND_OUT), "a chosen leave is not out")
}
