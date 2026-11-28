package session_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	coreResources "github.com/KirkDiggler/rpg-toolkit/core/resources"
	tkcharacter "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/character"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/classes"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/resources"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
	"github.com/KirkDiggler/rpg-api/internal/auth"
	"github.com/KirkDiggler/rpg-api/internal/entities"
	characterrepo "github.com/KirkDiggler/rpg-api/internal/repositories/character"
	"github.com/KirkDiggler/rpg-api/internal/testsupport/levelfixture"
)

// offATurn seeds one character and launches her alone on an open room with no
// monsters: free roam, the world clock, no turn to spend an ability on.
func offATurn(t *testing.T, sheet *tkcharacter.Data) (*acceptanceHarness, context.Context) {
	t.Helper()
	h := newAcceptanceHarness(t)
	ctx := auth.WithPlayerID(context.Background(), sheet.PlayerID)
	_, err := h.charRepo.Create(context.Background(), characterrepo.CreateInput{
		Character: &entities.Character{Data: sheet},
	})
	require.NoError(t, err)

	out := h.launch(t, "acceptance-run", buildOpenRoom(t, 12, 6), seatAt(sheet.ID, 1, 1))
	require.Empty(t, out.Formed, "precondition: free roam, no monsters")

	turn, err := h.handler.Turn(ctx, &sessionpb.TurnRequest{Session: "acceptance-run", Member: sheet.ID})
	require.NoError(t, err)
	require.Equal(t, sessionpb.ClockKind_CLOCK_KIND_WORLD, turn.GetClock(), "precondition: the world clock")
	return h, ctx
}

// A barbarian's Rage needs a turn: off one the client receives the row
// unavailable, with the reason's own words, and using it is refused with
// nothing spent.
func TestAcceptance_OffATurnRageIsShownUnavailableAndRefused(t *testing.T) {
	h, ctx := offATurn(t, ragingBarbarian("alice", "player-alice"))
	before := storedSheetOf(t, h.charRepo, "alice")
	require.Equal(t, 2, before.Resources[resources.RageCharges].Current)

	rage, ok := activationsFor(ctx, t, h, "alice")["dnd5e:features:rage"]
	require.True(t, ok, "the Rage row is still offered, shown unavailable")
	require.False(t, rage.GetAvailable(), "off a turn Rage is not available")
	require.Equal(t, sessionpb.ShortfallReason_SHORTFALL_REASON_UNAVAILABLE, rage.GetWhy().GetReason())
	require.Equal(t, "only in a fight", rage.GetWhy().GetText())

	_, err := h.handler.Activate(ctx, &sessionpb.ActivateRequest{
		Session: "acceptance-run", Member: "alice", DeclarationId: rage.GetId(),
	})
	require.Error(t, err)
	st, isStatus := status.FromError(err)
	require.True(t, isStatus, "a refusal must be a status error")
	require.Equal(t, codes.Aborted, st.Code())

	after := storedSheetOf(t, h.charRepo, "alice")
	require.Equal(t, 2, after.Resources[resources.RageCharges].Current, "no charge is spent")
	require.Empty(t, ragingStatusesOf(t, h), "she holds no raging status")
}

// Second Wind does not need a turn: off one it stays available.
func TestAcceptance_OffATurnSecondWindStaysAvailable(t *testing.T) {
	fighter := armedFighter("alice", "player-alice")
	fighter.Level = 1
	fighter.Levels = levelfixture.Synthetic(classes.Fighter, 1)
	fighter.HitPoints = 8
	fighter.MaxHitPoints = 10
	fighter.Features = []json.RawMessage{json.RawMessage(
		`{"ref":{"module":"dnd5e","type":"features","id":"second_wind"},` +
			`"id":"second-wind-1","name":"Second Wind","level":1,` +
			`"character_id":"alice"}`)}
	fighter.Resources = map[coreResources.ResourceKey]tkcharacter.RecoverableResourceData{
		resources.SecondWind: {Current: 1, Maximum: 1, ResetType: coreResources.ResetShortRest},
	}
	h, ctx := offATurn(t, fighter)

	sw, ok := activationsFor(ctx, t, h, "alice")["dnd5e:features:second_wind"]
	require.True(t, ok, "the Second Wind row is offered off a turn")
	require.True(t, sw.GetAvailable(), "Second Wind needs no turn")
}
