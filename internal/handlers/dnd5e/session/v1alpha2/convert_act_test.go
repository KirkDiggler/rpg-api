package sessionv1alpha2

import (
	"context"
	"encoding/json"
	"log/slog"
	"sync"
	"testing"

	"github.com/stretchr/testify/suite"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"

	"github.com/KirkDiggler/rpg-toolkit/tools/spatial"

	sdk "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/session"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/tableplay"

	"github.com/KirkDiggler/rpg-api/internal/handlers/dnd5e/session/tableconv"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha2"
)

type ConvertActSuite struct {
	suite.Suite
}

func TestConvertActSuite(t *testing.T) {
	suite.Run(t, new(ConvertActSuite))
}

func (s *ConvertActSuite) TestPlacedToProtoCopiesLootable() {
	placed := placedToProto([]sdk.AtlasPlacedProp{
		{ID: "sword", Lootable: true},
		{ID: "table", Holdable: true},
	})
	s.Require().Len(placed, 2)
	s.True(placed[0].GetLootable(), "a placed item offers Loot")
	s.False(placed[0].GetHoldable())
	s.True(placed[1].GetHoldable())
	s.False(placed[1].GetLootable(), "Hold does not imply Loot")
}

func i32(v int32) *int32 { return &v }
func bp(v bool) *bool    { return &v }
func ip(v int) *int      { return &v }
func fp(v float64) *float64 {
	return &v
}

var (
	alice   = sdk.Party{Kind: sdk.PartyMember, ID: "alice"}
	gate1   = sdk.Party{Kind: sdk.PartyMember, ID: "gate-1"}
	chest   = sdk.Party{Kind: sdk.PartyProp, ID: "chest"}
	guards  = sdk.Party{Kind: sdk.PartyFaction, ID: "guards"}
	aliceP  = &sessionpb.Party{Kind: sessionpb.PartyKind_PARTY_KIND_MEMBER, Id: "alice"}
	gate1P  = &sessionpb.Party{Kind: sessionpb.PartyKind_PARTY_KIND_MEMBER, Id: "gate-1"}
	chestP  = &sessionpb.Party{Kind: sessionpb.PartyKind_PARTY_KIND_PROP, Id: "chest"}
	guardsP = &sessionpb.Party{Kind: sessionpb.PartyKind_PARTY_KIND_FACTION, Id: "guards"}
	cell    = spatial.Position{X: 3, Y: -2}
	cellP   = &sessionpb.Position{X: 3, Y: -2}
	d20     = &sdk.Roll{
		Expression: "1d20+5", Dice: []int{15}, Modifiers: []sdk.RollModifier{{Source: "Strength", Value: 3}, {Source: "Proficiency", Value: 2}},
		Total: 20, Against: ip(13), Beaten: bp(true),
		Influences: []sdk.RollInfluence{
			{Kind: sdk.InfluenceAdvantage, SourceRef: "dnd5e:conditions:helped", SourceID: "bob", Name: "Helped"},
			{Kind: sdk.InfluenceDisadvantage, SourceRef: "dnd5e:conditions:prone"},
		},
		Terms: []sdk.RollDiceTerm{
			{Count: 1, DieSize: 20, Faces: []int{15}, SourceRef: "dnd5e:weapons:longsword", SourceName: "Longsword", SourceID: "alice"},
			{Count: 1, DieSize: 4, Faces: []int{2}, Subtract: true, SourceRef: "dnd5e:spells:bane", SourceName: "Bane", SourceID: "cultist"},
		},
	}
	d20P = &sessionpb.Roll{
		Expression: "1d20+5", Dice: []int32{15},
		Modifiers: []*sessionpb.RollModifier{{Source: "Strength", Value: 3}, {Source: "Proficiency", Value: 2}},
		Total:     20, Against: i32(13), Beaten: bp(true),
		Influences: []*sessionpb.RollInfluence{
			{Kind: sessionpb.InfluenceKind_INFLUENCE_KIND_ADVANTAGE, SourceRef: "dnd5e:conditions:helped", SourceId: "bob", Name: "Helped"},
			{Kind: sessionpb.InfluenceKind_INFLUENCE_KIND_DISADVANTAGE, SourceRef: "dnd5e:conditions:prone"},
		},
		Terms: []*sessionpb.RollDiceTerm{
			{Count: 1, DieSize: 20, Faces: []int32{15}, SourceRef: "dnd5e:weapons:longsword", SourceName: "Longsword", SourceId: "alice"},
			{Count: 1, DieSize: 4, Faces: []int32{2}, Subtract: true, SourceRef: "dnd5e:spells:bane", SourceName: "Bane", SourceId: "cultist"},
		},
	}
	tableDie  = &sdk.Roll{Dice: []int{4}, Total: 4, Of: 6}
	tableDieP = &sessionpb.Roll{Dice: []int32{4}, Total: 4, Of: 6}
	bless     = sdk.SpellRef{Ref: "dnd5e:spells:bless", Name: "Bless"}
	blessP    = &sessionpb.SpellRef{Ref: "dnd5e:spells:bless", Name: "Bless"}
	oa        = sdk.ReactionRef{Ref: "dnd5e:conditions:opportunity_attack", Name: "Opportunity Attack"}
	oaP       = &sessionpb.ReactionRef{Ref: "dnd5e:conditions:opportunity_attack", Name: "Opportunity Attack"}
)

func answer() sdk.TableAnswer {
	return sdk.TableAnswer{
		Who: gate1, Option: "stand-aside", Key: "persuade", Word: "yield", Selector: "calm", Narration: "He steps aside.",
		Temperament: "wary", Entry: 2, Candidates: []sdk.TableCandidate{{Entry: 1, Weight: 2, Percent: 40, Loaded: 1}},
		Roll: tableDie, Dealt: &sdk.Temper{Faction: guards, Temper: "wary", Roll: *tableDie},
	}
}

func answerP() *sessionpb.TableAnswer {
	return &sessionpb.TableAnswer{
		Who: gate1P, Option: "stand-aside", Key: "persuade", Word: "yield", Selector: "calm", Narration: "He steps aside.",
		Temperament: "wary", Entry: 2, Candidates: []*sessionpb.TableCandidate{{Entry: 1, Weight: 2, Percent: 40, Loaded: 1}},
		Roll: tableDieP, Dealt: &sessionpb.Temper{Faction: guardsP, Temper: "wary", Roll: tableDieP},
	}
}

// bodyCase is one SDK body, the act family it rides, and the act it spells.
type bodyCase struct {
	family sdk.Family
	body   sdk.ActBody
	want   *sessionpb.Act
}

func act(family sessionpb.Family, body any) *sessionpb.Act {
	out := &sessionpb.Act{Session: "sess-1", Id: "id-9", At: 4, Act: "attack:id-1", Verb: "attack", Family: family, Segment: 1}
	switch b := body.(type) {
	case *sessionpb.WalkAct:
		out.Body = &sessionpb.Act_Walk{Walk: b}
	case *sessionpb.AttackAct:
		out.Body = &sessionpb.Act_Attack{Attack: b}
	case *sessionpb.CastAct:
		out.Body = &sessionpb.Act_Cast{Cast: b}
	case *sessionpb.ActivateAct:
		out.Body = &sessionpb.Act_Activate{Activate: b}
	case *sessionpb.SaveResult:
		out.Body = &sessionpb.Act_Save{Save: b}
	case *sessionpb.Speech:
		out.Body = &sessionpb.Act_Speech{Speech: b}
	case *sessionpb.RelocateAct:
		out.Body = &sessionpb.Act_Relocate{Relocate: b}
	case *sessionpb.ShowAct:
		out.Body = &sessionpb.Act_Show{Show: b}
	case *sessionpb.TableStepAct:
		out.Body = &sessionpb.Act_TableStep{TableStep: b}
	case *sessionpb.InteractAct:
		out.Body = &sessionpb.Act_Interact{Interact: b}
	case *sessionpb.DeathSaveAct:
		out.Body = &sessionpb.Act_DeathSave{DeathSave: b}
	case *sessionpb.LootAct:
		out.Body = &sessionpb.Act_Loot{Loot: b}
	case *sessionpb.HoldAct:
		out.Body = &sessionpb.Act_Hold{Hold: b}
	case *sessionpb.DropAct:
		out.Body = &sessionpb.Act_Drop{Drop: b}
	case *sessionpb.DoorAct:
		out.Body = &sessionpb.Act_Door{Door: b}
	case *sessionpb.BarredAct:
		out.Body = &sessionpb.Act_Barred{Barred: b}
	case *sessionpb.EquipAct:
		out.Body = &sessionpb.Act_Equip{Equip: b}
	case *sessionpb.StayAct:
		out.Body = &sessionpb.Act_Stay{Stay: b}
	case *sessionpb.SneakAct:
		out.Body = &sessionpb.Act_Sneak{Sneak: b}
	case *sessionpb.RestAct:
		out.Body = &sessionpb.Act_Rest{Rest: b}
	case *sessionpb.TableAnswer:
		out.Body = &sessionpb.Act_TableAnswer{TableAnswer: b}
	case *sessionpb.StateChange:
		out.Body = &sessionpb.Act_State{State: b}
	case *sessionpb.Perception:
		out.Body = &sessionpb.Act_Perception{Perception: b}
	case *sessionpb.ClockEntry:
		out.Body = &sessionpb.Act_Clock{Clock: b}
	}
	return out
}

