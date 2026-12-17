package authoringv1alpha1_test

import (
	"os"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	authoringpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/authoring/v1alpha1"
	lobbypb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/lobby/v1alpha1"
	"github.com/KirkDiggler/rpg-api/internal/dungeons/dungeonstest"
	lobbyrepo "github.com/KirkDiggler/rpg-api/internal/repositories/lobby"
	"github.com/KirkDiggler/rpg-api/internal/repositories/worlddungeons"
)

const (
	weaponCopyKey         = "weapon-probe"
	weaponFieldPath       = "templates.sparring-guard.actions"
	retiredWeaponSentence = "`actions:` is retired: write `weapons:` instead"
)

func (s *TwoStoresWireSuite) creatureWeaponsYAML() string {
	s.T().Helper()
	const site = "creature-facts-walk"
	raw, err := os.ReadFile(dungeonstest.SitePath(s.T(), site)) //nolint:gosec // repository fixture
	s.Require().NoError(err)
	return string(dungeonstest.AsKey(s.T(), raw, site, weaponCopyKey)) + `

templates:
  sparring-guard:
    base: dnd5e:monsters:human
    weapons: [dnd5e:weapons:longsword]
`
}

func (s *TwoStoresWireSuite) TestCreatureWeaponsWordThroughPutDungeon() {
	current := s.creatureWeaponsYAML()
	old := strings.Replace(current, "weapons:", "actions:", 1)
	s.Require().NotEqual(current, old)
	for _, mode := range []struct {
		name         string
		validateOnly bool
	}{{"validate", true}, {"publish", false}} {
		s.Run(mode.name, func() {
			s.Run("current word", func() {
				response, err := s.authoring.PutDungeon(s.alice, &authoringpb.PutDungeonRequest{
					Key: weaponCopyKey, Yaml: current, ValidateOnly: mode.validateOnly,
				})
				s.Require().NoError(err)
				s.Require().Empty(response.GetErrors())
				s.Require().NotNil(response.GetAtlas())
			})
			s.Run("retired word", func() {
				response, err := s.authoring.PutDungeon(s.alice, &authoringpb.PutDungeonRequest{
					Key: weaponCopyKey, Yaml: old, ValidateOnly: mode.validateOnly,
				})
				s.Require().NoError(err, "a compile refusal is a field error, not a transport error")
				s.Require().Len(response.GetErrors(), 1)
				s.Equal(weaponFieldPath, response.GetErrors()[0].GetPath())
				s.Equal(retiredWeaponSentence, response.GetErrors()[0].GetMessage())
				s.Nil(response.GetAtlas())
			})
		})
	}
	// A publish of the retired word must not replace the accepted copy.
	got, err := s.authoring.GetDungeon(s.alice, &authoringpb.GetDungeonRequest{Key: weaponCopyKey})
	s.Require().NoError(err)
	s.Equal(current, got.GetYaml())
}

// A copy stored before the key changed does not pass through PutDungeon again.
// Characterize the existing launch error pending rpg-project#1837.
func (s *TwoStoresWireSuite) TestStoredCreatureWeaponsWordAtLaunch() {
	const lobbyID = "weapon-probe-lobby"
	old := strings.Replace(s.creatureWeaponsYAML(), "weapons:", "actions:", 1)
	_, err := s.world.Put(s.alice, &worlddungeons.PutInput{
		WorldID: "w1", Owner: "alice", Key: weaponCopyKey, Name: "Weapon probe", YAML: []byte(old),
	})
	s.Require().NoError(err)
	s.Require().NoError(s.lobbies.Save(s.alice, &lobbyrepo.Data{
		ID: lobbyID, HostPlayerID: "alice", Status: lobbyrepo.StatusWaiting,
		Members: map[string]*lobbyrepo.Member{
			"alice": {PlayerID: "alice", CharacterID: "char-alice", IsHost: true, IsReady: true},
		},
		MemberOrder: []string{"alice"},
	}))
	_, err = s.lobby.StartEncounter(s.alice, &lobbypb.StartEncounterRequest{LobbyId: lobbyID, DungeonKey: weaponCopyKey})
	s.T().Logf("stored launch: %v", err)
	s.Equal(codes.Internal, status.Code(err))
	s.Equal("lobby: load dungeon \"weapon-probe\": dungeon \"weapon-probe\" in world \"w1\" no longer compiles: "+
		weaponFieldPath+": "+retiredWeaponSentence, status.Convert(err).Message())
}
