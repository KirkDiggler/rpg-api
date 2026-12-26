package session_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/encounter"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
	storypb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha2"

	"github.com/KirkDiggler/rpg-api/internal/auth"
	recordhandler "github.com/KirkDiggler/rpg-api/internal/handlers/dnd5e/session/v1alpha2"
)

// A STATUS THAT IS GIVEN IS TOLD, OVER THE WIRE (rpg-project#1603, story
// #1448): the session module's site testdata/a-status-that-is-given-walk.yaml
// is read from the pinned module as test data and played through the
// handlers. Sheets are saved and the site launched BEFORE the first door;
// after that only doors change state: Speak (a line), Move (a walk behind the
// corner wall), Activate (a tonic). Dice are never decided: nothing here rolls
// a d20 that matters.
//
// What the wire carries for a giving is a condition-applied RESULT on an
// activation act (no state change): a line's giving is an act with an empty
// ability; the story is read through StoryHandler.GetStory and the run's
// record through RecordService.GetRecord (development mode, in-process).

const (
	givenWalkSite = "a-status-that-is-given-walk"
	drunkName     = "Drunk"
	// statusGivenKind is the activation result kind of a status given: the
	// encounter's word, crossing the wire verbatim as result.kind.
	statusGivenKind = string(encounter.ResultStatusGiven)
)

func pbAxial(q, r int) *sessionpb.Position { return pbAt(q+(r-(r&1))/2, r) }

// toldTo is every condition-applied result in the member's story whose holder
// (the result's target) is holder, with the act that carries it: the one
// reader of what the wire told a member of a holder's giving.
func (s *statusScene) toldTo(member, holder string) []givenOnWire {
	s.t.Helper()
	var out []givenOnWire
	for _, a := range storyOf(s.ctx(member), s.t, s.h.story, statusRun, member) {
		for _, r := range a.GetActivate().GetResults() {
			if r.GetKind() == statusGivenKind && r.GetTarget().GetId() == holder {
				out = append(out, givenOnWire{act: a, result: r})
			}
		}
	}
	return out
}

// toldAll is every condition-applied result in the member's story, whoever
// holds it.
func (s *statusScene) toldAll(member string) []givenOnWire {
	s.t.Helper()
	var out []givenOnWire
	for _, a := range storyOf(s.ctx(member), s.t, s.h.story, statusRun, member) {
		for _, r := range a.GetActivate().GetResults() {
			if r.GetKind() == statusGivenKind {
				out = append(out, givenOnWire{act: a, result: r})
			}
		}
	}
	return out
}

type givenOnWire struct {
	act    *storypb.Act
	result *storypb.ActivationResult
}

// recordedGiven is one condition-applied entry of the run's whole record, with
// who it was told to: the one reader of the record.
type recordedGiven struct {
	Actor, Name string
	Audience    []string
}

func (s *statusScene) recordGiven() []recordedGiven {
	s.t.Helper()
	rh, err := recordhandler.New(&recordhandler.HandlerConfig{Manager: s.h.manager.Manager, Broker: s.h.manager.RecordBroker, Enabled: true})
	require.NoError(s.t, err)
	ctx := auth.WithPlayerID(context.Background(), "player-onlooker")
	var out []recordedGiven
	after := ""
	for {
		page, err := rh.GetRecord(ctx, &storypb.GetRecordRequest{Session: statusRun, AfterId: after})
		require.NoError(s.t, err)
		for _, e := range page.GetEvents() {
			after = e.GetId()
			if e.GetBeat() != encounter.BeatActivationResult {
				continue
			}
			var body struct {
				Actor  string `json:"actor"`
				Result struct {
					Kind string `json:"kind"`
					Name string `json:"name"`
				} `json:"result"`
			}
			require.NoError(s.t, json.Unmarshal(e.GetFieldsJson(), &body))
			if body.Result.Kind == statusGivenKind {
				out = append(out, recordedGiven{Actor: body.Actor, Name: body.Result.Name, Audience: e.GetAudience()})
			}
		}
		if !page.GetMore() {
			return out
		}
	}
}

func partyIDs(ps []*storypb.Party) []string {
	ids := make([]string, 0, len(ps))
	for _, p := range ps {
		ids = append(ids, p.GetId())
	}
	return ids
}

