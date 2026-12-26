// Package character handles the gRPC service interface for character management
package character

import (
	"context"
	"errors"
	"sort"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/KirkDiggler/rpg-toolkit/rpgerr"
	toolkitchar "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/character"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/character/choices"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/shared"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/weapons"

	dnd5ev1alpha1 "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/v1alpha1"
	"github.com/KirkDiggler/rpg-api/internal/apierr"
	"github.com/KirkDiggler/rpg-api/internal/auth"
	customizationconverter "github.com/KirkDiggler/rpg-api/internal/converters/customization"
	"github.com/KirkDiggler/rpg-api/internal/handlers/dnd5e/sdkerr"
	"github.com/KirkDiggler/rpg-api/internal/orchestrators/character"
)

const (
	draftNotFoundMessage       = "draft not found"
	errConvertCharacterToProto = "failed to convert character to proto"
	errCharacterRequired       = "character is required"
	errArmorClassNotProjected  = "armour class was not projected"
)

// HandlerConfig holds dependencies for the handler
type HandlerConfig struct {
	CharacterService character.Service

	// Sessions is the toolkit session SDK, which owns advancement.
	//
	// REQUIRED. Design R6.1, from Kirk's ruling: "we added the session package
	// to act as the SDK to the API. So we should not need an orchestrator in
	// API anymore and our level up should be contained in our session
	// package." A nil one would mean a handler that can serve every other RPC
	// and answers the two advancement ones with a panic, which is a worse
	// failure than refusing to build.
	Sessions Sessions

	// Preferences writes character configuration for SetPreference
	// (rpg-project#753 R2). Optional for tests that build HandlerConfig
	// directly; production and the integration harness pass the session
	// orchestrator's. Without it SetPreference fails closed (Unimplemented).
	Preferences Preferences
}

// Validate ensures all required dependencies are present
func (c *HandlerConfig) Validate() error {
	if c.CharacterService == nil {
		return apierr.InvalidArgument("character service is required")
	}
	if c.Sessions == nil {
		return apierr.InvalidArgument("session SDK is required")
	}
	return nil
}

// Handler implements the D&D 5e gRPC service
type Handler struct {
	dnd5ev1alpha1.UnimplementedCharacterServiceServer
	characterService character.Service
	sessions         Sessions
	preferences      Preferences
}

// NewHandler creates a new handler with the given configuration
func NewHandler(cfg *HandlerConfig) (*Handler, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	return &Handler{
		characterService: cfg.CharacterService,
		sessions:         cfg.Sessions,
		preferences:      cfg.Preferences,
	}, nil
}

// CreateDraft creates a new character draft
func (h *Handler) CreateDraft(
	ctx context.Context,
	req *dnd5ev1alpha1.CreateDraftRequest,
) (*dnd5ev1alpha1.CreateDraftResponse, error) {
	// Get authenticated player ID from context
	playerID := auth.GetPlayerID(ctx)
	if playerID == "" {
		return nil, status.Error(codes.Unauthenticated, "player not authenticated")
	}

	// Create input for orchestrator
	input := &character.CreateDraftInput{
		PlayerID:  playerID,
		SessionID: req.SessionId,
	}

	// Call orchestrator
	output, err := h.characterService.CreateDraft(ctx, input)
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}

	// Convert toolkit DraftData to proto CharacterDraft
	protoDraft := convertDraftDataToProto(output.Draft)

	return &dnd5ev1alpha1.CreateDraftResponse{
		Draft: protoDraft,
	}, nil
}

// GetDraft retrieves a character draft
func (h *Handler) GetDraft(
	ctx context.Context,
	req *dnd5ev1alpha1.GetDraftRequest,
) (*dnd5ev1alpha1.GetDraftResponse, error) {
	if req == nil {
		return nil, apierr.InvalidArgument("request is required")
	}
	if req.DraftId == "" {
		return nil, apierr.InvalidArgument("draft_id is required")
	}

	// Call orchestrator
	output, err := h.characterService.GetDraft(ctx, &character.GetDraftInput{
		DraftID: req.DraftId,
	})
	if err != nil {
		if apierr.IsNotFound(err) {
			return nil, status.Error(codes.NotFound, draftNotFoundMessage)
		}
		return nil, status.Error(codes.Internal, err.Error())
	}

	// Convert toolkit draft data, including nested Appearance, to proto.
	protoDraft := convertDraftDataToProto(output.Draft.Data)

	// Run validation to populate the validation field
	validationOutput, err := h.characterService.ValidateDraft(ctx, &character.ValidateDraftInput{
		DraftID: req.DraftId,
	})
	if err == nil && validationOutput != nil {
		// Convert toolkit validation to proto format
		protoDraft.Validation = convertValidationResultToProto(validationOutput.Validation, validationOutput.Progress)
	}

	// Convert result to proto
	return &dnd5ev1alpha1.GetDraftResponse{
		Draft: protoDraft,
	}, nil
}

// ListDrafts lists character drafts
func (h *Handler) ListDrafts(
	ctx context.Context,
	req *dnd5ev1alpha1.ListDraftsRequest,
) (*dnd5ev1alpha1.ListDraftsResponse, error) {
	// Get authenticated player ID from context
	playerID := auth.GetPlayerID(ctx)
	if playerID == "" {
		return nil, status.Error(codes.Unauthenticated, "player not authenticated")
	}

	// Build input for orchestrator
	input := &character.ListDraftsInput{
		PlayerID:  playerID,
		SessionID: req.GetSessionId(),
		PageSize:  int(req.GetPageSize()),
		PageToken: req.GetPageToken(),
	}

	// Call orchestrator
	output, err := h.characterService.ListDrafts(ctx, input)
	if err != nil {
		return nil, status.Error(codes.Internal, err.Error())
	}

	// Convert toolkit DraftData to proto CharacterDraft
	protoDrafts := make([]*dnd5ev1alpha1.CharacterDraft, 0, len(output.Drafts))
	for _, draftData := range output.Drafts {
		protoDrafts = append(protoDrafts, convertDraftDataToProto(draftData))
	}

	return &dnd5ev1alpha1.ListDraftsResponse{
		Drafts:        protoDrafts,
		NextPageToken: output.NextPageToken,
	}, nil
}

