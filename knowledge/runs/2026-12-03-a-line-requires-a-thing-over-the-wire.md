# Run — 2026-12-03 — a line that requires a carried thing reaches the player, the server pin (api)

Slice [rpg-project#1477](https://github.com/KirkDiggler/rpg-project/issues/1477) of story [rpg-project#1448](https://github.com/KirkDiggler/rpg-project/issues/1448). Base: `rpg-api` `dev` at `f8af9c63`.

## Shipped

- Pins: encounter v0.294.0 to v0.296.0, session v0.244.0 to v0.245.0; `go mod tidy` moved nothing else — [rpg-project#1477](https://github.com/KirkDiggler/rpg-project/issues/1477).
- Five acceptance tests on the session module's own small requiring site, read from the pinned module as test data: a line requiring a key is offered only to the member who holds it, a forged request is a readable refusal that writes nothing, a line requiring a sum is offered once the wallet holds it, a `not: has` line is offered until the member holds the thing, and a bad coin unit in a requirement is told at validation and refused by the lobby readably — [rpg-project#1477](https://github.com/KirkDiggler/rpg-project/issues/1477).

## Decided

- The forged line is asserted as `FailedPrecondition`, the status `ErrNoOption` already maps to in `sdkerr`, with the engine's sentence — [facts comment](https://github.com/KirkDiggler/rpg-project/issues/1477#issuecomment-7363765350).
- A bad requirement's sum is asserted by message (line and amount), not by path: a coin refusal is reported on no path, as a give's is — [facts comment](https://github.com/KirkDiggler/rpg-project/issues/1477#issuecomment-7363765350).
- Test 3 uses `pay-499` (one copper short) then `ask-pay` (gives 5 gp) — [facts comment](https://github.com/KirkDiggler/rpg-project/issues/1477#issuecomment-7363765350).

## Found

- At the old pins the site file is not in the session module, so the tests stop at reading it — [facts comment](https://github.com/KirkDiggler/rpg-project/issues/1477#issuecomment-7363765350).
- A player whose stored sheet cannot be read when a line is weighed is told which sheet failed, and that comes out as `codes.Internal` with the sentence; reported, not fixed — [facts comment](https://github.com/KirkDiggler/rpg-project/issues/1477#issuecomment-7363765350).

## Mistaken

- none observed — [rpg-project#1477](https://github.com/KirkDiggler/rpg-project/issues/1477).
