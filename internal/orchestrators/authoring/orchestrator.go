// Package authoring is the AuthoringService orchestrator: the dungeon
// builder's seam onto the content registry (rpg-api#806, rpg-project#256).
//
// It is thin on purpose. Compilation, validation and the write discipline
// live in internal/dungeons (and through it the toolkit); this package only
// shapes the registry's answers into the verbs the wire speaks. No rule
// lives here and no geometry is computed here.
package authoring

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"runtime/debug"

	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/encounter"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/encounter/dungeonspec/readback"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/encounter/scenarios"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/magicitems"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/refs"
	sdk "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/session"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/status"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/weapons"

	"github.com/KirkDiggler/rpg-api/internal/dungeons"
	"github.com/KirkDiggler/rpg-api/internal/sessionworld"
)

// Config holds the dependencies for an Orchestrator.
type Config struct {
	// Dungeons is the content registry PutDungeon writes to and GetDungeon
	// reads from. Required.
	Dungeons dungeons.Registry
}

// Orchestrator is the AuthoringService's business logic.
type Orchestrator struct {
	dungeons dungeons.Registry
}

// New constructs an Orchestrator. Returns an error (never a nil
// Orchestrator) when a required dependency is missing.
func New(cfg *Config) (*Orchestrator, error) {
	if cfg == nil {
		return nil, errors.New("authoring orchestrator: Config is required")
	}
	if cfg.Dungeons == nil {
		return nil, errors.New("authoring orchestrator: Config.Dungeons is required")
	}

	return &Orchestrator{dungeons: cfg.Dungeons}, nil
}

// PutDungeonInput is one PutDungeon call.
type PutDungeonInput struct {
	// Caller is who saves, from the auth boundary; the record lands in their
	// world, owned by them.
	Caller       dungeons.Caller
	Key          string
	YAML         []byte
	ValidateOnly bool
}

// PutDungeonOutput is PutDungeon's answer on a well-formed request: Errors
// (did not compile, nothing written) or Atlas (compiled; stored unless
// ValidateOnly). Exactly one of the two is meaningful; an empty Errors IS
// success.
type PutDungeonOutput struct {
	Errors []dungeons.FieldError

	// Atlas is the compiled map, the same shape GetAtlas serves.
	Atlas *sdk.Atlas

	// ReadBack is the engine's read-back of the compiled file (design R25),
	// on a ValidateOnly check only; nil on a save, beside Errors, for a file
	// below the site dialect, or when the read-back failed (logged by the
	// registry).
	ReadBack *readback.ReadBack

	// Folded is ReadBack folded for one thing at a time (FoldedEach,
	// rpg-project#980); present exactly when ReadBack is (rpg-project#978).
	Folded []readback.FoldedSection

	// ContentHash is the compiled file's content hash (rpg-project#1001), on
	// a check and a save alike; empty beside Errors.
	ContentHash string
}

// PutDungeon compiles and, unless ValidateOnly, stores a dungeon in the
// caller's world. Registry sentinels (dungeons.ErrInvalidKey,
// ErrKeyMismatch, ErrReferenceKey, ErrOwnedByOther, ErrAuthoringDisabled,
// ErrNoCaller) pass through for the handler to map.
//
// ErrAuthoringDisabled belongs to the SAVE alone (rpg-project#481): a
// validate-only call is answered by a read-only registry, so the builder's
// per-edit preview works on a server that will not store a byte.
func (o *Orchestrator) PutDungeon(ctx context.Context, in *PutDungeonInput) (*PutDungeonOutput, error) {
	if in == nil {
		return nil, errors.New("authoring orchestrator: PutDungeonInput is required")
	}

	res, err := o.dungeons.Put(ctx, &dungeons.PutInput{
		Caller: in.Caller, Key: in.Key, YAML: in.YAML, ValidateOnly: in.ValidateOnly,
	})
	if err != nil {
		return nil, fmt.Errorf("put dungeon: %w", err)
	}
	if len(res.Errors) > 0 {
		return &PutDungeonOutput{Errors: res.Errors}, nil
	}

	return &PutDungeonOutput{Atlas: res.Entry.Atlas, ReadBack: res.ReadBack, Folded: res.Folded,
		ContentHash: res.Entry.ContentHash}, nil
}

