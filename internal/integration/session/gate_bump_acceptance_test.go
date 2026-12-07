package session_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
	storypb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha2"
	"github.com/KirkDiggler/rpg-api/internal/auth"
)

func barredActs(acts []*storypb.Act) []*storypb.BarredAct {
	var out []*storypb.BarredAct
	for _, a := range acts {
		if b := a.GetBarred(); b != nil {
			out = append(out, b)
		}
	}
	return out
}

// spokenBy returns the speech only when the reader caught the words and saw who spoke.
func spokenBy(a *storypb.Act, who string) *storypb.Speech {
	if sp := a.GetSpeech(); sp != nil && sp.GetSpeaker().GetId() == who && sp.Words != nil {
		return sp
	}
	return nil
}

func linesOf(acts []*storypb.Act, who string) []string {
	var out []string
	for _, a := range acts {
		if sp := spokenBy(a, who); sp != nil {
			out = append(out, sp.GetWords())
		}
	}
	return out
}

// The client keys the line to the bump by its act correlation (rpg-project#842).
func requireAnsweredUnderTheBump(t *testing.T, acts []*storypb.Act, who string) {
	t.Helper()
	var bump, line string
	for _, a := range acts {
		if a.GetBarred() != nil {
			require.Empty(t, bump, "one bump")
			bump = a.GetAct()
		}
		if spokenBy(a, who) != nil {
			require.Empty(t, line, "one line")
			line = a.GetAct()
		}
	}
	require.NotEmpty(t, bump, "the bump carries an act correlation")
	require.Equal(t, bump, line, "the guard's line rides the bump's act")
}

// TestSmoke_GateBump checks the stopped Move response and Alice's correlated live
// acts on the shipped castle. The encounter owns the wall, door and path rules.
func TestSmoke_GateBump(t *testing.T) {
	if testing.Short() {
		t.Skip("shipped-castle smoke: run make test-smoke")
	}
	ctx := auth.WithPlayerID(context.Background(), "player-alice")
	h := newAcceptanceHarnessWithDice(t, standAsideDice{})
	const run = "gate-bump-run"
	out := launchTheMadKing(t, h, run, -1, 7)
	require.Empty(t, out.Formed, "precondition: the gate guards are neutral, nobody fights")
	guard := launched(t, out, gatePosted)

	for _, want := range []string{"Whoa there, buddy. Can I help you?", "I said, can I help you?"} {
		var moved *sessionpb.MoveResponse
		acts := watchActs(ctx, t, h, run, "alice", func() {
			var err error
			moved, err = h.handler.Move(ctx, &sessionpb.MoveRequest{
				Session: run, Member: "alice", Path: []*sessionpb.Position{beneathTheGate(), pastTheGate()},
			})
			require.NoError(t, err, "a bump is an answer, never an error")
		})
		require.Equal(t, sessionpb.MovementStatus_MOVEMENT_STATUS_STOPPED, moved.GetStatus())
		require.Equal(t, guard.Name+" stands in the way", moved.GetStopReason())
		require.Empty(t, moved.GetSteps())
		require.Nil(t, moved.GetFormed())

		bumps := barredActs(acts)
		require.Len(t, bumps, 1)
		require.Equal(t, "alice", bumps[0].GetMover().GetId())
		require.Equal(t, gatePosted, bumps[0].GetBarrier().GetId())
		cell := bumps[0].GetCell()
		require.NotNil(t, cell)
		require.Equal(t, [2]float64{beneathTheGate().GetX(), beneathTheGate().GetY()}, [2]float64{cell.GetX(), cell.GetY()})
		require.Empty(t, bumps[0].GetDoor())
		require.Equal(t, []string{want}, linesOf(acts, gatePosted))
		requireAnsweredUnderTheBump(t, acts, gatePosted)
	}
}
