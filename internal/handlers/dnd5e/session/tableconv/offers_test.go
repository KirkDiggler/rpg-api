package tableconv

import (
	"bytes"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	storypb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha2"

	sdk "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/session"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/tableplay"
)

func intPtr(n int) *int { return &n }

// TestWithOffers_TheViewersOffersAreCarriedFieldByField: a viewer's list is
// spelled onto the table in the order the session gave it, every field of
// every move as the session set it (rpg-project#1632).
func TestWithOffers_TheViewersOffersAreCarriedFieldByField(t *testing.T) {
	notBefore := time.Date(2026, 12, 9, 12, 0, 3, 0, time.UTC)
	offers := &sdk.TableOffers{Moves: []tableplay.OfferedMove{
		{Name: "keep", Sends: "keep", AtLeast: 2},
		{Name: "show", Sends: "show", NotBefore: notBefore},
		{Name: "Loaded die", Sends: "turn", Skill: "sleight_of_hand", UsesLeft: intPtr(0), Pieces: []int{0, 3}, Faces: []int{1, 6}},
		{Name: "Sleeve", Sends: "turn", UsesLeft: intPtr(2), Pieces: []int{2}, Faces: []int{4}},
	}}

	got := WithOffers(GameTableToProto(midTurn()), offers)

	require.NotNil(t, got.GetOffers(), "the offers are there")
	moves := got.GetOffers().GetMoves()
	require.Len(t, moves, 4)

	require.Equal(t, "keep", moves[0].GetMove())
	require.Equal(t, storypb.TableMoveSend_TABLE_MOVE_SEND_KEEP, moves[0].GetSends())
	require.Equal(t, int32(2), moves[0].GetAtLeast())
	require.Nil(t, moves[0].UsesLeft, "no limit stays absent")
	require.Nil(t, moves[0].GetNotBefore(), "a zero instant stays absent")
	require.Empty(t, moves[0].GetPieces())

	require.Equal(t, storypb.TableMoveSend_TABLE_MOVE_SEND_SHOW, moves[1].GetSends())
	require.NotNil(t, moves[1].GetNotBefore())
	require.True(t, notBefore.Equal(moves[1].GetNotBefore().AsTime()), "not_before is the session's instant: %v", moves[1].GetNotBefore().AsTime())

	require.Equal(t, "Loaded die", moves[2].GetMove(), "move stays the table's own name")
	require.Equal(t, storypb.TableMoveSend_TABLE_MOVE_SEND_TURN, moves[2].GetSends())
	require.Equal(t, "sleight_of_hand", moves[2].GetSkill())
	require.NotNil(t, moves[2].UsesLeft, "a limit of none left is PRESENT at zero")
	require.Equal(t, int32(0), moves[2].GetUsesLeft())
	require.Equal(t, []int32{0, 3}, moves[2].GetPieces(), "pieces index from 0, copied as they are")
	require.Equal(t, []int32{1, 6}, moves[2].GetFaces(), "faces count from 1, copied as they are")

	require.Equal(t, int32(2), moves[3].GetUsesLeft())
	require.Equal(t, []int32{2}, moves[3].GetPieces())
	require.Equal(t, []int32{4}, moves[3].GetFaces())
}

// TestWithOffers_EverySendsWordIsItsOwnArm: all eleven words the session sends map
// to the one enum value that names the request arm, and no two share one.
func TestWithOffers_EverySendsWordIsItsOwnArm(t *testing.T) {
	want := map[sdk.TableMoveKind]storypb.TableMoveSend{
		sdk.TableMoveSit:    storypb.TableMoveSend_TABLE_MOVE_SEND_SIT,
		sdk.TableMoveLeave:  storypb.TableMoveSend_TABLE_MOVE_SEND_LEAVE,
		sdk.TableMoveSitOut: storypb.TableMoveSend_TABLE_MOVE_SEND_SIT_OUT,
		sdk.TableMoveSitIn:  storypb.TableMoveSend_TABLE_MOVE_SEND_SIT_IN,
		sdk.TableMoveDeal:   storypb.TableMoveSend_TABLE_MOVE_SEND_DEAL,
		sdk.TableMoveRoll:   storypb.TableMoveSend_TABLE_MOVE_SEND_ROLL,
		sdk.TableMoveKeep:   storypb.TableMoveSend_TABLE_MOVE_SEND_KEEP,
		sdk.TableMoveShow:   storypb.TableMoveSend_TABLE_MOVE_SEND_SHOW,
		sdk.TableMoveWatch:  storypb.TableMoveSend_TABLE_MOVE_SEND_WATCH,
		sdk.TableMoveTurn:   storypb.TableMoveSend_TABLE_MOVE_SEND_TURN,
		sdk.TableMovePlayOn: storypb.TableMoveSend_TABLE_MOVE_SEND_PLAY_ON,
	}
	require.Len(t, want, 11, "the session has eleven words")
	seen := map[storypb.TableMoveSend]sdk.TableMoveKind{}
	for word, arm := range want {
		require.NotEqual(t, storypb.TableMoveSend_TABLE_MOVE_SEND_UNSPECIFIED, arm)
		require.NotContains(t, seen, arm, "%s and %s share an arm", word, seen[arm])
		seen[arm] = word

		got := WithOffers(GameTableToProto(midTurn()), &sdk.TableOffers{Moves: []tableplay.OfferedMove{{Name: "x", Sends: string(word)}}})
		require.NotNil(t, got.GetOffers(), "sends %q", word)
		require.Len(t, got.GetOffers().GetMoves(), 1, "sends %q", word)
		require.Equal(t, arm, got.GetOffers().GetMoves()[0].GetSends(), "sends %q", word)
	}
}

