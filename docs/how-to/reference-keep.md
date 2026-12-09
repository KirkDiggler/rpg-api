# Reference Keep

`reference-keep` is a large layout and placement reference with a small gatehouse dialogue proof of concept. It is a starting point for authors, not a completed adventure.

## Use your own copy

With an API deployment containing this file, open the ordinary dungeon/studio reference list and select **Reference Keep — Layout and Gatehouse POC**. Save under a new key to create your own editable copy. Shipped references are read-only; editing your copy does not change the reference or another author's copy.

The shipped file is `content/reference-keep.yaml`. Its native v5 document includes the existing connected floor, structural walls, doors, named areas, and placement markers. No separate local file or private content mount is required to compile it.

## What is present

- A 28,934-hex footprint across 28 named areas, including exterior grounds and connected interiors.
- Castle walls throughout: 27 exterior perimeter segments at height 8.15 and 49 interior segments at height 3.72. The 29 interior doors use the castle double doorway at its native aperture width (1.5094188451766968), with captured frame spans, and start closed. The south entrance into the forecourt uses the large castle gateway; the other three perimeter doors retain their styles. Wall lines retain the original layout.
- 216 markers labeled `OBSTACLE`, `MOVE`, `NPC`, `AREA` and similar planning labels. They preserve the intended circulation and placement plan.
- 55 creatures, each on a side and standing in their room; nobody new speaks yet. The gate: four neutral guards (the first offers entertainment, Performance DC 11, and invited guests, Deception DC 11) and four off-duty gamblers.
- The captain's and barracks lieutenant's men, the prince and the prison and larder rats, servants and cook, six courtyard nobles, patrol and throne guards, ballroom, banquet and library folk, two priests.
- Four crypt skeletons and the usurper. The vault's four animated armours and the stable's two horses are not placed yet.
- Successful checks give an admission reply and record `gate-admitted`; failed checks give a refusal reply and record `gate-first-warning`.
- Ordinary placeholder guard combat loadouts, not the intended special lieutenant kit.

Markers are annotations, not placed furniture, blocking volumes, spawned NPCs or scripted activities. Most rooms remain a layout to furnish and build upon. Asset references use the normal game asset pipeline; this reference does not bundle model or texture bytes.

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