// DeleteDraft deletes a character draft
func (h *Handler) DeleteDraft(
	_ context.Context,
	_ *dnd5ev1alpha1.DeleteDraftRequest,
) (*dnd5ev1alpha1.DeleteDraftResponse, error) {
	return nil, apierr.Unimplemented("DeleteDraft not implemented")
}

// UpdateName updates the name of a character draft
func (h *Handler) UpdateName(
	ctx context.Context,
	req *dnd5ev1alpha1.UpdateNameRequest,
) (*dnd5ev1alpha1.UpdateNameResponse, error) {
	if req == nil {
		return nil, apierr.InvalidArgument("request is required")
	}
	if req.DraftId == "" {
		return nil, apierr.InvalidArgument("draft_id is required")
	}
	if req.Name == "" {
		return nil, apierr.InvalidArgument("name is required")
	}

	// Call orchestrator
	result, err := h.characterService.SetName(ctx, &character.SetNameInput{
		DraftID: req.DraftId,
		Name:    req.Name,
	})
	if err != nil {
		return nil, err
	}

	// Convert result to proto
	return &dnd5ev1alpha1.UpdateNameResponse{
		Draft: convertDraftDataToProto(result.Draft),
	}, nil
}

// UpdateRace updates the race of a character draft
func (h *Handler) UpdateRace(
	ctx context.Context,
	req *dnd5ev1alpha1.UpdateRaceRequest,
) (*dnd5ev1alpha1.UpdateRaceResponse, error) {
	if req == nil {
		return nil, apierr.InvalidArgument("request is required")
	}
	if req.DraftId == "" {
		return nil, apierr.InvalidArgument("draft_id is required")
	}

	// Convert proto choices to toolkit format
	var raceChoices toolkitchar.RaceChoices
	if len(req.RaceChoices) > 0 {
		for _, choice := range req.RaceChoices {
			switch choice.Category {
			case dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_LANGUAGES:
				if langs := choice.GetLanguages(); langs != nil {
					for _, lang := range langs.Languages {
						raceChoices.Languages = append(raceChoices.Languages, convertProtoLanguageToToolkit(lang))
					}
				}
			case dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_SKILLS:
				if skills := choice.GetSkills(); skills != nil {
					for _, skill := range skills.Skills {
						raceChoices.Skills = append(raceChoices.Skills, convertProtoSkillToToolkit(skill))
					}
				}
			// A race grants CANTRIPS and no leveled spells (RaceChoices holds
			// only Cantrips), so both wire categories land in the one field
			// the toolkit offers. This dropped every selection before, the
			// same fail-quiet the class arm had.
			case dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_CANTRIPS,
				dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_SPELLS:
				if spellSelection := choice.GetSpells(); spellSelection != nil {
					raceChoices.Cantrips = append(raceChoices.Cantrips, selectedSpells(spellSelection)...)
				}
			case dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_TOOLS:
				if tools := choice.GetTools(); tools != nil {
					for _, tool := range tools.Tools {
						if toolID := convertProtoToolToToolkit(tool); toolID != "" {
							raceChoices.Tools = append(raceChoices.Tools, toolID)
						}
					}
				}
			}
		}
	}

	// Call orchestrator
	result, err := h.characterService.SetRace(ctx, &character.SetRaceInput{
		DraftID: req.DraftId,
		Input: &toolkitchar.SetRaceInput{
			RaceID:    convertProtoRaceToToolkit(req.Race),
			SubraceID: convertProtoSubraceToToolkit(req.Subrace),
			Choices:   raceChoices,
		},
	})
	if err != nil {
		return nil, err
	}

	// Convert result to proto
	return &dnd5ev1alpha1.UpdateRaceResponse{
		Draft: convertDraftDataToProto(result.Draft),
	}, nil
}

