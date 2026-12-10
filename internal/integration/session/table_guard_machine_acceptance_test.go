package session_test

import (
	"context"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/currency"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
	storypb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha2"
	"github.com/KirkDiggler/rpg-api/internal/entities"
	characterrepo "github.com/KirkDiggler/rpg-api/internal/repositories/character"
	"github.com/KirkDiggler/rpg-api/internal/sessionworld"
)

// A GUARD'S MACHINE SAYS HOW HE PLAYS, OVER THE WIRE (rpg-project#1560,
// #1561, #1569): off-duty-gambler-1 of testdata/table-guard-machine-site.yaml
// is bound to a routine whose `table` rows keep him careful, and reckless
// while he holds the status a line said to him gives. Everything asserted is
// what the wire returns: the dice he keeps in the story's table steps. The
// harness rolls every die at its top face, so all five are sixes and a way
// shows in how many dice he keeps in one step.
const guardMachineSite = "testdata/table-guard-machine-site.yaml"

// guardRoll rolls every d6 from the pattern 3 1 2 5 6 (scores 0 1 2 5 6 on
// Lady's Favor, so careful keeps three, best-two two and reckless one die of
// the first roll), and every other die at its top face. restart puts the
// pattern back at its head: a guard's first roll of a hand is the pattern.
type guardRoll struct {
	mu sync.Mutex
	at int
}

func (g *guardRoll) restart() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.at = 0
}

func (g *guardRoll) Roll(_ context.Context, size int) (int, error) {
	if size != 6 {
		return size, nil
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	face := []int{3, 1, 2, 5, 6}[g.at%5]
	g.at++
	return face, nil
}

// keptFacesBy is how many dice each of the seat's keep steps kept, in order.
func keptFacesBy(acts []*storypb.Act, seat string) []int {
	var out []int
	for _, step := range tableSteps(acts) {
		if step.GetKind() == storypb.TableStepKind_TABLE_STEP_KIND_KEPT && step.GetSeatMemberId() == seat {
			out = append(out, len(step.GetFaces()))
		}
	}
	return out
}

func TestAcceptance_AGuardsMachineSaysHowHePlaysAndAStatusChangesIt(t *testing.T) {
	const run = "guard-machine-run"
	raw, err := os.ReadFile(guardMachineSite)
	require.NoError(t, err)

	// The refusal: a guard naming a way of playing by a word cannot be written;
	// a style is rows the creature's machine picks, and the compiler says so.
	bad := strings.Replace(string(raw), "keep: { best: 1 }", "play: sneaky", 1)
	require.NotEqual(t, string(raw), bad, "the site has the row being changed")
	_, err = sessionworld.Compile([]byte(bad))
	require.Error(t, err, "a way named by a word is refused")
	require.Contains(t, err.Error(), "`play` is retired",
		"the compiler says which word is retired")

	// A bad row in a `from: table` list is refused by the table's own reason:
	// an answer the table does not know. The file's own `keep` is the answer
	// being changed, so the refusal is not the retirement above.
	unknown := strings.Replace(string(raw), "keep: { best: 1 }", "keep: { everything: 1 }", 1)
	require.NotEqual(t, string(raw), unknown, "the site has the row being changed")
	_, err = sessionworld.Compile([]byte(unknown))
	require.Error(t, err, "an answer the table does not know is refused")
	require.NotContains(t, err.Error(), "is retired", "the reason is the table's, not the retirement")
	require.Contains(t, err.Error(), "write `keep`, `make` and `watch` and nothing else", "the table says which answers it knows")
	require.Contains(t, err.Error(), `unknown field "everything"`, "and which word it refused")

	dungeon, err := sessionworld.Compile(raw)
	require.NoError(t, err, "positive first: the site as written compiles")
	dice := &guardRoll{}
	h := newAcceptanceHarnessWithDice(t, dice)
	alice := armedFighter("alice", "player-alice")
	alice.Wallet = currency.FromSilver(10)
	_, err = h.charRepo.Create(context.Background(), characterrepo.CreateInput{Character: &entities.Character{Data: alice}})
	require.NoError(t, err)
	h.launchAtStart(t, run, dungeon.Spec, "alice")
	ctx := ctxFor("alice")

	move := func(m *sessionpb.TableMoveRequest) { tableMoveBy(ctx, t, h, run, "alice", m) }
	hand := func() {
		dice.restart()
		move(&sessionpb.TableMoveRequest{Move: &sessionpb.TableMoveRequest_Deal{Deal: &sessionpb.TableDeal{}}})
		playOn(ctx, t, h, run, "alice")
		move(&sessionpb.TableMoveRequest{Move: &sessionpb.TableMoveRequest_Roll{Roll: &sessionpb.TableRoll{}}})
		h.clock.Advance(10 * time.Second)
		move(&sessionpb.TableMoveRequest{Move: &sessionpb.TableMoveRequest_Show{Show: &sessionpb.TableShow{}}})
		move(&sessionpb.TableMoveRequest{
			Move: &sessionpb.TableMoveRequest_Keep{Keep: &sessionpb.TableKeep{Picks: []int32{0, 1, 2, 3, 4}}},
		})
		playOn(ctx, t, h, run, "alice")
	}
	move(&sessionpb.TableMoveRequest{Move: &sessionpb.TableMoveRequest_Sit{Sit: &sessionpb.TableSit{}}})

	// Hand one: gambler-1 keeps careful (three of the five), and gambler-2,
	// who has no routine, keeps best-two (two).
	hand()
	acts := storyOf(ctx, t, h.story, run, "alice")
	first, other := keptFacesBy(acts, "off-duty-gambler-1"), keptFacesBy(acts, "off-duty-gambler-2")
	require.NotEmpty(t, first)
	require.NotEmpty(t, other)
	require.Equal(t, 3, first[0], "a sober gambler-1 keeps careful: three dice of 3 1 2 5 6")
	require.Equal(t, 2, other[0], "positive control: gambler-2 keeps best-two, two dice")

	// A line said to gambler-1 gives him the status his routine reads.
	_, err = speakAsOffered(ctx, t, h, run, "alice", "off-duty-gambler-1", "pour")
	require.NoError(t, err)

	// Hand two: the same roll, and gambler-1 keeps reckless (one die); gambler-2
	// is not changed by a line said to someone else.
	hand()
	acts = storyOf(ctx, t, h.story, run, "alice")
	again, otherAgain := keptFacesBy(acts, "off-duty-gambler-1"), keptFacesBy(acts, "off-duty-gambler-2")
	require.Greater(t, len(again), len(first), "gambler-1 kept again in the second hand")
	require.Equal(t, 1, again[len(first)], "a drunk gambler-1 keeps reckless: one die of the same roll")
	require.Greater(t, len(otherAgain), len(other))
	require.Equal(t, 2, otherAgain[len(other)], "gambler-2 still keeps best-two")
}
