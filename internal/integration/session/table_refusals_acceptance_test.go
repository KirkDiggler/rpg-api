package session_test

import (
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
	"github.com/KirkDiggler/rpg-api/internal/entities"
	sessionorch "github.com/KirkDiggler/rpg-api/internal/orchestrators/session"
	characterrepo "github.com/KirkDiggler/rpg-api/internal/repositories/character"
	"github.com/KirkDiggler/rpg-api/internal/sessionworld"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/currency"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/tableplay"
	"github.com/KirkDiggler/rpg-toolkit/tools/spatial"
)

// The refusals of the newest table (rpg-project#1632): every refusal the
// session can give at a table reaches a client as the session's sentence with
// a status that is never Internal. Each row below makes a real refusal happen
// in a real run and reads what the handler answers.

const (
	sentenceOldTable = "This table was saved before the table changed; start a new run to play at it."
	sentenceNoTable  = "There is no such table in this run."
)

// refusedAs asserts the handler refused with code and that the player reads
// sentence, and never Internal.
func refusedAs(t *testing.T, label string, err error, code codes.Code, sentence string) {
	t.Helper()
	require.Error(t, err, label)
	st, ok := status.FromError(err)
	require.True(t, ok, "%s: a gRPC status", label)
	require.NotEqual(t, codes.Internal, st.Code(), "%s: never Internal: %s", label, st.Message())
	require.Equal(t, code, st.Code(), "%s: %s", label, st.Message())
	require.Contains(t, st.Message(), sentence, label)
}

func leaveReq() *sessionpb.TableMoveRequest {
	return &sessionpb.TableMoveRequest{Move: &sessionpb.TableMoveRequest_Leave{Leave: &sessionpb.TableLeave{}}}
}

func keepReq(picks ...int32) *sessionpb.TableMoveRequest {
	return &sessionpb.TableMoveRequest{Move: &sessionpb.TableMoveRequest_Keep{Keep: &sessionpb.TableKeep{Picks: picks}}}
}

// TestAcceptance_EveryTableRefusalIsTheSessionsSentence walks one hand and
// makes each refusal the table can give happen in its turn. Positive first: the
// moves that are right in the same hand are accepted.
func TestAcceptance_EveryTableRefusalIsTheSessionsSentence(t *testing.T) {
	s := newCheatSceneWith(t, "refusals-run", limitOf(1), "dave")
	fp, ia := codes.FailedPrecondition, codes.InvalidArgument

	// Before alice rolls.
	refusedAs(t, "not your turn", s.moveErr("bob", rollReq()), fp, "It is not your turn at this table.")
	refusedAs(t, "hand open", s.moveErr("alice", dealReq()), fp, "A hand is being played, so a new one cannot be dealt until it ends.")
	refusedAs(t, "already seated", s.moveErr("bob", sitReq()), fp, "You are already sitting at this table.")
	refusedAs(t, "no cup to show", s.moveErr("alice", showReq()), fp, "You have no roll under the cup to show.")
	refusedAs(t, "must roll first (bad table move)", s.moveErr("alice", keepAllReq()), ia, "You must roll your dice first.")
	refusedAs(t, "not at the table", s.moveErr("dave", rollReq()), fp, "You are not sitting at this table. Sit down first.")
	refusedAs(t, "no such table", tableMoveErr(s, "alice", "no-such-table", rollReq()), codes.NotFound, sentenceNoTable)

	// Alice rolls (the right move), then the refusals that come with a roll under the cup.
	require.NotNil(t, s.move("alice", rollReq()).GetHand(), "positive first: the roll is accepted")
	refusedAs(t, "roll under an unshown cup", s.moveErr("alice", rollReq()), fp, "Show the roll under the cup to the table first.")
	refusedAs(t, "keep before the show", s.moveErr("alice", keepAllReq()), fp, "Show the roll under the cup to the table first.")
	refusedAs(t, "show before the beat", s.moveErr("alice", showReq()), fp, "The roll has not been under the cup long enough to show yet.")
	refusedAs(t, "bad face (bad table move)", s.moveErr("alice", turnReq(0, 99)), ia, "No die has that face. Turn a die to a face from 1 to 6.")
	refusedAs(t, "no such die (bad table move)", s.moveErr("alice", turnReq(9, 1)), ia, "There is no such die under your cup.")

	// One turn is the table game's limit: the second is refused as turned already.
	s.dice.queue(aliceCheat)
	require.NotNil(t, s.move("alice", turnReq(0, 1)).GetHand(), "positive first: a face the die has is accepted")
	s.dice.queue(aliceCheat)
	refusedAs(t, "second turn", s.moveErr("alice", turnReq(1, 2)), fp, "You have turned 1 die this hand, the most this table's game allows.")

	// After the beat.
	s.h.clock.Advance(4 * time.Second)
	s.move("alice", showReq())
	refusedAs(t, "bad pick (bad table move)", s.moveErr("alice", keepReq(9)), ia, "Those dice cannot be kept. Pick dice that are showing, each only once.")
	s.move("bob", watchReq())
	refusedAs(t, "second watch", s.moveErr("bob", watchReq()), fp, "You are already watching this hand.")
}

