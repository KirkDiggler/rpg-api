# Run — 2026-12-31 — personal Story movement baseline

Slice [rpg-api#1430](https://github.com/KirkDiggler/rpg-api/issues/1430) of [rpg-project#1924](https://github.com/KirkDiggler/rpg-project/issues/1924). Original base: [dev c037f587](https://github.com/KirkDiggler/rpg-api/commit/c037f587); reverified after merging [dev 56eb0d1b](https://github.com/KirkDiggler/rpg-api/commit/56eb0d1b) at [35dc2d6a](https://github.com/KirkDiggler/rpg-api/commit/35dc2d6a), with released session v0.305.4.

## Shipped

- Recipient movement test and reference for the pinned alpha2 build, reverified against released session v0.305.4 — [review](https://github.com/KirkDiggler/rpg-api/pull/1431#pullrequestreview-6580790103).

## Decided

- Keep the known failing distant-seat privacy control outside the passing contract, without changing dependencies — [gap](https://github.com/KirkDiggler/rpg-api/issues/1430#issuecomment-8271248124).

## Found

- The out-of-sight recipient receives an unmarked Walk under own and shared view in the pinned build; the provider-adoption distinction was independently investigated — [investigation](https://github.com/KirkDiggler/rpg-project/issues/2076#issuecomment-8271270883).

## Mistaken

- The first CI-check found import grouping in the new test; `goimports -local` corrected it and the targeted import check passes — [slice](https://github.com/KirkDiggler/rpg-api/issues/1430).
