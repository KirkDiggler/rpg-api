package session_test

import (
	"context"
	"os"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/KirkDiggler/rpg-toolkit/tools/spatial"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
	storypb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha2"
	"github.com/KirkDiggler/rpg-api/internal/auth"
	"github.com/KirkDiggler/rpg-api/internal/entities"
	characterrepo "github.com/KirkDiggler/rpg-api/internal/repositories/character"
	"github.com/KirkDiggler/rpg-api/internal/sessionworld"
)

// A GUARD WHO SEES AN ESCAPED PRISONER SHOUTS IN THAT STEP, OVER THE WIRE
// (rpg-project#989, slice 7r, rpg-project#1361): on the front gate, a player
// who is arrested and goes quietly walks out of the cells through the gap in
// the cells' wall and along the road, where no guard sees her; then ONE Move
// whose path goes on past the cell that brings her into gate-1's sight is
// stopped there, she is told gate-1 shouted the alarm in that Move, and a
// fight formed. Built on going_quietly_acceptance_test.go and on the toolkit's
// front_gate_escape_test.go (session module).

const escapeAlarmWords = "The prisoners are out! To arms!"

var (
	// from the cell she is set down in, through the gap in the cells' wall, onto the road.
	escapeCellsToRoad = []*sessionpb.Position{{X: -10, Y: 13}, {X: -9, Y: 13}, {X: -9, Y: 12}}
	// along the road, still behind the wall where no guard sees her.
	escapeAlongTheRoad = []*sessionpb.Position{{X: -8, Y: 11}, {X: -7, Y: 11}}
	// one Move on past the cell gate-1 sees her on.
	escapeWalkOn = []*sessionpb.Position{{X: -6, Y: 11}, {X: -5, Y: 10}, {X: -5, Y: 9}, {X: -5, Y: 8}, {X: -6, Y: 8}}
	escapeSeenAt = spatial.Position{X: -6, Y: 11}
)

// guardSpeech is the lines either gate guard says in acts.
func guardSpeech(acts []*storypb.Act) []string {
	return append(linesOf(acts, "gate-1"), linesOf(acts, "gate-2")...)
}

func TestAcceptance_AGuardShoutsWhenHeSeesTheEscapedPrisoner(t *testing.T) {
	const run = "escape-alarm-run"
	ctx := auth.WithPlayerID(context.Background(), statusPlayer)
	h := newAcceptanceHarness(t)
	_, err := h.charRepo.Create(ctx, characterrepo.CreateInput{
		Character: &entities.Character{Data: armedFighter("alice", statusPlayer)},
	})
	require.NoError(t, err)
	raw, err := os.ReadFile(frontGateSiteFile) //nolint:gosec // repository fixture
	require.NoError(t, err)
	dungeon, err := sessionworld.Compile(raw)
	require.NoError(t, err)
	out := h.launchAtStart(t, run, dungeon.Spec, "alice")
	require.Empty(t, out.Formed, "precondition: nobody fights")

	// Arrested and gone quietly, as going_quietly_acceptance_test.go does.
	walkThroughHails(ctx, t, h, run, frontGateRoadToYard())
	for _, claim := range []string{frontGateGuest, frontGateTroupe} {
		_, sayErr := sayTo(t, h, run, "alice", statusPlayer, "gate-1", claim)
		require.NoError(t, sayErr, "alice says %s (DC 30, every d20 a 20: it fails)", claim)
	}
	_, err = sayTo(t, h, run, "alice", statusPlayer, "gate-1", frontGateQuietly)
	require.NoError(t, err, "alice goes quietly")
	_ = oneStepInFrontGateCells(t, h, run, "alice") // precondition: she stands in the cells
	told := len(storyOf(ctx, t, h.story, run, "alice"))

	// Out through the gap and along the road: no guard sees her, none speaks.
	moved, err := h.handler.Move(ctx, &sessionpb.MoveRequest{Session: run, Member: "alice", Path: escapeCellsToRoad})
	require.NoError(t, err)
	require.Equal(t, sessionpb.MovementStatus_MOVEMENT_STATUS_COMPLETED, moved.GetStatus(), "alice walks out of the cells: %s", moved.GetStopReason())
	require.Equal(t, spatial.Position{X: -9, Y: 12}, whereIs(t, h, run, "alice"), "she stands on the road's first cell")
	moved, err = h.handler.Move(ctx, &sessionpb.MoveRequest{Session: run, Member: "alice", Path: escapeAlongTheRoad})
	require.NoError(t, err)
	require.Equal(t, sessionpb.MovementStatus_MOVEMENT_STATUS_COMPLETED, moved.GetStatus(), "alice walks along the road: %s", moved.GetStopReason())
	require.Nil(t, moved.GetFormed(), "no fight yet")
	before := storyOf(ctx, t, h.story, run, "alice")
	require.Empty(t, guardSpeech(before[told:]), "no guard says a word to her on the way out")
	seen := len(before)

	// ONE Move, no Wait, no other verb, whose path goes on past the cell where he sees her.
	moved, err = h.handler.Move(ctx, &sessionpb.MoveRequest{Session: run, Member: "alice", Path: escapeWalkOn})
	require.NoError(t, err)

	require.Equal(t, sessionpb.MovementStatus_MOVEMENT_STATUS_STOPPED, moved.GetStatus(), "her walk stopped: %s", moved.GetStopReason())
	require.Less(t, len(moved.GetSteps()), len(escapeWalkOn), "fewer steps than the path asked for")
	require.NotEmpty(t, moved.GetSteps())
	last := moved.GetSteps()[len(moved.GetSteps())-1].GetPosition()
	require.Equal(t, escapeSeenAt, spatial.Position{X: last.GetX(), Y: last.GetY()}, "the last step is the cell where he saw her")
	require.Equal(t, escapeSeenAt, whereIs(t, h, run, "alice"), "and she took no step after it")

	// The shout is among the acts that Move gave her, under that Move's act tag.
	gave := storyOf(ctx, t, h.story, run, "alice")[seen:]
	var shouts []*storypb.Act
	for _, a := range gave {
		if sp := spokenBy(a, "gate-1"); sp != nil && sp.GetWords() == escapeAlarmWords {
			shouts = append(shouts, a)
		}
	}
	require.Len(t, shouts, 1, "gate-1 shouts the alarm once, in that Move: %v", guardSpeech(gave))
	require.Equal(t, storypb.Loudness_LOUDNESS_SHOUT, shouts[0].GetSpeech().GetLoudness())
	require.NotEmpty(t, shouts[0].GetAct(), "the shout carries an act tag")
	for _, a := range gave {
		if a.GetWalk() != nil {
			require.Equal(t, shouts[0].GetAct(), a.GetAct(), "the shout is under the act tag of the Move that made the sighting")
		}
	}

	// A fight formed, and it shows over the wire three ways.
	require.NotNil(t, moved.GetFormed(), "the Move says a fight formed")
	require.Contains(t, moved.GetFormed().GetOrder(), "alice")
	require.Contains(t, moved.GetFormed().GetOrder(), "gate-1")
	formedActs := 0
	for _, a := range gave {
		if a.GetClock().GetMark() == storypb.ClockMark_CLOCK_MARK_FIGHT_FORMED {
			formedActs++
		}
	}
	require.Equal(t, 1, formedActs, "her story holds one fight-formed clock act from that Move")
	turn, err := h.handler.Turn(ctx, &sessionpb.TurnRequest{Session: run, Member: "alice"})
	require.NoError(t, err)
	require.Equal(t, sessionpb.ClockKind_CLOCK_KIND_TURN, turn.GetClock(), "her clock is a turn clock")
}
