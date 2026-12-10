---
name: table path
description: How rpg-api serves a game table — a request becomes a toolkit session call, what comes back becomes protos, and nothing is derived here
updated: 2026-12-10
confidence: high — every symbol below is read from the code
---

# table path

A game table is a table of seats where a game is played: a hand of dice, a
drinking contest. The toolkit session owns the game. rpg-api carries the
request in and the answer out.

## What rpg-api does, and what it does not

rpg-api does three things for a table:

1. It binds the request's member to the caller and builds a session input.
2. It calls the toolkit session: `Manager.TableMove` for a move, `Manager.Tables`
   for the list, `Manager.Acts` for the story.
3. It converts what comes back to protos, field for field.

It derives nothing and builds no game content. It does not judge a move, sort a
score, compute a total, pick an audience or read a time, a roll or a score
from a client. The words a player reads on a refusal are the toolkit's.

## Reading order

Handlers (`internal/handlers/dnd5e/session/`):

- `v1alpha1/table_move.go` — `Handler.TableMove` binds the caller with
  `callerActingAs`, builds the input with `tableMoveInputFromProto`, stamps the
  server's own clock (`Handler.clock`), calls `Manager.TableMove`, and answers
  with the table, `saveReportToProto` and `deliveryReportToProto`.
- `v1alpha1/list_tables.go` — `Handler.ListTables` calls `Manager.Tables`,
  converts each table for the one caller, and copies the refused tables.
- `tableconv/convert.go` — `GameTableToProto` spells one table view as a
  `GameTable`. `handResultToProto` spells one settled hand.
- `tableconv/per_viewer.go` — `StampPerViewer` sets `as_of`.
  `WithWatchingNext` sets `watching_next`. Both run on per-viewer answers only.
- `tableconv/offers.go` — `WithOffers` adds the viewer's offers.
  `moveOfferToProto` spells one offer. `sendsArm` and `sendsToProto` turn the
  session's word for how a move is sent into the wire's `TableMoveSend`.
- `v1alpha2/convert_act.go` — `tableStepToProto` and `spellTableStep` spell one
  table step. `tableStepKindToProto` maps the toolkit's step kinds to wire
  kinds. `tableStepKindsWithARoll` says which wire kinds may carry a roll.
- `v1alpha2/convert.go` — `recordTableStep` spells a step read from the record,
  the one path that may spell a compared step.
- `v1alpha2/get_story.go` and `v1alpha2/stream_events.go` — a member's acts come
  from `Manager.Acts`. The toolkit decides which acts a member has.
- `sdkerr/errors.go` — `StatusErrorFor` maps a toolkit error to a gRPC status.

Content (`internal/dungeons/`, `cmd/server/`):

- `internal/dungeons/registry.go` — `NewFileRegistry` loads every `*.yaml` in
  the content directory. `compileEntry` compiles each through `sessionworld.Compile`,
  then `contentRefusals` runs the session's `CheckContent`.
- `cmd/server/server.go` — at boot, when `RPG_CONTENT_DIR` is set, `SeedShipped`
  first copies the shipped files the directory lacks and never overwrites one.
  The server builds the shipped registry from
  `RPG_CONTENT_DIR` (the shipped `content` directory when it is unset and
  authoring is off) and warms each site with `warmShippedSites`.
- `internal/dungeons/stores.go` — `storeRegistry.Put` is the studio's save. It
  compiles through `compileEntry`, so it holds a site to the same checks.
- `internal/handlers/dnd5e/authoring/v1alpha1/put_dungeon.go` — `Handler.PutDungeon`
  returns a file that does not compile as an OK response carrying `errors`.

## How a request becomes a session input

`tableMoveInputFromProto` reads the request's one arm. The session, table and
member are copied from the request.

