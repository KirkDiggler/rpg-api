# Run — 2027-01-01 — personal action Story evidence

Slice [rpg-api#1435](https://github.com/KirkDiggler/rpg-api/issues/1435) of [rpg-project#1924](https://github.com/KirkDiggler/rpg-project/issues/1924). Base: `dev` at [`8d315500`](https://github.com/KirkDiggler/rpg-api/commit/8d315500c1f71cc691fd2cbdda80123472c61ad2), fast-forwarded over documentation-only [`9308b5c3`](https://github.com/KirkDiggler/rpg-api/commit/9308b5c378a2e246d30b4d20aa772cbe7de0e806).

## Shipped

- In-process personal Story acceptance coverage for seated Equip, voluntary Wait, and rolled Sneak — [rpg-api#1435](https://github.com/KirkDiggler/rpg-api/issues/1435).

## Decided

- Require the owner's rolled Sneak but do not require peer disclosure; check provenance and values if present, because disclosure is not settled — [rpg-api#1435](https://github.com/KirkDiggler/rpg-api/issues/1435).

## Found

- The checked crossing delivers the contest to Bob via Alice as well as to Alice; that observation does not approve the disclosure — [recipient observation](https://github.com/KirkDiggler/rpg-api/issues/1435#issuecomment-8272440087).
- Removing each Equip, Stay, or Sneak from the suffix independently makes its named test fail — [rpg-api#1435](https://github.com/KirkDiggler/rpg-api/issues/1435).

- The default CI-style run hit the 10-minute session-package timeout; the authorized retry with `GOFLAGS=-timeout=25m` and a 30-minute outer bound passed, with that package completing in 596.231s — [rpg-api#1435](https://github.com/KirkDiggler/rpg-api/issues/1435).

## Mistaken

- The first Sneak assertion treated the roll's dice list as a scalar; the focused run failed and the assertion was corrected to the actual typed face list — [rpg-api#1435](https://github.com/KirkDiggler/rpg-api/issues/1435).
