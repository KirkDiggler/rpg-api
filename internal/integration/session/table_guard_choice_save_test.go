package session_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/KirkDiggler/rpg-api/internal/dungeons"
	"github.com/KirkDiggler/rpg-api/internal/dungeons/dungeonstest"
)

// pickerRoutine is a guard's machine that, on table-turn, picks one list of one row.
// Every name is a placeholder of ours.
func pickerRoutine(row string) string {
	return `behaviorDefinitions:
  picker:
    recipe:
      ref: site:behaviors:picker
      initial: steady
      states:
        steady:
          transitions:
            - on: table-turn
              do:
                - pick: go
    table:
      go:
        from: table
        rows:
          - ` + row + `

`
}

// bindPicker puts the picker on guard-1 of the cheat site and adds its routine.
func bindPicker(site, row string) string {
	bound := false
	for _, old := range []string{
		"      off-duty-gambler-1: {faction: off-duty}\n",
		"      off-duty-gambler-1: {faction: off-duty, behaviors: [ { id: drinker, use: drinker } ]}\n",
	} {
		if strings.Contains(site, old) {
			site = strings.Replace(site, old,
				"      off-duty-gambler-1: {faction: off-duty, behaviors: [ { id: picker, use: picker } ]}\n", 1)
			bound = true
		}
	}
	if !bound {
		panic("the cheat site no longer says how guard-1 is written")
	}
	i := strings.Index(site, "games:\n  ladys-favor:")
	if i < 0 {
		panic("the cheat site no longer says its games")
	}

	routine := pickerRoutine(row)
	if strings.Contains(site, "behaviorDefinitions:\n") {
		// a site holds one behaviorDefinitions key: the picker joins the drinker's.
		return strings.Replace(site, "behaviorDefinitions:\n", routine[:len(routine)-1], 1) + ""
	}

	return site[:i] + routine + site[i:]
}

// mixedSite is the cheat site with a second table, off-duty-gambler-3's, at a game with no
// pieces (the toast, here called `toasts`), beside the guards' table of pieces: a watch row is
// then judged for the creature, by where he sits, and the refusal names him. The picker is his.
func mixedSite(site, row string) string {
	replace := func(old, repl string) {
		if !strings.Contains(site, old) {
			panic("the cheat site no longer says " + old)
		}
		site = strings.Replace(site, old, repl, 1)
	}
	toasts := strings.Replace(strings.TrimPrefix(toastGame, "games:\n"), "ladys-favor:", "toasts:", 1)
	replace("\ngameTables:", "\n"+strings.TrimRight(toasts, "\n")+"\n\ngameTables:")
	replace("      - {npc: off-duty-gambler-2, purse: \"3 gp\"}\n", "      - {npc: off-duty-gambler-2, purse: \"3 gp\"}\n"+
		"  - id: toast-table\n    name: The toast table (placeholder)\n    game: toasts\n    payout: pot\n    stake: \"2 sp\"\n    seats:\n      - {npc: off-duty-gambler-3, purse: \"3 gp\"}\n")
	replace("      - {id: off-duty-gambler-2, ref: 'dnd5e:monsters:guard', startingCell: {location: {q: 1, r: 0}}}\n",
		"      - {id: off-duty-gambler-2, ref: 'dnd5e:monsters:guard', startingCell: {location: {q: 1, r: 0}}}\n"+
			"      - {id: off-duty-gambler-3, ref: 'dnd5e:monsters:guard', startingCell: {location: {q: 0, r: 1}}}\n")
	replace("      off-duty-gambler-2: {faction: off-duty}\n", "      off-duty-gambler-2: {faction: off-duty}\n"+
		"      off-duty-gambler-3: {faction: off-duty, behaviors: [ { id: picker, use: picker } ]}\n")
	i := strings.Index(site, "games:\n  ladys-favor:")
	if i < 0 {
		panic("the cheat site no longer says its games")
	}

	statuses := "statuses:\n  tipsy:\n    name: Tipsy (placeholder)\n    maintenance: [ { ends_on: rest } ]\n"

	return site[:i] + statuses + pickerRoutine(row) + site[i:]
}

