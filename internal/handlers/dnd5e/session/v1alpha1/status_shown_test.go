package sessionv1alpha1

import (
	"context"
	"reflect"
	"testing"

	"github.com/stretchr/testify/suite"
	"go.uber.org/mock/gomock"
	"google.golang.org/protobuf/proto"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
	"github.com/KirkDiggler/rpg-api/internal/auth"
	sessionmock "github.com/KirkDiggler/rpg-api/internal/handlers/dnd5e/session/v1alpha1/mock"
	sdk "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/session"
)

// StatusShownHandlerSuite proves the roster on the wire carries what a held
// status shows exactly as the session's roster row says it (rpg-project#1715):
// the server is a translator, it looks nothing up and filters nothing.
type StatusShownHandlerSuite struct {
	suite.Suite
	manager *sessionmock.MockManager
	handler *Handler
	ctx     context.Context
}

func TestStatusShownHandlerSuite(t *testing.T) { suite.Run(t, new(StatusShownHandlerSuite)) }

func (s *StatusShownHandlerSuite) SetupTest() {
	ctrl := gomock.NewController(s.T())
	s.manager = sessionmock.NewMockManager(ctrl)
	s.handler = &Handler{manager: s.manager, characters: anyMemberOwnedBy(ctrl, "alice")}
	s.ctx = auth.WithPlayerID(context.Background(), "alice")
}

func (s *StatusShownHandlerSuite) roster(members ...sdk.PublicMember) []*sessionpb.PublicMemberInfo {
	s.manager.EXPECT().Roster(gomock.Any(), &sdk.RosterInput{Session: "run", Member: "hero", Player: "alice"}).Return(&sdk.RosterOutput{Members: members}, nil)
	out, err := s.handler.GetRoster(s.ctx, &sessionpb.GetRosterRequest{Session: "run", Member: "hero"})
	s.Require().NoError(err)
	return out.Members
}

// TestRosterCopiesWhatAHeldStatusShows: a creature with an activity and two
// visuals and a player with an activity arrive whole; the row with neither
// has both fields unset, asserted after the two positives from the same call.
func (s *StatusShownHandlerSuite) TestRosterCopiesWhatAHeldStatusShows() {
	got := s.roster(
		sdk.PublicMember{ID: "bandit", Kind: sdk.KindMonster, Name: "Bandit", MonsterRef: "dnd5e:monsters:bandit", DefaultActivityRef: "dnd5e:activities:idle", StatusActivityRef: "dnd5e:activities:paralyzed", StatusVisualRefs: []string{"dnd5e:visuals:ice", "dnd5e:visuals:glow"}, Faction: "monsters"},
		sdk.PublicMember{ID: "alice", Kind: sdk.KindPlayer, Name: "Alice", ClassRef: "dnd5e:classes:fighter", RaceRef: "dnd5e:races:human", StatusActivityRef: "dnd5e:activities:prone", Faction: "party"},
		sdk.PublicMember{ID: "plain", Kind: sdk.KindMonster, Name: "Plain", Faction: "monsters"},
	)
	want := []*sessionpb.PublicMemberInfo{
		{Id: "bandit", Kind: sessionpb.MemberKind_MEMBER_KIND_MONSTER, Name: "Bandit", MonsterRef: "dnd5e:monsters:bandit", DefaultActivityRef: "dnd5e:activities:idle", StatusActivityRef: "dnd5e:activities:paralyzed", StatusVisualRefs: []string{"dnd5e:visuals:ice", "dnd5e:visuals:glow"}, Faction: "monsters", Customization: &sessionpb.Customization{}},
		{Id: "alice", Kind: sessionpb.MemberKind_MEMBER_KIND_PLAYER, Name: "Alice", ClassRef: "dnd5e:classes:fighter", RaceRef: "dnd5e:races:human", StatusActivityRef: "dnd5e:activities:prone", Faction: "party", Customization: &sessionpb.Customization{}},
		{Id: "plain", Kind: sessionpb.MemberKind_MEMBER_KIND_MONSTER, Name: "Plain", Faction: "monsters", Customization: &sessionpb.Customization{}},
	}
	s.Require().Len(got, len(want))
	for i := range want {
		s.True(proto.Equal(want[i], got[i]), "whole row %d: want %s, got %s", i, want[i], got[i])
	}
	// The positives above come from this same call; now the absence.
	s.Equal([]string{"dnd5e:visuals:ice", "dnd5e:visuals:glow"}, got[0].GetStatusVisualRefs(), "the visuals keep their order")
	s.Equal("dnd5e:activities:prone", got[1].GetStatusActivityRef())
	s.Empty(got[2].GetStatusActivityRef())
	s.Empty(got[2].GetStatusVisualRefs())
}

