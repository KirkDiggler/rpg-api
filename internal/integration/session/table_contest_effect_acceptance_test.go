package session_test

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	tkcharacter "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/character"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/conditions"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
	storypb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha2"
)

// rpg-project#1676: a status WITH changes that the built-in contest gives keeps
// them through the game server's own path (compile, launch, save, load). The id,
// name and changes are placeholders of ours; the changes are the operator's words
// ("getting drunk would mean your saving throws ... are at disadvantage").

// tipsyWithChanges is contestSite's status with changes and an again.
func tipsyWithChanges(site string) string {
	site = contestSite(site)
	old := "    maintenance: [ { ends_on: rest } ]\n"
	if !strings.Contains(site, old) {
		panic("the contest site no longer declares its status that way")
	}

	return strings.Replace(site, old, "    changes:\n      - disadvantage: saves\n    again: ignored\n"+old, 1)
}

// heldDetailOf is the detail the player's own character read says for a held status.
func heldDetailOf(t *testing.T, s *cheatScene, member, name string) string {
	t.Helper()
	loaded, err := tkcharacter.Load(context.Background(), storedSheetOf(t, s.h.charRepo, member))
	require.NoError(t, err)
	view, err := loaded.StatusView(&tkcharacter.StatusViewInput{})
	require.NoError(t, err)
	for _, c := range view.View.Conditions {
		if c.Name == name {
			return c.Detail
		}
	}
	t.Fatalf("%s holds no %q", member, name)

	return ""
}

func TestContest_AStatusTheGameGivesKeepsItsChangesThroughTheGameServer(t *testing.T) {
	s := seatedCheatScene(t, "contest-effect-run", tipsyWithChanges, bystander)
	s.move("alice", &sessionpb.TableMoveRequest{Move: &sessionpb.TableMoveRequest_Deal{Deal: &sessionpb.TableDeal{}}})
	require.Equal(t, "alice", s.read("alice").GetHand().GetActiveMemberId(), "precondition: alice is up")

	s.dice.queue(1)
	s.move("alice", playReq(contestMoveName))
	detail := heldDetailOf(t, s, "alice", "Tipsy (placeholder)")
	require.NotEqual(t, conditions.MarkDetail, detail, "positive first: she holds it, and a status with changes is not a mark")

	// the next hand: bob and carol drink out the round, then alice is up again.
	for s.read("alice").GetHand() != nil {
		active := s.read("alice").GetHand().GetActiveMemberId()
		s.dice.queue(15)
		s.move(active, playReq(contestMoveName))
	}
	s.move("alice", &sessionpb.TableMoveRequest{Move: &sessionpb.TableMoveRequest_Deal{Deal: &sessionpb.TableDeal{}}})
	for s.read("alice").GetHand().GetActiveMemberId() != "alice" {
		active := s.read("alice").GetHand().GetActiveMemberId()
		s.dice.queue(15)
		s.move(active, playReq(contestMoveName))
	}
	s.dice.queue(15, 15)
	acts := watchActs(ctxFor("alice"), t, s.h, s.run, "alice", func() {
		s.move("alice", playReq(contestMoveName))
	})
	working := stepsOfKind(acts, storypb.TableStepKind_TABLE_STEP_KIND_SAVE_WORKING)
	require.Len(t, working, 1, "positive first: the saver is told her working")
	roll := working[0].GetRoll()
	influences := roll.GetInfluences()
	require.Len(t, influences, 1, "one influence on the save")
	require.Equal(t, storypb.InfluenceKind_INFLUENCE_KIND_DISADVANTAGE, influences[0].GetKind())
	require.Equal(t, "Tipsy (placeholder)", influences[0].GetName(), "the status the game gave is what bites")
	require.Len(t, roll.GetTerms(), 1)
	require.Equal(t, []int32{15, 15}, roll.GetTerms()[0].GetRolled(), "two d20s were rolled, the kept one counts")
}
