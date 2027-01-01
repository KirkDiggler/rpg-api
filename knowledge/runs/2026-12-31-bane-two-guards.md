# Run — 2026-12-31 — Bane interrupted during its cast

## Shipped

- Adopt session v0.305.4 and retain the two-guard API Cast regression: a valid cast no longer rolls back when an opening hit ends concentration before the duration is armed — [brief](https://github.com/KirkDiggler/rpg-project/issues/1924#issuecomment-8265607454).
- The v0.305.2 → v0.305.4 bump also adopts v0.305.3's per-option monk Step of the Wind and rogue Cunning Action Activate rows — [rpg-project#1984](https://github.com/KirkDiggler/rpg-project/issues/1984), [provider PR](https://github.com/KirkDiggler/rpg-toolkit/pull/3191).

## Decided

- Keep the provider's published session tag and no local replacement, as directed — [brief](https://github.com/KirkDiggler/rpg-project/issues/1924#issuecomment-8265607454).

## Found

- On API dev 7567518b with session v0.305.2, both concentration-loss cases returned Internal with stored slot and HP unchanged while seven controls passed; with v0.305.4 all nine pass — [review and mutation evidence](https://github.com/KirkDiggler/rpg-api/pull/1429#pullrequestreview-6580576387).
- The v0.305.4 tag points to the merged Bane fix; the provider's option-row tests cover monk and rogue separately from browser QA — [Bane provider](https://github.com/KirkDiggler/rpg-toolkit/pull/3290), [option provider](https://github.com/KirkDiggler/rpg-toolkit/pull/3191).
- Browser QA for the Bane and option-row journeys remains a manual check, not established by these automated tests — [PR](https://github.com/KirkDiggler/rpg-api/pull/1429).

## Mistaken

- The first local `make ci-check` attempt reached its 600-second outer timeout; its terminal log is local and not a durable linked record, and the bounded retry passed — [PR verification](https://github.com/KirkDiggler/rpg-api/pull/1429).
