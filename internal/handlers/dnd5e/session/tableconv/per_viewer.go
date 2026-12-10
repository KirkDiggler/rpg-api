package tableconv

import (
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/tableplay"

	storypb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha2"
)

// StampPerViewer says when the server built a table that is answered to ONE
// viewer: it sets GameTable.as_of to the server's instant and returns the
// table. It is the only place as_of is set. GameTableToProto takes no time and
// never sets it, so a step's table (one view shared by everyone the step is
// told to) cannot carry it by accident.
//
// Call it for exactly the two per-viewer answers: TableMoveResponse.table and
// ListTablesResponse.tables. It sets nothing else: GameTable.offers stays
// absent ("this server does not say"), never an empty TableOffers.
func StampPerViewer(table *storypb.GameTable, now time.Time) *storypb.GameTable {
	table.AsOf = timestamppb.New(now)
	return table
}

// WithWatchingNext adds the viewer's OWN watch-next mark (rpg-project#1668) to a
// table answered to that viewer alone: GameTable.watching_next, as the session's
// view for that viewer says it. Like WithOffers it is the only place the mark is
// set; GameTableToProto never sets it, so a step's table (one view shared by
// everyone the step is told to) cannot carry whose seat is marked.
func WithWatchingNext(table *storypb.GameTable, view tableplay.View) *storypb.GameTable {
	table.WatchingNext = view.WatchingNext

	return table
}
