package tableconv

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	sdk "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/session"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/tableplay"

	storypb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha2"
)

// The names and numbers here are placeholders of ours: the API reads none.

func TestGameTableToProto_ScoresAreConvertedAsGivenInTheOrderGiven(t *testing.T) {
	view := midTurn()
	view.Scores = []tableplay.ScoreView{
		{Name: "dc (placeholder)", Value: 12},
		{Name: "drinks (placeholder)", Member: "char-alice", Value: 22},
		{Name: "drinks (placeholder)", Member: "off-duty-gambler-1", Value: 0},
		{Name: "a (placeholder)", Value: -3},
	}

	got := GameTableToProto(view).GetScores()

	require.Len(t, got, 4, "positive first: the list holds something")
	want := []*storypb.TableScore{
		{Name: "dc (placeholder)", Value: 12},
		{Name: "drinks (placeholder)", MemberId: "char-alice", Value: 22},
		{Name: "drinks (placeholder)", MemberId: "off-duty-gambler-1", Value: 0},
		{Name: "a (placeholder)", Value: -3},
	}
	for i := range want {
		require.True(t, proto.Equal(want[i], got[i]), "score %d as given: %v", i, got[i])
	}
	require.Empty(t, got[0].GetMemberId(), "a table-wide score has an empty member id")
}

func TestGameTableToProto_AViewWithNoScoresCarriesNone(t *testing.T) {
	require.Nil(t, GameTableToProto(midTurn()).GetScores(), "the dice table converts as it did: no scores")
	view := midTurn()
	view.Scores = []tableplay.ScoreView{}
	require.Nil(t, GameTableToProto(view).GetScores(), "an empty list is no list")
}

func TestWithOffers_APlayOfferIsSentAsPlayAndKeepsItsMoveName(t *testing.T) {
	got := WithOffers(GameTableToProto(midTurn()), &sdk.TableOffers{Moves: []tableplay.OfferedMove{{Name: "drink (placeholder)", Sends: "play"}}})
	require.Len(t, got.GetOffers().GetMoves(), 1)
	require.Equal(t, storypb.TableMoveSend_TABLE_MOVE_SEND_PLAY, got.GetOffers().GetMoves()[0].GetSends())
	require.Equal(t, "drink (placeholder)", got.GetOffers().GetMoves()[0].GetMove(), "the game's own name for the move")
}

// TestWithOffers_EveryArmOfTheWireEnumHasASessionWordThatReachesIt walks the WIRE's
// whole list (the toolkit exports no list of its words): each arm but UNSPECIFIED is
// a word the session can send, and sending it must reach that arm. An arm added to the
// protos with no row here fails, instead of passing a hand-counted list.
func TestWithOffers_EveryArmOfTheWireEnumHasASessionWordThatReachesIt(t *testing.T) {
	arms := 0
	for name, value := range storypb.TableMoveSend_value {
		arm := storypb.TableMoveSend(value)
		if arm == storypb.TableMoveSend_TABLE_MOVE_SEND_UNSPECIFIED {
			continue
		}
		arms++
		word := strings.ToLower(strings.TrimPrefix(name, "TABLE_MOVE_SEND_"))
		got := WithOffers(GameTableToProto(midTurn()), &sdk.TableOffers{Moves: []tableplay.OfferedMove{{Name: "x", Sends: word}}})
		require.Equal(t, arm, got.GetOffers().GetMoves()[0].GetSends(), "the session word %q must reach %s", word, name)
	}
	require.GreaterOrEqual(t, arms, 12, "positive first: the walk found the arms (play is the twelfth)")
}

// rpg-project#1668: the viewer's own watch-next mark rides the per-viewer answer
// only; the converter every shared table goes through never sets it.
func TestWatchNext_OnlyTheViewersAnswerCarriesIt(t *testing.T) {
	view := midTurn()
	view.WatchingNext = true
	require.False(t, GameTableToProto(view).GetWatchingNext(), "a shared table never carries it")

	mine := WithWatchingNext(GameTableToProto(view), view)
	require.True(t, mine.GetWatchingNext(), "positive first: the holder's own answer carries it")

	view.WatchingNext = false
	require.False(t, WithWatchingNext(GameTableToProto(view), view).GetWatchingNext(), "another seat's answer does not")
}

// rpg-project#1716: a game's words ride with the game, verbatim, every key and form as
// given; a game with none sends none. The words are placeholders of ours.
func TestGameTableToProto_AGamesWordsAreCopiedVerbatim(t *testing.T) {
	view := midTurn()
	require.Nil(t, GameTableToProto(view).GetGame().GetWords(), "positive first: a game with no words sends none")
	view.Game.Words = map[string]tableplay.Forms{
		"pot":    {One: "kitty (placeholder)"},
		"hand":   {One: "round", Many: "rounds", A: "a round"},
		"button": {One: "first pour"},
		"turn":   {One: "go"},
		"future": {One: "a key this build does not know"},
	}

	got := GameTableToProto(view).GetGame().GetWords()

	require.Len(t, got, 5, "every key, none filtered")
	require.Equal(t, "kitty (placeholder)", got["pot"].GetOne())
	require.Empty(t, got["pot"].GetMany(), "nothing derived: no plural made")
	require.Empty(t, got["pot"].GetA(), "nothing derived: no article made")
	require.Equal(t, "round", got["hand"].GetOne())
	require.Equal(t, "rounds", got["hand"].GetMany())
	require.Equal(t, "a round", got["hand"].GetA())
	require.Equal(t, "first pour", got["button"].GetOne())
	require.Equal(t, "go", got["turn"].GetOne())
	require.Equal(t, "a key this build does not know", got["future"].GetOne())

	view.Game.Words = map[string]tableplay.Forms{}
	require.Nil(t, GameTableToProto(view).GetGame().GetWords(), "an empty map leaves the field unset")
}

func TestGameTableToProto_TheWordsRideWithTheGameOnAStepsTableAndAfterPastHands(t *testing.T) {
	view := midTurn()
	view.Game.Words = map[string]tableplay.Forms{"pot": {One: "kitty (placeholder)"}}
	view.Past = []tableplay.HandResult{{Hand: 1}}
	got := GameTableToProto(view)
	require.NotEmpty(t, got.GetPastHands(), "positive first: the table carries past hands")
	require.Equal(t, "kitty (placeholder)", got.GetGame().GetWords()["pot"].GetOne(), "the words are public: with the game on every table")
}