// undealtScene is alice and bob at the cheat site with the given silver in
// their wallets and NOBODY sitting yet.
func undealtScene(t *testing.T, run string, silver map[string]int) *cheatScene {
	t.Helper()
	dice := &cupDice{}
	h := newAcceptanceHarnessWithDice(t, dice)
	for _, id := range []string{"alice", "bob"} {
		data := armedFighter(id, "player-"+id)
		data.Wallet = currency.FromSilver(silver[id])
		_, err := h.charRepo.Create(context.Background(), characterrepo.CreateInput{Character: &entities.Character{Data: data}})
		require.NoError(t, err)
	}
	raw, err := os.ReadFile(cheatSiteFile)
	require.NoError(t, err)
	dungeon, err := sessionworld.Compile(raw)
	require.NoError(t, err)
	h.launchAtStart(t, run, dungeon.Spec, "alice", "bob")

	return &cheatScene{t: t, h: h, dice: dice, run: run}
}

// TestAcceptance_APlayerShortOfTheStakeReadsHowShort: the two-silver stake, one
// silver in her wallet.
func TestAcceptance_APlayerShortOfTheStakeReadsHowShort(t *testing.T) {
	s := undealtScene(t, "short-run", map[string]int{"alice": 1, "bob": 10})
	fp := codes.FailedPrecondition

	refusedAs(t, "no hand to roll in", s.moveErr("alice", rollReq()), fp, "You are not sitting at this table. Sit down first.")
	require.NotNil(t, s.move("alice", sitReq()), "positive first: she may sit")
	refusedAs(t, "no hand yet", s.moveErr("alice", rollReq()), fp, "No hand is being played. Someone must deal first.")
	refusedAs(t, "short of the stake", s.moveErr("alice", dealReq()), fp, "You are 1 sp short of the 2 sp stake, so you cannot be dealt in.")

	// The same table deals when a player who can cover it asks.
	s.move("bob", sitReq())
	require.NotNil(t, s.move("bob", dealReq()).GetHand(), "positive first: a player with the coin deals")
}

// oldRunFixture is a sitting stored by session v0.275.2, before the table held
// its guards' coin on their sheets, copied from that module's own test data.
const oldRunFixture = "testdata/table_sitting_v0.275.2.json"