//nolint:funlen // the table is the test
func everyBody() map[string]bodyCase {
	ans := answer()
	return map[string]bodyCase{
		"walk": {sdk.FamilyAct,
			sdk.WalkAct{Mover: alice, Path: []sdk.WalkStep{{Cell: cell, Doors: []string{"gate"}}, {Cell: spatial.Position{X: 4, Y: -2}}}, Cause: "shoved", Kind: sdk.MoveDisplaced, Forced: true},
			act(sessionpb.Family_FAMILY_ACT, &sessionpb.WalkAct{
				Mover: aliceP, Path: []*sessionpb.WalkStep{{Cell: cellP, Doors: []string{"gate"}}, {Cell: &sessionpb.Position{X: 4, Y: -2}}}, Cause: "shoved", Forced: true,
				Kind: sessionpb.MoveKind_MOVE_KIND_DISPLACED,
			})},
		"attack": {sdk.FamilyReaction,
			sdk.AttackAct{
				By: gate1, To: alice, Attack: sdk.AttackRef{Ref: "dnd5e:weapons:spear", Name: "Spear", DamageType: sdk.DamagePiercing},
				Outcome: sdk.AttackHit, Critical: true, Damage: 7,
				DamageComponents: []sdk.DamageComponent{{
					Source: "Spear", SourceRef: "dnd5e:weapons:spear", DamageType: sdk.DamagePiercing, Multiplier: fp(0.5),
					Roll: sdk.RollComponent{Source: sdk.RollSource{Name: "Strength"}, Dice: &sdk.DiceTrace{DieSize: 6, FinalRolls: []int{2, 5}, Subtotal: 7}, Modifier: ip(2)},
				}},
				Roll: d20, Ward: &sdk.WardSave{Source: alice, Ability: "wis", Roll: *d20},
				Sequence: &sdk.SequenceRef{Ref: "dnd5e:actions:multiattack", Name: "Multiattack"},
				Reaction: &oa, PresentationID: "presentation-1",
			},
			act(sessionpb.Family_FAMILY_REACTION, &sessionpb.AttackAct{
				By: gate1P, To: aliceP, Attack: &sessionpb.AttackRef{Ref: "dnd5e:weapons:spear", Name: "Spear", DamageType: sessionpb.DamageType_DAMAGE_TYPE_PIERCING},
				Outcome: sessionpb.AttackOutcome_ATTACK_OUTCOME_HIT, Critical: true, Damage: 7,
				DamageComponents: []*sessionpb.DamageComponent{{
					Source: "Spear", SourceRef: "dnd5e:weapons:spear", DamageType: sessionpb.DamageType_DAMAGE_TYPE_PIERCING, Multiplier: fp(0.5),
					Roll: &sessionpb.Roll{
						Expression: "2d6+2", Dice: []int32{2, 5}, Modifiers: []*sessionpb.RollModifier{{Source: "Strength", Value: 2}}, Total: 9,
						Terms: []*sessionpb.RollDiceTerm{{Count: 2, DieSize: 6, Faces: []int32{2, 5}, SourceName: "Strength"}},
					},
				}},
				Roll: d20P, Ward: &sessionpb.WardSave{Source: aliceP, Ability: "wis", Roll: d20P},
				Sequence: &sessionpb.SequenceRef{Ref: "dnd5e:actions:multiattack", Name: "Multiattack"},
				Reaction: oaP, PresentationId: "presentation-1",
			})},
		"cast": {sdk.FamilyAct,
			sdk.CastAct{By: alice, Spell: bless, Targets: []sdk.Party{gate1}, Results: []sdk.CastResult{
				{Target: gate1, Outcome: sdk.CastFailed, Ability: "cha", Save: d20, Source: alice},
			}},
			act(sessionpb.Family_FAMILY_ACT, &sessionpb.CastAct{By: aliceP, Spell: blessP, Targets: []*sessionpb.Party{gate1P}, Results: []*sessionpb.CastResult{
				{Target: gate1P, Outcome: sessionpb.CastOutcome_CAST_OUTCOME_FAILED, Ability: "cha", Save: d20P, Source: aliceP},
			}})},
		"activate": {sdk.FamilyAct,
			sdk.ActivateAct{By: alice, Ability: sdk.AbilityRef{Ref: "dnd5e:features:second-wind", Name: "Second Wind"}, Target: gate1,
				Results: []sdk.ActivationResult{{
					Kind: "healed", Target: alice, Ref: "r", Name: "n", Giver: "s", Link: "status:run:healed:alice:s", Amount: 6, Requested: 7, Before: 3, After: 9,
					Roll: d20, DamageType: "fire", Detail: "d", Description: "desc", Moved: 10, StoppedBy: "wall",
					Stabilization: &sdk.Stabilization{Before: "dying", After: "stable", HitPoints: 0, Successes: 3, Failures: 1, SuccessesNeeded: 0, FailuresRemaining: 2, Stabilized: true},
				}},
				Saves: []sdk.SaveResult{{Saver: gate1, Ability: "con", Source: bless, Roll: *d20}},
			},
			act(sessionpb.Family_FAMILY_ACT, &sessionpb.ActivateAct{By: aliceP, Ability: &sessionpb.AbilityRef{Ref: "dnd5e:features:second-wind", Name: "Second Wind"}, Target: gate1P,
				Results: []*sessionpb.ActivationResult{{
					Kind: "healed", Target: aliceP, Ref: "r", Name: "n", SourceId: "s", Amount: 6, Requested: 7, Before: 3, After: 9,
					Roll: d20P, DamageType: sessionpb.DamageType_DAMAGE_TYPE_FIRE, Detail: "d", Description: "desc", Moved: 10, StoppedBy: "wall",
					Stabilization: &sessionpb.Stabilization{Before: "dying", After: "stable", Successes: 3, Failures: 1, FailuresRemaining: 2, Stabilized: true},
				}},
				Saves: []*sessionpb.SaveResult{{Saver: gate1P, Ability: "con", Source: blessP, Roll: d20P}},
			})},
		"save": {sdk.FamilyAct,
			sdk.SaveResult{
				Saver: alice, Ability: "wis", Source: sdk.SpellRef{Ref: "site:statuses:frightened", Name: "Frightened"},
				Roll: sdk.Roll{Dice: []int{1}, Total: 2, Against: ip(13), Beaten: bp(false)},
			},
			act(sessionpb.Family_FAMILY_ACT, &sessionpb.SaveResult{
				Saver: aliceP, Ability: "wis", Source: &sessionpb.SpellRef{Ref: "site:statuses:frightened", Name: "Frightened"},
				Roll: &sessionpb.Roll{Dice: []int32{1}, Total: 2, Against: i32(13), Beaten: bp(false)},
			})},
		"speech": {sdk.FamilyAct,
			sdk.SpeechAct{Utterance: "u-1", Speaker: alice, SpokenTo: gate1, Words: strp("Stand aside."), Option: "stand-aside",
				Place: cell, Loudness: "speak", Skill: "persuasion", Roll: d20, Fact: "feast-tonight"},
			act(sessionpb.Family_FAMILY_ACT, &sessionpb.Speech{Utterance: "u-1", Speaker: aliceP, SpokenTo: gate1P, Words: strp("Stand aside."),
				Option: "stand-aside", Place: cellP, Loudness: sessionpb.Loudness_LOUDNESS_SPEAK, Skill: "persuasion", Roll: d20P, Fact: "feast-tonight"})},
		"relocate": {sdk.FamilyAct,
			sdk.RelocateAct{Mover: alice, From: &cell, To: &spatial.Position{X: 4, Y: -2}, Cause: "site:interactions:front-gate", Words: "Come along.", End: sdk.RelocateBoth},
			act(sessionpb.Family_FAMILY_ACT, &sessionpb.RelocateAct{Mover: aliceP, From: cellP, To: &sessionpb.Position{X: 4, Y: -2},
				Cause: "site:interactions:front-gate", Words: "Come along.", End: sessionpb.RelocateEnd_RELOCATE_END_BOTH})},
		"show": {sdk.FamilyAct,
			sdk.ShowAct{Member: alice, Show: sdk.ShowWords, Words: "The guards march you to the cells.", Cause: "site:statuses:marched-to-the-cells"},
			act(sessionpb.Family_FAMILY_ACT, &sessionpb.ShowAct{Member: aliceP, Show: sessionpb.ShowKind_SHOW_KIND_WORDS,
				Words: "The guards march you to the cells.", Cause: "site:statuses:marched-to-the-cells"})},
		"table_step": {sdk.FamilyAct,
			sdk.TableStepAct{By: alice, Table: "mess-hall-table", Step: tableplay.Step{
				Kind: tableplay.StepKept, Seat: "alice", Faces: []int{1, 3}, Kept: []int{3, 1, 3}, Done: true, Total: 1, Amount: 20, View: tableAfter()}},
			act(sessionpb.Family_FAMILY_ACT, &sessionpb.TableStepAct{By: aliceP, TableId: "mess-hall-table",
				Kind: sessionpb.TableStepKind_TABLE_STEP_KIND_KEPT, SeatMemberId: "alice", Faces: []int32{1, 3}, Kept: []int32{3, 1, 3},
				Done: true, Total: 1, AmountCopper: 20, Table: tableconv.GameTableToProto(tableAfter())})},
		"interact": {sdk.FamilyAct,
			sdk.InteractAct{Actor: alice, Prop: chest, Option: "to-chapel", Words: "You lift the grate.", Place: &cell,
				Beaten: &beatenTrue, Skill: "investigation", Roll: d20},
			act(sessionpb.Family_FAMILY_ACT, &sessionpb.InteractAct{Actor: aliceP, Prop: chestP, Option: "to-chapel", Words: "You lift the grate.",
				Place: cellP, Beaten: &beatenTrue, Skill: "investigation", Roll: d20P})},
		"death_save": {sdk.FamilyAct,
			sdk.DeathSaveAct{By: alice, Roll: d20, Outcome: "success", SuccessesAdded: 1, FailuresAdded: 0, Successes: 2, Failures: 1,
				SuccessesNeeded: 1, FailuresRemaining: 2, Stabilized: false, Dead: false, Recovered: true, HPRestored: 1, Continuation: "end_turn", PresentationID: "p"},
			act(sessionpb.Family_FAMILY_ACT, &sessionpb.DeathSaveAct{By: aliceP, Roll: d20P, Outcome: "success", SuccessesAdded: 1, Successes: 2, Failures: 1,
				SuccessesNeeded: 1, FailuresRemaining: 2, Recovered: true, HpRestored: 1, Continuation: "end_turn", PresentationId: "p"})},
		"loot": {sdk.FamilyAct, sdk.LootAct{By: alice, From: gate1},
			act(sessionpb.Family_FAMILY_ACT, &sessionpb.LootAct{By: aliceP, From: gate1P})},
		"hold": {sdk.FamilyAct, sdk.HoldAct{By: alice, Prop: chest},
			act(sessionpb.Family_FAMILY_ACT, &sessionpb.HoldAct{By: aliceP, Prop: chestP})},
		"drop": {sdk.FamilyAct, sdk.DropAct{By: alice, Prop: chest, Cell: cell},
			act(sessionpb.Family_FAMILY_ACT, &sessionpb.DropAct{By: aliceP, Prop: chestP, Cell: cellP})},
		"barred": {sdk.FamilyAct, sdk.BarredAct{Mover: alice, Barrier: gate1, Cell: &cell},
			act(sessionpb.Family_FAMILY_ACT, &sessionpb.BarredAct{Mover: aliceP, Barrier: gate1P, Cell: cellP})},
		"door": {sdk.FamilyAct, sdk.DoorAct{By: alice, Door: "gate", State: "unlocked", Roll: d20},
			act(sessionpb.Family_FAMILY_ACT, &sessionpb.DoorAct{By: aliceP, Door: "gate", State: "unlocked", Roll: d20P})},
		"equip": {sdk.FamilyAct, sdk.EquipAct{By: alice, Slot: "main_hand", Item: "longsword", Change: "draw"},
			act(sessionpb.Family_FAMILY_ACT, &sessionpb.EquipAct{By: aliceP, Slot: "main_hand", Item: "longsword", Change: "draw"})},
		"stay": {sdk.FamilyAct, sdk.StayAct{Member: gate1, Cause: "driven", Why: "no target"},
			act(sessionpb.Family_FAMILY_ACT, &sessionpb.StayAct{Member: gate1P, Cause: "driven", Why: "no target"})},
		"sneak": {sdk.FamilyAct, sdk.SneakAct{By: alice, Watcher: gate1, Roll: d20},
			act(sessionpb.Family_FAMILY_ACT, &sessionpb.SneakAct{By: aliceP, Watcher: gate1P, Roll: d20P})},
		"rest": {sdk.FamilyAct,
			sdk.RestAct{By: alice, Kind: "short", HitPointsRestored: 5, HitPoints: 12, HitDiceSpent: 1, HitDiceReturned: 0, HitDiceRemaining: 2,
				ResourcesRefilled: []string{"second-wind"}, Roll: d20},
			act(sessionpb.Family_FAMILY_ACT, &sessionpb.RestAct{By: aliceP, Kind: "short", HitPointsRestored: 5, HitPoints: 12, HitDiceSpent: 1, HitDiceRemaining: 2,
				ResourcesRefilled: []string{"second-wind"}, Roll: d20P})},
		"table_answer": {sdk.FamilyTableAnswer, ans, act(sessionpb.Family_FAMILY_TABLE_ANSWER, answerP())},
		"state": {sdk.FamilyState,
			sdk.StateChange{Party: alice, Change: sdk.StateExperience,
				Downed: &sdk.Downed{Kind: "creature"}, Stance: &sdk.StanceTurn{Between: []sdk.Party{guards, alice}, Stance: "hostile", Cause: "insult"},
				Concentration: &sdk.ConcentrationEnded{Spell: bless, Reason: "rest"},
				Condition:     &sdk.ConditionLifted{Ref: "dnd5e:conditions:blessed", Name: "Blessed", Giver: "alice", Link: "cast:1/application/0", Reason: "rest"},
				Experience:    []sdk.ExperienceGrant{{Character: "alice", Amount: 25, Total: 325}},
				Machine:       &sdk.MachineChange{From: "waiting", To: "marching", Reason: "the gate is fighting"},
			},
			act(sessionpb.Family_FAMILY_STATE, &sessionpb.StateChange{Party: aliceP, Change: sessionpb.StateKind_STATE_KIND_EXPERIENCE,
				Downed: &sessionpb.Downed{Kind: "creature"}, Stance: &sessionpb.StanceTurn{Between: []*sessionpb.Party{guardsP, aliceP}, Stance: "hostile", Cause: "insult"},
				Concentration: &sessionpb.ConcentrationEnded{Spell: blessP, Reason: "rest"},
				Condition:     &sessionpb.ConditionLifted{Ref: "dnd5e:conditions:blessed", Name: "Blessed", SourceId: "alice", Reason: "rest"},
				Experience:    []*sessionpb.ExperienceGrant{{Character: "alice", Amount: 25, Total: 325}},
				Machine:       &sessionpb.MachineChange{From: "waiting", To: "marching", Reason: "the gate is fighting"},
			})},
		"perception": {sdk.FamilyPerception, perceptionSDK(), act(sessionpb.Family_FAMILY_PERCEPTION, perceptionProto())},
		"clock": {sdk.FamilyClock,
			sdk.ClockEntry{Mark: sdk.ClockWindowOpened, Tick: 9,
				Turn:      &sdk.TurnPassed{Member: alice, Next: gate1},
				Fight:     &sdk.FightFormed{Order: []sdk.Party{alice, gate1}, Surprised: []sdk.Party{gate1}, Rolls: []sdk.InitiativeRoll{{Member: alice, Roll: d20}}},
				Dissolved: &sdk.FightDissolved{Members: []sdk.Party{alice}, Cause: "fled"},
				Member:    alice, Departure: &sdk.Departure{Member: alice, Holding: []string{"crown"}, Exit: "postern"},
				Arrival: &sdk.Arrival{ID: "guard-3", Kind: "creature", Cell: cell}, Ending: "escaped", Outcome: sdk.ResultFailure,
				Window: &sdk.WindowOpened{Member: alice, From: cell, To: spatial.Position{X: 4, Y: -2},
					Windows: []sdk.WindowOffer{{Audience: gate1, Reaction: oa}}},
				RollWindow: &sdk.RollWindowOpened{PresentationID: "p", Audience: alice, Offer: oa, Roll: d20},
				WakeCut:    &sdk.WakeCut{Matched: 40, Dropped: 8},
			},
			act(sessionpb.Family_FAMILY_CLOCK, &sessionpb.ClockEntry{Mark: sessionpb.ClockMark_CLOCK_MARK_WINDOW_OPENED, Tick: 9,
				Turn:      &sessionpb.TurnPassed{Member: aliceP, Next: gate1P},
				Fight:     &sessionpb.FightFormed{Order: []*sessionpb.Party{aliceP, gate1P}, Surprised: []*sessionpb.Party{gate1P}, Rolls: []*sessionpb.InitiativeRoll{{Member: aliceP, Roll: d20P}}},
				Dissolved: &sessionpb.FightDissolved{Members: []*sessionpb.Party{aliceP}, Cause: "fled"},
				Member:    aliceP, Departure: &sessionpb.Departure{Member: aliceP, Holding: []string{"crown"}, Exit: "postern"},
				Arrival: &sessionpb.Arrival{Id: "guard-3", Kind: "creature", Cell: cellP}, Ending: "escaped",
				Outcome: sessionpb.EndingResult_ENDING_RESULT_FAILURE,
				Window: &sessionpb.WindowOpened{Member: aliceP, From: cellP, To: &sessionpb.Position{X: 4, Y: -2},
					Windows: []*sessionpb.WindowOffer{{Audience: gate1P, Reaction: oaP}}},
				RollWindow: &sessionpb.RollWindowOpened{PresentationId: "p", Audience: aliceP, Offer: oaP, Roll: d20P},
				WakeCut:    &sessionpb.WakeCut{Matched: 40, Dropped: 8},
			})},
	}
}

