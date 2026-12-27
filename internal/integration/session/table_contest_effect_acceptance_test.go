package session_test

import (
	"context"
	"strings"
	"testing"

	characterorch "github.com/KirkDiggler/rpg-api/internal/orchestrators/character"
	tkstatus "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/status"

	"github.com/stretchr/testify/require"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
	storypb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha2"
)

// rpg-project#1676: a status WITH changes that the built-in contest gives keeps
// them through the game server's own path (compile, launch, save, load). The id,
// name and changes are placeholders of ours; the changes are the operator's words
// ("getting drunk would mean your saving throws ... are at disadvantage").

// tipsyWithChanges is contestSite with its game giving tipsy-with-changes, the
// acceptance world's tipsy with changes and an again
// (testdata/acceptance-world.yaml).
func tipsyWithChanges(site string) string {
	site = contestSite(site)
	old := "give: { status: tipsy }"
	if !strings.Contains(site, old) {
		panic("the contest site no longer gives its status that way")
	}

	return strings.Replace(site, old, "give: { status: tipsy-with-changes }", 1)
}

// heldRowOf is the row the player's own character read carries for a held
// status: the game server's character read, which reads a seated character in
// its run's world.
func heldRowOf(t *testing.T, s *cheatScene, member, name string) tkstatus.StatusRow {
	t.Helper()
	out, err := newAcceptanceCharacterService(t, s.h).GetCharacter(context.Background(), &characterorch.GetCharacterInput{CharacterID: member})
	require.NoError(t, err)
	for _, row := range out.Statuses {
		if row.Title == name {
			require.Empty(t, row.Inert, "a status of the run's world plays in it")
			return row
		}
	}
	t.Fatalf("%s holds no %q: %+v", member, name, out.Statuses)

	return tkstatus.StatusRow{}
}

func TestContest_AStatusTheGameGivesKeepsItsChangesThroughTheGameServer(t *testing.T) {
	s := seatedCheatScene(t, "contest-effect-run", tipsyWithChanges, bystander)
	s.move("alice", &sessionpb.TableMoveRequest{Move: &sessionpb.TableMoveRequest_Deal{Deal: &sessionpb.TableDeal{}}})
	require.Equal(t, "alice", s.read("alice").GetHand().GetActiveMemberId(), "precondition: alice is up")

	s.dice.queue(1)
	s.move("alice", playReq(contestMoveName))
	tipsy := heldRowOf(t, s, "alice", "Tipsy (placeholder)")
	require.NotEmpty(t, tipsy.Does, "positive first: she holds it, and a status with changes says what it does")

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
