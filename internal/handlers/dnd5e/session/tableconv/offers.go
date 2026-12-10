package tableconv

import (
	"log/slog"

	"google.golang.org/protobuf/types/known/timestamppb"

	storypb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha2"

	sdk "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/session"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/tableplay"
)

// sendsArm is the session's word for what a move is sent as, and the request
// arm the wire enum names for it. One row per word the session has; a word
// that is not here is UNSPECIFIED and logged, never guessed.
var sendsArm = map[string]storypb.TableMoveSend{
	string(sdk.TableMoveSit):    storypb.TableMoveSend_TABLE_MOVE_SEND_SIT,
	string(sdk.TableMoveLeave):  storypb.TableMoveSend_TABLE_MOVE_SEND_LEAVE,
	string(sdk.TableMoveSitOut): storypb.TableMoveSend_TABLE_MOVE_SEND_SIT_OUT,
	string(sdk.TableMoveSitIn):  storypb.TableMoveSend_TABLE_MOVE_SEND_SIT_IN,
	string(sdk.TableMoveDeal):   storypb.TableMoveSend_TABLE_MOVE_SEND_DEAL,
	string(sdk.TableMoveRoll):   storypb.TableMoveSend_TABLE_MOVE_SEND_ROLL,
	string(sdk.TableMoveKeep):   storypb.TableMoveSend_TABLE_MOVE_SEND_KEEP,
	string(sdk.TableMoveShow):   storypb.TableMoveSend_TABLE_MOVE_SEND_SHOW,
	string(sdk.TableMoveWatch):  storypb.TableMoveSend_TABLE_MOVE_SEND_WATCH,
	string(sdk.TableMovePlayOn): storypb.TableMoveSend_TABLE_MOVE_SEND_PLAY_ON,
	string(sdk.TableMovePlay):   storypb.TableMoveSend_TABLE_MOVE_SEND_PLAY,
	string(sdk.TableMoveTurn):   storypb.TableMoveSend_TABLE_MOVE_SEND_TURN,
}

// WithOffers adds ONE viewer's offers to a table answered to that viewer alone
// and returns the table: GameTable.offers. It is the only place offers are
// set. GameTableToProto takes no offers and never sets them, so a step's table
// (one view shared by everyone the step is told to) cannot carry them by
// accident. As StampPerViewer does for as_of, call it for exactly the two
// per-viewer answers: TableMoveResponse.table and ListTablesResponse.tables.
//
// The session says which of three things is true, and the wire keeps all three:
//   - offers is nil: "this server does not say". offers stays absent.
//   - offers has no moves: this viewer may make no move now. offers is PRESENT
//     and empty. It is never written as nil.
//   - offers has moves: the whole list, in the order the session gave it.
func WithOffers(table *storypb.GameTable, offers *sdk.TableOffers) *storypb.GameTable {
	if offers == nil {
		return table
	}
	out := &storypb.TableOffers{}
	for _, move := range offers.Moves {
		out.Moves = append(out.Moves, moveOfferToProto(move))
	}
	table.Offers = out

	return table
}

// moveOfferToProto spells one offered move, field for field, as the session
// built it. Pieces count from 0 and faces from 1, as the toolkit says them: both are copied, never shifted.
func moveOfferToProto(move tableplay.OfferedMove) *storypb.TableMoveOffer {
	out := &storypb.TableMoveOffer{
		Move:    move.Name,
		Sends:   sendsToProto(move.Sends),
		AtLeast: i32(move.AtLeast),
		Skill:   move.Skill,
		Pieces:  i32s(move.Pieces),
		Faces:   i32s(move.Faces),
	}
	if move.UsesLeft != nil {
		left := i32(*move.UsesLeft)
		out.UsesLeft = &left
	}
	if !move.NotBefore.IsZero() {
		out.NotBefore = timestamppb.New(move.NotBefore)
	}

	return out
}

// sendsToProto names the request arm for the session's word. A word it does not
// know is UNSPECIFIED and logged: a producer defect, never a guess.
func sendsToProto(word string) storypb.TableMoveSend {
	arm, ok := sendsArm[word]
	if !ok {
		slog.Warn("table offer sends a word the wire has no arm for", "sends", word)

		return storypb.TableMoveSend_TABLE_MOVE_SEND_UNSPECIFIED
	}

	return arm
}
