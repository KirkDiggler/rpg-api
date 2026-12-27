package session_test

import (
	"context"
	"net"
	"sync"
	"testing"
	"time"

	goredis "github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/suite"

	sdk "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/session"
	"github.com/KirkDiggler/rpg-toolkit/tools/spatial"

	"github.com/KirkDiggler/rpg-api/internal/entities"
	sessionorch "github.com/KirkDiggler/rpg-api/internal/orchestrators/session"
	characterrepo "github.com/KirkDiggler/rpg-api/internal/repositories/character"
)

// Pause the first encounter save, after its Move has read/acted but before the
// persisted world changes. A second operation must not read that old world.
type pausedEncounterSave struct {
	key     string
	entered chan struct{}
	resume  chan struct{}
	once    sync.Once
}

func (h *pausedEncounterSave) DialHook(next goredis.DialHook) goredis.DialHook {
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		return next(ctx, network, addr)
	}
}

func (h *pausedEncounterSave) ProcessPipelineHook(next goredis.ProcessPipelineHook) goredis.ProcessPipelineHook {
	return next
}

func (h *pausedEncounterSave) ProcessHook(next goredis.ProcessHook) goredis.ProcessHook {
	return func(ctx context.Context, cmd goredis.Cmder) error {
		if writesKey(cmd, h.key) {
			h.once.Do(func() {
				close(h.entered)
				select {
				case <-h.resume:
				case <-ctx.Done():
				}
			})
		}
		return next(ctx, cmd)
	}
}

// writesKey reports whether cmd writes key: a plain SET of it, or the fenced
// save's script (EVALSHA/EVAL sha-or-body numkeys key...), whose first key is
// the encounter blob (rpg-project#879 S12a).
func writesKey(cmd goredis.Cmder, key string) bool {
	args := cmd.Args()
	switch cmd.Name() {
	case "set":
		return len(args) > 1 && args[1] == key
	case "evalsha", "eval":
		return len(args) > 3 && args[3] == key
	}
	return false
}

type SessionSerializationSuite struct{ suite.Suite }

func TestSessionSerializationSuite(t *testing.T) { suite.Run(t, new(SessionSerializationSuite)) }

func (s *SessionSerializationSuite) TestSameSessionReadsAndMovesWaitForCommittedState() {
	s.proveSerialization(nil)
}

func (s *SessionSerializationSuite) TestManagersSharingACoordinatorReadEachOthersCommittedState() {
	s.proveSerialization(sessionorch.NewInProcessSessionLocker())
}

