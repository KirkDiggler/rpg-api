// Copyright (C) 2024 Kirk Diggler
// SPDX-License-Identifier: GPL-3.0-or-later

package main

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"net"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	grpc_health_v1 "google.golang.org/grpc/health/grpc_health_v1"

	"github.com/stretchr/testify/require"

	"github.com/KirkDiggler/rpg-api/internal/entities"
	characterrepo "github.com/KirkDiggler/rpg-api/internal/repositories/character"
	"github.com/KirkDiggler/rpg-api/internal/sandboxseed"
	worldexports "github.com/KirkDiggler/rpg-api/world-exports"
)

func TestParseConfig_DefaultsToEnvoyAddressAndDefaultFixture(t *testing.T) {
	config, err := parseConfig(nil)
	require.NoError(t, err)
	require.Equal(t, defaultAddress, config.address)
	require.Equal(t, fixtureDefault, config.fixture)
	require.Equal(t, defaultRedisAddress, config.redisAddress)
	require.False(t, config.health)
}

func TestParseConfig_RejectsUnknownFixture(t *testing.T) {
	_, err := parseConfig([]string{"--fixture", "wave-2-monk"})
	require.ErrorContains(t, err, "fixture must be default, weapon-gallery, level-up-classes, or world-statuses")
}

func TestParseConfig_AcceptsTheLevelUpClassesFixture(t *testing.T) {
	config, err := parseConfig([]string{"--fixture", fixtureLevelUpClasses})
	require.NoError(t, err)
	require.Equal(t, fixtureLevelUpClasses, config.fixture)
}

// TestParseConfig_EveryFixtureRequiresRedisAddressUnlessHealthOnly: the default
// set needs the repository too now, because it seeds experience and no service
// call writes experience.
func TestParseConfig_EveryFixtureRequiresRedisAddressUnlessHealthOnly(t *testing.T) {
	for _, fixture := range []string{fixtureDefault, fixtureWeaponGallery, fixtureLevelUpClasses} {
		_, err := parseConfig([]string{"--fixture", fixture, "--redis-address", ""})
		require.ErrorContains(t, err, "redis address is required", "fixture %s", fixture)

		config, err := parseConfig([]string{"--health", "--fixture", fixture, "--redis-address", ""})
		require.NoError(t, err, "fixture %s", fixture)
		require.True(t, config.health)
	}
}

// The world-statuses fixture goes through the API alone: no Redis address is
// needed, and -file belongs to it only.
func TestParseConfig_WorldStatusesNeedsNoRedisAndOwnsTheFileFlag(t *testing.T) {
	config, err := parseConfig([]string{"-fixture", fixtureWorldStatuses, "-redis-address", ""})
	require.NoError(t, err)
	require.Equal(t, fixtureWorldStatuses, config.fixture)
	require.Empty(t, config.file, "empty is the embedded castle export")

	config, err = parseConfig([]string{"-fixture", fixtureWorldStatuses, "-file", "other.statuses.yaml"})
	require.NoError(t, err)
	require.Equal(t, "other.statuses.yaml", config.file)

	_, err = parseConfig([]string{"-file", "other.statuses.yaml"})
	require.ErrorContains(t, err, "-file is read only by the world-statuses fixture")
}

// worldStatusDeps is the world-statuses fixture over a fake seed: it never
// opens Redis, and it keeps the text it was asked to import.
func worldStatusDeps(t *testing.T, stdout *bytes.Buffer, seed func(*sandboxseed.SeedWorldStatusesInput) (*sandboxseed.SeedWorldStatusesOutput, error)) commandDeps {
	t.Helper()
	return commandDeps{
		connect:       func(string) (*grpc.ClientConn, error) { return nil, nil },
		worldStatuses: func(*grpc.ClientConn) sandboxseed.WorldStatusRPC { return nil },
		openGalleryStore: func(context.Context, string) (galleryStoreHandle, error) {
			t.Fatal("the world-statuses fixture must not open Redis")
			return nil, nil
		},
		seedStatuses: func(_ context.Context, in *sandboxseed.SeedWorldStatusesInput) (*sandboxseed.SeedWorldStatusesOutput, error) {
			return seed(in)
		},
		stdout: stdout,
	}
}