// UpdateClass updates the class of a character draft
func (h *Handler) UpdateClass(
	ctx context.Context,
	req *dnd5ev1alpha1.UpdateClassRequest,
) (*dnd5ev1alpha1.UpdateClassResponse, error) {
	if req == nil {
		return nil, apierr.InvalidArgument("request is required")
	}
	if req.DraftId == "" {
		return nil, apierr.InvalidArgument("draft_id is required")
	}

	// Convert proto choices to toolkit format
	var classChoices toolkitchar.ClassChoices
	var baseSkillID, baseCantripID choices.ChoiceID
	if reqs := choices.GetClassRequirements(convertProtoClassToToolkit(req.Class)); reqs != nil && reqs.Skills != nil {
		baseSkillID = reqs.Skills.ID
	}
	if reqs := choices.GetClassRequirements(convertProtoClassToToolkit(req.Class)); reqs != nil && reqs.Cantrips != nil {
		baseCantripID = reqs.Cantrips.ID
	}
	if len(req.ClassChoices) > 0 {
		for _, choice := range req.ClassChoices {
			if choice == nil {
				continue
			}
			if choice.Category == dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_CANTRIPS &&
				choice.ChoiceId != "" && choices.ChoiceID(choice.ChoiceId) != baseCantripID {
				classChoices.SubclassChoices = append(classChoices.SubclassChoices, choices.Submission{
					ChoiceID: choices.ChoiceID(choice.ChoiceId), Source: shared.SourceSubclass,
					Category: shared.ChoiceCantrips, Values: selectedSpells(choice.GetSpells()),
				})
				continue
			}
			// Requirement identity separates subclass answers from the base
			// class pick. Toolkit validates IDs, values, counts, and grants.
			if choice.Category == dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_LANGUAGES ||
				(choice.Category == dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_SKILLS && choice.ChoiceId != "" &&
					choices.ChoiceID(choice.ChoiceId) != baseSkillID) {
				sub := choices.Submission{ChoiceID: choices.ChoiceID(choice.ChoiceId), Source: shared.SourceSubclass}
				if choice.Category == dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_SKILLS {
					sub.Category = shared.ChoiceSkills
					for _, skill := range choice.GetSkills().GetSkills() {
						sub.Values = append(sub.Values, convertProtoSkillToToolkit(skill))
					}
				} else {
					sub.Category = shared.ChoiceLanguages
					for _, language := range choice.GetLanguages().GetLanguages() {
						sub.Values = append(sub.Values, convertProtoLanguageToToolkit(language))
					}
				}
				classChoices.SubclassChoices = append(classChoices.SubclassChoices, sub)
				continue
			}
			switch choice.Category {
			case dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_SKILLS:
				if skills := choice.GetSkills(); skills != nil {
					for _, skill := range skills.Skills {
						classChoices.Skills = append(classChoices.Skills, convertProtoSkillToToolkit(skill))
					}
				}
			case dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_FIGHTING_STYLE:
				if fs := choice.GetFightingStyle(); fs != nil && fs.Style != dnd5ev1alpha1.FightingStyle_FIGHTING_STYLE_UNSPECIFIED {
					classChoices.FightingStyle = convertProtoFightingStyleToToolkit(fs.Style)
				}
			// Cantrips and leveled spells are SEPARATE CATEGORIES on the
			// wire, and both arms keep what they are given. They used to
			// share one arm that kept nothing -- the loop read the enum
			// list and dropped every entry -- so a bard finalized with no
			// cantrips and nothing said why. The toolkit is the authority
			// on which spells are legal (its compiler refuses an unknown
			// id), so these arms validate nothing about spells; they only
			// translate the wire's canonical refs into the bare ids the
			// choice vocabulary speaks (rpg-project#405 R8).
			case dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_CANTRIPS:
				if spellList := choice.GetSpells(); spellList != nil {
					classChoices.Cantrips = append(classChoices.Cantrips, selectedSpells(spellList)...)
				}
			case dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_SPELLS:
				if spellList := choice.GetSpells(); spellList != nil {
					classChoices.Spells = append(classChoices.Spells, selectedSpells(spellList)...)
				}
			case dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_EQUIPMENT:
				if equipment := choice.GetEquipment(); equipment != nil {
					// Build equipment choice selection with ChoiceID, OptionID, and CategorySelections
					selection := toolkitchar.EquipmentChoiceSelection{
						ChoiceID: choices.ChoiceID(choice.ChoiceId),
						OptionID: choice.OptionId,
					}

					// If there are equipment items, these are the category selections
					// (specific items chosen from "any simple weapon" style choices)
					if len(equipment.Items) > 0 {
						categorySelections := make([]shared.EquipmentID, 0, len(equipment.Items))
						for _, item := range equipment.Items {
							var itemID string

							// Extract the ID based on the equipment type
							switch eq := item.Equipment.(type) {
							case *dnd5ev1alpha1.EquipmentSelectionItem_Weapon:
								itemID = convertProtoWeaponToToolkit(eq.Weapon)
							case *dnd5ev1alpha1.EquipmentSelectionItem_Armor:
								itemID = convertProtoArmorToToolkit(eq.Armor)
							case *dnd5ev1alpha1.EquipmentSelectionItem_Tool:
								itemID = convertProtoToolToToolkit(eq.Tool)
							case *dnd5ev1alpha1.EquipmentSelectionItem_OtherEquipmentId:
								itemID = eq.OtherEquipmentId
							}

							if itemID != "" {
								categorySelections = append(categorySelections, itemID)
							}
						}
						selection.CategorySelections = categorySelections
					}

					classChoices.Equipment = append(classChoices.Equipment, selection)
				}
			case dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_TOOLS:
				if tools := choice.GetTools(); tools != nil {
					for _, tool := range tools.Tools {
						if toolID := convertProtoToolToToolkit(tool); toolID != "" {
							classChoices.Tools = append(classChoices.Tools, toolID)
						}
					}
				}
			case dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_EXPERTISE:
				if expertise := choice.GetExpertise(); expertise != nil {
					for _, skill := range expertise.Skills {
						if skill == dnd5ev1alpha1.Skill_SKILL_UNSPECIFIED {
							continue
						}
						classChoices.Expertise = append(classChoices.Expertise, convertProtoSkillToToolkit(skill))
					}
					// TODO: Add tool expertise support when needed (Bard can choose tool expertise)
				}
			}
		}
	}

	// Call orchestrator
	result, err := h.characterService.SetClass(ctx, &character.SetClassInput{
		DraftID: req.DraftId,
		Input: &toolkitchar.SetClassInput{
			ClassID:    convertProtoClassToToolkit(req.Class),
			SubclassID: convertProtoSubclassToToolkit(req.Subclass),
			Choices:    classChoices,
		},
	})
	if err != nil {
		return nil, err
	}

	// Convert result to proto
	return &dnd5ev1alpha1.UpdateClassResponse{
		Draft: convertDraftDataToProto(result.Draft),
	}, nil
}

