---
name: run integration tests
description: Run Docker-free short tests or explicit Redis-backed integration tests
updated: 2026-11-29
---

# Running API tests

Use the Go version in `go.mod`. Run commands from the API worktree.

## Default: no Docker required

```bash
make test
```

This runs `go test -v -short -race -coverprofile=<temporary file> ./...`.
The coverage file is removed afterwards. `make test-unit` is the same command.
Docker-backed tests report skips, including the character package's `TestMain`
bootstrap. Short mode still runs in-process integration/gameplay/content tests;
it is **not** a unit-only suite. The [inventory](../testing-inventory.md) maps
those costs and responsibilities.

Leave opt-in measurement/fixture variables (`RPG_MEASURE`, `UE_SPIKE_ADDR`,
`UE_SPIKE_INFO`) unset for ordinary testing.

## Session API smoke: no Docker required

`make test-smoke` runs the shipped-castle gate bump through the session handler and
Alice's live act stream, using in-process miniredis. Short mode skips this journey;
CI and `make test-integration` already run it as part of the non-short session package.

## Integration packages: Docker required

```bash
docker info
make test-integration

# Focused examples; -count=1 prevents cached results while investigating.
go test -v -race -count=1 ./internal/integration/character \
  -run '^TestCharacterCreationSuite$/^TestCreateFighter_BroadCategoryLongsword$'
go test -v -race -count=1 ./internal/integration/harness \
  -run '^TestHarness_StartsAndConnects$'
go test -v -race -count=1 ./internal/integration/sessionpresentation \
  -run '^TestSharedThrowCrossesServerInstances$'
```

The target runs `go test -v -race ./internal/integration/...` without `-short`.
Testcontainers manages Redis; there is no integration build tag, fixed
`test-redis` container, or required local port 6379. An unavailable Docker
daemon or failing test fails the command rather than silently skipping it.

Use one Docker-backed integration runner per shared daemon while measuring:
concurrent worktrees' containers/compilation distort timing. Ordinary miniredis
fixtures do not use the daemon.

## Complete checks

```bash
make test-all       # short suite, then integration packages; includes cmd/server
make pre-commit     # local checks + short tests; Docker-free
make ci-check       # comprehensive checks, including full CI-style tests; Docker required
```

`make test-ci` runs the race+atomic-coverage test selection used by CI, excluding
generated code, mocks and `cmd/server`. It does not replace `make test` for the
server tests. Both commands use temporary coverage output; `make test-coverage`
explicitly writes `coverage.out` and `coverage.html`.

For one Go invocation over all ordinary packages, including the server:

```bash
go test -race -count=1 ./...
```

The CI workflow additionally verifies the benchmark fixtures, deliberately
outside race instrumentation:

```bash
RPG_MEASURE=1 go test ./internal/dungeons/ -run TestBenchFixtures -count=1
```

Neither `test-all` nor `test-ci` opts in to those benchmark-fixture tests or the
manual measurement/UE server fixtures. The full CI workflow also has generation,
release-pin, content-allowlist and test-budget checks; see
`.github/workflows/test.yml`.

## Redis lifecycle and test isolation

| Package | Redis ownership |
| --- | --- |
| `internal/integration/character` | One container and one compiled read-only content shelf in `TestMain` for a non-short run; each test leases Redis, builds a fresh server and flushes its data |
| `internal/integration/harness` | The standalone server smoke test owns one container; client/lifecycle tests need none |
| `internal/integration/sessionpresentation` | One container shared by the test's two server instances |
| `internal/integration/session`, `internal/integration/world` | In-process miniredis for normal tests; no Docker |

`harness.New(ctx, cfg)` starts and owns a Redis container; `Close()` terminates
it. `harness.NewWithRedis(ctx, cfg, addr)` borrows an existing Redis address;
`Close()` closes the server/client but never terminates the borrowed container.
The shared fixture's owner calls `Terminate` once after the tests finish.

For a new character suite, follow `CharacterCreationSuite`: short-mode skip,
lease the shared container, construct with `NewWithRedis` and
`characterServerConfig()`, flush, and release in teardown. Do not start another
container or recompile the reference shelf for each case. Fresh server and
mutable repository state remain per-test.

The harness wires character, dice, lobby, session/story and session-presentation
services over in-process gRPC (`bufconn`), using dev authentication. By default
it loads the shipped content for the lobby; `Config.ContentDir` selects a
different directory. Tests may instead pass a caller-owned, compiled read-only
`Config.ShippedStore`. Supplying both is an error. Closing a server does not
close that borrowed shelf, and world stores/projectors remain per server.

The character package compiles exactly the normal `content/` once after its
short-mode guard, logs the load cost, and closes the shelf after all tests.
Its full harness and existing lobby assertions remain; other callers keep
normal loading unless they explicitly supply a shelf.

## Check the command boundary

```bash
make test-mode-check
```

This runs the three Docker-using packages in short mode with deliberately
unusable Docker TLS configuration, checks that skips and Docker-free harness
tests actually execute, then checks integration-command selection and exit
status with recording tools. It never stops the host daemon. Local pre-commit,
CI-check and CI run it so early container startup cannot quietly return.
