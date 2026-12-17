# Run — 2026-12-17 — Adopt narrow interaction and commit reads

Slice [#1858](https://github.com/KirkDiggler/rpg-project/issues/1858) of [#879](https://github.com/KirkDiggler/rpg-project/issues/879). API dev [1d7203d6](https://github.com/KirkDiggler/rpg-api/commit/1d7203d6).

## Shipped

- Adopt [resolution v0.115.1](https://github.com/KirkDiggler/rpg-toolkit/pull/3095), [encounter v0.346.0](https://github.com/KirkDiggler/rpg-toolkit/pull/3096) and [session v0.299.1](https://github.com/KirkDiggler/rpg-toolkit/pull/3097).

## Decided

- Pin all three modules because the API requires them directly; leave residency out because version reuse across mixed writers remains unresolved — [#927](https://github.com/KirkDiggler/rpg-project/issues/927#issuecomment-7820993810).

## Found

- With residency disabled the combined candidates reduced the median eight-cell Move from 347 to 280 ms with matching responses and ordered act verbs — [paired QA](https://github.com/KirkDiggler/rpg-project/issues/1858#issuecomment-7821756553).

## Mistaken

- None observed — [assumptions](https://github.com/KirkDiggler/rpg-project/issues/1858#issuecomment-7821426847).