// TestGuardChoice_TheStudiosSaveRefusesWhatTheTableCannotDoWithItsSentence is the load
// refusals reaching the studio's save: Put (validate only) answers a defect with its
// sentence, never a status, and the sentence names the guard and the game.
func TestGuardChoice_TheStudiosSaveRefusesWhatTheTableCannotDoWithItsSentence(t *testing.T) {
	h := newAcceptanceHarnessWithDice(t, &cupDice{})
	dir := t.TempDir()
	rawSite, readErr := os.ReadFile(cheatSiteFile)
	require.NoError(t, readErr)
	require.NoError(t, os.WriteFile(filepath.Join(dir, dungeons.DefaultKey+".yaml"),
		dungeonstest.AsKey(t, rawSite, "table-cheat-site", dungeons.DefaultKey), 0o600))
	projector := dungeonstest.ProjectorFor(h.manager.Manager)
	shipped, err := dungeons.NewFileRegistry(dir, projector)
	require.NoError(t, err)
	reg, err := dungeons.NewRegistry(&dungeons.RegistryConfig{
		Shipped: shipped, World: dungeonstest.WorldStore(t), Authoring: true, Projector: projector,
	})
	require.NoError(t, err)
	raw, err := os.ReadFile(cheatSiteFile)
	require.NoError(t, err)
	site := string(raw)
	save := func(yaml string) []string {
		t.Helper()
		out, putErr := reg.Put(context.Background(), &dungeons.PutInput{
			Caller: dungeonstest.Caller, Key: "table-cheat-site", YAML: []byte(yaml), ValidateOnly: true,
		})
		require.NoError(t, putErr, "a site filled in wrong is an answer, never a status")
		said := make([]string, 0, len(out.Errors))
		for _, e := range out.Errors {
			said = append(said, e.Message)
		}

		return said
	}

	// Positive first: the pick on table-turn saves for a guard at a game with no pieces.
	require.Empty(t, save(toastSite(site)), "positive first: the site as shipped saves")
	withToast := func(row string) string {
		return bindPicker(toastSite(site), row)
	}
	require.Empty(t, save(withToast("{ make: { drink: {} } }")),
		"positive first: a pick on table-turn saves for a guard at a game with no pieces")

	// A list that says a method the engine does not have, and a weight on a row of a list that
	// takes the first row that holds: each is refused at the save, in the engine's sentence.
	edited := func(old, repl string) string {
		shipped := toastSite(site)
		require.Contains(t, shipped, old, "the edit changes something")

		return strings.Replace(shipped, old, repl, 1)
	}
	said := strings.Join(save(edited("        select: first\n", "        select: maybe\n")), "\n")
	require.Contains(t, said, `a list selects by "roll" (a weighted draw, the default) or "first" (the first row that holds), not "maybe"`,
		"a method the engine does not have is refused, and the sentence says which")
	said = strings.Join(save(edited("          - { make: { drink: {} } }\n", "          - { weight: 2, make: { drink: {} } }\n")), "\n")
	require.Contains(t, said, "a weight is never read there", "a weight on a row of a select: first list is refused")
	require.Contains(t, said, "select: first")

	// A pick on table-turn for a guard at a game of pieces.
	said = strings.Join(save(bindPicker(site, "{ keep: { best: 1 } }")), "\n")
	require.Contains(t, said, `the moment "table-turn" does not pick for off-duty-gambler-1`)
	require.Contains(t, said, "game of pieces")
	require.Contains(t, said, "tells the turn without asking")

	// A watch row for a guard at a game with no pieces: the sentence names him.
	require.Empty(t, save(mixedSite(site, "{ make: { drink: {} } }")),
		"positive first: the site with a table of pieces and a table with none saves")
	said = strings.Join(save(mixedSite(site, "{ watch: true }")), "\n")
	require.Contains(t, said, "off-duty-gambler-3 sits only at games with no pieces")
	require.Contains(t, said, "a game with no pieces has no watch")
}

