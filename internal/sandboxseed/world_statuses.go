// Copyright (C) 2024 Kirk Diggler
// SPDX-License-Identifier: GPL-3.0-or-later

package sandboxseed

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"google.golang.org/grpc"

	authoringpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/authoring/v1alpha1"
)

// WorldStatusesIdentity is the dev player the world-statuses fixture imports
// as: the world is the one the server resolves for it (RPG_DEV_WORLD_ID), and
// it owns every status the import adds. It is the web's own dev player, so a
// builder in the studio of a dev environment owns the castle's statuses.
const WorldStatusesIdentity = "dev-player"

// ErrWorldStatusesRefused reports an import the server answered with
// refusals: nothing was written.
var ErrWorldStatusesRefused = errors.New("the world's list refused the import")

// WorldStatusRPC is the one AuthoringService call the fixture makes.
type WorldStatusRPC interface {
	ImportWorldStatuses(
		ctx context.Context,
		in *authoringpb.ImportWorldStatusesRequest,
		opts ...grpc.CallOption,
	) (*authoringpb.ImportWorldStatusesResponse, error)
}

// SeedWorldStatusesInput is world-list text and the client to import it
// through.
type SeedWorldStatusesInput struct {
	Client WorldStatusRPC
	// Text is world-list text: a root `statuses:` mapping each id to its
	// words, as ExportWorldStatuses writes it.
	Text []byte
}

// SeedWorldStatusesOutput is what the import did: the ids it added and the
// ids the world already held with the same words.
type SeedWorldStatusesOutput struct {
	Added     []string
	Unchanged []string
}

// SeedWorldStatuses imports Text into the dev world's list through the
// production AuthoringService/ImportWorldStatuses, as WorldStatusesIdentity.
// It is idempotent: a second run finds every id unchanged. Refusals in the
// response (an id the world holds with other words, words the rules refuse)
// are ErrWorldStatusesRefused naming each, and nothing is written; a
// transport failure is returned as it came.
func SeedWorldStatuses(ctx context.Context, in *SeedWorldStatusesInput) (*SeedWorldStatusesOutput, error) {
	if in == nil || in.Client == nil {
		return nil, errors.New("world statuses: a client is required")
	}
	if len(in.Text) == 0 {
		return nil, errors.New("world statuses: world-list text is required")
	}
	resp, err := in.Client.ImportWorldStatuses(
		authenticatedContext(ctx, WorldStatusesIdentity),
		&authoringpb.ImportWorldStatusesRequest{Text: string(in.Text)},
	)
	if err != nil {
		return nil, rpcError(WorldStatusesIdentity, "ImportWorldStatuses", err)
	}
	if refusals := resp.GetErrors(); len(refusals) > 0 {
		said := make([]string, 0, len(refusals))
		for _, r := range refusals {
			said = append(said, fmt.Sprintf("%s: %s", r.GetPath(), r.GetMessage()))
		}
		return nil, fmt.Errorf("%w: %s", ErrWorldStatusesRefused, strings.Join(said, "; "))
	}
	return &SeedWorldStatusesOutput{Added: resp.GetAdded(), Unchanged: resp.GetUnchanged()}, nil
}