// UpdateBackground updates the background of a character draft
func (h *Handler) UpdateBackground(
	ctx context.Context,
	req *dnd5ev1alpha1.UpdateBackgroundRequest,
) (*dnd5ev1alpha1.UpdateBackgroundResponse, error) {
	if req == nil {
		return nil, apierr.InvalidArgument("request is required")
	}
	if req.DraftId == "" {
		return nil, apierr.InvalidArgument("draft_id is required")
	}

	// Convert proto choices to toolkit format
	var bgChoices toolkitchar.BackgroundChoices
	if len(req.BackgroundChoices) > 0 {
		for _, choice := range req.BackgroundChoices {
			switch choice.Category {
			case dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_LANGUAGES:
				if langs := choice.GetLanguages(); langs != nil {
					for _, lang := range langs.Languages {
						bgChoices.Languages = append(bgChoices.Languages, convertProtoLanguageToToolkit(lang))
					}
				}
			case dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_EQUIPMENT:
				if equipment := choice.GetEquipment(); equipment != nil {
					// Build equipment choice selection with ChoiceID, OptionID, and CategorySelections
					selection := toolkitchar.EquipmentChoiceSelection{
						ChoiceID: choices.ChoiceID(choice.ChoiceId),
						OptionID: choice.OptionId,
					}

					// If there are equipment items, these are the category selections
					// (specific items chosen from "any simple weapon" style choices)
					if len(equipment.Items) > 0 {
						categorySelections := make([]shared.EquipmentID, 0, len(equipment.Items))
						for _, item := range equipment.Items {
							var itemID string

							// Extract the ID based on the equipment type
							switch eq := item.Equipment.(type) {
							case *dnd5ev1alpha1.EquipmentSelectionItem_Weapon:
								itemID = convertProtoWeaponToToolkit(eq.Weapon)
							case *dnd5ev1alpha1.EquipmentSelectionItem_Armor:
								itemID = convertProtoArmorToToolkit(eq.Armor)
							case *dnd5ev1alpha1.EquipmentSelectionItem_Tool:
								itemID = convertProtoToolToToolkit(eq.Tool)
							case *dnd5ev1alpha1.EquipmentSelectionItem_OtherEquipmentId:
								itemID = eq.OtherEquipmentId
							}

							if itemID != "" {
								categorySelections = append(categorySelections, itemID)
							}
						}
						selection.CategorySelections = categorySelections
					}

					bgChoices.Equipment = append(bgChoices.Equipment, selection)
				}
			case dnd5ev1alpha1.ChoiceCategory_CHOICE_CATEGORY_TOOLS:
				if tools := choice.GetTools(); tools != nil {
					for _, tool := range tools.Tools {
						if toolID := convertProtoToolToToolkit(tool); toolID != "" {
							bgChoices.Tools = append(bgChoices.Tools, toolID)
						}
					}
				}
			}
		}
	}

	// Call orchestrator
	result, err := h.characterService.SetBackground(ctx, &character.SetBackgroundInput{
		DraftID: req.DraftId,
		Input: &toolkitchar.SetBackgroundInput{
			BackgroundID: convertProtoBackgroundToToolkit(req.Background),
			Choices:      bgChoices,
		},
	})
	if err != nil {
		return nil, err
	}

	// Convert result to proto
	return &dnd5ev1alpha1.UpdateBackgroundResponse{
		Draft: convertDraftDataToProto(result.Draft),
	}, nil
}

// UpdateAbilityScores updates the ability scores of a character draft
func (h *Handler) UpdateAbilityScores(
	ctx context.Context,
	req *dnd5ev1alpha1.UpdateAbilityScoresRequest,
) (*dnd5ev1alpha1.UpdateAbilityScoresResponse, error) {
	if req == nil {
		return nil, apierr.InvalidArgument("request is required")
	}
	if req.DraftId == "" {
		return nil, apierr.InvalidArgument("draft_id is required")
	}
	// Handle the oneof scores_input field
	var scores shared.AbilityScores
	var method string

	switch scoresInput := req.GetScoresInput().(type) {
	case *dnd5ev1alpha1.UpdateAbilityScoresRequest_AbilityScores:
		if scoresInput.AbilityScores == nil {
			return nil, apierr.InvalidArgument("ability_scores is required")
		}
		scores = convertProtoAbilityScoresToToolkit(scoresInput.AbilityScores)
		method = "manual"
	case *dnd5ev1alpha1.UpdateAbilityScoresRequest_RollAssignments:
		if scoresInput.RollAssignments == nil {
			return nil, apierr.InvalidArgument("roll_assignments is required")
		}
		// Convert roll assignments to a map for the orchestrator
		rollAssignments := convertRollAssignmentsToMap(scoresInput.RollAssignments)

		// Call orchestrator with roll assignments - it will handle dice service lookup
		result, err := h.characterService.SetAbilityScoresFromRolls(ctx, &character.SetAbilityScoresFromRollsInput{
			DraftID:         req.DraftId,
			RollAssignments: rollAssignments,
		})
		if err != nil {
			return nil, err
		}

		// Convert result to proto
		return &dnd5ev1alpha1.UpdateAbilityScoresResponse{
			Draft: convertDraftDataToProto(result.Draft),
		}, nil
	default:
		return nil, apierr.InvalidArgument("scores_input is required")
	}

	// Call orchestrator
	result, err := h.characterService.SetAbilityScores(ctx, &character.SetAbilityScoresInput{
		DraftID: req.DraftId,
		Input: &toolkitchar.SetAbilityScoresInput{
			Scores: scores,
			Method: method,
		},
	})
	if err != nil {
		return nil, err
	}

	// Convert result to proto
	return &dnd5ev1alpha1.UpdateAbilityScoresResponse{
		Draft: convertDraftDataToProto(result.Draft),
	}, nil
}

// UpdateSkills updates the skills of a character draft
func (h *Handler) UpdateSkills(
	_ context.Context,
	_ *dnd5ev1alpha1.UpdateSkillsRequest,
) (*dnd5ev1alpha1.UpdateSkillsResponse, error) {
	return nil, apierr.Unimplemented("UpdateSkills not implemented")
}

// ValidateDraft validates a character draft
func (h *Handler) ValidateDraft(
	_ context.Context,
	_ *dnd5ev1alpha1.ValidateDraftRequest,
) (*dnd5ev1alpha1.ValidateDraftResponse, error) {
	return nil, apierr.Unimplemented("ValidateDraft not implemented")
}

// GetDraftPreview gets a preview of what the character would look like if finalized
func (h *Handler) GetDraftPreview(
	_ context.Context,
	_ *dnd5ev1alpha1.GetDraftPreviewRequest,
) (*dnd5ev1alpha1.GetDraftPreviewResponse, error) {
	return nil, apierr.Unimplemented("GetDraftPreview not implemented")
}

