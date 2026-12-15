package session_test

import (
	"context"
	"sync/atomic"
	"testing"

	goredis "github.com/redis/go-redis/v9"

	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
	"github.com/KirkDiggler/rpg-api/internal/auth"
	"github.com/KirkDiggler/rpg-api/internal/entities"
	characterrepo "github.com/KirkDiggler/rpg-api/internal/repositories/character"
	"github.com/KirkDiggler/rpg-api/internal/sessionworld"
)

// Observe both direct and transactional commands on the harness's real client.
type checkpointReads struct{ ranges, lengths atomic.Int32 }

func (p *checkpointReads) DialHook(next goredis.DialHook) goredis.DialHook { return next }

func (p *checkpointReads) count(cmd goredis.Cmder) {
	switch cmd.Name() {
	case "lrange":
		p.ranges.Add(1)
	case "llen":
		p.lengths.Add(1)
	}
}

func (p *checkpointReads) ProcessHook(next goredis.ProcessHook) goredis.ProcessHook {
	return func(ctx context.Context, cmd goredis.Cmder) error {
		p.count(cmd)
		return next(ctx, cmd)
	}
}

func (p *checkpointReads) ProcessPipelineHook(next goredis.ProcessPipelineHook) goredis.ProcessPipelineHook {
	return func(ctx context.Context, cmds []goredis.Cmder) error {
		for _, cmd := range cmds {
			p.count(cmd)
		}
		return next(ctx, cmds)
	}
}

// Same session, opposite sides of a closed door. The test compares what each
// authenticated player actually reads, not what the handler asked the SDK for.
func TestTwoSeatsReadTheirOwnSideAfterAMove(t *testing.T) {
	const run = "two-seat-reads"
	h := newAcceptanceHarness(t)
	ctx := func(member string) context.Context { return auth.WithPlayerID(context.Background(), "player-"+member) }
	for _, member := range []string{"alice", "dan"} {
		_, err := h.charRepo.Create(ctx(member), characterrepo.CreateInput{Character: &entities.Character{Data: armedFighter(member, "player-"+member)}})
		require.NoError(t, err)
	}
	dungeon, err := sessionworld.Compile(eachTheirOwn(t, []byte(ordinaryDiscoverySource)))
	require.NoError(t, err)
	h.launch(t, run, dungeon.Spec, seatAt("alice", 2, 0), seatAt("dan", 0, 0))
	where := func(t *testing.T, member string, col int) {
		t.Helper()
		resp, whereErr := h.handler.GetWhere(ctx(member), &sessionpb.GetWhereRequest{Session: run, Member: member})
		require.NoError(t, whereErr)
		require.True(t, proto.Equal(pbAt(col, 0), resp.GetPosition()), "%s: got %v, want column %d", member, resp.GetPosition(), col)
	}
	where(t, "alice", 2)
	_, err = h.handler.Move(ctx("alice"), &sessionpb.MoveRequest{Session: run, Member: "alice", Path: []*sessionpb.Position{pbAt(3, 0)}})
	require.NoError(t, err)
	t.Run("GetWhere", func(t *testing.T) {
		reads := &checkpointReads{}
		h.redis.AddHook(reads)
		where(t, "alice", 3)
		where(t, "dan", 0)
		require.Zero(t, reads.ranges.Load(), "position must not fetch story segments")
		require.Equal(t, int32(2), reads.lengths.Load(), "both seats used the current checkpoint")
	})
	// Check the entire wire message on the uninformed side: a second field
	// that leaks the books is still a leak, even if the intended field is empty.
	noBooks := func(t *testing.T, msg proto.Message) {
		t.Helper()
		raw, err := protojson.Marshal(msg)
		require.NoError(t, err)
		require.NotContains(t, string(raw), `"books"`)
	}
	t.Run("GetView", func(t *testing.T) {
		reads := &checkpointReads{}
		h.redis.AddHook(reads)
		for _, member := range []string{"alice", "dan"} {
			resp, err := h.handler.GetView(ctx(member), &sessionpb.GetViewRequest{Session: run, Member: member})
			require.NoError(t, err)
			// Live sight reports the cell; the placed book lives in the atlas.
			require.Equal(t, member == "alice", containsCell(resp.GetVisibleCells(), pbAt(4, 0)), "%s: sight of the books' cell", member)
			if member == "dan" {
				noBooks(t, resp)
			}
		}
		require.Zero(t, reads.ranges.Load(), "observer views must not fetch story segments")
		require.Equal(t, int32(2), reads.lengths.Load(), "both views used the current checkpoint")
	})
	t.Run("Turn", func(t *testing.T) {
		reads := &checkpointReads{}
		h.redis.AddHook(reads)
		for _, member := range []string{"alice", "dan"} {
			resp, err := h.handler.Turn(ctx(member), &sessionpb.TurnRequest{Session: run, Member: member})
			require.NoError(t, err)
			require.Equal(t, sessionpb.ClockKind_CLOCK_KIND_WORLD, resp.GetClock())
		}
		require.Zero(t, reads.ranges.Load(), "Turn must not fetch story segments")
		require.Equal(t, int32(2), reads.lengths.Load(), "both seats read the current clock")
	})
	t.Run("Afford", func(t *testing.T) {
		reads := &checkpointReads{}
		h.redis.AddHook(reads)
		for _, member := range []string{"alice", "dan"} {
			resp, err := h.handler.Afford(ctx(member), &sessionpb.AffordRequest{Session: run, Member: member})
			require.NoError(t, err)
			require.Equal(t, sessionpb.ClockKind_CLOCK_KIND_WORLD, resp.GetClock())
			if member == "dan" {
				noBooks(t, resp)
				continue
			}
			var options []string
			for _, d := range resp.GetDeclarations() {
				for _, o := range d.GetInteractOptions() {
					if o.GetPropId() == "books" {
						options = append(options, o.GetOptionId())
					}
				}
			}
			require.Contains(t, options, "read")
		}
		require.Zero(t, reads.ranges.Load(), "Afford must not fetch story segments")
		require.Equal(t, int32(2), reads.lengths.Load(), "both seats read current offers")
	})
	t.Run("ListTables", func(t *testing.T) {
		reads := &checkpointReads{}
		h.redis.AddHook(reads)
		for _, member := range []string{"alice", "dan"} {
			resp, err := h.handler.ListTables(ctx(member), &sessionpb.ListTablesRequest{Session: run, Member: member})
			require.NoError(t, err)
			require.Empty(t, resp.GetTables())
		}
		require.Zero(t, reads.ranges.Load(), "empty table lists must not fetch story segments")
		require.Equal(t, int32(2), reads.lengths.Load(), "both seats still read current state")
	})
	t.Run("GetAtlas", func(t *testing.T) {
		for _, member := range []string{"alice", "dan"} {
			resp, err := h.handler.GetAtlas(ctx(member), &sessionpb.GetAtlasRequest{Session: run, Member: member})
			require.NoError(t, err)
			if member == "dan" {
				noBooks(t, resp)
				continue
			}
			var ids []string
			for _, p := range resp.GetPlaced() {
				ids = append(ids, p.GetId())
			}
			require.Contains(t, ids, "books")
		}
	})
}
