package sessionv1alpha2

import (
	"testing"

	"github.com/stretchr/testify/require"

	sdk "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/session"
)

// TestHoldToProto_FromIsCopiedWhenTheSessionSetIt (rpg-project#1448): a thing
// handed over says who it came from; a thing picked up leaves `from` absent.
func TestHoldToProto_FromIsCopiedWhenTheSessionSetIt(t *testing.T) {
	handed, err := holdToProto(sdk.HoldAct{
		By:   sdk.Party{Kind: sdk.PartyMember, ID: "alice"},
		Prop: sdk.Party{Kind: sdk.PartyProp, ID: "brass-key"},
		From: sdk.Party{Kind: sdk.PartyMember, ID: "guard-1"},
	})
	require.NoError(t, err)
	require.NotNil(t, handed.GetFrom(), "a hand-over says who it came from")
	require.Equal(t, "guard-1", handed.GetFrom().GetId())

	picked, err := holdToProto(sdk.HoldAct{
		By:   sdk.Party{Kind: sdk.PartyMember, ID: "alice"},
		Prop: sdk.Party{Kind: sdk.PartyProp, ID: "brass-key"},
	})
	require.NoError(t, err)
	require.Equal(t, "alice", picked.GetBy().GetId(), "the pick-up is read")
	require.Nil(t, picked.GetFrom(), "a pick-up has no giver: the field is absent")
}
