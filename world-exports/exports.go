// Copyright (C) 2024 Kirk Diggler
// SPDX-License-Identifier: GPL-3.0-or-later

// Package worldexports holds world-list exports (rpg-project#1932): text a
// world's list of statuses is imported from, through the production
// AuthoringService/ImportWorldStatuses. The game ships no statuses; a world
// plays a site that names these once it imports them.
//
// Only the seed tool (cmd/sandboxseed, fixture world-statuses) embeds one,
// so an environment can be seeded without knowing where the repository is.
// The server never reads an export: cmd/server's
// TestTheServerNeverReadsAWorldExport fails the build if it comes to import
// this package.
package worldexports

import _ "embed"

// TheMadKingFile is the castle's export's name in this directory, the path
// the seed tool and `make import-world-statuses` name it by.
const TheMadKingFile = "world-exports/the-mad-king.statuses.yaml"

//go:embed the-mad-king.statuses.yaml
var theMadKing []byte

// TheMadKing is the castle's five world statuses as world-list text, a copy
// of the embedded file.
func TheMadKing() []byte {
	return append([]byte(nil), theMadKing...)
}
