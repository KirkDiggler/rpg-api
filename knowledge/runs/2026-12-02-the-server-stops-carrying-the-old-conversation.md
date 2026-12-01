# Run — 2026-12-02 — the retirement R5, the server stops carrying the old conversation (api)

Slice [rpg-project#1397](https://github.com/KirkDiggler/rpg-project/issues/1397) of story [rpg-project#989](https://github.com/KirkDiggler/rpg-project/issues/989). Base: `rpg-api` `dev` at `8c7f1228`.

## Shipped

- Pins: encounter v0.280.0 to v0.283.0, session v0.238.0 to v0.239.0; `go mod tidy` moved only those two lines and their go.sum entries — [rpg-project#1397](https://github.com/KirkDiggler/rpg-project/issues/1397).
- The converters, mappings and tests for the old conversation are gone: custody and line-reserved errors, the Speak and Interact rows' interaction and pending fields, the speak address, the line-reserved shortfall, the kept roll, the arrest act; the wire's deprecated fields are never set — [rpg-project#1397](https://github.com/KirkDiggler/rpg-project/issues/1397).
- The notedwords castle comparison is gone with its two testdata files; the converter's own tests and the command's tests read a six-line old-words file — [rpg-project#1397](https://github.com/KirkDiggler/rpg-project/issues/1397).

## Decided

- `TestReactCarriesRollKept` is cut down, not deleted, to the assertion that a fault the commit absorbed never reaches the client, and renamed `TestReactNeverCarriesTheFaultTheCommitAbsorbed` — [test list](https://github.com/KirkDiggler/rpg-project/issues/1397#issuecomment-7326216835).
- `TestStatusError_CustodyRefusalsAreTheSentenceAlone` is renamed `TestStatusError_RefusalsAreTheSentenceAlone` for the three rows it keeps — [test list](https://github.com/KirkDiggler/rpg-project/issues/1397#issuecomment-7326216835).
- `arrest` joins `speak` in `retiredBodies` so `TestConvertEveryBody` keeps asserting every other body has a case and the retired one is never spelled — [rpg-project#1397](https://github.com/KirkDiggler/rpg-project/issues/1397).
- `StatusErrorFor` keeps its `viewer` parameter although no case words a refusal for the viewer now; removing it touches callers the issue does not list — [rpg-project#1397](https://github.com/KirkDiggler/rpg-project/issues/1397).

## Found

- Before any change, `make pre-commit` passed (0 lint issues) in 8m08s — [rpg-project#1397](https://github.com/KirkDiggler/rpg-project/issues/1397).
- Against the new pins, the only packages that fail to build are the three that name removed names, and the only failing tests elsewhere are the four of the two notedwords comparison suites — [rpg-project#1397](https://github.com/KirkDiggler/rpg-project/issues/1397#issuecomment-7326216835).
- `ReactOutput.RollKept` is gone from session v0.239.0, so `react.go` stopped building, not only the grep — [rpg-project#1397](https://github.com/KirkDiggler/rpg-project/issues/1397#issuecomment-7326216835).
- The F2 grep still prints four lines that are not removed names (a relocate cause string, a comment in the gate of three's site, a redis test name) — [gap](https://github.com/KirkDiggler/rpg-project/issues/1397#issuecomment-7326495301).

## Mistaken

- The first comment on the issue said `RollKept` compiled until removed; the build had hidden it behind "too many errors", corrected in the next comment — [correction](https://github.com/KirkDiggler/rpg-project/issues/1397#issuecomment-7326216835).
