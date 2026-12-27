package session_test

import (
	dnd5eevents "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/events"
	tkstatus "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/status"
)

// A roll part a held status contributes names the status as its ref, with
// kind `status`, and says where the status came from beside it
// (origin_kind/origin_id on the wire).

// statusSourceKind is the kind word of a roll part a held status
// contributes, crossing the wire verbatim as the component's source.
const statusSourceKind = string(dnd5eevents.DamageSourceStatus)

// originRef is the origin kind a status given by a spell, feature or class
// records: content named by its ref.
const originRef = string(tkstatus.OriginRef)
