package session_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
	storypb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha2"
	sessionorch "github.com/KirkDiggler/rpg-api/internal/orchestrators/session"
	sdk "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/session"
)

// holdsTableOffers is whether any message under m (any act, event or record
// entry, however deep) has a TableOffers in it.
func holdsTableOffers(m protoreflect.Message) bool {
	found := false
	m.Range(func(fd protoreflect.FieldDescriptor, v protoreflect.Value) bool {
		switch {
		case fd.IsMap():
			if fd.MapValue().Message() != nil {
				v.Map().Range(func(_ protoreflect.MapKey, mv protoreflect.Value) bool {
					found = found || holdsTableOffers(mv.Message())
					return !found
				})
			}
		case fd.Message() == nil:
		case fd.IsList():
			for i := 0; i < v.List().Len() && !found; i++ {
				found = holdsTableOffers(v.List().Get(i).Message())
			}
		default:
			found = holdsTableOffers(v.Message())
		}
		return !found
	})

	return found || m.Descriptor().FullName() == (&storypb.TableOffers{}).ProtoReflect().Descriptor().FullName()
}

// offersOf is a table's offered moves by name.
func offersOf(table *storypb.GameTable) []string {
	names := make([]string, 0, len(table.GetOffers().GetMoves()))
	for _, move := range table.GetOffers().GetMoves() {
		names = append(names, move.GetMove())
	}
	return names
}

// sendsWord is the enum value a session word names: the arm's own name, upper
// case, so this test does not use the converter's table.
func sendsWord(word string) storypb.TableMoveSend {
	return storypb.TableMoveSend(storypb.TableMoveSend_value["TABLE_MOVE_SEND_"+strings.ToUpper(word)])
}

// sessionOffers is what the session itself says a member may do at the table.
func sessionOffers(t *testing.T, s *cheatScene, who string) *sdk.TableOffers {
	t.Helper()
	out, err := s.h.manager.Manager.Tables(context.Background(), &sdk.TablesInput{Session: s.run, Member: who})
	require.NoError(t, err)
	offers := out.Offers[messHallTable]
	require.NotNil(t, offers, "the session built %s's list", who)

	return offers
}

// requireSpelled is every field of the session's list spelled on the wire.
func requireSpelled(t *testing.T, want *sdk.TableOffers, got *storypb.TableOffers, label string) {
	t.Helper()
	require.NotNil(t, got, "%s: offers are present", label)
	require.Len(t, got.GetMoves(), len(want.Moves), "%s: every move, in the session's order", label)
	for i, move := range want.Moves {
		wire := got.GetMoves()[i]
		require.Equal(t, move.Name, wire.GetMove(), "%s #%d move", label, i)
		require.Equal(t, sendsWord(move.Sends), wire.GetSends(), "%s #%d sends %q", label, i, move.Sends)
		require.NotEqual(t, storypb.TableMoveSend_TABLE_MOVE_SEND_UNSPECIFIED, wire.GetSends(), "%s #%d", label, i)
		require.Equal(t, int32(move.AtLeast), wire.GetAtLeast(), "%s #%d at_least", label, i)
		require.Equal(t, move.Skill, wire.GetSkill(), "%s #%d skill", label, i)
		require.Equal(t, move.UsesLeft != nil, wire.UsesLeft != nil, "%s #%d uses_left presence", label, i)
		if move.UsesLeft != nil {
			require.Equal(t, int32(*move.UsesLeft), wire.GetUsesLeft(), "%s #%d uses_left", label, i)
		}
		require.Equal(t, !move.NotBefore.IsZero(), wire.GetNotBefore() != nil, "%s #%d not_before presence", label, i)
		if !move.NotBefore.IsZero() {
			require.True(t, move.NotBefore.Equal(wire.GetNotBefore().AsTime()), "%s #%d not_before", label, i)
		}
		require.Len(t, wire.GetPieces(), len(move.Pieces), "%s #%d pieces", label, i)
		for j, piece := range move.Pieces {
			require.Equal(t, int32(piece), wire.GetPieces()[j], "%s #%d piece %d", label, i, j)
		}
		require.Len(t, wire.GetFaces(), len(move.Faces), "%s #%d faces", label, i)
		for j, face := range move.Faces {
			require.Equal(t, int32(face), wire.GetFaces()[j], "%s #%d face %d", label, i, j)
		}
	}
}

