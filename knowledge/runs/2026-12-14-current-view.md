# Run — 2026-12-14 — Alive, not lagging: current observer view

Slice [#1800](https://github.com/KirkDiggler/rpg-project/issues/1800) of [#879](https://github.com/KirkDiggler/rpg-project/issues/879). Base: [API dev](https://github.com/KirkDiggler/rpg-api/commit/250d60ad).

## Shipped

- The API takes the toolkit's current read for `GetView`; two authenticated seats exercise the handler through storage — [provider](https://github.com/KirkDiggler/rpg-toolkit/commit/7d401b60).

## Decided

- Keep visibility in `projectView` and check storage commands at the authenticated API boundary · options: reimplement the view in the API or check only the returned payload · because: the toolkit owns observer rules and the same payload can conceal an unwanted history fetch — [scope](https://github.com/KirkDiggler/rpg-project/issues/1800).

## Found

- At 150 waits the paired full keep uses 489 KB instead of 8378 KB of Redis output per observer view, with the same 11706-byte response after a restart — [measurements](https://github.com/KirkDiggler/rpg-project/issues/1800#issuecomment-7723597034).

## Mistaken

- None observed — [proof](https://github.com/KirkDiggler/rpg-project/issues/1800#issuecomment-7723597034).
