package session_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
	storypb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha2"
	"github.com/KirkDiggler/rpg-api/internal/auth"
	"github.com/KirkDiggler/rpg-api/internal/entities"
	characterrepo "github.com/KirkDiggler/rpg-api/internal/repositories/character"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/refs"
)

// movementSuffix reads the entire suffix after a completed delivery, including
// empty suffixes, without using a live-stream timeout as evidence of absence.
func movementSuffix(ctx context.Context, t *testing.T, h *acceptanceHarness, run, member, cursor string) []*storypb.Act {
	t.Helper()
	var acts []*storypb.Act
	for {
		page, err := h.story.GetStory(ctx, &storypb.GetStoryRequest{Session: run, Member: member, AfterId: cursor})
		require.NoError(t, err)
		require.False(t, page.GetRestarted())
		acts = append(acts, page.GetActs()...)
		if !page.GetMore() {
			break
		}
		require.NotEmpty(t, page.GetActs())
		cursor = page.GetActs()[len(page.GetActs())-1].GetId()
	}
	if len(acts) > 0 {
		require.True(t, acts[len(acts)-1].GetRunEnd())
	}
	return acts
}
func movementCursor(ctx context.Context, t *testing.T, h *acceptanceHarness, run, member string) string {
	t.Helper()
	acts := storyOf(ctx, t, h.story, run, member)
	require.NotEmpty(t, acts)
	last := acts[len(acts)-1]
	require.True(t, last.GetRunEnd())
	return last.GetId()
}
func movementWalk(t *testing.T, acts []*storypb.Act, x, y float64) {
	t.Helper()
	var walks []*storypb.Act
	for _, a := range acts {
		if a.GetWalk() != nil {
			walks = append(walks, a)
		}
	}
	require.Len(t, walks, 1)
	a := walks[0]
	w := a.GetWalk()
	require.Equal(t, "alice", w.GetMover().GetId())
	require.Equal(t, storypb.MoveKind_MOVE_KIND_OWN, w.GetKind())
	require.Empty(t, w.GetCause())
	require.False(t, w.GetForced())
	require.Empty(t, viaIDs(a))
	require.Len(t, w.GetPath(), 1)
	require.Equal(t, x, w.GetPath()[0].GetCell().GetX())
	require.Equal(t, y, w.GetPath()[0].GetCell().GetY())
}