func perceptionSDK() sdk.Perception {
	region := sdk.AtlasRegion{ID: "gatehouse", Name: "Gatehouse", Cells: []spatial.Position{cell}, Archetype: "castle", Lighting: sdk.Lighting{Intensity: 0.5},
		Ground: &sdk.RegionGround{BaseRef: "grass", Paint: []sdk.GroundPaint{{Ref: "dirt", Cells: []spatial.Position{cell}}}}}
	prop := sdk.AtlasProp{ID: "brazier", Holdable: true, Ref: "props:brazier", At: cell, BlocksMovement: true, BlocksLineOfSight: false, Facing: "north", Offset: [3]float64{0.1, -0.2, 0.3}}
	boundary := sdk.AtlasBoundary{From: cell, To: spatial.Position{X: 4, Y: -2}, BlocksMovement: true, BlocksLineOfSight: true, Height: 2}
	segment := sdk.AtlasSegment{From: sdk.AxialPointF{Q: 0.5, R: 1}, To: sdk.AxialPointF{Q: 1.5, R: 1}, Height: 1.5}
	doorway := sdk.AtlasDoorway{Door: "gate", From: cell, To: spatial.Position{X: 4, Y: -2}}
	opening := sdk.AtlasStructuralOpening{ID: "o1", Position: 2.5, Width: 4}
	wall := sdk.AtlasStructuralWall{ID: "w1", Ref: "walls:stone", From: sdk.FootprintPoint{X: 0, Y: 0}, To: sdk.FootprintPoint{X: 10, Y: 0},
		Height: 12, Thickness: 1, Elevation: 0.5, FootprintCells: []spatial.Position{cell}, Openings: []sdk.AtlasStructuralOpening{opening}}
	door := sdk.AtlasStructuralDoor{ID: "gate", Ref: "doors:oak", From: sdk.FootprintPoint{X: 1, Y: 0}, To: sdk.FootprintPoint{X: 5, Y: 0}, Height: 8, Thickness: 0.5, Elevation: 0}
	replace := sdk.StructuralWallOpeningsReplacement{WallID: "w1", Openings: []sdk.AtlasStructuralOpening{opening}}
	presentation := sdk.PropPresentation{ID: "brazier", Ref: "props:brazier", Origin: sdk.FootprintPoint{X: 2, Y: 3}, Elevation: 1, FacingDegrees: 90, HeightScale: 1.2,
		PointLight: &sdk.PropPointLight{Enabled: true, Offset: sdk.FootprintPoint{X: 0, Y: 1}, OffsetElevation: 2, Color: "#ffaa00", Intensity: 0.8, Range: 15},
		DoorID:     "gate", Label: "Brazier"}
	return sdk.Perception{
		Observer: alice, Sense: sdk.SenseCells,
		Sighted:   &sdk.SightChange{Gained: []string{"gate-1"}, Lost: []string{"gate-2"}, Changed: []string{"captain"}, KnowledgeChanged: true},
		Heard:     &sdk.Sound{Kind: "clang", Cell: cell, Hops: 3},
		Discovery: &sdk.DiscoveryCheck{Ability: "wis", Roll: d20},
		Revealed: &sdk.SecretRevealed{Concealment: "postern", Cells: []spatial.Position{cell}, Props: []sdk.AtlasProp{prop},
			Doors:   []sdk.RevealedDoor{{Door: "postern", State: "locked", Doorways: []sdk.AtlasDoorway{doorway}, Approaches: []sdk.DoorApproach{{Ability: "dex", Tool: "dnd5e:tools:thieves-tools", DC: 15}}}},
			Regions: []sdk.AtlasRegion{region}, Boundaries: []sdk.AtlasBoundary{boundary}, Segments: []sdk.AtlasSegment{segment}, Sealed: []spatial.Position{cell},
			StructuralWalls: []sdk.AtlasStructuralWall{wall}, StructuralDoors: []sdk.AtlasStructuralDoor{door},
			StructuralWallOpeningsReplacements: []sdk.StructuralWallOpeningsReplacement{replace}, PropPresentations: []sdk.PropPresentation{presentation}},
		Cells: &sdk.CellsLearned{Regions: []sdk.AtlasRegion{region}, Scenery: []spatial.Position{cell}, Props: []sdk.AtlasProp{prop},
			Boundaries: []sdk.AtlasBoundary{boundary}, Segments: []sdk.AtlasSegment{segment}, Sealed: []spatial.Position{cell},
			Doorways: []sdk.AtlasDoorway{doorway},
			Placed: []sdk.AtlasPlacedProp{{ID: "table", Placement: sdk.FootprintPlacement{Width: 3, Depth: 6, Origin: sdk.FootprintPoint{X: 1, Y: 2}, Facing: 45, LocalOffset: sdk.FootprintPoint{X: 0.5, Y: 0}},
				BlocksMovement: true, BlocksLineOfSight: false, Holdable: false, Cells: []spatial.Position{cell}}},
			Exits:           []sdk.AtlasExit{{ID: "postern", At: cell}},
			StructuralWalls: []sdk.AtlasStructuralWall{wall}, StructuralDoors: []sdk.AtlasStructuralDoor{door},
			StructuralWallOpeningsReplacements: []sdk.StructuralWallOpeningsReplacement{replace}, PropPresentations: []sdk.PropPresentation{presentation}},
	}
}

func perceptionProto() *sessionpb.Perception {
	cells := []*sessionpb.Position{cellP}
	region := &sessionpb.AtlasRegion{Id: "gatehouse", Name: "Gatehouse", Cells: cells, Archetype: "castle", Lighting: &sessionpb.Lighting{Intensity: 0.5},
		Ground: &sessionpb.RegionGround{BaseRef: "grass", Paint: []*sessionpb.GroundPaint{{Ref: "dirt", Cells: cells}}}}
	prop := &sessionpb.AtlasProp{Id: "brazier", Holdable: true, Ref: "props:brazier", At: cellP, BlocksMovement: true, Facing: "north", OffsetX: 0.1, OffsetY: -0.2, OffsetZ: 0.3}
	boundary := &sessionpb.AtlasBoundary{From: cellP, To: &sessionpb.Position{X: 4, Y: -2}, BlocksMovement: true, BlocksLineOfSight: true, Height: 2}
	segment := &sessionpb.AtlasSegment{From: &sessionpb.AxialPoint{Q: 0.5, R: 1}, To: &sessionpb.AxialPoint{Q: 1.5, R: 1}, Height: 1.5}
	doorway := &sessionpb.AtlasDoorway{Door: "gate", From: cellP, To: &sessionpb.Position{X: 4, Y: -2}}
	opening := &sessionpb.AtlasStructuralOpening{Id: "o1", Position: 2.5, Width: 4}
	wall := &sessionpb.AtlasStructuralWall{Id: "w1", Ref: "walls:stone", From: &sessionpb.FootprintPoint{}, To: &sessionpb.FootprintPoint{X: 10},
		Height: 12, Thickness: 1, Elevation: 0.5, FootprintCells: cells, Openings: []*sessionpb.AtlasStructuralOpening{opening}}
	door := &sessionpb.AtlasStructuralDoor{Id: "gate", Ref: "doors:oak", From: &sessionpb.FootprintPoint{X: 1}, To: &sessionpb.FootprintPoint{X: 5}, Height: 8, Thickness: 0.5}
	replace := &sessionpb.StructuralWallOpeningsReplacement{WallId: "w1", Openings: []*sessionpb.AtlasStructuralOpening{opening}}
	presentation := &sessionpb.PropPresentation{Id: "brazier", Ref: "props:brazier", Origin: &sessionpb.FootprintPoint{X: 2, Y: 3}, Elevation: 1, FacingDegrees: 90, HeightScale: 1.2,
		PointLight: &sessionpb.PropPointLight{Enabled: true, Offset: &sessionpb.FootprintPoint{Y: 1}, OffsetElevation: 2, Color: "#ffaa00", Intensity: 0.8, Range: 15},
		DoorId:     "gate", Label: "Brazier"}
	return &sessionpb.Perception{
		Observer: aliceP, Sense: sessionpb.Sense_SENSE_CELLS,
		Sighted:   &sessionpb.SightChange{Gained: []string{"gate-1"}, Lost: []string{"gate-2"}, Changed: []string{"captain"}, KnowledgeChanged: true},
		Heard:     &sessionpb.Sound{Kind: "clang", Cell: cellP, Hops: 3},
		Discovery: &sessionpb.DiscoveryCheck{Ability: "wis", Roll: d20P},
		Revealed: &sessionpb.SecretRevealed{Concealment: "postern", Cells: cells, Props: []*sessionpb.AtlasProp{prop},
			Doors: []*sessionpb.RevealedDoor{{Door: "postern", State: "locked", Doorways: []*sessionpb.AtlasDoorway{doorway},
				Approaches: []*sessionpb.DoorApproach{{Ability: "dex", Tool: "dnd5e:tools:thieves-tools", Dc: 15}}}},
			Regions: []*sessionpb.AtlasRegion{region}, Boundaries: []*sessionpb.AtlasBoundary{boundary}, Segments: []*sessionpb.AtlasSegment{segment}, Sealed: cells,
			StructuralWalls: []*sessionpb.AtlasStructuralWall{wall}, StructuralDoors: []*sessionpb.AtlasStructuralDoor{door},
			StructuralWallOpeningsReplacements: []*sessionpb.StructuralWallOpeningsReplacement{replace}, PropPresentations: []*sessionpb.PropPresentation{presentation}},
		Cells: &sessionpb.CellsLearned{Regions: []*sessionpb.AtlasRegion{region}, Scenery: cells, Props: []*sessionpb.AtlasProp{prop},
			Boundaries: []*sessionpb.AtlasBoundary{boundary}, Segments: []*sessionpb.AtlasSegment{segment}, Sealed: cells,
			Doorways: []*sessionpb.AtlasDoorway{doorway},
			Placed: []*sessionpb.AtlasPlacedProp{{Id: "table", Placement: &sessionpb.FootprintPlacement{Width: 3, Depth: 6, Origin: &sessionpb.FootprintPoint{X: 1, Y: 2}, Facing: 45, LocalOffset: &sessionpb.FootprintPoint{X: 0.5}},
				BlocksMovement: true, Cells: cells}},
			Exits:           []*sessionpb.AtlasExit{{Id: "postern", At: cellP}},
			StructuralWalls: []*sessionpb.AtlasStructuralWall{wall}, StructuralDoors: []*sessionpb.AtlasStructuralDoor{door},
			StructuralWallOpeningsReplacements: []*sessionpb.StructuralWallOpeningsReplacement{replace}, PropPresentations: []*sessionpb.PropPresentation{presentation}},
	}
}

