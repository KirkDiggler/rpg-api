package dungeons_test

import (
	"bytes"
	"context"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/suite"
	"gopkg.in/yaml.v3"

	"github.com/KirkDiggler/rpg-api/internal/dungeons"
	"github.com/KirkDiggler/rpg-api/internal/dungeons/dungeonstest"
	"github.com/KirkDiggler/rpg-api/internal/sessionworld"
)

const referenceKeepKey = "reference-keep"

type ReferenceKeepSuite struct{ suite.Suite }

func TestReferenceKeepSuite(t *testing.T) { suite.Run(t, new(ReferenceKeepSuite)) }

// This exercises the published file through the same reference/world-store
// boundary an author uses when saving a personal copy.
func (s *ReferenceKeepSuite) TestShippedKeepCanBeCopiedWithoutChangingTheReference() {
	ctx := context.Background()
	raw, err := os.ReadFile(filepath.Join(dungeonstest.ContentDir(s.T()), referenceKeepKey+".yaml"))
	s.Require().NoError(err)
	// The shared shelf (shelf_test.go) holds the published file: content/.
	registry := joinShelf(s.T(), dungeonstest.WorldStore(s.T()), true)
	original, err := registry.Get(ctx, dungeonstest.Caller, referenceKeepKey)
	s.Require().NoError(err)
	s.Equal(dungeons.SourceShipped, original.Source)
	s.True(original.SingleRoom, "the reference is offered by the regular single-room picker")
	s.NotEmpty(original.Atlas.Cells)
	listed, err := registry.List(ctx, dungeonstest.Caller)
	s.Require().NoError(err)
	s.Contains(listed, dungeons.Summary{Key: referenceKeepKey, Name: original.Name, Source: dungeons.SourceShipped})
	_, err = registry.Put(ctx, &dungeons.PutInput{Caller: dungeonstest.Caller, Key: referenceKeepKey, YAML: raw})
	s.ErrorIs(err, dungeons.ErrReferenceKey)

	const copyKey = "my-keep"
	copied := bytes.Replace(raw, []byte("key: "+referenceKeepKey), []byte("key: "+copyKey), 1)
	copied = bytes.ReplaceAll(copied, []byte(original.Name), []byte("My Keep"))
	saved, err := registry.Put(ctx, &dungeons.PutInput{Caller: dungeonstest.Caller, Key: copyKey, YAML: copied})
	s.Require().NoError(err)
	s.Require().Empty(saved.Errors)
	s.Require().NotNil(saved.Entry)
	mine, err := registry.Get(ctx, dungeonstest.Caller, copyKey)
	s.Require().NoError(err)
	s.Equal(dungeons.SourceWorld, mine.Source)
	s.Equal("My Keep", mine.Name)
	s.Equal(copied, mine.YAML)
	s.Equal(original.Atlas.Cells, mine.Atlas.Cells, "copying retains the playable floor")
	again, err := registry.Get(ctx, dungeonstest.Caller, referenceKeepKey)
	s.Require().NoError(err)
	s.Equal(raw, again.YAML, "saving a personal copy does not rewrite the reference")
	s.Equal(original.Name, again.Name)
}

