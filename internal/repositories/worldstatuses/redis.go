package worldstatuses

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"sort"
	"strings"

	goredis "github.com/redis/go-redis/v9"

	"github.com/KirkDiggler/rpg-api/internal/apierr"
	redisclient "github.com/KirkDiggler/rpg-api/internal/redis"
)

// worldKeyPrefix names one hash per world; each field is a status id and its
// value the stored entry (owner and words). The key carries no expiry: the
// list is the world's, kept as long as the world is.
const worldKeyPrefix = "world:statuses:"

// retiredKeyPrefix names the hash of a world's retired entries, in the same
// shape: off the list, kept so a retirement can be undone.
const retiredKeyPrefix = "world:statuses:retired:"

// maxTxRetries bounds the optimistic retries of one write.
const maxTxRetries = 8

// storedEntry is an entry's value in the hash.
type storedEntry struct {
	Owner string          `json:"owner"`
	Text  string          `json:"text"`
	Words json.RawMessage `json:"words"`
}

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
	entries, err := r.read(ctx, r.client, world)
	if err != nil {
		return nil, err
	}
	out := make(map[string]json.RawMessage, len(entries))
	for id, e := range entries {
		out[id] = e.Words
	}
	return out, nil
}

// List implements Repository.
func (r *redisRepository) List(ctx context.Context, in *ListInput) (*ListOutput, error) {
	if in == nil || in.WorldID == "" {
		return nil, apierr.InvalidArgument("world id is required")
	}
	entries, err := r.read(ctx, r.client, in.WorldID)
	if err != nil {
		return nil, err
	}
	out := &ListOutput{Entries: make([]Entry, 0, len(entries))}
	for _, id := range sortedKeys(entries) {
		e := entries[id]
		out.Entries = append(out.Entries, Entry{ID: id, Owner: e.Owner, Text: e.Text, Words: e.Words})
	}
	return out, nil
}

// Put implements Repository.
func (r *redisRepository) Put(ctx context.Context, in *PutInput) (*PutOutput, error) {
	if in == nil {
		return nil, apierr.InvalidArgument("put input is required")
	}
	if err := validateWrite(in.WorldID, in.Entry.Owner, in.Entry.ID); err != nil {
		return nil, err
	}
	value, err := encode(in.Entry.Owner, in.Entry.Text, in.Entry.Words)
	if err != nil {
		return nil, apierr.Wrapf(err, "encode status %q in world %q", in.Entry.ID, in.WorldID)
	}
	err = r.transact(ctx, in.WorldID, func(tx *goredis.Tx) error {
		existing, readErr := r.read(ctx, tx, in.WorldID)
		if readErr != nil {
			return readErr
		}
		if e, found := existing[in.Entry.ID]; found && e.Owner != in.Entry.Owner {
			return fmt.Errorf("world %q status %q: %w", in.WorldID, in.Entry.ID, ErrOwnedByOther)
		}
		_, pipeErr := tx.TxPipelined(ctx, func(pipe goredis.Pipeliner) error {
			pipe.HSet(ctx, worldKeyPrefix+in.WorldID, in.Entry.ID, value)
			pipe.HDel(ctx, retiredKeyPrefix+in.WorldID, in.Entry.ID)
			return nil
		})
		return pipeErr
	})
	if err != nil {
		return nil, err
	}
	return &PutOutput{}, nil
}