// GetDungeonInput names a stored dungeon, resolved for the caller: their
// world, then the shipped references.
type GetDungeonInput struct {
	Caller dungeons.Caller
	Key    string
}

// GetDungeonOutput is the stored file, verbatim, and its content hash as
// this server's engine compiles it now (empty when it does not compile).
type GetDungeonOutput struct {
	YAML        []byte
	ContentHash string
}

// GetDungeon returns the stored file for a key, verbatim and uncompiled.
// dungeons.ErrNotFound passes through for the handler to map.
func (o *Orchestrator) GetDungeon(ctx context.Context, in *GetDungeonInput) (*GetDungeonOutput, error) {
	if in == nil {
		return nil, errors.New("authoring orchestrator: GetDungeonInput is required")
	}

	// Source, not Get: the author's read hands back what is stored without
	// compiling it, so a saved dungeon the engine now refuses still opens
	// and the studio's validate-only preview shows why (rpg-project#1005).
	got, err := o.dungeons.Source(ctx, &dungeons.SourceInput{Caller: in.Caller, Key: in.Key})
	if err != nil {
		return nil, fmt.Errorf("get dungeon: %w", err)
	}

	return &GetDungeonOutput{YAML: got.YAML, ContentHash: got.ContentHash}, nil
}

// ListDungeonsInput asks for the caller's library.
type ListDungeonsInput struct {
	Caller dungeons.Caller
}

// ListDungeonsOutput is the caller's world's encounters by key (owner on
// each), then the single-room references by key.
type ListDungeonsOutput struct {
	Dungeons []dungeons.Summary
}

// ListDungeons returns the caller's library.
func (o *Orchestrator) ListDungeons(ctx context.Context, in *ListDungeonsInput) (*ListDungeonsOutput, error) {
	if in == nil {
		return nil, errors.New("authoring orchestrator: ListDungeonsInput is required")
	}

	list, err := o.dungeons.List(ctx, in.Caller)
	if err != nil {
		return nil, fmt.Errorf("list dungeons: %w", err)
	}

	return &ListDungeonsOutput{Dungeons: list}, nil
}

// DeleteDungeonInput names one of the caller's records to remove.
type DeleteDungeonInput struct {
	Caller dungeons.Caller
	Key    string
}

// DeleteDungeonOutput confirms the removal.
type DeleteDungeonOutput struct{}

// DeleteDungeon removes one of the caller's records. dungeons.ErrOwnedByOther,
// ErrReferenceReadOnly, ErrNotFound and ErrAuthoringDisabled pass through.
func (o *Orchestrator) DeleteDungeon(ctx context.Context, in *DeleteDungeonInput) (*DeleteDungeonOutput, error) {
	if in == nil {
		return nil, errors.New("authoring orchestrator: DeleteDungeonInput is required")
	}

	if err := o.dungeons.Delete(ctx, in.Caller, in.Key); err != nil {
		return nil, fmt.Errorf("delete dungeon: %w", err)
	}

	return &DeleteDungeonOutput{}, nil
}

// RenameDungeonInput moves one of the caller's records to a new key.
type RenameDungeonInput struct {
	Caller dungeons.Caller
	Key    string
	NewKey string
}

// RenameDungeonOutput confirms the move.
type RenameDungeonOutput struct{}

// RenameDungeon moves one of the caller's records to NewKey, rewriting its
// root key line. The registry's refusals pass through.
func (o *Orchestrator) RenameDungeon(ctx context.Context, in *RenameDungeonInput) (*RenameDungeonOutput, error) {
	if in == nil {
		return nil, errors.New("authoring orchestrator: RenameDungeonInput is required")
	}

	err := o.dungeons.Rename(ctx, &dungeons.RenameInput{Caller: in.Caller, Key: in.Key, NewKey: in.NewKey})
	if err != nil {
		return nil, fmt.Errorf("rename dungeon: %w", err)
	}

	return &RenameDungeonOutput{}, nil
}