// FinalizeDraft finalizes a character draft
func (h *Handler) FinalizeDraft(
	ctx context.Context,
	req *dnd5ev1alpha1.FinalizeDraftRequest,
) (*dnd5ev1alpha1.FinalizeDraftResponse, error) {
	if req == nil || req.DraftId == "" {
		return nil, apierr.InvalidArgument("draft ID is required")
	}

	// Call orchestrator to finalize the draft
	output, err := h.characterService.FinalizeDraft(ctx, &character.FinalizeDraftInput{
		DraftID: req.DraftId,
	})
	if err != nil {
		return nil, err
	}

	// Convert toolkit character to proto
	protoChar, err := convertCharacterToProto(output.Character, output.ArmorClass, output.Statuses)
	if err != nil {
		return nil, apierr.WrapWithCode(err, apierr.CodeInternal, errConvertCharacterToProto)
	}
	return &dnd5ev1alpha1.FinalizeDraftResponse{
		Character: protoChar,
	}, nil
}

// GetCharacter retrieves a character
func (h *Handler) GetCharacter(
	ctx context.Context,
	req *dnd5ev1alpha1.GetCharacterRequest,
) (*dnd5ev1alpha1.GetCharacterResponse, error) {
	// Validate request
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}
	if req.CharacterId == "" {
		return nil, status.Error(codes.InvalidArgument, "character_id is required")
	}

	// Get character from orchestrator
	result, err := h.characterService.GetCharacter(ctx, &character.GetCharacterInput{
		CharacterID: req.CharacterId,
	})
	if err != nil {
		if apierr.IsNotFound(err) {
			return nil, status.Error(codes.NotFound, "character not found")
		}
		if apierr.IsInvalidArgument(err) {
			return nil, status.Error(codes.InvalidArgument, err.Error())
		}
		return nil, status.Error(codes.Internal, "failed to get character")
	}

	// Convert character data, including nested Appearance, to proto, with
	// the armour class the orchestrator folded at this read.
	protoCharacter, err := ConvertCharacterDataToProto(&CharacterProtoInput{
		Data:       result.Character.Data,
		ArmorClass: result.ArmorClass,
		Statuses:   result.Statuses,
	})
	if err != nil {
		return nil, status.Error(codes.Internal, "failed to get character")
	}

	return &dnd5ev1alpha1.GetCharacterResponse{
		Character: protoCharacter,
	}, nil
}

// ListCharacters lists characters
func (h *Handler) ListCharacters(
	ctx context.Context,
	req *dnd5ev1alpha1.ListCharactersRequest,
) (*dnd5ev1alpha1.ListCharactersResponse, error) {
	// Get authenticated player ID from context
	playerID := auth.GetPlayerID(ctx)
	if playerID == "" {
		return nil, status.Error(codes.Unauthenticated, "player not authenticated")
	}

	// Build input for orchestrator
	input := &character.ListCharactersInput{
		PlayerID:  playerID,
		SessionID: req.GetSessionId(),
		PageSize:  int(req.GetPageSize()),
		PageToken: req.GetPageToken(),
	}

	// Call orchestrator
	output, err := h.characterService.ListCharacters(ctx, input)
	if err != nil {
		return nil, listCharactersRPCError(err)
	}

	// Convert character entities to proto Character. Each armour class is the
	// orchestrator's fold for that character; the list is whole or it fails,
	// never a row with a missing or invented armour class (#538 R11).
	protoCharacters := make([]*dnd5ev1alpha1.Character, 0, len(output.Characters))
	for _, charEntity := range output.Characters {
		if charEntity == nil || charEntity.Data == nil {
			return nil, listCharactersRPCError(errors.New(errCharacterRequired))
		}
		protoChar, convErr := ConvertCharacterDataToProto(&CharacterProtoInput{
			Data:       charEntity.Data,
			ArmorClass: output.ArmorClasses[charEntity.Data.ID],
			Statuses:   output.Statuses[charEntity.Data.ID],
		})
		if convErr != nil {
			return nil, listCharactersRPCError(convErr)
		}
		protoCharacters = append(protoCharacters, protoChar)
	}

	return &dnd5ev1alpha1.ListCharactersResponse{
		Characters:    protoCharacters,
		NextPageToken: output.NextPageToken,
		TotalSize:     int32(output.TotalSize),
	}, nil
}

// DeleteCharacter deletes a character
func (h *Handler) DeleteCharacter(
	ctx context.Context,
	req *dnd5ev1alpha1.DeleteCharacterRequest,
) (*dnd5ev1alpha1.DeleteCharacterResponse, error) {
	// Validate request
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}
	if req.CharacterId == "" {
		return nil, status.Error(codes.InvalidArgument, "character_id is required")
	}

	// Call orchestrator
	_, err := h.characterService.DeleteCharacter(ctx, &character.DeleteCharacterInput{
		CharacterID: req.CharacterId,
	})
	if err != nil {
		// Convert orchestrator errors to gRPC status
		if apierr.IsNotFound(err) {
			return nil, status.Error(codes.NotFound, "character not found")
		}
		if apierr.IsInvalidArgument(err) {
			return nil, status.Error(codes.InvalidArgument, err.Error())
		}
		return nil, status.Error(codes.Internal, "failed to delete character")
	}

	return &dnd5ev1alpha1.DeleteCharacterResponse{}, nil
}

// ListRaces lists available races
func (h *Handler) ListRaces(
	ctx context.Context,
	_ *dnd5ev1alpha1.ListRacesRequest,
) (*dnd5ev1alpha1.ListRacesResponse, error) {
	// Call orchestrator
	result, err := h.characterService.ListRaces(ctx, &character.ListRacesInput{})
	if err != nil {
		return nil, err
	}

	// Convert toolkit Data to proto
	races := make([]*dnd5ev1alpha1.RaceInfo, 0, len(result.Races))
	for _, raceData := range result.Races {
		races = append(races, convertRaceDataToProto(raceData))
	}

	return &dnd5ev1alpha1.ListRacesResponse{
		Races:     races,
		TotalSize: int32(len(races)),
	}, nil
}

