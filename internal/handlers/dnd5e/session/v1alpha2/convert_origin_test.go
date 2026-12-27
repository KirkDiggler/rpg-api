package sessionv1alpha2

import (
	"testing"

	"github.com/stretchr/testify/require"

	sdk "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/session"
)

// The origin of a status behind a roll part is copied from the session's
// own field onto the wire, never derived; empty stays empty.
const (
	testOriginKind = "ref"
	testOriginID   = "dnd5e:spells:bane"
)

func TestTermToProto_CopiesTheOrigin(t *testing.T) {
	got := termToProto(sdk.RollDiceTerm{
		Count: 1, DieSize: 4, SourceRef: "dnd5e:statuses:baned", OriginKind: testOriginKind, OriginID: testOriginID,
		Rerolls: []sdk.RollReroll{{DieIndex: 0, Before: 1, After: 3, OriginKind: testOriginKind, OriginID: testOriginID}},
	})
	require.Equal(t, testOriginKind, got.GetOriginKind())
	require.Equal(t, testOriginID, got.GetOriginId())
	require.Equal(t, testOriginKind, got.GetRerolls()[0].GetOriginKind())
	require.Equal(t, testOriginID, got.GetRerolls()[0].GetOriginId())
	require.Empty(t, termToProto(sdk.RollDiceTerm{SourceRef: "dnd5e:weapons:longsword"}).GetOriginKind())
}

func TestModifierToProto_CopiesTheOrigin(t *testing.T) {
	got := modifierToProto(sdk.RollModifier{Value: 3, OriginKind: testOriginKind, OriginID: testOriginID})
	require.Equal(t, testOriginKind, got.GetOriginKind())
	require.Equal(t, testOriginID, got.GetOriginId())
}

func TestTraceTermToProto_CopiesTheSourcesOrigin(t *testing.T) {
	got := traceTermToProto(sdk.RollComponent{
		Source: sdk.RollSource{Ref: "dnd5e:statuses:baned", OriginKind: testOriginKind, OriginID: testOriginID},
		Dice: &sdk.DiceTrace{DieSize: 4, FinalRolls: []int{2}, Rerolls: []sdk.DiceReroll{{
			Before: 1, After: 2, Source: sdk.RollSource{OriginKind: testOriginKind, OriginID: testOriginID},
		}}},
	})
	require.Equal(t, testOriginID, got.GetOriginId())
	require.Equal(t, testOriginID, got.GetRerolls()[0].GetOriginId())
	mod := sourceModifierToProto(sdk.RollSource{OriginKind: testOriginKind, OriginID: testOriginID}, 2)
	require.Equal(t, testOriginID, mod.GetOriginId())
}

func TestReactionRefToProto_CopiesTheOrigin(t *testing.T) {
	got := reactionRefToProto(&sdk.ReactionRef{Ref: "dnd5e:statuses:warding_flare", OriginKind: testOriginKind, OriginID: "dnd5e:features:warding_flare"})
	require.Equal(t, testOriginKind, got.GetOriginKind())
	require.Equal(t, "dnd5e:features:warding_flare", got.GetOriginId())
}

// What dimmed a noticing crosses as the session said it; nothing dimmed it
// stays unset.
func TestDimmedToProto(t *testing.T) {
	got := dimmedToProto(&sdk.Dimmed{Source: "dnd5e:statuses:thin_smoke", Disadvantage: true, PassiveShift: -5})
	require.Equal(t, "dnd5e:statuses:thin_smoke", got.GetSource())
	require.True(t, got.GetDisadvantage())
	require.Equal(t, int32(-5), got.GetPassiveShift())
	require.Nil(t, dimmedToProto(nil))
}
