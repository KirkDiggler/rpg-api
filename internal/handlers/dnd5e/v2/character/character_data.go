package character

// character_data.go is a pure field-for-field wire mapper for the detached
// owner-private character View. Rules and display composition remain in the
// toolkit's EquipmentView and StatusView.

import (
	"fmt"

	"github.com/KirkDiggler/rpg-toolkit/core"
	coreResources "github.com/KirkDiggler/rpg-toolkit/core/resources"
	tkcharacter "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/character"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/combat"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/currency"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/equipment"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
	encounterv2pb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/v1alpha2/encounter"
	"github.com/KirkDiggler/rpg-api/internal/converters/assetref"
	orchcharacter "github.com/KirkDiggler/rpg-api/internal/orchestrators/character"
)

const (
	refModuleDnd5e = assetref.Module
	refTypeClass   = "class"
	refTypeRace    = "race"

	// refTypeItem is the asset pipeline's namespace, not a rules one. It lives
	// in assetref so this seam and the session seam cannot drift about what a
	// shield is called (rpg-toolkit#1615).
	refTypeItem = assetref.TypeItem

	// refModuleSite and refTypeSiteItems name an item an author wrote in a
	// site file (rpg-project#850): the ref the rules give it, which its
	// inventory row and the slot that holds it both carry.
	refModuleSite    = "site"
	refTypeSiteItems = "items"
)

// BuildCharacterData maps the complete detached owner-private View onto the
// shared CharacterData wire message. Spell slots, legacy class resources, and
// magic status have no source in View and therefore cannot be emitted here.
//
// Fallible only because mapEquipment is (see its own doc): a real toolkit
// lookup (equipment.PriceOf) can fail on a data defect, and design rule 8
// asks that this handler name that failure rather than silently emit a
// zero price.
func BuildCharacterData(view *orchcharacter.View) (*encounterv2pb.CharacterData, error) {
	cd := &encounterv2pb.CharacterData{}
	if view == nil {
		return cd, nil
	}

	mapIdentity(cd, view)
	if err := mapEquipment(cd, view); err != nil {
		return nil, err
	}
	mapStatus(cd, view)
	cd.Wallet = moneyToProto(view.Wallet)
	return cd, nil
}

func mapIdentity(cd *encounterv2pb.CharacterData, view *orchcharacter.View) {
	cd.PlayerId = view.Identity.PlayerID
	cd.ClassRef = &encounterv2pb.Ref{
		Module: refModuleDnd5e,
		Type:   refTypeClass,
		Id:     view.Identity.ClassID,
	}
	cd.RaceRef = &encounterv2pb.Ref{
		Module: refModuleDnd5e,
		Type:   refTypeRace,
		Id:     string(view.Identity.RaceID),
	}
}

