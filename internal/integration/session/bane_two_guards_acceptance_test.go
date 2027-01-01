package session_test

import (
	"context"
	"encoding/json"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
	grpcstatus "google.golang.org/grpc/status"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
	storypb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha2"
	"github.com/KirkDiggler/rpg-api/internal/auth"
	sessionorch "github.com/KirkDiggler/rpg-api/internal/orchestrators/session"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/encounter"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/encounter/dungeonspec"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/refs"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/resources"
	sdk "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/session"
	tkstatus "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/status"
)

// A guard can break the bard's concentration during Cast, clearing the
// application before the outer landing arms its duration. That nested clear
// must not abort the valid cast; the controls cover world and turn clocks.
func TestBaneTwoGuards(t *testing.T) {
	const (
		run        = "bane-two-guards"
		bardPlayer = "toolkit-sandbox-bard"
		first      = "guard-1"
		second     = "guard-2"
	)
	for _, tc := range []struct {
		name                string
		faces               [2]int
		wantSave            [2]bool
		inFight             bool
		concentrationRoll   int // nonzero runs the adjacent guard's opening attack
		breaksConcentration bool
	}{
		{name: "both_save", faces: [2]int{20, 20}, wantSave: [2]bool{true, true}},
		{name: "both_fail", faces: [2]int{3, 3}, wantSave: [2]bool{false, false}},
		{name: "first_fails", faces: [2]int{3, 20}, wantSave: [2]bool{false, true}},
		{name: "second_fails", faces: [2]int{20, 3}, wantSave: [2]bool{true, false}},
		{name: "both_fail_in_fight", faces: [2]int{3, 3}, wantSave: [2]bool{false, false}, inFight: true},
		{name: "split_guard_hits_concentration_held", faces: [2]int{20, 3}, wantSave: [2]bool{true, false}, concentrationRoll: 20},
		{name: "split_guard_hits_concentration_lost", faces: [2]int{20, 3}, wantSave: [2]bool{true, false}, concentrationRoll: 1, breaksConcentration: true},
		{name: "both_fail_guard_hits_concentration_held", faces: [2]int{3, 3}, concentrationRoll: 20},
		{name: "both_fail_guard_hits_concentration_lost", faces: [2]int{3, 3}, concentrationRoll: 1, breaksConcentration: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dice := &baneGuardDice{}
			h := newAcceptanceHarnessAnswering(t, dice, nil, false)
			ctx := auth.WithPlayerID(context.Background(), bardPlayer)
			// The default seed's bard also finalizes through these RPCs, with
			// Cha 16 and Bane known. Use the existing Bane bard builder to
			// avoid running the default seed's unrelated identity resets.
			bardID := createFinalizedBaneBard(t, h, bardPlayer)
			const guardRef = "dnd5e:monsters:guard"
			room := withMonsters(buildOpenRoom(t, 12, 6), monsterAt(first, guardRef, 2, 1), monsterAt(second, guardRef, 3, 2))
			// Guard is an authored template, not a rulebook monster. Use the
			// shipped the-mad-king.yaml template without the rest of the site.
			room.Templates = map[string]dungeonspec.TemplateSpec{"guard": {
				Base: "dnd5e:monsters:human", Name: "Guard", HitDice: "2d8", Armor: "dnd5e:armor:chain-shirt",
				Abilities: map[string]int{"str": 13, "con": 12, "wis": 11},
				Skills:    []string{"perception"}, Weapons: []string{"dnd5e:weapons:spear"},
			}}
			const garrison = "garrison"
			for i := range room.Monsters {
				room.Monsters[i].Faction = garrison
			}
			stance := encounter.StanceNeutral
			if tc.inFight {
				stance = encounter.StanceHostile
			}
			room.Field.Factions = []encounter.FactionInput{{ID: garrison}}
			room.Field.Dispositions = []encounter.DispositionInput{{
				Between: [2]encounter.FactionID{garrison, encounter.FactionParty}, Stance: stance,
			}}
			launched := h.launch(t, run, room, seatAt(bardID, 1, 1))
			require.Equal(t, []string{bardID, first, second}, memberIDs(launched))
			for _, member := range launched.Members[1:] {
				require.Equal(t, sdk.KindMonster, member.Kind, member.ID)
			}
			turn, err := h.handler.Turn(ctx, &sessionpb.TurnRequest{Session: run, Member: bardID})
			require.NoError(t, err)
			if tc.inFight {
				require.Len(t, launched.Formed, 1)
				require.Equal(t, sessionpb.ClockKind_CLOCK_KIND_TURN, turn.GetClock())
				require.Equal(t, bardID, turn.GetActive())
			} else {
				require.Empty(t, launched.Formed)
				require.Equal(t, sessionpb.ClockKind_CLOCK_KIND_WORLD, turn.GetClock())
			}
			row := castRowForSession(ctx, t, h, run, bardID, baneSpellRef)
			require.True(t, row.GetAvailable(), "%v", row.GetWhy())

			before := storedSheetOf(t, h.charRepo, bardID)
			require.Equal(t, 2, before.Resources[resources.SpellSlotLevel1].Current)
			scripted := tc.faces[:]
			if tc.concentrationRoll != 0 {
				// RecordCast forms the fight inside the cast. The first guard
				// wins initiative and hits the adjacent bard, even if Bane
				// subtracts a d4. Only the bard's concentration roll differs
				// within each pair. Initiative is rolled in ID order.
				scripted = append(scripted, 1, 20, 2, 17, tc.concentrationRoll)
			}
			dice.script = scripted
			storyBefore := storyOf(ctx, t, h.story, run, bardID)
			if len(storyBefore) > 0 {
				require.True(t, storyBefore[len(storyBefore)-1].GetRunEnd())
			}
			result, castErr := h.handler.Cast(ctx, &sessionpb.CastRequest{
				Session: run, Member: bardID, DeclarationId: row.GetId(), Targets: []string{first, second},
			})
			// Observe durable payment even when the handler returns no result.
			after := storedSheetOf(t, h.charRepo, bardID)
			left := after.Resources[resources.SpellSlotLevel1].Current
			t.Logf("caster=%s clock=%s scripted d20s=%v code=%s error=%v slots=%d->%d hp=%d->%d caster statuses before=%+v after=%+v",
				bardID, turn.GetClock(), dice.usedRolls(), grpcstatus.Code(castErr), castErr,
				before.Resources[resources.SpellSlotLevel1].Current, left, before.HitPoints, after.HitPoints, before.Statuses, after.Statuses)
			require.Equal(t, scripted, dice.usedRolls(), "all scripted rolls must be reached")
			record, err := h.manager.Manager.Record(ctx, &sdk.RecordReadInput{Session: run})
			require.NoError(t, err)
			// Ending a status before its timer is armed must not abort Cast.
			require.NoError(t, castErr, "a guard breaking concentration during Cast must not abort the command")
			require.Equal(t, 1, left, "one cast costs one slot")
			require.NotNil(t, result.GetSaved(), "Cast reports persistence")
			require.False(t, result.GetPaused(), "neither guard has a reaction to the save")
			if tc.concentrationRoll != 0 {
				story := storyOf(ctx, t, h.story, run, bardID)
				require.Greater(t, len(story), len(storyBefore))
				require.True(t, story[len(story)-1].GetRunEnd())
				checkConcentrationStory(t, story[len(storyBefore):], bardID, first, second, tc.concentrationRoll, tc.breaksConcentration, tc.faces == [2]int{20, 3})
			}
			if tc.concentrationRoll != 0 {
				require.Equal(t, 7, before.HitPoints-after.HitPoints, "the opening hit was committed")
			}
			concentrationEnds := 0
			for _, event := range record.Events {
				if event.Beat == encounter.BeatConcentrationEnded {
					concentrationEnds++
				}
			}
			if tc.breaksConcentration {
				require.Equal(t, 1, concentrationEnds, "the failed concentration check was recorded")
			} else {
				require.Zero(t, concentrationEnds)
			}

			targets := []string{first, second}
			castAct, saves := baneGuardSaves(t, record)
			require.Len(t, saves, len(targets))
			for i, target := range targets {
				require.Equal(t, baneGuardSave{Saver: target, Roll: tc.faces[i], Succeeded: tc.wantSave[i]}, saves[i])
			}

			stored, err := sessionorch.NewSessionRepository(h.redis, 0).GetSession(ctx, run)
			require.NoError(t, err)
			world, err := sessionorch.NewEncounterRepository(h.redis, 0).GetEncounter(ctx, run)
			require.NoError(t, err)
			wantLink := castAct + "/application/0"
			wantKeeper := false
			for i, target := range targets {
				wantBaned := !tc.wantSave[i] && !tc.breaksConcentration
				wantKeeper = wantKeeper || wantBaned
				found := false
				for _, npc := range stored.NPCs {
					if npc.ID == target {
						found = true
						banedID := refs.Statuses.Baned().ID
						if wantBaned {
							require.True(t, hasBaneApplication(npc.Statuses, banedID, wantLink), target)
						} else {
							require.NotContains(t, heldIDs(npc.Statuses), banedID, target)
						}
					}
				}
				require.True(t, found, "guard %s has a persisted NPC sheet", target)
			}
			var lapses []encounter.StatusLapseData
			for _, lapse := range world.Lapses {
				if lapse.Application == wantLink {
					lapses = append(lapses, lapse)
				}
			}
			if wantKeeper {
				require.True(t, hasBaneApplication(after.Statuses, tkstatus.SpellLastingID, wantLink))
				require.True(t, hasBaneApplication(after.Statuses, tkstatus.ConcentratingID, wantLink))
				require.Len(t, lapses, 1)
				require.Equal(t, encounter.MemberID(bardID), lapses[0].Member)
				require.Equal(t, tkstatus.SpellLastingID, lapses[0].Status)
				t.Logf("caster round count armed: %+v", lapses[0])
			} else {
				require.NotContains(t, heldIDs(after.Statuses), tkstatus.SpellLastingID)
				require.NotContains(t, heldIDs(after.Statuses), tkstatus.ConcentratingID)
				require.Empty(t, lapses, "no timer remains for a cast with no keeper")
			}
		})
	}
}

