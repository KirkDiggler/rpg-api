package session

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	goredis "github.com/redis/go-redis/v9"

	sdk "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/session"

	redisclient "github.com/KirkDiggler/rpg-api/internal/redis"
)

// THE INTERIM WORLD LIST, KEPT ALIVE BY PLAY (rpg-project#1932).
//
// Until the host has a world list of its own (storage and an authoring path),
// the session's statuses world is the toolkit's interim one,
// sdk.RunWorldStatuses: a SessionData kept in the session store under
// "world-statuses/<world>", gathered at Launch. Each run plays in a world of
// its own (rpg-api passes no LaunchInput.World), so the list is keyed by the
// session id.
//
// Over the plain session repository that list would carry the session TTL
// from the one Launch that wrote it and never be refreshed: a run kept going
// past the TTL would lose its site's statuses (each goes inert on its holder,
// and a line naming one fails) while its own session record, re-saved on
// every verb, lives on. This repository reads the list with GETEX, so every
// verb's one read slides the list's expiry the way the session record's saves
// slide the session's. Keys stay one per launch and expire with the run.
//
// It is a storage concern only: the value handed to the Manager is still the
// toolkit's RunWorldStatuses, so its gathering (and its guard against an
// entry written otherwise) is the toolkit's, unchanged.

// worldListRepository is the sdk.SessionRepository the interim world list is
// kept in: the session store's key space, read with a sliding expiry.
type worldListRepository struct {
	client redisclient.Client
	ttl    time.Duration
}

// newWorldListRepository returns the store the interim world list is kept in.
// ttl is the expiry each read and save sets; 0 disables expiration.
func newWorldListRepository(client redisclient.Client, ttl time.Duration) sdk.SessionRepository {
	return &worldListRepository{client: client, ttl: ttl}
}

// GetSession implements sdk.SessionRepository, sliding the key's expiry.
func (r *worldListRepository) GetSession(ctx context.Context, id string) (*sdk.SessionData, error) {
	key := sessionKeyPrefix + id
	var cmd *goredis.StringCmd
	if r.ttl > 0 {
		cmd = r.client.GetEx(ctx, key, r.ttl)
	} else {
		cmd = r.client.Get(ctx, key)
	}
	b, err := cmd.Bytes()
	if err != nil {
		if errors.Is(err, goredis.Nil) {
			return nil, fmt.Errorf("world list %q: %w", id, sdk.ErrNotFound)
		}
		return nil, fmt.Errorf("get world list %q: %w", id, err)
	}
	var out sdk.SessionData
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, fmt.Errorf("unmarshal stored world list %q: %w", id, err)
	}
	return &out, nil
}

// SaveSession implements sdk.SessionRepository: a plain write with the TTL.
func (r *worldListRepository) SaveSession(ctx context.Context, data *sdk.SessionData) error {
	if data == nil {
		return errors.New("session: world list SaveSession data is required")
	}
	if data.ID == "" {
		return errors.New("session: world list SaveSession data.ID is required")
	}
	b, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("marshal world list %q: %w", data.ID, err)
	}
	if err := r.client.Set(ctx, sessionKeyPrefix+data.ID, b, r.ttl).Err(); err != nil {
		return fmt.Errorf("set world list %q: %w", data.ID, err)
	}
	return nil
}
