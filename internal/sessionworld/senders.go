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

// Load is the toolkit's load of one authored file with the session's senders
// and tool and item names. A site names a status and writes none of its
// words, so the compile takes no status names: session judges each id.
func Load(raw []byte) (tkdungeonspec.Compiled, error) {
	return tkdungeonspec.LoadWith(&tkdungeonspec.LoadInput{
		Raw: raw, SendersFor: sdk.SendersFor,
		Tools: sdk.ToolNames(), ItemNames: sdk.ItemNames(),
	})
}

// ReadBack reads one authored file with the same senders as Load, and the rulebook's status names to read a status by.
func ReadBack(raw []byte) (*readback.ReadBack, error) {
	return readback.OfWith(&readback.OfInput{
		Raw: raw, SendersFor: sdk.SendersFor,
		RulebookStatuses: sdk.RulebookStatusNames(), Tools: sdk.ToolNames(), ItemNames: sdk.ItemNames(),
	})
}

// MachineWords is the machine's words with the session's senders' moments
// beside the world's, each stamped with its sender. It is served with no site
// in hand, so it takes the session's VOCABULARY senders (names and moments with
// their flags, nothing that judges a row): never the real factory, and never
// into a load, a read-back or a row check, which take [sdk.SendersFor].
func MachineWords() (encounter.MachineWordsTable, error) {
	list, err := sdk.VocabularySenders()
	if err != nil {
		return encounter.MachineWordsTable{}, fmt.Errorf("sessionworld: senders: %w", err)
	}
	set, err := encounter.NewSenderSet(&encounter.NewSenderSetInput{Senders: list})
	if err != nil {
		return encounter.MachineWordsTable{}, fmt.Errorf("sessionworld: senders: %w", err)
	}

	return encounter.MachineWordsWith(&encounter.MachineWordsWithInput{Senders: set}), nil
}
