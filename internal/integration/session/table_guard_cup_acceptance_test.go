package session_test

import (
	"context"
	"os"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/abilities"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/currency"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
	storypb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha2"
	"github.com/KirkDiggler/rpg-api/internal/entities"
	characterrepo "github.com/KirkDiggler/rpg-api/internal/repositories/character"
	"github.com/KirkDiggler/rpg-api/internal/sessionworld"
)

// A GUARD ROLLS UNDER THE CUP AND MAY TURN A DIE, OVER THE WIRE (rpg-project
// #1562, #1569): off-duty-gambler-1 of testdata/table-guard-cup-site.yaml plays
// a way that turns his worst die; gambler-2 plays the same keep rule and turns
// nothing. Everything asserted is what the wire returns.
const guardCupSite = "testdata/table-guard-cup-site.yaml"

// guardCupDice rolls every d6 from a fixed cycle, each d20 from a queue the
// test fills (a high one when none is queued), and any other die at its top
// face.
type guardCupDice struct {
	mu   sync.Mutex
	at   int
	d20s []int
}

func (g *guardCupDice) Roll(_ context.Context, size int) (int, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	switch size {
	case 6:
		face := []int{3, 3, 1, 2, 6}[g.at%5]
		g.at++
		return face, nil
	case 20:
		if len(g.d20s) == 0 {
			return 20, nil
		}
		face := g.d20s[0]
		g.d20s = g.d20s[1:]
		return face, nil
	}
	return size, nil
}

// publicKindsOf is the kinds a member's story holds for one seat's roll, in
// order: the steps that tell a roll, a turn, a spot or a compare.
func publicKindsOf(acts []*storypb.Act, seat string) []storypb.TableStepKind {
	var out []storypb.TableStepKind
	for _, step := range tableSteps(acts) {
		if step.GetSeatMemberId() != seat {
			continue
		}
		switch step.GetKind() {
		case storypb.TableStepKind_TABLE_STEP_KIND_ROLLED, storypb.TableStepKind_TABLE_STEP_KIND_CUPPED,
			storypb.TableStepKind_TABLE_STEP_KIND_SHOWN, storypb.TableStepKind_TABLE_STEP_KIND_TURNED,
			storypb.TableStepKind_TABLE_STEP_KIND_SPOTTED, storypb.TableStepKind_TABLE_STEP_KIND_COMPARED:
			out = append(out, step.GetKind())
		}
	}
	return out
}

func TestAcceptance_AGuardRollsUnderTheCupAndATurnIsOnlyToldToWhoBeatsIt(t *testing.T) {
	raw, err := os.ReadFile(guardCupSite)
	require.NoError(t, err)
	dungeon, err := sessionworld.Compile(raw)
	require.NoError(t, err, "positive first: the site as written compiles")

	const guard, honest = "off-duty-gambler-1", "off-duty-gambler-2"
	// A hand dealt, the guards played: alice's passive Perception is 11, bob's
	// (a Wisdom of 20) is 15; the turner's cheat roll is the d20 queued.
	deal := func(run string, d20 int) (alice, bob []*storypb.Act) {
		dice := &guardCupDice{d20s: []int{d20}}
		h := newAcceptanceHarnessWithDice(t, dice)
		for _, who := range []string{"alice", "bob"} {
			sheet := armedFighter(who, "player-"+who)
			sheet.Wallet = currency.FromSilver(10)
			if who == "bob" {
				sheet.AbilityScores[abilities.WIS] = 20
			}
			_, err := h.charRepo.Create(context.Background(), characterrepo.CreateInput{Character: &entities.Character{Data: sheet}})
			require.NoError(t, err)
		}
		h.launchAtStart(t, run, dungeon.Spec, "alice", "bob")
		for _, who := range []string{"alice", "bob"} {
			tableMoveBy(ctxFor(who), t, h, run, who, &sessionpb.TableMoveRequest{Move: &sessionpb.TableMoveRequest_Sit{Sit: &sessionpb.TableSit{}}})
		}
		tableMoveBy(ctxFor("alice"), t, h, run, "alice", &sessionpb.TableMoveRequest{Move: &sessionpb.TableMoveRequest_Deal{Deal: &sessionpb.TableDeal{}}})

		return storyOf(ctxFor("alice"), t, h.story, run, "alice"), storyOf(ctxFor("bob"), t, h.story, run, "bob")
	}
	cupped, shown := storypb.TableStepKind_TABLE_STEP_KIND_CUPPED, storypb.TableStepKind_TABLE_STEP_KIND_SHOWN
	pairs := func(n int) []storypb.TableStepKind {
		var out []storypb.TableStepKind
		for i := 0; i < n; i++ {
			out = append(out, cupped, shown)
		}
		return out
	}

	// (a) nobody beats the cheat (a high d20): each player receives, for the
	// turner's roll, cupped then shown, the same kinds and count as for the
	// honest guard, and nothing that says he turned.
	aliceA, bobA := deal("guard-cup-unseen", 20)
	for who, acts := range map[string][]*storypb.Act{"alice": aliceA, "bob": bobA} {
		honestKinds := publicKindsOf(acts, honest)
		require.NotEmpty(t, honestKinds, "%s: positive first: the honest guard's roll is told", who)
		require.Equal(t, pairs(len(honestKinds)/2), honestKinds, "%s: the honest guard's rolls are cupped then shown", who)
		require.Equal(t, honestKinds, publicKindsOf(acts, guard), "%s: the turner's rolls are told exactly as the honest guard's", who)
	}

	// (b) a middling cheat: bob's passive 15 beats it, alice's 11 does not. He
	// receives one private spotted step naming the guard, and she none; both
	// still receive the same cupped and shown lines. The table's sharing is `own`
	// (the site), so what a spotter learns is hers alone.
	aliceB, bobB := deal("guard-cup-spotted", 12)
	spotted := func(acts []*storypb.Act) []*storypb.TableStepAct {
		var out []*storypb.TableStepAct
		for _, step := range tableSteps(acts) {
			if step.GetKind() == storypb.TableStepKind_TABLE_STEP_KIND_SPOTTED {
				out = append(out, step)
			}
		}
		return out
	}
	seen := spotted(bobB)
	require.Len(t, seen, 1, "the player who beat the cheat is told once")
	require.Equal(t, guard, seen[0].GetSeatMemberId(), "and told which guard")
	require.Empty(t, spotted(aliceB), "the player who did not beat it is told nothing")
	for who, acts := range map[string][]*storypb.Act{"alice": aliceB, "bob": bobB} {
		var told []storypb.TableStepKind
		for _, kind := range publicKindsOf(acts, guard) {
			if kind != storypb.TableStepKind_TABLE_STEP_KIND_SPOTTED {
				told = append(told, kind)
			}
		}
		require.Equal(t, publicKindsOf(aliceA, honest), told, "%s: the guard's roll is cupped then shown as the honest one's", who)
	}
}