// Import implements Repository: the read, the comparison and the writes are
// one transaction.
func (r *redisRepository) Import(ctx context.Context, in *ImportInput) (*ImportOutput, error) {
	if in == nil {
		return nil, apierr.InvalidArgument("import input is required")
	}
	if in.WorldID == "" || in.Owner == "" {
		return nil, apierr.InvalidArgument("world id and owner are required")
	}
	byID := make(map[string]Entry, len(in.Entries))
	values := make(map[string]string, len(in.Entries))
	for _, e := range in.Entries {
		if err := validateWrite(in.WorldID, in.Owner, e.ID); err != nil {
			return nil, err
		}
		if _, dup := byID[e.ID]; dup {
			return nil, apierr.InvalidArgumentf("status %q is imported twice", e.ID)
		}
		value, err := encode(in.Owner, e.Text, e.Words)
		if err != nil {
			return nil, apierr.Wrapf(err, "encode status %q in world %q", e.ID, in.WorldID)
		}
		byID[e.ID] = e
		values[e.ID] = value
	}
	ids := sortedKeys(byID)
	var out *ImportOutput
	err := r.transact(ctx, in.WorldID, func(tx *goredis.Tx) error {
		existing, readErr := r.read(ctx, tx, in.WorldID)
		if readErr != nil {
			return readErr
		}
		out = &ImportOutput{}
		var otherwise []string
		for _, id := range ids {
			e, found := existing[id]
			if !found {
				out.Added = append(out.Added, id)
				continue
			}
			same, cmpErr := SameWords(e.Words, byID[id].Words)
			if cmpErr != nil {
				return apierr.Wrapf(cmpErr, "status %q", id)
			}
			if !same {
				otherwise = append(otherwise, id)
				continue
			}
			out.Unchanged = append(out.Unchanged, id)
		}
		if len(otherwise) > 0 {
			return fmt.Errorf("world %q statuses %s: %w", in.WorldID, strings.Join(quoted(otherwise), ", "), ErrWrittenOtherwise)
		}
		if len(out.Added) == 0 {
			return nil
		}
		_, pipeErr := tx.TxPipelined(ctx, func(pipe goredis.Pipeliner) error {
			for _, id := range out.Added {
				pipe.HSet(ctx, worldKeyPrefix+in.WorldID, id, values[id])
				pipe.HDel(ctx, retiredKeyPrefix+in.WorldID, id)
			}
			return nil
		})
		return pipeErr
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// Retire implements Repository.
func (r *redisRepository) Retire(ctx context.Context, in *RetireInput) (*RetireOutput, error) {
	if in == nil {
		return nil, apierr.InvalidArgument("retire input is required")
	}
	if err := validateWrite(in.WorldID, in.Owner, in.ID); err != nil {
		return nil, err
	}
	err := r.transact(ctx, in.WorldID, func(tx *goredis.Tx) error {
		raw, readErr := tx.HGet(ctx, worldKeyPrefix+in.WorldID, in.ID).Result()
		if errors.Is(readErr, goredis.Nil) {
			return fmt.Errorf("world %q status %q: %w", in.WorldID, in.ID, ErrNotFound)
		}
		if readErr != nil {
			return apierr.Wrapf(readErr, "get status %q in world %q", in.ID, in.WorldID)
		}
		e, decodeErr := decode(raw, in.WorldID, in.ID)
		if decodeErr != nil {
			return decodeErr
		}
		if e.Owner != in.Owner {
			return fmt.Errorf("world %q status %q: %w", in.WorldID, in.ID, ErrOwnedByOther)
		}
		_, pipeErr := tx.TxPipelined(ctx, func(pipe goredis.Pipeliner) error {
			pipe.HSet(ctx, retiredKeyPrefix+in.WorldID, in.ID, raw)
			pipe.HDel(ctx, worldKeyPrefix+in.WorldID, in.ID)
			return nil
		})
		return pipeErr
	})
	if err != nil {
		return nil, err
	}
	return &RetireOutput{}, nil
}

// SameWords reports whether two writings of a status are the same JSON
// value, so spacing and key order do not make two writings.
func SameWords(a, b json.RawMessage) (bool, error) {
	var av, bv any
	if err := json.Unmarshal(a, &av); err != nil {
		return false, err
	}
	if err := json.Unmarshal(b, &bv); err != nil {
		return false, err
	}
	return reflect.DeepEqual(av, bv), nil
}

// hashReader is the HGETALL both the client and a WATCH transaction answer.
type hashReader interface {
	HGetAll(ctx context.Context, key string) *goredis.MapStringStringCmd
}

// read is the world's list, id to stored entry.
func (r *redisRepository) read(ctx context.Context, reader hashReader, world string) (map[string]storedEntry, error) {
	fields, err := reader.HGetAll(ctx, worldKeyPrefix+world).Result()
	if err != nil {
		return nil, fmt.Errorf("statuses of world %q: %w", world, err)
	}
	out := make(map[string]storedEntry, len(fields))
	for id, raw := range fields {
		e, decodeErr := decode(raw, world, id)
		if decodeErr != nil {
			return nil, decodeErr
		}
		out[id] = e
	}
	return out, nil
}

// transact runs fn under WATCH of the world's list, retrying a conflict.
func (r *redisRepository) transact(ctx context.Context, world string, fn func(*goredis.Tx) error) error {
	var err error
	for attempt := 0; attempt <= maxTxRetries; attempt++ {
		err = r.client.Watch(ctx, fn, worldKeyPrefix+world)
		if !errors.Is(err, goredis.TxFailedErr) {
			return err
		}
	}
	return apierr.WrapWithCodef(err, apierr.CodeAborted,
		"statuses of world %q changed concurrently %d times", world, maxTxRetries+1)
}

func validateWrite(world, owner, id string) error {
	if world == "" {
		return apierr.InvalidArgument("world id is required")
	}
	if owner == "" {
		return apierr.InvalidArgument("owner is required")
	}
	if id == "" {
		return apierr.InvalidArgument("a status id is required")
	}
	return nil
}

func encode(owner, text string, words json.RawMessage) (string, error) {
	if !json.Valid(words) {
		return "", errors.New("words are not JSON")
	}
	b, err := json.Marshal(storedEntry{Owner: owner, Text: text, Words: words})
	return string(b), err
}

func decode(raw, world, id string) (storedEntry, error) {
	var e storedEntry
	if err := json.Unmarshal([]byte(raw), &e); err != nil {
		return storedEntry{}, fmt.Errorf("status %q in world %q: %w", id, world, err)
	}
	return e, nil
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func quoted(ids []string) []string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = fmt.Sprintf("%q", id)
	}
	return out
}
