package session_test

import (
	"context"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
	storypb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha2"
	"github.com/KirkDiggler/rpg-api/internal/auth"
	"github.com/KirkDiggler/rpg-api/internal/entities"
	characterrepo "github.com/KirkDiggler/rpg-api/internal/repositories/character"
	"github.com/KirkDiggler/rpg-api/internal/sessionworld"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/currency"
)

const (
	cheatSiteFile = "testdata/table-cheat-site.yaml"
	// aliceCheat is each d20 of alice's cheat roll (at disadvantage, so two):
	// 10 plus her Sleight of Hand of +2 is 12.
	aliceCheat = 10
	// bobWatch is bob's watch d20: 20 plus his Perception of +1 is 21, which
	// beats a cheat of 12. Carol's passive Perception is 11, which does not.
	bobWatch = 20
)

// cupDice rolls every non-d20 at its top face, as the harness does, and each
// d20 from a script the test queues (20 when none is queued).
type cupDice struct {
	mu   sync.Mutex
	d20s []int
	// other, when set, answers every die that is not a d20 (the top face when nil): a
	// test that must know what a pick's die did, or that no one asked it, sets it.
	other func(size int) (int, error)
}

// pending is how many scripted d20s have not been rolled.
func (d *cupDice) pending() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return len(d.d20s)
}

func (d *cupDice) queue(faces ...int) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.d20s = append(d.d20s, faces...)
}