// TestWithOffers_AnUnknownWordIsUnspecifiedAndLogged: a word nobody taught this
// seam is never guessed at; it is UNSPECIFIED, and the log says which.
func TestWithOffers_AnUnknownWordIsUnspecifiedAndLogged(t *testing.T) {
	var logs bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })

	got := WithOffers(GameTableToProto(midTurn()), &sdk.TableOffers{Moves: []tableplay.OfferedMove{{Name: "Wink", Sends: "wink"}}})

	require.NotNil(t, got.GetOffers())
	require.Len(t, got.GetOffers().GetMoves(), 1)
	require.Equal(t, storypb.TableMoveSend_TABLE_MOVE_SEND_UNSPECIFIED, got.GetOffers().GetMoves()[0].GetSends())
	require.Equal(t, "Wink", got.GetOffers().GetMoves()[0].GetMove())
	require.Contains(t, logs.String(), "wink", "the log names the word")
}

// TestWithOffers_NoMoveIsPresentAndEmpty: a viewer who may make no move gets
// offers PRESENT with zero moves, which is not the same as absent.
func TestWithOffers_NoMoveIsPresentAndEmpty(t *testing.T) {
	// Positive first: a viewer with moves has a non-empty list on the same path.
	with := WithOffers(GameTableToProto(midTurn()), &sdk.TableOffers{Moves: []tableplay.OfferedMove{{Name: "leave", Sends: "leave"}}})
	require.Len(t, with.GetOffers().GetMoves(), 1)

	for name, offers := range map[string]*sdk.TableOffers{
		"nil moves":   {},
		"empty moves": {Moves: []tableplay.OfferedMove{}},
	} {
		got := WithOffers(GameTableToProto(midTurn()), offers)
		require.NotNil(t, got.GetOffers(), "%s: present, not absent", name)
		require.Empty(t, got.GetOffers().GetMoves(), "%s: no moves", name)
		// Present on the wire too: a present empty message survives a round trip.
		raw, err := proto.Marshal(got)
		require.NoError(t, err)
		back := &storypb.GameTable{}
		require.NoError(t, proto.Unmarshal(raw, back))
		require.NotNil(t, back.GetOffers(), "%s: present after the wire", name)
	}
}

// TestWithOffers_NotBuiltStaysAbsent: a nil answer from the session is "this
// server does not say" and is never turned into "no move".
func TestWithOffers_NotBuiltStaysAbsent(t *testing.T) {
	got := WithOffers(GameTableToProto(midTurn()), nil)
	require.Nil(t, got.GetOffers())
}

// TestWithOffers_ChangesOffersAndNothingElse: the rest of the table is the
// converter's own, byte for byte.
func TestWithOffers_ChangesOffersAndNothingElse(t *testing.T) {
	got := WithOffers(GameTableToProto(midTurn()), &sdk.TableOffers{Moves: []tableplay.OfferedMove{{Name: "leave", Sends: "leave"}}})
	require.NotNil(t, got.GetOffers())
	got.Offers = nil
	require.True(t, proto.Equal(GameTableToProto(midTurn()), got))
}

// TestGameTableToProto_TakesNoOffersEvenWhenTheViewHoldsThem: a view that
// carries its own Offered list (the per-viewer one) is spelled WITHOUT offers by
// the shared converter, so a step cannot carry them by accident.
func TestGameTableToProto_TakesNoOffersEvenWhenTheViewHoldsThem(t *testing.T) {
	view := midTurn()
	view.Offered = []tableplay.OfferedMove{{Name: "keep", Sends: "keep", AtLeast: 1}}
	require.Nil(t, GameTableToProto(view).GetOffers())
}

// TestGameTableToProto_PlayOnOfferCarriesItsWait: the nudge is offered as its own
// arm (PLAY_ON) with the instant it may be sent, as the session set it. The
// name of the test keeps the issue's wording; the offers ride WithOffers.
func TestGameTableToProto_PlayOnOfferCarriesItsWait(t *testing.T) {
	notBefore := time.Date(2026, 12, 9, 12, 0, 3, 0, time.UTC)
	got := WithOffers(GameTableToProto(midTurn()), &sdk.TableOffers{Moves: []tableplay.OfferedMove{
		{Name: "play_on", Sends: string(sdk.TableMovePlayOn), NotBefore: notBefore},
	}})

	moves := got.GetOffers().GetMoves()
	require.Len(t, moves, 1)
	require.Equal(t, "play_on", moves[0].GetMove())
	require.Equal(t, storypb.TableMoveSend_TABLE_MOVE_SEND_PLAY_ON, moves[0].GetSends())
	require.NotNil(t, moves[0].GetNotBefore(), "the wait is carried")
	require.True(t, notBefore.Equal(moves[0].GetNotBefore().AsTime()), "not_before is the session's instant: %v", moves[0].GetNotBefore().AsTime())

	// A game with no beat leaves the wait absent, not the zero instant.
	none := WithOffers(GameTableToProto(midTurn()), &sdk.TableOffers{Moves: []tableplay.OfferedMove{{Name: "play_on", Sends: "play_on"}}})
	require.Equal(t, storypb.TableMoveSend_TABLE_MOVE_SEND_PLAY_ON, none.GetOffers().GetMoves()[0].GetSends())
	require.Nil(t, none.GetOffers().GetMoves()[0].GetNotBefore())
}
