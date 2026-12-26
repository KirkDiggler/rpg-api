package worldstatuses

// THE STARTER LIST (an assumption, not a ruling): where the castle's world
// statuses live is an open question with the operator. Until it is answered,
// the game ships them in world-statuses.yaml, beside this file, and every
// world's list reads them live. This file and that one are the whole of it:
// removing or changing the assumption touches nothing else.

import (
	"context"
	_ "embed" // the starter list ships inside the binary
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"sort"

	"gopkg.in/yaml.v3"

	tkstatus "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/status"

	"github.com/KirkDiggler/rpg-api/internal/apierr"
)

// starterFile is the starter list as it ships: a root `statuses:` mapping
// each id to the status's words, as an author writes them.
//
//go:embed world-statuses.yaml
var starterFile []byte

// ErrStarterOwnsID refuses a world's own entry under an id the starter list
// has: the starter owns that id in every world.
var ErrStarterOwnsID = errors.New("the game's starter list already has a status by that name")

// ErrEntryRefused is a world entry the toolkit's check refuses
// (status.CheckWorld); the toolkit's words follow it.
var ErrEntryRefused = errors.New("the status is not one this game can hold")

// LoadStarterInput names the starter list's text.
type LoadStarterInput struct {
	// Raw is the list's text. Empty reads the list the game ships.
	Raw []byte
}

// LoadStarterOutput is the starter list, checked.
type LoadStarterOutput struct {
	// Statuses are by id, each in the author's words as the store holds them
	// (JSON). It is what every world's list has, so a shipped site, which
	// plays in any world, is checked against it.
	Statuses map[string]json.RawMessage
}

// LoadStarter reads the starter list and checks each entry with
// status.CheckWorld against the list; any problem refuses the list, naming
// every one, so a bad shipped entry fails startup.
func LoadStarter(in *LoadStarterInput) (*LoadStarterOutput, error) {
	raw := starterFile
	if in != nil && len(in.Raw) > 0 {
		raw = in.Raw
	}
	starter, err := readList(raw)
	if err != nil {
		return nil, err
	}
	var problems []error
	for _, id := range sortedIDs(starter) {
		problems = append(problems, tkstatus.CheckWorld(starter, id)...)
	}
	if len(problems) > 0 {
		return nil, fmt.Errorf("the starter list: %w", errors.Join(problems...))
	}
	return &LoadStarterOutput{Statuses: starter}, nil
}

// StarterConfig names the store a starter list reads over.
type StarterConfig struct {
	// Store is the world's own stored entries. Required.
	Store Repository
	// Raw is the starter list's text. Empty reads the list the game ships.
	Raw []byte
}

// starterRepository is a world's list as a session reads it: the starter
// list plus the world's own stored entries.
type starterRepository struct {
	store   Repository
	starter map[string]json.RawMessage
}

// NewStarter wraps store with the starter list (LoadStarter), refusing a
// list that does not check.
func NewStarter(cfg *StarterConfig) (Repository, error) {
	if cfg == nil || cfg.Store == nil {
		return nil, apierr.InvalidArgument("a starter list needs a store")
	}
	loaded, err := LoadStarter(&LoadStarterInput{Raw: cfg.Raw})
	if err != nil {
		return nil, err
	}
	return &starterRepository{store: cfg.Store, starter: loaded.Statuses}, nil
}

// GetWorldStatuses implements Repository: the starter list plus the world's
// own entries. A stored entry under a starter id (written before the starter
// owned it) is not read: the starter's words are, so a fix to the shipped
// list reaches every world.
func (r *starterRepository) GetWorldStatuses(ctx context.Context, world string) (map[string]json.RawMessage, error) {
	own, err := r.store.GetWorldStatuses(ctx, world)
	if err != nil {
		return nil, err
	}
	out := make(map[string]json.RawMessage, len(r.starter)+len(own))
	maps.Copy(out, own)
	maps.Copy(out, r.starter)
	return out, nil
}

// AddMissing implements Repository. It refuses an id the starter list has,
// and checks each new entry with status.CheckWorld against the world's list
// as it would read with every new entry on it; any refusal writes nothing.
func (r *starterRepository) AddMissing(ctx context.Context, in *AddMissingInput) (*AddMissingOutput, error) {
	if in == nil || in.WorldID == "" {
		return nil, apierr.InvalidArgument("world id is required")
	}
	ids := sortedIDs(in.Statuses)
	for _, id := range ids {
		if _, ok := r.starter[id]; ok {
			return nil, apierr.WrapWithCodef(ErrStarterOwnsID, apierr.CodeInvalidArgument,
				"status %q: the game's starter list already has a status by that name, so a world cannot write its own", id)
		}
	}
	list, err := r.GetWorldStatuses(ctx, in.WorldID)
	if err != nil {
		return nil, err
	}
	var fresh []string
	for _, id := range ids {
		if _, ok := list[id]; !ok {
			list[id] = in.Statuses[id]
			fresh = append(fresh, id)
		}
	}
	var problems []error
	for _, id := range fresh {
		problems = append(problems, tkstatus.CheckWorld(list, id)...)
	}
	if len(problems) > 0 {
		return nil, apierr.WrapWithCode(fmt.Errorf("%w: %w", ErrEntryRefused, errors.Join(problems...)),
			apierr.CodeInvalidArgument, "a world status was refused")
	}
	return r.store.AddMissing(ctx, in)
}

// readList reads a list's text, a root `statuses:` mapping, into id → words
// as the store holds them (JSON).
func readList(raw []byte) (map[string]json.RawMessage, error) {
	var list struct {
		Statuses map[string]any `yaml:"statuses"`
	}
	if err := yaml.Unmarshal(raw, &list); err != nil {
		return nil, fmt.Errorf("the starter list: %w", err)
	}
	out := make(map[string]json.RawMessage, len(list.Statuses))
	for id, words := range list.Statuses {
		b, err := json.Marshal(words)
		if err != nil {
			return nil, fmt.Errorf("the starter list: status %q: %w", id, err)
		}
		out[id] = b
	}
	return out, nil
}

// sortedIDs is the ids of a list in order, so refusals read the same each run.
func sortedIDs(list map[string]json.RawMessage) []string {
	ids := make([]string, 0, len(list))
	for id := range list {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}
