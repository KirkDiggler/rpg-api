# Run — 2026-12-04 — keep cast S2 keepjoin

Slice [rpg-project#1535](https://github.com/KirkDiggler/rpg-project/issues/1535) of story [rpg-project#1531](https://github.com/KirkDiggler/rpg-project/issues/1531). Base: `rpg-api` `dev` at [`51bef430`](https://github.com/KirkDiggler/rpg-api/commit/51bef430).

## Shipped

- `cmd/keepjoin` with `Join`, its flags and its tests, plus a how-to section — [rpg-api#1344](https://github.com/KirkDiggler/rpg-api/pull/1344).

## Decided

- A merged section (`items`, `propDeclarations`) of the wrong shape is an error, not a silent drop, because a dropped section hides a broken input; the reviewer accepted it — [fix list](https://github.com/KirkDiggler/rpg-project/issues/1535#issuecomment-7398941643).
- A null `items` or `propDeclarations` in either file is read as empty, not as wrong-shaped — [fix list](https://github.com/KirkDiggler/rpg-project/issues/1535#issuecomment-7398941643).
- An item with no `id` is never matched and never dropped: all of the props file's are kept, and the people file's follow in order — [fix list](https://github.com/KirkDiggler/rpg-project/issues/1535#issuecomment-7398941643).
- `-out` is compared to the inputs by resolved path (symlinks followed for paths that exist) — [fix list](https://github.com/KirkDiggler/rpg-project/issues/1535#issuecomment-7398941643).

## Found

- The shipped keep joined with itself compiles and decodes equal to the input, with no warning — [rpg-api#1344](https://github.com/KirkDiggler/rpg-api/pull/1344).

## Mistaken

- The first build left out this record because the issue listed its files as "only these"; the issue was wrong to omit it — [fix list](https://github.com/KirkDiggler/rpg-project/issues/1535#issuecomment-7398941643).
- The two small fixtures carried the same `arrangementDeclarations`, so that part of the join table was unpinned; the fixtures now differ in every named part — [fix list](https://github.com/KirkDiggler/rpg-project/issues/1535#issuecomment-7398941643).
- Items without an `id` were all treated as one id and a people-file item could be dropped; a test now pins it — [fix list](https://github.com/KirkDiggler/rpg-project/issues/1535#issuecomment-7398941643).
