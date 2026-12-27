package authoringv1alpha1

import (
	"context"
	"errors"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	authoringpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/authoring/v1alpha1"
	"github.com/KirkDiggler/rpg-api/internal/dungeons"
	"github.com/KirkDiggler/rpg-api/internal/orchestrators/worldstatus"
	"github.com/KirkDiggler/rpg-api/internal/repositories/worldstatuses"
)

// ListWorldStatuses is every status in the caller's world's list, sorted by
// id, each with its owner and the sites that name it.
func (h *Handler) ListWorldStatuses(
	ctx context.Context,
	_ *authoringpb.ListWorldStatusesRequest,
) (*authoringpb.ListWorldStatusesResponse, error) {
	caller, err := callerOf(ctx)
	if err != nil {
		return nil, err
	}
	out, err := h.worldStatuses.List(ctx, &worldstatus.ListInput{Caller: caller})
	if err != nil {
		return nil, worldStatusError(err)
	}
	resp := &authoringpb.ListWorldStatusesResponse{Statuses: make([]*authoringpb.WorldStatus, 0, len(out.Statuses))}
	for i := range out.Statuses {
		resp.Statuses = append(resp.Statuses, worldStatusToProto(&out.Statuses[i]))
	}
	return resp, nil
}

// PutWorldStatus stages one status's words in the caller's world's list.
// Words the rules refuse are an OK answer with errors set, nothing written.
func (h *Handler) PutWorldStatus(
	ctx context.Context,
	req *authoringpb.PutWorldStatusRequest,
) (*authoringpb.PutWorldStatusResponse, error) {
	caller, err := callerOf(ctx)
	if err != nil {
		return nil, err
	}
	out, err := h.worldStatuses.Put(ctx, &worldstatus.PutInput{
		Caller: caller, ID: req.GetId(), Words: []byte(req.GetWords()), ValidateOnly: req.GetValidateOnly(),
	})
	if err != nil {
		return nil, worldStatusError(err)
	}
	resp := &authoringpb.PutWorldStatusResponse{Errors: fieldErrorsToProto(out.Errors)}
	if len(out.Errors) == 0 {
		resp.Status = worldStatusToProto(out.Status)
	}
	return resp, nil
}

// DeleteWorldStatus removes one of the caller's own statuses from their
// world's list. A status a site names is FailedPrecondition naming the
// sites; an id the list lacks is NotFound.
func (h *Handler) DeleteWorldStatus(
	ctx context.Context,
	req *authoringpb.DeleteWorldStatusRequest,
) (*authoringpb.DeleteWorldStatusResponse, error) {
	caller, err := callerOf(ctx)
	if err != nil {
		return nil, err
	}
	if _, err := h.worldStatuses.Delete(ctx, &worldstatus.DeleteInput{Caller: caller, ID: req.GetId()}); err != nil {
		return nil, worldStatusError(err)
	}
	return &authoringpb.DeleteWorldStatusResponse{}, nil
}

// ExportWorldStatuses writes the caller's world's list, or the named part
// of it, as world-list text. An id the list lacks is NotFound, naming it.
func (h *Handler) ExportWorldStatuses(
	ctx context.Context,
	req *authoringpb.ExportWorldStatusesRequest,
) (*authoringpb.ExportWorldStatusesResponse, error) {
	caller, err := callerOf(ctx)
	if err != nil {
		return nil, err
	}
	out, err := h.worldStatuses.Export(ctx, &worldstatus.ExportInput{Caller: caller, IDs: req.GetIds()})
	if err != nil {
		return nil, worldStatusError(err)
	}
	return &authoringpb.ExportWorldStatusesResponse{Text: string(out.Text)}, nil
}

// ImportWorldStatuses reads world-list text into the caller's world's list,
// whole or not at all. Refusals are an OK answer with errors set; added and
// unchanged always say what the import did or would do.
func (h *Handler) ImportWorldStatuses(
	ctx context.Context,
	req *authoringpb.ImportWorldStatusesRequest,
) (*authoringpb.ImportWorldStatusesResponse, error) {
	caller, err := callerOf(ctx)
	if err != nil {
		return nil, err
	}
	out, err := h.worldStatuses.Import(ctx, &worldstatus.ImportInput{
		Caller: caller, Text: []byte(req.GetText()), ValidateOnly: req.GetValidateOnly(),
	})
	if err != nil {
		return nil, worldStatusError(err)
	}
	return &authoringpb.ImportWorldStatusesResponse{
		Added: out.Added, Unchanged: out.Unchanged, Errors: fieldErrorsToProto(out.Errors),
	}, nil
}

// worldStatusToProto is one list entry on the wire; its words are the
// entry's stored YAML text (the author's, as readList and Put keep it).
func worldStatusToProto(st *worldstatus.Status) *authoringpb.WorldStatus {
	return &authoringpb.WorldStatus{
		Id: st.ID, Name: st.Name, Words: st.Words, Owner: st.Owner, NamedBy: st.NamedBy,
	}
}

// fieldErrorsToProto is refusals on the wire; nil for none.
func fieldErrorsToProto(ferrs []dungeons.FieldError) []*authoringpb.FieldError {
	if len(ferrs) == 0 {
		return nil
	}
	out := make([]*authoringpb.FieldError, 0, len(ferrs))
	for _, fe := range ferrs {
		out = append(out, &authoringpb.FieldError{Path: fe.Path, Message: fe.Message})
	}
	return out
}

// worldStatusError maps the world status orchestrator's sentinels onto gRPC
// codes, each with the error's own sentence (it names the id or the sites):
//
//   - worldstatus.ErrInvalidID → InvalidArgument (the proto's id rule)
//   - worldstatus.ErrNotFound → NotFound
//   - worldstatus.ErrOwnedByOther → PermissionDenied, as a dungeon another
//     member owns
//   - worldstatus.ErrNamedBySites → FailedPrecondition, naming the sites
//   - worldstatuses.ErrWrittenOtherwise → Aborted: another write landed the
//     id between the check and the write; the caller asks again and hears
//     it as a refusal
//   - an apierr-coded error (the store's) → its own code
//   - unclassified → Internal
func worldStatusError(err error) error {
	switch {
	case errors.Is(err, worldstatus.ErrInvalidID):
		return status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, worldstatus.ErrNotFound):
		return status.Error(codes.NotFound, err.Error())
	case errors.Is(err, worldstatus.ErrOwnedByOther):
		return status.Error(codes.PermissionDenied, err.Error())
	case errors.Is(err, worldstatus.ErrNamedBySites):
		return status.Error(codes.FailedPrecondition, err.Error())
	case errors.Is(err, worldstatuses.ErrWrittenOtherwise):
		return status.Error(codes.Aborted, err.Error())
	}
	return statusError(err)
}
