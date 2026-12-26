package worldstatuses

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"

	"github.com/KirkDiggler/rpg-api/internal/apierr"
	redisclient "github.com/KirkDiggler/rpg-api/internal/redis"
)

// worldKeyPrefix names one hash per world; each field is a status id and its
// value the status's words. The key carries no expiry: the list is the
// world's, kept as long as the world is.
const worldKeyPrefix = "world:statuses:"

type redisRepository struct {
	client redisclient.Client
}

// RedisConfig contains the Redis dependency for the repository.
type RedisConfig struct {
	Client redisclient.Client
}

// Validate verifies that the repository has its required dependency.
func (cfg *RedisConfig) Validate() error {
	if cfg == nil {
		return apierr.InvalidArgument("config cannot be nil")
	}
	if cfg.Client == nil {
		return apierr.InvalidArgument("redis client is required")
	}
	return nil
}

// NewRedis creates a Redis-backed world status list.
func NewRedis(cfg *RedisConfig) (Repository, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return &redisRepository{client: cfg.Client}, nil
}

// GetWorldStatuses implements Repository.
func (r *redisRepository) GetWorldStatuses(ctx context.Context, world string) (map[string]json.RawMessage, error) {
	if world == "" {
		return nil, apierr.InvalidArgument("world id is required")
	}
	fields, err := r.client.HGetAll(ctx, worldKeyPrefix+world).Result()
	if err != nil {
		return nil, fmt.Errorf("statuses of world %q: %w", world, err)
	}
	out := make(map[string]json.RawMessage, len(fields))
	for id, words := range fields {
		out[id] = json.RawMessage(words)
	}
	return out, nil
}

// AddMissing implements Repository: one HSETNX per id, so an id already on
// the list keeps its words.
func (r *redisRepository) AddMissing(ctx context.Context, in *AddMissingInput) (*AddMissingOutput, error) {
	if in == nil {
		return nil, apierr.InvalidArgument("add missing input is required")
	}
	if in.WorldID == "" {
		return nil, apierr.InvalidArgument("world id is required")
	}
	ids := make([]string, 0, len(in.Statuses))
	for id := range in.Statuses {
		if id == "" {
			return nil, apierr.InvalidArgument("a status id is required")
		}
		ids = append(ids, id)
	}
	sort.Strings(ids)
	out := &AddMissingOutput{}
	key := worldKeyPrefix + in.WorldID
	for _, id := range ids {
		set, err := r.client.HSetNX(ctx, key, id, []byte(in.Statuses[id])).Result()
		if err != nil {
			return nil, fmt.Errorf("add status %q to world %q: %w", id, in.WorldID, err)
		}
		if set {
			out.Added = append(out.Added, id)
		}
	}
	return out, nil
}
