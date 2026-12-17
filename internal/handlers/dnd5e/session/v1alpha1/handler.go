package sessionv1alpha1

import (
	"context"
	"errors"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	sdk "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/session"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
	"github.com/KirkDiggler/rpg-api/internal/auth"
	sessionaccess "github.com/KirkDiggler/rpg-api/internal/handlers/dnd5e/sessionaccess"
	sessionorch "github.com/KirkDiggler/rpg-api/internal/orchestrators/session"
	characterrepo "github.com/KirkDiggler/rpg-api/internal/repositories/character"
)

//go:generate mockgen -destination=mock/mock_manager.go -package=sessionv1alpha1mock github.com/KirkDiggler/rpg-api/internal/handlers/dnd5e/session/v1alpha1 Manager

// Manager is the subset of the toolkit session.Manager this service calls.
// Defined here, at the point of use, rather than depended on as the SDK's own
// (concrete, unmockable) *session.Manager type -- this is what lets handler
// tests fake verb outcomes without a real Manager/Redis/dice roller behind
// them. *session.Manager satisfies this interface structurally; no adapter
// is needed at construction.
type Manager interface {
	Join(ctx context.Context, in *sdk.JoinInput) (*sdk.JoinOutput, error)
	Exit(ctx context.Context, in *sdk.ExitInput) (*sdk.ExitOutput, error)
	Seat(ctx context.Context, in *sdk.SeatInput) (*sdk.SeatOutput, error)
	Move(ctx context.Context, in *sdk.MoveInput) (*sdk.MoveOutput, error)
	Attack(ctx context.Context, in *sdk.AttackInput) (*sdk.AttackOutput, error)
	DeathSave(ctx context.Context, in *sdk.DeathSaveInput) (*sdk.DeathSaveOutput, error)
	Afford(ctx context.Context, in *sdk.AffordInput) (*sdk.AffordOutput, error)
	Turn(ctx context.Context, in *sdk.TurnInput) (*sdk.TurnOutput, error)
	EndTurn(ctx context.Context, in *sdk.EndTurnInput) (*sdk.EndTurnOutput, error)
	Activate(ctx context.Context, in *sdk.ActivateInput) (*sdk.ActivateOutput, error)
	Cast(ctx context.Context, in *sdk.CastInput) (*sdk.CastOutput, error)
	React(ctx context.Context, in *sdk.ReactInput) (*sdk.ReactOutput, error)
	Dissolve(ctx context.Context, in *sdk.DissolveInput) (*sdk.DissolveOutput, error)
	End(ctx context.Context, in *sdk.EndInput) (*sdk.EndOutput, error)
	Status(ctx context.Context, in *sdk.StatusInput) (*sdk.Status, error)
	View(ctx context.Context, in *sdk.ViewInput) (*sdk.ViewOutput, error)
	Knowledge(ctx context.Context, in *sdk.KnowledgeInput) (*sdk.KnowledgeOutput, error)
	Areas(ctx context.Context, in *sdk.ViewInput) ([]sdk.SightArea, error)
	Atlas(ctx context.Context, in *sdk.AtlasInput) (*sdk.Atlas, error)
	Where(ctx context.Context, in *sdk.WhereInput) (*sdk.WhereOutput, error)
	Doors(ctx context.Context, in *sdk.DoorsInput) (*sdk.DoorsOutput, error)
	Roster(ctx context.Context, in *sdk.RosterInput) (*sdk.RosterOutput, error)
	OpenDoor(ctx context.Context, in *sdk.OpenDoorInput) (*sdk.OpenDoorOutput, error)
	CloseDoor(ctx context.Context, in *sdk.CloseDoorInput) (*sdk.CloseDoorOutput, error)
	Unlock(ctx context.Context, in *sdk.UnlockInput) (*sdk.UnlockOutput, error)
	Speak(ctx context.Context, in *sdk.SpeakInput) (*sdk.SpeakOutput, error)
	SetSneaking(ctx context.Context, in *sdk.SetSneakingInput) (*sdk.SetSneakingOutput, error)
	Interact(ctx context.Context, in *sdk.InteractInput) (*sdk.InteractOutput, error)
	Loot(ctx context.Context, in *sdk.LootInput) (*sdk.LootOutput, error)
	LootPreview(ctx context.Context, in *sdk.LootPreviewInput) (*sdk.LootPreviewOutput, error)
	Wait(ctx context.Context, in *sdk.WaitInput) (*sdk.WaitOutput, error)
	Hold(ctx context.Context, in *sdk.HoldInput) (*sdk.HoldOutput, error)
	Trade(ctx context.Context, in *sdk.TradeInput) (*sdk.TradeOutput, error)
	Unpack(ctx context.Context, in *sdk.UnpackInput) (*sdk.UnpackOutput, error)
	Rest(ctx context.Context, in *sdk.RestInput) (*sdk.RestOutput, error)
	TableMove(ctx context.Context, in *sdk.TableMoveInput) (*sdk.TableMoveOutput, error)
	Tables(ctx context.Context, in *sdk.TablesInput) (*sdk.TablesOutput, error)
}