func TestRunWithDeps_WorldStatusesImportsTheEmbeddedCastleAndPrintsWhatItAdded(t *testing.T) {
	var stdout bytes.Buffer
	var imported []byte
	deps := worldStatusDeps(t, &stdout, func(in *sandboxseed.SeedWorldStatusesInput) (*sandboxseed.SeedWorldStatusesOutput, error) {
		imported = in.Text
		return &sandboxseed.SeedWorldStatusesOutput{Added: []string{"feasted", "held"}}, nil
	})

	require.NoError(t, runWithDeps([]string{"-fixture", fixtureWorldStatuses}, deps))
	require.Equal(t, worldexports.TheMadKing(), imported)
	require.Contains(t, stdout.String(), "fixture=world-statuses")
	require.Contains(t, stdout.String(), "identity="+sandboxseed.WorldStatusesIdentity)
	require.Contains(t, stdout.String(), "added=[feasted held] unchanged=[]")
}

func TestRunWithDeps_WorldStatusesRerunPrintsUnchanged(t *testing.T) {
	var stdout bytes.Buffer
	deps := worldStatusDeps(t, &stdout, func(*sandboxseed.SeedWorldStatusesInput) (*sandboxseed.SeedWorldStatusesOutput, error) {
		return &sandboxseed.SeedWorldStatusesOutput{Unchanged: []string{"feasted", "held"}}, nil
	})

	require.NoError(t, runWithDeps([]string{"-fixture", fixtureWorldStatuses}, deps))
	require.Contains(t, stdout.String(), "added=[] unchanged=[feasted held]")
}

func TestRunWithDeps_WorldStatusesReadsTheFileFlag(t *testing.T) {
	var stdout bytes.Buffer
	var imported []byte
	deps := worldStatusDeps(t, &stdout, func(in *sandboxseed.SeedWorldStatusesInput) (*sandboxseed.SeedWorldStatusesOutput, error) {
		imported = in.Text
		return &sandboxseed.SeedWorldStatusesOutput{Added: []string{"held"}}, nil
	})
	deps.readFile = func(path string) ([]byte, error) {
		require.Equal(t, "mine.statuses.yaml", path)
		return []byte("statuses: {}\n"), nil
	}

	require.NoError(t, runWithDeps([]string{"-fixture", fixtureWorldStatuses, "-file", "mine.statuses.yaml"}, deps))
	require.Equal(t, "statuses: {}\n", string(imported))
	require.Contains(t, stdout.String(), "file=mine.statuses.yaml")
}

// A refusal or a transport failure is an error (a non-zero exit) naming it,
// and nothing is printed as seeded.
func TestRunWithDeps_WorldStatusesRefusalOrTransportFailureFails(t *testing.T) {
	for _, failure := range []error{
		errors.New(`the world's list refused the import: statuses.held: written otherwise`),
		errors.New("dev-player ImportWorldStatuses: rpc error: code = Unavailable"),
	} {
		var stdout bytes.Buffer
		deps := worldStatusDeps(t, &stdout, func(*sandboxseed.SeedWorldStatusesInput) (*sandboxseed.SeedWorldStatusesOutput, error) {
			return nil, failure
		})

		err := runWithDeps([]string{"-fixture", fixtureWorldStatuses}, deps)
		require.ErrorIs(t, err, failure)
		require.ErrorContains(t, err, "seed world-statuses")
		require.Empty(t, stdout.String())
	}
}

func TestRunWithDeps_WorldStatusesMissingFileFailsBeforeAnyImport(t *testing.T) {
	var stdout bytes.Buffer
	deps := worldStatusDeps(t, &stdout, func(*sandboxseed.SeedWorldStatusesInput) (*sandboxseed.SeedWorldStatusesOutput, error) {
		t.Fatal("a missing file imports nothing")
		return nil, nil
	})

	err := runWithDeps([]string{"-fixture", fixtureWorldStatuses, "-file", t.TempDir() + "/absent.statuses.yaml"}, deps)
	require.ErrorIs(t, err, fs.ErrNotExist)
	require.ErrorContains(t, err, "absent.statuses.yaml")
}