// ListClasses lists available classes
func (h *Handler) ListClasses(
	ctx context.Context,
	_ *dnd5ev1alpha1.ListClassesRequest,
) (*dnd5ev1alpha1.ListClassesResponse, error) {
	// Call orchestrator
	result, err := h.characterService.ListClasses(ctx, &character.ListClassesInput{})
	if err != nil {
		return nil, err
	}

	// Convert toolkit Data to proto
	classes := make([]*dnd5ev1alpha1.ClassInfo, 0, len(result.Classes))
	for _, classData := range result.Classes {
		classes = append(classes, convertClassDataToProto(classData))
	}

	return &dnd5ev1alpha1.ListClassesResponse{
		Classes:   classes,
		TotalSize: int32(len(classes)),
	}, nil
}

// ListBackgrounds lists available backgrounds
func (h *Handler) ListBackgrounds(
	ctx context.Context,
	_ *dnd5ev1alpha1.ListBackgroundsRequest,
) (*dnd5ev1alpha1.ListBackgroundsResponse, error) {
	// Call orchestrator
	result, err := h.characterService.ListBackgrounds(ctx, &character.ListBackgroundsInput{})
	if err != nil {
		return nil, err
	}

	// Convert toolkit Data to proto
	backgrounds := make([]*dnd5ev1alpha1.BackgroundInfo, 0, len(result.Backgrounds))
	for _, bgData := range result.Backgrounds {
		backgrounds = append(backgrounds, convertBackgroundDataToProto(bgData))
	}

	return &dnd5ev1alpha1.ListBackgroundsResponse{
		Backgrounds: backgrounds,
		TotalSize:   int32(len(backgrounds)),
	}, nil
}

// GetRaceDetails returns detailed information about a specific race
func (h *Handler) GetRaceDetails(
	_ context.Context,
	_ *dnd5ev1alpha1.GetRaceDetailsRequest,
) (*dnd5ev1alpha1.GetRaceDetailsResponse, error) {
	return nil, status.Error(codes.Unimplemented, "not implemented")
}

// GetClassDetails returns detailed information about a specific class
func (h *Handler) GetClassDetails(
	ctx context.Context,
	req *dnd5ev1alpha1.GetClassDetailsRequest,
) (*dnd5ev1alpha1.GetClassDetailsResponse, error) {
	if req.GetClassId() == "" {
		return nil, status.Error(codes.InvalidArgument, "class_id is required")
	}
	result, err := h.characterService.ListClasses(ctx, &character.ListClassesInput{})
	if err != nil {
		return nil, err
	}
	for _, data := range result.Classes {
		if data.ID == req.GetClassId() {
			return &dnd5ev1alpha1.GetClassDetailsResponse{Class: convertClassDataToProto(data)}, nil
		}
	}
	return nil, status.Error(codes.NotFound, "class not found")
}

// GetBackgroundDetails returns detailed information about a specific background
func (h *Handler) GetBackgroundDetails(
	_ context.Context,
	_ *dnd5ev1alpha1.GetBackgroundDetailsRequest,
) (*dnd5ev1alpha1.GetBackgroundDetailsResponse, error) {
	return nil, status.Error(codes.Unimplemented, "not implemented")
}

// GetFeature returns detailed information about a specific feature
func (h *Handler) GetFeature(
	_ context.Context,
	_ *dnd5ev1alpha1.GetFeatureRequest,
) (*dnd5ev1alpha1.GetFeatureResponse, error) {
	return nil, status.Error(codes.Unimplemented, "not implemented")
}

// RollAbilityScores rolls ability scores for character creation
func (h *Handler) RollAbilityScores(
	_ context.Context,
	_ *dnd5ev1alpha1.RollAbilityScoresRequest,
) (*dnd5ev1alpha1.RollAbilityScoresResponse, error) {
	return nil, apierr.Unimplemented("RollAbilityScores not implemented")
}

// ListEquipmentByType lists equipment by type
func (h *Handler) ListEquipmentByType(
	_ context.Context,
	req *dnd5ev1alpha1.ListEquipmentByTypeRequest,
) (*dnd5ev1alpha1.ListEquipmentByTypeResponse, error) {
	// Handle different weapon type requests using the toolkit
	var allWeapons []weapons.Weapon

	//TODO: handler should not interact with toolkit, this belongs in the orchestrator

	switch req.EquipmentType {
	case dnd5ev1alpha1.EquipmentType_EQUIPMENT_TYPE_SIMPLE_MELEE_WEAPON:
		// Get simple melee weapons
		for _, w := range weapons.GetSimpleWeapons() {
			if w.IsMelee() {
				allWeapons = append(allWeapons, w)
			}
		}
	case dnd5ev1alpha1.EquipmentType_EQUIPMENT_TYPE_SIMPLE_RANGED_WEAPON:
		// Get simple ranged weapons
		for _, w := range weapons.GetSimpleWeapons() {
			if w.IsRanged() {
				allWeapons = append(allWeapons, w)
			}
		}
	case dnd5ev1alpha1.EquipmentType_EQUIPMENT_TYPE_MARTIAL_MELEE_WEAPON:
		// Get martial melee weapons
		for _, w := range weapons.GetMartialWeapons() {
			if w.IsMelee() {
				allWeapons = append(allWeapons, w)
			}
		}
	case dnd5ev1alpha1.EquipmentType_EQUIPMENT_TYPE_MARTIAL_RANGED_WEAPON:
		// Get martial ranged weapons
		for _, w := range weapons.GetMartialWeapons() {
			if w.IsRanged() {
				allWeapons = append(allWeapons, w)
			}
		}
	default:
		// For other equipment types, return empty for now
		// TODO: Implement armor, tools, and other equipment types when toolkit supports them
		return &dnd5ev1alpha1.ListEquipmentByTypeResponse{
			Equipment: []*dnd5ev1alpha1.Equipment{},
			TotalSize: 0,
		}, nil
	}

	// Sort weapons by name for consistent results
	sort.Slice(allWeapons, func(i, j int) bool {
		return allWeapons[i].Name < allWeapons[j].Name
	})

	// Convert weapons to proto equipment
	equipment := make([]*dnd5ev1alpha1.Equipment, 0, len(allWeapons))
	for _, weapon := range allWeapons {
		weaponCopy := weapon // Create a copy to avoid pointer issues
		equipment = append(equipment, ConvertEquipmentToProto(&weaponCopy))
	}

	return &dnd5ev1alpha1.ListEquipmentByTypeResponse{
		Equipment: equipment,
		TotalSize: int32(len(equipment)),
	}, nil
}

