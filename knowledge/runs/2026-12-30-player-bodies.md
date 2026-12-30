# Run — 2026-12-30 — Player Bodies S5 API

Slice [rpg-project#1980](https://github.com/KirkDiggler/rpg-project/issues/1980) of [rpg-project#1971](https://github.com/KirkDiggler/rpg-project/issues/1971). Base: `dev` at [1084a4a7](https://github.com/KirkDiggler/rpg-api/commit/1084a4a7).

## Shipped

- Copy body choice through both character appearance converters and the session roster handler — [creation and roster checks](https://github.com/KirkDiggler/rpg-project/issues/1971#issuecomment-8234220330).

## Decided

- Pass the opaque reference unchanged rather than resolving provider assets, defaults or compatibility in the API — [contract](https://github.com/KirkDiggler/rpg-project/issues/1980).

## Found

- Both players received identical roster bytes and a fresh fighter tab recovered the same choice while downed — [castle walk](https://github.com/KirkDiggler/rpg-project/issues/1971#issuecomment-8234434670).

## Mistaken

- Three admission tests treated saved two-use maxima as authoritative. Keep the stale inputs but expect three Inspiration uses for Charisma 16 and three Rage charges at barbarian level four after rest — [class pool sizing](https://github.com/KirkDiggler/rpg-toolkit/pull/3154).