// ListScenariosInput asks for the whole registry. No fields, and none are
// coming: the set of scenarios is a property of the SERVER'S rulebook build,
// not of any one dungeon, so there is nothing here to scope it by. Kept as a
// type anyway, because every verb at every layer of this repo takes one.
type ListScenariosInput struct{}

// ListScenariosOutput is every scenario this build's rulebook offers, in the
// order the toolkit sorts them.
//
// THE TOOLKIT'S OWN TYPE, not a mirror of it. A scenario's descriptor is
// CONTENT -- the field keys its constructor validates and the refusal
// sentences that constructor uses -- and an rpg-api struct in the middle
// would be a second copy of words nobody here wrote, free to drift from the
// ones the builder actually has to satisfy. So the one conversion happens at
// the handler/proto boundary, where every other toolkit type's does.
type ListScenariosOutput struct {
	Scenarios []scenarios.Scenario
}

// ListScenarios reports every scenario a dungeon may be bound to.
//
// UNGATED, on GetDungeon's precedent and for GetDungeon's reason: it reads
// and mutates nothing. It does not even reach the registry -- the answer is a
// property of the binary, so a build with no content directory at all still
// has one. PutDungeon's SAVE keeps its own gate; its validate-only grade does
// not (rpg-project#481).
//
// Empty is legal and means this build offers none; the builder shows no
// scenario panel rather than an error, because a dungeon with no scenario
// bound is a perfectly good dungeon -- which is every dungeon shipped before
// this one.
func (o *Orchestrator) ListScenarios(_ context.Context, in *ListScenariosInput) (*ListScenariosOutput, error) {
	if in == nil {
		return nil, errors.New("authoring orchestrator: ListScenariosInput is required")
	}

	return &ListScenariosOutput{Scenarios: scenarios.All()}, nil
}

// ListWeaponsInput asks for the whole catalog. No fields, and none are
// coming, for ListScenariosInput's reason: the set of weapons is a property
// of the SERVER'S rulebook build, not of any one dungeon and not of any one
// monster -- a builder that has placed nothing yet still needs the list to
// show what a monster could be armed with. Kept as a type anyway, because
// every verb at every layer of this repo takes one.
type ListWeaponsInput struct{}

// WeaponDescriptor is one weapon in the form the builder's action palette
// needs: what the author writes, what the chip shows, and enough to group by
// without reading the rulebook.
//
// AN rpg-api TYPE, where ListScenariosOutput deliberately carries the
// toolkit's own -- and the one difference is the ref. A scenario descriptor
// is one rulebook object's words handed through; a weapon descriptor is a
// JOIN of two rulebook facts, the catalog entry and the refs namespace that
// names it, and a join has a failure the objects do not (see ListWeapons).
// Making the join here keeps the handler exactly what ListScenarios' handler
// is -- a field-for-field copy with no lookup and no failure of its own.
// Every word on this struct is still the rulebook's; none was written here.
//
// It is deliberately NOT the weapon: no dice, no range, no properties. The
// palette does not compute an attack -- the toolkit assembles one at spawn
// from the wielding monster's own scores (design rpg-project#448, decision
// 1), which is why a skeleton shortbow and a goblin shortbow are the same
// weapon. Numbers here would be a second copy of the rulebook's.
type WeaponDescriptor struct {
	// Ref is the FULL ref, e.g. "dnd5e:weapons:shortbow" -- the exact string
	// a placement's `actions:` list carries, so the palette emits it verbatim
	// and no client ever rebuilds an id from its parts.
	Ref string

	// Name is the rulebook's author-facing name, for the chip's label.
	Name string

	// Ranged is the rulebook's own predicate (weapons.Weapon.IsRanged), not a
	// reading of Category. The day the rulebook spells a ranged category some
	// other way, this stays true and a substring hunt would not.
	Ranged bool

	// Category is the rulebook's category word, verbatim and opaque, for
	// grouping and for showing. Nothing branches on it.
	Category string
}

// ListWeaponsOutput is every weapon this build's rulebook can arm a placed
// monster with, in the rulebook's own presentation order.
type ListWeaponsOutput struct {
	Weapons []WeaponDescriptor
}