// retiredBodies are the members of Act's body oneof the SDK no longer
// produces (rpg-project#934: `speak`, whose line and answer ride the Speech
// act and a standalone table answer; `arrest`, which the session no longer
// has with the old conversation, rpg-project#989). They stay on the wire,
// deprecated, and this build never sets them.
var retiredBodies = map[string]bool{"speak": true, "arrest": true}

// TestConvertEveryBody: every SDK body spells every one of its fields on the
// wire — a reaction's ReactionRef and a perception's geometry included — and
// the table covers every member of Act's body oneof, so a body added to the
// contract without a case here fails.
func (s *ConvertActSuite) TestConvertEveryBody() {
	cases := everyBody()
	oneof := (&sessionpb.Act{}).ProtoReflect().Descriptor().Oneofs().ByName("body")
	s.Require().NotNil(oneof)
	for i := 0; i < oneof.Fields().Len(); i++ {
		name := string(oneof.Fields().Get(i).Name())
		if retiredBodies[name] {
			s.NotContains(cases, name, "the retired body %q is never spelled", name)
			continue
		}
		s.Contains(cases, name, "the body %q has no conversion case", name)
	}
	s.Len(cases, oneof.Fields().Len()-len(retiredBodies), "a case names a body the contract does not have")

	for name, c := range cases {
		s.Run(name, func() {
			got, err := actToProto(sdk.Act{
				Session: "sess-1", ID: "id-9", At: 4, Act: "attack:id-1", Verb: "attack", Recipient: "alice",
				Segment: 1, Family: c.family, Body: c.body,
			})
			s.Require().NoError(err)
			s.True(proto.Equal(c.want, got), "want %v\n got %v", c.want, got)
		})
	}
}

// TestConvertAbsentPartiesStayAbsent: a zero party is an absent field, not a
// party with no kind.
func (s *ConvertActSuite) TestConvertAbsentPartiesStayAbsent() {
	got, err := actToProto(sdk.Act{ID: "id-1", Family: sdk.FamilyAct, Body: sdk.DoorAct{Door: "gate", State: "open"}})
	s.Require().NoError(err)
	s.Nil(got.GetDoor().GetBy())
	s.Nil(got.GetDoor().GetRoll())
}

// TestTableAnswerToProtoNeverSetsTheRetiredSayOrTo pins rpg-project#934:
// the words a pick said, and whom it said them to (rpg-project#923's `to`),
// ride the Speech act; a table answer carries who picked and never the
// retired `say` or `to`, which stay on the wire deprecated and unset.
func (s *ConvertActSuite) TestTableAnswerToProtoNeverSetsTheRetiredSayOrTo() {
	got, err := actToProto(sdk.Act{ID: "id-1", Family: sdk.FamilyTableAnswer, Body: answer()})
	s.Require().NoError(err)
	s.True(proto.Equal(gate1P, got.GetTableAnswer().GetWho()))
	fields := got.GetTableAnswer().ProtoReflect().Descriptor().Fields()
	for _, name := range []string{"say", "to"} {
		s.False(got.GetTableAnswer().ProtoReflect().Has(fields.ByName(protoreflect.Name(name))), "the retired %q is never set", name)
	}
}

// TestBarredToProtoCarriesBothShapes pins rpg-project#842 (R2): a step bump
// crosses with the refused cell and no door; a door bump crosses with its
// door and no cell, never a zero position standing in for one.
func (s *ConvertActSuite) TestBarredToProtoCarriesBothShapes() {
	refused := spatial.Position{X: -3, Y: 6}
	step, err := barredToProto(sdk.BarredAct{Mover: alice, Barrier: gate1, Cell: &refused})
	s.Require().NoError(err)
	s.True(proto.Equal(aliceP, step.GetMover()))
	s.True(proto.Equal(gate1P, step.GetBarrier()))
	s.True(proto.Equal(&sessionpb.Position{X: -3, Y: 6}, step.GetCell()), "the step crosses the cell it was refused into")
	s.Empty(step.GetDoor(), "a step names no door")

	door, err := barredToProto(sdk.BarredAct{Mover: alice, Barrier: gate1, Door: "the-mad-king/gate-wall-door", Verb: "open"})
	s.Require().NoError(err)
	s.True(proto.Equal(aliceP, door.GetMover()))
	s.True(proto.Equal(gate1P, door.GetBarrier()))
	s.Equal("the-mad-king/gate-wall-door", door.GetDoor(), "the door bump names its door")
	s.Nil(door.GetCell(), "a door bump carries no cell")
}

// TestWalkToProtoOrdinaryWalkLeavesForcedFalse proves absent/legacy remains a
// chosen walk: the canonical SDK zero value crosses without special casing
// (rpg-toolkit#2227).
func (s *ConvertActSuite) TestWalkToProtoOrdinaryWalkLeavesForcedFalse() {
	got, err := walkToProto(sdk.WalkAct{Mover: alice, Path: []sdk.WalkStep{{Cell: cell}}})
	s.Require().NoError(err)
	s.False(got.GetForced())
	s.Equal(sessionpb.MoveKind_MOVE_KIND_OWN, got.GetKind(), "an empty kind is own")
}

// TestWalkToProtoNamesEveryKind is the table over the three kinds
// (rpg-project#825): each crosses as its own enum, and forced is carried as
// the session set it, a mirror of displaced.
func (s *ConvertActSuite) TestWalkToProtoNamesEveryKind() {
	cases := []struct {
		kind   sdk.MoveKind
		want   sessionpb.MoveKind
		forced bool
	}{
		{sdk.MoveOwn, sessionpb.MoveKind_MOVE_KIND_OWN, false},
		{sdk.MoveCompelled, sessionpb.MoveKind_MOVE_KIND_COMPELLED, false},
		{sdk.MoveDisplaced, sessionpb.MoveKind_MOVE_KIND_DISPLACED, true},
	}
	for _, tc := range cases {
		s.Run(string(tc.kind), func() {
			got, err := walkToProto(sdk.WalkAct{Mover: alice, Path: []sdk.WalkStep{{Cell: cell}}, Kind: tc.kind, Forced: tc.forced})
			s.Require().NoError(err)
			s.Equal(tc.want, got.GetKind())
			s.Equal(tc.forced, got.GetForced())
		})
	}
}

// TestWalkToProtoRefusesAKindItCannotSpell: a kind this build has no enum
// for refuses rather than crossing as a zero that would read as unspecified.
func (s *ConvertActSuite) TestWalkToProtoRefusesAKindItCannotSpell() {
	_, err := walkToProto(sdk.WalkAct{Mover: alice, Path: []sdk.WalkStep{{Cell: cell}}, Kind: "sideways"})
	s.Require().ErrorIs(err, errUnknownValue)
}

// TestConvertUnknownValueRefuses: a closed-set value this build cannot spell
// refuses its act — id kept, no body — rather than sending a zero enum that
// would read as a real answer.
func (s *ConvertActSuite) TestConvertUnknownValueRefuses() {
	got, err := actToProto(sdk.Act{ID: "id-1", Act: "attack:id-1", Family: sdk.FamilyAct,
		Body: sdk.AttackAct{By: alice, To: gate1, Outcome: "grazed"}})
	s.Require().ErrorIs(err, errUnknownValue)
	s.True(got.GetRefused())
	s.Equal("id-1", got.GetId())
	s.Contains(got.GetRefusal(), "grazed")
	s.Nil(got.GetBody())

	got, err = actToProto(sdk.Act{ID: "id-2", Family: "roster", Body: sdk.ClockEntry{Mark: sdk.ClockTick}})
	s.Require().ErrorIs(err, errUnknownValue)
	s.True(got.GetRefused())
	s.Equal("id-2", got.GetId())
}

// TestConvertMachineStateChange (rpg-project#776): a creature's machine moving
// between states crosses as STATE_KIND_MACHINE with the state left, the state
// entered and the transition's reason, and nothing else set.
func (s *ConvertActSuite) TestConvertMachineStateChange() {
	got, err := actToProto(sdk.Act{ID: "id-1", Family: sdk.FamilyState, Body: sdk.StateChange{
		Party: gate1, Change: sdk.StateMachine,
		Machine: &sdk.MachineChange{From: "waiting", To: "marching", Reason: "the gate is fighting"},
	}})
	s.Require().NoError(err)
	want := &sessionpb.StateChange{Party: gate1P, Change: sessionpb.StateKind_STATE_KIND_MACHINE,
		Machine: &sessionpb.MachineChange{From: "waiting", To: "marching", Reason: "the gate is fighting"}}
	s.True(proto.Equal(want, got.GetState()), "want %v\n got %v", want, got.GetState())
}

// TestConvertWakeCut (rpg-project#776): a raise cut at its bound crosses as
// CLOCK_MARK_WAKE_CUT carrying the beats it matched and the beats it dropped.
func (s *ConvertActSuite) TestConvertWakeCut() {
	got, err := actToProto(sdk.Act{ID: "id-1", Family: sdk.FamilyClock, Body: sdk.ClockEntry{
		Mark: sdk.ClockWakeCut, Tick: 12, WakeCut: &sdk.WakeCut{Matched: 40, Dropped: 8},
	}})
	s.Require().NoError(err)
	want := &sessionpb.ClockEntry{Mark: sessionpb.ClockMark_CLOCK_MARK_WAKE_CUT, Tick: 12,
		WakeCut: &sessionpb.WakeCut{Matched: 40, Dropped: 8}}
	s.True(proto.Equal(want, got.GetClock()), "want %v\n got %v", want, got.GetClock())
}

