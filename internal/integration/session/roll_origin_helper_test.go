package session_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	dnd5eevents "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/events"
	sdk "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/session"
	tkstatus "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/status"
)

// THE ORIGIN, READ THROUGH THE SESSION'S OWN TYPES. A roll part a held status
// contributes names the status as its ref and says where the status came from
// as OriginKind/OriginID beside it. Today's wire has no field for the origin,
// so a pin on it reads the member's acts from the session (Manager.Acts, the
// read GetStory converts) until the protos carry it.

// sdkAttackActs is every attack act in member's story, in the session's types.
func sdkAttackActs(ctx context.Context, t *testing.T, h *acceptanceHarness, session, member string) []sdk.AttackAct {
	t.Helper()
	out, err := h.manager.Manager.Acts(ctx, &sdk.ActsInput{Session: session, Member: member})
	require.NoError(t, err)
	var attacks []sdk.AttackAct
	for _, act := range out.Acts {
		if a, ok := act.Body.(sdk.AttackAct); ok {
			attacks = append(attacks, a)
		}
	}
	return attacks
}

// statusSourceKind is the kind word of a roll part a held status
// contributes, crossing the wire verbatim as the component's source.
const statusSourceKind = string(dnd5eevents.DamageSourceStatus)

// originRef is the origin kind a status given by a spell, feature or class
// records: content named by its ref.
const originRef = string(tkstatus.OriginRef)
