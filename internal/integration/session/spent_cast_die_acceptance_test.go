package session_test

import (
	"context"
	"os"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/refs"
	"github.com/KirkDiggler/rpg-toolkit/tools/spatial"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
	storypb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha2"
	"github.com/KirkDiggler/rpg-api/internal/auth"
	"github.com/KirkDiggler/rpg-api/internal/entities"
	characterrepo "github.com/KirkDiggler/rpg-api/internal/repositories/character"
	"github.com/KirkDiggler/rpg-api/internal/sandboxseed"
	"github.com/KirkDiggler/rpg-api/internal/sessionworld"
)

const spentDieRun = "gate-of-three-spent-cast-die-run"

// spentDieScene is the walk of rpg-project#989 up to the question: on the gate
// of three the seeded cleric casts Guidance on alice through the Cast handler,
// and alice's troupe line to gate-1 (DC 30) misses, so she is asked about the
// die. It never writes the condition onto a sheet.
type spentDieScene struct {
	h          *acceptanceHarness
	cleric     string
	aliceCtx   context.Context
	clericCtx  context.Context
	question   *sessionpb.Declaration
	clericStep *sessionpb.Position
}

func newSpentDieScene(t *testing.T) *spentDieScene {
	t.Helper()
	const clericPlayer = "player-cleric"
	h := newAcceptanceHarness(t)
	aliceCtx := auth.WithPlayerID(context.Background(), staleAlicePlayer)
	_, err := h.charRepo.Create(aliceCtx, characterrepo.CreateInput{
		Character: &entities.Character{Data: armedFighter("alice", staleAlicePlayer)},
	})
	require.NoError(t, err)

	clericCtx := auth.WithPlayerID(context.Background(), clericPlayer)
	made, err := sandboxseed.CreateSandboxCleric(clericCtx, &sandboxseed.CreateSandboxClericInput{
		Client:   &handlerCharacterRPC{h: newCharacterCreationHandler(t, h)},
		Identity: "toolkit-sandbox-cleric",
		Name:     "Toolkit Sandbox Cleric",
	})
	require.NoError(t, err)
	cleric := made.CharacterID
	require.NotEmpty(t, cleric)

	raw, err := os.ReadFile(gateOfThreeSiteFile) //nolint:gosec // repository fixture
	require.NoError(t, err)
	dungeon, err := sessionworld.Compile(raw)
	require.NoError(t, err)
	out := h.launchAtStart(t, spentDieRun, dungeon.Spec, cleric, "alice")
	require.Empty(t, out.Formed, "precondition: nobody fights")

	road := frontGateRoadToYard()
	walkMember(t, h, spentDieRun, "alice", staleAlicePlayer, road)
	walkMember(t, h, spentDieRun, cleric, clericPlayer, road[:len(road)-1])

	// The cast comes after the launch: a launch long-rests every character.
	want := refs.Spells.Guidance().String()
	afford, err := h.handler.Afford(clericCtx, &sessionpb.AffordRequest{Session: spentDieRun, Member: cleric})
	require.NoError(t, err)
	var row *sessionpb.Declaration
	for _, d := range afford.GetDeclarations() {
		if d.GetVerb() == sessionpb.Verb_VERB_CAST && d.GetSpell().GetRef() == want {
			row = d
		}
	}
	require.NotNil(t, row, "the cleric is offered a Guidance cast row")
	_, err = h.handler.Cast(clericCtx, &sessionpb.CastRequest{
		Session: spentDieRun, Member: cleric, DeclarationId: row.GetId(), Targets: []string{"alice"},
	})
	require.NoError(t, err, "the cleric casts Guidance on alice")

	s := &spentDieScene{h: h, cleric: cleric, aliceCtx: aliceCtx, clericCtx: clericCtx,
		clericStep: &sessionpb.Position{X: -5, Y: 9}}
	s.missAt(t, staleGuard, frontGateTroupe)
	return s
}

// missAt has alice say a line fixed to fail and records the question it asks.
func (s *spentDieScene) missAt(t *testing.T, target, line string) {
	t.Helper()
	_, err := sayTo(t, s.h, spentDieRun, "alice", staleAlicePlayer, target, line)
	require.NoError(t, err, "alice says the line and the check pauses on her die")
	s.question = reactRow(s.aliceCtx, t, s.h, spentDieRun, "alice")
	require.NotNil(t, s.question, "alice is asked about the die")
}

