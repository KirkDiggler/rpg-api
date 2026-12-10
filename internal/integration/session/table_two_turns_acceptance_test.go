package session_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
	storypb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha2"
)

// rpg-project#1683: a game with TWO face-turning moves, written in keys. A turn names
// the move it is made by; each move spends its own uses; an unnamed turn is refused.
// The second move (`swap`) and its score are placeholders of ours.

// twoTurnMoves is the cheat site with the palm limited to 2 and a second face-turning
// move `swap`, limited to 1.
func twoTurnMoves(site string) string {
	site = limitOf(2)(site)
	edits := [][2]string{
		{"      palm-uses: { perPlayer: true, perHand: true, start: 2 }\n", "      palm-uses: { perPlayer: true, perHand: true, start: 2 }\n      swap-uses: { perPlayer: true, perHand: true, start: 1 }\n"},
		{"moves: [roll, show, keep, watch, palm]", "moves: [roll, show, keep, watch, palm, swap]"},
		{"        pays: { palm-uses: 1 }\n", "        pays: { palm-uses: 1 }\n      swap:\n        when:\n          - { place: cup, empty: false }\n          - { score: swap-uses, reaches: 1 }\n        does: { turn: cup, pick: any }\n        asks: { skill: sleight-of-hand }\n        pays: { swap-uses: 1 }\n"},
	}
	for _, e := range edits {
		if !strings.Contains(site, e[0]) {
			panic("the cheat site no longer says " + e[0])
		}
		site = strings.Replace(site, e[0], e[1], 1)
	}

	return site
}

func turnBy(move string, index, face int32) *sessionpb.TableMoveRequest {
	return &sessionpb.TableMoveRequest{Move: &sessionpb.TableMoveRequest_Turn{Turn: &sessionpb.TableTurn{Index: index, Face: face, Move: move}}}
}

func turnOffers(table *storypb.GameTable) map[string]*storypb.TableMoveOffer {
	out := map[string]*storypb.TableMoveOffer{}
	for _, o := range table.GetOffers().GetMoves() {
		if o.GetSends() == storypb.TableMoveSend_TABLE_MOVE_SEND_TURN {
			out[o.GetMove()] = o
		}
	}

	return out
}

func TestTwoTurns_ATurnNamesItsMoveAndEachMoveSpendsItsOwnUses(t *testing.T) {
	s := newCheatScene(t, "two-turns-run", twoTurnMoves)
	rolled := s.move("alice", rollReq())

	// positive first: each move is offered under its own name, with its own count and faces.
	offers := turnOffers(rolled)
	require.Len(t, offers, 2, "two face-turning moves are offered")
	palm, swap := offers["palm"], offers["swap"]
	require.NotNil(t, palm)
	require.NotNil(t, swap)
	require.Equal(t, int32(2), palm.GetUsesLeft())
	require.Equal(t, int32(1), swap.GetUsesLeft())
	require.NotEmpty(t, palm.GetPieces())
	require.NotEmpty(t, palm.GetFaces())
	require.Equal(t, palm.GetFaces(), swap.GetFaces(), "both turn any face")

	// an unnamed turn is refused with the session's sentence: it cannot tell the moves apart.
	refusedAs(t, "an unnamed turn", s.moveErr("alice", turnBy("", 0, 1)), codes.InvalidArgument,
		"That is not a move you can make at this table right now.")

	// a turn naming each spends that move's uses.
	after := s.move("alice", turnBy("palm", 0, 1))
	offers = turnOffers(after)
	require.Equal(t, int32(1), offers["palm"].GetUsesLeft(), "the palm spent one")
	require.Equal(t, int32(1), offers["swap"].GetUsesLeft(), "the swap spent none")
	after = s.move("alice", turnBy("swap", 1, 1))
	offers = turnOffers(after)
	require.Equal(t, int32(1), offers["palm"].GetUsesLeft())
	require.Equal(t, int32(0), offers["swap"].GetUsesLeft(), "the swap spent its one")
}