// ListSpellsByLevel lists spells by level
func (h *Handler) ListSpellsByLevel(
	ctx context.Context,
	req *dnd5ev1alpha1.ListSpellsByLevelRequest,
) (*dnd5ev1alpha1.ListSpellsByLevelResponse, error) {
	if req == nil {
		return nil, apierr.InvalidArgument("request is required")
	}

	// Call the orchestrator
	result, err := h.characterService.ListSpellsByLevel(ctx, &character.ListSpellsByLevelInput{
		Level:    int(req.Level),
		PageSize: int(req.PageSize),
		// TODO: Convert class filter when needed
	})
	if err != nil {
		return nil, apierr.ToGRPCError(err)
	}

	// Convert to proto format
	protoSpells := make([]*dnd5ev1alpha1.SpellInfo, 0, len(result.Spells))
	for _, spell := range result.Spells {
		// Convert the orchestrator SpellInfo to proto SpellInfo
		protoSpell := &dnd5ev1alpha1.SpellInfo{
			SpellRef:          spell.Ref,
			NotYetImplemented: spell.NotYetImplemented,
			SpellId:           convertSpellToProtoEnum(spell.ID),
			Name:              spell.Name,
			Description:       spell.Description,
			Level:             int32(spell.Level),
		}
		protoSpells = append(protoSpells, protoSpell)
	}

	return &dnd5ev1alpha1.ListSpellsByLevelResponse{
		Spells:    protoSpells,
		TotalSize: int32(result.Total),
		// TODO: Implement pagination tokens if needed
	}, nil
}

// GetCharacterInventory gets character inventory
func (h *Handler) GetCharacterInventory(
	ctx context.Context,
	req *dnd5ev1alpha1.GetCharacterInventoryRequest,
) (*dnd5ev1alpha1.GetCharacterInventoryResponse, error) {
	// Validate request
	if req.CharacterId == "" {
		return nil, apierr.InvalidArgument("character_id is required")
	}

	// Get character data - equipment slots are part of character data
	// Inventory carries no armour class, so it reads the unfolded record.
	charResult, err := h.characterService.GetCharacterRecord(ctx, &character.GetCharacterRecordInput{
		CharacterID: req.CharacterId,
	})
	if err != nil {
		return nil, err
	}

	// Convert character inventory from character data
	charData := charResult.Character.Data
	inventory := convertInventoryToProto(charData.Inventory)

	return &dnd5ev1alpha1.GetCharacterInventoryResponse{
		EquipmentSlots:     convertEquipmentSlotsToProto(charData.EquipmentSlots),
		Inventory:          inventory,
		AttunementSlotsMax: 3, // Standard D&D 5e attunement limit
	}, nil
}

// EquipItem equips an item
func (h *Handler) EquipItem(
	ctx context.Context,
	req *dnd5ev1alpha1.EquipItemRequest,
) (*dnd5ev1alpha1.EquipItemResponse, error) {
	// Validate request
	if req.CharacterId == "" {
		return nil, apierr.InvalidArgument("character_id is required")
	}
	if req.ItemId == "" {
		return nil, apierr.InvalidArgument("item_id is required")
	}
	if req.Slot == dnd5ev1alpha1.EquipmentSlot_EQUIPMENT_SLOT_UNSPECIFIED {
		return nil, apierr.InvalidArgument("slot is required")
	}

	// Convert slot enum to toolkit type
	slot, err := convertEquipmentSlotToToolkit(req.Slot)
	if err != nil {
		return nil, err
	}

	// Equip item via orchestrator
	equipResult, err := h.characterService.EquipItem(ctx, &character.EquipItemInput{
		CharacterID: req.CharacterId,
		ItemID:      req.ItemId,
		Slot:        slot,
	})
	if err != nil {
		return nil, equipVerbError(err)
	}
	if equipResult == nil || equipResult.Character == nil || equipResult.Character.Data == nil || equipResult.View == nil {
		return nil, equipmentRPCError(errors.New("equip item returned no persisted character"))
	}

	// Convert the orchestrator's actual persisted post-state. There is no
	// fallible repository read after the successful write.
	protoChar, err := ConvertCharacterDataToProto(&CharacterProtoInput{
		Data:       equipResult.Character.Data,
		ArmorClass: equipResult.ArmorClass,
		Statuses:   equipResult.View.Statuses,
	})
	if err != nil {
		return nil, equipmentRPCError(err)
	}
	// Build response
	response := &dnd5ev1alpha1.EquipItemResponse{
		Character: protoChar,
	}

	// Include previously equipped item if one was replaced
	if equipResult.PreviousItemID != "" {
		response.PreviouslyEquippedItem = &dnd5ev1alpha1.InventoryItem{
			ItemId:   equipResult.PreviousItemID,
			Quantity: 1,
		}
	}

	return response, nil
}

