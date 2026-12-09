package session_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
	storypb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha2"
)

func playOnReq() *sessionpb.TableMoveRequest {
	return &sessionpb.TableMoveRequest{Move: &sessionpb.TableMoveRequest_PlayOn{PlayOn: &sessionpb.TablePlayOn{}}}
}

// guardFacesIn is every face the guard's seat shows in the table of every act
// in acts (a step's table is the table after that step).
func guardFacesIn(acts []*storypb.Act, guard string) [][]int32 {
	var out [][]int32
	for _, step := range tableSteps(acts) {
		for _, seat := range step.GetTable().GetHand().GetSeats() {
			if seat.GetMemberId() == guard && len(seat.GetRolled()) > 0 {
				out = append(out, seat.GetRolled())
			}
		}
	}
	return out
}

// TestAcceptance_AGuardWaitsUnderTheCupAndTheNudgePlaysHimOn (rpg-project#1639):
// a guard goes first and his roll sits under the cup for the game's beat. In
// that time every viewer's answer says a cup is down and shows no face; a
// player's Watch is accepted; a nudge before the wait ends changes nothing and
// is no error; at the end the nudge shows him and plays him on.
//
// Positive first: the same view (a seat's rolled faces on a table of the story)
// DOES carry the faces once he is shown, so the empty reads during the wait
// mean something. Hand-breaks: a session that shows the guard's roll at the
// deal (the behaviour before the wait) fails the "no face" lines; a nudge that
// plays him on before the beat fails the "changes nothing" lines.
func TestAcceptance_AGuardWaitsUnderTheCupAndTheNudgePlaysHimOn(t *testing.T) {
	const beat = 3 * time.Second
	s := seatedCheatScene(t, "guard-wait-run", nil, "dave") // dave stands in the room and never sits
	viewers := []string{"alice", "bob", "carol", "dave"}
	dealtAt := s.h.clock.Now()
	dealt := s.move("alice", dealReq())

	// The guard has the go and his cup is down.
	require.Equal(t, tableGambler1, dealt.GetHand().GetActiveMemberId(), "precondition: a guard goes first")
	require.True(t, handSeatOf(t, dealt, tableGambler1).GetUnderCup(), "precondition: his cup is down")

	// The nudge is offered to every seated player with the wait; a bystander
	// who never sat is offered none.
	for _, who := range []string{"alice", "bob", "carol"} {
		offer := playOnOffer(s.read(who))
		require.NotNil(t, offer, "%s is offered the nudge", who)
		require.NotNil(t, offer.GetNotBefore(), "%s's nudge carries its wait", who)
		require.True(t, dealtAt.Add(beat).Equal(offer.GetNotBefore().AsTime()), "the wait is the cup's stamp plus the beat: %v", offer.GetNotBefore().AsTime())
	}
	require.Nil(t, playOnOffer(s.read("dave")), "a member who never sat is offered no nudge")

	// A player's Watch during the wait is accepted.
	s.dice.queue(bobWatch)
	watched := s.move("alice", watchReq())
	require.True(t, handSeatOf(t, watched, "alice").GetWatching(), "the Watch was accepted: her seat says watching")

	// A nudge before the wait ends changes nothing, and is no error.
	s.h.clock.Advance(2 * time.Second)
	beforeReads := map[string]*storypb.GameTable{}
	for _, who := range viewers {
		beforeReads[who] = s.read(who)
	}
	storyBefore := s.story("bob")
	early, err := s.h.handler.TableMove(ctxFor("bob"), &sessionpb.TableMoveRequest{
		Session: s.run, Member: "bob", TableId: messHallTable,
		Move: playOnReq().Move,
	})
	require.NoError(t, err, "a nudge with nothing due is a success")
	require.True(t, proto.Equal(beforeReads["bob"], early.GetTable()), "the table is as it was")
	require.Empty(t, early.GetSaved().GetWritten(), "nothing was saved")
	require.False(t, early.GetDelivery().GetFailed())
	require.Len(t, s.story("bob"), len(storyBefore), "nothing was recorded or told")

	// The wait ends: the nudge shows him and plays him on.
	s.h.clock.Advance(time.Second)
	require.True(t, !s.h.clock.Now().Before(dealtAt.Add(beat)), "precondition: the wait is over")
	s.move("bob", playOnReq())
	after := s.story("bob")

	// Positive first: his shown step carries his faces, in a view that is the
	// table after it, with the cup lifted.
	var shown *storypb.TableStepAct
	for _, step := range stepsOfKind(after, storypb.TableStepKind_TABLE_STEP_KIND_SHOWN) {
		if step.GetSeatMemberId() == tableGambler1 {
			shown = step
		}
	}
	require.NotNil(t, shown, "the nudge showed the guard's roll")
	require.Equal(t, cupFaces, shown.GetFaces())
	require.Equal(t, cupFaces, handSeatOf(t, shown.GetTable(), tableGambler1).GetRolled(), "the view carries the faces once shown")
	require.False(t, handSeatOf(t, shown.GetTable(), tableGambler1).GetUnderCup())
	require.NotEmpty(t, guardFacesIn(after, tableGambler1), "positive control: this reading sees faces when there are some")

	// Then the wait: no viewer's answer showed a face, and no act of the story
	// held one.
	for _, who := range viewers {
		seat := handSeatOf(t, beforeReads[who], tableGambler1)
		require.True(t, seat.GetUnderCup(), "%s is shown a cup", who)
		require.Empty(t, seat.GetRolled(), "%s is shown no face under the cup", who)
	}
	require.Empty(t, guardFacesIn(storyBefore, tableGambler1), "no act told before the wait ended holds a face")
	require.Empty(t, stepsOfKind(storyBefore, storypb.TableStepKind_TABLE_STEP_KIND_SHOWN), "he was not shown before the wait ended")
}
