# Run — 2026-12-03 — a held thing handed over reaches the player, with who it came from, the server (api)

Slice [rpg-project#1502](https://github.com/KirkDiggler/rpg-project/issues/1502) of story [rpg-project#1448](https://github.com/KirkDiggler/rpg-project/issues/1448). Base: `rpg-api` `dev` at `dfd66a50`.

## Shipped

- Pins: encounter v0.301.0 to v0.302.0, session v0.250.1 to v0.251.0, the protos generated module to `…20261203080020-dc954890006e` (v0.1.301); `go mod tidy` moved nothing else — [rpg-project#1502](https://github.com/KirkDiggler/rpg-project/issues/1502).
- The hold act's converter copies `From` (`holdToProto`, `v1alpha2/convert_act.go`), left absent for a pick-up, with a unit test — [rpg-project#1502](https://github.com/KirkDiggler/rpg-project/issues/1502).
- Five acceptance tests on the session module's hand-over site, read as test data: a guard's gift of the key says who it came from and opens the gate, a pick-up has no `from` beside a hand-over that has one, the giving line leaves the offers once the key is handed over, the purse line is offered only to its holder, and a purchase takes the coins and names the seller — [rpg-project#1502](https://github.com/KirkDiggler/rpg-project/issues/1502).

## Decided

- `from` is read from the story of a member who SAW the hold (bob for the gift, alice for the purse), since a witness receives the same act as the holder — [facts comment](https://github.com/KirkDiggler/rpg-project/issues/1502#issuecomment-7372460162).
- The converter needs no zero-party special case: `partyToProto` already turns the zero party into an absent field — [facts comment](https://github.com/KirkDiggler/rpg-project/issues/1502#issuecomment-7372460162).

## Found

- No existing test fails at the new pins; the table-games plumbing on `dev` covers the new session sentinels and RPCs — [facts comment](https://github.com/KirkDiggler/rpg-project/issues/1502#issuecomment-7372460162).
- Validation tells an author a bad prop give at the value's path, and a prop's own option that gives a prop at that option, each with a sentence — [facts comment](https://github.com/KirkDiggler/rpg-project/issues/1502#issuecomment-7372460162).

## Mistaken

- At the first start the pins pulled in table-games RPCs and refusals `dev` did not yet classify; reported as a gap, closed when that lane's plumbing landed — [gap](https://github.com/KirkDiggler/rpg-project/issues/1502#issuecomment-7371815396).
