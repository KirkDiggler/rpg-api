package sessionv1alpha1

import (
	"context"

	"github.com/KirkDiggler/rpg-api/internal/handlers/dnd5e/sdkerr"
	"github.com/KirkDiggler/rpg-api/internal/handlers/dnd5e/session/tableconv"

	sdk "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/session"

	storypb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha2"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
)

// ListTables reads every game table of the run as the caller's member sees
// it (rpg-project#1458). A read: nothing is saved.
func (h *Handler) ListTables(ctx context.Context, req *sessionpb.ListTablesRequest) (*sessionpb.ListTablesResponse, error) {
	if err := h.callerActingAs(ctx, req.GetMember()); err != nil {
		return nil, err
	}

	out, err := h.manager.Tables(ctx, &sdk.TablesInput{
		Session: req.GetSession(),
		Member:  req.GetMember(),
	})
	if err != nil {
		return nil, sdkerr.StatusErrorFor(err, req.GetMember())
	}

	// One reading of the server's clock stamps every table of this answer.
	asOf := h.clock()
	tables := make([]*storypb.GameTable, 0, len(out.Tables))
	for _, table := range out.Tables {
		stamped := tableconv.StampPerViewer(tableconv.GameTableToProto(table), asOf)
		tables = append(tables, tableconv.WithOffers(tableconv.WithWatchingNext(stamped, table), out.Offers[table.ID]))
	}

	// A table saved before the table changed does not stop the others: the session
	// leaves it out of Tables and says so here, table id and words verbatim.
	var refused []*sessionpb.TableRefused
	for _, r := range out.Refused {
		refused = append(refused, &sessionpb.TableRefused{TableId: r.Table, Words: r.Words})
	}

	return &sessionpb.ListTablesResponse{Tables: tables, Refused: refused}, nil
}
