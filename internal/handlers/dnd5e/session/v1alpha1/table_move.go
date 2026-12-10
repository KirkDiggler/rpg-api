package sessionv1alpha1

import (
	"context"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/KirkDiggler/rpg-api/internal/handlers/dnd5e/sdkerr"
	"github.com/KirkDiggler/rpg-api/internal/handlers/dnd5e/session/tableconv"

	sdk "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/session"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
)

// errTableMoveNamesNoMove is the request-shape refusal for a TableMove that
// names no move.
const errTableMoveNamesNoMove = "tablemove: name exactly one move"

// TableMove is one move at a game table (rpg-project#1458): sit, leave, sit
// out or in, deal, roll, show, watch, turn, keep. The api decides nothing: it binds the member
// to the caller, names the move, and spells the table the session returns.
func (h *Handler) TableMove(ctx context.Context, req *sessionpb.TableMoveRequest) (*sessionpb.TableMoveResponse, error) {
	if err := h.callerActingAs(ctx, req.GetMember()); err != nil {
		return nil, err
	}

	in, err := tableMoveInputFromProto(req)
	if err != nil {
		return nil, err
	}
	// The time of EVERY table move is the server's own clock, and nothing in
	// the request is read for it: a roll is stamped with it and a show is
	// judged against that stamp, so a client's time would be a cheat.
	//
	// STANDING CONSTRAINT (rpg-project#851): this is one server instance
	// reading its own wall clock. That is a shortcut which must be done
	// properly before release (a clock every instance agrees on, kept
	// server-authoritative); the client is never trusted.
	at := h.clock()
	in.At = at

	out, err := h.manager.TableMove(ctx, in)
	if err != nil {
		return nil, sdkerr.StatusErrorFor(err, req.GetMember())
	}

	return &sessionpb.TableMoveResponse{
		// as_of is the very instant that stamped the move; the offers are the
		// mover's own, as the session built them.
		Table:    tableconv.WithOffers(tableconv.WithWatchingNext(tableconv.StampPerViewer(tableconv.GameTableToProto(out.Table), at), out.Table), out.Offers),
		Saved:    saveReportToProto(ctx, req.GetSession(), out.Saved),
		Delivery: deliveryReportToProto(out.Delivery),
	}, nil
}

// tableMoveInputFromProto names the request's move as the session's kind. A
// request that names no move is refused here; every other refusal (an empty
// table id, an empty keep) is the session's.
func tableMoveInputFromProto(req *sessionpb.TableMoveRequest) (*sdk.TableMoveInput, error) {
	in := &sdk.TableMoveInput{
		Session: req.GetSession(),
		Member:  req.GetMember(),
		Table:   req.GetTableId(),
	}

	switch move := req.GetMove().(type) {
	case *sessionpb.TableMoveRequest_Sit:
		in.Kind = sdk.TableMoveSit
	case *sessionpb.TableMoveRequest_Leave:
		in.Kind = sdk.TableMoveLeave
	case *sessionpb.TableMoveRequest_SitOut:
		in.Kind = sdk.TableMoveSitIn
		if move.SitOut.GetOut() {
			in.Kind = sdk.TableMoveSitOut
		}
	case *sessionpb.TableMoveRequest_Deal:
		in.Kind = sdk.TableMoveDeal
	case *sessionpb.TableMoveRequest_Roll:
		in.Kind = sdk.TableMoveRoll
	case *sessionpb.TableMoveRequest_Show:
		in.Kind = sdk.TableMoveShow
	case *sessionpb.TableMoveRequest_PlayOn:
		// The nudge carries no pick, index or face: only who, which table and
		// the server's time. Any seated player may send it; the session says
		// whether anything is due.
		in.Kind = sdk.TableMovePlayOn
	case *sessionpb.TableMoveRequest_Watch:
		in.Kind = sdk.TableMoveWatch
	case *sessionpb.TableMoveRequest_Turn:
		// Index and face go as sent: the session checks the die and the face.
		in.Kind = sdk.TableMoveTurn
		in.Index = int(move.Turn.GetIndex())
		in.Face = int(move.Turn.GetFace())
		// The face-turning move the turn is made by, by the name its offer gave; the
		// session judges it (empty is today's turn).
		in.Move = move.Turn.GetMove()
	case *sessionpb.TableMoveRequest_Play:
		// A game's move is made by its NAME (rpg-project#1661). The name goes as
		// sent: the session refuses one the caller is not offered, in its own
		// sentence, and the handler judges nothing. A play naming nothing is a
		// request that names no move.
		if move.Play.GetMove() == "" {
			return nil, status.Error(codes.InvalidArgument, errTableMoveNamesNoMove)
		}
		in.Kind = sdk.TableMovePlay
		in.Move = move.Play.GetMove()
	case *sessionpb.TableMoveRequest_Keep:
		in.Kind = sdk.TableMoveKeep
		picks := move.Keep.GetPicks()
		in.Picks = make([]int, len(picks))
		for i, pick := range picks {
			in.Picks[i] = int(pick)
		}
	default:
		return nil, status.Error(codes.InvalidArgument, errTableMoveNamesNoMove)
	}

	return in, nil
}
