package sessionv1alpha1

import (
	"context"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
	"github.com/KirkDiggler/rpg-api/internal/handlers/dnd5e/sdkerr"
	sdk "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/session"
)

// GetLoot returns the SDK's private preview to the caller bound to the looter.
// The SDK read does not save anything or deliver an event.
func (h *Handler) GetLoot(ctx context.Context, req *sessionpb.GetLootRequest) (*sessionpb.GetLootResponse, error) {
	if err := h.callerActingAs(ctx, req.GetMember()); err != nil {
		return nil, err
	}

	out, err := h.manager.LootPreview(ctx, &sdk.LootPreviewInput{
		Session: req.GetSession(),
		Member:  req.GetMember(),
		Target:  req.GetTarget(),
		Range:   int(req.GetRange()),
	})
	if err != nil {
		return nil, sdkerr.StatusErrorFor(err, req.GetMember())
	}

	resp := &sessionpb.GetLootResponse{
		Items: make([]*sessionpb.LootItem, 0, len(out.Items)),
		Held:  make([]*sessionpb.LootHeld, 0, len(out.Held)),
	}
	for _, item := range out.Items {
		resp.Items = append(resp.Items, &sessionpb.LootItem{
			Id: item.ID, Name: item.Name, Count: int32(item.Count), Owned: item.Owned,
		})
	}
	for _, held := range out.Held {
		resp.Held = append(resp.Held, &sessionpb.LootHeld{Id: held.ID, Name: held.Words})
	}
	return resp, nil
}
