package session_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
	storypb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha2"
)

const sentenceNoDealInAFight = "No hand can be dealt while someone at the table is in a fight."

// TestAcceptance_AFightAtTheTableCallsTheHandOff (rpg-project#1617, the
// operator's ruling 32 on rpg-project#851): alice and bob sit with a hand open
// and their stakes paid; alice rolls under the cup, then strikes a seated
// guard. Everything is read as a client receives it: the hand is called off for
// every seat and told on every stream, every stake is back in its wallet, the
// tables list shows no hand and no deal on offer, a deal is refused with the
// session's sentence, nobody is unseated, and nothing the table told carries a
// face from under a cup. When the fight is over the next deal plays.
//
// The mutant it kills: the handler's case for ErrFightAtTable removed, so the
// refusal falls to Internal (run with that case reverted, the deal lines fail
// "never Internal"). On the older session pin the called-off step never
// arrives and the stakes stay in the pot.
func TestAcceptance_AFightAtTheTableCallsTheHandOff(t *testing.T) {
	s := undealtScene(t, "fight-at-table-run", map[string]int{"alice": 10, "bob": 10})
	seats := []string{"alice", "bob"}
	wallet := func(who string) int { return storedSheetOf(t, s.h.charRepo, who).Wallet.Copper }
	for _, who := range seats {
		s.move(who, sitReq())
	}

	// Positive first: before the deal a deal is offered, then a hand is open
	// and both stakes are paid.
	for _, who := range seats {
		require.Contains(t, offersOf(s.read(who)), "deal", "positive first: %s is offered a deal", who)
	}
	s.move("alice", dealReq())
	playOn(ctxFor("alice"), t, s.h, s.run, "alice")
	before := s.read("alice")
	require.NotNil(t, before.GetHand(), "positive first: a hand is open")
	require.Len(t, before.GetSeats(), 4, "two players and two guards sit")
	for _, who := range seats {
		require.Equal(t, 80, wallet(who), "%s's stake of 20 left the wallet", who)
	}
	rolled := s.move("alice", rollReq())
	require.Equal(t, []int32{6, 6, 6, 6, 6}, handSeatOf(t, rolled, "alice").GetRolled(), "positive first: a cup is down with faces under it")

	// Alice strikes the guard beside her while both seats hold a stream.
	var attackErr error
	got := map[string][]*storypb.Act{}
	got["bob"] = watchActs(ctxFor("bob"), t, s.h, s.run, "bob", func() {
		got["alice"] = watchActs(ctxFor("alice"), t, s.h, s.run, "alice", func() {
			row := attackRow(ctxFor("alice"), t, s.h, s.run, "alice")
			require.True(t, attackCandidate(t, row, tableGambler1).GetAvailable(), "positive first: the guard is in reach")
			_, attackErr = s.h.handler.Attack(ctxFor("alice"), &sessionpb.AttackRequest{
				Session: s.run, Attacker: "alice", Target: tableGambler1, DeclarationId: row.GetId(),
			})
		})
	})
	require.NoError(t, attackErr, "the swing lands as an ordinary attack")

	// The hand is called off for the whole table, told to every seat.
	for _, who := range seats {
		off := stepsOfKind(got[who], storypb.TableStepKind_TABLE_STEP_KIND_CALLED_OFF)
		require.Len(t, off, 1, "%s is told the hand was called off, once", who)
		require.Equal(t, messHallTable, off[0].GetTableId(), who)
		require.Nil(t, off[0].GetTable().GetHand(), "%s: the table the step carries has no hand", who)
	}

	// Every stake is back, and the seats are kept.
	for _, who := range seats {
		require.Equal(t, 100, wallet(who), "%s's stake went back to what it was before the deal", who)
		table := s.read(who)
		require.Nil(t, table.GetHand(), "%s: the tables list shows no hand open", who)
		require.Len(t, table.GetSeats(), 4, "%s: nobody was unseated", who)
		require.NotContains(t, offersOf(table), "deal", "%s: a deal is not offered while the fight lasts", who)
	}

	// A deal is refused with the session's sentence, and is not Internal.
	for _, who := range seats {
		refusedAs(t, who+"'s deal", s.moveErr(who, dealReq()), codes.FailedPrecondition, sentenceNoDealInAFight)
		require.Equal(t, 100, wallet(who), "%s: a refused deal took nothing", who)
	}

	// No step of the strike carries a face from under a cup.
	for who, acts := range got {
		for _, step := range tableSteps(acts) {
			require.Empty(t, step.GetFaces(), "%s: no step carries faces", who)
			require.Empty(t, step.GetKept(), "%s: no step carries kept dice", who)
			for _, seat := range step.GetTable().GetHand().GetSeats() {
				require.Empty(t, seat.GetRolled(), "%s: no step's table shows a cup's faces", who)
			}
		}
	}

	// The fight reaches its end: gambler-1 fell to the first blow, and the
	// guard who stays in it falls to alice's next. Positive first: while he
	// stands the deal is still refused; when the fight is over a deal is
	// offered again and plays, with the next deal, as the session says.
	row := attackRow(ctxFor("alice"), t, s.h, s.run, "alice")
	require.True(t, attackCandidate(t, row, tableGambler2).GetAvailable(), "positive first: the other guard is in reach")
	require.NotContains(t, offersOf(s.read("bob")), "deal", "positive first: still no deal while he stands")
	_, err := s.h.handler.Attack(ctxFor("alice"), &sessionpb.AttackRequest{
		Session: s.run, Attacker: "alice", Target: tableGambler2, DeclarationId: row.GetId(),
	})
	require.NoError(t, err)
	for _, who := range seats {
		require.Contains(t, offersOf(s.read(who)), "deal", "%s: the deal is offered again once the fight is over", who)
	}
	dealt := s.move("alice", dealReq())
	require.NotNil(t, dealt.GetHand(), "the next deal plays")
	for _, who := range seats {
		require.Equal(t, 80, wallet(who), "%s: the new hand's stake is paid", who)
	}
}
