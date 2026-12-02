package session_test

import (
	"bytes"
	"context"
	"os"
	"regexp"
	"testing"

	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
	"github.com/KirkDiggler/rpg-api/internal/auth"
	"github.com/KirkDiggler/rpg-api/internal/entities"
	characterrepo "github.com/KirkDiggler/rpg-api/internal/repositories/character"
	"github.com/KirkDiggler/rpg-api/internal/sessionworld"
)

// THE GATE REACTS TO WHAT ITS LINES TOLD IT (rpg-project#1408): every checked
// claim said to a gate speaker gives the shared note `gate-claim`, `held` or
// `failed`, and the gate's routine waits on that topic. Nothing here loads the
// castle; each test stands on the gate of three. The engine's own scenes are
// the toolkit's, at encounter v0.291.0.

// gateOfThreeRunOn compiles site, launches it for the members given, and walks
// each to the yard (alice beside both guards, bob one cell before her).
func gateOfThreeRunOn(t *testing.T, run string, site []byte, members ...string) *acceptanceHarness {
	t.Helper()
	ctx := auth.WithPlayerID(context.Background(), staleAlicePlayer)
	h := newAcceptanceHarness(t)
	players := map[string]string{"alice": staleAlicePlayer, "bob": staleBobPlayer}
	for _, id := range members {
		_, err := h.charRepo.Create(ctx, characterrepo.CreateInput{
			Character: &entities.Character{Data: armedFighter(id, players[id])},
		})
		require.NoError(t, err)
	}
	dungeon, err := sessionworld.Compile(site)
	require.NoError(t, err)
	out := h.launchAtStart(t, run, dungeon.Spec, members...)
	require.Empty(t, out.Formed, "precondition: nobody fights")
	road := frontGateRoadToYard()
	for i, id := range members {
		path := road
		if i > 0 {
			path = road[:len(road)-1]
		}
		walkMember(t, h, run, id, players[id], path)
	}

	return h
}

func gateOfThreeSite(t *testing.T) []byte {
	t.Helper()
	raw, err := os.ReadFile(gateOfThreeSiteFile) //nolint:gosec // repository fixture
	require.NoError(t, err)

	return raw
}

// requireStepAllowed fails unless alice's one step east completes.
func requireStepAllowed(ctx context.Context, t *testing.T, h *acceptanceHarness, run string, why string) {
	t.Helper()
	here := whereIs(t, h, run, "alice")
	moved, err := h.handler.Move(ctx, &sessionpb.MoveRequest{
		Session: run, Member: "alice", Path: []*sessionpb.Position{{X: here.X + 1, Y: here.Y}},
	})
	require.NoError(t, err, why)
	require.Equal(t, sessionpb.MovementStatus_MOVEMENT_STATUS_COMPLETED, moved.GetStatus(), "%s: %s", why, moved.GetStopReason())
}

// TestAcceptance_AClaimThatTellsTheGateNothingMovesNoGate: the troupe claim,
// with its failure's gate-claim note taken out of the site, still tells the
// guards `tried-troupe` and is still failed, but tells them nothing the gate
// listens for. The guest claim to the captain then fails: it is the gate's FIRST
// claim, so it warns and does not seize.
func TestAcceptance_AClaimThatTellsTheGateNothingMovesNoGate(t *testing.T) {
	const run = "gate-tellings-silent-run"
	site := gateOfThreeSite(t)
	silent := regexp.MustCompile(`(?m)^(\s*- \{ topic: tried-troupe[^\n]*\n)\s*- \{ topic: gate-claim[^\n]*\n`).
		ReplaceAll(site, []byte("$1"))
	require.False(t, bytes.Equal(site, silent), "the troupe failure tells the gate gate-claim in the site")
	h := gateOfThreeRunOn(t, run, silent, "alice")
	ctx := auth.WithPlayerID(context.Background(), staleAlicePlayer)

	_, err := sayTo(t, h, run, "alice", staleAlicePlayer, staleGuard, frontGateTroupe)
	require.NoError(t, err, "alice says troupe to gate-1 (DC 30: it fails, and tells the gate nothing)")
	_, err = sayTo(t, h, run, "alice", staleAlicePlayer, gateOfThreeCaptain, gateOfThreeGuest)
	require.NoError(t, err, "alice says guest to the captain (DC 30: it fails, the gate's first claim)")
	requireStepAllowed(ctx, t, h, run, "a first claim to the gate warns, it does not seize")
}

// TestAcceptance_OneFailedClaimInSightOfTwoWarnsAndTheSecondSeizes: alice and
// bob both stand in sight. Alice's troupe claim fails and is about both of
// them, yet the guard warns once (one telling wakes its hearer once, encounter
// v0.290.0): her step is not refused. Her second false claim, to the captain,
// seizes.
func TestAcceptance_OneFailedClaimInSightOfTwoWarnsAndTheSecondSeizes(t *testing.T) {
	const run = "gate-tellings-two-in-sight-run"
	h := gateOfThreeRunOn(t, run, gateOfThreeSite(t), "alice", "bob")
	ctx := auth.WithPlayerID(context.Background(), staleAlicePlayer)

	_, err := sayTo(t, h, run, "alice", staleAlicePlayer, staleGuard, frontGateTroupe)
	require.NoError(t, err, "alice says troupe to gate-1 (DC 30: it fails)")
	requireStepAllowed(ctx, t, h, run, "one failed claim about two members warns, it does not seize")

	_, err = sayTo(t, h, run, "alice", staleAlicePlayer, gateOfThreeCaptain, gateOfThreeGuest)
	require.NoError(t, err, "alice says guest to the captain (DC 30: it fails, her second)")
	here := whereIs(t, h, run, "alice")
	requireMoveRefused(ctx, t, h, run, &sessionpb.Position{X: here.X + 1, Y: here.Y}, heldMarchedSentence)
}

// TestTheGateOfThreeTellsGateClaimLast: every row of the site that gives
// gate-claim gives it, when it gives a list, as the list's LAST note, so the
// note beside it has landed when the gate wakes and reads it. The ten rows are
// the five claims (troupe, sparring, straggler, with-them, guest), each way.
func TestTheGateOfThreeTellsGateClaimLast(t *testing.T) {
	var doc yaml.Node
	require.NoError(t, yaml.Unmarshal(gateOfThreeSite(t), &doc))

	var rows, lists int
	var walk func(n *yaml.Node)
	walk = func(n *yaml.Node) {
		if n.Kind == yaml.MappingNode {
			for i := 0; i+1 < len(n.Content); i += 2 {
				k, v := n.Content[i], n.Content[i+1]
				if k.Value == "give" {
					switch v.Kind {
					case yaml.SequenceNode:
						for j, note := range v.Content {
							if topicOf(note) == "gate-claim" {
								rows++
								lists++
								require.Equal(t, len(v.Content)-1, j, "line %d: gate-claim is the last note of its list", note.Line)
							}
						}
					case yaml.MappingNode:
						if topicOf(v) == "gate-claim" {
							rows++
						}
					}
				}
			}
		}
		for _, c := range n.Content {
			walk(c)
		}
	}
	walk(&doc)
	require.Equal(t, 10, rows, "ten rows tell the gate gate-claim")
	require.Equal(t, 7, lists, "seven of them sit beside a note the row already gave")
}

func topicOf(n *yaml.Node) string {
	if n.Kind != yaml.MappingNode {
		return ""
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		if n.Content[i].Value == "topic" {
			return n.Content[i+1].Value
		}
	}

	return ""
}