// mapEquipment carries the equipment projection across, including each
// inventory item's unit price (rpg-api-protos#298) and equipment_type
// (rpg-api-protos#301): the price is a preview so a client can
// pre-populate a Sell's Receive.Currency before confirming, the
// inventory-side mirror of vendorStockEntryToProto's own Price field in the
// session handler -- never the price authority, the server always
// recomputes at trade time. equipment_type is the same open-vocabulary
// mirror of vendorStockEntryToProto's EquipmentType -- a coarser family
// than Kind (which collapses tool/pack/item/ammunition into one "gear"
// bucket), for a Sell UI grouping by category or reading Unpack's own pack
// contents. Fallible only for price's reason: equipment.PriceOf can fail
// on a catalog Cost string that doesn't parse (an ErrBadCost-class data
// defect), never on an unknown id, because every item here already
// resolved a Name/StatLine from that same catalog when the toolkit's own
// EquipmentView was built -- which is also why the second lookup for
// equipment_type (ResolveEquipmentDetail) needs no error path of its own.
// A row the view marks Custom (an owned item with its own record,
// rpg-project#850) is in no catalog: it is mapped with no lookup, no price
// and no equipment type, under the `site` ref its slot also carries.
func mapEquipment(cd *encounterv2pb.CharacterData, view *orchcharacter.View) error {
	if view.Equipment == nil {
		return nil
	}

	// A slot points at the row that holds its item, so it takes that row's ref:
	// found by whether the id is a Custom row's id, never by the slot's name.
	custom := make(map[string]bool, len(view.Equipment.Items))
	for _, item := range view.Equipment.Items {
		if item.Custom {
			custom[item.ItemID] = true
		}
	}
	equipped := make(map[string]*encounterv2pb.Ref, len(view.Equipment.Equipped))
	for slot, itemID := range view.Equipment.Equipped {
		equipped[string(slot)] = itemRef(itemID, custom[itemID])
	}

	inventory := make([]*encounterv2pb.Item, 0, len(view.Equipment.Items))
	for _, item := range view.Equipment.Items {
		if item.Custom {
			// An owned item with its own record is not in the rulebook's
			// catalog: no price and no equipment type to look up.
			inventory = append(inventory, &encounterv2pb.Item{
				Ref:      itemRef(item.ItemID, true),
				Name:     item.Name,
				StatLine: item.StatLine,
				Kind:     item.Kind,
				SlotKeys: item.SlotKeys,
				Quantity: int32(item.Quantity),
			})
			continue
		}
		price, err := equipment.PriceOf(item.ItemID)
		if err != nil {
			return fmt.Errorf("inventory item %q: %w", item.ItemID, err)
		}
		// ResolveEquipmentDetail cannot return nil here: PriceOf just
		// resolved the same id against the same catalog and succeeded.
		detail := equipment.ResolveEquipmentDetail(item.ItemID)
		inventory = append(inventory, &encounterv2pb.Item{
			Ref:           itemRef(item.ItemID, false),
			Name:          item.Name,
			StatLine:      item.StatLine,
			Kind:          item.Kind,
			SlotKeys:      item.SlotKeys,
			Quantity:      int32(item.Quantity),
			Price:         moneyToProto(price),
			EquipmentType: string(detail.Type),
		})
	}
	cd.Equipped = equipped
	cd.Inventory = inventory

	slots := make([]*encounterv2pb.SlotDef, 0, len(view.Equipment.Slots))
	for _, slot := range view.Equipment.Slots {
		slots = append(slots, &encounterv2pb.SlotDef{
			Key:          slot.Key,
			DisplayLabel: slot.DisplayLabel,
			Accepts:      slot.Accepts,
		})
	}
	cd.Slots = slots
	cd.ArmorClassDetail = &encounterv2pb.ArmorClassDisplay{
		Total: int32(view.Equipment.ACTotal),
		Note:  view.Equipment.ACNote,
	}
	cd.MainHandDamage = view.Equipment.MainHandDamage
	return nil
}

// itemRef is the wire ref of an item: an item with its own record is a
// `site` item, a catalog id is the rulebook's.
func itemRef(id string, custom bool) *encounterv2pb.Ref {
	if custom {
		return &encounterv2pb.Ref{Module: refModuleSite, Type: refTypeSiteItems, Id: id}
	}
	return &encounterv2pb.Ref{Module: refModuleDnd5e, Type: refTypeItem, Id: id}
}

