# Run — 2026-12-09 — Base game S8c: the API runs the newest table and carries each viewer's offers

Slice [rpg-project#1632](https://github.com/KirkDiggler/rpg-project/issues/1632) of story [rpg-project#1605](https://github.com/KirkDiggler/rpg-project/issues/1605) (it includes the S12b half of [rpg-project#1620](https://github.com/KirkDiggler/rpg-project/issues/1620)). Base: `rpg-api` `dev` at [`a091c06f`](https://github.com/KirkDiggler/rpg-api/commit/a091c06f).

## Shipped

- Pins moved alone: `rulebooks/dnd5e/session` v0.275.2 to v0.275.4, `rulebooks/dnd5e` v0.283.4 to v0.283.9, `rulebooks/dnd5e/resolution` v0.99.1 to v0.99.2. Everything compiled unchanged; the one failing test was the existing guard `TestStatusError_MapsEverySDKSentinel` — [07a3e8e4](https://github.com/KirkDiggler/rpg-api/commit/07a3e8e4).
- `sdkerr` maps `ErrTableFromBeforeTheChange` and `ErrCannotPayAtTable` to FailedPrecondition, sentence kept — red [ddcf79a6](https://github.com/KirkDiggler/rpg-api/commit/ddcf79a6), green [ff31d13f](https://github.com/KirkDiggler/rpg-api/commit/ff31d13f).
- `tableconv.WithOffers` adds one viewer's offers to a per-viewer table; `GameTableToProto` still takes none — stub [938de289](https://github.com/KirkDiggler/rpg-api/commit/938de289), red [6a3a7d21](https://github.com/KirkDiggler/rpg-api/commit/6a3a7d21), green [f8716e1c](https://github.com/KirkDiggler/rpg-api/commit/f8716e1c).
- `TableMove` and `ListTables` call it with the session's offers (the list by table id); the step path is untouched — red [fdfdf3ce](https://github.com/KirkDiggler/rpg-api/commit/fdfdf3ce) with [30f4f03c](https://github.com/KirkDiggler/rpg-api/commit/30f4f03c), green [98b5f9d4](https://github.com/KirkDiggler/rpg-api/commit/98b5f9d4).
- Tests that pass on arrival (the mapping already made them true): every real table refusal, an old run, a coin shortfall — [cb166694](https://github.com/KirkDiggler/rpg-api/commit/cb166694).

## Decided

- Offers ride only on the two per-viewer answers. A nil from the session leaves `offers` absent ("does not say"); a present list with no moves is written present and empty; a step, act, event and record entry carry none (a protoreflect walk in `TestAcceptance_NoStepActOrRecordCarriesOffers`).
- An unknown `sends` word is UNSPECIFIED and logged, never guessed. All ten session words have their own arm.
- Three lines of `TestAcceptance_AsOfRidesOnlyThePerViewerAnswers` asserted `Nil` offers on a move answer, a read and a list (S12a). They now assert the session's own list for that viewer; approved on the issue — [fdfdf3ce](https://github.com/KirkDiggler/rpg-api/commit/fdfdf3ce). The step lines are unchanged.

## Found

- Refusals now reaching a client (each made to happen in a real run): not your turn, hand open, already seated, no cup, roll or keep before the show, show before the beat, already watching, already turned, not seated, short of the stake: FailedPrecondition with the session's sentence. Bad face, no such die, bad pick, "must roll first" (the bad-table-move error): InvalidArgument with the sentence. No such table: NotFound.
- `ErrCannotPayAtTable` is mapped but I could not make it happen through the API: the session returns it only when the door says yes to a payment and then refuses it, which its own tests reach through the door directly. The mapping row is tested; a real-run test is not.
- Not reproduced in a real run, mapped by the existing rows only: barred, table full, cheat not allowed, out of reach, unknown content.
- Old run: the session refuses the tables LIST as a whole. The API answers FailedPrecondition with "This table was saved before the table changed; start a new run to play at it." (not an empty list), and the same for every table move. Reading what the player can do, walking and exiting all still work, so the rest of the run plays. Talking was not exercised (the guards of the test site have no conversation). On web `dev` a failed list is caught in `useTables.ts` and `useTableHands.ts`, which set an error and keep the previous tables (none in a fresh page); `SessionEncounterView.tsx` does not read that error, so the sentence is not shown and the table simply is not there. Showing it is the web slice's job (S13, [rpg-project#1621](https://github.com/KirkDiggler/rpg-project/issues/1621)).
- Gap, coin currency: the session names coin (`CurrencyCoin`) as a shortfall's currency; the protos' `Currency` enum has no value for it. It arrives as UNSPECIFIED with Needed, Left and the session's text ("coin: 2 sp needed, 1 sp left") intact, never CHARGES. Nothing is priced in coin through that path today. A small additive protos change would fix it — [rpg-project#1632](https://github.com/KirkDiggler/rpg-project/issues/1632).
- Mutants on a scratch copy, each failed a test: offers written by the converter (`TestGameTableToProto_TakesNoOffersEvenWhenTheViewHoldsThem`); offers on the step path (`TestAcceptance_NoStepActOrRecordCarriesOffers`, `TestAcceptance_AsOfRidesOnlyThePerViewerAnswers`); nil written for "no move" (`TestTableMoveAnswerSaysNoMoveAsPresentAndEmpty`, `TestListTablesCarriesTheReadersOffersAtEachTable`); another table's offers on a list (`TestListTablesCarriesTheReadersOffersAtEachTable`); watch mapped to the turn arm (`TestWithOffers_EverySendsWordIsItsOwnArm`). Also: dropping the old-table case in `sdkerr` fails the old-run test with "never Internal".
- `golangci-lint run ./...` has one finding I did not write: `internal/integration/session/two_seat_reads_test.go:33` (govet shadow of `err`), from the last pull request. Left alone.

## Mistaken

- The old-run test's first draft walked with a guessed cell; it failed as "bad position". It now tries the neighbours of her own cell — [cb166694](https://github.com/KirkDiggler/rpg-api/commit/cb166694).

Issues: https://github.com/KirkDiggler/rpg-project/issues/1632 and https://github.com/KirkDiggler/rpg-project/issues/1605

— mini-game agent (sonnet), on behalf of KirkDiggler