// TestAcceptance_AMoveAnswerAndATablesReadCarryTheViewersOwnOffers
// (rpg-project#1632): a real move's answer and a real tables read carry the
// offers the session built for that viewer, field by field, and never another
// seat's; a viewer who may make no move has them present and empty.
func TestAcceptance_AMoveAnswerAndATablesReadCarryTheViewersOwnOffers(t *testing.T) {
	s := newCheatSceneWith(t, "offers-run", nil, "dave")

	// Alice rolls: her answer carries her list, with the show waiting out the
	// game's beat from the roll's own instant, and the cheat's dice and faces.
	rolled := s.move("alice", rollReq())
	want := sessionOffers(t, s, "alice")
	requireSpelled(t, want, rolled.GetOffers(), "alice's move answer")
	names := offersOf(rolled)
	require.Contains(t, names, "show", "positive first: she has a roll under the cup to show")
	var show *storypb.TableMoveOffer
	for _, move := range rolled.GetOffers().GetMoves() {
		if move.GetSends() == storypb.TableMoveSend_TABLE_MOVE_SEND_SHOW {
			show = move
		}
	}
	require.NotNil(t, show.GetNotBefore(), "the show is offered from an instant")
	require.True(t, s.h.clock.Now().Add(3*time.Second).Equal(show.GetNotBefore().AsTime()), "the roll's own stamp plus the game's beat: %v", show.GetNotBefore().AsTime())
	var turn *storypb.TableMoveOffer
	for _, move := range rolled.GetOffers().GetMoves() {
		if move.GetSends() == storypb.TableMoveSend_TABLE_MOVE_SEND_TURN {
			turn = move
		}
	}
	require.NotNil(t, turn, "the table's own cheat is offered as a turn")
	require.Equal(t, "palm", turn.GetMove(), "move stays the table's own name")
	require.Equal(t, []int32{0, 1, 2, 3, 4}, turn.GetPieces(), "the dice under her cup, counted from 0")
	require.Equal(t, []int32{1, 2, 3, 4, 5, 6}, turn.GetFaces(), "the faces, counted from 1")

	// The same viewer's tables read says the same; another viewer's read does not.
	requireSpelled(t, want, s.read("alice").GetOffers(), "alice's read")
	bobWant := sessionOffers(t, s, "bob")
	bobRead := s.read("bob")
	requireSpelled(t, bobWant, bobRead.GetOffers(), "bob's read")
	require.NotContains(t, offersOf(bobRead), "show", "bob is not offered alice's show")
	require.NotEqual(t, offersOf(s.read("alice")), offersOf(bobRead), "each viewer's list is their own")

	// And the list answer carries them on every table it lists.
	listed, err := s.h.handler.ListTables(ctxFor("alice"), &sessionpb.ListTablesRequest{Session: s.run, Member: "alice"})
	require.NoError(t, err)
	require.NotEmpty(t, listed.GetTables())
	for _, table := range listed.GetTables() {
		requireSpelled(t, want, table.GetOffers(), "alice's list "+table.GetId())
	}

	// A viewer who may make no move: the table is closed to the unseated, so
	// dave, who has no seat, is offered nothing, and the answer says it was built.
	require.Contains(t, offersOf(s.read("dave")), "sit", "positive first: while it is open, dave is offered a seat")
	repo := sessionorch.NewSessionRepository(s.h.redis, time.Hour)
	stored, err := repo.GetSession(context.Background(), s.run)
	require.NoError(t, err)
	stored.Tables[0].Closed = true
	require.NoError(t, repo.SaveSession(context.Background(), stored))
	closed := s.read("dave")
	require.NotNil(t, closed.GetOffers(), "no move is PRESENT, not absent")
	require.Empty(t, closed.GetOffers().GetMoves(), "and empty")
	require.NotEmpty(t, offersOf(s.read("alice")), "while a seated player still has hers")
}

