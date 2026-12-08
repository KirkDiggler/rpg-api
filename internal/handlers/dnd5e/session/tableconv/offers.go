package tableconv

import (
	storypb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha2"
	sdk "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/session"
)

// WithOffers is the seam that carries one viewer's offers onto a per-viewer
// table. (Stub: names the seam so its tests compile; the next commits give it
// a body.)
func WithOffers(table *storypb.GameTable, offers *sdk.TableOffers) *storypb.GameTable {
	return table
}