// TestConvertUnknownStateAndClockMarkRefuse: a state kind or clock mark this
// build cannot spell still refuses its act, the machine and wake-cut entries
// in the tables notwithstanding.
func (s *ConvertActSuite) TestConvertUnknownStateAndClockMarkRefuse() {
	got, err := actToProto(sdk.Act{ID: "id-1", Family: sdk.FamilyState, Body: sdk.StateChange{
		Party: gate1, Change: "daydreaming", Machine: &sdk.MachineChange{From: "waiting", To: "marching"},
	}})
	s.Require().ErrorIs(err, errUnknownValue)
	s.True(got.GetRefused())
	s.Contains(got.GetRefusal(), "daydreaming")
	s.Nil(got.GetBody())

	got, err = actToProto(sdk.Act{ID: "id-2", Family: sdk.FamilyClock, Body: sdk.ClockEntry{
		Mark: "nap_cut", WakeCut: &sdk.WakeCut{Matched: 1, Dropped: 1},
	}})
	s.Require().ErrorIs(err, errUnknownValue)
	s.True(got.GetRefused())
	s.Contains(got.GetRefusal(), "nap_cut")
	s.Nil(got.GetBody())
}

// TestConvertEndedCarriesTheDeclaredResult (rpg-project#733): the ended entry
// carries the ending's declared result as given; an ending that declares none,
// as every run recorded before results existed, crosses as unspecified, and a
// result this build cannot spell refuses the act.
func (s *ConvertActSuite) TestConvertEndedCarriesTheDeclaredResult() {
	ended := func(ending string, result sdk.EndingResult) (*sessionpb.Act, error) {
		return actToProto(sdk.Act{ID: "id-1", Family: sdk.FamilyClock,
			Body: sdk.ClockEntry{Mark: sdk.ClockEnded, Ending: ending, Outcome: result}})
	}

	got, err := ended("captain-slain", sdk.ResultSuccess)
	s.Require().NoError(err)
	s.Equal("captain-slain", got.GetClock().GetEnding())
	s.Equal(sessionpb.EndingResult_ENDING_RESULT_SUCCESS, got.GetClock().GetOutcome())

	got, err = ended("captain-lives", sdk.ResultFailure)
	s.Require().NoError(err)
	s.Equal(sessionpb.EndingResult_ENDING_RESULT_FAILURE, got.GetClock().GetOutcome())

	got, err = ended("withdrawn", "")
	s.Require().NoError(err)
	s.Equal("withdrawn", got.GetClock().GetEnding())
	s.Equal(sessionpb.EndingResult_ENDING_RESULT_UNSPECIFIED, got.GetClock().GetOutcome())

	got, err = ended("captain-slain", "draw")
	s.Require().ErrorIs(err, errUnknownValue)
	s.True(got.GetRefused())
}

// TestConvertLegacyDamageComponent: a damage component persisted before roll
// traces reads its scalars into the same Roll.
func (s *ConvertActSuite) TestConvertLegacyDamageComponent() {
	got := damageRollToProto(sdk.DamageComponent{Source: "Longsword", Dice: "1d8", FinalRolls: []int{6}, FlatBonus: 3})
	s.True(proto.Equal(&sessionpb.Roll{
		Expression: "1d8+3", Dice: []int32{6}, Modifiers: []*sessionpb.RollModifier{{Source: "Longsword", Value: 3}}, Total: 9,
	}, got), "%v", got)
}

// TestConvertTracedDamageCarriesItsSource is rpg-project#643 A: a traced
// damage component's roll says which source rolled it. Divine Favor's 1d4
// rides a weapon swing; its term names the spell.
func (s *ConvertActSuite) TestConvertTracedDamageCarriesItsSource() {
	got := damageRollToProto(sdk.DamageComponent{
		Source: "spell", DamageType: sdk.DamageRadiant,
		Roll: sdk.RollComponent{
			Source: sdk.RollSource{Ref: "dnd5e:spells:divine-favor", Name: "Divine Favor", SourceID: "cleric"},
			Dice:   &sdk.DiceTrace{Notation: "1d4", DieSize: 4, OriginalRolls: []int{3}, FinalRolls: []int{3}, Subtotal: 3},
		},
	})
	s.True(proto.Equal(&sessionpb.Roll{
		Expression: "1d4", Dice: []int32{3}, Total: 3,
		Terms: []*sessionpb.RollDiceTerm{{
			Count: 1, DieSize: 4, Faces: []int32{3}, Rolled: []int32{3},
			SourceRef: "dnd5e:spells:divine-favor", SourceName: "Divine Favor", SourceId: "cleric",
		}},
	}, got), "%v", got)
}

// TestConvertDamageComponentSourceRef is rpg-project#643 C: a traced
// component's source_ref is its roll's source, not only the legacy scalar.
// A Great Weapon Fighting greatsword and its Strength modifier each name
// their source; the kept faces are the rerolled ones.
func (s *ConvertActSuite) TestConvertDamageComponentSourceRef() {
	out, err := attackToProto(sdk.AttackAct{
		Attack:  sdk.AttackRef{Ref: "dnd5e:weapons:greatsword", Name: "Greatsword", DamageType: sdk.DamageSlashing},
		Outcome: sdk.AttackHit, Damage: 12,
		DamageComponents: []sdk.DamageComponent{
			{Source: "weapon", DamageType: sdk.DamageSlashing, Roll: sdk.RollComponent{
				Source: sdk.RollSource{Ref: "dnd5e:weapons:greatsword", Name: "Greatsword"},
				Dice:   &sdk.DiceTrace{Notation: "2d6", DieSize: 6, OriginalRolls: []int{1, 5}, FinalRolls: []int{4, 5}, Subtotal: 9},
			}},
			{Source: "ability", DamageType: sdk.DamageSlashing, Roll: sdk.RollComponent{
				Source: sdk.RollSource{Ref: "dnd5e:abilities:str", Name: "Strength"}, Modifier: ip(3),
			}},
		},
	})
	s.Require().NoError(err)
	s.Require().Len(out.GetDamageComponents(), 2)
	weapon, ability := out.GetDamageComponents()[0], out.GetDamageComponents()[1]
	s.Equal("dnd5e:weapons:greatsword", weapon.GetSourceRef())
	s.Equal("dnd5e:abilities:str", ability.GetSourceRef())
	s.Require().Len(weapon.GetRoll().GetTerms(), 1)
	s.Equal([]int32{4, 5}, weapon.GetRoll().GetTerms()[0].GetFaces())
	s.Equal("Greatsword", weapon.GetRoll().GetTerms()[0].GetSourceName())
	s.Empty(ability.GetRoll().GetTerms(), "a flat modifier rolls no dice")

	// A legacy component keeps its own scalar.
	legacy, err := attackToProto(sdk.AttackAct{
		Attack: sdk.AttackRef{Ref: "dnd5e:weapons:spear"}, Outcome: sdk.AttackHit,
		DamageComponents: []sdk.DamageComponent{{Source: "Spear", SourceRef: "dnd5e:weapons:spear", DamageType: sdk.DamagePiercing}},
	})
	s.Require().NoError(err)
	s.Equal("dnd5e:weapons:spear", legacy.GetDamageComponents()[0].GetSourceRef())
}

// TestConvertUnknownResultDamageRefuses: an activation result naming a damage
// type this build cannot spell refuses its act rather than reading as none.
func (s *ConvertActSuite) TestConvertUnknownResultDamageRefuses() {
	got, err := actToProto(sdk.Act{ID: "id-3", Family: sdk.FamilyAct, Body: sdk.ActivateAct{
		By: alice, Results: []sdk.ActivationResult{{Kind: "damaged", DamageType: "sonic"}},
	}})
	s.Require().ErrorIs(err, errUnknownValue)
	s.True(got.GetRefused())
	s.Equal("id-3", got.GetId())
}

// TestConvertUnknownInfluenceRefuses: a roll's influence of a kind this build
// cannot spell refuses its act — the card never silently loses a source.
func (s *ConvertActSuite) TestConvertUnknownInfluenceRefuses() {
	got, err := actToProto(sdk.Act{ID: "id-4", Family: sdk.FamilyAct, Body: sdk.SneakAct{
		By: alice, Roll: &sdk.Roll{Total: 12, Influences: []sdk.RollInfluence{{Kind: "inspired", SourceRef: "x"}}},
	}})
	s.Require().ErrorIs(err, errUnknownValue)
	s.True(got.GetRefused())
	s.Equal("id-4", got.GetId())
}

// TestRollToProtoCarriesTheRerollRecord is rpg-project#643 B on the wire: a
// Great Weapon Fighting damage term keeps its pool as first rolled, its kept
// indices and its sourced reroll. Mutant: omitting rerolls fails it.
func (s *ConvertActSuite) TestRollToProtoCarriesTheRerollRecord() {
	got, err := rollToProto(&sdk.Roll{
		Expression: "2d6", Dice: []int{4, 5}, Total: 9,
		Terms: []sdk.RollDiceTerm{{
			Count: 2, DieSize: 6, Faces: []int{4, 5},
			SourceRef: "dnd5e:weapons:greatsword", SourceName: "Greatsword", SourceID: "fighter", SourceLabel: "weapon",
			Rolled: []int{1, 5}, KeptIndices: []int{0, 1},
			Rerolls: []sdk.RollReroll{{
				DieIndex: 0, Before: 1, After: 4,
				SourceRef: "dnd5e:fighting-styles:great-weapon-fighting", SourceName: "Great Weapon Fighting", SourceID: "fighter",
				SourceLabel: "fighting style",
			}},
		}},
	})
	s.Require().NoError(err)
	s.Require().Len(got.GetTerms(), 1)
	term := got.GetTerms()[0]
	s.Equal([]int32{1, 5}, term.GetRolled())
	s.Equal([]int32{0, 1}, term.GetKeptIndices())
	s.Equal([]int32{4, 5}, term.GetFaces())
	s.Equal("weapon", term.GetSourceLabel())
	s.Require().Len(term.GetRerolls(), 1)
	s.True(proto.Equal(&sessionpb.RollReroll{
		DieIndex: 0, Before: 1, After: 4,
		SourceRef: "dnd5e:fighting-styles:great-weapon-fighting", SourceName: "Great Weapon Fighting", SourceId: "fighter",
		SourceLabel: "fighting style",
	}, term.GetRerolls()[0]), "%v", term.GetRerolls()[0])
}

// TestTraceTermToProtoCarriesTheRerollRecord is the damage path's half of
// rpg-project#643 B: a Great Weapon Fighting greatsword component's raw
// trace spells the same term a folded roll does, with the pool as first
// rolled, its kept faces and the sourced reroll. Mutant: dropping the trace's
// rerolls fails it.
func (s *ConvertActSuite) TestTraceTermToProtoCarriesTheRerollRecord() {
	gwf := sdk.RollSource{Ref: "dnd5e:conditions:fighting_style_great_weapon_fighting", Name: "Great Weapon Fighting", SourceID: "fighter"}
	got := traceTermToProto(sdk.RollComponent{
		Source: sdk.RollSource{Ref: "dnd5e:weapons:greatsword", Name: "Greatsword", SourceID: "fighter"},
		Dice: &sdk.DiceTrace{
			Notation: "2d6", DieSize: 6, OriginalRolls: []int{1, 5}, FinalRolls: []int{4, 5}, Subtotal: 9,
			Rerolls: []sdk.DiceReroll{{DieIndex: 0, Before: 1, After: 4, Source: gwf}},
		},
	})
	s.True(proto.Equal(&sessionpb.RollDiceTerm{
		Count: 2, DieSize: 6, Faces: []int32{4, 5}, Rolled: []int32{1, 5},
		SourceRef: "dnd5e:weapons:greatsword", SourceName: "Greatsword", SourceId: "fighter",
		Rerolls: []*sessionpb.RollReroll{{
			DieIndex: 0, Before: 1, After: 4,
			SourceRef: "dnd5e:conditions:fighting_style_great_weapon_fighting", SourceName: "Great Weapon Fighting", SourceId: "fighter",
		}},
	}, got), "%v", got)
	s.Nil(traceTermToProto(sdk.RollComponent{Source: gwf}), "a component that rolled no dice has no term")
}

