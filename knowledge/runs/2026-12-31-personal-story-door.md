# Run — 2026-12-31 — personal Story keyed door

Slice [rpg-api#1427](https://github.com/KirkDiggler/rpg-api/issues/1427) of [rpg-project#1924](https://github.com/KirkDiggler/rpg-project/issues/1924), based on [dev 7567518b](https://github.com/KirkDiggler/rpg-api/commit/7567518bdc95b210d055ada12483b809e35ae1f9).

## Shipped

- Recipient cursor and live/catch-up acceptance coverage with a reader-facing alpha2 reference — [slice](https://github.com/KirkDiggler/rpg-api/issues/1427).

## Decided

- Characterize alpha2 without prescribing alpha3 witness disclosure, as the slice directs — [slice](https://github.com/KirkDiggler/rpg-api/issues/1427).
- Use a temporary missing-door mutation rather than synthesize happy-path events, so the guard is challenged while the journey itself uses only real actions — [slice](https://github.com/KirkDiggler/rpg-api/issues/1427).

## Found

- In this fixture both recipients receive the key prop ID and their own and shared cell perception after the opening; this does not establish a general disclosure policy — [slice](https://github.com/KirkDiggler/rpg-api/issues/1427).
- Each observed suffix has the door and four perceptions at time 0 followed by an unlock-act tick at time 1; page and resume do not restart and no suffix acts are refused — [review](https://github.com/KirkDiggler/rpg-api/pull/1428#pullrequestreview-6579857086).

## Mistaken

- The first CI-style check found import formatting in the new test; goimports corrected the file — [slice](https://github.com/KirkDiggler/rpg-api/issues/1427).
