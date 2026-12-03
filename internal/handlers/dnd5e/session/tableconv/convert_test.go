package tableconv

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/KirkDiggler/rpg-toolkit/play/tablegame"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/tableplay"
)

// midTurn is a Lady's Favor table with a hand open: one guard done, the
// player active with one die kept and four on the table.
func midTurn() tableplay.View {
	return tableplay.View{
		ID:   "mess-hall-table",
		Name: "The mess hall table",
		Game: tableplay.Game{
			ID:   "ladys-favor",
			Name: "Lady's Favor",
			Rules: tablegame.Rules{
				Dice: 5, Sides: 6, KeepAtLeast: 1, FaceScores: []int{1, 2, 0, 4, 5, 6}, Low: true,
			},
			Slots: []string{"Wish", "Wager", "Leap", "Favor", "Fortune"},
		},
		Stake: 20,
		Seats: []tableplay.SeatView{
			{Member: "off-duty-gambler-1", Guard: true, Purse: 300},
			{Member: "off-duty-gambler-2", Guard: true, Purse: 280},
			{Member: "char-alice"},
		},
		Button: "off-duty-gambler-1",
		Carry:  1,
		Hands:  2,
		Hand: &tableplay.HandView{
			Pot:    61,
			Active: "char-alice",
			Seats: []tableplay.HandSeatView{
				{Member: "off-duty-gambler-1", Kept: []int{3, 1, 1, 3, 3}, Done: true, Total: 2},
				{Member: "char-alice", Kept: []int{1}, Rolled: []int{6, 5, 3, 2}, Total: 1},
			},
		},
	}
}

func TestGameTableToProto_AHandMidTurn(t *testing.T) {
	got := GameTableToProto(midTurn())

	require.Equal(t, "mess-hall-table", got.GetId())
	require.Equal(t, "The mess hall table", got.GetName())

	game := got.GetGame()
	require.Equal(t, "ladys-favor", game.GetId())
	require.Equal(t, "Lady's Favor", game.GetName())
	require.Equal(t, int32(5), game.GetDice())
	require.Equal(t, int32(6), game.GetSides())
	require.Equal(t, int32(1), game.GetKeepAtLeast())
	require.Equal(t, []int32{1, 2, 0, 4, 5, 6}, game.GetFaceScores())
	require.True(t, game.GetLowWins())
	require.Equal(t, []string{"Wish", "Wager", "Leap", "Favor", "Fortune"}, game.GetSlots())

	require.Equal(t, int32(20), got.GetStakeCopper())
	require.Equal(t, "off-duty-gambler-1", got.GetButtonMemberId())
	require.Equal(t, int32(1), got.GetCarryCopper())
	require.Equal(t, int32(2), got.GetHandsPlayed())

	seats := got.GetSeats()
	require.Len(t, seats, 3)
	require.Equal(t, "off-duty-gambler-1", seats[0].GetMemberId())
	require.True(t, seats[0].GetGuard())
	require.Equal(t, int32(300), seats[0].GetPurseCopper())
	require.False(t, seats[0].GetSittingOut())
	require.Equal(t, "off-duty-gambler-2", seats[1].GetMemberId())
	require.True(t, seats[1].GetGuard())
	require.Equal(t, int32(280), seats[1].GetPurseCopper())
	require.False(t, seats[1].GetSittingOut())
	require.Equal(t, "char-alice", seats[2].GetMemberId())
	require.False(t, seats[2].GetGuard())
	require.Equal(t, int32(0), seats[2].GetPurseCopper())
	require.False(t, seats[2].GetSittingOut())

	hand := got.GetHand()
	require.NotNil(t, hand)
	require.Equal(t, int32(61), hand.GetPotCopper())
	require.Equal(t, "char-alice", hand.GetActiveMemberId())
	require.Len(t, hand.GetSeats(), 2)

	done := hand.GetSeats()[0]
	require.Equal(t, "off-duty-gambler-1", done.GetMemberId())
	require.Equal(t, []int32{3, 1, 1, 3, 3}, done.GetKept())
	require.Nil(t, done.GetRolled())
	require.True(t, done.GetDone())
	require.Equal(t, int32(2), done.GetTotal())

	active := hand.GetSeats()[1]
	require.Equal(t, "char-alice", active.GetMemberId())
	require.Equal(t, []int32{1}, active.GetKept())
	require.Equal(t, []int32{6, 5, 3, 2}, active.GetRolled())
	require.False(t, active.GetDone())
	require.Equal(t, int32(1), active.GetTotal())
}

func TestGameTableToProto_BetweenHandsThereIsNoHand(t *testing.T) {
	view := midTurn()
	view.Hand = nil
	view.Seats[2].SittingOut = true

	got := GameTableToProto(view)

	require.Nil(t, got.GetHand())
	require.Len(t, got.GetSeats(), 3)
	require.True(t, got.GetSeats()[2].GetSittingOut())
}