// TestSourceModifierToProtoCarriesItsRef is the damage path's half of
// rpg-project#643 D: a traced component's flat contribution names its source
// whole. Mutant: dropping the ref fails it.
func (s *ConvertActSuite) TestSourceModifierToProtoCarriesItsRef() {
	got := sourceModifierToProto(sdk.RollSource{Ref: "dnd5e:abilities:str", Name: "Strength", Label: "ability", SourceID: "fighter"}, 3)
	s.True(proto.Equal(&sessionpb.RollModifier{
		Source: "Strength", Value: 3, SourceRef: "dnd5e:abilities:str", SourceId: "fighter", SourceLabel: "ability",
	}, got), "%v", got)
}

// TestRollModifierToProtoCarriesItsRef is rpg-project#643 D on the wire:
// Second Wind's modifier names its source by ref, id and label, beside its
// name; an influence carries its label. Mutant: omitting source_ref fails it.
func (s *ConvertActSuite) TestRollModifierToProtoCarriesItsRef() {
	got, err := rollToProto(&sdk.Roll{
		Expression: "1d10+1", Total: 7,
		Modifiers: []sdk.RollModifier{{
			Source: "Fighter", Value: 1,
			SourceRef: "dnd5e:classes:fighter", SourceID: "fighter", SourceLabel: "Fighter level",
		}},
		Influences: []sdk.RollInfluence{{Kind: sdk.InfluenceAdvantage, SourceRef: "dnd5e:conditions:helped", Name: "Helped", SourceLabel: "help"}},
	})
	s.Require().NoError(err)
	s.Require().Len(got.GetModifiers(), 1)
	s.True(proto.Equal(&sessionpb.RollModifier{
		Source: "Fighter", Value: 1,
		SourceRef: "dnd5e:classes:fighter", SourceId: "fighter", SourceLabel: "Fighter level",
	}, got.GetModifiers()[0]), "%v", got.GetModifiers()[0])
	s.Require().Len(got.GetInfluences(), 1)
	s.Equal("help", got.GetInfluences()[0].GetSourceLabel())
}

// TestDamageRollCarriesTheRerollRecord is rpg-project#643 B on the damage
// path, the issue's own example: a Great Weapon Fighting greatsword's damage
// part says die 0 was rerolled from 1 to 4 and by whom, beside the pool as
// first rolled and the faces that counted. Mutant: dropping the trace's
// rerolls fails it.
func (s *ConvertActSuite) TestDamageRollCarriesTheRerollRecord() {
	got := damageRollToProto(sdk.DamageComponent{Source: "Greatsword", Roll: sdk.RollComponent{
		Source: sdk.RollSource{Ref: "dnd5e:weapons:greatsword", Name: "Greatsword", SourceID: "fighter"},
		Dice: &sdk.DiceTrace{
			Notation: "2d6", DieSize: 6, OriginalRolls: []int{1, 5}, FinalRolls: []int{4, 5}, Subtotal: 9,
			Rerolls: []sdk.DiceReroll{{DieIndex: 0, Before: 1, After: 4, Source: sdk.RollSource{
				Ref: "dnd5e:conditions:fighting_style_great_weapon_fighting", Name: "Great Weapon Fighting", SourceID: "fighter",
				Label: "fighting style",
			}}},
		},
	}})
	s.Equal("2d6", got.GetExpression())
	s.Equal([]int32{4, 5}, got.GetDice())
	s.Equal(int32(9), got.GetTotal())
	s.Require().Len(got.GetTerms(), 1)
	term := got.GetTerms()[0]
	s.Equal([]int32{1, 5}, term.GetRolled(), "the pool as first rolled")
	s.Equal([]int32{4, 5}, term.GetFaces(), "the faces that counted, after the reroll")
	s.Require().Len(term.GetRerolls(), 1)
	s.True(proto.Equal(&sessionpb.RollReroll{
		DieIndex: 0, Before: 1, After: 4,
		SourceRef: "dnd5e:conditions:fighting_style_great_weapon_fighting", SourceName: "Great Weapon Fighting", SourceId: "fighter",
		SourceLabel: "fighting style",
	}, term.GetRerolls()[0]), "%v", term.GetRerolls()[0])
}

// TestDamageModifierCarriesItsSource is rpg-project#643 D on the damage
// path: a damage part's flat contribution names its source whole. Mutant:
// dropping the modifier's ref fails it.
func (s *ConvertActSuite) TestDamageModifierCarriesItsSource() {
	got := damageRollToProto(sdk.DamageComponent{Source: "Strength", Roll: sdk.RollComponent{
		Source:   sdk.RollSource{Ref: "dnd5e:abilities:str", Name: "Strength", Label: "ability", SourceID: "fighter"},
		Modifier: ip(3),
	}})
	s.Require().Len(got.GetModifiers(), 1)
	s.True(proto.Equal(&sessionpb.RollModifier{
		Source: "Strength", Value: 3, SourceRef: "dnd5e:abilities:str", SourceId: "fighter", SourceLabel: "ability",
	}, got.GetModifiers()[0]), "%v", got.GetModifiers()[0])
	s.Equal("3", got.GetExpression())
}

// TestDamageTermCountsTheKeptFaces: a damage pool under a keep (Savage
// Attacker keeping the higher of [2, 6]) is one term counting only the kept
// face, with the pool and the kept index beside it (rpg-api#1129 review).
// Mutant: counting the rolled pool fails it.
func (s *ConvertActSuite) TestDamageTermCountsTheKeptFaces() {
	got := damageRollToProto(sdk.DamageComponent{Source: "Greatsword", Roll: sdk.RollComponent{
		Source: sdk.RollSource{Ref: "dnd5e:weapons:greatsword", Name: "Greatsword", SourceID: "fighter"},
		Dice:   &sdk.DiceTrace{Notation: "2d6", DieSize: 6, OriginalRolls: []int{2, 6}, FinalRolls: []int{2, 6}, KeptIndices: []int{1}, Subtotal: 6},
	}})
	s.Require().Len(got.GetTerms(), 1)
	term := got.GetTerms()[0]
	s.Equal(int32(1), term.GetCount())
	s.Equal([]int32{6}, term.GetFaces())
	s.Equal([]int32{2, 6}, term.GetRolled())
	s.Equal([]int32{1}, term.GetKeptIndices())
	s.Equal([]int32{6}, got.GetDice())
	s.Equal("1d6", got.GetExpression())
}

// TestDamageTermSubtracts: a subtracted damage pool is a subtracted term and
// takes from the total (rpg-api#1129 review). Mutant: forcing Subtract false
// fails it.
func (s *ConvertActSuite) TestDamageTermSubtracts() {
	got := damageRollToProto(sdk.DamageComponent{Source: "Bane", Roll: sdk.RollComponent{
		Source:       sdk.RollSource{Ref: "dnd5e:spells:bane", Name: "Bane", SourceID: "cultist"},
		Dice:         &sdk.DiceTrace{Notation: "d4", DieSize: 4, OriginalRolls: []int{3}, FinalRolls: []int{3}, Subtotal: 3},
		SubtractDice: true,
	}})
	s.Require().Len(got.GetTerms(), 1)
	s.True(got.GetTerms()[0].GetSubtract())
	s.Equal("-1d4", got.GetExpression())
	s.Equal(int32(-3), got.GetTotal())
}

// TestPerceptionMarksAFootprintDoorsCrossings pins rpg-project#852 on the act
// stream: a revealed footprint door's crossings and a room reveal's crossings
// arrive with crossing true; an edge door's doorways arrive false.
func (s *ConvertActSuite) TestPerceptionMarksAFootprintDoorsCrossings() {
	gate := sdk.AtlasDoorway{Door: "the-mad-king/gate-wall-door", From: spatial.Position{X: -3, Y: 7}, To: spatial.Position{X: -3, Y: 6}, Crossing: true}
	edge := sdk.AtlasDoorway{Door: "postern", From: cell, To: spatial.Position{X: 4, Y: -2}}
	got, err := perceptionToProto(sdk.Perception{
		Observer: alice, Sense: sdk.SenseCells,
		Revealed: &sdk.SecretRevealed{Concealment: "gate", Doors: []sdk.RevealedDoor{
			{Door: gate.Door, State: "closed", Doorways: []sdk.AtlasDoorway{gate}},
			{Door: edge.Door, State: "locked", Doorways: []sdk.AtlasDoorway{edge}},
		}},
		Cells: &sdk.CellsLearned{Doorways: []sdk.AtlasDoorway{gate, edge}},
	})
	s.Require().NoError(err)

	doors := got.GetRevealed().GetDoors()
	s.Require().Len(doors, 2)
	s.Require().Len(doors[0].GetDoorways(), 1)
	s.True(doors[0].GetDoorways()[0].GetCrossing(), "a revealed footprint door's crossing")
	s.Require().Len(doors[1].GetDoorways(), 1)
	s.False(doors[1].GetDoorways()[0].GetCrossing(), "a revealed edge door's doorway")

	room := got.GetCells().GetDoorways()
	s.Require().Len(room, 2)
	s.True(room[0].GetCrossing(), "a room reveal's footprint crossing")
	s.False(room[1].GetCrossing(), "a room reveal's edge doorway")
}

// TestTableAnswerToProtoStrippedPickIsOnlyWho pins rpg-project#948: a pick
// sent to a watcher who caught no words -- no die, no candidates, no word,
// no temperament -- crosses as a table answer naming who answered (and the
// activity cue when there is one) with every other field absent, never a
// zero roll that reads as "rolled 0".
func (s *ConvertActSuite) TestTableAnswerToProtoStrippedPickIsOnlyWho() {
	got, err := actToProto(sdk.Act{ID: "id-1", Act: "speak:line-1", Verb: "speak", Family: sdk.FamilyTableAnswer,
		Body: sdk.TableAnswer{Who: gate1}})
	s.Require().NoError(err)
	s.True(proto.Equal(&sessionpb.TableAnswer{Who: gate1P}, got.GetTableAnswer()), "only who: %v", got.GetTableAnswer())
	s.Nil(got.GetTableAnswer().GetRoll(), "no roll, not a zero roll")
	s.Empty(got.GetTableAnswer().GetCandidates())

	cue := &sdk.ActivityCue{Ref: "dnd5e:activities:thoughtful", Cycles: 2}
	got, err = actToProto(sdk.Act{ID: "id-2", Act: "speak:line-1", Verb: "speak", Family: sdk.FamilyTableAnswer,
		Body: sdk.TableAnswer{Who: gate1, Activity: cue}})
	s.Require().NoError(err)
	s.True(proto.Equal(&sessionpb.TableAnswer{Who: gate1P, Activity: &sessionpb.ActivityCue{Ref: cue.Ref, Cycles: cue.Cycles}},
		got.GetTableAnswer()), "who and the cue: %v", got.GetTableAnswer())
}