// guidanceTerms counts the d4 terms a speech's roll carries: Guidance's die is
// the only d4 on the gate of three's check.
func guidanceTerms(sp *storypb.Speech) int {
	n := 0
	for _, term := range sp.GetRoll().GetTerms() {
		if term.GetDieSize() == 4 {
			n++
		}
	}
	return n
}

func (s *spentDieScene) answer(t *testing.T, choice sessionpb.ReactChoice) {
	t.Helper()
	acts := watchActs(s.aliceCtx, t, s.h, spentDieRun, "alice", func() {
		_, err := s.h.handler.React(s.aliceCtx, &sessionpb.ReactRequest{
			Session: spentDieRun, Member: "alice", DeclarationId: s.question.GetId(), Choice: choice,
		})
		require.NoError(t, err)
	})
	speeches := checkedSpeechOf(acts, "alice")
	require.Len(t, speeches, 1, "the roll-carrying speech is delivered once")
	if choice == sessionpb.ReactChoice_REACT_CHOICE_STRIKE {
		require.Equal(t, 1, guidanceTerms(speeches[0]), "the spent die joined the roll once")
	} else {
		require.Zero(t, guidanceTerms(speeches[0]), "a kept die is not in the roll")
	}
	require.Nil(t, reactRow(s.aliceCtx, t, s.h, spentDieRun, "alice"), "nothing is being asked any more")
}

// clericMoves is another member's command after the answer: it completes.
func (s *spentDieScene) clericMoves(t *testing.T) {
	t.Helper()
	moved, err := s.h.handler.Move(s.clericCtx, &sessionpb.MoveRequest{
		Session: spentDieRun, Member: s.cleric, Path: []*sessionpb.Position{s.clericStep},
	})
	require.NoError(t, err, "the cleric's command is accepted")
	require.Equal(t, sessionpb.MovementStatus_MOVEMENT_STATUS_COMPLETED, moved.GetStatus(), "%s", moved.GetStopReason())
	require.Equal(t, spatial.Position{X: s.clericStep.X, Y: s.clericStep.Y}, whereIs(t, s.h, spentDieRun, s.cleric))
}

// bothLeave is what the web's "Abandon run" calls, for each member.
func (s *spentDieScene) bothLeave(t *testing.T) {
	t.Helper()
	_, err := s.h.handler.Exit(s.aliceCtx, &sessionpb.ExitRequest{Session: spentDieRun, Member: "alice"})
	require.NoError(t, err, "alice leaves")
	_, err = s.h.handler.Exit(s.clericCtx, &sessionpb.ExitRequest{Session: spentDieRun, Member: s.cleric})
	require.NoError(t, err, "the cleric leaves")
}

func TestAcceptance_ASpentCastDieLeavesTheRunSound(t *testing.T) {
	s := newSpentDieScene(t)
	s.answer(t, sessionpb.ReactChoice_REACT_CHOICE_STRIKE)
	s.clericMoves(t)
	s.bothLeave(t)
}

func TestAcceptance_AKeptCastDieLeavesTheRunSoundAndAsksAgain(t *testing.T) {
	s := newSpentDieScene(t)
	first := s.question.GetReaction().GetRef()
	s.answer(t, sessionpb.ReactChoice_REACT_CHOICE_HOLD)
	s.clericMoves(t)
	s.missAt(t, gateOfThreeCaptain, gateOfThreeGuest)
	require.Equal(t, first, s.question.GetReaction().GetRef(), "the same die is asked about again")
	s.bothLeave(t)
}

func TestAcceptance_WalkingAwayFromACastDieQuestionLeavesTheRunSound(t *testing.T) {
	s := newSpentDieScene(t)
	acts := watchActs(s.aliceCtx, t, s.h, spentDieRun, "alice", func() {
		walkAs(t, s.h, spentDieRun, "alice", staleAlicePlayer, []*sessionpb.Position{{X: -5, Y: 9}, {X: -6, Y: 9}, {X: -7, Y: 9}, {X: -8, Y: 9}})
	})
	require.Nil(t, reactRow(s.aliceCtx, t, s.h, spentDieRun, "alice"), "the question is gone")
	speeches := checkedSpeechOf(acts, "alice")
	require.Len(t, speeches, 1, "the roll-carrying speech is delivered once")
	for _, sp := range speeches {
		require.Zero(t, guidanceTerms(sp), "delivered without the die")
	}
	s.clericMoves(t)
	s.bothLeave(t)
}
