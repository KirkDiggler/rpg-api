# API test inventory — S1 working map

[Story](https://github.com/KirkDiggler/rpg-project/issues/1353) ·
[S1](https://github.com/KirkDiggler/rpg-project/issues/1358) ·
[S2](https://github.com/KirkDiggler/rpg-project/issues/1360) ·
[S3](https://github.com/KirkDiggler/rpg-project/issues/1362)

Snapshot of `fce3cd81` plus S1's Docker-startup fix, S2's authoring fixtures,
and S3's shared character-harness content. This is a map for choosing
the next slice, not a new test policy or a per-assertion audit. Mixed suites
need closer reading before anything is removed.

## What runs where

- `make test` / `make test-unit`: `./...`, short mode, race detection and
  temporary coverage. Docker-backed tests skip. **In-process gameplay and
  content tests still run**: short does not mean unit-only or fast yet.
- `make test-integration`: `./internal/integration/...`, race detection,
  no short flag. The harness owns Redis containers; Docker must be available.
- `make test-all`: short suite, then integration packages. Some in-process
  integration cases run twice. This slice leaves that duplication alone.
- `make test-ci` / the Go-test stage of `make ci-check`: full race+coverage,
  excluding generated/mocked packages and `cmd/server`, as CI does.
  `make test` still covers `cmd/server`; CI excludes it already, not because
  of S1. CI also runs the opt-in bench-fixture check separately.
- No integration build tags select these tests. `miniredis` runs in process
  and does not need Docker. See [running tests](how-to/run-integration-tests.md).

## Package map

Four useful kinds: **contract** (API boundary/orchestration), **infrastructure**
(storage, transport, concurrency), **gameplay** (real toolkit scenarios), and
**content** (authored files and compilation). These can overlap. All packages
below run in the default short suite unless the row says otherwise.

Paths are relative to the repository root. Grouped rows explicitly list each
package they cover.

| Package(s) | What the tests prove / kind | Dependencies and mixed cases |
| --- | --- | --- |
| `cmd/server` | Service registration, configuration/role rollout, logging, boot content — contract/content | Mock capabilities and real compiled sites; no Docker |
| `cmd/sandboxseed` | CLI flags and required configuration — contract | No live server |
| `cmd/notedwords` | Migration command, backup/dry-run and content/store paths — contract/infrastructure/content | Temporary files and miniredis |
| `internal/apierr` | Typed errors and validation envelopes — contract | No infrastructure |
| `internal/auth` | Identity, ownership, role policy, cache and request admission — contract/infrastructure | Mock/local HTTP providers, timers; no real Discord |
| `internal/worldcontext` | World identity carried in context — contract | No infrastructure |
| `internal/converters/customization` | Appearance mapping, including absent vs present-empty — contract | Supplied proto/toolkit values |
| `internal/handlers/api/composition/v1alpha1` | Request/response and ownership mapping plus Redis round-trip — contract/infrastructure | Mocks and miniredis |
| `internal/handlers/api/v1alpha1` | Dice RPC validation/mapping — contract | Mock orchestrator |
| `internal/handlers/dnd5e/authoring/v1alpha1` | Auth, errors, catalogs, file grading and read-back — contract/content | Mocked boundary tests mixed with real registries/compiler; reference shelves reused, writable world stores kept per-test |
| `internal/handlers/dnd5e/lobby/v1alpha1` | Lobby identity, ownership, status mapping, stream lifecycle — contract/infrastructure/gameplay | Real session manager/miniredis remain in handler setup; content cost even for small handler cases |
| `internal/handlers/dnd5e/sdkerr` | SDK sentinel → gRPC status — contract | No world setup |
| `internal/handlers/dnd5e/session/v1alpha1` | Intent forwarding, caller/seat ownership, returned facts and errors — contract | Mostly mock Manager; local transport and supplied projections. `cast_test.go` is a useful narrow-boundary example |
| `internal/handlers/dnd5e/session/v1alpha2` | Act/record conversion, replay/live streams, raw bytes and dev gates — contract/infrastructure | Supplied events and in-process stream fixtures |
| `internal/handlers/dnd5e/sessionaccess` | Character ownership and session admission — contract | Mock readers |
| `internal/handlers/dnd5e/sessionpresentation/v1alpha1` | Dice-plan mapping, access and stream cancellation — contract/infrastructure | Mock service and streams |
| `internal/handlers/dnd5e/v1alpha1/character` | Character/draft/catalog/proficiency/level-up mapping — contract | Mock services plus real catalog/character values; distinguish field preservation from rule expectations |
| `internal/handlers/dnd5e/v2/character` | Private sheet/equipment responses and custom-item mapping — contract | Mock service and supplied character data |
| `internal/orchestrators/character` | Draft lifecycle, repository calls, equip/finalize/read projections — contract/gameplay | Mocks plus real toolkit load/fold/equip; AC/catalog assertions are mixed candidates |
| `internal/orchestrators/composition` | Identity minting, snapshot persistence, errors — contract | Mock repository |
| `internal/orchestrators/dice` | Roll-session persistence and ability-score roll behavior — contract/gameplay | Mock repository, real rolls; drop-lowest/standard-array assertions deserve ownership review |
| `internal/orchestrators/authoring` | Save/grade content and forward defects — contract/content | Real compiler + scratch shelves; repeated compilation |
| `internal/orchestrators/lobby` | Lobby lifecycle and launch contract, then real session/party/loot scenarios — contract/gameplay/content | Mocked launch tests coexist with `SessionStackSuite`, miniredis and real sites |
| `internal/orchestrators/session` | SDK repository adapters, fencing, pieces, records, locks, continuations, brokers and site cache — infrastructure/contract | Primarily miniredis and controlled concurrency; some real SDK values/verbs |
| `internal/orchestrators/sessionpresentation` | Plan validation, publish/subscribe and limits — contract/infrastructure | Mock repository |
| `internal/repositories/character`, `internal/repositories/character_draft`, `internal/repositories/characterconfig` | Canonical data round-trip, indexing, isolation, absent/corrupt records, expiry — infrastructure | miniredis; no Docker |
| `internal/repositories/composition`, `internal/repositories/dice_session`, `internal/repositories/lobby` | Snapshot/roll/lobby storage, ownership keys, TTL and indexes — infrastructure | miniredis; lobby also has in-memory adapter cases |
| `internal/repositories/sessionpresentation`, `internal/repositories/world`, `internal/repositories/worlddungeons` | Pub/sub idempotence and TTL, world policy isolation, verbatim authored storage — infrastructure | miniredis; no Docker |
| `internal/integration/character` | Native creation/finalization/private reads, all-class/catalog and seeding flows — infrastructure/contract/gameplay | **Skipped in short mode**; one shared Redis container and one compiled reference shelf, fresh full server/mutable state per case |
| `internal/integration/harness` | Real-server smoke plus client/lease/cleanup behavior — infrastructure | Smoke **skipped in short mode**; lifecycle/client and borrowed-shelf isolation tests run without Docker |
| `internal/integration/sessionpresentation` | Cross-server delivery of a dice throw — infrastructure | **Skipped in short mode**; one Redis container shared by two server instances |
| `internal/integration/world` | World-scoped auth/role admission over real gRPC — infrastructure/contract | Local HTTP, bufconn and miniredis; runs in short mode |
| `internal/integration/session` | Full session verbs, storage/reload and story delivery; class/spell behavior and castle scenarios — gameplay/contract/content | miniredis and real toolkit. Runs in short mode; largest runtime. Spell/class permutations mix rule proof with useful wire/persistence checks |
| `internal/dungeons` | Registry/store semantics, seed/default files, grading/refusal mapping, content fixtures — content/contract | Real compiler/projector; shared shelf plus scratch stores. Bench fixtures opt in separately |
| `internal/dungeons/dungeonstest` | Fixture compiler reports a broken shelf — content/test infrastructure | Temporary file and miniredis |
| `internal/sessionworld` | Content loading, placements, templates, factions, authored behavior and geometry — content/gameplay | Real toolkit compiler, shipped/retired YAML. Separate checks of our files from generic compiler-rule permutations |
| `internal/notedwords` | The retired-words converter: dialogue is never touched, a `holds` is never guessed, withdrawn words convert, the shipped castle and a converted file convert to themselves — content | A few lines of old words and the shipped castle; no compilation |
| `internal/sandboxseed` | Generic choice submission and seed persistence — contract/content | Fake clients/stores; gallery weapon counts/catalog values need scrutiny before treating as API contracts |

This accounts for the 44 packages containing test files in the snapshot
(including test helpers/benchmarks). The other 35 packages have no direct test
files: mostly interfaces, mocks, entities and utilities, or code exercised by
consumers. This is not a coverage claim. Re-list with:

```bash
go list -f '{{if or .TestGoFiles .XTestGoFiles}}{{.ImportPath}}{{end}}' ./...
```

### Large/mixed suites worth inspecting next

- `integration/session`: spell families (`shield_of_faith`, `inflict_wounds`,
  `burning_hands`, `war_proficiencies`) combine rules with replay/private-sheet
  checks. Castle gate/arrest/interaction families repeatedly launch and walk
  the real castle. Keep the boundary claims; do not assume entire files can go.
- `integration/character`: `CharacterCreationSuite`, `LevelUpClassesSuite`
  and `SandboxSeedSuite` keep the full harness but reuse its reference shelf in
  S3. Rule-ownership review is still open: `knowledge_test.go` even calls
  toolkit skill-modifier arithmetic after its useful RPC round-trip checks.
- Authoring-handler `ValidateOnlyWireSuite`, `TwoStoresWireSuite` and the
  scenery/geometry suites reuse read-only shelves in S2. Authoring-orchestrator
  scenery/template suites still rebuild broad shelves for narrow questions.
  `ReadBackWireSuite` and `dungeonstest.ShippedStore` show reusable setup patterns.
- Lobby `SessionStackSuite` and handler setup mix launch-contract proof with
  real world behavior. Avoid replacing storage/stream assurance with mocks
  just to make the package faster.

## Cost reference (not an S1 before/after comparison)

[CI run 46207023075](https://github.com/KirkDiggler/rpg-api/actions/runs/46207023075),
API `15b55b3e`, predates this snapshot. Full race+atomic coverage: 12m38s job,
10m35s test step. Its `test-json` artifact reports:

| Package | Elapsed |
| --- | ---: |
| `internal/integration/session` | 484.9s |
| `internal/integration/character` | 253.7s |
| `internal/handlers/dnd5e/authoring/v1alpha1` | 180.8s |
| `internal/orchestrators/lobby` | 130.0s |
| `internal/dungeons` | 64.7s |
| `internal/orchestrators/authoring` | 57.7s |

Packages overlap; do not sum these into wall time. S1 fixes Docker dependence;
S2 reduces authoring-handler setup cost, and S3 removes per-case character
harness compilation. Their verification and comparable timing evidence live on
the slices/PRs; no speed target is inferred from these older numbers. Session
gameplay and the other packages' compile costs remain.

## Checks outside the ordinary Go run

- `scripts/test-modes.test.sh`: real short-mode Docker independence and
  integration Make dispatch/failure propagation; local gates and CI.
- `scripts/ci-checks.test.sh`: check-only tooling preserves dirty trees/indexes;
  local pre-commit/CI-check gates. Uses disposable repositories and stub tools.
- `scripts/test-budget.test.sh`: budget/log-parser fixtures; CI. The budget
  checker consumes the real CI JSON stream and its package-qualified allowlist.
- `scripts/seed-weapon-gallery.test.sh`, `scripts/toolkit-local-override.test.sh`:
  standalone shell-tool contract checks; not part of `make test`.
- `scripts/verify-release-pin.sh`, `scripts/verify-content-allowlist.sh`: live
  dependency/content checks, not Go tests; CI/local-check entry points.
- `scripts/test-class-validation.sh` and root `test_fighter_validation.sh`:
  manual live-server/client probes, not hermetic suite coverage. Their external
  prerequisites and continued usefulness need checking before adopting them.
- `TestBenchFixtures_*`: `RPG_MEASURE=1`, explicit `-run TestBenchFixtures`;
  required separate CI step, no race. Ordinary local `test-all`/`test-ci` do
  not opt these in.
- Session `TestMeasure_AnswerAndFirstBeat` and `measure_*` helpers: opt-in
  `RPG_MEASURE=1`, external **flushable** Redis via `RPG_MEASURE_REDIS` and
  additional measurement knobs. Not ordinary CI coverage; never point them
  at a gameplay store.
- `TestUESpikeServe`: opt-in long-lived manual fixture using `UE_SPIKE_ADDR`
  and `UE_SPIKE_INFO`. The other UE fixture contract tests run normally.
- Go benchmarks (for example authoring read-back) require `-bench`; normal
  `go test` does not execute them.
