# Run — 2026-12-27 — World statuses staged in a world

## Shipped

- Re-pinned the five toolkit modules at their release tags (`mechanics/effects` v0.10.0, `rulebooks/dnd5e` v0.326.0, `encounter` v0.349.0, `resolution` v0.116.0, `session` v0.302.0); protos `gen/go` stays a pseudo-version because v0.1.323 has no `gen/go` tag — [#1417](https://github.com/KirkDiggler/rpg-api/pull/1417).
- A world's statuses are staged data in that world: five AuthoringService RPCs (list, put, delete, export, import), a Redis hash per world, and the sites checked against the world's list — [#1417](https://github.com/KirkDiggler/rpg-api/pull/1417), [rpg-project#1932](https://github.com/KirkDiggler/rpg-project/issues/1932).
- The castle's statuses ship as an export (`world-exports/`) that the server never reads; `sandboxseed -fixture world-statuses` imports it through the RPC — [#1417](https://github.com/KirkDiggler/rpg-api/pull/1417).

## Decided

- The API's only grammar of its own is the request id, `[a-z0-9-]+`, narrower than the toolkit's (`core.Ref`: letters, digits, `_`, `-`). It applies to every id a verb names, imported ids included, so nothing is staged that put, delete and export cannot name. An author who writes snake_case is told the hyphenated id to write instead — [review finding 2](https://github.com/KirkDiggler/rpg-api/pull/1417#discussion_r5068373746).
- "As written" means an entry's text is the comment block above its id and the lines under it, dedented, kept only when that text, written under its id, reads back as the same words. Otherwise the words are stored rewritten as YAML. Put refuses text that would not read back that way, so every export imports — [review finding 1](https://github.com/KirkDiggler/rpg-api/pull/1417#discussion_r5068373745), [finding 5](https://github.com/KirkDiggler/rpg-api/pull/1417#discussion_r5068373756).
- Delete is soft: the entry moves to `world:statuses:retired:<world>`. It is refused while a site names the status, and fails closed while any site in the world cannot be read — [review finding 3](https://github.com/KirkDiggler/rpg-api/pull/1417#discussion_r5068373750), [rpg-project#1932](https://github.com/KirkDiggler/rpg-project/issues/1932).
- Import answers from the store's WATCH transaction (`Added`, `Unchanged`), not from its own pre-read — [review finding 7](https://github.com/KirkDiggler/rpg-api/pull/1417#discussion_r5068373765).
- The whole AuthoringService, list and export included, is registered only under `RPG_AUTHORING_ENABLED=1`. The proto comment that says otherwise gets corrected later — [#1417](https://github.com/KirkDiggler/rpg-api/pull/1417).

## Found

- A shipped site's `namedBy` must read the boot compile (`Dungeon.Spec.Statuses`). Recompiling it on every call cost about 390 ms per list and pushed the suites past the CI budget. A world site still compiles at about 190 ms per castle-sized site per call — [#1417](https://github.com/KirkDiggler/rpg-api/pull/1417).
- A 10-character roster costs about 4.5 ms per request on miniredis: per character, `GameOf` (seat, session, world list) 2.1 ms, `resolution.ProjectCharacter` 1.1 ms, and the second strict load for held-status rows 0.6 ms. Against real Redis that is three round trips per character. Halving it needs a toolkit seam (a projection that hands back the held rows, or a session door that reads one world for many seats), so it is filed, not done here — [review finding 11](https://github.com/KirkDiggler/rpg-api/pull/1417#discussion_r5068373782).

## Mistaken

- Stored text was called "verbatim" while three ordinary shapes made the whole world's export un-importable: a flow mapping across lines, an anchor or tag on the id's line, and a merge of another entry's anchor. The comments above each id were dropped, the castle's 25 lines down to 0, while the PR said they were kept — [review finding 1](https://github.com/KirkDiggler/rpg-api/pull/1417#discussion_r5068373745), [finding 5](https://github.com/KirkDiggler/rpg-api/pull/1417#discussion_r5068373756).
- Import staged ids the other verbs refuse (`sung_to`, `Bull_Strength`). Such an entry could never be removed through the RPCs — [review finding 2](https://github.com/KirkDiggler/rpg-api/pull/1417#discussion_r5068373746).
- `docs/status.md` still said "pre-release pseudo-versions" after the tags were pinned — [review finding 9](https://github.com/KirkDiggler/rpg-api/pull/1417#discussion_r5068373773).