func (s *SessionSerializationSuite) proveSerialization(locker sdk.SessionLocker) {
	h := newAcceptanceHarness(s.T())
	other := h.manager.Manager
	if locker != nil {
		cfg := sessionorch.Config{Redis: h.redis, WorldStatuses: worldStatusesOn(h.redis), Characters: h.charRepo, Dice: testDice{}, Locker: locker}
		first, err := sessionorch.New(cfg)
		s.Require().NoError(err)
		second, err := sessionorch.New(cfg)
		s.Require().NoError(err)
		h.manager = first
		other = second.Manager
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_, err := h.charRepo.Create(ctx, characterrepo.CreateInput{
		Character: &entities.Character{Data: armedFighter("alice", "player-alice")},
	})
	s.Require().NoError(err)
	// A launch stores the run's world under the run's own id.
	const run = "serialized-run"
	h.launch(s.T(), run, buildThreeRoomTomb(s.T()), seatAt("alice", 1, 1))

	hook := &pausedEncounterSave{
		key: "session-enc:v1alpha3:" + run, entered: make(chan struct{}), resume: make(chan struct{}),
	}
	var resumeOnce sync.Once
	resume := func() { resumeOnce.Do(func() { close(hook.resume) }) }
	defer resume()
	h.redis.AddHook(hook)

	first := make(chan error, 1)
	go func() {
		_, moveErr := h.manager.Manager.Move(ctx, &sdk.MoveInput{
			Session: run, Member: "alice", Path: []spatial.Position{at(2, 1)},
		})
		first <- moveErr
	}()
	select {
	case <-hook.entered:
	case early := <-first:
		s.FailNow("move returned before its encounter save", "%v", early)
	case <-ctx.Done():
		s.FailNow("move never reached its encounter save")
	}

	waiting, stopWaiting := context.WithTimeout(ctx, 100*time.Millisecond)
	defer stopWaiting()
	_, err = other.Where(waiting, &sdk.WhereInput{Session: run, Member: "alice"})
	s.ErrorIs(err, context.DeadlineExceeded, "a read must wait, not report the pre-move position")

	second := make(chan error, 1)
	go func() {
		_, moveErr := other.Move(ctx, &sdk.MoveInput{
			Session: run, Member: "alice", Path: []spatial.Position{at(3, 1)},
		})
		second <- moveErr
	}()
	// With the old unguarded host this returns a broken-path refusal: (3,1)
	// is not adjacent to the OLD (1,1). Under exclusion it waits for (2,1).
	select {
	case early := <-second:
		s.Fail("second move ran before the first committed", "%v", early)
		second <- early
	case <-time.After(100 * time.Millisecond):
	}
	resume()
	for _, completed := range []<-chan error{first, second} {
		select {
		case moveErr := <-completed:
			s.Require().NoError(moveErr)
		case <-ctx.Done():
			s.FailNow("guard was not released")
		}
	}
	where, err := h.manager.Manager.Where(ctx, &sdk.WhereInput{Session: run, Member: "alice"})
	s.Require().NoError(err)
	s.Equal(at(3, 1), where.Position)
}

// TestLocker_SessionsDoNotShareAKey is server at scale R2 (rpg-project#753):
// a verb on one session holds that session's guard and nothing wider. One
// session's Move is paused inside its guard, at its encounter save; a Move on
// another session runs to completion meanwhile, while a read on the paused
// session still waits for its committed state.
func TestLocker_SessionsDoNotShareAKey(t *testing.T) {
	suite.Run(t, new(SessionsDoNotShareAKeySuite))
}

type SessionsDoNotShareAKeySuite struct{ suite.Suite }

func (s *SessionsDoNotShareAKeySuite) TestTwoSessionsVerbsInterleave() {
	h := newAcceptanceHarness(s.T())
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for id, player := range map[string]string{"alice": "player-alice", "bob": "player-bob"} {
		_, err := h.charRepo.Create(ctx, characterrepo.CreateInput{
			Character: &entities.Character{Data: armedFighter(id, player)},
		})
		s.Require().NoError(err)
	}
	const slow, fast = "slow-run", "fast-run"
	h.launch(s.T(), slow, buildThreeRoomTomb(s.T()), seatAt("alice", 1, 1))
	h.launch(s.T(), fast, buildThreeRoomTomb(s.T()), seatAt("bob", 1, 1))

	hook := &pausedEncounterSave{
		key: "session-enc:v1alpha3:" + slow, entered: make(chan struct{}), resume: make(chan struct{}),
	}
	var resumeOnce sync.Once
	resume := func() { resumeOnce.Do(func() { close(hook.resume) }) }
	defer resume()
	h.redis.AddHook(hook)

	paused := make(chan error, 1)
	go func() {
		_, moveErr := h.manager.Manager.Move(ctx, &sdk.MoveInput{
			Session: slow, Member: "alice", Path: []spatial.Position{at(2, 1)},
		})
		paused <- moveErr
	}()
	select {
	case <-hook.entered:
	case early := <-paused:
		s.FailNow("move returned before its encounter save", "%v", early)
	case <-ctx.Done():
		s.FailNow("move never reached its encounter save")
	}

	// The other session's verb is not behind the paused one.
	other, stopOther := context.WithTimeout(ctx, 2*time.Second)
	defer stopOther()
	_, err := h.manager.Manager.Move(other, &sdk.MoveInput{
		Session: fast, Member: "bob", Path: []spatial.Position{at(2, 1)},
	})
	s.Require().NoError(err, "a verb on another session runs while this one holds its guard")
	where, err := h.manager.Manager.Where(other, &sdk.WhereInput{Session: fast, Member: "bob"})
	s.Require().NoError(err)
	s.Equal(at(2, 1), where.Position)

	// The paused session itself is still guarded.
	waiting, stopWaiting := context.WithTimeout(ctx, 100*time.Millisecond)
	defer stopWaiting()
	_, err = h.manager.Manager.Where(waiting, &sdk.WhereInput{Session: slow, Member: "alice"})
	s.ErrorIs(err, context.DeadlineExceeded, "the paused session's own read still waits")

	resume()
	select {
	case moveErr := <-paused:
		s.Require().NoError(moveErr)
	case <-ctx.Done():
		s.FailNow("guard was not released")
	}
	where, err = h.manager.Manager.Where(ctx, &sdk.WhereInput{Session: slow, Member: "alice"})
	s.Require().NoError(err)
	s.Equal(at(2, 1), where.Position)
}
