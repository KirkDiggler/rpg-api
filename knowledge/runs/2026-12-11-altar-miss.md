# End the API walk at the grate

## Shipped
- [Session timing](https://github.com/KirkDiggler/rpg-api/issues/1349): remove the altar leg, three additional subscriptions and its repeated story read; keep the passage's own and witness live/catch-up checks and stale-sighting assertions.

## Decided
- [The session](https://github.com/KirkDiggler/rpg-toolkit/pull/3005) tests the failed check's recipients and words. The v1alpha1 handler checks the Done/Applied response and v1alpha2 checks roll and narration conversion. Do not merge the API deletion ahead of its session test.

## Found
- Against [a1ddae17](https://github.com/KirkDiggler/rpg-api/commit/a1ddae17), the focused test ran twice locally under race in 30.69/30.29s before and 23.31/23.38s after. No suite timing claim.

## Mistaken
- The whole walk is not redundant: an empty square in a witness's later sighting is a different claim from receiving a departure event. That portion of the [audit](https://github.com/KirkDiggler/rpg-api/issues/1049) remains open.
