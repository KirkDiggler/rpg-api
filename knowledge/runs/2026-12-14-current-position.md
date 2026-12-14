# Run — 2026-12-14 — Alive, not lagging: current position

Slice [#1798](https://github.com/KirkDiggler/rpg-project/issues/1798) of [#879](https://github.com/KirkDiggler/rpg-project/issues/879). Base: [API dev](https://github.com/KirkDiggler/rpg-api/commit/771a4df6).

## Shipped

- The Redis encounter repository provides the current checkpoint in one transaction without returning record segments — [slice](https://github.com/KirkDiggler/rpg-project/issues/1798).

## Decided

- Use LLEN to reject an absent required log without fetching its contents; full reads remain responsible for identifying damage inside retained history — [contract](https://github.com/KirkDiggler/rpg-project/issues/1798).

## Found

- At 150 waits the same position costs 482 KB instead of 8371 KB of Redis output per read, and an API restart does not bring back the segment fetch — [paired measurements](https://github.com/KirkDiggler/rpg-project/issues/1798#issuecomment-7714716100).

## Mistaken

- The first isolated server tried to seed missing shipped content into a read-only mount. Both servers used the same two-file directory as shipped source and content for the successful comparison — [setup](https://github.com/KirkDiggler/rpg-project/issues/1798#issuecomment-7714716100).
