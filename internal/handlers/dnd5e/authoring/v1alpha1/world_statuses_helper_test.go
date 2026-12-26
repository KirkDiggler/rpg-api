package authoringv1alpha1_test

import (
	redisclient "github.com/KirkDiggler/rpg-api/internal/redis"
	"github.com/KirkDiggler/rpg-api/internal/repositories/worldstatuses"
)

// worldStatusesOn is the production world status list on client: the store
// every session, lobby and registry in a test shares, so a host reopened over
// the same Redis reads the same world's list.
func worldStatusesOn(client redisclient.Client) worldstatuses.Repository {
	list, err := worldstatuses.NewRedis(&worldstatuses.RedisConfig{Client: client})
	if err != nil {
		panic(err) // only a nil client is refused
	}
	return list
}
