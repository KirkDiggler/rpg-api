package sessionworld

import (
	"fmt"

	sdk "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/session"

	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/encounter"
	tkdungeonspec "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/encounter/dungeonspec"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/encounter/dungeonspec/readback"
)

// THE SESSION'S SENDERS, IN ONE PLACE (rpg-project#1583). A list in an
// authored file may state the sender it answers to (`from: table`), and the
// session owns the senders: the API passes the session's factory through and
// never builds or reads a sender. Every place this server loads a site,
// reads one back, or serves the engine's words goes through the three
// functions below, so no call site can forget the senders.

// Load is the toolkit's load of one authored file with the session's senders.
func Load(raw []byte) (tkdungeonspec.Compiled, error) {
	return tkdungeonspec.LoadWith(&tkdungeonspec.LoadInput{Raw: raw, SendersFor: sdk.SendersFor})
}

// ReadBack is the engine's read-back of one authored file with the session's
// senders, so a list that states one is said in that sender's words.
func ReadBack(raw []byte) (*readback.ReadBack, error) {
	return readback.OfWith(&readback.OfInput{Raw: raw, SendersFor: sdk.SendersFor})
}

// MachineWords is the machine's words with the session's senders' moments
// beside the world's, each stamped with its sender. A sender's moments do not
// depend on the games it is built from, so the factory is asked for none.
func MachineWords() (encounter.MachineWordsTable, error) {
	list, err := sdk.SendersFor(nil)
	if err != nil {
		return encounter.MachineWordsTable{}, fmt.Errorf("sessionworld: senders: %w", err)
	}
	set, err := encounter.NewSenderSet(&encounter.NewSenderSetInput{Senders: list})
	if err != nil {
		return encounter.MachineWordsTable{}, fmt.Errorf("sessionworld: senders: %w", err)
	}

	return encounter.MachineWordsWith(&encounter.MachineWordsWithInput{Senders: set}), nil
}