// TestRelocateToProtoKeepsAnAbsentEndAbsent pins rpg-project#925: a
// recipient who saw only one end of a relocation is sent only that end; the
// other crosses absent, never as the cell (0,0). An end this build cannot
// spell refuses the act.
func (s *ConvertActSuite) TestRelocateToProtoKeepsAnAbsentEndAbsent() {
	left, err := actToProto(sdk.Act{ID: "id-1", Family: sdk.FamilyAct, Body: sdk.RelocateAct{Mover: alice, From: &cell, End: sdk.RelocateLeft}})
	s.Require().NoError(err)
	s.True(proto.Equal(cellP, left.GetRelocate().GetFrom()))
	s.Nil(left.GetRelocate().GetTo(), "the arriving was not seen")
	s.Equal(sessionpb.RelocateEnd_RELOCATE_END_LEFT, left.GetRelocate().GetEnd())

	arrived, err := actToProto(sdk.Act{ID: "id-2", Family: sdk.FamilyAct, Body: sdk.RelocateAct{Mover: alice, To: &cell, End: sdk.RelocateArrived}})
	s.Require().NoError(err)
	s.Nil(arrived.GetRelocate().GetFrom(), "the leaving was not seen")
	s.True(proto.Equal(cellP, arrived.GetRelocate().GetTo()))

	refused, err := actToProto(sdk.Act{ID: "id-3", Family: sdk.FamilyAct, Body: sdk.RelocateAct{Mover: alice, End: "teleported"}})
	s.Require().ErrorIs(err, errUnknownValue)
	s.True(refused.GetRefused())
}

// TestShowToProtoSpellsEachKind pins rpg-project#989 slice 6f: each of the
// three things a member's screen is shown crosses as its own kind, the fades
// carrying no words, and a kind this build cannot spell refuses the act
// (never UNSPECIFIED).
func (s *ConvertActSuite) TestShowToProtoSpellsEachKind() {
	const cause = "site:statuses:marched-to-the-cells"
	for _, c := range []struct {
		kind  sdk.ShowKind
		words string
		want  sessionpb.ShowKind
	}{
		{sdk.ShowFadeOut, "", sessionpb.ShowKind_SHOW_KIND_FADE_OUT},
		{sdk.ShowWords, "The guards march you to the cells.", sessionpb.ShowKind_SHOW_KIND_WORDS},
		{sdk.ShowFadeIn, "", sessionpb.ShowKind_SHOW_KIND_FADE_IN},
	} {
		got, err := actToProto(sdk.Act{ID: "id-1", Family: sdk.FamilyAct, Body: sdk.ShowAct{Member: alice, Show: c.kind, Words: c.words, Cause: cause}})
		s.Require().NoError(err, string(c.kind))
		s.Equal(c.want, got.GetShow().GetShow(), string(c.kind))
		s.Equal(c.words, got.GetShow().GetWords(), string(c.kind))
		s.Equal(cause, got.GetShow().GetCause(), string(c.kind))
		s.True(proto.Equal(aliceP, got.GetShow().GetMember()), string(c.kind))
	}

	refused, err := actToProto(sdk.Act{ID: "id-2", Family: sdk.FamilyAct, Body: sdk.ShowAct{Member: alice, Show: "blink", Cause: cause}})
	s.Require().ErrorIs(err, errUnknownValue)
	s.True(refused.GetRefused())
}

// tableAfter is the whole table a step carries: a hand open, alice active.
func tableAfter() tableplay.View {
	return tableplay.View{
		ID: "mess-hall-table", Name: "The mess hall table",
		Game:   tableplay.Game{ID: "ladys-favor", Name: "Lady's Favor", Slots: []string{"Wish", "Wager", "Leap", "Favor", "Fortune"}},
		Facts:  &tableplay.GameFacts{Dice: 5, Sides: 6, KeepAtLeast: 1, FaceScores: []int{1, 2, 0, 4, 5, 6}, LowWins: true},
		Stake:  20,
		Seats:  []tableplay.SeatView{{Member: "gate-1", Guard: true, Purse: 280}, {Member: "alice"}},
		Button: "gate-1",
		Hand: &tableplay.HandView{Pot: 40, Active: "alice", Seats: []tableplay.HandSeatView{
			{Member: "gate-1", Kept: []int{3, 1, 1, 3, 3}, Done: true, Total: 2},
			{Member: "alice", Kept: []int{3, 1, 3}, Rolled: []int{6, 5}, Total: 1},
		}},
	}
}

// TestACalledOffStepsActNamesTheWorldAndConvertsCleanly: a hand called off (a
// fight at the table, nobody at it) is the world's doing. The record row is
// decoded by the session's own decode, so the act has By = the world with no
// member id, and it crosses as a PARTY_KIND_WORLD party with no id, the act
// refused never and a seat never named. Its mutant: dropping the world row of
// partyKindToProto refuses the act on the NoError line.
func (s *ConvertActSuite) TestACalledOffStepsActNamesTheWorldAndConvertsCleanly() {
	fields := json.RawMessage(`{"beat":"table_step","actor":"alice","table":"mess-hall-table","step":"called_off","data":{"kind":"called_off","seat":"alice"}}`)
	body, err := sdk.TableStepOfRecord(fields)
	s.Require().NoError(err)
	s.Require().Equal(sdk.Party{Kind: sdk.PartyWorld}, body.By, "the session says the world did it")

	got, err := actToProto(sdk.Act{ID: "id-1", Family: sdk.FamilyAct, Body: body})
	s.Require().NoError(err, "a world party at a table step is spelled, not refused")
	step := got.GetTableStep()
	s.Require().NotNil(step)
	s.Equal(sessionpb.TableStepKind_TABLE_STEP_KIND_CALLED_OFF, step.GetKind())
	s.Equal(sessionpb.PartyKind_PARTY_KIND_WORLD, step.GetBy().GetKind())
	s.Empty(step.GetBy().GetId(), "no member id: the first seat is not handed to readers as the doer")
}

// TestTableStepToProtoSpellsEachKind pins rpg-project#1458: each of the
// fourteen steps at a game table crosses as its own kind with every part and
// the whole table after it, and a kind this build cannot spell refuses the
// act (never UNSPECIFIED).
func (s *ConvertActSuite) TestTableStepToProtoSpellsEachKind() {
	view := tableAfter()
	step := func(kind tableplay.StepKind) sdk.TableStepAct {
		return sdk.TableStepAct{By: alice, Table: "mess-hall-table", Step: tableplay.Step{
			Kind: kind, Seat: "alice", Faces: []int{1, 3}, Kept: []int{3, 1, 3}, Done: true, Total: 1, Amount: 20, View: view}}
	}
	kinds := map[tableplay.StepKind]sessionpb.TableStepKind{
		tableplay.StepSat:           sessionpb.TableStepKind_TABLE_STEP_KIND_SAT,
		tableplay.StepLeft:          sessionpb.TableStepKind_TABLE_STEP_KIND_LEFT,
		tableplay.StepSatOut:        sessionpb.TableStepKind_TABLE_STEP_KIND_SAT_OUT,
		tableplay.StepSatIn:         sessionpb.TableStepKind_TABLE_STEP_KIND_SAT_IN,
		tableplay.StepDealt:         sessionpb.TableStepKind_TABLE_STEP_KIND_DEALT,
		tableplay.StepTurn:          sessionpb.TableStepKind_TABLE_STEP_KIND_TURN,
		tableplay.StepRolled:        sessionpb.TableStepKind_TABLE_STEP_KIND_ROLLED,
		tableplay.StepKept:          sessionpb.TableStepKind_TABLE_STEP_KIND_KEPT,
		tableplay.StepFolded:        sessionpb.TableStepKind_TABLE_STEP_KIND_FOLDED,
		tableplay.StepPaid:          sessionpb.TableStepKind_TABLE_STEP_KIND_PAID,
		tableplay.StepSettled:       sessionpb.TableStepKind_TABLE_STEP_KIND_SETTLED,
		tableplay.StepVoided:        sessionpb.TableStepKind_TABLE_STEP_KIND_VOIDED,
		tableplay.StepButton:        sessionpb.TableStepKind_TABLE_STEP_KIND_BUTTON,
		tableplay.StepGroupResolved: sessionpb.TableStepKind_TABLE_STEP_KIND_GROUP_RESOLVED,
	}
	s.Require().Len(kinds, 14)
	for kind, want := range kinds {
		got, err := actToProto(sdk.Act{ID: "id-1", Family: sdk.FamilyAct, Body: step(kind)})
		s.Require().NoError(err, string(kind))
		body := got.GetTableStep()
		s.Require().NotNil(body, string(kind))
		s.Equal(want, body.GetKind(), string(kind))
		s.True(proto.Equal(aliceP, body.GetBy()), string(kind))
		s.Equal("mess-hall-table", body.GetTableId(), string(kind))
		s.Equal("alice", body.GetSeatMemberId(), string(kind))
		s.Equal([]int32{1, 3}, body.GetFaces(), string(kind))
		s.Equal([]int32{3, 1, 3}, body.GetKept(), string(kind))
		s.True(body.GetDone(), string(kind))
		s.Equal(int32(1), body.GetTotal(), string(kind))
		s.Equal(int32(20), body.GetAmountCopper(), string(kind))
		s.True(proto.Equal(tableconv.GameTableToProto(view), body.GetTable()), string(kind))
	}

	// A kind the API has no row for -- one the toolkit added, or an invented
	// one -- is spelled UNSPECIFIED with the rest of the step intact, never
	// refused: a toolkit pin must not break a story.
	for _, unknown := range []tableplay.StepKind{tableplay.StepStatusRefused, "cheated"} {
		got, err := actToProto(sdk.Act{ID: "id-2", Family: sdk.FamilyAct, Body: step(unknown)})
		s.Require().NoError(err, string(unknown))
		s.False(got.GetRefused(), string(unknown))
		body := got.GetTableStep()
		s.Require().NotNil(body, "%s keeps its body", unknown)
		s.Equal(sessionpb.TableStepKind_TABLE_STEP_KIND_UNSPECIFIED, body.GetKind(), string(unknown))
		s.Equal("mess-hall-table", body.GetTableId(), string(unknown))
		s.Equal("alice", body.GetSeatMemberId(), string(unknown))
		s.Equal([]int32{1, 3}, body.GetFaces(), string(unknown))
	}
}

var beatenTrue = true

// TestInteractToProtoKeepsAbsentPartsAbsent pins rpg-project#959: a watcher
// who saw the deed and not where, or no check, is sent no place, beaten,
// skill or roll -- never the cell (0,0) or a false.
func (s *ConvertActSuite) TestInteractToProtoKeepsAbsentPartsAbsent() {
	got, err := actToProto(sdk.Act{ID: "id-1", Family: sdk.FamilyAct, Body: sdk.InteractAct{Actor: alice, Prop: chest, Words: "She lifts the grate."}})
	s.Require().NoError(err)
	in := got.GetInteract()
	s.Nil(in.GetPlace(), "no place")
	s.Nil(in.Beaten, "no verdict")
	s.Empty(in.GetSkill())
	s.Nil(in.GetRoll())
	s.Empty(in.GetOption(), "a watcher is not told which option")
}

func (s *ConvertActSuite) TestClockToProto_AFightWithNoRollsCarriesNone() {
	got, err := clockToProto(sdk.ClockEntry{Mark: sdk.ClockFightFormed, Fight: &sdk.FightFormed{Order: []sdk.Party{alice, gate1}}})
	s.Require().NoError(err)
	s.Len(got.GetFight().GetOrder(), 2)
	s.Empty(got.GetFight().GetRolls())
}

func (s *ConvertActSuite) TestClockToProto_AFightJoinCarriesItsRoll() {
	got, err := clockToProto(sdk.ClockEntry{Mark: sdk.ClockFightJoined, Joined: &sdk.FightJoined{
		Member: alice, Roll: &sdk.InitiativeRoll{Member: alice, Roll: d20}, Round: 3, FirstRound: 4,
	}})
	s.Require().NoError(err)
	s.Equal(sessionpb.ClockMark_CLOCK_MARK_FIGHT_JOINED, got.GetMark())
	j := got.GetFightJoined()
	s.Require().NotNil(j)
	s.Equal(aliceP.GetId(), j.GetMember().GetId())
	s.Equal(aliceP.GetKind(), j.GetMember().GetKind())
	s.Equal(int32(3), j.GetRound())
	s.Equal(int32(4), j.GetFirstRound())
	s.Require().NotNil(j.GetRoll())
	s.Equal(aliceP.GetId(), j.GetRoll().GetMember().GetId())
	s.Equal(d20P, j.GetRoll().GetRoll())
}

