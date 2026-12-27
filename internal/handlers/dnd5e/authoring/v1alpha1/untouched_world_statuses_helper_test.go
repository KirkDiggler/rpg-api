package authoringv1alpha1_test

import (
	"testing"

	"go.uber.org/mock/gomock"

	dungeonsmock "github.com/KirkDiggler/rpg-api/internal/dungeons/mock"
	"github.com/KirkDiggler/rpg-api/internal/orchestrators/worldstatus"
	worldstatusesmock "github.com/KirkDiggler/rpg-api/internal/repositories/worldstatuses/mock"
)

// untouchedWorldStatuses is a world status orchestrator for a test that never
// calls a world-status RPC: its mocks expect no call, so one fails the test.
func untouchedWorldStatuses(tb testing.TB) *worldstatus.Orchestrator {
	ctrl := gomock.NewController(tb)
	orch, err := worldstatus.New(&worldstatus.Config{
		Statuses: worldstatusesmock.NewMockRepository(ctrl),
		Sites:    dungeonsmock.NewMockRegistry(ctrl),
	})
	if err != nil {
		tb.Fatal(err)
	}
	return orch
}
