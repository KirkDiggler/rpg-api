# Serve the table's moments; follow the engine in the table tests

## Shipped
- [The session's senders are passed through one helper](https://github.com/KirkDiggler/rpg-api/pull/1366): load, read-back and machine words go through `internal/sessionworld/senders.go`, and the studio is served the table's moments with sender `table`.

## Decided
- The vocabulary senders are used only for serving words. A load, a read-back or a row check takes the session's real senders, because the vocabulary senders refuse to judge rows.
- Test fixtures that never write a `from: table` list stay on bare `Load` and `Of`: they prove world-only sites and gain nothing from senders.
- The expected table step order follows the engine: a roll is told as rolled to the roller and as cupped to the other seats, then shown to everyone, then kept. A guard plays first, so the player sees cupped and shown for the guards before her own rolled step.

## Found
- The served vocabulary carries the moments but not the numbers a row may read; the studio slices cannot list those yet.

## Mistaken
- The first rewrite of the record test counted any seat other than the player as a guard and accepted one guard entry as enough; [review](https://github.com/KirkDiggler/rpg-api/pull/1366#pullrequestreview-6228835531) asked for the guards by name and exact counts.