// TestAnIdTheServerDoesNotKnowIsCopiedAsItIs: no lookup, no filter.
func (s *StatusShownHandlerSuite) TestAnIdTheServerDoesNotKnowIsCopiedAsItIs() {
	got := s.roster(sdk.PublicMember{ID: "odd", Kind: sdk.KindMonster, StatusActivityRef: "other:activities:unpublished", StatusVisualRefs: []string{"other:visuals:unpublished"}})
	want := &sessionpb.PublicMemberInfo{Id: "odd", Kind: sessionpb.MemberKind_MEMBER_KIND_MONSTER, StatusActivityRef: "other:activities:unpublished", StatusVisualRefs: []string{"other:visuals:unpublished"}, Customization: &sessionpb.Customization{}}
	s.Require().Len(got, 1)
	s.True(proto.Equal(want, got[0]), "want %s, got %s", want, got[0])
}

// TestEveryFieldOfARosterRowReachesTheWire: by reflection over
// session.PublicMember, a row with only that field set to a non-zero value
// must convert to a wire row that differs from the converted empty row. A
// field the session adds and the server forgets to copy fails here, named.
func (s *StatusShownHandlerSuite) TestEveryFieldOfARosterRowReachesTheWire() {
	// Fields deliberately not carried, with the reason. Empty today: every
	// exported field of the session's roster row has a wire field.
	notCarried := map[string]string{}

	empty := publicMemberToProto(sdk.PublicMember{})
	typ := reflect.TypeOf(sdk.PublicMember{})
	s.Require().Greater(typ.NumField(), 10)
	var reached []string
	for i := 0; i < typ.NumField(); i++ {
		f := typ.Field(i)
		if !f.IsExported() {
			continue
		}
		if why, ok := notCarried[f.Name]; ok {
			s.NotEmpty(why, "a field left off the wire says why: %s", f.Name)
			continue
		}
		var row sdk.PublicMember
		fillNonZero(reflect.ValueOf(&row).Elem().Field(i))
		s.Require().False(reflect.ValueOf(row).Field(i).IsZero(), "the test sets %s to a non-zero value", f.Name)
		got := publicMemberToProto(row)
		if proto.Equal(empty, got) {
			s.Failf("a roster field did not reach the wire", "session.PublicMember.%s is set and the wire row is the same as for an empty row: copy it in publicMemberToProto, or list it in notCarried with its reason", f.Name)
			continue
		}
		reached = append(reached, f.Name)
	}
	s.Contains(reached, "StatusActivityRef")
	s.Contains(reached, "StatusVisualRefs")
	s.Contains(reached, "DefaultActivityRef")
}

// fillNonZero sets v (settable) to a non-zero value of its type; a string
// field whose type has named values gets a value the converter recognizes.
func fillNonZero(v reflect.Value) {
	switch v.Type() {
	case reflect.TypeOf(sdk.MemberKind("")):
		v.Set(reflect.ValueOf(sdk.KindPlayer))
		return
	case reflect.TypeOf(sdk.StyleSelectionKind("")):
		v.Set(reflect.ValueOf(sdk.StyleSelectionStyle))
		return
	}
	switch v.Kind() {
	case reflect.String:
		v.SetString("x:" + v.Type().Name() + ":y")
	case reflect.Uint32, reflect.Uint64:
		v.SetUint(7)
	case reflect.Int, reflect.Int32, reflect.Int64:
		v.SetInt(7)
	case reflect.Float32, reflect.Float64:
		v.SetFloat(0.5)
	case reflect.Bool:
		v.SetBool(true)
	case reflect.Pointer:
		v.Set(reflect.New(v.Type().Elem()))
		fillNonZero(v.Elem())
	case reflect.Slice:
		v.Set(reflect.MakeSlice(v.Type(), 1, 1))
		fillNonZero(v.Index(0))
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			if v.Type().Field(i).IsExported() {
				fillNonZero(v.Field(i))
			}
		}
	}
}