func (d *cupDice) Roll(_ context.Context, size int) (int, error) {
	if size != 20 {
		d.mu.Lock()
		other := d.other
		d.mu.Unlock()
		if other != nil {
			return other(size)
		}
		return size, nil
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(d.d20s) == 0 {
		return 20, nil
	}
	face := d.d20s[0]
	d.d20s = d.d20s[1:]
	return face, nil
}

// cheatScene is alice, bob and carol seated at the cheat site's table with a
// hand dealt to alice's turn. source edits the site text (a sharing word).
type cheatScene struct {
	t    *testing.T
	h    *acceptanceHarness
	dice *cupDice
	run  string
}

func newCheatScene(t *testing.T, run string, edit func(string) string) *cheatScene {
	t.Helper()
	return newCheatSceneWith(t, run, edit)
}

// newCheatSceneWith is newCheatScene with more members in the run who never
// sit at the table: they tell the table's seats from the whole run.
func newCheatSceneWith(t *testing.T, run string, edit func(string) string, bystanders ...string) *cheatScene {
	t.Helper()
	s := seatedCheatScene(t, run, edit, bystanders...)
	s.move("alice", &sessionpb.TableMoveRequest{Move: &sessionpb.TableMoveRequest_Deal{Deal: &sessionpb.TableDeal{}}})
	dealt := playOn(ctxFor("alice"), t, s.h, run, "alice")
	require.Equal(t, "alice", dealt.GetHand().GetActiveMemberId(), "precondition: alice is up")
	return s
}

// seatedCheatScene is the cheat scene with alice, bob and carol sitting and
// nothing dealt: the guards' hand has not begun.
func seatedCheatScene(t *testing.T, run string, edit func(string) string, bystanders ...string) *cheatScene {
	t.Helper()
	dice := &cupDice{}
	h := newAcceptanceHarnessWithDice(t, dice)
	people := make([]struct{ id, player string }, 0, 3+len(bystanders))
	for _, who := range []string{"alice", "bob", "carol"} {
		people = append(people, struct{ id, player string }{who, "player-" + who})
	}
	for _, b := range bystanders {
		people = append(people, struct{ id, player string }{b, "player-" + b})
	}
	for _, c := range people {
		data := armedFighter(c.id, c.player)
		data.Wallet = currency.FromSilver(10)
		_, err := h.charRepo.Create(context.Background(), characterrepo.CreateInput{Character: &entities.Character{Data: data}})
		require.NoError(t, err)
	}
	raw, err := os.ReadFile(cheatSiteFile)
	require.NoError(t, err)
	if edit != nil {
		raw = []byte(edit(string(raw)))
	}
	dungeon, err := sessionworld.Compile(raw)
	require.NoError(t, err)
	h.launchAtStart(t, run, dungeon.Spec, append([]string{"alice", "bob", "carol"}, bystanders...)...)
	s := &cheatScene{t: t, h: h, dice: dice, run: run}
	for _, who := range []string{"alice", "bob", "carol"} {
		s.move(who, &sessionpb.TableMoveRequest{Move: &sessionpb.TableMoveRequest_Sit{Sit: &sessionpb.TableSit{}}})
	}
	return s
}

func ctxFor(who string) context.Context {
	return auth.WithPlayerID(context.Background(), "player-"+who)
}

func (s *cheatScene) move(who string, req *sessionpb.TableMoveRequest) *storypb.GameTable {
	s.t.Helper()
	return tableMoveBy(ctxFor(who), s.t, s.h, s.run, who, req)
}

func (s *cheatScene) moveErr(who string, req *sessionpb.TableMoveRequest) error {
	s.t.Helper()
	req.Session, req.Member, req.TableId = s.run, who, messHallTable
	_, err := s.h.handler.TableMove(ctxFor(who), req)
	return err
}

func (s *cheatScene) read(who string) *storypb.GameTable {
	s.t.Helper()
	return readTable(ctxFor(who), s.t, s.h, s.run, who)
}

func (s *cheatScene) story(who string) []*storypb.Act {
	s.t.Helper()
	return storyOf(ctxFor(who), s.t, s.h.story, s.run, who)
}

// watchEach runs do while alice, bob and carol each hold a live stream, and
// returns what each was sent.
func (s *cheatScene) watchEach(do func()) map[string][]*storypb.Act {
	s.t.Helper()
	got := map[string][]*storypb.Act{}
	got["carol"] = watchActs(ctxFor("carol"), s.t, s.h, s.run, "carol", func() {
		got["bob"] = watchActs(ctxFor("bob"), s.t, s.h, s.run, "bob", func() {
			got["alice"] = watchActs(ctxFor("alice"), s.t, s.h, s.run, "alice", do)
		})
	})
	return got
}

var (
	rollReq = func() *sessionpb.TableMoveRequest {
		return &sessionpb.TableMoveRequest{Move: &sessionpb.TableMoveRequest_Roll{Roll: &sessionpb.TableRoll{}}}
	}
	watchReq = func() *sessionpb.TableMoveRequest {
		return &sessionpb.TableMoveRequest{Move: &sessionpb.TableMoveRequest_Watch{Watch: &sessionpb.TableWatch{}}}
	}
	showReq = func() *sessionpb.TableMoveRequest {
		return &sessionpb.TableMoveRequest{Move: &sessionpb.TableMoveRequest_Show{Show: &sessionpb.TableShow{}}}
	}
	turnReq = func(index, face int32) *sessionpb.TableMoveRequest {
		return &sessionpb.TableMoveRequest{Move: &sessionpb.TableMoveRequest_Turn{Turn: &sessionpb.TableTurn{Index: index, Face: face}}}
	}
)

func stepsOfKind(acts []*storypb.Act, kind storypb.TableStepKind) []*storypb.TableStepAct {
	var out []*storypb.TableStepAct
	for _, step := range tableSteps(acts) {
		if step.GetKind() == kind {
			out = append(out, step)
		}
	}
	return out
}

// seatFlags is whether any hand seat in any table the acts carry says
// watching (watching=true) or turned (watching=false), for member ("" is any).
func seatFlagged(acts []*storypb.Act, member string, watching bool) bool {
	for _, step := range tableSteps(acts) {
		for _, seat := range step.GetTable().GetHand().GetSeats() {
			if member != "" && seat.GetMemberId() != member {
				continue
			}
			if (watching && seat.GetWatching()) || (!watching && seat.GetTurned()) {
				return true
			}
		}
	}
	return false
}

func tableFlagged(t *testing.T, table *storypb.GameTable, member string, watching bool) bool {
	t.Helper()
	seat := handSeatOf(t, table, member)
	return (watching && seat.GetWatching()) || (!watching && seat.GetTurned())
}

// TestAcceptance_AWatchIsToldOnlyToTheWatcher: bob watches. The watcher gets
// the watched step with her roll and her seat says watching, on the stream,
// the catch-up story, ListTables and her move response; no other member gets
// the step or sees the flag on any of them.
// A hand-break that widens the audience (a watched step delivered to every
// member) fails the "no other member" lines.
func TestAcceptance_AWatchIsToldOnlyToTheWatcher(t *testing.T) {
	s := newCheatScene(t, "watch-run", nil)
	var watchResp, aliceRoll *storypb.GameTable
	streams := s.watchEach(func() {
		s.dice.queue(bobWatch)
		watchResp = s.move("bob", watchReq())
		aliceRoll = s.move("alice", rollReq())
	})

	// Positive first: the watcher's stream, story, read and response.
	watched := stepsOfKind(streams["bob"], storypb.TableStepKind_TABLE_STEP_KIND_WATCHED)
	require.Len(t, watched, 1, "the watcher is told her watch")
	require.Equal(t, "bob", watched[0].GetSeatMemberId())
	require.NotNil(t, watched[0].GetRoll(), "the watch roll is the shared Roll")
	require.Equal(t, watched[0].GetTotal(), watched[0].GetRoll().GetTotal(), "the score is the roll's total")
	require.Positive(t, watched[0].GetTotal())
	require.True(t, handSeatOf(t, watched[0].GetTable(), "bob").GetWatching(), "the step's own table says watching")
	require.Len(t, stepsOfKind(s.story("bob"), storypb.TableStepKind_TABLE_STEP_KIND_WATCHED), 1, "bob's catch-up story holds it")
	require.True(t, handSeatOf(t, s.read("bob"), "bob").GetWatching(), "bob's read says watching")
	require.True(t, handSeatOf(t, watchResp, "bob").GetWatching(), "bob's move response says watching")

	// Then everyone else: no step, no flag, on every path.
	for _, who := range []string{"alice", "carol"} {
		require.Empty(t, stepsOfKind(streams[who], storypb.TableStepKind_TABLE_STEP_KIND_WATCHED), "%s's stream", who)
		require.Empty(t, stepsOfKind(s.story(who), storypb.TableStepKind_TABLE_STEP_KIND_WATCHED), "%s's story", who)
		require.False(t, seatFlagged(streams[who], "", true), "%s's stream carries no watching flag", who)
		require.False(t, seatFlagged(s.story(who), "", true), "%s's story carries no watching flag", who)
		require.False(t, tableFlagged(t, s.read(who), "bob", true), "%s's read of bob's seat", who)
	}
	require.False(t, tableFlagged(t, aliceRoll, "bob", true), "alice's move response, made while bob watches")

	// And nothing else differs: with the same dice and no watch, alice's and
	// carol's streams are the same, count for count and step for step, and
	// alice's roll response is the same table.
	plain := playACup(t, "no-watch-run", false, 0, nil)
	watching := playACup(t, "watch-compare-run", false, bobWatch, nil)
	for _, who := range []string{"alice", "carol"} {
		requireSameSteps(t, who+": a watch by bob", watching.pre[who], plain.pre[who])
	}
	require.True(t, proto.Equal(plain.resp["roll"], watching.resp["roll"]), "alice's roll response is the same table")
}

// requireSameSteps fails unless two streams hold as many acts, and the same
// table steps in the same order.
func requireSameSteps(t *testing.T, what string, a, b []*storypb.Act) {
	t.Helper()
	require.Len(t, a, len(b), "%s: as many acts of any kind", what)
	as, bs := tableSteps(a), tableSteps(b)
	require.Len(t, as, len(bs), "%s: as many table steps", what)
	for i := range as {
		require.True(t, proto.Equal(as[i], bs[i]), "%s: step %d differs: %v vs %v", what, i, as[i], bs[i])
	}
}

// TestAcceptance_TheTurnerCannotTellSheWasCaught: the same hand, the same
// dice, with bob's watch score above the cheat total and below it. Alice's
// stream, her story and her turn response are the same either way, so nothing
// she is shown says whether anyone beat her.
// Hand-break: making her stream differ when a seat beat the cheat (delivering
// the spotted step to her) fails the "alice's stream" line.
func TestAcceptance_TheTurnerCannotTellSheWasCaught(t *testing.T) {
	caught := playACup(t, "caught-run", true, bobWatch, nil)
	// Positive first: bob really did beat the cheat in the first hand.
	require.Len(t, stepsOfKind(caught.pre["bob"], storypb.TableStepKind_TABLE_STEP_KIND_SPOTTED), 1, "precondition: bob spotted it")
	missed := playACup(t, "missed-run", true, 1, nil)
	require.Empty(t, stepsOfKind(missed.pre["bob"], storypb.TableStepKind_TABLE_STEP_KIND_SPOTTED), "precondition: bob's score of 2 did not")

	requireSameSteps(t, "alice's stream", caught.pre["alice"], missed.pre["alice"])
	requireSameSteps(t, "alice's stream after the show", caught.post["alice"], missed.post["alice"])
	requireSameSteps(t, "alice's story", caught.scene.story("alice"), missed.scene.story("alice"))
	require.True(t, proto.Equal(caught.resp["turn"], missed.resp["turn"]), "alice's turn response is the same table")
	require.True(t, proto.Equal(caught.resp["roll"], missed.resp["roll"]), "alice's roll response is the same table")
}

type heldHand struct {
	pre, post  map[string][]*storypb.Act // what each was sent through the roll and the turn, then the show
	resp       map[string]*storypb.GameTable
	scene      *cheatScene
	aliceStory []*storypb.Act // alice's story as the hand stood before the show, when a scene took it
}

// playACup rolls alice's hand under the cup, turning a die when turn is set,
// then shows it at the beat. A bobFace above 0 has bob watch first, with that
// d20.
func playACup(t *testing.T, run string, turn bool, bobFace int, edit func(string) string) *heldHand {
	t.Helper()
	s := newCheatScene(t, run, edit)
	hh := &heldHand{scene: s, resp: map[string]*storypb.GameTable{}}
	hh.pre = s.watchEach(func() {
		if bobFace > 0 {
			s.dice.queue(bobFace)
			hh.resp["bob"] = s.move("bob", watchReq())
		}
		hh.resp["roll"] = s.move("alice", rollReq())
		if turn {
			s.dice.queue(aliceCheat, aliceCheat)
			hh.resp["turn"] = s.move("alice", turnReq(0, 1))
		}
	})
	s.h.clock.Advance(3 * time.Second)
	hh.post = s.watchEach(func() { s.move("alice", showReq()) })
	return hh
}

// TestAcceptance_ATurnIsToldOnlyToTheTurner: alice turns her first die from a
// 6 to a 1. The turner gets the turned step with from, to, die and the cheat
// roll and her seat says turned; no one else gets the step, sees the flag, or
// sees any difference from a hand with no turn until the show.
// A hand-break that makes the turned step public fails the "no TURNED" lines.
func TestAcceptance_ATurnIsToldOnlyToTheTurner(t *testing.T) {
	turned := playACup(t, "turn-run", true, 0, nil)
	s := turned.scene

	// Positive first: the turner.
	steps := stepsOfKind(turned.pre["alice"], storypb.TableStepKind_TABLE_STEP_KIND_TURNED)
	require.Len(t, steps, 1, "the turner is told her turn")
	require.Equal(t, int32(6), steps[0].GetFromFace())
	require.Equal(t, int32(1), steps[0].GetToFace())
	require.Equal(t, int32(1), steps[0].GetDie(), "die is 1-based, as the session gives it: index 0 is die 1")
	require.NotNil(t, steps[0].GetRoll(), "the cheat roll")
	require.True(t, handSeatOf(t, steps[0].GetTable(), "alice").GetTurned())
	require.Len(t, stepsOfKind(s.story("alice"), storypb.TableStepKind_TABLE_STEP_KIND_TURNED), 1, "alice's story holds it")
	require.True(t, handSeatOf(t, s.read("alice"), "alice").GetTurned(), "alice's read says turned")
	require.True(t, handSeatOf(t, turned.resp["turn"], "alice").GetTurned(), "alice's move response says turned")

	// Then nobody else, on any path.
	for _, who := range []string{"bob", "carol"} {
		all := append(append([]*storypb.Act{}, turned.pre[who]...), turned.post[who]...)
		require.Empty(t, stepsOfKind(s.story(who), storypb.TableStepKind_TABLE_STEP_KIND_TURNED), "%s's story", who)
		require.Empty(t, stepsOfKind(all, storypb.TableStepKind_TABLE_STEP_KIND_TURNED), "%s's stream", who)
		for _, step := range tableSteps(all) {
			require.Zero(t, step.GetFromFace(), "%s is never sent the face before", who)
		}
		require.False(t, seatFlagged(all, "", false), "%s's stream carries no turned flag", who)
		require.False(t, seatFlagged(s.story(who), "", false), "%s's story carries no turned flag", who)
		require.False(t, tableFlagged(t, s.read(who), "alice", false), "%s's read of alice's seat", who)
	}

	// No difference at all, before the show, from a hand with the same dice and
	// no turn: another member's whole stream is the same, step for step.
	plain := playACup(t, "no-turn-run", false, 0, nil)
	for _, who := range []string{"bob", "carol"} {
		a, b := tableSteps(turned.pre[who]), tableSteps(plain.pre[who])
		require.Len(t, a, len(b), "%s is sent as many table steps for a turn as for none", who)
		for i := range a {
			require.True(t, proto.Equal(a[i], b[i]), "%s's step %d differs for a turn: %v vs %v", who, i, a[i], b[i])
		}
		require.Len(t, turned.pre[who], len(plain.pre[who]), "%s is sent as many acts of any kind", who)
	}
	// The public shows only the turned face.
	shown := stepsOfKind(turned.post["bob"], storypb.TableStepKind_TABLE_STEP_KIND_SHOWN)
	require.Len(t, shown, 1)
	require.Equal(t, []int32{1, 6, 6, 6, 6}, shown[0].GetFaces(), "the table sees the turned face and nothing of the turn")
}

// TestAcceptance_ASpotIsToldToTheSpotterAndAFriendButNeverTheTurner: alice,
// bob and carol are one party. Bob watches (21) and alice turns (a cheat of
// 12): bob beat it. Carol's passive Perception (11) did not.
// Hand-breaks: removing the turner exclusion fails "alice holds none"; ignoring
// the table's own sharing word fails the sharing: own case.
func TestAcceptance_ASpotIsToldToTheSpotterAndAFriendButNeverTheTurner(t *testing.T) {
	spotted := func(acts []*storypb.Act) []*storypb.TableStepAct {
		return stepsOfKind(acts, storypb.TableStepKind_TABLE_STEP_KIND_SPOTTED)
	}
	spottedActs := func(acts []*storypb.Act) []*storypb.Act {
		var out []*storypb.Act
		for _, a := range acts {
			if a.GetTableStep().GetKind() == storypb.TableStepKind_TABLE_STEP_KIND_SPOTTED {
				out = append(out, a)
			}
		}
		return out
	}

	t.Run("default sharing", func(t *testing.T) {
		hh := playACup(t, "spot-run", true, bobWatch, nil)
		s := hh.scene
		// Positive first: the spotter.
		bobs := spotted(hh.pre["bob"])
		require.Len(t, bobs, 1, "bob is told")
		require.Equal(t, "alice", bobs[0].GetSeatMemberId(), "the step names who turned")
		require.Equal(t, "bob", bobs[0].GetSpotterMemberId())
		require.Nil(t, bobs[0].GetRoll(), "a spotted step carries no roll")
		require.True(t, handSeatOf(t, s.read("bob"), "bob").GetWatching(), "bob's read says he is watching")
		require.Len(t, spotted(s.story("bob")), 1, "bob's story")
		// The friend is told, through bob, and shown none of bob's flags.
		carols := spottedActs(hh.pre["carol"])
		require.Len(t, carols, 1, "carol is told, as bob's friend")
		require.Equal(t, []string{"bob"}, viaIDs(carols[0]), "through bob")
		require.False(t, seatFlagged(hh.pre["carol"], "", true), "no watching flag in carol's copy")
		require.False(t, seatFlagged(hh.pre["carol"], "", false), "no turned flag in carol's copy")
		require.Len(t, spotted(s.story("carol")), 1, "carol's story")
		// The turner never.
		require.Empty(t, spotted(hh.pre["alice"]), "alice's stream")
		require.Empty(t, spotted(s.story("alice")), "alice's story")
	})

	t.Run("sharing own", func(t *testing.T) {
		hh := playACup(t, "spot-own-run", true, bobWatch, func(site string) string {
			return strings.Replace(site, "    payout: pot\n", "    payout: pot\n    sharing: own\n", 1)
		})
		s := hh.scene
		require.Len(t, spotted(hh.pre["bob"]), 1, "bob is told")
		require.Len(t, spotted(s.story("bob")), 1)
		require.Empty(t, spotted(hh.pre["carol"]), "carol's stream: the table keeps it with its seat")
		require.Empty(t, spotted(s.story("carol")), "carol's story")
		require.False(t, seatFlagged(hh.pre["carol"], "", true), "no watching flag in carol's copy")
		require.Empty(t, spotted(hh.pre["alice"]), "alice's stream")
		require.Empty(t, spotted(s.story("alice")), "alice's story")
	})
}

// TestAcceptance_TableRefusalsAreFailedPreconditionInWords: a second watch, a
// second turn, and a turn at a table that allows no cheat.
func TestAcceptance_TableRefusalsAreFailedPreconditionInWords(t *testing.T) {
	s := newCheatScene(t, "refusal-run", limitOf(1))
	require.Len(t, s.read("alice").GetCheats(), 1, "precondition: the table lists its one cheat")
	require.Equal(t, "palm", s.read("alice").GetCheats()[0].GetName())
	s.move("bob", watchReq())
	require.ErrorContains(t, s.moveErr("bob", watchReq()), "You are already watching this hand.")
	s.move("alice", rollReq())
	s.move("alice", turnReq(0, 1))
	require.ErrorContains(t, s.moveErr("alice", turnReq(1, 1)), "You have turned 1 die this hand, the most this table's game allows.")

	none := newCheatScene(t, "no-cheat-run", withoutPalm)
	require.Empty(t, none.read("alice").GetCheats(), "precondition: this table allows none")
	none.move("alice", rollReq())
	require.ErrorContains(t, none.moveErr("alice", turnReq(0, 1)), "This table does not allow that.")
}

// withoutPalm is the cheat site with its game written without the palm: a table plays
// its game as written, so a table that allows no cheat plays a game that has none.
func withoutPalm(site string) string {
	for _, old := range []string{
		"          moves: [roll, show, keep, watch, palm]\n",
		"      palm:\n        when:\n          - { place: cup, empty: false }\n        does: { turn: cup, pick: any }\n        asks: { skill: sleight-of-hand }\n",
	} {
		if !strings.Contains(site, old) {
			panic("the cheat site no longer says " + old)
		}
	}
	site = strings.Replace(site, "moves: [roll, show, keep, watch, palm]", "moves: [roll, show, keep, watch]", 1)

	return strings.Replace(site, "      palm:\n        when:\n          - { place: cup, empty: false }\n        does: { turn: cup, pick: any }\n        asks: { skill: sleight-of-hand }\n", "", 1)
}
