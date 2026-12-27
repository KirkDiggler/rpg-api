// Copyright (C) 2024 Kirk Diggler
// SPDX-License-Identifier: GPL-3.0-or-later

package sandboxseed

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	authoringpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/authoring/v1alpha1"
)

const seedListText = "statuses:\n  held:\n    name: Held\n"

// fakeWorldStatusRPC answers ImportWorldStatuses with resp or err and keeps
// what it was asked.
type fakeWorldStatusRPC struct {
	resp *authoringpb.ImportWorldStatusesResponse
	err  error

	text          string
	validateOnly  bool
	authorization []string
}

func (f *fakeWorldStatusRPC) ImportWorldStatuses(
	ctx context.Context,
	in *authoringpb.ImportWorldStatusesRequest,
	_ ...grpc.CallOption,
) (*authoringpb.ImportWorldStatusesResponse, error) {
	f.text = in.GetText()
	f.validateOnly = in.GetValidateOnly()
	md, _ := metadata.FromOutgoingContext(ctx)
	f.authorization = md.Get("authorization")
	return f.resp, f.err
}

func TestSeedWorldStatuses_ImportsAsTheDevPlayerAndSaysWhatItAdded(t *testing.T) {
	rpc := &fakeWorldStatusRPC{resp: &authoringpb.ImportWorldStatusesResponse{Added: []string{"held"}}}

	out, err := SeedWorldStatuses(context.Background(), &SeedWorldStatusesInput{Client: rpc, Text: []byte(seedListText)})

	require.NoError(t, err)
	require.Equal(t, []string{"held"}, out.Added)
	require.Empty(t, out.Unchanged)
	require.Equal(t, seedListText, rpc.text, "the text goes as read, never rewritten")
	require.False(t, rpc.validateOnly, "the seed writes")
	require.Equal(t, []string{"Dev " + WorldStatusesIdentity}, rpc.authorization)
}

// A second run finds every id unchanged: idempotent, so an environment seeds
// on every bring-up.
func TestSeedWorldStatuses_ARerunIsUnchanged(t *testing.T) {
	rpc := &fakeWorldStatusRPC{resp: &authoringpb.ImportWorldStatusesResponse{Unchanged: []string{"held"}}}

	out, err := SeedWorldStatuses(context.Background(), &SeedWorldStatusesInput{Client: rpc, Text: []byte(seedListText)})

	require.NoError(t, err)
	require.Empty(t, out.Added)
	require.Equal(t, []string{"held"}, out.Unchanged)
}

// Refusals in the response are an error naming each, at its path.
func TestSeedWorldStatuses_RefusalsAreAnErrorNamingEach(t *testing.T) {
	rpc := &fakeWorldStatusRPC{resp: &authoringpb.ImportWorldStatusesResponse{
		Added: []string{"prayed"},
		Errors: []*authoringpb.FieldError{
			{Path: "statuses.held", Message: `this world already has a status named "held", written otherwise; it is not overwritten`},
			{Path: "statuses.prayed", Message: "the status has no again"},
		},
	}}

	out, err := SeedWorldStatuses(context.Background(), &SeedWorldStatusesInput{Client: rpc, Text: []byte(seedListText)})

	require.ErrorIs(t, err, ErrWorldStatusesRefused)
	require.Nil(t, out)
	require.ErrorContains(t, err, `statuses.held: this world already has a status named "held"`)
	require.ErrorContains(t, err, "statuses.prayed: the status has no again")
}

// A transport failure comes back as it came, naming the call.
func TestSeedWorldStatuses_ATransportFailureIsReturned(t *testing.T) {
	rpc := &fakeWorldStatusRPC{err: status.Error(codes.Unimplemented, "unknown service")}

	_, err := SeedWorldStatuses(context.Background(), &SeedWorldStatusesInput{Client: rpc, Text: []byte(seedListText)})

	require.Error(t, err)
	require.Equal(t, codes.Unimplemented, status.Code(errors.Unwrap(err)))
	require.ErrorContains(t, err, "ImportWorldStatuses")
}

func TestSeedWorldStatuses_RefusesNoClientOrNoText(t *testing.T) {
	_, err := SeedWorldStatuses(context.Background(), &SeedWorldStatusesInput{Text: []byte(seedListText)})
	require.Error(t, err)
	_, err = SeedWorldStatuses(context.Background(), &SeedWorldStatusesInput{Client: &fakeWorldStatusRPC{}})
	require.Error(t, err)
}
