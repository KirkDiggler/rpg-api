# Run — 2026-12-15 — Alive, not lagging: current turns and offers

Slice [#1804](https://github.com/KirkDiggler/rpg-project/issues/1804) of [#879](https://github.com/KirkDiggler/rpg-project/issues/879). Base: [API dev](https://github.com/KirkDiggler/rpg-api/commit/5b213c15).

## Shipped

- Both seats now read turns and available declarations without historical segments through the real handler and repository — [provider](https://github.com/KirkDiggler/rpg-toolkit/pull/3054).

## Decided

- Assert commands separately for each verb · options: count only the whole refresh or check each read · because: one silent fallback can otherwise hide behind an unrelated improvement — [slice](https://github.com/KirkDiggler/rpg-project/issues/1804).

## Found

- Five paired ten-read sequences at 150 waits show 5 → 1 history fetches; the remaining one is `ListTables` — [measurements](https://github.com/KirkDiggler/rpg-project/issues/1804#issuecomment-7744289363).

## Mistaken

- None observed — [checks](https://github.com/KirkDiggler/rpg-project/issues/1804#issuecomment-7744289363).