type baneGuardSave struct {
	Saver     string `json:"saver"`
	Roll      int    `json:"roll"`
	Succeeded bool   `json:"succeeded"`
}

// Read the encounter record rather than a recipient's Story projection:
// the reproduction needs both saves regardless of what the caster is told.
func baneGuardSaves(t *testing.T, record *sdk.RecordReadOutput) (string, []baneGuardSave) {
	t.Helper()
	var castAct string
	var saves []baneGuardSave
	for _, event := range record.Events {
		switch {
		case event.Beat == encounter.BeatCast:
			require.Empty(t, castAct, "only one cast is committed")
			castAct = event.Act
		case event.Beat == encounter.BeatSaved && event.Act == castAct && castAct != "":
			var save baneGuardSave
			require.NoError(t, json.Unmarshal(event.Fields, &save))
			saves = append(saves, save)
		}
	}
	require.NotEmpty(t, castAct, "the cast reached the committed encounter record")
	return castAct, saves
}

func hasBaneApplication(held []tkstatus.Data, id, link string) bool {
	for _, status := range held {
		if status.ID == id && status.Link == link {
			return true
		}
	}
	return false
}

// The d20 script is installed only once the cast is ready; setup and all
// unscripted rolls stay at max.
type baneGuardDice struct {
	mu     sync.Mutex
	script []int
	next   int
}

