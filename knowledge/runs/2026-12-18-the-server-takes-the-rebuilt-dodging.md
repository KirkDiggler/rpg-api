# Run — 2026-12-18 — The server takes Dodging rebuilt from parts

Base: `dev` at `3bec87c7`. [Slice #1881](https://github.com/KirkDiggler/rpg-project/issues/1881) of [#1859](https://github.com/KirkDiggler/rpg-project/issues/1859).

## Shipped

- [Rules v0.325.0](https://github.com/KirkDiggler/rpg-toolkit/pull/3113), [resolution v0.115.2](https://github.com/KirkDiggler/rpg-toolkit/pull/3112) and [session v0.301.0](https://github.com/KirkDiggler/rpg-toolkit/pull/3114) replace v0.321.0, v0.115.1 and v0.300.1; `mod tidy` moved nothing else, and no test or production file changed — [#1881](https://github.com/KirkDiggler/rpg-project/issues/1881).

## Found

- A Dodge taken outside a fight now ends at the next round of the world after the Dodge itself (one Wait, or a pace walked), where it lasted until a rest; in a fight nothing changes — [#1881](https://github.com/KirkDiggler/rpg-project/issues/1881).
- The status rail's Dodging row now names its holder as its source member ("Source: <the holder's name>"); the v1alpha1 character's Dodging condition carries `dnd5e:combat_abilities:dodge` as its source and the linked record as its condition data, which the web badge reads as linked data with no subtitle — [#1881](https://github.com/KirkDiggler/rpg-project/issues/1881).
- No server test pinned a value that changed: the only stored old-shape Dodging blob (`converters_test.go`) sits behind a blob with no ref that is refused first — [#1881](https://github.com/KirkDiggler/rpg-project/issues/1881).

## Mistaken

- None observed — [#1881](https://github.com/KirkDiggler/rpg-project/issues/1881).
