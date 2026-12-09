package sessionv1alpha1

import (
	"context"

	"github.com/KirkDiggler/rpg-api/internal/handlers/dnd5e/sdkerr"

	sdk "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/session"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
)

// Exit removes a member from a session's encounter.
func (h *Handler) Exit(ctx context.Context, req *sessionpb.ExitRequest) (*sessionpb.ExitResponse, error) {
	if err := h.callerActingAs(ctx, req.GetMember()); err != nil {
		return nil, err
	}

	out, err := h.manager.Exit(ctx, &sdk.ExitInput{
		Session: req.GetSession(),
		Member:  req.GetMember(),
		// The time is the server's own clock, as for every table move; the
		// session refuses an Exit with no time, and a client's time is never read.
		At: h.clock(),
	})
	if err != nil {
		return nil, sdkerr.StatusErrorFor(err, req.GetMember())
	}

	carry := make([]*sessionpb.Sighting, len(out.Carry))
	for i, s := range out.Carry {
		carry[i] = sightingToProto(s)
	}

	return &sessionpb.ExitResponse{
		Outcome:  memberOutcomeToProto(out.Outcome),
		Carry:    carry,
		Closed:   outcomeToProto(out.Closed),
		Saved:    saveReportToProto(ctx, req.GetSession(), out.Saved),
		Delivery: deliveryReportToProto(out.Delivery),
	}, nil
}
