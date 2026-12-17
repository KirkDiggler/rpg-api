package lobby_test

import (
	"time"

	lobbyorch "github.com/KirkDiggler/rpg-api/internal/orchestrators/lobby"
	sessionorch "github.com/KirkDiggler/rpg-api/internal/orchestrators/session"
)

// The shipped keep's authoring survives the server's compile and lobby launch.
// Inspect only the gate lieutenant's seated grants; no keep playthrough.
func (s *SessionStackSuite) TestStartEncounter_KeepGateLieutenantHasBodyArms() {
	s.seedCharacter("char-alice", "alice", "Alice")
	s.seedReadyLobby("lobby-1", "alice")
	out, err := s.orch.StartEncounter(s.ctx, &lobbyorch.StartEncounterInput{
		WorldID: testWorldID, PlayerID: "alice", LobbyID: "lobby-1", DungeonKey: "reference-keep",
	})
	s.Require().NoError(err)

	session, err := sessionorch.NewSessionRepository(s.redisClient, time.Hour).GetSession(s.ctx, out.EncounterID)
	s.Require().NoError(err)
	board, err := sessionorch.NewEncounterRepository(s.redisClient, time.Hour).GetEncounter(s.ctx, session.Encounter)
	s.Require().NoError(err)
	for _, member := range board.Members {
		if member.ID != "gate-lt" {
			continue
		}
		counts := make(map[string]int, len(member.Equipment))
		for _, grant := range member.Equipment {
			counts[grant.ID] += max(grant.Count, 1) // ItemGrant's zero means one.
		}
		s.Equal(map[string]int{"dnd5e:weapons:longsword": 1, "dnd5e:armor:chain-shirt": 1}, counts)
		return
	}
	s.FailNow("the shipped keep must seat its gate lieutenant", "member id gate-lt")
}
