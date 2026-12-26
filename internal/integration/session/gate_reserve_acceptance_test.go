package session_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
	characterrepo "github.com/KirkDiggler/rpg-api/internal/repositories/character"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/refs"
	tkstatus "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/status"
)

// The front gate's lines this test speaks (the-mad-king.yaml): `guest` is a
// checked claim that reads the gate's conversation, `greet` reads none.
const (
	guestLine = "guest"
	greetLine = "greet"
)

// bob stands beside the hail cell, within Speak reach of the captain and in
// his sight -- the session's castle reserve tests stand the cleric there.
const (
	bobCol = -2
	bobRow = 10
)

// giveGuidance stores a Guidance die on member's sheet, so a check it makes
// pauses to ask whether the die is spent. Given AFTER the launch, whose long
// rest would clear it -- the session's castle reserve tests do the same.
func giveGuidance(t *testing.T, h *acceptanceHarness, member string) {
	t.Helper()
	ctx := context.Background()
	stored, err := h.charRepo.Get(ctx, characterrepo.GetInput{ID: member})
	require.NoError(t, err)
	stored.Character.Data.Statuses = append(stored.Character.Data.Statuses,
		givenStatus(t, refs.Conditions.Guided().ID, map[string]any{tkstatus.GiverHole: "cleric-1"}))
	_, err = h.charRepo.Update(ctx, characterrepo.UpdateInput{Character: stored.Character})
	require.NoError(t, err)
}

// giveInspiration stores a Bardic Inspiration die on member's sheet, so a
// check it makes pauses to ask whether the die is spent. Given AFTER the
// launch, like [giveGuidance], and in the sheet's order: a member given both
// is asked about the one stored first, first.
func giveInspiration(t *testing.T, h *acceptanceHarness, member string) {
	t.Helper()
	ctx := context.Background()
	stored, err := h.charRepo.Get(ctx, characterrepo.GetInput{ID: member})
	require.NoError(t, err)
	stored.Character.Data.Statuses = append(stored.Character.Data.Statuses,
		givenStatus(t, refs.Conditions.Inspired().ID, map[string]any{tkstatus.GiverHole: "bard-1", "die": "1d6"}))
	_, err = h.charRepo.Update(ctx, characterrepo.UpdateInput{Character: stored.Character})
	require.NoError(t, err)
}

// speakAsOffered says option to target the way a client does since gate
// slice 4 (rpg-project#924): it reads member's Speak row and echoes the
// revision the line was offered at. A line that reads no conversation is
// offered at revision zero, so this is the plain Speak for those.
func speakAsOffered(
	ctx context.Context, t *testing.T, h *acceptanceHarness, run, member, target, option string,
) (*sessionpb.SpeakResponse, error) {
	t.Helper()
	aff, err := h.handler.Afford(ctx, &sessionpb.AffordRequest{Session: run, Member: member})
	require.NoError(t, err)
	for _, d := range aff.GetDeclarations() {
		for _, o := range d.GetSpeakOptions() {
			if o.GetMemberId() == target && o.GetOptionId() == option {
				return h.handler.Speak(ctx, &sessionpb.SpeakRequest{
					Session: run, Member: member, Target: &sessionpb.SpeakRequest_MemberId{MemberId: target},
					OptionId: option, Revision: o.GetRevision(),
				})
			}
		}
	}
	require.FailNowf(t, "line not listed", "%s has no %q for %s", member, option, target)

	return nil, nil
}