func TestRunWithDeps_GalleryWiresRedisBackedStoreWithoutNetworkInUnitTest(t *testing.T) {
	var stdout bytes.Buffer
	var connectedAddress string
	var openedRedisAddress string
	fakeClient := &commandFakeCharacterClient{}
	fakeStore := &commandFakeGalleryStore{}
	deps := commandDeps{
		connect: func(address string) (*grpc.ClientConn, error) {
			connectedAddress = address
			return nil, nil
		},
		characterClient: func(conn *grpc.ClientConn) sandboxseed.CharacterRPC {
			require.Nil(t, conn)
			return fakeClient
		},
		openGalleryStore: func(_ context.Context, redisAddress string) (galleryStoreHandle, error) {
			openedRedisAddress = redisAddress
			return fakeStore, nil
		},
		seedGallery: func(_ context.Context, input *sandboxseed.SeedWeaponGalleryInput) (*sandboxseed.SeedWeaponGalleryOutput, error) {
			require.Same(t, fakeClient, input.Client)
			require.Same(t, fakeStore, input.Store)
			return &sandboxseed.SeedWeaponGalleryOutput{CharacterID: "stable-id", WeaponCount: 30}, nil
		},
		stdout: &stdout,
	}

	err := runWithDeps([]string{"--fixture", fixtureWeaponGallery, "--address", "bufnet", "--redis-address", "redis:6380"}, deps)

	require.NoError(t, err)
	require.Equal(t, "bufnet", connectedAddress)
	require.Equal(t, "redis:6380", openedRedisAddress)
	require.True(t, fakeStore.closed)
	require.Contains(t, stdout.String(), "character_id=stable-id")
	require.Contains(t, stdout.String(), "weapon_count=30")
}

func TestRunWithDeps_HealthIgnoresGalleryFixtureSeeding(t *testing.T) {
	var healthCalled bool
	deps := commandDeps{
		connect: func(_ string) (*grpc.ClientConn, error) { return nil, nil },
		checkHealth: func(context.Context, *grpc.ClientConn) error {
			healthCalled = true
			return nil
		},
		openGalleryStore: func(context.Context, string) (galleryStoreHandle, error) {
			t.Fatal("health must not open Redis")
			return nil, nil
		},
		seedGallery: func(context.Context, *sandboxseed.SeedWeaponGalleryInput) (*sandboxseed.SeedWeaponGalleryOutput, error) {
			t.Fatal("health must not seed gallery")
			return nil, nil
		},
	}

	err := runWithDeps([]string{"--health", "--fixture", fixtureWeaponGallery, "--redis-address", ""}, deps)

	require.NoError(t, err)
	require.True(t, healthCalled)
}

func TestRun_HealthReturnsSuccessOnlyForServing(t *testing.T) {
	listener, server := healthServer(t, grpc_health_v1.HealthCheckResponse_SERVING)

	err := run([]string{"--address", listener.Addr().String(), "--health"})
	require.NoError(t, err)

	server.Stop()
}

func TestRun_HealthRejectsNonServingResponse(t *testing.T) {
	listener, _ := healthServer(t, grpc_health_v1.HealthCheckResponse_NOT_SERVING)

	err := run([]string{"--address", listener.Addr().String(), "--health"})
	require.ErrorContains(t, err, "not serving")
}

type commandFakeGalleryStore struct{ closed bool }

func (s *commandFakeGalleryStore) Get(context.Context, characterrepo.GetInput) (*characterrepo.GetOutput, error) {
	return &characterrepo.GetOutput{Character: &entities.Character{}}, nil
}

func (s *commandFakeGalleryStore) Update(context.Context, characterrepo.UpdateInput) (*characterrepo.UpdateOutput, error) {
	return &characterrepo.UpdateOutput{Character: &entities.Character{}}, nil
}

func (s *commandFakeGalleryStore) Close() error {
	s.closed = true
	return nil
}

type commandFakeCharacterClient struct{ sandboxseed.CharacterRPC }

func healthServer(t *testing.T, servingStatus grpc_health_v1.HealthCheckResponse_ServingStatus) (net.Listener, *grpc.Server) {
	t.Helper()

	listener, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)

	server := grpc.NewServer()
	healthService := health.NewServer()
	healthService.SetServingStatus("", servingStatus)
	grpc_health_v1.RegisterHealthServer(server, healthService)
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() {
		server.Stop()
		_ = listener.Close()
	})

	return listener, server
}
