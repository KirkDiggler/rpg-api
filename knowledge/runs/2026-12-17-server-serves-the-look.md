# Run — 2026-12-17 — Loot is the one call: the server serves the look

Slice [rpg-project#1854](https://github.com/KirkDiggler/rpg-project/issues/1854) of story [rpg-project#1824](https://github.com/KirkDiggler/rpg-project/issues/1824). Base: `rpg-api` `dev` at [`873804c5`](https://github.com/KirkDiggler/rpg-api/commit/873804c56818e9f5c2b01cd1e044401582da9e7b).

## Shipped

- Added the play-classified `GetLoot` RPC over the toolkit read, bound to the caller's member and returning item and held rows without saves or stream delivery — [slice branch](https://github.com/KirkDiggler/rpg-api/compare/dev...feat/server-serves-the-look).
- Forwarded `LootRequest.leave` unchanged, keeping the existing save and delivery response; documented both calls and exercised them against a launched run over gRPC — [slice branch](https://github.com/KirkDiggler/rpg-api/compare/dev...feat/server-serves-the-look).

## Decided

- Use the same caller binding and refusal mapping for both calls, and leave count and ownership to the session read rather than deriving them in the handler — [slice contract](https://github.com/KirkDiggler/rpg-project/issues/1854).

## Found

- Tidy only replaces the six checksum entries for the three named module pins. No other module, atlas, content, or stored hash pin changes — [slice branch](https://github.com/KirkDiggler/rpg-api/compare/dev...feat/server-serves-the-look).
- The binding, leave, and owned mutants respectively fail `TestForeignMemberRefusedBeforeTheSDK`, `TestLootForwardsLeaveVerbatim`, and `TestRoutesVerbatimAndMapsEveryField`; the existing loot controls pass without a leave list — [slice branch](https://github.com/KirkDiggler/rpg-api/compare/dev...feat/server-serves-the-look).

## Mistaken

- None observed — [slice branch](https://github.com/KirkDiggler/rpg-api/compare/dev...feat/server-serves-the-look).