// rpg-project#1717: the site the studio's save is given below. The game here is a toast with no pieces: two moves on a turn that each ask a
// save, `drink` and `second` (once a hand), the bar `dc` at 13 and rising by 1 a round, a
// failed ask gives `tipsy`. EVERY NAME AND NUMBER IS A PLACEHOLDER OF OURS (the moves, the
// lists `steady-go` and `drunk-go`, the status `tipsy`, the bar of 14).

const toastGame = `games:
  ladys-favor:
    name: The site's own toast (placeholder)
    scores:
      kitty:  { shared: true }
      dc:     { perHand: true, start: 13 }
      drinks: { perPlayer: true, perHand: true }
    steps:
      - open: { cost: stake, into: kitty }
      - repeat:
          until: [{ playersLeft: 1 }]
          raise: { dc: 1 }
          steps:
            - round: { moves: [drink, second] }
      - settle: { from: kitty }
    moves:
      drink:
        onYourTurn: true
        asks: { save: constitution }
        sets: drinks
        outBelow: dc
      second:
        onYourTurn: true
        oncePerHand: true
        asks: { save: charisma }
        sets: drinks
        outBelow: dc
    on:
      - { moment: ask_failed, move: drink, to: the_player, give: { status: tipsy } }
      - { moment: ask_failed, move: second, to: the_player, give: { status: tipsy } }
    winner: { highest: total }
    tie: split

`

// drinkerRoutine is a guard whose machine goes steady, then drunk when tipsy is given to him.
// Steady he drinks; drunk, his list says what the first row that holds makes: `second` once the
// bar is 14 or more, else `drink`. selectFirst is the `select: first` line, or none for the control.
func drinkerRoutine(selectFirst bool) string {
	sel := ""
	if selectFirst {
		sel = "  select: first\n"
	}

	return `behaviorDefinitions:
  drinker:
    recipe:
      ref: site:behaviors:drinker
      initial: steady
      states:
        steady:
          transitions:
            - { on: "status_given:tipsy", to: drunk }
            - { on: table-turn, do: [ { pick: steady-go } ] }
        drunk:
          transitions:
            - { on: table-turn, do: [ { pick: drunk-go } ] }
    table:
      steady-go: { from: table, rows: [ { make: { drink: {} } } ] }
      drunk-go:
        from: table
` + strings.ReplaceAll(sel, "  select", "        select") + `        rows:
          - { when: [{ number: { name: dc, at_least: 14 } }], make: { second: {} } }
          - { make: { drink: {} } }

`
}

// toastSiteWith is the cheat site with the toast, the status tipsy declared, and guard-1 bound
// to the drinker routine as given. The guards keep their purses, so both are dealt in.
func toastSiteWith(routine string) func(string) string {
	return func(site string) string {
		replace := func(old, repl string) {
			if !strings.Contains(site, old) {
				panic("the cheat site no longer says " + old)
			}
			site = strings.Replace(site, old, repl, 1)
		}
		start := strings.Index(site, "games:\n  ladys-favor:")
		end := strings.Index(site, "gameTables:")
		site = site[:start] + "statuses:\n  tipsy:\n    name: Tipsy (placeholder)\n    maintenance: [ { ends_on: rest } ]\n" + routine + toastGame + site[end:]
		replace("      off-duty-gambler-1: {faction: off-duty}\n", "      off-duty-gambler-1: {faction: off-duty, behaviors: [ { id: drinker, use: drinker } ]}\n")

		return site
	}
}

// toastSite is the site the story writes: the drunk list says `select: first`.
func toastSite(site string) string { return toastSiteWith(drinkerRoutine(true))(site) }
