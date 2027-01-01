# Run — 2026-12-31 — personal Story movement baseline

Slice [rpg-api#1430](https://github.com/KirkDiggler/rpg-api/issues/1430) of [rpg-project#1924](https://github.com/KirkDiggler/rpg-project/issues/1924). Base: [dev c037f587](https://github.com/KirkDiggler/rpg-api/commit/c037f587).

## Shipped

- Recipient movement test and reference for the pinned alpha2 build — [slice](https://github.com/KirkDiggler/rpg-api/issues/1430).

## Decided

- Keep the known failing distant-seat privacy control outside the passing contract, without changing dependencies — [gap](https://github.com/KirkDiggler/rpg-api/issues/1430#issuecomment-8271248124).

## Found

- The out-of-sight recipient receives an unmarked Walk under own and shared view in the pinned build; the provider-adoption distinction was independently investigated — [investigation](https://github.com/KirkDiggler/rpg-project/issues/2076#issuecomment-8271270883).

## Mistaken

- The first CI-check found import grouping in the new test; `goimports -local` corrected it and the targeted import check passes — [slice](https://github.com/KirkDiggler/rpg-api/issues/1430).
