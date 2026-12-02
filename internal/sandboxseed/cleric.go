// Copyright (C) 2024 Kirk Diggler
// SPDX-License-Identifier: GPL-3.0-or-later

package sandboxseed

import (
	"context"
	"errors"
	"fmt"
	"slices"

	dnd5ev1alpha1 "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/v1alpha1"
)

const (
	// The cleric fixture's cantrips and spells, as the canonical refs the
	// live SpellSelection.spell_refs field takes. Guidance is the one the
	// fixture exists for: a cleric cantrip that puts the Guided condition on
	// an ally, so the ally's next failed check asks about the die
	// (rpg-project#989). The Life Domain adds Bless and Cure Wounds itself.
	flameCantripRef = "dnd5e:spells:sacred-flame"
	guidanceRef     = "dnd5e:spells:guidance"
	lightRef        = "dnd5e:spells:light"
	healingWordRef  = "dnd5e:spells:healing-word"
	sanctuaryRef    = "dnd5e:spells:sanctuary"
)

// CreateSandboxClericInput names the identity and display name of a cleric
// fixture and the CharacterService client that builds it. The caller's context
// carries who the character belongs to.
type CreateSandboxClericInput struct {
	Client   CharacterRPC
	Identity string
	Name     string
}

// CreateSandboxClericOutput is the finalized cleric.
type CreateSandboxClericOutput struct {
	// CharacterID is the id FinalizeDraft returned for the new character.
	CharacterID string
}

// CreateSandboxCleric builds the fixed cleric fixture through the production
// creation RPCs: a level-one Human Life Domain cleric who knows Guidance.
//
// It is exported because the choices live HERE and nowhere else. The seed
// calls it, and the server-level acceptance test of the free-roam Guidance
// question calls it through an adapter from the in-process handler, so the
// character the test plays is the character the stack seeds. The choices are
// the two complete clerics' own (the toolkit's cleric finalize test and the
// server's cleric acquisition test), which agree.
func CreateSandboxCleric(ctx context.Context, input *CreateSandboxClericInput) (*CreateSandboxClericOutput, error) {
	if input == nil || input.Client == nil {
		return nil, errors.New("sandbox cleric: input and client are required")
	}
	client, identity := input.Client, input.Identity

	createResponse, err := client.CreateDraft(ctx, &dnd5ev1alpha1.CreateDraftRequest{})
	if err != nil {
		return nil, rpcError(identity, "CreateDraft", err)
	}
	draftID := createResponse.GetDraft().GetId()
	if draftID == "" {
		return nil, fmt.Errorf("%s CreateDraft: response draft ID is empty", identity)
	}

	if _, err = client.UpdateName(ctx, &dnd5ev1alpha1.UpdateNameRequest{DraftId: draftID, Name: input.Name}); err != nil {
		return nil, rpcError(identity, "UpdateName", err)
	}
	if _, err = client.UpdateRace(ctx, &dnd5ev1alpha1.UpdateRaceRequest{
		DraftId: draftID,
		Race:    dnd5ev1alpha1.Race_RACE_HUMAN,
		RaceChoices: []*dnd5ev1alpha1.ChoiceData{{
			Category: dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_LANGUAGES,
			Source:   dnd5ev1alpha1.ChoiceSource_CHOICE_SOURCE_RACE,
			Selection: &dnd5ev1alpha1.ChoiceData_Languages{
				Languages: &dnd5ev1alpha1.LanguageSelection{
					Languages: []dnd5ev1alpha1.Language{dnd5ev1alpha1.Language_LANGUAGE_DWARVISH},
				},
			},
		}},
	}); err != nil {
		return nil, rpcError(identity, "UpdateRace", err)
	}

	classChoices := []*dnd5ev1alpha1.ChoiceData{
		{
			Category: dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_SKILLS,
			Source:   dnd5ev1alpha1.ChoiceSource_CHOICE_SOURCE_CLASS,
			ChoiceId: "cleric-skills",
			Selection: &dnd5ev1alpha1.ChoiceData_Skills{Skills: &dnd5ev1alpha1.SkillSelection{
				Skills: []dnd5ev1alpha1.Skill{
					dnd5ev1alpha1.Skill_SKILL_MEDICINE,
					dnd5ev1alpha1.Skill_SKILL_RELIGION,
				},
			}},
		},
		{
			Category: dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_CANTRIPS,
			Source:   dnd5ev1alpha1.ChoiceSource_CHOICE_SOURCE_CLASS,
			ChoiceId: "cleric-cantrips-1",
			Selection: &dnd5ev1alpha1.ChoiceData_Spells{Spells: &dnd5ev1alpha1.SpellSelection{
				SpellRefs: []string{flameCantripRef, guidanceRef, lightRef},
			}},
		},
		{
			Category: dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_SPELLS,
			Source:   dnd5ev1alpha1.ChoiceSource_CHOICE_SOURCE_CLASS,
			ChoiceId: "cleric-spells-1",
			Selection: &dnd5ev1alpha1.ChoiceData_Spells{Spells: &dnd5ev1alpha1.SpellSelection{
				SpellRefs: []string{baneRef, commandRef, healingWordRef, sanctuaryRef},
			}},
		},
	}
	// Mace, chain mail, shortbow, explorer's pack, amulet.
	for _, equipment := range []struct{ choice, option string }{
		{"cleric-weapons", "cleric-weapon-a"},
		{"cleric-armor", "cleric-armor-c"},
		{"cleric-secondary-weapon", "cleric-secondary-a"},
		{"cleric-pack", "cleric-pack-b"},
		{"cleric-holy-symbol", "cleric-holy-a"},
	} {
		classChoices = append(classChoices, &dnd5ev1alpha1.ChoiceData{
			Category:  dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_EQUIPMENT,
			Source:    dnd5ev1alpha1.ChoiceSource_CHOICE_SOURCE_CLASS,
			ChoiceId:  equipment.choice,
			OptionId:  equipment.option,
			Selection: &dnd5ev1alpha1.ChoiceData_Equipment{Equipment: &dnd5ev1alpha1.EquipmentSelection{}},
		})
	}
	// A cleric without a domain is refused when the draft is finalized.
	if _, err = client.UpdateClass(ctx, &dnd5ev1alpha1.UpdateClassRequest{
		DraftId:      draftID,
		Class:        dnd5ev1alpha1.Class_CLASS_CLERIC,
		Subclass:     dnd5ev1alpha1.Subclass_SUBCLASS_LIFE_DOMAIN,
		ClassChoices: classChoices,
	}); err != nil {
		return nil, rpcError(identity, "UpdateClass", err)
	}
	if _, err = client.UpdateBackground(ctx, &dnd5ev1alpha1.UpdateBackgroundRequest{
		DraftId:    draftID,
		Background: dnd5ev1alpha1.Background_BACKGROUND_HERMIT,
	}); err != nil {
		return nil, rpcError(identity, "UpdateBackground", err)
	}
	if _, err = client.UpdateAbilityScores(ctx, &dnd5ev1alpha1.UpdateAbilityScoresRequest{
		DraftId: draftID,
		ScoresInput: &dnd5ev1alpha1.UpdateAbilityScoresRequest_AbilityScores{
			AbilityScores: &dnd5ev1alpha1.AbilityScores{
				Strength: 14, Dexterity: 10, Constitution: 13,
				Intelligence: 8, Wisdom: 15, Charisma: 12,
			},
		},
	}); err != nil {
		return nil, rpcError(identity, "UpdateAbilityScores", err)
	}
	if _, err = client.GetDraft(ctx, &dnd5ev1alpha1.GetDraftRequest{DraftId: draftID}); err != nil {
		return nil, rpcError(identity, "GetDraft", err)
	}
	finalized, err := client.FinalizeDraft(ctx, &dnd5ev1alpha1.FinalizeDraftRequest{DraftId: draftID})
	if err != nil {
		return nil, rpcError(identity, "FinalizeDraft", err)
	}

	return &CreateSandboxClericOutput{CharacterID: finalized.GetCharacter().GetId()}, nil
}

