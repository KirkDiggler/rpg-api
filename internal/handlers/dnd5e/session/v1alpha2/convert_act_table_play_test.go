package sessionv1alpha2

import (
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	sdk "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/session"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/tableplay"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha2"
)

// rpg-project#1661 (S22e): a game's saving throw is told to the table as SAVED
// (the total, never a roll) and its working to the saver alone as SAVE_WORKING.
// The names are placeholders of ours; who is told is the toolkit's.

func TestTableStepToProto_ASavedStepCarriesTheMoveAndTheTotalAndNoRoll(t *testing.T) {
	got, err := tableStepToProto(sdk.TableStepAct{By: alice, Table: "mess-hall-table", Step: tableplay.Step{
		Kind: tableplay.StepSaved, Seat: "alice", Move: "drink (placeholder)", Total: 14, View: tableAfter()},
		Roll: tableDie}) // a roll fed to a saved step must not reach the wire: only the kinds that may carry one do
	require.NoError(t, err)
	require.Equal(t, sessionpb.TableStepKind_TABLE_STEP_KIND_SAVED, got.GetKind())
	require.Equal(t, "drink (placeholder)", got.GetMove())
	require.Equal(t, int32(14), got.GetTotal())
	require.Equal(t, "alice", got.GetSeatMemberId())
	require.Nil(t, got.GetRoll(), "a saved step never carries a roll")
}

func TestTableStepToProto_ASaveWorkingStepCarriesTheRoll(t *testing.T) {
	got, err := tableStepToProto(sdk.TableStepAct{By: alice, Table: "mess-hall-table", Roll: tableDie, Step: tableplay.Step{
		Kind: tableplay.StepSaveWorking, Seat: "alice", Move: "drink (placeholder)", Total: 4, View: tableAfter()}})
	require.NoError(t, err)
	require.Equal(t, sessionpb.TableStepKind_TABLE_STEP_KIND_SAVE_WORKING, got.GetKind())
	require.Equal(t, "drink (placeholder)", got.GetMove())
	require.NotNil(t, got.GetRoll(), "the working is the roll, as the watched step's is")
	want, err := rollToProto(tableDie)
	require.NoError(t, err)
	require.True(t, proto.Equal(want, got.GetRoll()))
}

func TestTableStepToProto_AMovedStepCarriesNoMove(t *testing.T) {
	got, err := tableStepToProto(sdk.TableStepAct{By: alice, Table: "mess-hall-table", Step: tableplay.Step{
		Kind: tableplay.StepSat, Seat: "alice", View: tableAfter()}})
	require.NoError(t, err, "positive first: a step with no move converts")
	require.Empty(t, got.GetMove())
}

func TestTableStepToProto_RecordOnlyStepsGetNoWireValueAndDrawNothing(t *testing.T) {
	for _, kind := range []tableplay.StepKind{tableplay.StepStatusRefused, tableplay.StepNothingApplied, tableplay.StepMoved} {
		got, err := tableStepToProto(sdk.TableStepAct{By: alice, Table: "mess-hall-table", Step: tableplay.Step{
			Kind: kind, Seat: "alice", View: tableAfter()}})
		require.NoError(t, err, kind)
		require.Equal(t, sessionpb.TableStepKind_TABLE_STEP_KIND_UNSPECIFIED, got.GetKind(), "%s has no wire value", kind)
	}
}

// THE ROLL IS GATED BY KIND, like payee and scores: only watched, turned and
// save_working may carry one; any other kind is sent without it even when the
// session's act holds one.
func TestTableStepToProto_ARollGoesOnTheWireOnlyForTheKindsThatMayCarryOne(t *testing.T) {
	for _, kind := range []tableplay.StepKind{tableplay.StepWatched, tableplay.StepTurned, tableplay.StepSaveWorking} {
		got, err := tableStepToProto(sdk.TableStepAct{By: alice, Table: "mess-hall-table", Roll: tableDie, Step: tableplay.Step{
			Kind: kind, Seat: "alice", View: tableAfter()}})
		require.NoError(t, err, kind)
		require.NotNil(t, got.GetRoll(), "%s carries its roll", kind)
	}
	for _, kind := range []tableplay.StepKind{
		tableplay.StepSaved, tableplay.StepRolled, tableplay.StepCupped, tableplay.StepShown, tableplay.StepSpotted,
		tableplay.StepKept, tableplay.StepSat, tableplay.StepStatusRefused, "cheated",
	} {
		got, err := tableStepToProto(sdk.TableStepAct{By: alice, Table: "mess-hall-table", Roll: tableDie, Step: tableplay.Step{
			Kind: kind, Seat: "alice", View: tableAfter()}})
		require.NoError(t, err, kind)
		require.Nil(t, got.GetRoll(), "%s is sent without a roll even when the act holds one", kind)
	}
}