// TestAcceptance_NoStepActOrRecordCarriesOffers: positive first, the answer of
// a real move carries offers; then every step, act and record entry the same
// move produced for everyone has no TableOffers anywhere in it, and no step's
// table has as_of either.
func TestAcceptance_NoStepActOrRecordCarriesOffers(t *testing.T) {
	s := newCheatScene(t, "offers-steps-run", nil)

	var moved *storypb.GameTable
	streams := s.watchEach(func() { moved = s.move("alice", rollReq()) })
	require.NotNil(t, moved.GetOffers(), "positive first: the mover's answer carries offers")
	require.NotNil(t, moved.GetAsOf())
	require.NotEmpty(t, stepsOfKind(streams["alice"], storypb.TableStepKind_TABLE_STEP_KIND_ROLLED), "precondition: the move told a step")

	told := 0
	for who, acts := range streams {
		for _, act := range acts {
			told++
			require.False(t, holdsTableOffers(act.ProtoReflect()), "%s: no act of the stream holds offers", who)
		}
		for _, step := range tableSteps(acts) {
			require.Nil(t, step.GetTable().GetOffers(), "%s: a step's table", who)
			require.Nil(t, step.GetTable().GetAsOf(), "%s: a step's table has no as_of", who)
		}
	}
	require.Positive(t, told, "precondition: acts reached the table")
	for _, who := range []string{"alice", "bob", "carol"} {
		story := s.story(who)
		require.NotEmpty(t, tableSteps(story), "precondition: %s's catch-up holds steps", who)
		for _, act := range story {
			require.False(t, holdsTableOffers(act.ProtoReflect()), "%s's story", who)
		}
	}
	page, err := s.records(true).GetRecord(ctxFor("alice"), &storypb.GetRecordRequest{Session: s.run, Limit: 500})
	require.NoError(t, err)
	require.NotEmpty(t, page.GetEvents(), "precondition: the record has entries")
	for _, evt := range page.GetEvents() {
		require.False(t, holdsTableOffers(evt.ProtoReflect()), "no record entry holds offers")
	}
	require.True(t, holdsTableOffers(proto.Message(moved).ProtoReflect()), "the walker does find offers where they are")
}

// TestAcceptance_ALimitedCheatsUsesLeftIsOnTheWire: the cheat site with one
// turn a hand, so a real uses_left (rpg-project#1632 review). A move with no
// limit has it absent; the limited cheat offer has it present with its number.
func TestAcceptance_ALimitedCheatsUsesLeftIsOnTheWire(t *testing.T) {
	s := newCheatScene(t, "offers-limit-run", limitOf(1))

	rolled := s.move("alice", rollReq())
	requireSpelled(t, sessionOffers(t, s, "alice"), rolled.GetOffers(), "alice's move answer")
	var limited, unlimited int
	for _, move := range rolled.GetOffers().GetMoves() {
		if move.GetSends() == storypb.TableMoveSend_TABLE_MOVE_SEND_TURN {
			require.NotNil(t, move.UsesLeft, "the limited cheat says how many uses are left")
			require.Equal(t, int32(1), move.GetUsesLeft())
			limited++
			continue
		}
		require.Nil(t, move.UsesLeft, "%s has no limit: absent, not zero", move.GetMove())
		unlimited++
	}
	require.Equal(t, 1, limited, "positive first: the cheat is offered once")
	require.Positive(t, unlimited, "and other moves are offered beside it")
}
