package sessionv1alpha1

import (
	"testing"

	"github.com/stretchr/testify/require"

	sdk "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/session"
)

// TestDoorApproachToProto_AKeyWayCarriesItsKey (rpg-project#1448): a lock's key
// way is the item that opens it, with no ability and no DC; a check way is as it
// was.
func TestDoorApproachToProto_AKeyWayCarriesItsKey(t *testing.T) {
	key := doorApproachToProto(sdk.DoorApproach{Key: "brass-key"})
	require.Equal(t, "brass-key", key.GetKey())
	require.Empty(t, key.GetAbility())
	require.Zero(t, key.GetDc())

	check := doorApproachToProto(sdk.DoorApproach{Ability: "dex", DC: 13})
	require.Empty(t, check.GetKey())
	require.Equal(t, "dex", check.GetAbility())
	require.Equal(t, int32(13), check.GetDc())
}