// Test 1. A line with no words of its own gives alice Drunk: her story carries
// exactly one entry by its name (the result of an activation act; its empty
// ability and absent detail are read, not asserted); bob, who sees her, carries exactly one of his own
// senses; carol, who walked behind the corner wall, carries it only through
// her friends (the shared view), and the record's audience names who was told.
//
// Carol first uses a quick tonic so her reader has returned an entry before it
// is asked what else she carries. All state after launch is reached through
// doors: Speak (carol's line, alice's line), Move (carol's walk), Activate.
// Asserted: every field below, read from what GetStory and GetRecord handed
// back. Logged only: nothing. Read but NOT asserted: the empty ability name,
// the absent detail and carol's own senses. No absence is asserted here: each
// claim is an exact count or an exact list.
func TestAcceptance_AStatusGivenByALineIsToldOnceByItsNameOverTheWire(t *testing.T) {
	s := newStatusScene(t, givenWalkSite, []string{"alice", "bob", "carol"})
	s.say("carol", "give-quick-tonic")
	moved := walkAs(t, s.h, statusRun, "carol", playerOf("carol"), []*sessionpb.Position{
		pbAxial(-6, 11), pbAxial(-6, 10), pbAxial(-6, 9), pbAxial(-6, 8), pbAxial(-7, 8), pbAxial(-7, 7), pbAxial(-6, 7),
	})
	require.Equal(t, sessionpb.MovementStatus_MOVEMENT_STATUS_COMPLETED, moved.GetStatus(), "carol walks behind the corner wall: %s", moved.GetStopReason())
	require.NoError(t, s.activateErr("carol", quickTonic))

	// The positive for carol's reader: her own giving, one entry, by name.
	own := s.toldTo("carol", "carol")
	require.Len(t, own, 1, "carol's reader returns her own giving")
	require.Equal(t, bullStrength, own[0].result.GetName())

	s.say("alice", "drink-me")

	mine := s.toldTo("alice", "alice")
	require.Len(t, mine, 1, "exactly one entry for the giving in alice's story")
	r := mine[0].result
	require.Equal(t, drunkName, r.GetName(), "by the status's own name")
	require.Equal(t, statusGivenKind, r.GetKind())
	require.Equal(t, "alice", r.GetTarget().GetId())
	// The source is the giver, the entity the status came from
	// (sdk.ActivationResult.Giver), never the opaque link it is held under.
	require.Equal(t, "guard-1", r.GetSourceId())
	require.Equal(t, "speak", mine[0].act.GetVerb(), "it rides the line's act")
	require.NotNil(t, mine[0].act.GetActivate().GetAbility(), "the act carries an ability message (its emptiness is read, not asserted)")
	require.Equal(t, "alice", mine[0].act.GetActivate().GetBy().GetId())

	seen := s.toldTo("bob", "alice")
	require.Len(t, seen, 1, "bob, who sees alice, carries exactly one entry")
	require.Equal(t, drunkName, seen[0].result.GetName())

	// Carol did not see alice: the entry reaches her through her friends.
	through := s.toldTo("carol", "alice")
	require.Len(t, through, 1, "carol carries the entry once, through her friends")
	require.Equal(t, drunkName, through[0].result.GetName())
	require.ElementsMatch(t, []string{"alice", "bob"}, partyIDs(through[0].act.GetPerceived().GetVia()), "named as coming through alice and bob")

	// The record says who was told: carol is not in the audience.
	recorded := s.recordGiven()
	require.Equal(t, []recordedGiven{
		{Actor: "carol", Name: bullStrength, Audience: []string{"carol"}},
		{Actor: "alice", Name: drunkName, Audience: []string{"alice", "bob", "guard-1", "sparrer"}},
	}, recorded, "the record's entries, in order, with who each was told to")
}

// Test 2. A line gives the creature spoken to a status: no member's story
// gains an entry for it; the run's record carries exactly one, with nobody
// told. Alice first gives herself the same status, so every reader has
// returned an entry before the creature's giving.
//
// How: Speak twice (drink-me, drink-guard). Asserted: counts and lists read
// from GetStory and GetRecord; the audience is read as a field of an entry the
// same record reader returned (alice's, with members in it, is compared first).
func TestAcceptance_AStatusGivenToTheCreatureSpokenToIsInTheRecordAndToldToNoMemberOverTheWire(t *testing.T) {
	s := newStatusScene(t, givenWalkSite, []string{"alice", "bob"})
	s.say("alice", "drink-me")
	require.Len(t, s.toldAll("alice"), 1, "alice's reader returns her own giving")
	require.Len(t, s.toldAll("bob"), 1, "bob's reader returns it too")
	require.Equal(t, []recordedGiven{
		{Actor: "alice", Name: drunkName, Audience: []string{"alice", "bob", "guard-1", "sparrer"}},
	}, s.recordGiven(), "the record's reader returns alice's, told to those who see her")

	s.say("alice", "drink-guard")

	for _, member := range []string{"alice", "bob"} {
		all := s.toldAll(member)
		require.Len(t, all, 1, "%s's story carries exactly one giving, still alice's", member)
		require.Equal(t, "alice", all[0].result.GetTarget().GetId())
	}
	recorded := s.recordGiven()
	require.Equal(t, []recordedGiven{
		{Actor: "alice", Name: drunkName, Audience: []string{"alice", "bob", "guard-1", "sparrer"}},
		{Actor: "guard-1", Name: drunkName, Audience: nil},
	}, recorded, "the record holds alice's and exactly one for the creature, told to nobody")
}
