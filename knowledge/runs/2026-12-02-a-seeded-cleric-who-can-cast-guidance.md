# Run — 2026-12-02 — the retirement S-cleric, a seeded cleric who can cast Guidance (api)

Slice [rpg-project#1405](https://github.com/KirkDiggler/rpg-project/issues/1405) of story [rpg-project#989](https://github.com/KirkDiggler/rpg-project/issues/989). Base: `rpg-api` `dev` at `deb96370`.

## Shipped

- The seed creates a fourth sandbox character, `toolkit-sandbox-cleric` "Toolkit Sandbox Cleric", a level-one Human Life Domain cleric who knows Guidance; `Seed` runs it after the bard — [rpg-project#1405](https://github.com/KirkDiggler/rpg-project/issues/1405).
- `sandboxseed.CreateSandboxCleric` is the one description of the cleric's choices, called by the seed and by the acceptance test — [rpg-project#1405](https://github.com/KirkDiggler/rpg-project/issues/1405).
- One acceptance test on the gate of three: the seeded cleric casts Guidance on alice through the Cast handler, alice's failed troupe line asks her about the die, the cleric's step is accepted meanwhile — [rpg-project#1405](https://github.com/KirkDiggler/rpg-project/issues/1405).

## Decided

- The cleric's choices are exactly the issue's table (Human with Dwarvish, Life Domain, Medicine and Religion, Sacred Flame, Guidance and Light, Bane, Command, Healing Word and Sanctuary, mace, chain mail, shortbow, explorer's pack, amulet, Hermit, STR 14 DEX 10 CON 13 INT 8 WIS 15 CHA 12) — [rests-on comment](https://github.com/KirkDiggler/rpg-project/issues/1405#issuecomment-7331125117).
- The creation function returns the finalized character id so the acceptance test can launch with it; the seed ignores it and lists as the other seeds do — [rests-on comment](https://github.com/KirkDiggler/rpg-project/issues/1405#issuecomment-7331125117).
- Six existing seed tests walk on to a fourth fixture and nothing else in them changes; the fake answers the cleric (`new-cleric`) with its own cantrips, so the bard's default stays — [failing list](https://github.com/KirkDiggler/rpg-project/issues/1405#issuecomment-7331166416).

## Found

- Before any change, `make pre-commit` passed (0 lint issues) in 8m08s — [rests-on comment](https://github.com/KirkDiggler/rpg-project/issues/1405#issuecomment-7331125117).
- `gate_asked_member_waits_acceptance_test.go` reads the gate of three site, not the castle; the castle helper the issue names is `gate_recognition_acceptance_test.go`'s — [rests-on comment](https://github.com/KirkDiggler/rpg-project/issues/1405#issuecomment-7331125117).
- With the cast aimed at the cleric instead of alice, alice is not asked about the die: the question comes from the cast — [rpg-project#1405](https://github.com/KirkDiggler/rpg-project/issues/1405).

## Mistaken

- The first draft of the failing-test comment said "four seed tests" where six are walked on; the PR body carries the count — [failing list](https://github.com/KirkDiggler/rpg-project/issues/1405#issuecomment-7331166416).
