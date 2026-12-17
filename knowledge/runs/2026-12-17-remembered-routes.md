# Run — 2026-12-17 — Adopt remembered-route demand

Slice [#1832](https://github.com/KirkDiggler/rpg-project/issues/1832) of [#879](https://github.com/KirkDiggler/rpg-project/issues/879). Base: API dev [597e8d9c](https://github.com/KirkDiggler/rpg-api/commit/597e8d9c).

## Shipped

- Pin [encounter v0.345.0](https://github.com/KirkDiggler/rpg-toolkit/pull/3086) and [session v0.299.0](https://github.com/KirkDiggler/rpg-toolkit/pull/3087).

## Decided

- Adopt both modules together because the session wrapper must identify its canonical delegate before encounter can narrow remembered paths — [session review](https://github.com/KirkDiggler/rpg-toolkit/pull/3087#pullrequestreview-6397284878).

## Found

- On this API base the paired candidates reduced median Wait from 295 to 166 ms without residency; 360 Wait replies and 185 reads matched — [full keep evidence](https://github.com/KirkDiggler/rpg-project/issues/1832#issuecomment-7815539895).

## Mistaken

- The original benchmark YAML no longer compiled after the weapon key migration. Both builds used the same copy with 20 template keys renamed and weapon lists intact — [migration](https://github.com/KirkDiggler/rpg-api/pull/1408).
