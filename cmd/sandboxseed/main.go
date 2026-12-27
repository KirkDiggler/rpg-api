// Copyright (C) 2024 Kirk Diggler
// SPDX-License-Identifier: GPL-3.0-or-later

// sandboxseed resets the fixed toolkit-contributor sandbox characters through
// the production CharacterService exposed by Envoy. It also supports a
// dev-only repeatable weapon gallery fixture for UI inventory work, and the
// world-statuses fixture, which imports a world-list export into the dev
// world through the production AuthoringService.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"strings"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	grpc_health_v1 "google.golang.org/grpc/health/grpc_health_v1"

	authoringpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/authoring/v1alpha1"
	dnd5ev1alpha1 "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/v1alpha1"
	redisclient "github.com/KirkDiggler/rpg-api/internal/redis"
	characterrepo "github.com/KirkDiggler/rpg-api/internal/repositories/character"
	"github.com/KirkDiggler/rpg-api/internal/sandboxseed"
	worldexports "github.com/KirkDiggler/rpg-api/world-exports"
)

const (
	defaultAddress      = "localhost:8080"
	defaultRedisAddress = "localhost:6379"

	fixtureDefault       = "default"
	fixtureWeaponGallery = "weapon-gallery"
	// fixtureLevelUpClasses creates one level-1 character per class, each at
	// the level-2 threshold. Selected explicitly and never part of the
	// default set: twelve characters on every `up` of every environment is a
	// cost no other walk should pay.
	fixtureLevelUpClasses = "level-up-classes"
	// fixtureWorldStatuses imports a world-list export (by default the
	// castle's five statuses, embedded in this tool) into the dev world
	// through the production AuthoringService/ImportWorldStatuses. Selected
	// explicitly and never part of the default set, so the character seed's
	// skip-on-existing-data rule is untouched; it is idempotent, so an
	// environment can run it on every bring-up. It needs no Redis.
	fixtureWorldStatuses = "world-statuses"

	fixtureNames = "default, weapon-gallery, level-up-classes, or world-statuses"
)

type config struct {
	address      string
	redisAddress string
	fixture      string
	// file is the world-list export the world-statuses fixture imports;
	// empty is the castle's, embedded in this tool.
	file   string
	health bool
}

type galleryStoreHandle interface {
	sandboxseed.CharacterStore
	io.Closer
}

type commandDeps struct {
	connect          func(address string) (*grpc.ClientConn, error)
	characterClient  func(*grpc.ClientConn) sandboxseed.CharacterRPC
	seedDefault      func(context.Context, *sandboxseed.SeedInput) error
	seedGallery      func(context.Context, *sandboxseed.SeedWeaponGalleryInput) (*sandboxseed.SeedWeaponGalleryOutput, error)
	seedClasses      func(context.Context, *sandboxseed.SeedLevelUpClassesInput) (*sandboxseed.SeedLevelUpClassesOutput, error)
	openGalleryStore func(context.Context, string) (galleryStoreHandle, error)
	checkHealth      func(context.Context, *grpc.ClientConn) error
	worldStatuses    func(*grpc.ClientConn) sandboxseed.WorldStatusRPC
	seedStatuses     func(context.Context, *sandboxseed.SeedWorldStatusesInput) (*sandboxseed.SeedWorldStatusesOutput, error)
	readFile         func(string) ([]byte, error)
	stdout           io.Writer
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		log.Fatalf("sandboxseed: %v", err)
	}
}

func run(args []string) error {
	return runWithDeps(args, commandDeps{})
}

