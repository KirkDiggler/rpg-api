// Copyright (C) 2024 Kirk Diggler
// SPDX-License-Identifier: GPL-3.0-or-later

package lobby

import (
	"errors"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	sdk "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/session"
)

// TestLobbyStatusError_ALaunchRefusedForUnknownContentIsNotFoundWithItsSentence
// (rpg-project#1448): a refusal the engine gives with a sentence reaches the
// host as a refusal with that sentence, in the status the session's own mapping
// gives it, never as an internal error.
func TestLobbyStatusError_ALaunchRefusedForUnknownContentIsNotFoundWithItsSentence(t *testing.T) {
	err := fmt.Errorf("launch session %q: %w", "enc-1",
		fmt.Errorf("%w: coins %q at line %q: boom", sdk.ErrUnknownContent, "5 zz", "ask-pay"))

	got := status.Convert(lobbyStatusError(err))

	require.Equal(t, codes.NotFound, got.Code())
	require.Contains(t, got.Message(), `coins "5 zz" at line "ask-pay": boom`, "the engine's sentence, whole")
	require.NotContains(t, got.Message(), "lobby:", "no fault prefix")
}

// TestLobbyStatusError_ADefaultErrorIsStillInternal: the new arm took nothing
// else with it.
func TestLobbyStatusError_ADefaultErrorIsStillInternal(t *testing.T) {
	got := status.Convert(lobbyStatusError(errors.New("disk on fire")))

	require.Equal(t, codes.Internal, got.Code())
	require.Equal(t, "lobby: disk on fire", got.Message())
}
