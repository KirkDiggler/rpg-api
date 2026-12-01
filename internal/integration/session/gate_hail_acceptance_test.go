package session_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
	"github.com/KirkDiggler/rpg-api/internal/auth"
	"github.com/KirkDiggler/rpg-api/internal/dungeons/dungeonstest"
)

// madKingRaw is the shipped castle's bytes.
func madKingRaw(t *testing.T) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dungeonstest.ContentDir(t), madKingKey+".yaml")) //nolint:gosec // the shipped content directory
	require.NoError(t, err)

	return raw
}

// speakRowOf is the Speak declaration on member's menu.
func speakRowOf(t *testing.T, h *acceptanceHarness, run, member, player string) *sessionpb.Declaration {
	t.Helper()
	ctx := auth.WithPlayerID(context.Background(), player)
	aff, err := h.handler.Afford(ctx, &sessionpb.AffordRequest{Session: run, Member: member})
	require.NoError(t, err)
	for _, d := range aff.GetDeclarations() {
		if d.GetVerb() == sessionpb.Verb_VERB_SPEAK {
			return d
		}
	}
	require.FailNowf(t, "no Speak row", "%s", member)

	return nil
}
