package session_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	storypb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha2"
)

// limitOf writes a limit of n turns a hand on the fixture site's cheat
// (rpg-project#1530). The fixture file itself carries none.
func limitOf(n int) func(string) string {
	return func(site string) string {
		return strings.Replace(site, "{name: palm, kind: turn}", fmt.Sprintf("{name: palm, kind: turn, usesPerHand: %d}", n), 1)
	}
}

// leftIn is the turns_left a seat of a table's hand carries, nil when unset.
func leftIn(table *storypb.GameTable, member string) *int32 {
	for _, seat := range table.GetHand().GetSeats() {
		if seat.GetMemberId() == member {
			return seat.TurnsLeft
		}
	}
	return nil
}

// everyTableOf is every table the acts carry: each table step's table.
func everyTableOf(acts []*storypb.Act) []*storypb.GameTable {
	steps := tableSteps(acts)
	out := make([]*storypb.GameTable, 0, len(steps))
	for _, step := range steps {
		out = append(out, step.GetTable())
	}
	return out
}

// requireLeftOnlyOnOwnSeat fails when any table in tables says turns_left on a
// seat that is not owner's.
func requireLeftOnlyOnOwnSeat(t *testing.T, tables []*storypb.GameTable, owner, what string) {
	t.Helper()
	for _, table := range tables {
		for _, seat := range table.GetHand().GetSeats() {
			if seat.GetMemberId() != owner {
				require.Nil(t, seat.TurnsLeft, "%s: %s's seat carries a count that is not theirs to read", what, seat.GetMemberId())
			}
		}
	}
}

// TestAcceptance_TurnsLeftCountsDownOnTheTurnersOwnSeatOnly: with a limit of
// two, alice's own seat says 2, then 1, then 0 on every path she reads (the
// stream, her story, ListTables, her move response); the third turn is
// refused in the session's words and rolls nothing; no other member's copy of
// any table carries a count on a seat that is not their own.
// Hand-break: turns_left set on every seat fails the "not theirs to read"
// lines on all four paths.
func TestAcceptance_TurnsLeftCountsDownOnTheTurnersOwnSeatOnly(t *testing.T) {
	s := newCheatScene(t, "turn-limit-run", limitOf(2))
	require.Equal(t, int32(2), s.read("alice").GetCheats()[0].GetUsesPerHand(), "the table lists its cheat with its limit")

	var responses []*storypb.GameTable
	var refusal error
	var queued int
	streams := s.watchEach(func() {
		responses = append(responses, s.move("alice", rollReq()))
		s.dice.queue(aliceCheat)
		responses = append(responses, s.move("alice", turnReq(0, 1)))
		s.dice.queue(aliceCheat)
		responses = append(responses, s.move("alice", turnReq(1, 2)))
		s.dice.queue(aliceCheat) // queued for a turn that must roll nothing
		queued = s.dice.pending()
		refusal = s.moveErr("alice", turnReq(2, 3))
	})

	// Positive first: alice's own seat, 2, 1, 0, in her move responses...
	for i, want := range []int32{2, 1, 0} {
		got := leftIn(responses[i], "alice")
		require.NotNil(t, got, "response %d", i)
		require.Equal(t, want, *got, "alice's response %d", i)
	}
	// ...in the turned steps on her stream and in her story (the turner's own
	// sight)...
	for _, acts := range map[string][]*storypb.Act{"stream": streams["alice"], "story": s.story("alice")} {
		var lefts []int32
		for _, step := range stepsOfKind(acts, storypb.TableStepKind_TABLE_STEP_KIND_TURNED) {
			got := leftIn(step.GetTable(), "alice")
			require.NotNil(t, got)
			lefts = append(lefts, *got)
		}
		require.Equal(t, []int32{1, 0}, lefts, "each turned step carries her count after it")
	}
	// ...and in her read, which says 0 and not unset.
	require.NotNil(t, leftIn(s.read("alice"), "alice"))
	require.Equal(t, int32(0), *leftIn(s.read("alice"), "alice"))

	// The third turn is refused in the session's words, and rolled nothing.
	require.Error(t, refusal)
	st, _ := status.FromError(refusal)
	require.Equal(t, codes.FailedPrecondition, st.Code())
	require.Contains(t, st.Message(), "You have turned 2 dice this hand, the most this table's game allows.")
	require.Equal(t, queued, s.dice.pending(), "the refused turn rolled nothing: its queued d20 is still there")

	// Then everyone else: no count on a seat that is not theirs, on any path;
	// their own seat's count is theirs to read.
	for _, who := range []string{"bob", "carol"} {
		requireLeftOnlyOnOwnSeat(t, everyTableOf(streams[who]), who, who+"'s stream")
		requireLeftOnlyOnOwnSeat(t, everyTableOf(s.story(who)), who, who+"'s story")
		requireLeftOnlyOnOwnSeat(t, []*storypb.GameTable{s.read(who)}, who, who+"'s read")
		require.Nil(t, leftIn(s.read(who), "alice"), "%s's read of alice's seat", who)
		require.NotNil(t, leftIn(s.read(who), who), "%s sees her own count: a limit is written", who)
		require.Equal(t, int32(2), *leftIn(s.read(who), who), "and she has turned nothing")
	}
	for _, step := range tableSteps(s.story("bob")) {
		require.Nil(t, leftIn(step.GetTable(), "alice"), "bob's story never counts alice's turns")
	}
}

