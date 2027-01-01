# Run — 2026-12-31 — Bane interrupted during its cast

## Shipped

- Adopt session v0.305.4 and retain the two-guard regression across the API Cast boundary — [brief](https://github.com/KirkDiggler/rpg-project/issues/1924#issuecomment-8265607454).

## Decided

- Keep the provider's published session tag and no local replacement, as directed — [brief](https://github.com/KirkDiggler/rpg-project/issues/1924#issuecomment-8265607454).

## Found

- On API dev 7567518b with session v0.305.2, both concentration-loss cases returned Internal while seven controls passed; with v0.305.4 all nine pass — [baseline and provider](https://github.com/KirkDiggler/rpg-project/issues/1924#issuecomment-8270183457).
- The published session v0.305.4 tag points to the merged provider fix — [toolkit PR](https://github.com/KirkDiggler/rpg-toolkit/pull/3290).

## Mistaken

- The first `make ci-check` attempt hit the 600-second outer timeout during the full CI-mode test phase; its earlier checks passed — [brief](https://github.com/KirkDiggler/rpg-project/issues/1924#issuecomment-8265607454).
