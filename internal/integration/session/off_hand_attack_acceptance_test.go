// Copyright (C) 2026 Kirk Diggler
// SPDX-License-Identifier: GPL-3.0-or-later

package session_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/abilities"
	tkcharacter "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/character"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/classes"
	tkdungeonspec "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/encounter/dungeonspec"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/fightingstyles"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/proficiencies"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/races"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/refs"
	sdk "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/session"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/shared"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/weapons"

	"github.com/KirkDiggler/rpg-api/internal/testsupport/levelfixture"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
	storypb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha2"
	"github.com/KirkDiggler/rpg-api/internal/auth"
	"github.com/KirkDiggler/rpg-api/internal/entities"
	characterrepo "github.com/KirkDiggler/rpg-api/internal/repositories/character"
)

// offHandAcceptanceDice makes ordinary attacks hit without critting and rolls
// one on damage dice, so the ability-modifier rule is visible in the total.
type offHandAcceptanceDice struct{}

func (offHandAcceptanceDice) Roll(_ context.Context, size int) (int, error) {
	if size == 20 {
		return 10, nil
	}
	return 1, nil
}

func dualWieldingFighter(
	t *testing.T, id, playerID string, fightingStyle bool,
) *tkcharacter.Data {
	t.Helper()
	scores := shared.AbilityScores{
		abilities.STR: 16, abilities.DEX: 14, abilities.CON: 14,
		abilities.INT: 10, abilities.WIS: 12, abilities.CHA: 8,
	}
	// What a level-3 fighter holds, made the way creation makes it, so the
	// fighting style's status records the class origin it came from.
	var style *fightingstyles.FightingStyle
	if fightingStyle {
		twoWeapon := fightingstyles.TwoWeaponFighting
		style = &twoWeapon
	}
	held, err := tkcharacter.StatusesAtLevel(&tkcharacter.StatusesAtLevelInput{
		Class: classes.Fighter, Level: 3, FightingStyle: style, Race: races.Human, Scores: scores,
	})
	require.NoError(t, err)
	sheet := &tkcharacter.Data{
		ID: id, PlayerID: playerID, Name: id, Level: 3,
		Levels:  levelfixture.Synthetic(classes.Fighter, 3),
		ClassID: classes.Fighter, RaceID: races.Human,
		AbilityScores: scores,
		Statuses:      held.Statuses,
		HitPoints:     24, MaxHitPoints: 28, ProficiencyBonus: 2,
		WeaponProficiencies: []proficiencies.Weapon{proficiencies.WeaponMartial},
		Inventory: []tkcharacter.InventoryItemData{
			{Type: shared.EquipmentTypeWeapon, ID: weapons.Shortsword, Quantity: 1},
			{Type: shared.EquipmentTypeWeapon, ID: weapons.Scimitar, Quantity: 1},
		},
		EquipmentSlots: tkcharacter.EquipmentSlots{
			tkcharacter.SlotMainHand: weapons.Shortsword,
			tkcharacter.SlotOffHand:  weapons.Scimitar,
		},
	}
	return sheet
}

func adjacentOffHandFight(
	t *testing.T, sheet *tkcharacter.Data, more ...tkdungeonspec.MonsterPlacement,
) (*acceptanceHarness, context.Context) {
	t.Helper()
	h := newAcceptanceHarnessWithDice(t, offHandAcceptanceDice{})
	ctx := auth.WithPlayerID(context.Background(), sheet.PlayerID)

	_, err := h.charRepo.Create(context.Background(), characterrepo.CreateInput{
		Character: &entities.Character{Data: sheet},
	})
	require.NoError(t, err)
	launched := h.launch(t, "off-hand-run",
		withMonsters(buildThreeRoomTomb(t), append([]tkdungeonspec.MonsterPlacement{
			monsterAt("skel-1", refs.Monsters.Skeleton().String(), 19, 3),
		}, more...)...),
		seatAt(sheet.ID, 18, 3))
	require.NotEmpty(t, launched.Formed, "adjacent visible skeleton must form a fight")

	return h, ctx
}

func attackDeclarationForProtoSlot(
	ctx context.Context,
	t *testing.T,
	h *acceptanceHarness,
	slot sessionpb.Slot,
) *sessionpb.Declaration {
	t.Helper()
	out, err := h.handler.Afford(ctx, &sessionpb.AffordRequest{
		Session: "off-hand-run", Member: "alice",
	})
	require.NoError(t, err)
	var found *sessionpb.Declaration
	for _, declaration := range out.GetDeclarations() {
		if declaration.GetVerb() != sessionpb.Verb_VERB_ATTACK || declaration.GetSlot() != slot {
			continue
		}
		require.Nil(t, found, "only one Attack declaration may use slot %s", slot)
		found = declaration
	}
	require.NotNil(t, found, "Afford must return an Attack declaration for slot %s", slot)
	return found
}

// offHandAttackAct is the latest attack act in alice's story made with
// attackRef, read through the real StoryService GetStory.
func offHandAttackAct(
	ctx context.Context, t *testing.T, h *acceptanceHarness, attackRef string,
) *storypb.AttackAct {
	t.Helper()
	story := storyOf(ctx, t, h.story, "off-hand-run", "alice")
	for i := len(story) - 1; i >= 0; i-- {
		attack := story[i].GetAttack()
		if attack != nil && attack.GetAttack().GetRef() == attackRef {
			return attack
		}
	}
	t.Fatalf("story contains no attack with %q", attackRef)
	return nil
}

