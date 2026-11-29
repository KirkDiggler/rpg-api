# Run — 2026-11-29 — material-channel release pins

## Shipped

- API consumer integration adopts genuine Encounter v0.274.0 and Session v0.233.0; API merge remains gated by its current-head checks — [PR1299](https://github.com/KirkDiggler/rpg-api/pull/1299).

## Decided

- Preserve current dev's rules, resolution, SDK and newer Unreal fixture coverage because release pinning must not erase another lane's work; resolve the fixture conflict to its existing newUESpikeCastleLobby helper — [PR1299](https://github.com/KirkDiggler/rpg-api/pull/1299).
- Wait for the official module/checksum service to recover because a public-service cache failure does not justify disabling dependency verification; normal go get/tidy then adopts the real tags — [release handoff](https://github.com/KirkDiggler/rpg-api/pull/1299#issuecomment-7263134737).
- Retain the completed independent bounded review because this delta is ordinary base integration and release pins, not a new material-channel seam — [review](https://github.com/KirkDiggler/rpg-api/pull/1299#pullrequestreview-6104584601).
- Watch the acceptance stream around Move rather than Wait because the approved guard reaction is immediate; retain all four-piece identity/order/recipient/catch-up checks and require the exact three walked cells — [test-adoption plan](https://github.com/KirkDiggler/rpg-api/pull/1299#issuecomment-7263642654).

## Found

- The generated Session tag resolves to merged commit ee122d6bc8a415cfd2654d610b8a8543906b9b21; normal Go tooling generated the final checksums after proxy recovery — [Session2623](https://github.com/KirkDiggler/rpg-toolkit/pull/2623).
- The earlier Session gate failure required adopting an already-ruled timing contract and correcting a group fixture, not changing gameplay behavior — [closed Toolkit2664](https://github.com/KirkDiggler/rpg-toolkit/issues/2664).

## Mistaken

- The first full API gate exposed a remaining acceptance precondition that still expected no status before a later round. The revised test observes the same wire contract during the triggering Move, without changing production code; focused immediate-sighting acceptance passes — [record](https://github.com/KirkDiggler/rpg-api/pull/1299#issuecomment-7263642654).
- A newly published Git tag was treated as immediately consumable through public Go services. Their cached backend GitHub connection failure outlived tag publication; checking cache expiry and waiting for normal resolution avoided a needless verification exception — [original failure record](https://github.com/KirkDiggler/rpg-api/pull/1299#issuecomment-7263134737).
