---
name: authoring service + dungeon content registry
description: internal/dungeons (the file registry every authored dungeon lives in) and AuthoringService v1alpha1 (PutDungeon / GetDungeon) on the session stack
updated: 2026-10-15
confidence: medium-high — rpg-api#1003 single-room v3 adoption verified on released
provider tags through registry byte/metadata/full-scene preservation, real-launch member-atlas,
reload/author-edit snapshot isolation, seat-capacity and unknown-ref refusal suites; legacy v2
compatibility pinned; rpg-project#481's validate-only ungating verified through the registry
suite and a real-registry wire suite reproducing the design's three probes on encounter
v0.94.1, unknown key included; no browser walk yet
---

# authoring service + dungeon content registry

The dungeon builder's seam (rpg-project#256 under journey #169, design in
`rpg-project/ideas/dungeon-builder/design.md`): write a world file, get back
the world the game will play. Two pieces, both thin:

```
internal/dungeons/                           the registry: shipped store (FileRegistry) + world store, joined
internal/repositories/worlddungeons/         the per-world store authors save to (Redis)
internal/orchestrators/authoring/            PutDungeon / GetDungeon business logic
internal/handlers/dnd5e/authoring/v1alpha1/  proto <-> input, status mapping
content/the-mad-king.yaml                    the default dungeon (dungeons.DefaultKey)
content/reference-keep.yaml                  the keep
content/bench/                               the benchmark keep's two fixtures (rpg-project#740); not read at boot
internal/dungeons/testdata/sites/            retired walk sites the tests still play; never shipped (rpg-api#1205)
```

`content/` ships only the castle, the keep and the bench keeps;
`scripts/verify-content-allowlist.sh` (CI) fails a PR that tracks anything
else there. A slice's walk site lives in its worktree's `content/`,
untracked, and is served from `RPG_API_PATH` (rpg-project
`.agents/skills/walk`).

## Creature weapons and armor

Use `weapons:` for a creature's authored weapon refs, such as
`dnd5e:weapons:longsword`. Templates and `room.room.monsterBindings` also
accept `addWeapons:` and `removeWeapons:`; legacy `place:` accepts only the
replacement list. `ListWeapons` returns refs to write as-is. On publish and
validate, `PutDungeon` returns a retired-key refusal in `errors`, with the
field path and the toolkit's replacement sentence. The response has no atlas
and the refused file is not saved.

At launch the lobby passes the compiled site to the toolkit. The toolkit
seats loot grants for authored weapons the creature still has after arming and
for explicit template `armor:`. Loot updates the looter's stored inventory;
a witness's Story stream reports the Loot act without naming the items. Stock
stat-block equipment does not become loot. The server does not derive the
grants or rebuild the creature's combat actions.

## Structural wall promotion

The toolkit compiles wall lines, independent blocking footprints, openings and
attached doors. Its fixed layout records carry opaque content refs and canonical-
feet geometry; the API copies these through the same `AtlasToProto` used by
PutDungeon and session reads. Gameplay snapshots and the existing room/concealment
reveal events carry the toolkit-permitted wall and independent door records.
The API does not reconstruct cuts, prefix door ids, calculate visibility, or
supply mutable door state from authored starting bindings.

This adapter is an in-flight step of rpg-project#527. The real builder/game walk
and the remaining door interaction/observation work are not claimed complete by
conversion tests. The provider development pins are real pushed commits; release
pins are required before consumer merge.

## The registry (`internal/dungeons`)

