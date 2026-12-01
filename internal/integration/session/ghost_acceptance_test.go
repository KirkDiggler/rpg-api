package session_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
	"github.com/KirkDiggler/rpg-api/internal/auth"
)

// sightingIn is viewer's sighting of subject, nil when the viewer holds none.
func sightingIn(t *testing.T, h *acceptanceHarness, run, viewer, player, subject string) *sessionpb.Sighting {
	t.Helper()
	view, err := h.handler.GetView(auth.WithPlayerID(context.Background(), player), &sessionpb.GetViewRequest{Session: run, Member: viewer})
	require.NoError(t, err)
	for _, s := range view.GetSightings() {
		if s.GetSubject() == subject {
			return s
		}
	}
	return nil
}

// requireNoGhost requires viewer to hold no position for subject: either no
// sighting, or one that is known-of and placed nowhere (rpg-project#961).
func requireNoGhost(t *testing.T, h *acceptanceHarness, run, viewer, player, subject, why string) {
	t.Helper()
	s := sightingIn(t, h, run, viewer, player, subject)
	if s == nil {
		return
	}
	require.Empty(t, s.GetCurrentVia(), "%s: %s does not see %s live", why, viewer, subject)
	require.Nil(t, s.GetSeen().GetPosition(), "%s: %s holds no ghost of %s", why, viewer, subject)
}