// TestAcceptance_MovementStoryByRecipient characterizes the owner and a
// GetView-confirmed visible peer. Only the owner's voluntary Walk is checked
// live; Sneak and Dash are checked by catch-up. The distant recipient case is
// excluded; see rpg-api#1430 and rpg-project#2076.
func TestAcceptance_MovementStoryByRecipient(t *testing.T) {
	a := auth.WithPlayerID(context.Background(), "player-alice")
	b := auth.WithPlayerID(context.Background(), "player-bob")
	t.Run("walk-and-sneak", func(t *testing.T) {
		h := newAcceptanceHarness(t)
		const run = "movement-story"
		for _, m := range []string{"alice", "bob"} {
			_, err := h.charRepo.Create(context.Background(), characterrepo.CreateInput{Character: &entities.Character{Data: armedFighter(m, "player-"+m)}})
			require.NoError(t, err)
		}
		out := h.launch(t, run, buildOpenRoom(t, 12, 6), seatAt("alice", 1, 1), seatAt("bob", 4, 1))
		require.Empty(t, out.Formed)
		require.NotEmpty(t, sightingIn(t, h, run, "bob", "player-bob", "alice").GetCurrentVia(), "peer sees mover")
		action := func(name string, col int, toggle *bool) {
			t.Run(name, func(t *testing.T) {
				ca := movementCursor(a, t, h, run, "alice")
				cb := movementCursor(b, t, h, run, "bob")
				do := func() {
					if toggle != nil {
						res, err := h.handler.SetSneaking(a, &sessionpb.SetSneakingRequest{Session: run, Member: "alice", Sneaking: proto.Bool(*toggle)})
						require.NoError(t, err)
						require.Equal(t, *toggle, res.GetSneaking())
						return
					}
					res, err := h.handler.Move(a, &sessionpb.MoveRequest{Session: run, Member: "alice", Path: []*sessionpb.Position{pbAt(col, 1)}})
					require.NoError(t, err)
					require.Equal(t, sessionpb.MovementStatus_MOVEMENT_STATUS_COMPLETED, res.GetStatus())
				}
				var live []*storypb.Act
				if name == "voluntary" {
					live = watchActs(a, t, h, run, "alice", do)
				} else {
					do()
				}
				own := movementSuffix(a, t, h, run, "alice", ca)
				peer := movementSuffix(b, t, h, run, "bob", cb)
				if toggle != nil {
					require.Empty(t, own)
					require.Empty(t, peer)
					return
				}
				p := pbAt(col, 1)
				movementWalk(t, own, p.GetX(), p.GetY())
				movementWalk(t, peer, p.GetX(), p.GetY())
				if name == "voluntary" {
					require.Len(t, live, len(own))
					for i := range live {
						require.True(t, proto.Equal(live[i], own[i]))
					}
				}
			})
		}
		on, off := true, false
		action("voluntary", 2, nil)
		action("sneak-on", 0, &on)
		action("sneak-move", 3, nil)
		action("sneak-off", 0, &off)
		action("after-sneak", 2, nil)
	})
	t.Run("dash", func(t *testing.T) {
		h := newAcceptanceHarnessWithDice(t, testDice{})
		const run = "acceptance-run"
		for _, m := range []string{"alice", "bob"} {
			_, err := h.charRepo.Create(context.Background(), characterrepo.CreateInput{Character: &entities.Character{Data: ragingBarbarian(m, "player-"+m)}})
			require.NoError(t, err)
		}
		launched := h.launch(t, run, withMonsters(buildOpenRoom(t, 12, 6), monsterAt("skel-1", refs.Monsters.Skeleton().String(), 3, 0)), seatAt("alice", 2, 0), seatAt("bob", 1, 1))
		require.NotEmpty(t, launched.Formed)
		require.NotEmpty(t, sightingIn(t, h, run, "bob", "player-bob", "alice").GetCurrentVia())
		turn, err := h.handler.Turn(a, &sessionpb.TurnRequest{Session: run, Member: "alice"})
		require.NoError(t, err)
		require.Equal(t, "alice", turn.GetActive())
		dash := activationsFor(a, t, h, "alice")["dnd5e:combat_abilities:dash"]
		require.NotNil(t, dash)
		ca, cb := movementCursor(a, t, h, run, "alice"), movementCursor(b, t, h, run, "bob")
		_, err = h.handler.Activate(a, &sessionpb.ActivateRequest{Session: run, Member: "alice", DeclarationId: dash.GetId()})
		require.NoError(t, err)
		for _, acts := range [][]*storypb.Act{movementSuffix(a, t, h, run, "alice", ca), movementSuffix(b, t, h, run, "bob", cb)} {
			require.Len(t, acts, 1)
			act := acts[0]
			require.NotNil(t, act.GetActivate())
			require.Equal(t, "alice", act.GetActivate().GetBy().GetId())
			require.Equal(t, "dnd5e:combat_abilities:dash", act.GetActivate().GetAbility().GetRef())
			require.Empty(t, viaIDs(act))
			require.Nil(t, act.GetWalk())
		}
		ca, cb = movementCursor(a, t, h, run, "alice"), movementCursor(b, t, h, run, "bob")
		res, err := h.handler.Move(a, &sessionpb.MoveRequest{Session: run, Member: "alice", DeclarationId: currentDeclarationID(a, t, h.handler, run, "alice", sessionpb.Verb_VERB_MOVE), Path: []*sessionpb.Position{pbAt(2, 1)}})
		require.NoError(t, err)
		require.Equal(t, sessionpb.MovementStatus_MOVEMENT_STATUS_COMPLETED, res.GetStatus())
		p := pbAt(2, 1)
		movementWalk(t, movementSuffix(a, t, h, run, "alice", ca), p.GetX(), p.GetY())
		movementWalk(t, movementSuffix(b, t, h, run, "bob", cb), p.GetX(), p.GetY())
	})
}