func (s *ConvertActSuite) TestClockToProto_APlacedFightJoinCarriesNoRoll() {
	got, err := clockToProto(sdk.ClockEntry{Mark: sdk.ClockFightJoined, Joined: &sdk.FightJoined{Member: alice, Round: 3, FirstRound: 4}})
	s.Require().NoError(err)
	j := got.GetFightJoined()
	s.Require().NotNil(j)
	s.Nil(j.GetRoll())
	s.Equal(int32(3), j.GetRound())
	s.Equal(int32(4), j.GetFirstRound())
}

// tableUnderCup is the table as another seat sees it while alice's roll is
// under the cup: a cup is down, and no faces.
func tableUnderCup() tableplay.View {
	v := tableAfter()
	v.Game.RollBeatSeconds = 3
	v.Hand.Seats[1] = tableplay.HandSeatView{Member: "alice", Kept: []int{3, 1, 3}, UnderCup: true, Total: 1}
	return v
}

// TestTableStepsOfTheCupConvert: a cupped step carries the cup and no faces,
// a shown step carries the faces and whether it was slow (rpg-project#1523).
func (s *ConvertActSuite) TestTableStepsOfTheCupConvert() {
	for name, c := range map[string]struct {
		step tableplay.Step
		want *sessionpb.TableStepAct
	}{
		"cupped": {
			tableplay.Step{Kind: tableplay.StepCupped, Seat: "alice", View: tableUnderCup()},
			&sessionpb.TableStepAct{
				Kind: sessionpb.TableStepKind_TABLE_STEP_KIND_CUPPED, SeatMemberId: "alice",
				Table: tableconv.GameTableToProto(tableUnderCup()),
			},
		},
		"shown, slow": {
			tableplay.Step{Kind: tableplay.StepShown, Seat: "alice", Faces: []int{6, 5}, Slow: true, View: tableAfter()},
			&sessionpb.TableStepAct{
				Kind: sessionpb.TableStepKind_TABLE_STEP_KIND_SHOWN, SeatMemberId: "alice", Faces: []int32{6, 5}, Slow: true,
				Table: tableconv.GameTableToProto(tableAfter()),
			},
		},
		"watched": {
			tableplay.Step{Kind: tableplay.StepWatched, Seat: "alice", Total: 14, View: tableAfter()},
			&sessionpb.TableStepAct{
				Kind: sessionpb.TableStepKind_TABLE_STEP_KIND_WATCHED, SeatMemberId: "alice", Total: 14,
				Table: tableconv.GameTableToProto(tableAfter()),
			},
		},
		"turned": {
			tableplay.Step{Kind: tableplay.StepTurned, Seat: "alice", From: 6, To: 1, Die: 3, View: tableAfter()},
			&sessionpb.TableStepAct{
				Kind: sessionpb.TableStepKind_TABLE_STEP_KIND_TURNED, SeatMemberId: "alice", FromFace: 6, ToFace: 1, Die: 3,
				Table: tableconv.GameTableToProto(tableAfter()),
			},
		},
		"spotted": {
			tableplay.Step{Kind: tableplay.StepSpotted, Seat: "alice", Spotter: "gate-1", View: tableAfter()},
			&sessionpb.TableStepAct{
				Kind: sessionpb.TableStepKind_TABLE_STEP_KIND_SPOTTED, SeatMemberId: "alice", SpotterMemberId: "gate-1",
				Table: tableconv.GameTableToProto(tableAfter()),
			},
		},
		"shown, in time": {
			tableplay.Step{Kind: tableplay.StepShown, Seat: "alice", Faces: []int{6, 5}, View: tableAfter()},
			&sessionpb.TableStepAct{
				Kind: sessionpb.TableStepKind_TABLE_STEP_KIND_SHOWN, SeatMemberId: "alice", Faces: []int32{6, 5},
				Table: tableconv.GameTableToProto(tableAfter()),
			},
		},
	} {
		s.Run(name, func() {
			got, err := tableStepToProto(sdk.TableStepAct{By: alice, Table: "mess-hall-table", Step: c.step})
			s.Require().NoError(err)
			c.want.By, c.want.TableId = aliceP, "mess-hall-table"
			s.True(proto.Equal(c.want, got), "got %v", got)
		})
	}
}

// TestAWatchedOrTurnedStepCarriesItsRollThroughTheSharedConverter: the roll
// the session built is spelled by the one roll converter; the api decodes no
// calculation, and a step with no roll carries none.
func (s *ConvertActSuite) TestAWatchedOrTurnedStepCarriesItsRollThroughTheSharedConverter() {
	watch := &sdk.Roll{Expression: "1d20+3", Dice: []int{14}, Total: 17}
	got, err := tableStepToProto(sdk.TableStepAct{
		By: alice, Table: "mess-hall-table", Roll: watch,
		Step: tableplay.Step{Kind: tableplay.StepWatched, Seat: "alice", Total: 17, View: tableAfter()},
	})
	s.Require().NoError(err)
	s.Require().NotNil(got.GetRoll())
	s.Equal("1d20+3", got.GetRoll().GetExpression())
	s.Equal([]int32{14}, got.GetRoll().GetDice())
	s.Equal(int32(17), got.GetRoll().GetTotal())

	none, err := tableStepToProto(sdk.TableStepAct{
		By: alice, Table: "mess-hall-table",
		Step: tableplay.Step{Kind: tableplay.StepSpotted, Seat: "alice", Spotter: "gate-1", View: tableAfter()},
	})
	s.Require().NoError(err)
	s.Nil(none.GetRoll())
}

// engineScores is what the engine writes on a compared step.
func engineScores() ([]tableplay.SeatScore, []string) {
	return []tableplay.SeatScore{{Member: "bob", Score: 21, Source: "watch"}}, []string{"bob"}
}

// TestOnlyAComparedStepCarriesScoresAndBeatenSeats: a step of any other kind
// that happens to carry engine scores (forced here) converts with both empty,
// on either path; and the compare itself carries them only on the record path.
func (s *ConvertActSuite) TestOnlyAComparedStepCarriesScoresAndBeatenSeats() {
	scores, beaten := engineScores()
	for _, kind := range []tableplay.StepKind{
		tableplay.StepShown, tableplay.StepSpotted, tableplay.StepTurned, tableplay.StepFined, tableplay.StepKept,
	} {
		step := tableplay.Step{Kind: kind, Seat: "alice", Scores: scores, Beaten: beaten, View: tableAfter()}
		for name, spell := range map[string]func(sdk.TableStepAct) (*sessionpb.TableStepAct, error){
			"the player's path": tableStepToProto,
			"the record path":   func(b sdk.TableStepAct) (*sessionpb.TableStepAct, error) { return spellTableStep(b, onTheRecordPath) },
		} {
			got, err := spell(sdk.TableStepAct{By: alice, Table: "mess-hall-table", Step: step})
			s.Require().NoError(err, "%s %s", name, kind)
			s.Empty(got.GetScores(), "%s %s carries no scores", name, kind)
			s.Empty(got.GetBeatenMemberIds(), "%s %s carries no beaten seats", name, kind)
		}
	}
	compare := tableplay.Step{Kind: tableplay.StepCompared, Seat: "alice", Total: 12, Scores: scores, Beaten: beaten, View: tableAfter()}
	got, err := spellTableStep(sdk.TableStepAct{By: alice, Table: "mess-hall-table", Step: compare}, onTheRecordPath)
	s.Require().NoError(err)
	s.Len(got.GetScores(), 1, "the compare, on the record path, carries them")
	s.Equal([]string{"bob"}, got.GetBeatenMemberIds())
}

// TestOnlyTheRecordPathMaySpellACompare: the act path's converter refuses a
// compared step, and an act holding one goes out refused with no body.
func (s *ConvertActSuite) TestOnlyTheRecordPathMaySpellACompare() {
	scores, beaten := engineScores()
	step := tableplay.Step{Kind: tableplay.StepCompared, Seat: "alice", Total: 12, Scores: scores, Beaten: beaten, View: tableAfter()}
	got, err := tableStepToProto(sdk.TableStepAct{By: alice, Table: "mess-hall-table", Step: step})
	s.Require().ErrorIs(err, errCompareOffTheRecord)
	s.Nil(got)

	out, err := actToProto(sdk.Act{ID: "id-1", Family: sdk.FamilyAct, Body: sdk.TableStepAct{By: alice, Table: "mess-hall-table", Step: step}})
	s.Require().ErrorIs(err, errCompareOffTheRecord)
	s.True(out.GetRefused())
	s.Nil(out.GetBody())
}

// TestAnUnspecifiedStepCarriesNoKindGatedParts: a step of a kind the API has
// no row for carries none of the parts gated on a kind (compare's scores and
// beaten, fined's payee, spotted's shareable), even when the toolkit's step
// holds them. Mutant: gating those parts on anything but the mapped kind.
func (s *ConvertActSuite) TestAnUnspecifiedStepCarriesNoKindGatedParts() {
	for _, kind := range []tableplay.StepKind{tableplay.StepStatusRefused, "cheated"} {
		got, err := actToProto(sdk.Act{ID: "id-1", Family: sdk.FamilyAct, Body: sdk.TableStepAct{By: alice, Table: "t", Step: tableplay.Step{
			Kind: kind, Seat: "alice", Payee: "pot", Shareable: true,
			Scores: []tableplay.SeatScore{{Member: "bob", Score: 9, Source: "x"}}, Beaten: []string{"bob"},
		}}})
		s.Require().NoError(err, string(kind))
		body := got.GetTableStep()
		s.Require().NotNil(body, string(kind))
		s.Equal(sessionpb.TableStepKind_TABLE_STEP_KIND_UNSPECIFIED, body.GetKind(), string(kind))
		s.Empty(body.GetScores(), string(kind))
		s.Empty(body.GetBeatenMemberIds(), string(kind))
		s.Empty(body.GetPayee(), string(kind))
		s.False(body.GetShareable(), string(kind))
	}
}

type countingHandler struct {
	mu *sync.Mutex
	n  *int
}

func (countingHandler) Enabled(context.Context, slog.Level) bool { return true }
func (h countingHandler) Handle(context.Context, slog.Record) error {
	h.mu.Lock()
	*h.n++
	h.mu.Unlock()
	return nil
}
func (h countingHandler) WithAttrs([]slog.Attr) slog.Handler { return h }
func (h countingHandler) WithGroup(string) slog.Handler      { return h }

// TestAnUnknownStepKindIsWarnedOncePerKind: two conversions of the same unknown
// kind log once; a different unknown kind logs again.
func (s *ConvertActSuite) TestAnUnknownStepKindIsWarnedOncePerKind() {
	var mu sync.Mutex
	n := 0
	prev := slog.Default()
	slog.SetDefault(slog.New(countingHandler{mu: &mu, n: &n}))
	defer slog.SetDefault(prev)
	convert := func(kind tableplay.StepKind) {
		_, err := actToProto(sdk.Act{ID: "id-1", Family: sdk.FamilyAct, Body: sdk.TableStepAct{By: alice, Table: "t", Step: tableplay.Step{Kind: kind}}})
		s.Require().NoError(err)
	}
	convert("warned-once-kind")
	convert("warned-once-kind")
	s.Equal(1, n, "the same unknown kind logs once")
	convert("another-warned-kind")
	s.Equal(2, n, "a different unknown kind logs again")
}