// ListWeapons reports the arming catalog for the builder's action palette
// (rpg-project#448).
//
// UNGATED, on GetDungeon's precedent and for ListScenarios' reason: it reads
// and mutates nothing, and never reaches the registry -- the answer is a
// property of the binary.
//
// THE RULEBOOK'S OWN ACCESSORS DECIDE WHAT IS IN THE LIST. Simple then
// martial, each in weapons.GetByCategory's registry order, which is why the
// answer is grouped by category and stable across calls -- the catalog's own
// map is never ranged over here. That also settles the special weapons: the
// unarmed strike is excluded because the rulebook excludes it from its
// category accessors as "not equippable", and arming a placement with it is
// not a thing an author reaches the palette for. No filter is written here;
// the exclusion is inherited, so a rulebook that decides otherwise changes
// this list without changing this file.
//
// A weapon the catalog offers but the refs namespace cannot name FAILS THE
// WHOLE CALL rather than traveling with a blank ref. It is a producer defect
// by construction -- both halves are the rulebook's -- and a palette chip
// that emitted an empty string would write a file the compiler refuses,
// which is a worse thing to learn later.
//
// Empty is legal and means this build offers none; the builder shows no
// weapon palette rather than an error, because a monster with no authored
// actions falls back to its definition's own -- which is every monster
// shipped before this one.
func (o *Orchestrator) ListWeapons(_ context.Context, in *ListWeaponsInput) (*ListWeaponsOutput, error) {
	if in == nil {
		return nil, errors.New("authoring orchestrator: ListWeaponsInput is required")
	}

	simple := weapons.GetSimpleWeapons()
	martial := weapons.GetMartialWeapons()

	out := make([]WeaponDescriptor, 0, len(simple)+len(martial))
	for _, w := range append(simple, martial...) {
		ref := refs.Weapons.ByID(w.ID)
		if ref == nil {
			return nil, fmt.Errorf(
				"list weapons: the rulebook's catalog offers %q but its refs namespace does not name it", w.ID)
		}

		out = append(out, WeaponDescriptor{
			Ref:      ref.String(),
			Name:     w.Name,
			Ranged:   w.IsRanged(),
			Category: string(w.Category),
		})
	}

	return &ListWeaponsOutput{Weapons: out}, nil
}

// encounterModule is the engine module whose machine words GetMachineWords
// reports, as the binary's build info names it.
const encounterModule = "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/encounter"

// GetMachineWordsInput asks for the engine's machine words. No fields, for
// ListScenariosInput's reason: the words are a property of the engine this
// binary was built with, not of any dungeon or caller.
type GetMachineWordsInput struct{}

// GetMachineWordsOutput is the engine's published machine-words table,
// handed through as the toolkit's own type, and the engine release the
// binary was built with.
type GetMachineWordsOutput struct {
	// Words is the engine's machine words with the session's senders' moments: every word a machine's step may
	// use, as a reader sees it.
	Words encounter.MachineWordsTable

	// EncounterVersion is the encounter module's version from the binary's
	// build info ("v0.224.1"); empty when the build info does not say.
	EncounterVersion string
}

// GetMachineWords reports the machine words of the engine this binary runs
// (rpg-project#997, #1001), for the studio's dropdowns and labels.
//
// UNGATED, on GetDungeon's precedent and for ListScenarios' reason: it reads
// a table compiled into the binary and mutates nothing.
func (o *Orchestrator) GetMachineWords(_ context.Context, in *GetMachineWordsInput) (*GetMachineWordsOutput, error) {
	if in == nil {
		return nil, errors.New("authoring orchestrator: GetMachineWordsInput is required")
	}

	words, err := sessionworld.MachineWords()
	if err != nil {
		return nil, fmt.Errorf("authoring orchestrator: machine words: %w", err)
	}

	return &GetMachineWordsOutput{Words: words, EncounterVersion: moduleVersion(encounterModule)}, nil
}

// rulebookModule is the engine module whose status words GetStatusWords
// reports, as the binary's build info names it.
const rulebookModule = "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e"

