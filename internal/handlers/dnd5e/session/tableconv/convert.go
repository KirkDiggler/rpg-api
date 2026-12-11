// Package tableconv spells a game table the session hands over as its wire message. It computes nothing: every total, pot and turn is the toolkit's.
package tableconv

import (
	storypb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha2"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/tableplay"
)

// GameTableToProto spells one table, field for field, as the session built it.
func GameTableToProto(v tableplay.View) *storypb.GameTable {
	out := &storypb.GameTable{
		Id:   v.ID,
		Name: v.Name,
		Game: &storypb.TableGame{
			Id:              v.Game.ID,
			Name:            v.Game.Name,
			Slots:           v.Game.Slots,
			RollBeatSeconds: i32(v.Game.RollBeatSeconds),
		},
		StakeCopper:    i32(v.Stake),
		ButtonMemberId: v.Button,
		CarryCopper:    i32(v.Carry),
		HandsPlayed:    i32(v.Hands),
	}
	// The game's dice, as the session derived them: copied as given. A game with no
	// pieces has no facts and its dice fields stay unset, as a contest's always did.
	if facts := v.Facts; facts != nil {
		out.Game.Dice = i32(facts.Dice)
		out.Game.Sides = i32(facts.Sides)
		out.Game.KeepAtLeast = i32(facts.KeepAtLeast)
		out.Game.FaceScores = i32s(facts.FaceScores)
		out.Game.LowWins = facts.LowWins
	}
	// The game's own names for its things, copied as given: every key and form, nothing
	// derived (no plural, article or capital made here) and nothing filtered. They are
	// public, so they ride with the game on every table; none is no field.
	if len(v.Game.Words) > 0 {
		out.Game.Words = make(map[string]*storypb.TableWordForms, len(v.Game.Words))
		for thing, forms := range v.Game.Words {
			out.Game.Words[thing] = &storypb.TableWordForms{One: forms.One, Many: forms.Many, A: forms.A}
		}
	}
	if v.Seats != nil {
		out.Seats = make([]*storypb.TableSeat, 0, len(v.Seats))
	}
	for _, seat := range v.Seats {
		out.Seats = append(out.Seats, &storypb.TableSeat{
			MemberId:    seat.Member,
			Guard:       seat.Guard,
			PurseCopper: i32(seat.Purse),
			SittingOut:  seat.SittingOut,
		})
	}
	// The game's own scores, as given and in the order given: nothing sorted,
	// filtered or invented. A table-wide score has an empty member id.
	for _, score := range v.Scores {
		out.Scores = append(out.Scores, &storypb.TableScore{Name: score.Name, MemberId: score.Member, Value: i32(score.Value)})
	}
	for _, cheat := range v.Cheats {
		out.Cheats = append(out.Cheats, &storypb.TableCheat{Name: cheat.Name, Kind: cheat.Kind, Skill: cheat.Skill, UsesPerHand: i32(cheat.UsesPerHand)})
	}
	if v.Last != nil {
		out.LastHand = handResultToProto(*v.Last)
	}
	if v.Past != nil {
		out.PastHands = make([]*storypb.TableHandResult, 0, len(v.Past))
		for _, past := range v.Past {
			out.PastHands = append(out.PastHands, handResultToProto(past))
		}
	}
	if v.Hand == nil {
		return out
	}
	hand := &storypb.TableHand{PotCopper: i32(v.Hand.Pot), ActiveMemberId: v.Hand.Active}
	if v.Hand.Seats != nil {
		hand.Seats = make([]*storypb.TableHandSeat, 0, len(v.Hand.Seats))
	}
	for _, seat := range v.Hand.Seats {
		hand.Seats = append(hand.Seats, &storypb.TableHandSeat{
			MemberId:  seat.Member,
			Kept:      i32s(seat.Kept),
			Rolled:    i32s(seat.Rolled),
			UnderCup:  seat.UnderCup,
			Watching:  seat.Watching,
			Turned:    seat.Turned,
			TurnsLeft: turnsLeft(seat.TurnsLeft),
			Done:      seat.Done,
			Total:     i32(seat.Total),
		})
	}
	out.Hand = hand
	return out
}

// handResultToProto spells one settled hand, field for field, as the toolkit
// recorded it. A nil slice stays nil; nothing is computed.
func handResultToProto(r tableplay.HandResult) *storypb.TableHandResult {
	out := &storypb.TableHandResult{
		HandNumber:      i32(r.Hand),
		PotCopper:       i32(r.Pot),
		WinnerMemberIds: r.Winners,
		CarryCopper:     i32(r.Carry),
		Voided:          r.Voided,
	}
	if r.Seats != nil {
		out.Seats = make([]*storypb.TableResultSeat, 0, len(r.Seats))
	}
	for _, seat := range r.Seats {
		out.Seats = append(out.Seats, &storypb.TableResultSeat{
			MemberId: seat.Member,
			Kept:     i32s(seat.Kept),
			Done:     seat.Done,
			Total:    i32(seat.Total),
		})
	}
	if r.Paid != nil {
		out.Paid = make([]*storypb.TablePayment, 0, len(r.Paid))
	}
	for _, pay := range r.Paid {
		out.Paid = append(out.Paid, &storypb.TablePayment{MemberId: pay.Member, AmountCopper: i32(pay.Amount)})
	}
	return out
}

// turnsLeft keeps presence: nil stays unset, and zero is set to 0.
func turnsLeft(left *int) *int32 {
	if left == nil {
		return nil
	}
	v := i32(*left)
	return &v
}

func i32(v int) int32 {
	return int32(v) //nolint:gosec // a die count, face or copper amount at a table fits int32
}

// i32s keeps a nil slice nil.
func i32s(in []int) []int32 {
	if in == nil {
		return nil
	}
	out := make([]int32, len(in))
	for i, v := range in {
		out[i] = i32(v)
	}
	return out
}