// TestAcceptance_ARunSavedBeforeTheChangeSaysSoAtTheTableAndPlaysOn: the
// table is left out of the list and named in `refused` with the old-table sentence
// (rpg-project#1683; before, the whole list failed), a table move for any move is
// refused with it and FAILED_PRECONDITION, and every other call of the run works.
func TestAcceptance_ARunSavedBeforeTheChangeSaysSoAtTheTableAndPlaysOn(t *testing.T) {
	s := newCheatScene(t, "old-run", nil)
	ctx := ctxFor("alice")

	// Positive first: before the run is saved in the old shape the table lists
	// and a move at it is accepted.
	listed, err := s.h.handler.ListTables(ctx, &sessionpb.ListTablesRequest{Session: s.run, Member: "alice"})
	require.NoError(t, err)
	require.Len(t, listed.GetTables(), 1, "precondition: the new run's table is listed")

	raw, err := os.ReadFile(oldRunFixture)
	require.NoError(t, err)
	require.Contains(t, string(raw), `"purses"`, "precondition: the fixture is the old shape")
	var old tableplay.SittingData
	require.NoError(t, json.Unmarshal(raw, &old))
	repo := sessionorch.NewSessionRepository(s.h.redis, time.Hour)
	stored, err := repo.GetSession(context.Background(), s.run)
	require.NoError(t, err)
	require.Len(t, stored.Tables, 1)
	stored.Tables[0] = old
	require.NoError(t, repo.SaveSession(context.Background(), stored))

	// The table's own calls say it is old, in the session's words.
	fp := codes.FailedPrecondition
	// the list no longer fails whole (rpg-project#1683): the old table is left out of
	// `tables` and named in `refused` with the session's sentence.
	listed, err = s.h.handler.ListTables(ctx, &sessionpb.ListTablesRequest{Session: s.run, Member: "alice"})
	require.NoError(t, err)
	require.Empty(t, listed.GetTables())
	require.Len(t, listed.GetRefused(), 1)
	require.Equal(t, messHallTable, listed.GetRefused()[0].GetTableId())
	require.Equal(t, sentenceOldTable, listed.GetRefused()[0].GetWords())
	for name, req := range map[string]*sessionpb.TableMoveRequest{"sit": sitReq(), "deal": dealReq(), "roll": rollReq(), "leave": leaveReq()} {
		refusedAs(t, "table move "+name, s.moveErr("alice", req), fp, sentenceOldTable)
	}
	listed, err = s.h.handler.ListTables(ctxFor("bob"), &sessionpb.ListTablesRequest{Session: s.run, Member: "bob"})
	require.NoError(t, err)
	require.Len(t, listed.GetRefused(), 1, "another player is told the same")
	require.Equal(t, sentenceOldTable, listed.GetRefused()[0].GetWords())

	// Everything else of the run still works: reading what she can do, walking,
	// and leaving the run.
	_, err = s.h.handler.Afford(ctx, &sessionpb.AffordRequest{Session: s.run, Member: "alice"})
	require.NoError(t, err, "what she can do is still read")
	where, err := s.h.handler.GetWhere(ctx, &sessionpb.GetWhereRequest{Session: s.run, Member: "alice"})
	require.NoError(t, err)
	grid := spatial.NewAxialHexGrid(spatial.AxialHexGridConfig{SpanWidth: 1e6, SpanHeight: 1e6})
	walked := false
	for _, n := range grid.GetNeighbors(spatial.Position{X: where.GetPosition().GetX(), Y: where.GetPosition().GetY()}) {
		if _, err = s.h.handler.Move(ctx, &sessionpb.MoveRequest{Session: s.run, Member: "alice", Path: []*sessionpb.Position{{X: n.X, Y: n.Y}}}); err == nil {
			walked = true
			break
		}
	}
	require.True(t, walked, "she can still walk")
	after, err := s.h.handler.GetWhere(ctx, &sessionpb.GetWhereRequest{Session: s.run, Member: "alice"})
	require.NoError(t, err)
	require.NotEqual(t, where.GetPosition(), after.GetPosition(), "and her walk moved her")
	_, err = s.h.handler.Exit(ctx, &sessionpb.ExitRequest{Session: s.run, Member: "alice"})
	require.NoError(t, err, "and she can leave the run")
}