// GetStatusWordsInput asks for the engine's status words. No fields, for
// GetMachineWordsInput's reason.
type GetStatusWordsInput struct{}

// GetStatusWordsOutput is the engine's published status-words table, handed
// through as the toolkit's own type, and the rulebook release the binary was
// built with.
type GetStatusWordsOutput struct {
	// Words is status.Words(): every word an author may write in a status.
	Words []status.Word

	// RulebookVersion is the rulebooks/dnd5e module's version from the
	// binary's build info; empty when the build info does not say.
	RulebookVersion string
}

// GetStatusWords reports the status words of the engine this binary runs
// (rpg-project#1036, #1097), for the studio's status form.
//
// UNGATED, for GetMachineWords' reason: it reads a table compiled into the
// binary and mutates nothing.
func (o *Orchestrator) GetStatusWords(_ context.Context, in *GetStatusWordsInput) (*GetStatusWordsOutput, error) {
	if in == nil {
		return nil, errors.New("authoring orchestrator: GetStatusWordsInput is required")
	}

	return &GetStatusWordsOutput{
		Words:           status.Words(&status.WordsInput{}).Words,
		RulebookVersion: moduleVersion(rulebookModule),
	}, nil
}

// SayStatusInput is one status as the author wrote it.
type SayStatusInput struct {
	// ID is the status's key in the document; may be empty.
	ID string

	// Status is the status as JSON, handed to the rules untouched.
	Status json.RawMessage
}

// SayStatusOutput is the status said, or the rules' refusal of it. Exactly
// one is set.
type SayStatusOutput struct {
	// Said is the sentence and its parts; nil when the rules refused.
	Said *status.SayOutput

	// Refusal is the rules' own refusal; nil when the status was said.
	Refusal *status.Refusal
}

// SayStatus says a status with the rules' labels (status.Say). A refusal is
// part of the answer; any other error fails closed and is returned.
func (o *Orchestrator) SayStatus(_ context.Context, in *SayStatusInput) (*SayStatusOutput, error) {
	if in == nil {
		return nil, errors.New("authoring orchestrator: SayStatusInput is required")
	}

	said, err := status.Say(&status.SayInput{ID: in.ID, Status: in.Status})
	if err != nil {
		var refusal *status.Refusal
		if errors.As(err, &refusal) {
			return &SayStatusOutput{Refusal: refusal}, nil
		}
		return nil, err
	}

	return &SayStatusOutput{Said: said}, nil
}

// GetItemWordsInput asks for the rules' item words. No fields, for
// GetMachineWordsInput's reason.
type GetItemWordsInput struct{}

// GetItemWordsOutput is the rules' published item-words table, handed through
// as the toolkit's own type, and the rulebook release the binary was built
// with.
type GetItemWordsOutput struct {
	// Words is magicitems.Words(): every word an author may write for an item.
	Words []magicitems.Word

	// RulebookVersion is the rulebooks/dnd5e module's version from the
	// binary's build info; empty when the build info does not say.
	RulebookVersion string
}

// GetItemWords reports the item words of the rules this binary runs
// (rpg-project#850), for the studio's item form.
//
// UNGATED, for GetMachineWords' reason: it reads a table compiled into the
// binary and mutates nothing.
func (o *Orchestrator) GetItemWords(_ context.Context, in *GetItemWordsInput) (*GetItemWordsOutput, error) {
	if in == nil {
		return nil, errors.New("authoring orchestrator: GetItemWordsInput is required")
	}

	return &GetItemWordsOutput{
		Words:           magicitems.Words(&magicitems.WordsInput{}).Words,
		RulebookVersion: moduleVersion(rulebookModule),
	}, nil
}

// moduleVersion is the version of the dependency path as the binary's build
// info records it (a replace's version when one is in force); empty when the
// binary carries no build info or does not depend on path.
func moduleVersion(path string) string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}
	for _, dep := range info.Deps {
		if dep.Path != path {
			continue
		}
		if dep.Replace != nil {
			return dep.Replace.Version
		}
		return dep.Version
	}
	return ""
}
