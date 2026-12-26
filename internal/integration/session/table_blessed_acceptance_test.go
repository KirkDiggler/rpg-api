package session_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/currency"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/refs"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/spells"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
	storypb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha2"
	characterrepo "github.com/KirkDiggler/rpg-api/internal/repositories/character"
)

// TestAcceptance_ABlessedPlayerDoesNotBlockTheTableAndCanWatch is
// rpg-toolkit#2897 through the real handlers: alice carries Bless kept up by a
// cleric who is in the run (a real cast, in a fight scene, read back from its
// store), and is seated at the dice table with bob and carol. Bob's Deal
// succeeds and deals everyone in, alice included, and alice's Watch is
// accepted. On toolkit session v0.276.0 the Deal was refused for the whole
// table ("recipient {alice dnd5e:conditions:blessed <cleric>} has no matching
// live owner membership"). The blessed sheets are laid in after the launch: a
// launch's first admission is a long rest, which ends the blessing.
// Hand-break: a Deal that dealt the blessed seat out, or refused, fails the
// first two requires.
func TestAcceptance_ABlessedPlayerDoesNotBlockTheTableAndCanWatch(t *testing.T) {
	// The blessing is a real cast of the real Bless on alice, by a cleric.
	castH, castCtx := clericCastScene(t)
	const cleric = "bella"
	row := castRowFor(castCtx, t, castH, cleric, spells.Bless)
	_, err := castH.handler.Cast(castCtx, &sessionpb.CastRequest{
		Session: castSessionID, Member: cleric, DeclarationId: row.GetId(), Targets: []string{"alice", cleric},
	})
	require.NoError(t, err)
	blessedAlice, err := castH.charRepo.Get(castCtx, characterrepo.GetInput{ID: "alice"})
	require.NoError(t, err)
	caster, err := castH.charRepo.Get(castCtx, characterrepo.GetInput{ID: cleric})
	require.NoError(t, err)
	require.Contains(t, heldIDs(blessedAlice.Character.Data.Statuses), refs.Conditions.Blessed().ID,
		"precondition, positive first: alice holds the cast's blessing")

	// The table: alice, bob and carol sit; the cleric is in the run and never sits.
	s := seatedCheatScene(t, "blessed-run", nil, cleric)
	for id, blessed := range map[string]*characterrepo.GetOutput{"alice": blessedAlice, cleric: caster} {
		stored, err := s.h.charRepo.Get(context.Background(), characterrepo.GetInput{ID: id})
		require.NoError(t, err)
		data := blessed.Character.Data
		data.Wallet = currency.FromSilver(10)
		stored.Character.Data = data
		_, err = s.h.charRepo.Update(context.Background(), characterrepo.UpdateInput{Character: stored.Character})
		require.NoError(t, err)
	}

	s.move("bob", &sessionpb.TableMoveRequest{Move: &sessionpb.TableMoveRequest_Deal{Deal: &sessionpb.TableDeal{}}})
	dealt := playOn(ctxFor("bob"), t, s.h, s.run, "bob")
	seats := make([]string, 0, len(dealt.GetHand().GetSeats()))
	for _, seat := range dealt.GetHand().GetSeats() {
		seats = append(seats, seat.GetMemberId())
	}
	require.NotNil(t, dealt.GetHand(), "bob's deal opened a hand")
	require.Subset(t, seats, []string{"alice", "bob", "carol"}, "everyone is dealt in, the blessed player too")

	s.dice.queue(15)
	watched := s.move("alice", watchReq())
	var mine *storypb.TableHandSeat
	for _, seat := range watched.GetHand().GetSeats() {
		if seat.GetMemberId() == "alice" {
			mine = seat
		}
	}
	require.NotNil(t, mine)
	require.True(t, mine.GetWatching(), "the blessed player's Watch was accepted: she is watching")
}