func runWithDeps(args []string, deps commandDeps) error {
	config, err := parseConfig(args)
	if err != nil {
		return err
	}
	deps = deps.withDefaults()

	conn, err := deps.connect(config.address)
	if err != nil {
		return fmt.Errorf("connect: %w", err)
	}
	if conn != nil {
		defer func() { _ = conn.Close() }()
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	if config.health {
		return deps.checkHealth(ctx, conn)
	}
	if config.fixture == fixtureWorldStatuses {
		return seedWorldStatuses(ctx, &seedWorldStatusesInput{config: config, deps: deps, conn: conn})
	}

	client := deps.characterClient(conn)
	switch config.fixture {
	case fixtureDefault:
		// The default fixture set now needs the repository as well as the
		// RPCs: the two level-up fixtures hold experience, and no service call
		// writes experience (design R4.12). -redis-address is the address it
		// uses, the same one the weapon gallery already opens.
		store, storeErr := deps.openGalleryStore(ctx, config.redisAddress)
		if storeErr != nil {
			return storeErr
		}
		defer func() { _ = store.Close() }()
		if err := deps.seedDefault(ctx, &sandboxseed.SeedInput{Client: client, Store: store}); err != nil {
			return fmt.Errorf("seed: %w", err)
		}
		return nil
	case fixtureLevelUpClasses:
		store, storeErr := deps.openGalleryStore(ctx, config.redisAddress)
		if storeErr != nil {
			return storeErr
		}
		defer func() { _ = store.Close() }()
		out, err := deps.seedClasses(ctx, &sandboxseed.SeedLevelUpClassesInput{Client: client, Store: store})
		// The output is printed even on error: a run that failed on three
		// classes still seeded the other nine, and naming what DID work is
		// what makes the failure a per-class finding rather than a dead run.
		if out != nil {
			if _, writeErr := fmt.Fprintf(
				deps.stdout,
				"sandboxseed: fixture=%s seeded=%d\n",
				fixtureLevelUpClasses,
				len(out.Classes),
			); writeErr != nil {
				return fmt.Errorf("write seed result: %w", writeErr)
			}
		}
		if err != nil {
			return fmt.Errorf("seed %s: %w", fixtureLevelUpClasses, err)
		}
		return nil
	case fixtureWeaponGallery:
		store, err := deps.openGalleryStore(ctx, config.redisAddress)
		if err != nil {
			return err
		}
		defer func() { _ = store.Close() }()
		out, err := deps.seedGallery(ctx, &sandboxseed.SeedWeaponGalleryInput{Client: client, Store: store})
		if err != nil {
			return fmt.Errorf("seed %s: %w", fixtureWeaponGallery, err)
		}
		if _, err := fmt.Fprintf(
			deps.stdout,
			"sandboxseed: fixture=%s character_id=%s weapon_count=%d\n",
			fixtureWeaponGallery,
			out.CharacterID,
			out.WeaponCount,
		); err != nil {
			return fmt.Errorf("write seed result: %w", err)
		}
		return nil
	default:
		return fmt.Errorf("unsupported fixture %q", config.fixture)
	}
}

type seedWorldStatusesInput struct {
	config *config
	deps   commandDeps
	conn   *grpc.ClientConn
}

// seedWorldStatuses reads the export (the -file path, or the embedded
// castle's), imports it, and prints what was added and what was unchanged.
// Refusals and transport failures are errors (a non-zero exit).
func seedWorldStatuses(ctx context.Context, in *seedWorldStatusesInput) error {
	text, name := worldexports.TheMadKing(), worldexports.TheMadKingFile+" (embedded)"
	if in.config.file != "" {
		read, err := in.deps.readFile(in.config.file)
		if err != nil {
			return fmt.Errorf("seed %s: read %s: %w", fixtureWorldStatuses, in.config.file, err)
		}
		text, name = read, in.config.file
	}
	out, err := in.deps.seedStatuses(ctx, &sandboxseed.SeedWorldStatusesInput{
		Client: in.deps.worldStatuses(in.conn), Text: text,
	})
	if err != nil {
		return fmt.Errorf("seed %s from %s: %w", fixtureWorldStatuses, name, err)
	}
	if _, err := fmt.Fprintf(
		in.deps.stdout,
		"sandboxseed: fixture=%s file=%s identity=%s added=[%s] unchanged=[%s]\n",
		fixtureWorldStatuses,
		name,
		sandboxseed.WorldStatusesIdentity,
		strings.Join(out.Added, " "),
		strings.Join(out.Unchanged, " "),
	); err != nil {
		return fmt.Errorf("write seed result: %w", err)
	}
	return nil
}

func (d commandDeps) withDefaults() commandDeps {
	if d.connect == nil {
		d.connect = func(address string) (*grpc.ClientConn, error) {
			return grpc.NewClient(address, grpc.WithTransportCredentials(insecure.NewCredentials()))
		}
	}
	if d.characterClient == nil {
		d.characterClient = func(conn *grpc.ClientConn) sandboxseed.CharacterRPC {
			return dnd5ev1alpha1.NewCharacterServiceClient(conn)
		}
	}
	if d.seedDefault == nil {
		d.seedDefault = sandboxseed.Seed
	}
	if d.seedGallery == nil {
		d.seedGallery = sandboxseed.SeedWeaponGallery
	}
	if d.seedClasses == nil {
		d.seedClasses = sandboxseed.SeedLevelUpClasses
	}
	if d.openGalleryStore == nil {
		d.openGalleryStore = openRedisGalleryStore
	}
	if d.checkHealth == nil {
		d.checkHealth = checkHealth
	}
	if d.worldStatuses == nil {
		d.worldStatuses = func(conn *grpc.ClientConn) sandboxseed.WorldStatusRPC {
			return authoringpb.NewAuthoringServiceClient(conn)
		}
	}
	if d.seedStatuses == nil {
		d.seedStatuses = sandboxseed.SeedWorldStatuses
	}
	if d.readFile == nil {
		d.readFile = os.ReadFile
	}
	if d.stdout == nil {
		d.stdout = os.Stdout
	}
	return d
}

func parseConfig(args []string) (*config, error) {
	flags := flag.NewFlagSet("sandboxseed", flag.ContinueOnError)
	flags.SetOutput(io.Discard)

	result := &config{}
	flags.StringVar(&result.address, "address", defaultAddress, "gRPC address for Envoy")
	flags.StringVar(&result.redisAddress, "redis-address", defaultRedisAddress, "Redis address for repository-backed fixtures")
	flags.StringVar(&result.fixture, "fixture", fixtureDefault, "fixture to seed: "+fixtureNames)
	flags.StringVar(&result.file, "file", "",
		"world-list export the world-statuses fixture imports (default: the castle's, embedded)")
	flags.BoolVar(&result.health, "health", false, "check Envoy gRPC health only")
	if err := flags.Parse(args); err != nil {
		return nil, err
	}
	if flags.NArg() != 0 {
		return nil, fmt.Errorf("unexpected positional arguments: %v", flags.Args())
	}
	if result.address == "" {
		return nil, errors.New("address is required")
	}
	switch result.fixture {
	case fixtureDefault, fixtureWeaponGallery, fixtureLevelUpClasses, fixtureWorldStatuses:
	default:
		return nil, errors.New("fixture must be " + fixtureNames)
	}
	if result.file != "" && result.fixture != fixtureWorldStatuses {
		return nil, fmt.Errorf("-file is read only by the %s fixture", fixtureWorldStatuses)
	}
	// The world-statuses fixture goes through the API alone.
	if !result.health && result.fixture != fixtureWorldStatuses && result.redisAddress == "" {
		return nil, errors.New("redis address is required to seed fixtures")
	}
	return result, nil
}

func openRedisGalleryStore(ctx context.Context, redisAddress string) (galleryStoreHandle, error) {
	client, err := redisclient.NewClient(redisAddress, nil)
	if err != nil {
		return nil, fmt.Errorf("redis connect: %w", err)
	}
	pingErr := client.Ping(ctx).Err()
	if pingErr != nil {
		_ = client.Close()
		return nil, fmt.Errorf("redis ping %s: %w", redisAddress, pingErr)
	}
	repository, err := characterrepo.NewRedis(&characterrepo.RedisConfig{Client: client})
	if err != nil {
		_ = client.Close()
		return nil, fmt.Errorf("character repository: %w", err)
	}
	return &redisGalleryStore{CharacterStore: repository, close: client.Close}, nil
}

type redisGalleryStore struct {
	sandboxseed.CharacterStore
	close func() error
}

func (s *redisGalleryStore) Close() error { return s.close() }

func checkHealth(ctx context.Context, conn *grpc.ClientConn) error {
	response, err := grpc_health_v1.NewHealthClient(conn).Check(ctx, &grpc_health_v1.HealthCheckRequest{})
	if err != nil {
		return fmt.Errorf("health check: %w", err)
	}
	if response.GetStatus() != grpc_health_v1.HealthCheckResponse_SERVING {
		return fmt.Errorf("health check is not serving: %s", response.GetStatus())
	}
	fmt.Println("sandboxseed: health=SERVING")
	return nil
}
