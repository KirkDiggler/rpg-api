# Run — 2026-12-16–17 — The server judges a lock's tool and loots placed items

Slice [rpg-project#1828](https://github.com/KirkDiggler/rpg-project/issues/1828) of [rpg-project#1531](https://github.com/KirkDiggler/rpg-project/issues/1531) and [rpg-project#1824](https://github.com/KirkDiggler/rpg-project/issues/1824). Base: `rpg-api` `dev` at [`bb70cdac`](https://github.com/KirkDiggler/rpg-api/commit/bb70cdac).

## Shipped

- Session `v0.295.0` and encounter `v0.342.0` are pinned; their graph also selects dnd5e `v0.317.0` and resolution `v0.115.0` — [rpg-api#1405](https://github.com/KirkDiggler/rpg-api/pull/1405).
- `sessionworld.Load` and `sessionworld.ReadBack` pass the session's condition, tool and item tables; the castle's kitchen and cells locks use `dnd5e:tools:thieves-tools` — [rpg-api#1405](https://github.com/KirkDiggler/rpg-api/pull/1405).
- Loot by placed ID reaches the stored sheet and clears the witnessed floor placement; `sdkerr` gives `encounter.ErrNotAnItem` the same `FailedPrecondition` as Hold's `ErrNotHoldable` — [rpg-api#1405](https://github.com/KirkDiggler/rpg-api/pull/1405).

## Decided

- Rulebook tools and placed items use existing full refs, not bare catalogue IDs; a ref absent from the catalogue is refused by name — [Amendment 1](https://github.com/KirkDiggler/rpg-project/issues/1828#issuecomment-7778276258).
- Loot keeps the existing wire shape, save mode and save order — [slice](https://github.com/KirkDiggler/rpg-project/issues/1828), [fenced save decision](https://github.com/KirkDiggler/rpg-project/issues/1836).

## Found

- Before the tables were wired, the server's load and read-back both rejected the loot site's valid longsword and quiver refs; before the new error mapping, looting a visible bench surfaced `Internal` — [rpg-api#1405](https://github.com/KirkDiggler/rpg-api/pull/1405).
- Repeat Loot reaches the API as `sdk.ErrAlreadyHeld` (`FailedPrecondition`); an unknown id reaches it as `sdk.ErrNoMember` (`NotFound`) after session translates encounter's `ErrNotMember`/`ErrNoProp` chain — [rpg-toolkit#3069](https://github.com/KirkDiggler/rpg-toolkit/pull/3069), [rpg-api#1405](https://github.com/KirkDiggler/rpg-api/pull/1405).
- The pinned proto still describes `LootRequest.target` as “The downed member whose body is looted. A member id.”; the same field also carries a placed item's id — [rpg-api#1405](https://github.com/KirkDiggler/rpg-api/pull/1405).

## Mistaken

- The first acceptance compile found a duplicate test constant name; after renaming it, the new tests reproduced the item-table and refusal failures on the unchanged production code — [rpg-api#1405](https://github.com/KirkDiggler/rpg-api/pull/1405).
