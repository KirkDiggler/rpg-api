package authoringv1alpha1_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/suite"

	"github.com/KirkDiggler/rpg-api/internal/dungeons"
	"github.com/KirkDiggler/rpg-api/internal/dungeons/dungeonstest"
)

// SharedShelfSuite guards the fixture split used by the wire suites: compiled
// references can be reused, but authoring state must belong to each test.
type SharedShelfSuite struct{ suite.Suite }

func TestSharedShelfSuite(t *testing.T) { suite.Run(t, new(SharedShelfSuite)) }

func (s *SharedShelfSuite) TestFreshWorldStoresDoNotShareSaves() {
	ctx := context.Background()
	shipped := dungeonstest.ShippedStore(s.T())
	left := dungeonstest.Join(s.T(), shipped, true)
	right := dungeonstest.Join(s.T(), shipped, true)
	key := dungeonstest.SceneryStripKey
	leftBytes := []byte(dungeonstest.SceneryStripYAML + "# left fixture\n")
	rightBytes := []byte(dungeonstest.SceneryStripYAML + "# right fixture\n")

	put, err := left.Put(ctx, &dungeons.PutInput{Caller: dungeonstest.Caller, Key: key, YAML: leftBytes})
	s.Require().NoError(err)
	s.Require().Empty(put.Errors)
	input := &dungeons.SourceInput{Caller: dungeonstest.Caller, Key: key}
	_, err = right.Source(ctx, input)
	s.ErrorIs(err, dungeons.ErrNotFound, "a new fixture cannot see another fixture's save")

	put, err = right.Put(ctx, &dungeons.PutInput{Caller: dungeonstest.Caller, Key: key, YAML: rightBytes})
	s.Require().NoError(err)
	s.Require().Empty(put.Errors)
	for _, tc := range []struct {
		registry dungeons.Registry
		want     []byte
	}{{left, leftBytes}, {right, rightBytes}} {
		got, getErr := tc.registry.Source(ctx, input)
		s.Require().NoError(getErr)
		s.Equal(tc.want, got.YAML, "the same world/key holds each fixture's own bytes")
	}
}

func (s *SharedShelfSuite) TestEditingReturnedReferenceBytesDoesNotChangeLaterReaders() {
	ctx := context.Background()
	shipped := dungeonstest.ShippedStore(s.T())
	input := &dungeons.SourceInput{Caller: dungeonstest.Caller, Key: dungeons.DefaultKey}
	left := dungeonstest.Join(s.T(), shipped, false)
	original, err := left.Source(ctx, input)
	s.Require().NoError(err)
	s.Require().NotEmpty(original.YAML)
	want := append([]byte(nil), original.YAML...)
	original.YAML[0] ^= 0xff

	right := dungeonstest.Join(s.T(), shipped, false)
	got, err := right.Source(ctx, input)
	s.Require().NoError(err)
	s.Equal(want, got.YAML, "editing a response cannot poison the shared shelf")
}
