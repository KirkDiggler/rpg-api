# Reference Keep

`reference-keep` is a large layout and placement reference with a small gatehouse dialogue proof of concept. It is a starting point for authors, not a completed adventure.

## Use your own copy

With an API deployment containing this file, open the ordinary dungeon/studio reference list and select **Reference Keep — Layout and Gatehouse POC**. Save under a new key to create your own editable copy. Shipped references are read-only; editing your copy does not change the reference or another author's copy.

The shipped file is `content/reference-keep.yaml`. Its native v5 document includes the existing connected floor, structural walls, doors, named areas, and placement markers. No separate local file or private content mount is required to compile it.

## What is present

- A 28,934-hex footprint across 28 named areas, including exterior grounds and connected interiors.
- 216 markers labeled `OBSTACLE`, `MOVE`, `NPC`, `AREA` and similar planning labels. They preserve the intended circulation and placement plan.
- 55 creatures, each on a side and standing in their room; nobody new speaks yet. The gate: four neutral guards (the first offers entertainment, Performance DC 11, and invited guests, Deception DC 11) and four off-duty gamblers.
- The captain's and barracks lieutenant's men, the prince and the prison and larder rats, servants and cook, six courtyard nobles, patrol and throne guards, ballroom, banquet and library folk, two priests.
- Four crypt skeletons and the usurper. The vault's four animated armours and the stable's two horses are not placed yet.
- Successful checks give an admission reply and record `gate-admitted`; failed checks give a refusal reply and record `gate-first-warning`.
- Ordinary placeholder guard combat loadouts, not the intended special lieutenant kit.

Markers are annotations, not placed furniture, blocking volumes, spawned NPCs or scripted activities. Most rooms remain a layout to furnish and build upon. Asset references use the normal game asset pipeline; this reference does not bundle model or texture bytes.

## Set up the mess hall table

In your copy, edit `gameTables` → `mess-hall-table` → `seats`. Each entry seats one NPC. The reference seats four. For a game against one opponent, replace just the `seats` list with:

```yaml
    seats:
      - npc: off-duty-gambler-1
        purse: "3 gp"
```

The other gamblers remain in the room but do not play. To add opponents, list their distinct placement IDs and purses. A placed creature can sit at only one table. Players join during play; do not add them to this list. Start a new run from the saved copy to use the new seating.

`games.ladys-favor.showBeatSeconds` is the minimum wait before Show, in whole seconds. The reference uses `2`. Palm turns a die under the cup and asks for Sleight of Hand. To play without Palm, remove `palm` from both `turns.moves` and the game's `moves` definitions. The stake and the NPC purses belong to the table, not to the game.

## Proof-of-concept limits

The current dialogue does **not** enforce admission, limit attempts, arrest or relocate the party, move surviving guards to the ballroom, run shared voting, or supply the full branching conversation. Selecting Cancel exits dialogue; ordinary combat controls remain separate. A successful reply is not an implemented entrance restriction. The missing entrance sequence is tracked in [rpg-project#769](https://github.com/KirkDiggler/rpg-project/issues/769).

This reference deliberately preserves the implemented Performance/Deception choices. The later Performance/Persuasion entrance requirement in #769 is not silently substituted into this POC.

This is a large reference. Compiling a valid document does not certify populated multiplayer performance. The related scale work is tracked in [rpg-project#753](https://github.com/KirkDiggler/rpg-project/issues/753) and [#766](https://github.com/KirkDiggler/rpg-project/issues/766).

Publication scope and verification: [rpg-project#789](https://github.com/KirkDiggler/rpg-project/issues/789). Private story documents, session data and personal worldbuilding are not part of this reference.

## Joining a propped copy with the shipped people

When one copy of a site carries the newest people and configuration and another carries the newest furniture and layout, `keepjoin` writes one site file that has both. It takes the people file as the base, replaces its props, walls, regions, groups and arrangements with the props file's (keeping any prop only the people file has), and prints a warning for a prop binding with no placed prop or a creature that starts outside every region.

```
go run ./cmd/keepjoin -people <file> -props <file> -identity people|props -out <file>
```

`-identity` names the file whose `key`, room id and name, and scene id and name the joined site carries; all four flags are required, and `-out` must be a different path from both inputs. To check a join, compile the result: `keepjoin` does not validate, the compiler does.
