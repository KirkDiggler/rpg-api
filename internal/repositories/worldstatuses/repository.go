// Package worldstatuses stores each world's list of statuses: the statuses an
// author made for things, keyed by world id, each in the author's words
// (rpg-project#1932). A world owns its list; no game or run stores one.
//
// It is storage and nothing else. It compiles, compares and judges no status:
// what a status's words may be is the toolkit's (status.CheckAuthored), and an
// entry already on the list is never overwritten here, so a site writing a
// status otherwise than the list does is the toolkit's check to refuse, never
// this store's to settle.
package worldstatuses

import (
	"context"
	"encoding/json"
)

//go:generate mockgen -destination=mock/mock_repository.go -package=worldstatusesmock github.com/KirkDiggler/rpg-api/internal/repositories/worldstatuses Repository

// Repository is the world-keyed list of statuses. It is the session's
// sdk.WorldStatusRepository (GetWorldStatuses), plus the one write the host
// makes to it (AddMissing).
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