| Request arm | `TableMoveInput.Kind` | Also copied |
|---|---|---|
| `sit` | `TableMoveSit` | |
| `leave` | `TableMoveLeave` | |
| `sit_out` | `TableMoveSitOut` when `out` is set, else `TableMoveSitIn` | |
| `deal` | `TableMoveDeal` | |
| `roll` | `TableMoveRoll` | |
| `show` | `TableMoveShow` | |
| `play_on` | `TableMovePlayOn` | |
| `watch` | `TableMoveWatch` | |
| `turn` | `TableMoveTurn` | `Index`, `Face`, `Move` (the move's name, as sent) |
| `play` | `TableMovePlay` | `Move` (the move's name, as sent) |
| `keep` | `TableMoveKeep` | `Picks`, in the order sent |

A request with no arm, or a `play` with an empty name, is `InvalidArgument` with
the sentence `tablemove: name exactly one move`. Every other check is the
session's. The handler never reads the caller's offers.

## Where a refusal comes from

The toolkit writes the sentence, and it says the game's own word for a thing when
the game writes one (`It is not your go at this table.` for a game that names the
turn `go`). `StatusErrorFor` keeps it and picks the code:

- A request built wrong is `InvalidArgument`. `ErrBadTableMove` is one: a name
  that is not offered, a pick that is not a die.
- The table's state refusing a well-formed move is `FailedPrecondition`.
  `ErrHandOpen`, `ErrNoHand`, `ErrCannotCover`, `ErrAlreadyWatching` and
  `ErrTableFromBeforeTheChange` are some of them.

A table saved in an old shape does not stop the list. `Manager.Tables` leaves it
out of `Tables` and names it in `Refused`. `ListTables` copies each one to
`ListTablesResponse.refused` with the table id and the words, verbatim. A move
at it is refused with `ErrTableFromBeforeTheChange`.

## What a table's view carries

`GameTableToProto` copies. The dice (`dice`, `sides`, `keep_at_least`,
`face_scores`, `low_wins`) come from `View.Facts`. A game with no pieces has no
facts, and those fields stay unset. `scores` copies `View.Scores` in the order
given, with an empty `member_id` for a score the whole table shares. `cheats`
copies `View.Cheats`. `game.words` copies the game's own names for its things
(`View.Game.Words`) verbatim: it makes no plural, article or capital and filters no
key. An empty map leaves the field unset.

Three answers carry a table:

- `TableMoveResponse.table` and `ListTablesResponse.tables` are built for one
  viewer. They carry `offers`, `as_of` and `watching_next`.
- `TableStepAct.table` is one view shared by everyone a step is told to. It
  never carries `offers`, `as_of` or `watching_next`.

## Step kinds and rolls

`spellTableStep` looks the toolkit's kind up in `tableStepKindToProto`. A kind
with no row is `TABLE_STEP_KIND_UNSPECIFIED`, with the rest of the step intact,
and is logged once per kind. Two groups have no row:

- The steps the toolkit keeps for the record only: `status_refused`,
  `nothing_applied` and `moved`.
- Two steps the toolkit tells to every seat and the wire has no value for yet:
  `not_dealt` (a seat sits a hand out) and `no_hand` (a deal opened no hand).
  Players receive both as `UNSPECIFIED`.

A roll goes on the wire only for the kinds in `tableStepKindsWithARoll`:
`WATCHED`, `TURNED` and `SAVE_WORKING`. A roll fed to any other kind is dropped.
`SAVED` never carries one.

A compared step is spelled only by `recordTableStep`. On a player's path it is
refused.

## One followed example: a drink in the contest

The contest is a written game with a move named `drink`. A player is offered it
as a `play` offer.

1. The client sends `TableMoveRequest` with the `play` arm and `move: "drink"`.
2. `Handler.TableMove` checks the caller owns the member, and reads the arm. The
   input is `Kind: TableMovePlay`, `Move: "drink"`, `At` the server's clock.
3. `Manager.TableMove` judges the name against the caller's offers, rolls the
   save and applies the game's rules. A name not offered comes back as
   `ErrBadTableMove`, and the caller gets `InvalidArgument` with the toolkit's
   sentence.
4. The answer is the mover's table with `offers`, `as_of` and `watching_next`.
   Its `scores` hold `dc` and each seat's `drinks`. The pot, `kitty`, is the
   hand's, not a score of the view.
5. The table steps reach each member through `Manager.Acts`. `SAVED` reaches the
   seats and a bystander, with the move and the total and no roll.
   `SAVE_WORKING` reaches the saver alone, with the roll. A failed drink also
   tells `OUT`, with the move that failed.

`internal/integration/session/table_contest_acceptance_test.go` does this on a
real manager:

- `TestContest_APlayerMakesTheOfferedMoveByNameAndTheScoresCarryThrough` plays
  the offered move and reads the scores.
- `TestContest_ANameNotOfferedIsRefusedWithTheToolkitsReason` sends a name that
  is not offered.
- `TestContest_SavedReachesEverySeatAndABystanderAndTheWorkingTheSaverAlone`
  reads each member's stream.
- `TestContest_AFailedSaveReadsOutWithTheMoveNotFolded` reads the `OUT` step.

## Where each wire field comes from, and who may see it

| Wire field | Where its value comes from | Who may see it |
|---|---|---|
| `GameTable.game` dice fields | `View.Facts` | everyone who sees the table |
| `GameTable.game.slots`, `roll_beat_seconds` | `View.Game` | everyone who sees the table |
| `GameTable.game.words` | `View.Game.Words`: thing to `one`, `many`, `a`, every key and form as given; unset when the game writes none | everyone who sees the table, on every table, with the game |
| `GameTable.scores` | `View.Scores` | every seat and a bystander, on a step's table and a per-viewer answer |
| `GameTable.offers` | `TableMoveOutput.Offers`, `TablesOutput.Offers` | the viewer's own seat, per-viewer answers only |
| `GameTable.as_of` | the server's clock (`Handler.clock`) | the viewer, per-viewer answers only |
| `GameTable.watching_next` | `View.WatchingNext` | the viewer's own seat, per-viewer answers only |
| `GameTable.past_hands` | `View.Past` | the per-viewer answers (`TableMoveResponse.table`, `ListTablesResponse.tables`), never a step's table |
| `GameTable.last_hand` | `View.Last` | every seat and a bystander, on a step's table too |
| `TableHandSeat.rolled` | `View.Hand` seats | the roller sees the faces; other seats see `under_cup` |
| `TableHandSeat.watching`, `turned` | `View.Hand` seats | the viewer's own seat only |
| `TableHandSeat.turns_left` | `View.Hand` seats; nil stays unset and 0 stays 0 | the viewer's own seat only |
| `ListTablesResponse.refused` | `TablesOutput.Refused` | the caller who listed |
| `TableStepAct.kind`, `seat_member_id`, `move`, `total` | the step | whoever the toolkit tells the step to |
| `TableStepAct.roll` | the act's roll | for `SAVE_WORKING`, the saver alone; for `WATCHED` and `TURNED`, whoever the toolkit tells them to |

The audience of a step is the toolkit's. rpg-api converts the steps a member
has and adds no reader. rpg-api enforces none of the third column: every row is
the toolkit's view. Each is pinned by an acceptance test on a real manager:

- `game.words`: `TestWords_EveryViewerReadsTheGamesWordsAndASiteWithNoneSendsNone`
  (a seat, another seat and a bystander read the same words, on the move's answer
  and on a step's table) and `TestGameTableToProto_AGamesWordsAreCopiedVerbatim`.
- `past_hands`, `last_hand` and a step's table: `TestAcceptance_AHandAtTheTableIsPlayedThrough`
  and `TestGameTableToProto_ARecordedStepCarriesNoPastHands`.
- `under_cup` and `rolled`: `TestAcceptance_ARollUnderTheCupIsToldOnlyToTheRoller`.
- `watching` and `turned`: the watch scenes in `table_watch_acceptance_test.go`
  (`seatFlagged`).
- `turns_left`: `requireLeftOnlyOnOwnSeat` in `table_turn_limit_acceptance_test.go`.
- `watching_next`: `table_watch_next_acceptance_test.go`.
- The `SAVE_WORKING` roll: `TestContest_SavedReachesEverySeatAndABystanderAndTheWorkingTheSaverAlone`.

## What it does not do

- It builds no game and holds no game rule.
- It never reads a time, a roll, a score or a total from a client.
- It does not judge a move name. The session refuses one that is not offered.
- It does not sort, filter or add a score.
- It does not set `offers`, `as_of` or `watching_next` on a step's table.
- It does not migrate or reset a table saved in an old shape.
- It does not refuse an act for a step kind it has no row for.
- It does not load a site that fails the compile or the content check: one such
  file in the content directory stops the boot, and the studio's save returns it
  as `errors`.
