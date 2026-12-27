// Package worldstatuses stores each world's list of statuses: the statuses an
// author made for things, keyed by world id, each in the author's words and
// owned by the player who wrote it (rpg-project#1932). A world owns its list;
// no game or run stores one. A list is staged in a world and shared with
// other worlds by export and import.
//
// It is storage and nothing else: it compiles and judges no status (what a
// status's words may be is the toolkit's, status.CheckWorld, called by the
// writer before a write). The owner check on a write and the refusal of an
// import that would overwrite an entry are this store's, inside the write's
// transaction, so two writers racing for one id cannot both win.
package worldstatuses

import (
	"context"
	"encoding/json"
	"errors"
)

//go:generate mockgen -destination=mock/mock_repository.go -package=worldstatusesmock github.com/KirkDiggler/rpg-api/internal/repositories/worldstatuses Repository

// ErrNotFound reports that the world's list holds no entry under the id.
var ErrNotFound = errors.New("world status not found")

// ErrOwnedByOther reports that the id is held in the world by another player.
var ErrOwnedByOther = errors.New("world status is owned by another player")

// ErrWrittenOtherwise reports an import naming an id the world's list already
// writes otherwise: the entry is never overwritten.
var ErrWrittenOtherwise = errors.New("the world already has a status by that name, written otherwise")

// Entry is one status on a world's list: its id, the player who owns it, its
// words as YAML text (Text: as the author wrote them, with the comment block
// above the id, whenever that text reads back on its own as the same words;
// otherwise the words written as YAML -- the orchestrator decides, the store
// keeps what it is given), and the same words as JSON (Words), the form the
// session reads.
type Entry struct {
	ID    string
	Owner string
	Text  string
	Words json.RawMessage
}

// Repository is the world-keyed list of statuses. GetWorldStatuses is the
// session's sdk.WorldStatusRepository; the rest are the authoring writes.
type Repository interface {
	// GetWorldStatuses returns the world's statuses by id, each in the
	// author's words. A world with no list returns an empty map and no error.
	// A retired entry is not on it. Its shape is the session's
	// sdk.WorldStatusRepository.
	GetWorldStatuses(ctx context.Context, world string) (map[string]json.RawMessage, error)

	// List returns every entry on the world's list, sorted by id.
	List(ctx context.Context, in *ListInput) (*ListOutput, error)

	// Put creates the entry or replaces the owner's own; another owner's id
	// is ErrOwnedByOther and nothing is written.
	Put(ctx context.Context, in *PutInput) (*PutOutput, error)

	// Import adds each of in.Entries the list lacks, owned by in.Owner. An
	// id already there with the same words (compared as JSON values) is left
	// as it is; one written otherwise refuses the whole import with
	// ErrWrittenOtherwise, naming every such id, and nothing is written.
	Import(ctx context.Context, in *ImportInput) (*ImportOutput, error)

	// Retire moves the owner's own entry off the list into the world's
	// retired entries (a soft delete); ErrNotFound or ErrOwnedByOther
	// otherwise. A later Put or Import of the id puts it back on the list.
	Retire(ctx context.Context, in *RetireInput) (*RetireOutput, error)
}

// ListInput names the world whose list is read.
type ListInput struct {
	WorldID string
}

// ListOutput carries the world's entries, sorted by id.
type ListOutput struct {
	Entries []Entry
}

// PutInput names the world and the entry to write.
type PutInput struct {
	WorldID string
	Entry   Entry
}

// PutOutput reports a write.
type PutOutput struct{}

// ImportInput names the world, the importing player, and the entries (each
// entry's Owner is ignored: an import is the importer's).
type ImportInput struct {
	WorldID string
	Owner   string
	Entries []Entry
}

// ImportOutput reports what the import did, each list sorted.
type ImportOutput struct {
	// Added are the ids that were not on the list and now are.
	Added []string
	// Unchanged are the ids already on the list with the same words.
	Unchanged []string
}

// RetireInput names the world, the entry, and the player asking.
type RetireInput struct {
	WorldID string
	ID      string
	Owner   string
}

// RetireOutput reports a retirement.
type RetireOutput struct{}