//go:generate mockgen -destination=mock/mock_preferences.go -package=sessionv1alpha1mock github.com/KirkDiggler/rpg-api/internal/handlers/dnd5e/session/v1alpha1 Preferences

// Preferences writes the character configuration (rpg-project#753 R2), which
// a session reads and never writes. Only the deprecated SetDiscoverySharing
// uses it here, writing for the caller's seated character; GetKnowledge
// reports what the session SDK answers from the same configuration.
// *sessionorch.Preferences satisfies it.
type Preferences interface {
	SetPreference(ctx context.Context, in *sessionorch.SetPreferenceInput) (*sessionorch.SetPreferenceOutput, error)
}

// Handler is the wire form of the toolkit's rulebooks/dnd5e/session SDK.
// Every method is proto <-> SDK translation only (design rule 8): extract
// the caller, build an SDK input, call exactly one Manager verb, translate
// the output back. No rule lives here.
type Handler struct {
	sessionpb.UnimplementedSessionServiceServer

	manager Manager
	// characters backs the entitlement check every member-taking verb runs
	// (callerActingAs below). The SDK's sentinels answer whether a member is
	// IN the session; they cannot answer whether this caller is allowed to be
	// that member, which is the question this repository exists here to settle.
	characters characterrepo.Repository
	// access centralizes the member/seat entitlement checks shared across the
	// session presentation handlers.
	access *sessionaccess.Access
	// preferences is the character configuration; nil refuses the
	// deprecated SetDiscoverySharing as unimplemented.
	preferences Preferences
	// now is the server's own clock. nil reads time.Now. It is the only source
	// of the time a table move is judged by (see TableMove).
	now func() time.Time
}

// clock is the server's time: the injected clock, or the wall clock.
func (h *Handler) clock() time.Time {
	if h.now != nil {
		return h.now()
	}
	return time.Now()
}

// HandlerConfig carries what New needs to build a Handler. Every field is
// required.
type HandlerConfig struct {
	Manager    Manager
	Characters characterrepo.Repository
	// Access is the shared caller/member/session gate. Optional for legacy
	// tests that construct HandlerConfig directly; production and the
	// integration harness pass one shared instance to SessionService and
	// SessionPresentationService.
	Access *sessionaccess.Access
	// Preferences is the character configuration. Optional for legacy tests
	// that construct HandlerConfig directly; production and the integration
	// harness pass the session orchestrator's. Without it the deprecated
	// SetDiscoverySharing fails closed (Unimplemented).
	Preferences Preferences
	// Now is the server's clock for table moves. Optional: nil reads time.Now.
	// A test sets it to place a Show before or after a game's beat.
	Now func() time.Time
}

// New constructs a Handler. Returns an error on any missing dependency.
func New(cfg *HandlerConfig) (*Handler, error) {
	if cfg == nil {
		return nil, errors.New("session handler: HandlerConfig is required")
	}
	if cfg.Manager == nil {
		return nil, errors.New("session handler: HandlerConfig.Manager is required")
	}
	if cfg.Characters == nil {
		return nil, errors.New("session handler: HandlerConfig.Characters is required")
	}
	access := cfg.Access
	if access == nil {
		var err error
		access, err = sessionaccess.New(cfg.Characters, cfg.Manager)
		if err != nil {
			return nil, err
		}
	}
	return &Handler{manager: cfg.Manager, characters: cfg.Characters, access: access, preferences: cfg.Preferences, now: cfg.Now}, nil
}

// authenticatedPlayerID extracts the caller's player ID from ctx, or a
// codes.Unauthenticated status if there isn't one. Every handler starts here.
func authenticatedPlayerID(ctx context.Context) (string, error) {
	playerID := auth.GetPlayerID(ctx)
	if playerID == "" {
		return "", status.Error(codes.Unauthenticated, "no player id in context")
	}
	return playerID, nil
}

// callerActingAs is the single gate every verb that names a member passes
// through: the caller is authenticated, the member is present, and the caller
// controls it.
func (h *Handler) callerActingAs(ctx context.Context, member string) error {
	if _, err := authenticatedPlayerID(ctx); err != nil {
		return err
	}
	gate, err := h.accessGate()
	if err != nil {
		return err
	}
	return gate.CallerActingAs(ctx, member)
}

func (h *Handler) accessGate() (*sessionaccess.Access, error) {
	if h.access != nil {
		return h.access, nil
	}
	gate, err := sessionaccess.New(h.characters, h.manager)
	if err != nil {
		return nil, err
	}
	h.access = gate
	return gate, nil
}
