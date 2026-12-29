package session_test

import (
	"testing"

	"github.com/stretchr/testify/suite"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
	characterpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/v1alpha1"
	characterdata "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/v1alpha2/character"
	characterhandler "github.com/KirkDiggler/rpg-api/internal/handlers/dnd5e/v2/character"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/refs"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/resources"
	sdk "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/session"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/spells"
)

type LinkedMaintenanceAcceptanceSuite struct{ suite.Suite }

func TestLinkedMaintenanceAcceptanceSuite(t *testing.T) {
	suite.Run(t, new(LinkedMaintenanceAcceptanceSuite))
}

// The caster is created/finalized through the public character path. No active
// linked condition or class resource is seeded to make the spell work.
func (s *LinkedMaintenanceAcceptanceSuite) TestNativeCreationCastReloadAndConcentrationEnd() {
	h, ctx, id := nativeClericCombatScene(s.T())
	row := castRowFor(ctx, s.T(), h, id, spells.Bless)
	s.Require().True(row.GetAvailable())
	_, err := h.handler.Cast(ctx, &sessionpb.CastRequest{Session: castSessionID, Member: id, DeclarationId: row.GetId(), Targets: []string{id, "alice"}})
	s.Require().NoError(err)
	paid := storedSheetOf(s.T(), h.charRepo, id)
	s.Equal(1, paid.Resources[resources.SpellSlotLevel1].Current)
	// The cast's statuses share its link: the caster's keeping-up and each
	// recipient's blessing.
	application := ""
	for _, held := range paid.Statuses {
		if held.Link != "" {
			application = held.Link
		}
	}
	s.Require().NotEmpty(application, "the caster holds a status linked to the cast: %+v", paid.Statuses)
	reopenClericHost(s.T(), h, sdk.StaleTargetRefuse)
	private := newCharacterCreationHandler(s.T(), h)
	view, err := private.GetCharacter(ctx, &characterpb.GetCharacterRequest{CharacterId: id})
	s.Require().NoError(err)
	found := false
	for _, condition := range view.GetCharacter().GetActiveConditions() {
		if condition.GetName() == concentratingTitle && condition.GetSource() == refs.Spells.Bless().String() {
			found = true
			s.NotEmpty(condition.GetNotes(), "the rulebook's own description")
		}
	}
	s.True(found, "the owner-private read shows the caster concentrating on Bless: %v", view.GetCharacter().GetActiveConditions())
	current, err := characterhandler.New(&characterhandler.HandlerConfig{CharacterService: newAcceptanceCharacterService(s.T(), h)})
	s.Require().NoError(err)
	ownerView, err := current.GetCharacterData(ctx, &characterdata.GetCharacterDataRequest{CharacterId: id})
	s.Require().NoError(err)
	named := false
	for _, condition := range ownerView.GetCharacter().GetConditions() {
		if condition.GetRef().GetId() != concentratingID {
			continue
		}
		named = true
		s.Equal(concentratingTitle, condition.GetName())
		s.NotEmpty(condition.GetDetail(), "the rulebook's own description")
		s.Equal(id, condition.GetSourceMember(), "private source member is the caster, never the application key")
		s.NotEqual(application, condition.GetSourceMember())
	}
	s.True(named, "the native v2 private sheet shows the same concentration: %v", ownerView.GetCharacter().GetConditions())
	ally := storedSheetOf(s.T(), h.charRepo, "alice")
	recipientFound := false
	for _, held := range ally.Statuses {
		if held.Link == application {
			recipientFound = true
		}
	}
	s.True(recipientFound, "the recipient holds a status of the same cast")
	_, err = h.handler.End(ctx, &sessionpb.EndRequest{Session: castSessionID, Ending: sdk.EndingWithdrawn})
	s.Require().NoError(err)
	for _, member := range []string{id, "alice"} {
		for _, held := range storedSheetOf(s.T(), h.charRepo, member).Statuses {
			s.NotEqual(application, held.Link, "departure persists the cast's ending on every holder")
		}
	}
}

// The rulebook's concentration status: its id and its title.
const (
	concentratingID    = "concentrating"
	concentratingTitle = "Concentrating"
)
