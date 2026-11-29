// Copyright (C) 2024 Kirk Diggler
// SPDX-License-Identifier: GPL-3.0-or-later

package characterintegration

import (
	"context"
	"flag"
	"log"
	"os"
	"testing"
	"time"

	"github.com/KirkDiggler/rpg-api/internal/dungeons"
	"github.com/KirkDiggler/rpg-api/internal/dungeons/dungeonstest"
	"github.com/KirkDiggler/rpg-api/internal/integration/harness"
)

// TestMain owns these fixtures for the whole non-short run. Each test still
// leases/flushes Redis and constructs a fresh server, repositories and clients.
// Only compiled read-only content and the Redis endpoint outlive a test.
var (
	sharedRedis *harness.RedisContainer
	sharedShelf *dungeons.FileRegistry
)

func characterServerConfig() *harness.Config {
	cfg := harness.DefaultConfig()
	cfg.ShippedStore = sharedShelf
	return cfg
}

func TestMain(m *testing.M) {
	// TestMain runs before testing parses flags. Let the tests report their
	// short-mode skips without constructing their Docker-backed fixture.
	flag.Parse()
	if testing.Short() {
		os.Exit(m.Run())
	}

	wd, err := os.Getwd()
	if err != nil {
		log.Fatalf("character_integration TestMain: getwd: %v", err)
	}
	contentDir, err := dungeons.FindContentDir(wd)
	if err != nil {
		log.Fatalf("character_integration TestMain: content directory: %v", err)
	}
	var closeShelf func()
	sharedShelf, closeShelf, err = dungeonstest.CompileShelf(contentDir)
	if err != nil {
		log.Fatalf("character_integration TestMain: compile shared content: %v", err)
	}
	log.Printf("character_integration TestMain: shared content %s", sharedShelf.LoadReport())

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	rc, err := harness.StartRedis(ctx)
	cancel()
	if err != nil {
		closeShelf()
		log.Fatalf("character_integration TestMain: failed to start shared redis container: %v", err)
	}
	sharedRedis = rc
	log.Printf("character_integration TestMain: shared redis container STARTED (addr=%s)", rc.Addr)

	code := m.Run()
	closeShelf()

	termCtx, termCancel := context.WithTimeout(context.Background(), 30*time.Second)
	if err := rc.Terminate(termCtx); err != nil {
		log.Printf("character_integration TestMain: failed to terminate shared redis container: %v", err)
	} else {
		log.Printf("character_integration TestMain: shared redis container TERMINATED (addr=%s)", rc.Addr)
	}
	termCancel()

	os.Exit(code)
}
