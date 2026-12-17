package sessionv1alpha1

import (
	"context"

	"github.com/KirkDiggler/rpg-api/internal/handlers/dnd5e/sdkerr"

	sdk "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/session"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
)

// Loot forwards a downed member's id or a placed item's id to session. Loot
// from a body can transfer holdings and intel; a placed item goes from the
// floor to the looter's sheet. The leave list is passed unchanged; the
// toolkit owns what can be left behind.
//
// The response is ACK-ONLY -- the seam's standard saved and delivery reports
// and NOTHING about what moved. Loot is offered on every downed member
// (design P3), so a body carrying the run's only secret and a body carrying
// nothing have to answer with the same bytes: a found list, a count or a flag
// here would tell a party which corpse was worth looting. Intel from a body
// reaches only the looter as a CONCEALMENT_REVEALED beat; the body's LOOTED
// beat names the looter and body, not what moved.
func (h *Handler) Loot(ctx context.Context, req *sessionpb.LootRequest) (*sessionpb.LootResponse, error) {
	if err := h.callerActingAs(ctx, req.GetMember()); err != nil {
		return nil, err
	}

	out, err := h.manager.Loot(ctx, &sdk.LootInput{
		Session: req.GetSession(),
		Member:  req.GetMember(),
		Target:  req.GetTarget(),
		Range:   int(req.GetRange()),
		Leave:   req.GetLeave(),
	})
	if err != nil {
		return nil, sdkerr.StatusErrorFor(err, req.GetMember())
	}

	return &sessionpb.LootResponse{
		Saved:    saveReportToProto(ctx, req.GetSession(), out.Saved),
		Delivery: deliveryReportToProto(out.Delivery),
	}, nil
}
