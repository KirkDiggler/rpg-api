# Run — 2026-12-30 — Classes to level 3 S9 the server offers a paladin's fighting style

Slice [rpg-project#1968](https://github.com/KirkDiggler/rpg-project/issues/1968) of story [rpg-project#1949](https://github.com/KirkDiggler/rpg-project/issues/1949). Base: `rpg-api` `dev` at [`9a0065e6`](https://github.com/KirkDiggler/rpg-api/commit/9a0065e6).

## Shipped

- `GetNextLevel` projects the session's `fighting_style` kind as `CHOICE_CATEGORY_FIGHTING_STYLE` with `FightingStyleOptions`; `LevelUp` reads a `FightingStyleSelection` back as the style's canonical ref — [rpg-project#1968](https://github.com/KirkDiggler/rpg-project/issues/1968).
- Pins: `rulebooks/dnd5e` `v0.332.1`, `session` `v0.304.0` (rpg-toolkit#3162 merged; the first push pinned its head `1a24a7d29d64`, same session code) — [rpg-api#1423](https://github.com/KirkDiggler/rpg-api/pull/1423).
- Owed from rpg-api#1422's review: the default sandbox seed gained `level-three-fighter` (Gawain), taken to level 2 by the LevelUp RPC and then given 900 experience, and the reviewer's fighter-to-Champion probe became `TestAFighterTakesTheChampionAtLevelThree`, and two stale lines were corrected: `converters.go`'s "subclass is not in the Character proto yet" comment and the cleric how-to's "the Character wire still lacks a finalized subclass field" — [rpg-api#1422](https://github.com/KirkDiggler/rpg-api/pull/1422).

## Decided

- Owed from rpg-api#1422's review: Gawain takes level 2 through the production LevelUp verb rather than having it written on the sheet, because a hand-written level would be a sheet no verb produced; only experience is written directly, the one thing no RPC can do. The fixture sits in the default set under its own identity because the operator's playtest needs a fighter one level-up from 3, and the identity is the walk's `?playerId=` — [rpg-api#1422](https://github.com/KirkDiggler/rpg-api/pull/1422).
- A fighting-style answer is read with creation's `convertProtoFightingStyleToToolkit` and then checked to round-trip through `convertFightingStyleToProto`, so the converter's Defense default can never answer for an unset or unknown value; both are INVALID_ARGUMENT naming the choice — [path step 3](https://github.com/KirkDiggler/rpg-project/issues/1968).
- Two answers to one choice id are refused at this door before the SDK, so the client sees INVALID_ARGUMENT naming the choice rather than the rulebook's own duplicate refusal (v0.332.1); `TestLevelUp_TwoFightingStyleAnswersAreRefusedAtTheDoor` pins it for the fighting style, added on the lead's instruction from the session's review — [rpg-api#1423](https://github.com/KirkDiggler/rpg-api/pull/1423).

## Found

- At `rulebooks/dnd5e` `v0.332.1` a level 1 paladin's level 2 asks `paladin-fighting-style` and grants no listed feature; a monk's level 2 grants Flurry of Blows, Patient Defense and Step of the Wind; a barbarian's grants Reckless Attack (logged by `TestEveryClassCanBeAskedForItsNextLevel`) — [rpg-project#1968](https://github.com/KirkDiggler/rpg-project/issues/1968).
- Before the handler change, the new pins made `TestEveryClassCanBeAskedForItsNextLevel/paladin` fail with FAILED_PRECONDITION "level choice kind "fighting_style" is not one this build can offer" — [rpg-project#1968](https://github.com/KirkDiggler/rpg-project/issues/1968).
- `SandboxSeedSuite`'s doc said "the two seeded characters" and its call-sequence test was named for three identities while it pins seven; both now say what they pin (rpg-api#1422 review, Minor 2) — [rpg-api#1422](https://github.com/KirkDiggler/rpg-api/pull/1422).
- The module proxy had not yet served `rulebooks/dnd5e/session@v0.304.0` minutes after the tag ("module ... rulebooks/dnd5e@v0.304.0 found, but does not contain package .../session"); `GOPROXY=direct go get` resolved it — [rpg-api#1423](https://github.com/KirkDiggler/rpg-api/pull/1423).

## Mistaken

- none observed
