package session_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
)

// oldShapeGame is the game of a table settled in the old words, as a run saved
// before the written game stored it (taken from a real run saved at dev 43dde467):
// the dice rules and the cheat list, no written game.
const oldShapeGame = `{"id":"ladys-favor","name":"Lady's Favor","rules":{"Dice":5,"Sides":6,"KeepAtLeast":1,"FaceScores":[1,2,0,4,5,6],"Low":true},"slots":["Wish","Wager","Leap","Favor","Fortune"],"roll_beat_seconds":3,"cheats":[{"name":"palm","kind":"turn","skill":"sleight-of-hand"}]}`

// An old-shape saved run (rpg-project#1682): a table saved in the old words is
// refused by name, for the whole table list and for a move, and says to start a new
// run; the rest of the run (the view, the story) reads on.
func TestOldShape_ASavedTableInTheOldWordsIsRefusedByNameAndTheRestOfTheRunReads(t *testing.T) {
	const run = "old-shape-run"
	s := newCheatScene(t, run, nil)
	require.Len(t, s.read("alice").GetSeats(), 5, "positive first: the written table lists and reads (two guards, three players)")

	// the run as an older server saved it: the table's settings in the old words.
	ctx := context.Background()
	key := "session:v1alpha1:" + run
	raw, err := s.h.redis.Get(ctx, key).Result()
	require.NoError(t, err)
	var saved map[string]json.RawMessage
	require.NoError(t, json.Unmarshal([]byte(raw), &saved))
	var tables []map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(saved["tables"], &tables))
	var settings map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(tables[0]["settings"], &settings))
	settings["game"] = json.RawMessage(oldShapeGame)
	settings["cheats"] = json.RawMessage(`["palm"]`)
	tables[0]["settings"], err = json.Marshal(settings)
	require.NoError(t, err)
	saved["tables"], err = json.Marshal(tables)
	require.NoError(t, err)
	rewritten, err := json.Marshal(saved)
	require.NoError(t, err)
	require.NoError(t, s.h.redis.Set(ctx, key, rewritten, 0).Err())

	const sentence = "This table was saved before the table changed; start a new run to play at it."
	listed, err := s.h.handler.ListTables(ctxFor("alice"), &sessionpb.ListTablesRequest{Session: run, Member: "alice"})
	require.NoError(t, err, "the list no longer fails whole")
	require.Empty(t, listed.GetTables())
	require.Len(t, listed.GetRefused(), 1)
	require.Equal(t, sentence, listed.GetRefused()[0].GetWords())
	refusedAs(t, "a move", s.moveErr("alice", rollReq()), codes.FailedPrecondition, sentence)

	view, err := s.h.handler.GetView(ctxFor("alice"), &sessionpb.GetViewRequest{Session: run, Member: "alice"})
	require.NoError(t, err, "the rest of the run reads")
	require.NotNil(t, view)
	require.NotEmpty(t, s.story("alice"), "and so does the story")
}
