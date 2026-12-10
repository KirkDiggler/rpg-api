# Compare the watch that already happened

## Shipped
- [Table-watch budget](https://github.com/KirkDiggler/rpg-api/issues/1213): the privacy comparison uses the original watched roll and one separate unwatched roll. Neither needs a subsequent show.

## Decided
- Keep the streams, story, table read and move response checks: a leak on one API surface need not appear on another. Remove the duplicate watched hand instead of relaxing the [budget added in #1382](https://github.com/KirkDiggler/rpg-api/pull/1382).

## Found
- [Session timing](https://github.com/KirkDiggler/rpg-api/issues/1349): three local race runs at `9a02a8dc` took 11.74–11.98s each, versus 5.79–5.92s with two hands and six live subscriptions. This measures the test alone.

## Mistaken
- The comparison did not need two *additional* hands. The first watch already captured the same phase and dice as the watched comparison hand; the [original test](https://github.com/KirkDiggler/rpg-api/blob/9a02a8dc/internal/integration/session/table_watch_acceptance_test.go) never asserted on either comparison hand's show.