func (d *baneGuardDice) usedRolls() []int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]int(nil), d.script[:d.next]...)
}

func (d *baneGuardDice) Roll(_ context.Context, size int) (int, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if size == 20 && d.next < len(d.script) {
		face := d.script[d.next]
		d.next++
		return face, nil
	}
	return size, nil
}

// checkConcentrationStory reads the recipient's delivered acts, not Record or
// CastResponse.Saved. The guard saves belong to Cast; the bard's damage save
// belongs to the intervening attack, even though Cast drives that attack.
func checkConcentrationStory(t *testing.T, acts []*storypb.Act, bard, first, second string, face int, lost, split bool) {
	t.Helper()
	var cast, hit, save, ended, lifted *storypb.Act
	castAt, hitAt, saveAt, endAt, liftAt := -1, -1, -1, -1, -1
	for i, a := range acts {
		require.False(t, a.GetRefused(), "Story entry must remain readable")
		if c := a.GetCast(); c != nil && c.GetSpell().GetRef() == baneSpellRef {
			require.Nil(t, cast)
			cast, castAt = a, i
		}
		if x := a.GetAttack(); x != nil && x.GetBy().GetId() == first && x.GetTo().GetId() == bard {
			require.Nil(t, hit)
			hit, hitAt = a, i
		}
		if x := a.GetSave(); x != nil && x.GetSaver().GetId() == bard {
			require.Nil(t, save)
			save, saveAt = a, i
		}
		if x := a.GetState(); x != nil && x.GetParty().GetId() == bard && x.GetConcentration() != nil {
			require.Nil(t, ended)
			ended, endAt = a, i
		}
		if x := a.GetState(); x != nil && x.GetParty().GetId() == second && x.GetCondition().GetRef() == refs.Statuses.Baned().String() {
			require.Nil(t, lifted)
			lifted, liftAt = a, i
		}
	}
	require.NotNil(t, cast)
	require.NotNil(t, hit)
	require.NotNil(t, save)
	require.Less(t, castAt, hitAt)
	require.Less(t, hitAt, saveAt)
	require.NotEmpty(t, cast.GetAct())
	require.NotEmpty(t, hit.GetAct())
	require.NotEqual(t, cast.GetAct(), hit.GetAct())
	require.Equal(t, hit.GetAct(), save.GetAct())
	require.Equal(t, storypb.Family_FAMILY_ACT, save.GetFamily())
	require.Equal(t, int32(2), save.GetSegment())
	// Both-fail casts place the second target save in ActivateAct, not CastAct:
	// https://github.com/KirkDiggler/rpg-toolkit/issues/2102
	if split {
		results := cast.GetCast().GetResults()
		require.Len(t, results, 2)
		require.Equal(t, first, results[0].GetTarget().GetId())
		require.Equal(t, []int32{20}, results[0].GetSave().GetDice())
		require.True(t, results[0].GetSave().GetBeaten())
		require.Equal(t, second, results[1].GetTarget().GetId())
		require.Equal(t, []int32{3}, results[1].GetSave().GetDice())
		require.False(t, results[1].GetSave().GetBeaten())
	}
	require.Equal(t, storypb.AttackOutcome_ATTACK_OUTCOME_HIT, hit.GetAttack().GetOutcome())
	require.Equal(t, int32(7), hit.GetAttack().GetDamage())
	got := save.GetSave()
	require.Equal(t, "con", got.GetAbility())
	require.Equal(t, baneSpellRef, got.GetSource().GetRef())
	require.NotNil(t, got.GetRoll())
	require.Equal(t, []int32{int32(face)}, got.GetRoll().GetDice())
	require.Equal(t, int32(face+1), got.GetRoll().GetTotal())
	require.NotNil(t, got.GetRoll().Against)
	require.Equal(t, int32(10), got.GetRoll().GetAgainst())
	require.NotNil(t, got.GetRoll().Beaten)
	require.Equal(t, !lost, got.GetRoll().GetBeaten())
	if lost {
		require.NotNil(t, ended)
		require.NotNil(t, lifted)
		require.Less(t, saveAt, endAt)
		require.Less(t, endAt, liftAt)
		require.Equal(t, hit.GetAct(), ended.GetAct())
		require.Equal(t, hit.GetAct(), lifted.GetAct())
		require.Equal(t, "damage", ended.GetState().GetConcentration().GetReason())
		require.Equal(t, "concentration_broken", lifted.GetState().GetCondition().GetReason())
	} else {
		require.Nil(t, ended)
		require.Nil(t, lifted)
	}
}