// TestAcceptance_WithNoLimitWrittenThereIsNoCountAndManyTurns: nothing is
// counted anywhere, for anyone, and a seat may turn as often as she likes.
func TestAcceptance_WithNoLimitWrittenThereIsNoCountAndManyTurns(t *testing.T) {
	s := newCheatScene(t, "no-limit-run", nil)
	var responses []*storypb.GameTable
	streams := s.watchEach(func() {
		responses = append(responses, s.move("alice", rollReq()))
		for i := int32(0); i < 4; i++ {
			s.dice.queue(aliceCheat)
			responses = append(responses, s.move("alice", turnReq(i%5, 1+i%6)))
		}
	})
	require.Len(t, stepsOfKind(streams["alice"], storypb.TableStepKind_TABLE_STEP_KIND_TURNED), 4, "four turns, none refused")
	for _, table := range responses {
		require.Nil(t, leftIn(table, "alice"), "no count in a move response")
	}
	for _, who := range []string{"alice", "bob", "carol"} {
		for _, acts := range [][]*storypb.Act{streams[who], s.story(who)} {
			for _, table := range everyTableOf(acts) {
				for _, seat := range table.GetHand().GetSeats() {
					require.Nil(t, seat.TurnsLeft, "%s: no count on %s's seat", who, seat.GetMemberId())
				}
			}
		}
		for _, seat := range s.read(who).GetHand().GetSeats() {
			require.Nil(t, seat.TurnsLeft, "%s's read: no count on %s's seat", who, seat.GetMemberId())
		}
	}
	require.Zero(t, s.read("alice").GetCheats()[0].GetUsesPerHand(), "no limit is zero on the wire")
}

// playTurns has bob watch (bobFace above 0), alice roll, and alice turn once
// per entry of cheats (the two d20s of each cheat roll), in a table whose
// cheat is written with a limit of three.
func playTurns(t *testing.T, run string, bobFace int, cheats []int) *heldHand {
	t.Helper()
	s := newCheatScene(t, run, limitOf(3))
	hh := &heldHand{scene: s, resp: map[string]*storypb.GameTable{}}
	hh.pre = s.watchEach(func() {
		if bobFace > 0 {
			s.dice.queue(bobFace)
			s.move("bob", watchReq())
		}
		hh.resp["roll"] = s.move("alice", rollReq())
		for i, face := range cheats {
			s.dice.queue(face)
			hh.resp[fmt.Sprintf("turn%d", i+1)] = s.move("alice", turnReq(int32(i), 1))
		}
	})
	hh.resp["read-bob"], hh.resp["read-carol"] = s.read("bob"), s.read("carol")
	s.h.clock.Advance(3 * time.Second)
	hh.post = s.watchEach(func() { s.move("alice", showReq()) })
	return hh
}

// TestAcceptance_ASecondTurnIsAsInvisibleAsTheFirst: bob and carol are sent
// exactly the same acts, step for step, whether alice turned one die or two
// (same dice for everything they can see), and alice's own copy does not say
// whether the second turn was caught.
// Hand-breaks: the compare told to the table on a second turn, or a count
// leaked on alice's seat, fails the first; the spotted step told to the turner
// fails the second.
func TestAcceptance_ASecondTurnIsAsInvisibleAsTheFirst(t *testing.T) {
	one := playTurns(t, "one-turn-run", 0, []int{aliceCheat})
	two := playTurns(t, "two-turn-run", 0, []int{aliceCheat, aliceCheat})
	// Positive first: alice's own copy does differ, the second turn is hers.
	require.Len(t, stepsOfKind(two.pre["alice"], storypb.TableStepKind_TABLE_STEP_KIND_TURNED), 2)
	require.Len(t, stepsOfKind(one.pre["alice"], storypb.TableStepKind_TABLE_STEP_KIND_TURNED), 1)
	for _, who := range []string{"bob", "carol"} {
		requireSameSteps(t, who+": a second turn, before the show", one.pre[who], two.pre[who])
		// After the show the table does differ, by design: it shows the turned
		// faces, and two turned dice are not one.
		require.Equal(t, one.resp["read-"+who].String(), two.resp["read-"+who].String(), "%s reads the same table after one turn and after two", who)
	}

	// Caught on the second turn or not, alice is told nothing different: bob's
	// watch of 21 beats the second cheat (12) and not the first (22); a watch
	// of 2 beats neither.
	caught := playTurns(t, "caught-second-run", bobWatch, []int{20, aliceCheat})
	missed := playTurns(t, "missed-second-run", 1, []int{20, aliceCheat})
	require.Len(t, stepsOfKind(caught.pre["bob"], storypb.TableStepKind_TABLE_STEP_KIND_SPOTTED), 1, "precondition: bob caught the second turn")
	require.Empty(t, stepsOfKind(caught.pre["alice"], storypb.TableStepKind_TABLE_STEP_KIND_SPOTTED))
	require.Empty(t, stepsOfKind(missed.pre["bob"], storypb.TableStepKind_TABLE_STEP_KIND_SPOTTED), "precondition: and the other bob did not")
	requireSameSteps(t, "alice's stream", caught.pre["alice"], missed.pre["alice"])
	requireSameSteps(t, "alice's stream after the show", caught.post["alice"], missed.post["alice"])
	requireSameSteps(t, "alice's story", caught.scene.story("alice"), missed.scene.story("alice"))
	for _, key := range []string{"roll", "turn1", "turn2"} {
		require.True(t, proto.Equal(caught.resp[key], missed.resp[key]), "alice's %s response is the same table", key)
	}
	require.Equal(t, caught.scene.read("alice").String(), missed.scene.read("alice").String(), "and her read")
}
