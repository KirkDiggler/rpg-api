package tableconv

import (
	"time"

	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/stretchr/testify/require"

	storypb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha2"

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

// tiedResult is a settled three-way tie of 63 copper with one copper carried.
func tiedResult() tableplay.HandResult {
	return tableplay.HandResult{
		Hand: 3,
		Pot:  63,
		Seats: []tableplay.ResultSeat{
			{Member: "off-duty-gambler-1", Kept: []int{1, 1, 1, 1, 1}, Done: true, Total: 5},
			{Member: "char-alice", Kept: []int{3, 3}, Done: true, Total: 5},
			{Member: "off-duty-gambler-2", Kept: []int{2}, Done: true, Total: 5},
		},
		Winners: []string{"off-duty-gambler-1", "char-alice", "off-duty-gambler-2"},
		Paid: []tableplay.Payment{
			{Member: "off-duty-gambler-1", Amount: 21},
			{Member: "char-alice", Amount: 21},
			{Member: "off-duty-gambler-2", Amount: 21},
		},
		Carry: 0,
	}
}

func TestGameTableToProto_ATableAfterASettleCarriesItsResult(t *testing.T) {
	view := midTurn()
	view.Hand = nil
	last := tiedResult()
	last.Pot, last.Carry = 64, 1
	last.Paid[0].Amount, last.Paid[1].Amount, last.Paid[2].Amount = 21, 21, 21
	view.Last = &last
	view.Past = []tableplay.HandResult{last, tiedResult()}

	got := GameTableToProto(view)

	require.Nil(t, got.GetHand())
	res := got.GetLastHand()
	require.NotNil(t, res)
	require.Equal(t, int32(3), res.GetHandNumber())
	require.Equal(t, int32(64), res.GetPotCopper())
	require.Equal(t, int32(1), res.GetCarryCopper())
	require.False(t, res.GetVoided())
	require.Equal(t, []string{"off-duty-gambler-1", "char-alice", "off-duty-gambler-2"}, res.GetWinnerMemberIds())
	require.Len(t, res.GetSeats(), 3)
	require.Equal(t, "char-alice", res.GetSeats()[1].GetMemberId())
	require.Equal(t, []int32{3, 3}, res.GetSeats()[1].GetKept())
	require.True(t, res.GetSeats()[1].GetDone())
	require.Equal(t, int32(5), res.GetSeats()[1].GetTotal())
	require.Len(t, res.GetPaid(), 3)
	require.Equal(t, "off-duty-gambler-2", res.GetPaid()[2].GetMemberId())
	require.Equal(t, int32(21), res.GetPaid()[2].GetAmountCopper())

	require.Len(t, got.GetPastHands(), 2)
	require.Equal(t, int32(64), got.GetPastHands()[0].GetPotCopper(), "newest first, as the toolkit gave them")
	require.Equal(t, int32(63), got.GetPastHands()[1].GetPotCopper())
}

func TestGameTableToProto_ARecordedStepCarriesNoPastHands(t *testing.T) {
	view := midTurn()
	view.Hand = nil
	last := tiedResult()
	view.Last = &last
	view.Past = nil

	got := GameTableToProto(view)

	require.NotNil(t, got.GetLastHand())
	require.Empty(t, got.GetPastHands())

	view.Last = nil
	require.Nil(t, GameTableToProto(view).GetLastHand(), "no result once the next hand is dealt")
}

func TestGameTableToProto_AVoidedHand(t *testing.T) {
	view := midTurn()
	view.Hand = nil
	view.Last = &tableplay.HandResult{Hand: 4, Pot: 40, Carry: 40, Voided: true}

	res := GameTableToProto(view).GetLastHand()

	require.True(t, res.GetVoided())
	require.Equal(t, int32(40), res.GetPotCopper())
	require.Equal(t, int32(40), res.GetCarryCopper())
	require.Empty(t, res.GetSeats())
	require.Empty(t, res.GetWinnerMemberIds())
	require.Empty(t, res.GetPaid())
}

func TestGameTableToProto_ARollUnderTheCupIsACupAndNoFaces(t *testing.T) {
	view := midTurn()
	view.Game.RollBeatSeconds = 3
	view.Hand.Seats[1].Rolled = nil
	view.Hand.Seats[1].UnderCup = true

	got := GameTableToProto(view)

	require.Equal(t, int32(3), got.GetGame().GetRollBeatSeconds())
	alice := handSeat(t, got, "char-alice")
	require.True(t, alice.GetUnderCup())
	require.Empty(t, alice.GetRolled())
	require.False(t, handSeat(t, got, "off-duty-gambler-1").GetUnderCup(), "a seat with no cup shows none")
}

func TestGameTableToProto_TheRollerSeesHerFacesUnderTheCup(t *testing.T) {
	view := midTurn()
	view.Hand.Seats[1].UnderCup = true

	alice := handSeat(t, GameTableToProto(view), "char-alice")

	require.True(t, alice.GetUnderCup())
	require.Equal(t, []int32{6, 5, 3, 2}, alice.GetRolled())
}

func TestGameTableToProto_ABeatOfZeroIsZeroOnTheWire(t *testing.T) {
	require.Zero(t, GameTableToProto(midTurn()).GetGame().GetRollBeatSeconds())
}

func handSeat(t *testing.T, table *storypb.GameTable, member string) *storypb.TableHandSeat {
	t.Helper()
	for _, seat := range table.GetHand().GetSeats() {
		if seat.GetMemberId() == member {
			return seat
		}
	}
	require.FailNow(t, "no such hand seat", member)
	return nil
}

func TestGameTableToProto_AViewersOwnSeatSaysWatchingAndTurned(t *testing.T) {
	view := midTurn()
	view.Hand.Seats[1].Watching = true
	view.Hand.Seats[1].Turned = true

	got := GameTableToProto(view)

	require.True(t, handSeat(t, got, "char-alice").GetWatching())
	require.True(t, handSeat(t, got, "char-alice").GetTurned())
	require.False(t, handSeat(t, got, "off-duty-gambler-1").GetWatching(), "a seat with no flag shows none")
	require.False(t, handSeat(t, got, "off-duty-gambler-1").GetTurned())
}

func TestGameTableToProto_TheCheatsThisTableAllows(t *testing.T) {
	view := midTurn()
	view.Cheats = []tableplay.Cheat{{Name: "palm", Kind: "turn", Skill: "sleight-of-hand"}, {Name: "slip", Kind: "turn"}}

	got := GameTableToProto(view)

	require.Len(t, got.GetCheats(), 2)
	require.Equal(t, "palm", got.GetCheats()[0].GetName())
	require.Equal(t, "turn", got.GetCheats()[0].GetKind())
	require.Equal(t, "sleight-of-hand", got.GetCheats()[0].GetSkill())
	require.Equal(t, "slip", got.GetCheats()[1].GetName())
	require.Empty(t, GameTableToProto(midTurn()).GetCheats(), "a table that allows none has none")
}

func TestGameTableToProto_TurnsLeftKeepsPresence(t *testing.T) {
	view := midTurn()
	// no limit: unset.
	require.Nil(t, handSeat(t, GameTableToProto(view), "char-alice").TurnsLeft, "no limit leaves it unset")

	two, zero := 2, 0
	view.Hand.Seats[1].TurnsLeft = &two
	got := handSeat(t, GameTableToProto(view), "char-alice")
	require.NotNil(t, got.TurnsLeft)
	require.Equal(t, int32(2), got.GetTurnsLeft())
	require.Nil(t, handSeat(t, GameTableToProto(view), "off-duty-gambler-1").TurnsLeft, "another seat's stays unset")

	view.Hand.Seats[1].TurnsLeft = &zero
	got = handSeat(t, GameTableToProto(view), "char-alice")
	require.NotNil(t, got.TurnsLeft, "a limit reached is set to zero, not unset")
	require.Equal(t, int32(0), got.GetTurnsLeft())
}

func TestGameTableToProto_TheCheatCarriesItsLimit(t *testing.T) {
	view := midTurn()
	view.Cheats = []tableplay.Cheat{{Name: "palm", Kind: "turn", UsesPerHand: 2}, {Name: "slip", Kind: "turn"}}
	got := GameTableToProto(view)
	require.Equal(t, int32(2), got.GetCheats()[0].GetUsesPerHand())
	require.Zero(t, got.GetCheats()[1].GetUsesPerHand(), "no limit is zero on the wire")
}

// TestGameTableToProto_NeverSetsAsOfOrOffers: the converter builds the shared
// spelling, a step's included, so it takes no time and sets neither field
// (rpg-project#1620 S12a). It is StampPerViewer that sets as_of.
func TestGameTableToProto_NeverSetsAsOfOrOffers(t *testing.T) {
	got := GameTableToProto(midTurn())
	require.Nil(t, got.GetAsOf())
	require.Nil(t, got.GetOffers())
}

func TestStampPerViewer_SetsAsOfAndNothingElse(t *testing.T) {
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	got := StampPerViewer(GameTableToProto(midTurn()), now)
	require.NotNil(t, got.GetAsOf())
	require.True(t, now.Equal(got.GetAsOf().AsTime()))
	require.Nil(t, got.GetOffers(), "offers stay absent, never an empty message")

	got.AsOf = nil
	require.True(t, proto.Equal(GameTableToProto(midTurn()), got), "the stamp changes as_of and nothing else")
}