// The shelf must deliver the refreshed shell, not just keep it in authoring YAML.
func (s *ReferenceKeepSuite) TestShippedKeepProjectsCastleWallsAndForecourtGateway() {
	registry := joinShelf(s.T(), dungeonstest.WorldStore(s.T()), true)
	entry, err := registry.Get(context.Background(), dungeonstest.Caller, referenceKeepKey)
	s.Require().NoError(err)
	// Follow the exterior outline, including the northern rooms and eastern recess.
	perimeter := map[string]bool{
		"wall-v-0-0-29": true, "wall-v-0-29-52": true,
		"wall-v-0-52-86": true, "wall-v-0-86-121": true,
		"wall-v-0-121-127": true, "wall-v-0-127-144": true,
		"wall-h-0-0-29": true, "wall-h-0-29-52": true,
		"wall-h-0-104-138": true, "wall-v-52--23-0": true,
		"wall-h-144-0-35": true, "wall-h-144-35-52": true,
		"wall-h-144-52-104": true, "wall-h-144-104-138": true,
		"wall-h-144-138-173": true, "wall-h--23-52-78": true,
		"wall-h--23-78-104": true, "wall-h--23-138-173": true,
		"wall-v-104--23-0": true, "wall-h-104-150-173": true,
		"wall-v-138--23-0": true, "wall-h-35-150-173": true,
		"wall-v-173--23-0": true, "wall-v-173-0-35": true,
		"wall-v-173-104-121": true, "wall-v-173-121-144": true,
		"wall-v-150-35-104": true,
	}
	// The authored pointy hex radius is 1; its width represents five feet.
	feetPerUnit := 5 / math.Sqrt(3)
	s.Require().Len(entry.Atlas.StructuralWalls, 76)
	tall := 0
	for _, wall := range entry.Atlas.StructuralWalls {
		s.Equal("dnd5e:env:fantasy-kingdom:castle_wall_01", wall.Ref, wall.ID)
		height := 3.72
		if perimeter[wall.ID] {
			height = 8.15
			tall++
		}
		s.InDelta(height*feetPerUnit, wall.Height, 1e-9, wall.ID)
	}
	s.Equal(27, tall)
	s.Require().Len(entry.Atlas.StructuralDoors, 33)
	gateways, interiors := 0, 0
	crossings := map[string]int{}
	for _, crossing := range entry.Atlas.Doorways {
		crossings[crossing.Door]++
	}
	outerDoors := map[string]bool{
		"reference-keep/connection-01-door": true,
		"reference-keep/connection-06-door": true,
		"reference-keep/connection-30-door": true,
	}
	for _, door := range entry.Atlas.StructuralDoors {
		if door.ID == "reference-keep/connection-24-door" {
			s.Equal("dnd5e:env:fantasy-kingdom:castle_gateway_doorway_large_01", door.Ref)
			s.InDelta(8.15*feetPerUnit, door.Height, 1e-9)
			gateways++
		} else if outerDoors[door.ID] {
			s.Equal("dnd5e:env:dark-fortress:wall_door_double_01", door.Ref, door.ID)
		} else {
			s.Equal("dnd5e:env:fantasy-kingdom:castle_wall_doorway_double_01", door.Ref, door.ID)
			s.InDelta(3.72*feetPerUnit, door.Height, 1e-9, door.ID)
			s.InDelta(1.5094188451766968*feetPerUnit,
				math.Hypot(door.To.X-door.From.X, door.To.Y-door.From.Y), 1e-9, door.ID)
			s.NotNil(door.FramePresentation, door.ID)
			s.Positive(crossings[door.ID], "%s must remain traversable when opened", door.ID)
			interiors++
		}
	}
	s.Equal(1, gateways)
	s.Equal(29, interiors)
	s.Contains(crossings, "reference-keep/4eefb0ad-a3fa-47eb-a620-040f3e70ffeb", "retain the operator's replacement door")
	s.NotContains(crossings, "reference-keep/connection-23-door", "the replaced door does not survive alongside it")
}

// keepCastDeclarations is the count the keep holds: the 8 creatures it shipped
// with beside the 47 people the keep design names.
const keepCastDeclarations = 55

type keepCastFile struct {
	Room struct {
		Room struct {
			MonsterDeclarations []struct {
				ID           string `yaml:"id"`
				Ref          string `yaml:"ref"`
				StartingCell struct {
					Location struct {
						Q int `yaml:"q"`
						R int `yaml:"r"`
					} `yaml:"location"`
				} `yaml:"startingCell"`
			} `yaml:"monsterDeclarations"`
			MonsterBindings map[string]struct {
				Faction string `yaml:"faction"`
			} `yaml:"monsterBindings"`
		} `yaml:"room"`
	} `yaml:"room"`
}

