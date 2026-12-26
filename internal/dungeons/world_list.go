package dungeons

import (
	"context"
	"errors"
	"fmt"

	tkdungeonspec "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/encounter/dungeonspec"

	"github.com/KirkDiggler/rpg-api/internal/repositories/worldstatuses"
)

// THE ONE WRITE OF A SITE'S STATUSES INTO A WORLD'S LIST (rpg-project#1932).
//
// A site lists statuses; the world owns them. Where a site is saved or
// launched in a world, each status it lists that the world's list LACKS is
// added in the site's words; one already on the list is left as it is. This
// server never overwrites an entry and never settles a clash: a site writing
// a status otherwise than the list does is refused by the toolkit's own check
// (status.CheckAuthored, through sdk.CheckContent on a save and sdk.Manager.Launch
// at a launch). Whether a site should carry a status's words at all is still
// open; this is the one place that would change.

// AddSiteStatusesInput names the world and the site whose listed statuses
// are added to it.
type AddSiteStatusesInput struct {
	// List is the world-keyed status list written. Required.
	List worldstatuses.Repository
	// WorldID is the world the site is saved or launched in. Required.
	WorldID string
	// Site is the compiled site; its Statuses are what it lists. Required.
	Site *tkdungeonspec.Compiled
}

// AddSiteStatusesOutput reports what was added.
type AddSiteStatusesOutput struct {
	// Added are the ids the world's list lacked and now has, sorted.
	Added []string
}

// AddSiteStatuses adds to the world's list each status the site lists that
// the list lacks. A site listing none writes nothing.
func AddSiteStatuses(ctx context.Context, in *AddSiteStatusesInput) (*AddSiteStatusesOutput, error) {
	if in == nil || in.List == nil || in.Site == nil {
		return nil, errors.New("dungeons: add site statuses needs a list and a site")
	}
	if in.WorldID == "" {
		return nil, ErrNoCaller
	}
	if len(in.Site.Statuses) == 0 {
		return &AddSiteStatusesOutput{}, nil
	}
	added, err := in.List.AddMissing(ctx, &worldstatuses.AddMissingInput{
		WorldID: in.WorldID, Statuses: in.Site.Statuses,
	})
	if err != nil {
		return nil, fmt.Errorf("list site %q's statuses in world %q: %w", in.Site.Key, in.WorldID, err)
	}
	return &AddSiteStatusesOutput{Added: added.Added}, nil
}
