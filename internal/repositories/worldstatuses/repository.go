// Package worldstatuses stores each world's list of statuses: the statuses an
// author made for things, keyed by world id, each in the author's words
// (rpg-project#1932). A world owns its list; no game or run stores one.
//
// The Redis store is storage and nothing else: it compiles and judges no
// status, and never overwrites an entry. A site names a status and writes
// none of its words, so no save or launch writes here. The list a session
// reads is the starter wrapper's (starter.go): the game's starter list plus
// the world's own entries, each new entry checked with status.CheckWorld
// when it is written.
package worldstatuses

import (
	"context"
	"encoding/json"
)

//go:generate mockgen -destination=mock/mock_repository.go -package=worldstatusesmock github.com/KirkDiggler/rpg-api/internal/repositories/worldstatuses Repository

// Repository is the world-keyed list of statuses. It is the session's
// sdk.WorldStatusRepository (GetWorldStatuses), plus the one write of a
// world's own entry (AddMissing).
type Repository interface {
	// GetWorldStatuses returns the world's statuses by id, each in the
	// author's words. A world with no list returns an empty map and no error.
	// Its shape is the session's sdk.WorldStatusRepository.
	GetWorldStatuses(ctx context.Context, world string) (map[string]json.RawMessage, error)

	// AddMissing writes each of in.Statuses the world's list lacks, and leaves
	// every id already on the list as it is. Each id is set only if absent, so
	// two writers racing for one id cannot overwrite each other.
	AddMissing(ctx context.Context, in *AddMissingInput) (*AddMissingOutput, error)
}

// AddMissingInput names the world and the statuses to add where absent.
type AddMissingInput struct {
	// WorldID is the world whose list is written. Required.
	WorldID string
	// Statuses are by id, each in the author's words. An empty map writes
	// nothing.
	Statuses map[string]json.RawMessage
}

// AddMissingOutput reports what was written.
type AddMissingOutput struct {
	// Added are the ids that were absent and are now on the list, sorted.
	Added []string
}