// The shipped keep places every person the keep design names, each on a side
// and each at the cell the design gives; the file compiles as it stands.
func (s *ReferenceKeepSuite) TestShippedKeepPlacesItsCast() {
	raw, err := os.ReadFile(filepath.Join(dungeonstest.ContentDir(s.T()), referenceKeepKey+".yaml"))
	s.Require().NoError(err)
	_, err = sessionworld.Compile(raw)
	s.Require().NoError(err)

	var keep keepCastFile
	s.Require().NoError(yaml.Unmarshal(raw, &keep))
	decls := keep.Room.Room.MonsterDeclarations
	s.Require().Len(decls, keepCastDeclarations)

	type cell struct{ q, r int }
	byID := map[string]int{}
	seen := map[cell]string{}
	for _, d := range decls {
		byID[d.ID]++
		at := cell{d.StartingCell.Location.Q, d.StartingCell.Location.R}
		if other, taken := seen[at]; taken {
			s.Failf("two creatures share a cell", "%s and %s both start at %d,%d", other, d.ID, at.q, at.r)
		}
		seen[at] = d.ID
	}

	for _, want := range []struct {
		id, ref, faction string
		q, r             int
	}{
		{"captain", "dnd5e:monsters:captain", "captains-men", -70, -1},
		{"captain-guard-longbow", "dnd5e:monsters:guard-longbow", "captains-men", -74, 1},
		{"captain-guard-shortbow", "dnd5e:monsters:guard-shortbow", "captains-men", -86, 0},
		{"captain-guard-crossbow", "dnd5e:monsters:guard-crossbow", "captains-men", -89, 6},
		{"barracks-lt", "dnd5e:monsters:barracks-lieutenant", "lieutenants-men", -57, 0},
		{"lt-guard-sword", "dnd5e:monsters:guard-sword", "lieutenants-men", -54, 1},
		{"lt-guard-axe", "dnd5e:monsters:guard-axe", "lieutenants-men", -79, 32},
		{"lt-guard-mace", "dnd5e:monsters:guard-mace", "lieutenants-men", -76, 33},
		{"prince", "dnd5e:monsters:prince", "true-crown", -96, 70},
		{"prison-rat", "dnd5e:monsters:giant-rat", "rats", -91, 72},
		{"weeping-servant", "dnd5e:monsters:servant", "servants", -59, -50},
		{"kitchen-servant", "dnd5e:monsters:servant", "servants", -52, -44},
		{"cook", "dnd5e:monsters:cook", "servants", -34, -60},
		{"resting-servant", "dnd5e:monsters:servant", "servants", -19, -54},
		{"larder-rat", "dnd5e:monsters:giant-rat", "rats", -28, -61},
		{"crypt-skeleton-1", "dnd5e:monsters:skeleton", "crypt-dead", 95, -52},
		{"crypt-skeleton-2", "dnd5e:monsters:skeleton", "crypt-dead", 103, -50},
		{"crypt-archer-1", "dnd5e:monsters:skeleton", "crypt-dead", 82, -37},
		{"crypt-archer-2", "dnd5e:monsters:skeleton", "crypt-dead", 103, -37},
		{"priest-1", "dnd5e:monsters:priest", "clergy", 66, -59},
		{"priest-2", "dnd5e:monsters:priest", "clergy", 76, -59},
		{"courtyard-noble-1", "dnd5e:monsters:noble", "courtyard-nobles", -20, 1},
		{"courtyard-noble-2", "dnd5e:monsters:noble", "courtyard-nobles", -19, 6},
		{"courtyard-noble-3", "dnd5e:monsters:noble", "courtyard-nobles", 10, 2},
		{"courtyard-noble-4", "dnd5e:monsters:noble", "courtyard-nobles", 10, 5},
		{"courtyard-noble-5", "dnd5e:monsters:noble", "courtyard-nobles", -30, 22},
		{"courtyard-noble-6", "dnd5e:monsters:noble", "courtyard-nobles", 0, 21},
		{"patrol-guard-1", "dnd5e:monsters:guard", "patrol", -4, 1},
		{"patrol-guard-2", "dnd5e:monsters:guard", "patrol", -2, 1},
		{"ballroom-guest-1", "dnd5e:monsters:guest", "ballroom-guests", 22, 21},
		{"ballroom-guest-2", "dnd5e:monsters:guest", "ballroom-guests", 22, 27},
		{"ballroom-guest-3", "dnd5e:monsters:guest", "ballroom-guests", 34, 23},
		{"ballroom-guest-4", "dnd5e:monsters:guest", "ballroom-guests", 34, 27},
		{"ballroom-guest-5", "dnd5e:monsters:guest", "ballroom-guests", 14, 37},
		{"ballroom-guest-6", "dnd5e:monsters:guest", "ballroom-guests", 14, 40},
		{"ballroom-guest-7", "dnd5e:monsters:guest", "ballroom-guests", 26, 37},
		{"ballroom-guest-8", "dnd5e:monsters:guest", "ballroom-guests", 28, 40},
		{"librarian", "dnd5e:monsters:librarian", "scholars", 59, -24},
		{"reader-1", "dnd5e:monsters:reader", "scholars", 42, -23},
		{"reader-2", "dnd5e:monsters:reader", "scholars", 55, -13},
		{"banquet-guest-1", "dnd5e:monsters:guest", "banquet-guests", 0, 60},
		{"banquet-guest-2", "dnd5e:monsters:guest", "banquet-guests", 18, 60},
		{"banquet-guest-3", "dnd5e:monsters:guest", "banquet-guests", -6, 72},
		{"banquet-guest-4", "dnd5e:monsters:guest", "banquet-guests", 12, 72},
		{"audience-guard-1", "dnd5e:monsters:guard", "throne-guard", -2, -23},
		{"audience-guard-2", "dnd5e:monsters:guard", "throne-guard", 18, -23},
		{"usurper", "dnd5e:monsters:usurper", "usurper", 24, -55},
	} {
		s.Equal(1, byID[want.id], "%s is declared once", want.id)
		for _, d := range decls {
			if d.ID != want.id {
				continue
			}
			s.Equal(want.ref, d.Ref, "%s ref", want.id)
			s.Equal(want.q, d.StartingCell.Location.Q, "%s q", want.id)
			s.Equal(want.r, d.StartingCell.Location.R, "%s r", want.id)
		}
		s.Equal(want.faction, keep.Room.Room.MonsterBindings[want.id].Faction, "%s faction", want.id)
	}

	for _, d := range decls {
		if d.ID == "gate-lt" {
			s.Equal("dnd5e:monsters:gate-lieutenant", d.Ref)
			return
		}
	}
	s.Fail("gate-lt is not declared")
}