func mapStatus(cd *encounterv2pb.CharacterData, view *orchcharacter.View) {
	if view.Status == nil {
		return
	}

	cd.Level = int32(view.Status.Level)
	cd.HitPoints = &encounterv2pb.HitPoints{
		Current: int32(view.Status.HitPoints.Current),
		Max:     int32(view.Status.HitPoints.Maximum),
	}
	cd.BaseSpeedFeet = int32(view.Status.BaseSpeedFeet)
	cd.LifeState = ownerLifeStateToProto(view.Status.LifeState)
	cd.DeathSaves = ownerDeathSaveProgressToProto(view.Status.DeathSaves)

	cd.Features = make([]*encounterv2pb.FeatureView, 0, len(view.Status.Features))
	for _, feature := range view.Status.Features {
		cd.Features = append(cd.Features, &encounterv2pb.FeatureView{
			Ref:         refToProto(feature.Ref),
			Name:        feature.Name,
			Detail:      feature.Detail,
			ResourceKey: optionalResourceKey(feature.ResourceKey),
		})
	}

	// The held statuses, as the toolkit's rows read in the character's game,
	// onto today's (to-be-deprecated) condition views. The ref is the status's
	// own ("dnd5e:statuses:<id>"), its honest name; the giver is the member
	// who gave it, absent when none did (a class grant).
	cd.Conditions = make([]*encounterv2pb.ConditionView, 0, len(view.Statuses))
	for _, row := range view.Statuses {
		condition := &encounterv2pb.ConditionView{
			Name:   row.Title,
			Detail: row.Detail,
			Have:   statusHaveToProto(row.Have),
		}
		if row.Ref != nil {
			condition.Ref = refToProto(*row.Ref)
		}
		if row.Giver != "" {
			giver := row.Giver
			condition.SourceMember = &giver
		}
		cd.Conditions = append(cd.Conditions, condition)
	}

	cd.Resources = make([]*encounterv2pb.ResourceView, 0, len(view.Status.Resources))
	for _, resource := range view.Status.Resources {
		cd.Resources = append(cd.Resources, &encounterv2pb.ResourceView{
			Key:     string(resource.Key),
			Name:    resource.Name,
			Current: int32(resource.Current),
			Maximum: int32(resource.Maximum),
		})
	}
}

func ownerLifeStateToProto(state combat.LifeState) sessionpb.LifeState {
	switch state {
	case combat.LifeStateConscious:
		return sessionpb.LifeState_LIFE_STATE_CONSCIOUS
	case combat.LifeStateDying:
		return sessionpb.LifeState_LIFE_STATE_DYING
	case combat.LifeStateStabilized:
		return sessionpb.LifeState_LIFE_STATE_STABILIZED
	case combat.LifeStateDead:
		return sessionpb.LifeState_LIFE_STATE_DEAD
	case combat.LifeStateDefeated:
		return sessionpb.LifeState_LIFE_STATE_DEFEATED
	default:
		return sessionpb.LifeState_LIFE_STATE_UNSPECIFIED
	}
}

func ownerDeathSaveProgressToProto(progress *tkcharacter.DeathSaveProgress) *sessionpb.DeathSaveProgress {
	if progress == nil {
		return nil
	}
	return &sessionpb.DeathSaveProgress{
		Successes:         int32(progress.Successes),
		Failures:          int32(progress.Failures),
		SuccessesNeeded:   int32(progress.SuccessesNeeded),
		FailuresRemaining: int32(progress.FailuresRemaining),
		Stabilized:        progress.Stabilized,
		Dead:              progress.Dead,
	}
}

// moneyToProto mirrors a currency.Money amount onto the wire Money -- the
// same shape session.Trade prices with (dnd5e.api.session.v1alpha1.Money),
// reused here rather than a second Money type (both the wallet and item
// price wire fields' own doc comments say so directly). Used for the
// character's persistent purse (rpg-toolkit#1533) and each inventory item's
// unit price (rpg-api-protos#298).
func moneyToProto(m currency.Money) *sessionpb.Money {
	return &sessionpb.Money{Copper: int32(m.Copper)}
}

func refToProto(ref core.Ref) *encounterv2pb.Ref {
	return &encounterv2pb.Ref{Module: ref.Module, Type: ref.Type, Id: ref.ID}
}

func optionalResourceKey(value *coreResources.ResourceKey) *string {
	if value == nil {
		return nil
	}
	result := string(*value)
	return &result
}

// statusHaveToProto copies a held status's counts by name (True Strike's
// "uses"); nil in stays nil. A class pool's uses (ki, Warding Flare) are not
// here: they are the sheet's resource rows.
func statusHaveToProto(have map[string]int) map[string]int32 {
	if len(have) == 0 {
		return nil
	}
	out := make(map[string]int32, len(have))
	for name, left := range have {
		out[name] = int32(left) //nolint:gosec // a status's count fits int32
	}
	return out
}
