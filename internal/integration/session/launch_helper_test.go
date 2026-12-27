package session_test

import (
	"context"
	"fmt"
	"os"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/KirkDiggler/rpg-toolkit/core"
	"github.com/KirkDiggler/rpg-toolkit/mind/behavior"
	"github.com/KirkDiggler/rpg-toolkit/mind/machine"
	tkencounter "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/encounter"

	"github.com/KirkDiggler/rpg-api/internal/dungeons"
	worldstatusorch "github.com/KirkDiggler/rpg-api/internal/orchestrators/worldstatus"

	tkdungeonspec "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/encounter/dungeonspec"
	sdk "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/session"
	"github.com/KirkDiggler/rpg-toolkit/tools/spatial"
)

// partySeat is one party member and the authored cell [col,row] they start on.
type partySeat struct {
	ID       string
	Col, Row int
}

// seatAt is a party seat on an authored cell. A character's id is also its
// member id, so ID names both the saved character and who stands there.
func seatAt(id string, col, row int) partySeat { return partySeat{ID: id, Col: col, Row: row} }

// monsterAt is a monster placement on an authored cell, member id and all, the
// way the dungeon compile mints them.
func monsterAt(id, ref string, col, row int) tkdungeonspec.MonsterPlacement {
	return tkdungeonspec.MonsterPlacement{
		Ref: ref, ID: id, MemberID: id, At: spatial.Position{X: float64(col), Y: float64(row)},
		Behaviors: fixtureCombatBehavior(),
	}
}

// fixtureCombatBehavior is explicit native test data, not a production kind
// default. Source acceptance separately loads complete YAML through the compiler.
func fixtureCombatBehavior() *tkencounter.BehaviorInput {
	return &tkencounter.BehaviorInput{Instances: []tkencounter.BoundBehavior{{Instance: behavior.InstanceSpec{
		ID: "combat",
		Recipe: machine.Recipe{Ref: core.Ref{Module: "test", Type: "behaviors", ID: "combat"}, Initial: "ready",
			States: map[string]machine.State{"ready": {Transitions: []machine.Transition{
				{On: "time", Do: []machine.Act{{Pick: "time"}}},
				{On: "turn", Do: []machine.Act{{Pick: "time"}}},
			}}}},
		Table: tkencounter.Table{tkencounter.AnswerTime: {
			{Weight: 3, When: []tkencounter.When{{Deed: "fled", Within: 3}}, Away: &tkencounter.Selector{Word: tkencounter.SelectorActor}},
			{Weight: 3, When: []tkencounter.When{{Deed: "attacked", Within: 3}}, Attack: &tkencounter.Selector{Word: tkencounter.SelectorAttacker}},
			{Weight: 1, When: []tkencounter.When{{Enemy: tkencounter.EnemyReach}}, Attack: &tkencounter.Selector{Word: tkencounter.SelectorEnemy}},
			{Weight: 1, When: []tkencounter.When{{Enemy: tkencounter.EnemySeen}}, Toward: &tkencounter.Selector{Word: tkencounter.SelectorEnemy}},
			{Weight: 1, When: []tkencounter.When{{Enemy: tkencounter.EnemyRemembered}}, Toward: &tkencounter.Selector{Word: tkencounter.SelectorEnemy}},
			{Weight: 1, When: []tkencounter.When{{Enemy: tkencounter.EnemyNone}}, Hold: true},
		}},
	}}}}
}

// withMonsters is dungeon with these monsters placed, leaving dungeon itself
// untouched.
func withMonsters(dungeon *tkdungeonspec.Compiled, monsters ...tkdungeonspec.MonsterPlacement) *tkdungeonspec.Compiled {
	out := *dungeon
	out.Monsters = append(append([]tkdungeonspec.MonsterPlacement{}, dungeon.Monsters...), monsters...)

	return &out
}

// launchInput is what h.launch hands the SDK: the compiled dungeon with the
// party's seats written onto it, the run under its own id.
func launchInput(run string, dungeon *tkdungeonspec.Compiled, party []partySeat) *sdk.LaunchInput {
	out := *dungeon
	out.PartyStart = make([]tkdungeonspec.Seat, 0, len(party))
	ids := make([]string, 0, len(party))
	for _, p := range party {
		out.PartyStart = append(out.PartyStart, tkdungeonspec.Seat{
			At: spatial.Position{X: float64(p.Col), Y: float64(p.Row)},
		})
		ids = append(ids, p.ID)
	}

	return &sdk.LaunchInput{Session: run, Dungeon: &out, Party: ids, World: acceptanceWorld}
}

