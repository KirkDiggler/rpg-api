package sessionv1alpha2

import (
	"testing"

	"github.com/stretchr/testify/require"

	sdk "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/session"
)

// TestRevealedDoorsToProto_AKeyWayCarriesItsKey (rpg-project#1448): a revealed
// door's key way is the item that opens it, with no ability and no DC.
func TestRevealedDoorsToProto_AKeyWayCarriesItsKey(t *testing.T) {
	doors := revealedDoorsToProto([]sdk.RevealedDoor{{
		Door: "gate", State: "locked",
		Approaches: []sdk.DoorApproach{{Ability: "dex", DC: 13}, {Key: "brass-key"}},
	}})

	require.Len(t, doors, 1)
	require.Len(t, doors[0].GetApproaches(), 2)
	require.Empty(t, doors[0].GetApproaches()[0].GetKey())
	require.Equal(t, int32(13), doors[0].GetApproaches()[0].GetDc())
	require.Equal(t, "brass-key", doors[0].GetApproaches()[1].GetKey())
	require.Empty(t, doors[0].GetApproaches()[1].GetAbility())
}

// TestDoorActToProto_AKeyOpenedDoorCarriesTheKeyAndNoRoll: the door act for a
// door a key opened carries the key and no roll.
func TestDoorActToProto_AKeyOpenedDoorCarriesTheKeyAndNoRoll(t *testing.T) {
	got, err := doorToProto(sdk.DoorAct{Door: "gate", State: "open", Key: "brass-key-1"})

	require.NoError(t, err)
	require.Equal(t, "brass-key-1", got.GetKey())
	require.Nil(t, got.GetRoll())
	require.Equal(t, "open", got.GetState())
}
