# Four reads after one seat moves

## Shipped
- [Interaction ownership audit](https://github.com/KirkDiggler/rpg-api/issues/1049#issuecomment-7494164712): a five-cell session checks both players' actual GetWhere, GetView, Afford and GetAtlas responses after Alice moves.

## Decided
- Use real handlers and a closed door rather than mocking which seat the manager reads. The [castle test](https://github.com/KirkDiggler/rpg-api/blob/653de486/internal/integration/session/interact_acceptance_test.go) stays until its remaining assertions have owners.

## Found
- Routing Dan's reads to Alice *after* authentication made all four corresponding assertions fail. The unmodified focused test ran in 0.10–0.13s under race; that is a test cost, not a [CI saving](https://github.com/KirkDiggler/rpg-api/issues/1349).

## Mistaken
- A visible book need not be a prop sighting in GetView. The discriminating field there is the visible cell; the placed object is on the atlas. The [read audit](https://github.com/KirkDiggler/rpg-api/issues/1049) needs both observations.