// launch starts the run the way the lobby does: one Launch of the compiled
// dungeon with the party seated where the test says, in seat order. Every
// party character must already be saved. It replaces the start-session, join
// and Spawn sequence these suites used to play by hand.
//
// A launch is not that sequence, and a test should know the three ways:
// it long-rests each character at admission, it stores the run under the
// session id, and the whole board forms fights at once — a monster that
// emits a beat at placement reaches the party members already standing.
func (h *acceptanceHarness) launch(
	t *testing.T, run string, dungeon *tkdungeonspec.Compiled, party ...partySeat,
) *sdk.LaunchOutput {
	t.Helper()

	out, err := h.launchInWorld(launchInput(run, dungeon, party))
	require.NoError(t, err, "launching %s", run)

	return out
}

// memberIDs is who a launch placed on the board, party then monsters.
func memberIDs(out *sdk.LaunchOutput) []string {
	ids := make([]string, 0, len(out.Members))
	for _, m := range out.Members {
		ids = append(ids, m.ID)
	}

	return ids
}

// launchAtStart is launch for a dungeon compiled from authored YAML: the party
// takes the file's own seats, best seat first, as the lobby seats them.
func (h *acceptanceHarness) launchAtStart(
	t *testing.T, run string, dungeon *tkdungeonspec.Compiled, party ...string,
) *sdk.LaunchOutput {
	t.Helper()

	out, err := h.launchInWorld(&sdk.LaunchInput{
		Session: run, Dungeon: dungeon, Party: party,
	})
	require.NoError(t, err, "launching %s", run)

	return out
}

// launchErr is launch for a test whose subject is a refused launch: it returns
// the refusal instead of failing on it.
func (h *acceptanceHarness) launchErr(
	t *testing.T, run string, dungeon *tkdungeonspec.Compiled, party ...partySeat,
) (*sdk.LaunchOutput, error) {
	t.Helper()

	return h.launchInWorld(launchInput(run, dungeon, party))
}

// acceptanceWorld is the world every launched run in these suites plays in:
// the key of its list of statuses.
const acceptanceWorld = "acceptance-world"

// acceptanceAuthor is the player who imports the acceptance world's list.
const acceptanceAuthor = "acceptance-author"

// noSites is a content registry with no sites: an import reads none.
type noSites struct{ dungeons.Registry }

func (noSites) List(context.Context, dungeons.Caller) ([]dungeons.Summary, error) { return nil, nil }

// acceptanceWorldFile is the acceptance world's own list: the statuses the
// testdata sites name beyond the castle's export.
const acceptanceWorldFile = "testdata/acceptance-world.yaml"

// launchInWorld launches as the lobby does, in a world: the acceptance world
// unless in names one. The world's own list is written first through the
// server's write path (the world-status import, which checks each new entry
// with status.CheckWorld); an entry already there is kept.
func (h *acceptanceHarness) launchInWorld(in *sdk.LaunchInput) (*sdk.LaunchOutput, error) {
	if in.World == "" {
		in.World = acceptanceWorld
	}
	raw, err := os.ReadFile(acceptanceWorldFile)
	if err != nil {
		return nil, err
	}
	if err := h.listInWorld(in.World, raw); err != nil {
		return nil, err
	}
	return h.manager.Manager.Launch(context.Background(), in)
}

// listInWorld imports a list's text (a root `statuses:` mapping) into the
// world's list through the server's import, which checks each new entry
// with status.CheckWorld; an entry already there with the same words is
// kept, and one written otherwise refuses the import.
func (h *acceptanceHarness) listInWorld(world string, raw []byte) error {
	out, err := worldstatusorch.New(&worldstatusorch.Config{
		Statuses: worldStatusesOn(h.redis), Sites: noSites{},
	})
	if err != nil {
		return err
	}
	res, err := out.Import(context.Background(), &worldstatusorch.ImportInput{
		Caller: dungeons.Caller{WorldID: world, PlayerID: acceptanceAuthor}, Text: raw,
	})
	if err != nil {
		return err
	}
	if len(res.Errors) > 0 {
		return fmt.Errorf("the world's list refused: %v", res.Errors)
	}
	return nil
}