`NewFileRegistry(dir, projector)` is the **shipped** store: it reads every `*.yaml` directly in `dir`
(`RPG_CONTENT_DIR`, default `./content`; subdirectories are skipped) and compiles each once through
`internal/sessionworld.Compile` — the toolkit's
`rulebooks/dnd5e/encounter/dungeonspec`, never a local copy of its geometry.
`Compile` dispatches on the file's own version: legacy v2 files compile as
always, and a v3 single-room file (`dungeonspec.Load`, rpg-api#1003) lowers
its room into the same field contract — for each declared prop, the three
numbers the engine reads out of the authored scene (`transform.x`, `.z`,
`.rotationY`) joined to the gameplay block's footprint and its two blocking
answers. The authored scene itself is content: the registry stores it
verbatim in the file and never carries it on the field (rpg-project#479).
Every compiled monster's ref is resolved against the rulebook's registry
BEFORE the dungeon is accepted (a lookup, not a rule): a file whose monster
names an unknown ref is refused with a validation error and never becomes an
entry, shipped or Put. Construction **fails** (naming the file) when a file
does not compile, when a
file's `key:` line disagrees with its filename, when two files claim one key,
or when the default (`the-mad-king`) is absent. A dungeon that silently vanished from the
picker would be a worse failure than a server that refuses to boot and says
why. Each entry's `Atlas` comes from the `AtlasProjector` — production wires
`session.Manager.AtlasOf` (`AtlasOf` over the compiled `dungeonspec.Compiled`,
the same projection `Manager.Atlas` uses), so `PutDungeon`'s atlas and
the started game's `GetAtlas` have one producer. The registry hands the
projector the ENTRY's own key, which is echoed onto `Atlas.DungeonKey`, so a
builder previewing a draft and a player in a session identify the same source.
The key is not authorization to fetch the full builder document in gameplay. A
world that compiled but will not load is a boot refusal / `Internal`, never a
`FieldError`: the stack disagreed with itself, the author did nothing.

Construction measures its load loop (read, compile, atlas projection) and
`LoadReport()` returns the file count and elapsed time. The server logs it
once at boot as `content registry: compiled <n> files in <ms>ms`: the
benchmark keep's "registry compile ms" row (rpg-project#740). The two
benchmark fixtures in `content/bench/` are generated by the toolkit's
`keepgen` and kept current by `TestBenchFixtures_MatchGenerator`. Copied
onto a shelf, they cost about 7 s of load (57 s under `-race`), mostly
atlas projection, which is why the default shelf does not carry them.

### Two stores (rpg-project#585, design R20–R24)

The shipped store is read once and **never written by a request**; its files
are references. Authors save to the **world store**
(`internal/repositories/worlddungeons`): one Redis hash per world,
`dungeon:world:<worldID>`, field = key, value `{"owner","name","yaml"}` (`name` is the compile's, written by Put so List never compiles), every write
under `WATCH`/`MULTI` with the owner check inside the transaction.
`dungeons.NewRegistry(&RegistryConfig{Shipped, World, Authoring, Projector})`
joins them into the `Registry` the lobby and authoring orchestrators see, for
one `Caller{WorldID, PlayerID}` per call (the world from `worldcontext`, the
player from `auth`; an incomplete caller is `ErrNoCaller`):

- `List(caller)` — the world's records by key (`SourceWorld`, `Owner`), then
  the single-room references by key (`SourceShipped`) that no world record
  shadows. Shipped files below root `version: 3` are left out (R23) and still
  resolve by key.
- `Get(caller, key)` — the world store, then shipped; else `ErrNotFound`.
- `Put(PutInput{Caller, Key, YAML, ValidateOnly})` — grammar
  (`ErrInvalidKey`), a shipped key (`ErrReferenceKey`), another member's key
  (`ErrOwnedByOther`), all before compiling and for validate-only too; then
  compile (`PutResult.Errors`), `ErrKeyMismatch`, and the save into the
  caller's world (`ErrAuthoringDisabled` without authoring).
- `Delete(caller, key)` / `Rename(RenameInput{Caller, Key, NewKey})` — the
  caller's own records only (`ErrOwnedByOther`, `ErrReferenceReadOnly`,
  `ErrKeyExists`, `ErrNotFound`); Rename rewrites only the root `key:` line.

The refusal sentinels' texts are the sentences the author reads; the handler
answers them as `PermissionDenied` / `AlreadyExists` with that text.

Unknown keys in the v2 dialect are pathed `FieldError`s from encounter
v0.94.1 (rpg-project#481 R2), so no refusal this service returns carries a
line number or a Go type name any more; both dialects name the key.

`ErrAuthoringDisabled` belongs to the **write** (rpg-project#481 R1). A
validate-only `Put` compiles and answers on a registry constructed read-only:
grading bytes the caller supplied touches no file and no entry, and the
builder's per-edit preview is exactly that grade. Before the fix the sentinel
was returned at the top of `Put`, ahead of the validate branch, so a read-only
registry could not grade a file at all.

The registry never re-marshals: `GetDungeon` hands back the bytes that were
`Put`, comments and spacing included (the builder's byte-identity round trip,
design §5). It reads through `Registry.Source`, which does NOT compile: a
saved dungeon the engine now refuses (a word retired since it was saved,
rpg-project#1005) still opens, and the studio's validate-only preview shows
the engine's sentence. Playing a dungeon reads through `Registry.Get`, which
compiles.

`cmd/notedwords` converts dungeons written in the words rpg-project#1005
retired (`recognized` → `noted`, `recognize` → `give` with `holder` → `to`,
`holds <prop>` → `carries`, a guard's `topic:<id>` → `noted.anyone:<id>`, a
state's `holds` → `post`): a content folder or file in place (original kept as
`<name>.yaml.before-noted-words`), or every saved dungeon in the world store
(`--world-store --backup-dir <dir>`); `--dry-run` prints what would change.

`internal/dungeons/dungeonstest` builds registries for tests: `Shipped(t)`
(the repo's `content/` with an empty world store, authoring off),
`Scratch(t)` / `ScratchReadOnly(t)` (a temp copy with authoring on / off),
`ShippedStore`, `WorldStore`, `Join`, `Caller` (the one test caller) and
`AsKey` (a shipped file as an author's own copy, since a shipped key refuses
a save).

### Seeding an empty mount

A deployment mounts `RPG_CONTENT_DIR` as a volume that is **empty on a fresh
box** (rpg-deployment's `./content` is gitignored), and the registry refuses
a directory without the default dungeon file — correctly, since "no key" must
always mean the default. So when `RPG_CONTENT_DIR` is set, `cmd/server` first
calls `dungeons.SeedShipped(dir, shipped)`: every shipped file the directory
lacks is copied in from the image through a same-directory temp file + rename, and the boot log says so. `shipped` is
`RPG_SHIPPED_CONTENT_DIR`, defaulting to `./content` (the same file the
unset-variable default loads); the image sets it to an immutable copy at
`/usr/share/rpg-api/content`, outside the working directory, so a volume
mounted over `/home/appuser/content` cannot hide the seed. Seeding is a
no-op when the two paths are the same directory. It **never overwrites**: an existing file — authored,
edited, or simply different — is left alone, and one that does not compile
is still refused by name. A missing shipped copy is a construction error
naming both paths. Tracking a second default in the deployment repo would drift
from the one the image ships; seeding from the image cannot.

## The gate

`cmd/server` constructs the registry **unconditionally** — the default must load
with authoring off because `StartEncounter` with no `dungeon_key` plays it.
`AuthoringService` is registered only when `RPG_AUTHORING_ENABLED=1`, which
then requires `RPG_CONTENT_DIR` to be set explicitly (writing into an
implicit `./content` is not something to do by accident). With the gate off a
client sees `Unimplemented` for both RPCs — the proto's documented way to
tell "authoring is off" from "server unreachable"; the web's Home-button probe
is `GetDungeon("")`, refused for the missing key before any content is read.

There are **two** fences and they now guard different things. The env var
decides whether the service exists at all, and it is the one a deployment
turns off. The registry's own `authoring` flag decides whether a `Put` may
**store**, and since rpg-project#481 it no longer decides whether a `Put` may
**grade**: a read-only registry answers `validate_only` with the engine's
defects or the atlas, and refuses only the save. In today's `cmd/server` one
variable sets both, so the ungating is not yet reachable from a deployed
client; what it buys is that the registry's second fence fences the write, and
a server that should preview without storing is now a wiring choice rather
than a code change.

| Variable | Effect |
|---|---|
| `RPG_CONTENT_DIR` | the shipped store's directory, loaded at boot and never written by a request (saves land in the world store in Redis); default `content` (the Docker image ships the repo's `content/` at `/home/appuser/content`). When set, every shipped file it lacks is seeded into it at boot |
| `RPG_AUTHORING_ENABLED=1` | registers `AuthoringService`; requires `RPG_CONTENT_DIR` |
| `RPG_SHIPPED_CONTENT_DIR` | where the seed is read from; default `content`, the image sets `/usr/share/rpg-api/content` |

## The content hash (rpg-project#1001)

`PutDungeon` (validate-only and save) and `GetDungeon` return
`content_hash`: the engine's hash of the compiled dungeon
(`dungeonspec.Compiled.ContentHash()`), the value a run launched from that
content records on its `scene_content` beat (with its `key` and `engine`).
A compiled entry holds it (`Entry.ContentHash`, taken in `compileEntry`), so a
check, a save and a shipped reference cost nothing extra. `GetDungeon` still
reads through `Registry.Source` and never compiles to open; for a world
record it compiles once more only to hash (`dungeons.SourceHash`, about
110 ms for the castle on a laptop), and a file that no longer compiles opens
with an empty hash. `lobby.StartEncounter` passes the resolved dungeon key to
the session's launch (`start_encounter_session_stack.go`), so the record's
`scene_content.key` names it. `content_hash_acceptance_test.go` proves the
record's hash equals what the studio was handed.

## The machine words (`GetMachineWords`, rpg-project#997)

`GetMachineWords` hands the studio every word a behaviour machine's step may
use, as the engine this binary was built with publishes it
(`encounter.MachineWordsWith` over the session's senders, `internal/sessionworld/senders.go`): beats, conditions, acts and comparisons, each
with where it is written, what it takes and its labels. It takes no file, so
the studio's dropdowns exist before any file compiles. The handler copies the
table field for field (`get_machine_words.go`); four fields cross under the
wire's names (`BeatWord.Names` → `names_someone`, `Written.In` → `part`,
`Arg.Default` → `default_value`, a read-back connection's `Not` →
`negated`). `encounter_version` is the encounter module's version from the
binary's build info (`runtime/debug.ReadBuildInfo`): the pinned release, in
the built server and under `go test` alike; empty only for a binary built
without module info. Auth is every authoring read's: a signed-in player with
the Build permission (`internal/auth/role_policy.go`), and only while
`RPG_AUTHORING_ENABLED=1` registers the service.

The table's who-words (`encounter.WhoWords()`, rpg-project#1001) cross as
`who_words`, each `MachineWhoWord {word, plays, label, allowed_in, way}`
(the engine's `Role` and `Allowed` under the wire's names). The read-back's
who edges on a topic given or read (`about`, `takes`, `may-note`, `whose`,
`on`, `enters`) need no mapping of their own: they ride the connection's
existing fields.

A read-back connection of kind `condition` carries `is`, `op`, `negated` and
`at`: the value a step's condition compares, its comparison, whether the step
needs it false, and where it sits in the step's `when`.
`machine_words_test.go` compares the response and a fully set connection
against the Go types by reflection, so a field the engine adds and this api
does not copy fails there.

## The status words (`GetStatusWords`, `SayStatus`, rpg-project#1097)

`GetStatusWords` hands the studio every word an author may write in a status
effect, as the rules this binary was built with publish them
(`status.Words()`): where each is written, what it takes, its closed values,
bounds and labels. `SayStatus` says one whole status in a sentence built from
those labels (`status.Say()`), one part per row. The handlers
(`get_status_words.go`, `say_status.go`) copy field for field and word
nothing; `status_json` goes to the rules untouched. A refusal is one
`FieldError{path, message}` carrying the rules' `Path` and `Says` exactly, so
a refusal about the whole status has an empty path. Any other failure is an
RPC error, never an empty sentence. `rulebook_version` is the
`rulebooks/dnd5e` module's version from the binary's build info. Both are a
signed-in player's with the Build permission, like the machine words.
`status_words_test.go` compares the response with the Go types by reflection.

## The item words (`GetItemWords`, rpg-project#850)

`GetItemWords` hands the studio every word an author may write for an item, as
the rules this binary was built with publish them (`magicitems.Words()`): where
each is written, what it takes, its closed values, bounds and labels, and for
each ability an item can let its wearer use, the words that ability takes. The
handler (`get_item_words.go`) copies field for field and words nothing and
reorders nothing; a value's `with` is copied by the same function, so the copy
is recursive, and a nil `Bounds` stays unset. `rulebook_version` is the
`rulebooks/dnd5e` module's version from the binary's build info. It is a
signed-in player's with the Build permission, like the status words.
`item_words_test.go` compares the response with the Go types by reflection, so
a field the rules add and this api does not copy fails there.

## Transport rules (the proto's, enforced in the handler)

- A request that cannot name its target — empty key, bad charset, key/file
  mismatch — is a gRPC `InvalidArgument`, no body.
- A well-formed request whose file does not compile is **OK** with
  `errors` populated and `atlas` unset. `validate_only` never refuses a
  half-drawn map, and is never refused by a read-only registry
  (rpg-project#481).
- `errors` empty ⇒ compiled; `atlas` set, naming the saved entry on
  `dungeon_key`; stored unless `validate_only`.
- `GetDungeon` unknown key → `NotFound`.
- Both RPCs require an authenticated caller; no per-player ownership exists on
  a dungeon yet (rpg-api#803 tracks verb authorization generally).

`PutDungeonResponse.atlas` is produced by the **same** `AtlasToProto` the
session handler's `GetAtlas` uses (exported for exactly this reason): one
producer of the wire atlas, so the builder has no second geometry to keep in
step with the game. The deprecated `GetAtlasResponse.room_scene_json` is
never filled by either caller: what a room looks like is the authored file,
fetched by `dungeon_key` through the ungated `GetDungeon`.

## Toolkit pins

Encounter **v0.107.0** (rpg-api#1053, toolkit#1902) adopts the in-place
v4 declarations-and-bindings cleanup. Single-room documents now write
`room.room.monsterDeclarations`; faction membership lives under
`room.room.monsterBindings.<id>.faction`. Old key locations are rejected by
the toolkit with migration diagnostics, passed through by the registry.
The v2 region dialect (including `reference-front-room.yaml`) is unchanged.
`creature-facts-walk.yaml` and the single-room test fixtures use the new shape;
operator-owned saved compositions must be migrated separately. Rejected saves
preserve the previous registry entry and disk bytes, covered by
`CreatureFactsWalkSuite/TestRetiredDeclarationKeysCannotOverwriteTheSavedRoom`.
No runtime snapshot rewrite or API-side schema alias is introduced.

The single-room slice (rpg-api#1003) landed on `rulebooks/dnd5e/encounter`
v0.87.0 and `rulebooks/dnd5e/session` v0.94.0, which carried the authored
scene through the engine. Presentation-is-content (rpg-project#479) took it
back out: encounter v0.94.0 drops the presentation types, session v0.99.0
replaces `Atlas.RoomSceneJSON` with `Atlas.DungeonKey`, and protos v0.1.204
adds `GetAtlasResponse.dungeon_key` and deprecates `room_scene_json`.
Encounter **v0.94.1** (rpg-project#481 slice 1, toolkit#1843) gives a v2
unknown key a pathed `FieldError`; session stays at v0.99.0. The
earlier T1/T2/T3 wave notes below
are that wave's record; the dispatch this component consumes is versioned
inside dungeonspec, so v2 content needed no change.

Built on plan items T1/T2 (`rpg-toolkit` `feat/256-regions-dungeonspec-v2`,
encounter `v0.31.0`) and T3
(`feat/256-atlas-regions`, session `v0.22.0`)
as released tags. What they gave this
component: dungeonspec **version 2** (regions, walls, doors, absolute
`place`; `Validate` returns every defect with its YAML path, `Decode`
defects carry `line N`), `Seat.At`/`MonsterPlacement.At` as absolute offset
cells (so `sessionworld` asks `encounter.HexCellAt` for the axial cell and
the throwaway-encounter projection is gone), `session.Atlas.Regions`, and
`Manager.AtlasOf`. The reference tomb (now `internal/dungeons/testdata/sites/reference-tomb.yaml`, rpg-api#1205) is T2's golden v2 file —
the same 224 cells, boundaries, doorways and props version 1 produced, with
three regions added.

## Tests that gate

- `internal/dungeons/registry_test.go` — boot refuses a non-compiling file
  naming it; name/key mismatch refused; default dungeon required; validate-only
  never writes, and is answered (defects or atlas) by a read-only registry that
  still refuses to store; Put then Get returns bytes unchanged (and a fresh registry over
  the directory sees them); compile failure is a body; key mismatch /
  charset / authoring-off refusals; overwrite leaves no temp files; 16
  concurrent Puts on one key serialize under `-race` and the final file is one
  writer's file whole.
- `internal/handlers/dnd5e/authoring/v1alpha1/handler_test.go` — the transport
  rules above over a mocked registry.
- `internal/handlers/dnd5e/authoring/v1alpha1/validate_only_wire_test.go` —
  `PutDungeon{validate_only}` end to end over a REAL registry constructed
  read-only, on the shipped front room: the unedited file grades with its
  atlas, a real save is still `FailedPrecondition`, and the design's three
  probes come back as the engine's own paths — `place[0].faction` for a
  placement in an undeclared faction, `factions[0].on.intimdate_failed` for a
  misspelled trigger, and `factions[0].tempre` for an unknown key, whose whole
  message is pinned because slice 1's fix is that nothing but the key and the
  legal keys is left in it.
- `internal/orchestrators/lobby/start_encounter_session_stack_test.go` —
  unknown `dungeon_key` refused before any write; explicit default key is the
  tomb; a dungeon that arrived through `Put` starts, its `GetAtlas` carries
  its regions and is **cell-for-cell the atlas `Put` answered** (one
  producer), with doors minted under the authored key; `ListDungeons` reads
  the registry.
- `internal/dungeons/registry_single_room_test.go` — the authored single-room
  v3 suite: validate-only writes nothing; save/Get/List and a fresh registry
  over the saved directory preserve the exact bytes, metadata and the full
  decoded scene graph; a failing REAL save (unknown monster ref) keeps the
  prior bytes and entry on the registry and on disk; an unknown ref is
  refused before any entry exists.
- `internal/orchestrators/lobby/start_encounter_single_room_test.go` — the
  authored room launches: the full scene, the member atlas, actor cells
  including a negative odd axial row, SDK-owned monster defaults, reload and
  author-edit snapshot isolation, and the seat-capacity no-write refusal.
- `internal/integration/session/acceptance_test.go` — the session acceptance
  loop re-authored on regions (absolute offset cells, declared seam walls,
  open doors on the edges they leave out, `encounter.HexCellAt` for every
  cell the verbs speak).

## Related

- [`lobby-service.md`](./lobby-service.md) — `dungeon_key` routing and `ListDungeons`.
- [`authoring.md`](./authoring.md) — the deleted old-dialect predecessor (history).
- `rpg-project/ideas/dungeon-builder/{design,plan}.md` — design and the per-module plan.