func TestAcceptance_OffHandAttackIsASecondServerDeclaration(t *testing.T) {
	tests := []struct {
		name              string
		fightingStyle     bool
		wantOffHandDamage int32
		wantComponents    int
	}{
		{name: "base rule omits positive modifier", wantOffHandDamage: 1, wantComponents: 1},
		{name: "fighting style restores modifier", fightingStyle: true, wantOffHandDamage: 4, wantComponents: 2},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h, ctx := adjacentOffHandFight(t, dualWieldingFighter(t, "alice", "player-alice", tc.fightingStyle))

			before, err := h.handler.Afford(ctx, &sessionpb.AffordRequest{Session: "off-hand-run", Member: "alice"})
			require.NoError(t, err)
			for _, declaration := range before.GetDeclarations() {
				require.False(t,
					declaration.GetVerb() == sessionpb.Verb_VERB_ATTACK && declaration.GetSlot() == sessionpb.Slot_SLOT_BONUS,
					"off-hand Attack must not be offered before the qualifying Attack action")
			}

			main := attackDeclarationForProtoSlot(ctx, t, h, sessionpb.Slot_SLOT_ACTION)
			require.True(t, main.GetAvailable())
			require.Equal(t, "dnd5e:weapons:shortsword", main.GetAttack().GetRef())
			mainResult, err := h.handler.Attack(ctx, &sessionpb.AttackRequest{
				Session: "off-hand-run", Attacker: "alice", Target: "skel-1", DeclarationId: main.GetId(),
			})
			require.NoError(t, err)
			require.True(t, mainResult.GetHit())
			require.Equal(t, int32(4), mainResult.GetDamage())

			bonus := attackDeclarationForProtoSlot(ctx, t, h, sessionpb.Slot_SLOT_BONUS)
			require.True(t, bonus.GetAvailable())
			require.Equal(t, "dnd5e:weapons:scimitar", bonus.GetAttack().GetRef())
			require.NotEqual(t, main.GetId(), bonus.GetId())
			offHandResult, err := h.handler.Attack(ctx, &sessionpb.AttackRequest{
				Session: "off-hand-run", Attacker: "alice", Target: "skel-1", DeclarationId: bonus.GetId(),
			})
			require.NoError(t, err)
			require.True(t, offHandResult.GetHit())
			require.Equal(t, tc.wantOffHandDamage, offHandResult.GetDamage())
			require.Equal(t, "dnd5e:weapons:scimitar", offHandResult.GetAttack().GetRef())

			struck := offHandAttackAct(ctx, t, h, "dnd5e:weapons:scimitar")
			require.Equal(t, storypb.AttackOutcome_ATTACK_OUTCOME_HIT, struck.GetOutcome())
			require.Equal(t, tc.wantOffHandDamage, struck.GetDamage(), "the act and the verb response tell one total")
			require.Len(t, struck.GetDamageComponents(), tc.wantComponents)
			if tc.fightingStyle {
				feature := struck.GetDamageComponents()[1]
				require.Equal(t, statusSourceKind, feature.GetSource())
				require.NotNil(t, feature.GetRoll())
				require.Len(t, feature.GetRoll().GetModifiers(), 1)
				require.Equal(t, "Two-Weapon Fighting", feature.GetRoll().GetModifiers()[0].GetSource())
				require.Equal(t, int32(3), feature.GetRoll().GetModifiers()[0].GetValue())
				require.Empty(t, feature.GetRoll().GetDice(), "the restored modifier is flat")
				twf := statusRef(refs.Statuses.FightingStyleTwoWeaponFighting().ID)
				require.Equal(t, twf, feature.GetRoll().GetModifiers()[0].GetSourceRef(),
					"the modifier names its provider (rpg-project#643 D)")
				require.Equal(t, twf, feature.GetSourceRef(), "the component names its provider (rpg-project#643 C)")
				// The fighting style's status came from the fighter class, as
				// creation records it; read through the session's types until
				// the wire carries the origin.
				var origin *sdk.RollSource
				for _, act := range sdkAttackActs(ctx, t, h, "off-hand-run", "alice") {
					for i := range act.DamageComponents {
						if act.DamageComponents[i].Roll.Source.Ref == twf {
							origin = &act.DamageComponents[i].Roll.Source
						}
					}
				}
				require.NotNil(t, origin, "the fighting style's part reaches the session's act")
				require.Equal(t, originRef, origin.OriginKind)
				require.Equal(t, refs.Classes.Fighter().String(), origin.OriginID)
			}

			stored := storedSheetOf(t, h.charRepo, "alice")
			require.NotNil(t, stored.ActionEconomy)
			require.Zero(t, stored.ActionEconomy.BonusActionsRemaining)
			require.Zero(t, stored.ActionEconomy.Granted[tkcharacter.GrantedOffHandStrikes])

			after, err := h.handler.Afford(ctx, &sessionpb.AffordRequest{Session: "off-hand-run", Member: "alice"})
			require.NoError(t, err)
			for _, declaration := range after.GetDeclarations() {
				require.False(t,
					declaration.GetVerb() == sessionpb.Verb_VERB_ATTACK && declaration.GetSlot() == sessionpb.Slot_SLOT_BONUS,
					"spent off-hand capacity must remove the bonus Attack declaration")
			}
		})
	}
}
