package sessionv1alpha2

import (
	"encoding/json"
	"errors"
	"fmt"

	"google.golang.org/protobuf/types/known/structpb"

	sdk "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/session"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha2"
)

// recordEventToProto carries original payload bytes without interpreting them.
// The legacy Struct is still an approximate projection for older readers; exact
// inspection uses FieldsJson only. A legacy projection error never discards the
// raw payload or record identity, so clients can report unavailable/malformed
// evidence rather than silently substituting a different representation.
//
// The entry's audience is who it was told to directly, as the session recorded
// it: empty is the record only. A table step entry also carries the typed step
// the act stream carries, read by the session's own decode and spelled by the
// one table-step converter the act path uses (rpg-project#1529). This message
// can hold dice under a cup, so it travels only through the record service,
// which answers only in development mode. A row that cannot be read leaves
// table_step unset, never a part-filled step, and the error says so; the raw
// fields stay.
func recordEventToProto(evt sdk.RecordEvent) (*sessionpb.RecordEvent, error) {
	out := &sessionpb.RecordEvent{Id: evt.ID, At: evt.At, Act: evt.Act, Beat: evt.Beat,
		FieldsJson: append([]byte(nil), evt.Fields...), Audience: append([]string(nil), evt.Audience...)}
	var problems []error
	if evt.Beat == recordTableStepBeat {
		step, err := recordTableStep(evt)
		if err != nil {
			problems = append(problems, fmt.Errorf("record event %s (%s): typed step: %w", evt.ID, evt.Beat, err))
		} else {
			out.TableStep = step
		}
	}
	fields, err := fieldsToStruct(evt.Fields)
	if err != nil {
		problems = append(problems, fmt.Errorf("record event %s (%s): %w", evt.ID, evt.Beat, err))
	} else {
		out.Fields = fields //nolint:staticcheck // additive wire migration retains the approximate field; exact readers use FieldsJson.
	}
	return out, errors.Join(problems...)
}

// recordTableStepBeat is the record beat of a step at a game table.
const recordTableStepBeat = "table_step"

// recordTableStep is a table step entry's typed step: decoded by the session,
// spelled by spellTableStep, the act path's one converter, on the record path:
// the only path that may spell a compared step. It is all or nothing.
func recordTableStep(evt sdk.RecordEvent) (*sessionpb.TableStepAct, error) {
	act, err := sdk.TableStepOfRecord(evt.Fields)
	if err != nil {
		return nil, err
	}
	return spellTableStep(act, onTheRecordPath)
}

// fieldsToStruct decodes a JSON object into a Struct. An empty payload is no
// fields; anything that is not a JSON object is an error.
func fieldsToStruct(raw json.RawMessage) (*structpb.Struct, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, fmt.Errorf("fields are not a JSON object: %w", err)
	}
	s, err := structpb.NewStruct(m)
	if err != nil {
		return nil, fmt.Errorf("fields: %w", err)
	}
	return s, nil
}