// seedCleric resets the sandbox cleric identity and recreates its character.
//
// The sandbox had no character who could cast Guidance, so no seeded play
// could raise the question a free-roam check asks of its member
// (rpg-project#989). This is that character, made once through the same
// production RPCs the others use; what it is made OF is [CreateSandboxCleric].
// It holds no experience, like the bard.
func seedCleric(ctx context.Context, client CharacterRPC) error {
	identityCtx := authenticatedContext(ctx, clericIdentity)
	if err := deleteListedCharacters(identityCtx, client, clericIdentity); err != nil {
		return err
	}
	if _, err := CreateSandboxCleric(identityCtx, &CreateSandboxClericInput{
		Client:   client,
		Identity: clericIdentity,
		Name:     clericName,
	}); err != nil {
		return err
	}

	characterID, err := listExactlyOne(identityCtx, client, clericIdentity, clericName)
	if err != nil {
		return err
	}
	characterResponse, err := client.GetCharacter(identityCtx, &dnd5ev1alpha1.GetCharacterRequest{
		CharacterId: characterID,
	})
	if err != nil {
		return rpcError(clericIdentity, "GetCharacter", err)
	}

	// A cleric that finalized without Guidance looks like a working fixture
	// right up until nobody can cast the cantrip it exists for.
	character := characterResponse.GetCharacter()
	if !slices.Contains(character.GetKnownCantrips(), guidanceRef) {
		return fmt.Errorf("%s GetCharacter: finalized without Guidance among its known cantrips %v",
			clericIdentity, character.GetKnownCantrips())
	}

	fmt.Printf("sandboxseed: identity=%s character_id=%s wisdom=%d cantrips=%v spells=%v\n",
		clericIdentity,
		characterID,
		character.GetAbilityScores().GetWisdom(),
		character.GetKnownCantrips(),
		character.GetKnownSpells(),
	)
	return nil
}
