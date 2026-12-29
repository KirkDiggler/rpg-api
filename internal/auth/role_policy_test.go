package auth_test

import (
	"testing"

	"github.com/stretchr/testify/suite"
	"google.golang.org/grpc"

	compositionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/api/composition/v1alpha1"
	apipb "github.com/KirkDiggler/rpg-api-protos/gen/go/api/v1alpha1"
	authoringpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/authoring/v1alpha1"
	lobbypb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/lobby/v1alpha1"
	presentationpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/presentation/v1alpha1"
	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
	storypb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha2"
	characterpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/v1alpha1"
	characterv2pb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/v1alpha2/character"
	"github.com/KirkDiggler/rpg-api/internal/auth"
)

type PolicySuite struct{ suite.Suite }

func TestPolicySuite(t *testing.T) { suite.Run(t, new(PolicySuite)) }

// retiredV1Stream is the v1alpha1 event stream, deleted from the server
// (rpg-project#631) while its RPCs remain in the descriptor until the protos
// drop them: no policy, so the gate denies them.
var retiredV1Stream = map[string]bool{
	"/dnd5e.api.session.v1alpha1.SessionService/StreamEvents": true,
	"/dnd5e.api.session.v1alpha1.SessionService/GetStory":     true,
}

func (s *PolicySuite) TestEveryGameRPCIsExplicitlyClassified() {
	for _, descriptor := range []*grpc.ServiceDesc{
		&compositionpb.CompositionService_ServiceDesc, &apipb.DiceService_ServiceDesc,
		&authoringpb.AuthoringService_ServiceDesc, &lobbypb.LobbyService_ServiceDesc,
		&presentationpb.SessionPresentationService_ServiceDesc, &sessionpb.SessionService_ServiceDesc,
		&characterpb.CharacterService_ServiceDesc, &characterv2pb.CharacterService_ServiceDesc,
		&storypb.StoryService_ServiceDesc, &storypb.RecordService_ServiceDesc,
	} {
		check := func(name string) {
			method := "/" + descriptor.ServiceName + "/" + name
			if retiredV1Stream[method] {
				_, known := auth.GameMethodPermission(method)
				s.False(known, method+" is retired: no policy, denied")
				return
			}
			permission, known := auth.GameMethodPermission(method)
			s.True(known, method+" must have an explicit access policy")
			s.NotZero(permission, method)
		}
		for _, method := range descriptor.Methods {
			check(method.MethodName)
		}
		for _, stream := range descriptor.Streams {
			check(stream.StreamName)
		}
	}
}

func (s *PolicySuite) TestStatusWordsRequireBuildPermission() {
	for _, method := range []string{
		"/dnd5e.api.authoring.v1alpha1.AuthoringService/GetStatusWords",
		"/dnd5e.api.authoring.v1alpha1.AuthoringService/SayStatus",
	} {
		permission, known := auth.GameMethodPermission(method)
		s.True(known, method)
		s.Equal(auth.PermissionBuild, permission, method)
	}
}

func (s *PolicySuite) TestItemWordsRequireBuildPermission() {
	method := "/dnd5e.api.authoring.v1alpha1.AuthoringService/GetItemWords"
	permission, known := auth.GameMethodPermission(method)
	s.True(known, method)
	s.Equal(auth.PermissionBuild, permission, method)
}

func (s *PolicySuite) TestTheActStreamAndTheRecordRequirePlayPermission() {
	for _, method := range []string{
		"/dnd5e.api.session.v1alpha2.StoryService/StreamEvents",
		"/dnd5e.api.session.v1alpha2.StoryService/GetStory",
		"/dnd5e.api.session.v1alpha2.RecordService/StreamRecord",
		"/dnd5e.api.session.v1alpha2.RecordService/GetRecord",
	} {
		permission, known := auth.GameMethodPermission(method)
		s.True(known, method)
		s.Equal(auth.PermissionPlay, permission, method)
	}
}

func (s *PolicySuite) TestGetLootRequiresPlayPermission() {
	permission, known := auth.GameMethodPermission(sessionpb.SessionService_GetLoot_FullMethodName)
	s.Require().True(known)
	s.Equal(auth.PermissionPlay, permission)
}

func (s *PolicySuite) TestCloseDoorRequiresPlayPermission() {
	permission, known := auth.GameMethodPermission(sessionpb.SessionService_CloseDoor_FullMethodName)
	s.Require().True(known)
	s.Equal(auth.PermissionPlay, permission)
}

func (s *PolicySuite) TestWaitRequiresPlayPermission() {
	permission, known := auth.GameMethodPermission(sessionpb.SessionService_Wait_FullMethodName)
	s.Require().True(known)
	s.Equal(auth.PermissionPlay, permission)
}

// TestTableMoveAndListTablesRequirePlayPermission pins rpg-project#1458: a
// move at a game table is a play verb as Wait and Trade are, and the read of
// the run's tables takes the class Afford and GetView have.
func (s *PolicySuite) TestTableMoveAndListTablesRequirePlayPermission() {
	for _, method := range []string{
		sessionpb.SessionService_TableMove_FullMethodName,
		sessionpb.SessionService_ListTables_FullMethodName,
	} {
		permission, known := auth.GameMethodPermission(method)
		s.Require().True(known, method)
		s.Equal(auth.PermissionPlay, permission, method)
	}
}

func (s *PolicySuite) TestWritesRequireBuildAndRenderingReadsRequirePlay() {
	for method, want := range map[string]auth.Permissions{
		"/api.composition.v1alpha1.CompositionService/CreateComposition": auth.PermissionBuild,
		"/api.composition.v1alpha1.CompositionService/DeleteComposition": auth.PermissionBuild,
		"/api.composition.v1alpha1.CompositionService/GetComposition":    auth.PermissionPlay,
		"/dnd5e.api.authoring.v1alpha1.AuthoringService/PutDungeon":      auth.PermissionBuild,
		"/dnd5e.api.authoring.v1alpha1.AuthoringService/GetDungeon":      auth.PermissionBuild,
		authoringpb.AuthoringService_ListDungeons_FullMethodName:         auth.PermissionBuild,
		authoringpb.AuthoringService_DeleteDungeon_FullMethodName:        auth.PermissionBuild,
		authoringpb.AuthoringService_RenameDungeon_FullMethodName:        auth.PermissionBuild,
		authoringpb.AuthoringService_ListWorldStatuses_FullMethodName:    auth.PermissionBuild,
		authoringpb.AuthoringService_PutWorldStatus_FullMethodName:       auth.PermissionBuild,
		authoringpb.AuthoringService_DeleteWorldStatus_FullMethodName:    auth.PermissionBuild,
		authoringpb.AuthoringService_ExportWorldStatuses_FullMethodName:  auth.PermissionBuild,
		authoringpb.AuthoringService_ImportWorldStatuses_FullMethodName:  auth.PermissionBuild,
		lobbypb.LobbyService_ListDungeons_FullMethodName:                 auth.PermissionPlay,
	} {
		permission, known := auth.GameMethodPermission(method)
		s.True(known)
		s.Equal(want, permission)
	}
	for _, method := range []string{
		"/new.Service/Play", "/dnd5e.api.session.v1alpha1.SessionService/NewVerb",
		"/dnd5e.api.authoring.v1alpha1.AuthoringService/NewVerb", "malformed",
	} {
		_, known := auth.GameMethodPermission(method)
		s.False(known, method)
	}
}
