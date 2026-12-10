package session_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"

	storypb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha2"
)

// rpg-project#1716: a game names its things. The contest's words are placeholders of ours
// (pot is kitty, hand is round, button is first pour, turn is go). They are public: every
// seat and a bystander read the same words, and a refusal says the game's word.

func wordsOf(table *storypb.GameTable) map[string][3]string {
	out := map[string][3]string{}
	for k, v := range table.GetGame().GetWords() {
		out[k] = [3]string{v.GetOne(), v.GetMany(), v.GetA()}
	}

	return out
}

func TestWords_EveryViewerReadsTheGamesWordsAndASiteWithNoneSendsNone(t *testing.T) {
	plain := aContestHand(t, "words-none-run")
	require.NotNil(t, plain.read("alice").GetGame(), "positive first: the table reads")
	require.Empty(t, plain.read("alice").GetGame().GetWords(), "a site with no words: none sent")

	s := seatedCheatScene(t, "words-run", withContestWords, bystander)
	s.move("alice", dealReq())
	want := map[string][3]string{
		"pot": {"kitty", "", ""}, "hand": {"round", "rounds", "a round"}, "button": {"first pour", "", ""}, "turn": {"go", "", ""},
	}
	for _, who := range []string{"alice", "bob", "carol", bystander} {
		require.Equal(t, want, wordsOf(s.read(who)), "%s reads the game's words as written", who)
	}
	// the move answer and a step's table carry them too.
	s.dice.queue(20)
	answer := s.move("alice", playReq(contestMoveName))
	require.Equal(t, want, wordsOf(answer), "the move's answer")
	for _, step := range tableSteps(s.story(bystander)) {
		require.Equal(t, want, wordsOf(step.GetTable()), "a step's table, in the bystander's story")
	}
}

func TestWords_ARefusalSaysTheGamesWord(t *testing.T) {
	plain := aContestHand(t, "words-plain-refusal-run")
	refusedAs(t, "a game with no words", plain.moveErr("bob", rollReq()), codes.FailedPrecondition, "It is not your turn at this table.")

	s := seatedCheatScene(t, "words-refusal-run", withContestWords, bystander)
	s.move("alice", dealReq())
	require.Equal(t, "alice", s.read("bob").GetHand().GetActiveMemberId(), "positive first: it is alice's go")
	err := s.moveErr("bob", rollReq())
	refusedAs(t, "bob out of turn", err, codes.FailedPrecondition, "It is not your go at this table.")
}
