# Run — 2026-12-29 — Both seats see the opening attack

[API #1416](https://github.com/KirkDiggler/rpg-api/pull/1416) · [contract](https://github.com/KirkDiggler/rpg-project/issues/1933#issuecomment-8046647378).

## Shipped

- Check the projected attack before a decision and after Spend and Hold, on both seats, in the [Bardic Inspiration acceptance tests](../../internal/integration/session/bard_inspiration_acceptance_test.go).

## Decided

- Compare the recorded terms directly, not the totals. Require the opening to omit both target and verdict. Only Spend appends the bard's supplied contribution — [consumer request](https://github.com/KirkDiggler/rpg-toolkit/issues/3118).

## Found

- Both acceptance cases passed on the [updated session provider](https://github.com/KirkDiggler/rpg-toolkit/commit/67b798893) with the current status data. They exercise handlers, not a browser connection.

## Mistaken

- The earlier pin predated held statuses. The original implementation missed the new offer path — [provider finding](https://github.com/KirkDiggler/rpg-toolkit/pull/3141#issuecomment-8197357718).
