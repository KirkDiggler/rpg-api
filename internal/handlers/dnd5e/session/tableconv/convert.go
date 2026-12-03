// Package tableconv spells a game table the session hands over as its wire message. It computes nothing: every total, pot and turn is the toolkit's.
package tableconv

import (
	storypb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha2"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/tableplay"
)

// GameTableToProto spells one table, field for field, as the session built it.
func GameTableToProto(v tableplay.View) *storypb.GameTable {
	rules := v.Game.Rules
	out := &storypb.GameTable{
		Id:   v.ID,
		Name: v.Name,
		Game: &storypb.TableGame{
			Id:          v.Game.ID,
			Name:        v.Game.Name,
			Dice:        i32(rules.Dice),
			Sides:       i32(rules.Sides),
			KeepAtLeast: i32(rules.KeepAtLeast),
			FaceScores:  i32s(rules.FaceScores),
			LowWins:     rules.Low,
			Slots:       v.Game.Slots,
		},
		StakeCopper:    i32(v.Stake),
		ButtonMemberId: v.Button,
		CarryCopper:    i32(v.Carry),
		HandsPlayed:    i32(v.Hands),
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
	if v.Hand == nil {
		return out
	}
	hand := &storypb.TableHand{PotCopper: i32(v.Hand.Pot), ActiveMemberId: v.Hand.Active}
	if v.Hand.Seats != nil {
		hand.Seats = make([]*storypb.TableHandSeat, 0, len(v.Hand.Seats))
	}
	for _, seat := range v.Hand.Seats {
		hand.Seats = append(hand.Seats, &storypb.TableHandSeat{
			MemberId: seat.Member,
			Kept:     i32s(seat.Kept),
			Rolled:   i32s(seat.Rolled),
			Done:     seat.Done,
			Total:    i32(seat.Total),
		})
	}
	out.Hand = hand
	return out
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
