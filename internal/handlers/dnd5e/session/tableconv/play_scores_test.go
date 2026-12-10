package tableconv

import (
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/tableplay"
	sdk "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/session"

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