// rpg-project#1677: a seat put out of the hand because its move failed is told as
// OUT, with the move that failed; a chosen leave stays FOLDED.
func TestTableStepToProto_AnOutStepCarriesTheMoveAndNoRoll(t *testing.T) {
	got, err := tableStepToProto(sdk.TableStepAct{By: alice, Table: "mess-hall-table", Roll: tableDie, Step: tableplay.Step{
		Kind: tableplay.StepOut, Seat: "alice", Move: "drink (placeholder)", View: tableAfter()}})
	require.NoError(t, err)
	require.Equal(t, sessionpb.TableStepKind_TABLE_STEP_KIND_OUT, got.GetKind())
	require.Equal(t, "drink (placeholder)", got.GetMove())
	require.Equal(t, "alice", got.GetSeatMemberId())
	require.Nil(t, got.GetRoll(), "an out step is sent without a roll even when the act holds one")

	// positive first: a kind that may carry a roll still does, on the same input.
	working, err := tableStepToProto(sdk.TableStepAct{By: alice, Table: "mess-hall-table", Roll: tableDie, Step: tableplay.Step{
		Kind: tableplay.StepSaveWorking, Seat: "alice", View: tableAfter()}})
	require.NoError(t, err)
	require.NotNil(t, working.GetRoll())

	folded, err := tableStepToProto(sdk.TableStepAct{By: alice, Table: "mess-hall-table", Step: tableplay.Step{
		Kind: tableplay.StepFolded, Seat: "alice", View: tableAfter()}})
	require.NoError(t, err)
	require.Equal(t, sessionpb.TableStepKind_TABLE_STEP_KIND_FOLDED, folded.GetKind(), "a chosen leave stays folded")
}

// rpg-project#1668: the viewer's own watch-next mark is never on a step's table,
// which is one view shared by everyone the step is told to.
func TestTableStepToProto_AStepsTableNeverCarriesTheWatchNextMark(t *testing.T) {
	view := tableAfter()
	view.WatchingNext = true
	got, err := tableStepToProto(sdk.TableStepAct{By: alice, Table: "mess-hall-table", Step: tableplay.Step{
		Kind: tableplay.StepSat, Seat: "alice", View: view}})
	require.NoError(t, err)
	require.False(t, got.GetTable().GetWatchingNext(), "a shared table never says whose seat is marked")
}

// rpg-project#1683: the marker's watch_next step is told as WATCH_NEXT, with no roll,
// total or move (it is not a kind that may carry a roll).
func TestTableStepToProto_AWatchNextStepCarriesNoRollTotalOrMove(t *testing.T) {
	got, err := tableStepToProto(sdk.TableStepAct{By: alice, Table: "mess-hall-table", Roll: tableDie, Step: tableplay.Step{
		Kind: tableplay.StepWatchNext, Seat: "alice", View: tableAfter()}})
	require.NoError(t, err)
	require.Equal(t, sessionpb.TableStepKind_TABLE_STEP_KIND_WATCH_NEXT, got.GetKind())
	require.Equal(t, "alice", got.GetSeatMemberId())
	require.Nil(t, got.GetRoll(), "no roll even when the act holds one")
	require.Zero(t, got.GetTotal())
	require.Empty(t, got.GetMove())
}

// A group step's one result (rpg-project#1605) is told to the whole table as
// GROUP_RESOLVED: the winner is the seat, the result the total, and how it was
// combined, what it was read against and whether it was met are method, target
// and met. The names are placeholders of ours.

func TestTableStepToProto_AGroupResolvedStepCarriesTheWinnerTheResultAndHowItWasRead(t *testing.T) {
	unmapped, err := tableStepToProto(sdk.TableStepAct{By: alice, Table: "kitchen-stove", Step: tableplay.Step{
		Kind: tableplay.StepMoved, Seat: "ana", Total: 17, Method: "best", Target: 11, Met: true, View: tableAfter()}})
	require.NoError(t, err)
	require.Equal(t, sessionpb.TableStepKind_TABLE_STEP_KIND_UNSPECIFIED, unmapped.GetKind(),
		"positive first: a kind with no row is UNSPECIFIED, so the next assertion cannot pass by a default")

	got, err := tableStepToProto(sdk.TableStepAct{By: alice, Table: "kitchen-stove", Step: tableplay.Step{
		Kind: tableplay.StepGroupResolved, Seat: "ana", Total: 17, Method: "best", Target: 11, Met: true, View: tableAfter()}})
	require.NoError(t, err)
	require.Equal(t, sessionpb.TableStepKind_TABLE_STEP_KIND_GROUP_RESOLVED, got.GetKind())
	require.Equal(t, "ana", got.GetSeatMemberId())
	require.Equal(t, int32(17), got.GetTotal())
	require.Equal(t, "best", got.GetMethod())
	require.Equal(t, int32(11), got.GetTarget())
	require.True(t, got.GetMet())
	require.Nil(t, got.GetRoll(), "a group result carries no roll")
}

func TestTableStepToProto_ATotalGroupResolvedStepHasNoWinnerAndAMissedTarget(t *testing.T) {
	got, err := tableStepToProto(sdk.TableStepAct{By: alice, Table: "kitchen-stove", Step: tableplay.Step{
		Kind: tableplay.StepGroupResolved, Total: 9, Method: "total", Target: 11, Met: false, View: tableAfter()}})
	require.NoError(t, err)
	require.Equal(t, sessionpb.TableStepKind_TABLE_STEP_KIND_GROUP_RESOLVED, got.GetKind())
	require.Empty(t, got.GetSeatMemberId(), "no winner")
	require.Equal(t, int32(9), got.GetTotal())
	require.Equal(t, "total", got.GetMethod())
	require.Equal(t, int32(11), got.GetTarget())
	require.False(t, got.GetMet())
}

func TestTableStepToProto_AStepOfAnyOtherKindCarriesNoMethodTargetOrMet(t *testing.T) {
	got, err := tableStepToProto(sdk.TableStepAct{By: alice, Table: "mess-hall-table", Step: tableplay.Step{
		Kind: tableplay.StepSat, Seat: "alice", View: tableAfter()}})
	require.NoError(t, err)
	require.Empty(t, got.GetMethod())
	require.Zero(t, got.GetTarget())
	require.False(t, got.GetMet())
}
