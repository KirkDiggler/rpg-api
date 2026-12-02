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

// TestAcceptance_AMemberHoldingTwoDiceIsAskedAboutEachInTurn (rpg-project#989):
// on the gate of three, alice holds Guidance and then Bardic Inspiration. Her
// checked line (DC 30) asks about Guidance first; her answer closes that
// question and the next Afford carries a SECOND, different one about
// Inspiration, with nothing landed yet. Only she is held meanwhile. Her second
// answer lands the check, once.
func TestAcceptance_AMemberHoldingTwoDiceIsAskedAboutEachInTurn(t *testing.T) {
	const (
		run      = "gate-each-offer-run"
		guidance = "dnd5e:conditions:guided"
		inspired = "dnd5e:conditions:inspired"
	)
	h := newAcceptanceHarness(t)
	ctx := auth.WithPlayerID(context.Background(), staleAlicePlayer)
	for _, c := range []struct{ id, player string }{{"alice", staleAlicePlayer}, {"bob", staleBobPlayer}} {
		_, err := h.charRepo.Create(ctx, characterrepo.CreateInput{
			Character: &entities.Character{Data: armedFighter(c.id, c.player)},
		})
		require.NoError(t, err)
	}
	raw, err := os.ReadFile(gateOfThreeSiteFile) //nolint:gosec // repository fixture
	require.NoError(t, err)
	dungeon, err := sessionworld.Compile(raw)
	require.NoError(t, err)
	out := h.launchAtStart(t, run, dungeon.Spec, "alice", "bob")
	require.Empty(t, out.Formed, "precondition: nobody fights")

	road := frontGateRoadToYard()
	walkMember(t, h, run, "alice", staleAlicePlayer, road)
	walkMember(t, h, run, "bob", staleBobPlayer, road[:len(road)-1])
	giveGuidance(t, h, "alice")
	giveInspiration(t, h, "alice")

	_, err = sayTo(t, h, run, "alice", staleAlicePlayer, staleGuard, frontGateTroupe)
	require.NoError(t, err, "alice makes the claim and the check pauses on her first die")

	aliceCtx := auth.WithPlayerID(context.Background(), staleAlicePlayer)
	first := reactRow(aliceCtx, t, h, run, "alice")
	require.NotNil(t, first, "alice is asked")
	require.Equal(t, guidance, first.GetReaction().GetRef(), "the die granted first is asked first")

	// -- She holds the first. It is a new question that opens, not the end. --
	var answered *sessionpb.ReactResponse
	acts := watchActs(aliceCtx, t, h, run, "alice", func() {
		var err error
		answered, err = h.handler.React(aliceCtx, &sessionpb.ReactRequest{
			Session: run, Member: "alice", DeclarationId: first.GetId(),
			Choice: sessionpb.ReactChoice_REACT_CHOICE_HOLD,
		})
		require.NoError(t, err)
	})
	require.NotNil(t, answered, "the answer is returned")
	windows := rollWindowsIn(acts)
	require.Len(t, windows, 1, "exactly one question opens after the first answer")
	require.Equal(t, inspired, windows[0].GetOffer().GetRef(), "the second question is about Inspiration")
	require.Equal(t, "alice", windows[0].GetAudience().GetId(), "and it is asked of alice")
	for _, a := range acts {
		if sp := a.GetSpeech(); sp != nil && sp.GetSpeaker().GetId() == "alice" {
			require.Nil(t, sp.GetRoll(), "nothing has landed while a die is still to be asked")
		}
	}

	second := reactRow(aliceCtx, t, h, run, "alice")
	require.NotNil(t, second, "alice is asked again")
	require.Equal(t, inspired, second.GetReaction().GetRef())
	require.NotEqual(t, first.GetId(), second.GetId(), "a new question has a new declaration id")
	require.NotEqual(t, first.GetReaction().GetRef(), second.GetReaction().GetRef(),
		"the offer's ref tells the two questions apart")

	// -- Only alice is held: bob's step is sent and completes. --
	bobCtx := auth.WithPlayerID(context.Background(), staleBobPlayer)
	require.Nil(t, reactRow(bobCtx, t, h, run, "bob"), "bob is not asked")
	step := &sessionpb.Position{X: -6, Y: 11} // back along the road, a cell the walk already crossed
	moved, err := h.handler.Move(bobCtx, &sessionpb.MoveRequest{
		Session: run, Member: "bob", Path: []*sessionpb.Position{step},
	})
	require.NoError(t, err, "bob's verb is sent and accepted while alice is asked")
	require.Equal(t, sessionpb.MovementStatus_MOVEMENT_STATUS_COMPLETED, moved.GetStatus(), "%s", moved.GetStopReason())
	require.Equal(t, spatial.Position{X: step.X, Y: step.Y}, whereIs(t, h, run, "bob"))

	// -- She holds the second. The check lands once. --
	acts = watchActs(aliceCtx, t, h, run, "alice", func() {
		_, err := h.handler.React(aliceCtx, &sessionpb.ReactRequest{
			Session: run, Member: "alice", DeclarationId: second.GetId(),
			Choice: sessionpb.ReactChoice_REACT_CHOICE_HOLD,
		})
		require.NoError(t, err)
	})
	require.Len(t, checkedSpeechOf(acts, "alice"), 1, "exactly one speech of alice's carries her check's roll")
	require.Nil(t, reactRow(aliceCtx, t, h, run, "alice"), "nothing is being asked any more")
}

// checkedSpeechOf returns member's Speech acts that carry a roll.
func checkedSpeechOf(acts []*storypb.Act, member string) []*storypb.Speech {
	var out []*storypb.Speech
	for _, a := range acts {
		if sp := a.GetSpeech(); sp != nil && sp.GetSpeaker().GetId() == member && sp.GetRoll() != nil {
			out = append(out, sp)
		}
	}
	return out
}
