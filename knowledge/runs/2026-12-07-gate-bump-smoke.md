# One shipped-castle gate smoke

## Shipped
- [The smoke](https://github.com/KirkDiggler/rpg-api/pull/1352) checks the two stopped responses and the correlated live acts; CI and `make test-smoke` run it, short mode does not.

## Decided
- Remove wall, door and occupied-goal scenarios because the [pinned encounter and API handler tests](https://github.com/KirkDiggler/rpg-api/pull/1352) already prove the rules and mappings. The exact shipped captain's refusal line is no longer locked by this suite.

## Found
- [The timing split](https://github.com/KirkDiggler/rpg-api/issues/1349#issuecomment-7401552600) showed castle launch, not harness construction, dominated setup.

## Mistaken
- Making a smaller gate was cheaper than launching the castle, but [reviewing ownership](https://github.com/KirkDiggler/rpg-api/pull/1352) showed we did not need the extra API fixture at all.