// UnequipItem unequips an item
func (h *Handler) UnequipItem(
	ctx context.Context,
	req *dnd5ev1alpha1.UnequipItemRequest,
) (*dnd5ev1alpha1.UnequipItemResponse, error) {
	// Validate request
	if req.CharacterId == "" {
		return nil, apierr.InvalidArgument("character_id is required")
	}
	if req.Slot == dnd5ev1alpha1.EquipmentSlot_EQUIPMENT_SLOT_UNSPECIFIED {
		return nil, apierr.InvalidArgument("slot is required")
	}

	// Convert slot enum to toolkit type
	slot, err := convertEquipmentSlotToToolkit(req.Slot)
	if err != nil {
		return nil, err
	}

	// Unequip item via orchestrator
	unequipResult, err := h.characterService.UnequipItem(ctx, &character.UnequipItemInput{
		CharacterID: req.CharacterId,
		Slot:        slot,
	})
	if err != nil {
		return nil, equipVerbError(err)
	}
	if unequipResult == nil || unequipResult.Character == nil || unequipResult.Character.Data == nil || unequipResult.View == nil {
		return nil, equipmentRPCError(errors.New("unequip item returned no persisted character"))
	}

	protoChar, err := ConvertCharacterDataToProto(&CharacterProtoInput{
		Data:       unequipResult.Character.Data,
		ArmorClass: unequipResult.ArmorClass,
		Statuses:   unequipResult.View.Statuses,
	})
	if err != nil {
		return nil, equipmentRPCError(err)
	}
	return &dnd5ev1alpha1.UnequipItemResponse{
		Character: protoChar,
	}, nil
}

// listCharactersRPCError keeps a coded error's own code and message -- the
// orchestrator's refusal names the character whose sheet could not be
// projected -- and turns anything uncoded into INTERNAL without echoing its
// cause as transport text.
func listCharactersRPCError(err error) error {
	var coded *apierr.Error
	if errors.As(err, &coded) {
		return apierr.ToGRPCError(err)
	}
	return apierr.ToGRPCError(apierr.WrapWithCode(err, apierr.CodeInternal, character.CharacterDataUnavailableMessage))
}

// equipVerbError translates what the equip path answered. A coded error is
// this service's own (a request field, a projection failure) and keeps
// equipmentRPCError's treatment; anything else came from the session SDK's
// Equip/Unequip verb and goes to the SDK's one translation table, so a
// refusal such as ErrNotYourTurn reaches the client as FAILED_PRECONDITION
// rather than INTERNAL (rpg-project#542).
func equipVerbError(err error) error {
	var coded *apierr.Error
	if errors.As(err, &coded) {
		return equipmentRPCError(err)
	}
	translated := sdkerr.StatusError(err)
	if status.Code(translated) == codes.Internal {
		// Not a refusal the caller can act on: keep the sanitized answer,
		// never the cause's text on the wire.
		return equipmentRPCError(err)
	}
	return translated
}

func equipmentRPCError(err error) error {
	var coded *apierr.Error
	if errors.As(err, &coded) && coded.Code != apierr.CodeInternal {
		return apierr.ToGRPCError(err)
	}
	return apierr.ToGRPCError(apierr.WrapWithCode(err, apierr.CodeInternal, character.CharacterDataUnavailableMessage))
}

// AddToInventory adds items to inventory
func (h *Handler) AddToInventory(
	_ context.Context,
	_ *dnd5ev1alpha1.AddToInventoryRequest,
) (*dnd5ev1alpha1.AddToInventoryResponse, error) {
	return nil, status.Error(codes.Unimplemented, "not implemented")
}

// RemoveFromInventory removes items from inventory
func (h *Handler) RemoveFromInventory(
	_ context.Context,
	_ *dnd5ev1alpha1.RemoveFromInventoryRequest,
) (*dnd5ev1alpha1.RemoveFromInventoryResponse, error) {
	return nil, status.Error(codes.Unimplemented, "not implemented")
}

// UpdateAppearance updates the appearance for a character draft
func (h *Handler) UpdateAppearance(
	ctx context.Context,
	req *dnd5ev1alpha1.UpdateAppearanceRequest,
) (*dnd5ev1alpha1.UpdateAppearanceResponse, error) {
	playerID := auth.GetPlayerID(ctx)
	if playerID == "" {
		return nil, status.Error(codes.Unauthenticated, "player not authenticated")
	}
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "request is required")
	}
	if req.DraftId == "" {
		return nil, status.Error(codes.InvalidArgument, "draft_id is required")
	}
	if req.Appearance == nil {
		return nil, status.Error(codes.InvalidArgument, "appearance is required")
	}
	output, err := h.characterService.SetAppearance(ctx, &character.SetAppearanceInput{
		DraftID:    req.DraftId,
		PlayerID:   playerID,
		Appearance: customizationconverter.ProtoToToolkit(req.Appearance),
	})
	if err != nil {
		return nil, translateAppearanceError(err)
	}
	if output == nil || output.Draft == nil {
		return nil, status.Error(codes.Internal, "set appearance returned no draft")
	}

	return &dnd5ev1alpha1.UpdateAppearanceResponse{
		Draft: convertDraftDataToProto(output.Draft),
	}, nil
}

func translateAppearanceError(err error) error {
	if apierr.IsNotFound(err) {
		return status.Error(codes.NotFound, draftNotFoundMessage)
	}

	var toolkitErr *rpgerr.Error
	if errors.As(err, &toolkitErr) {
		switch toolkitErr.Code {
		case rpgerr.CodeInvalidArgument:
			return status.Error(codes.InvalidArgument, toolkitErr.Message)
		case rpgerr.CodeNotFound:
			return status.Error(codes.NotFound, toolkitErr.Message)
		case rpgerr.CodeAlreadyExists:
			return status.Error(codes.AlreadyExists, toolkitErr.Message)
		case rpgerr.CodeResourceExhausted:
			return status.Error(codes.ResourceExhausted, toolkitErr.Message)
		case rpgerr.CodeOutOfRange:
			return status.Error(codes.OutOfRange, toolkitErr.Message)
		case rpgerr.CodePrerequisiteNotMet,
			rpgerr.CodeNotAllowed,
			rpgerr.CodeInvalidTarget,
			rpgerr.CodeConflictingState,
			rpgerr.CodeTimingRestriction,
			rpgerr.CodeCapacityExceeded,
			rpgerr.CodeCooldownActive,
			rpgerr.CodeImmune,
			rpgerr.CodeBlocked,
			rpgerr.CodeInterrupted,
			rpgerr.CodeInvalidState:
			return status.Error(codes.FailedPrecondition, toolkitErr.Message)
		}
	}

	return status.Error(codes.Internal, err.Error())
}
