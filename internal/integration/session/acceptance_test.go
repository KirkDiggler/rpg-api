// Package session_test proves the session-service acceptance loop (design
// rpg-project/ideas/session-api/design.md §6.1) through the real, wired
// stack: a real session.Manager over a real (miniredis-backed) Redis
// SessionRepository/EncounterRepository, a real CharacterRepository adapter
// over a real character store, and the real sessionv1alpha1.Handler calling
// into it -- proto request in, proto response out, exactly the production
// path minus the network hop.
package session_test

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	goredis "github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/KirkDiggler/rpg-api/internal/testsupport/levelfixture"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/abilities"
	tkcharacter "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/character"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/classes"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/conditions"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/customization"
	tkencounter "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/encounter"
	tkdungeonspec "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/encounter/dungeonspec"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/proficiencies"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/races"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/refs"
	sdk "github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/session"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/shared"
	"github.com/KirkDiggler/rpg-toolkit/rulebooks/dnd5e/weapons"
	"github.com/KirkDiggler/rpg-toolkit/tools/spatial"

	sessionpb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha1"
	storypb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha2"
	"github.com/KirkDiggler/rpg-api/internal/auth"
	"github.com/KirkDiggler/rpg-api/internal/entities"
	sessionhandler "github.com/KirkDiggler/rpg-api/internal/handlers/dnd5e/session/v1alpha1"
	sessionstory "github.com/KirkDiggler/rpg-api/internal/handlers/dnd5e/session/v1alpha2"
	sessionorch "github.com/KirkDiggler/rpg-api/internal/orchestrators/session"
	"github.com/KirkDiggler/rpg-api/internal/pkg/idgen"
	characterrepo "github.com/KirkDiggler/rpg-api/internal/repositories/character"
)

// requireGRPCCode asserts the gRPC status code of a handler error.
func requireGRPCCode(t *testing.T, err error, want codes.Code) {
	t.Helper()
	require.Error(t, err)
	st, ok := status.FromError(err)
	require.True(t, ok, "expected a gRPC status error, got %T", err)
	require.Equal(t, want, st.Code(), "unexpected code for: %v", err)
}

// allStanding is the Standing capability a test's reading of a stored world
// needs: nobody is down. Trivial on purpose; a fixture that made it clever
// would be testing the fixture.
type allStanding struct{}

// Standing returns who is DOWN, not who is up -- the interface's own parameter
// name is `down`, and reading it the other way round would report a healthy
// party as a wiped one.
func (allStanding) Standing(_ []tkencounter.MemberID) ([]tkencounter.MemberID, error) {
	return []tkencounter.MemberID{}, nil // nobody is down, said as an empty list, never nil with a nil error
}

// Assess says the same thing in the fuller vocabulary encounter/v0.51.0 asks
// of a Standing capability (toolkit#1453): nobody is down, so everybody is up,
// conscious, in contact, and waiting. Contact is what makes a member count as
// a side of a fight, so the false zero value would dissolve every fight this
// suite forms -- see encounter.RefusingCapabilities, whose Standing is the same stand-in
// for the same reason.
func (allStanding) Assess(members []tkencounter.MemberID) (*tkencounter.ParticipationAssessment, error) {
	out := &tkencounter.ParticipationAssessment{
		Members: make([]tkencounter.MemberParticipation, 0, len(members)),
	}
	for _, id := range members {
		out.Members = append(out.Members, tkencounter.MemberParticipation{
			Member:    id,
			Contact:   true,
			Conscious: true,
			Turn:      tkencounter.TurnParticipationWait,
		})
	}
	return out, nil
}

// standStillSheets answers every member asked about as standing still with
// no attack and no strategy. It is construction-time only, like allSeeing:
// the played session answers Sheets from the real sheets when it loads the
// world.
type standStillSheets struct{}

func (standStillSheets) Sheets(members []tkencounter.MemberID) (map[tkencounter.MemberID]tkencounter.SheetFacts, error) {
	out := make(map[tkencounter.MemberID]tkencounter.SheetFacts, len(members))
	for _, id := range members {
		out[id] = tkencounter.SheetFacts{}
	}
	return out, nil
}

// pointy is the one orientation this fixture is authored in. Every [col,row]
// below is an absolute offset pair under it; at(col,row) turns one into the
// dungeon-absolute axial cell the session verbs speak, by asking the toolkit
// (encounter.HexCellAt -- the one conversion, never reimplemented here).
var pointy = tkencounter.HexesArePointyTop()

func at(col, row int) spatial.Position { return tkencounter.HexCellAt(pointy, col, row) }

func pbAt(col, row int) *sessionpb.Position {
	p := at(col, row)
	return &sessionpb.Position{X: p.X, Y: p.Y}
}

// rect paints a width x height block of absolute offset cells whose top-left
// is [x0,y0].
func rect(x0, y0, width, height int) []spatial.Position {
	out := make([]spatial.Position, 0, width*height)
	for row := y0; row < y0+height; row++ {
		for col := x0; col < x0+width; col++ {
			out = append(out, spatial.Position{X: float64(col), Y: float64(row)})
		}
	}
	return out
}

// seamWall is the wall between two side-by-side regions: every edge between
// column west and column west+1, except the row the doorway is on. Absolute
// offset, like everything authored (rpg-project#256: walls are declared
// edges between adjacent floor cells; nothing is generated).
//
// THIS IS THE MIGRATION HAZARD OF rpg-toolkit#1130, and it is the reason this
// fixture grew rather than merely being renamed. When every chamber owned its
// own grid, nothing could cross between them except through a declared
// doorway -- the walls were implied by the room structure. On ONE CANVAS two
// regions side by side are simply ONE OPEN SPACE, and this list is the whole
// answer to what a member cannot walk through or see past. Without it the tomb
// is not three rooms joined by two doors; it is one 22-wide hall with some
// furniture in it.
func seamWall(west, rows, openRow int) []tkencounter.WallInput {
	out := make([]tkencounter.WallInput, 0, rows)
	for row := 0; row < rows; row++ {
		if row == openRow {
			continue // the doorway itself
		}
		out = append(out, tkencounter.WallInput{Boundary: spatial.Boundary{
			From:              spatial.Position{X: float64(west), Y: float64(row)},
			To:                spatial.Position{X: float64(west + 1), Y: float64(row)},
			BlocksMovement:    true,
			BlocksLineOfSight: true,
		}})
	}

	return out
}

// seamDoor is the doorway seamWall left open: one open door on the one edge.
// A DoorEdge is ABSOLUTE AXIAL, unlike a wall (the toolkit's own asymmetry,
// documented on DoorEdge), so the same [col,row] pair goes through at().
func seamDoor(id tkencounter.DoorID, west, row int) tkencounter.DoorInput {
	return tkencounter.DoorInput{
		ID:    id,
		Edges: []tkencounter.DoorEdge{{From: at(west, row), To: at(west+1, row)}},
		State: tkencounter.DoorIsOpen(),
	}
}

// testDice rolls the crypto roller would: this suite is not testing whether
// a d20 lands, only that the seam carries a swing through to damage, so a
// fixed non-zero source is enough -- Attack requires a Dice source at
// construction regardless (toolkit law: capabilities are supplied, never
// defaulted).
type testDice struct{}

func (testDice) Roll(_ context.Context, size int) (int, error) { return size, nil } // always the max face

// tombRoute is the whole walk from the entrance to the skeleton, in ONE
// Move call: along row 1 through the entrance-hall doorway, down to row 3
// early in the hall (so the first sightline down the hall-tomb doorway's row
// forms the fight with most of the hall still to cross), then along row 3
// through the second doorway and the pillar gap. The walk stops on its own
// once sight forms the fight (Move's own contract: `len(Steps) < len(Path)`
// is not an error), so the tail of this path is a safety margin, not an
// assumption that every requested cell gets walked; the fight's first turn
// continues along the SAME route from wherever it stopped.
func tombRoute() []*sessionpb.Position {
	return []*sessionpb.Position{
		pbAt(2, 1), pbAt(3, 1), pbAt(4, 1), pbAt(5, 1), pbAt(6, 1), // cross into the hall
		pbAt(7, 1), pbAt(7, 2), pbAt(7, 3), // down to the doorway's row
		pbAt(8, 3), pbAt(9, 3), pbAt(10, 3), pbAt(11, 3), pbAt(12, 3), pbAt(13, 3), pbAt(14, 3), // cross into the tomb
		pbAt(15, 3), pbAt(16, 3), pbAt(17, 3), pbAt(18, 3), // through the gap, toward the skeleton
	}
}

// buildThreeRoomTomb is entrance -> hall -> tomb, matching design §6.1's
// acceptance shape: a party walks two doorway crossings and meets a monster
// on the far side. Authored the way dungeonspec version 2 authors
// (rpg-project#256): three regions painted as absolute offset cells on one
// pointy-top canvas, the two seam walls as declared edges, the two doorways
// as open doors on the edges the walls leave out, and a column of pillars
// in the tomb (absolute col 17, a gap at row 3) so a sightline reaches the
// skeleton only along that one row -- the toolkit's own proven "sight forms
// a fight" geometry, transplanted into a region reached by crossing two
// doorways. Only the SESSION-FACING verbs this test drives against (Join,
// Move, Attack, ...) speak axial cells, and every one of those is at(col,row).
func buildThreeRoomTomb(t *testing.T) *tkdungeonspec.Compiled {
	return buildTomb(t, nil)
}

// buildTomb is buildThreeRoomTomb with a mutation hook: the run-ending suite
// locks the second door and declares the doom, everything else identical, so
// the two scenarios cannot drift apart in geometry.
func buildTomb(t *testing.T, mutate func(*tkdungeonspec.Compiled)) *tkdungeonspec.Compiled {
	t.Helper()

	// The tomb's column: a solid line of pillars at absolute col 17 with a
	// gap at row 3. Props answer both blocking questions independently
	// (rpg-toolkit#1130), and these say what the old field could only imply:
	// they stop SIGHT and not MOVEMENT. This scene is about who can see whom,
	// never about who can walk where.
	blocksSight, passable := true, false
	pillars := make([]tkencounter.PropInput, 0, 7)
	for y := 0; y < 8; y++ {
		if y == 3 {
			continue // the gap
		}
		pillars = append(pillars, tkencounter.PropInput{
			Ref:               "pillar",
			At:                spatial.Position{X: 17, Y: float64(y)},
			BlocksMovement:    &passable,
			BlocksLineOfSight: &blocksSight,
		})
	}
	lit := &tkencounter.Lighting{Intensity: 1}

	in := &tkdungeonspec.Compiled{
		Field: tkencounter.FieldInput{
			Canvas: tkencounter.CanvasInput{
				// A tomb is cut from stone: you cannot see across the space
				// between the chambers, or walk it. Required rather than
				// defaulted (rpg-toolkit#1116) -- there is no correct default.
				Void:        tkencounter.VoidIsOpaque(),
				Orientation: pointy,
			},
			Regions: []tkencounter.RegionInput{
				{ID: "entrance", Name: "Entrance", Archetype: "crypt", Lighting: lit, Cells: rect(0, 0, 6, 6)},
				{ID: "hall", Name: "Hall", Archetype: "crypt", Lighting: lit, Cells: rect(6, 0, 8, 6)},
				{ID: "tomb", Name: "Tomb", Archetype: "crypt", Lighting: lit, Cells: rect(14, 0, 8, 8)},
			},
			// Each seam is drawn, leaving the doorway row open. Without these
			// the party could walk from the entrance into the tomb at any
			// row, and see all the way down.
			Walls: append(
				seamWall(5, 6, 1),      // the entrance-hall door is on row 1
				seamWall(13, 6, 3)...), // the hall-tomb door is on row 3
			Doors: []tkencounter.DoorInput{
				seamDoor("entrance-hall", 5, 1),
				seamDoor("hall-tomb", 13, 3),
			},
			Props: pillars,
		},
		// Nobody is placed here: the party and the monsters are the launch's
		// (h.launch seats the party where the test says), and Launch declares
		// withdrawal itself.
	}
	if mutate != nil {
		mutate(in)
	}
	return in
}

// armedFighter is a sheet that can actually swing (mirrors the toolkit's own
// attack_test.go fixture of the same name): a longsword in the main hand and
// the proficiency to use it. The shared "empty hand" fixture other suites use
// is correct everywhere else and useless here.
func armedFighter(id, playerID string) *tkcharacter.Data {
	// A combatant holds its free reactions from creation: Finalize writes them
	// into the stored conditions, and nothing merges them in at load any more.
	held := make([]json.RawMessage, 0, 1)
	for _, reaction := range conditions.FreeReactions(id) {
		raw, err := reaction.ToJSON()
		if err != nil {
			panic(fmt.Sprintf("free reaction of %s does not serialize: %v", id, err))
		}
		held = append(held, raw)
	}

	return &tkcharacter.Data{
		Conditions: held,
		ID:         id,
		PlayerID:   playerID,
		Name:       id,
		Level:      3,
		Levels:     levelfixture.Synthetic(classes.Fighter, 3),
		ClassID:    classes.Fighter,
		RaceID:     races.Human,
		AbilityScores: shared.AbilityScores{
			abilities.STR: 16, abilities.DEX: 14, abilities.CON: 14,
			abilities.INT: 10, abilities.WIS: 12, abilities.CHA: 8,
		},
		HitPoints:           24,
		MaxHitPoints:        28,
		ProficiencyBonus:    2,
		WeaponProficiencies: []proficiencies.Weapon{proficiencies.WeaponMartial},
		Inventory: []tkcharacter.InventoryItemData{
			{Type: shared.EquipmentTypeWeapon, ID: weapons.Longsword, Quantity: 1},
		},
		EquipmentSlots: tkcharacter.EquipmentSlots{
			tkcharacter.SlotMainHand: weapons.Longsword,
		},
	}
}

func acceptanceHairAppearance() *customization.Appearance {
	color := uint32(0x123456)
	zero := uint32(0)
	roughness := float32(0.33)
	return &customization.Appearance{
		Hair: &customization.HairCustomization{
			Scalp:      &customization.StyleSelection{Kind: customization.StyleSelectionStyle, StyleRef: "modular-fantasy-hero:hair:38"},
			FacialHair: &customization.StyleSelection{Kind: customization.StyleSelectionNone},
			ColorSRGB:  &color,
			Roughness:  &roughness,
		},
		Outfit: &customization.OutfitCustomization{
			PrimaryColorSRGB:   &zero,
			SecondaryColorSRGB: &zero,
		},
	}
}

// acceptanceHarness is the design §6.1 acceptance criterion made executable:
// a party can, entirely through SessionService against the local stack,
// walk a multi-room world, meet a monster by sight, fight it, disengage,
// and recover its own position and the full story after the fact.
type acceptanceHarness struct {
	handler *sessionhandler.Handler
	// story is the v1alpha2 StoryService over the same orchestrator: the act
	// stream every scene reads what happened from, since the v1 event stream
	// was deleted (rpg-project#631).
	story    *sessionstory.StoryHandler
	charRepo characterrepo.Repository
	manager  *sessionorch.Orchestrator

	// redis is the same client the orchestrator's repositories run on, kept
	// so a scene can seed a stored record the SDK owns but no rpg-api verb
	// writes -- a spawned monster's sheet, for one. See
	// holdings_acceptance_test.go, which explains why one scene needs it.
	redis *goredis.Client

	// clock is the server's clock the handler stamps every table move with;
	// a test moves it to place a Show before or after a game's beat.
	clock *harnessClock
}

// harnessClock is a settable server clock.
type harnessClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *harnessClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

// Advance moves the clock forward.
func (c *harnessClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

func newAcceptanceHarness(t *testing.T) *acceptanceHarness {
	t.Helper()
	return newAcceptanceHarnessWithDice(t, testDice{})
}

func newAcceptanceHarnessWithDice(t *testing.T, roller sdk.Roller) *acceptanceHarness {
	t.Helper()
	return newAcceptanceHarnessWith(t, roller, nil)
}

// newAcceptanceHarnessWith is the same harness over a scripted turn driver.
// A nil driver keeps the production one (sdk.Behavior()), so every existing
// scene is unchanged; interrupt_acceptance_test.go is the one caller that
// passes something, and its own doc says why it has to.
func newAcceptanceHarnessWith(t *testing.T, roller sdk.Roller, driver sdk.TurnDriver) *acceptanceHarness {
	t.Helper()
	return newAcceptanceHarnessAnswering(t, roller, driver, true)
}

// newAcceptanceHarnessAnswering is the harness with the answer's shape
// chosen: answerWhole true runs every verb whole before it answers, false
// wires the production continuation runner (rpg-project#879 R2).
func newAcceptanceHarnessAnswering(t *testing.T, roller sdk.Roller, driver sdk.TurnDriver, answerWhole bool) *acceptanceHarness {
	t.Helper()
	return newAcceptanceHarnessRecording(t, roller, driver, answerWhole, nil)
}

func newAcceptanceHarnessRecording(t *testing.T, roller sdk.Roller, driver sdk.TurnDriver, answerWhole bool, capture sdk.RecordStream) *acceptanceHarness {
	t.Helper()

	mr := miniredis.RunT(t)
	client := goredis.NewClient(&goredis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = client.Close() })

	charRepo, err := characterrepo.NewRedis(&characterrepo.RedisConfig{Client: client})
	require.NoError(t, err)

	// A fixed, always-maximum roller: this suite is proving the seam carries
	// a swing through to applied damage, not testing whether a d20 lands, so
	// a deterministic hit is the right choice over a ~1-in-3 chance of a
	// flaky "miss" run with real randomness (session.Roller's own doc:
	// "a test wires a fixed one and gets a reproducible fight").
	//
	// AnswerWhole: the scenes assert on a whole walk's answer -- the fight
	// it formed, every step, what it saved -- and read the store right after
	// the verb, so newAcceptanceHarnessWith runs the walk whole before it
	// answers. The answer that continues is
	// continuation_acceptance_test.go's subject.
	orch, err := sessionorch.New(sessionorch.Config{
		Redis: client, Characters: charRepo, TTL: 24 * time.Hour, Dice: roller,
		PresentationIDs: idgen.NewSequential("presentation"), TurnDriver: driver,
		AnswerWhole: answerWhole, RecordCapture: capture,
	})
	require.NoError(t, err)
	// Accepted continuations must finish before this test's Redis client
	// closes, including when an assertion stops a test early.
	t.Cleanup(func() {
		drain, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		require.NoError(t, orch.Drain(drain))
	})

	clock := &harnessClock{now: time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)}
	h, err := sessionhandler.New(&sessionhandler.HandlerConfig{
		Manager: orch.Manager, Characters: charRepo, Preferences: orch.Preferences, Now: clock.Now,
	})
	require.NoError(t, err)

	return &acceptanceHarness{handler: h, story: newStoryHandler(t, orch, charRepo), charRepo: charRepo, manager: orch, redis: client, clock: clock}
}

func TestAcceptanceLoop_WalkFightDissolveResync(t *testing.T) {
	h := newAcceptanceHarness(t)
	ctx := auth.WithPlayerID(context.Background(), "player-alice")

	// Seed alice's character so Join can load her and Attack can swing.
	_, err := h.charRepo.Create(context.Background(), characterrepo.CreateInput{
		Character: &entities.Character{Data: armedFighter("alice", "player-alice")},
	})
	require.NoError(t, err)

	// The lobby's job, in-process: launch the dungeon with the party seated.
	// (Launch is deliberately absent from SessionService -- design rule 5,
	// "creation is the lobby's" -- so this test plays that role directly
	// against the manager, as StartEncounter does.)
	//
	// The skeleton stands at absolute (19,3): the tomb's Origin is (14,0) and
	// local (5,3) matches the toolkit's own proven ambush geometry. Alice
	// stands at the entrance's absolute (1,1).
	launched := h.launch(t, "acceptance-run",
		withMonsters(buildThreeRoomTomb(t), monsterAt("skel-1", refs.Monsters.Skeleton().String(), 19, 3)),
		seatAt("alice", 1, 1))
	require.Contains(t, memberIDs(launched), "alice", "alice stands on the board the launch placed")

	// -- walk the whole route in ONE Move call: entrance -> hall -> tomb,
	// crossing both doorways as ordinary steps (design §0's destination
	// state, live since session v0.12.0/rpg-toolkit#1048 -- Traverse is
	// retired, there is no separate crossing verb any more). Absolute
	// coordinates: the entrance-hall door sits at (5,1)/(6,1); the
	// hall-tomb door at (13,3)/(14,3) (hall's Origin is (6,0), tomb's is
	// (14,0)). The walk stops on its own once sight forms the fight (Move's
	// own contract: `len(Steps) < len(Path)` is not an error), so the tail
	// of this path past the tomb doorway is a safety margin, not an
	// assumption that every requested cell gets walked.
	route := tombRoute()
	moveResp, err := h.handler.Move(ctx, &sessionpb.MoveRequest{
		Session: "acceptance-run", Member: "alice", Path: route,
	})
	require.NoError(t, err)
	require.NotEmpty(t, moveResp.GetSteps(), "the walk must have taken at least one step")
	walked := len(moveResp.GetSteps())
	lastStep := moveResp.GetSteps()[walked-1]
	t.Logf("walk stopped after %d/%d steps, last at (%v,%v)",
		walked, len(route), lastStep.GetPosition().GetX(), lastStep.GetPosition().GetY())
	require.Less(t, walked+6, len(route)-1,
		"sight must form the fight with more than one turn of walking still between alice and the skeleton")

	formed := moveResp.GetFormed()
	require.NotNil(t, formed, "sight must have formed a fight during the walk into the tomb")
	require.Contains(t, formed.GetOrder(), "alice")
	require.Contains(t, formed.GetOrder(), "skel-1")

	// -- close as much of the reach gap as her own turn's movement allows --
	//
	// Sight forming the fight is not the same question as being within
	// melee reach of what it revealed (rpg-toolkit#1010): the walk above
	// stopped the moment the skeleton came into view, and a swing from
	// there is correctly refused rather than silently allowed the way it
	// was before this gate existed. This mirrors the toolkit's own
	// Example_theFightThatStartsItself: a second Move call, now on the
	// turn clock, still lets her walk (a fight does not freeze the mover,
	// it prices the mover -- rpg-toolkit#1169) using the remainder of the
	// very path already declared above as safety margin -- but a turn's
	// movement is BUDGETED (rpg-project#254's monster turn ships the same
	// economy a player's own turn already had): six cells is the whole 30
	// ft a fighter has this turn, and it is not enough by itself to close
	// what sight revealed early. Correct: she does not finish this leg
	// alone any more, and that is the point of the wave this suite is
	// pinned to.
	closeResp, err := h.handler.Move(ctx, &sessionpb.MoveRequest{
		Session: "acceptance-run", Member: "alice",
		DeclarationId: currentDeclarationID(ctx, t, h.handler, "acceptance-run", "alice", sessionpb.Verb_VERB_MOVE),
		Path:          route[walked : walked+6],
	})
	require.NoError(t, err)
	require.Len(t, closeResp.GetSteps(), 6, "the whole of one turn's movement, and no more -- a fighter's 30 ft")

	// -- GetView reports the skeleton with its typed Seen position (ADR-0041,
	// rpg-toolkit#1157, session v0.21.2) -- through the real handler's
	// sightingToProto, not a mock. Sight is what just formed the fight above,
	// so this is the ordinary case Seen exists for: a live sighting produced
	// by the sight channel whose payload decoded. The position asserted is
	// skel-1's Spawn position (X:19, Y:3) -- it has not moved YET: nothing has
	// ended a turn to give its own driver the chance (below is where that
	// happens now that one is wired -- rpg-project#254 -- rather than never).
	viewResp, err := h.handler.GetView(ctx, &sessionpb.GetViewRequest{
		Session: "acceptance-run", Member: "alice",
	})
	require.NoError(t, err)
	var skeletonSighting *sessionpb.Sighting
	for _, sighting := range viewResp.GetSightings() {
		if sighting.GetSubject() == "skel-1" {
			skeletonSighting = sighting
			break
		}
	}
	require.NotNil(t, skeletonSighting, "alice's view must include the skeleton she just formed a fight with")
	require.NotNil(t, skeletonSighting.GetSeen(), "a live sight-channel sighting must carry its typed Seen position")
	require.Equal(t, at(19, 3).X, skeletonSighting.GetSeen().GetPosition().GetX())
	require.Equal(t, at(19, 3).Y, skeletonSighting.GetSeen().GetPosition().GetY())

	// -- end her own turn: she has no more movement and is not yet in reach,
	// so passing it is the honest move -- and the skeleton's WHOLE driven
	// turn (struck, turn-ended) runs synchronously inside this one EndTurn
	// call (session.Behavior(), rpg-project#254). Since dnd5e v0.99.0's
	// inert action definitions (rpg-toolkit#1198) the skeleton carries an
	// authored shortbow, so its driven turn strikes from where it stands
	// instead of walking into melee. See TestSkeletonsDrivenTurnStrikesFromRange
	// for the dedicated proof of that sequence; this leg only needs the fact
	// that it hands cleanly back.
	endResp, err := h.handler.EndTurn(ctx, &sessionpb.EndTurnRequest{
		Session: "acceptance-run", Member: "alice",
		DeclarationId: currentDeclarationID(ctx, t, h.handler, "acceptance-run", "alice", sessionpb.Verb_VERB_END_TURN),
	})
	require.NoError(t, err)
	require.Equal(t, "alice", endResp.GetNext(),
		"a two-member fight wraps straight back to whoever led it once the skeleton's own turn ends")
	require.True(t, endResp.GetRoundWrapped())

	// -- close the REST of the gap on her own fresh turn: the skeleton no
	// longer approaches (its shortbow needed no move), so the walk to melee
	// is all hers now. The declared route's remaining tail is exactly one
	// more turn's budget and ends adjacent to the skeleton's spawn cell --
	// the safety margin above becoming load-bearing.
	rest := route[walked+6:]
	require.Len(t, rest, 6,
		"geometry gate: the walk must have stopped where it always does, leaving the declared route's tail exactly one turn's movement -- if the fight formed later than that, the closing arithmetic below is meaningless")
	close2Resp, err := h.handler.Move(ctx, &sessionpb.MoveRequest{
		Session: "acceptance-run", Member: "alice",
		DeclarationId: currentDeclarationID(ctx, t, h.handler, "acceptance-run", "alice", sessionpb.Verb_VERB_MOVE),
		Path:          rest,
	})
	require.NoError(t, err)
	require.Len(t, close2Resp.GetSteps(), 6,
		"the route's remaining tail is one more turn's whole 30 ft, ending in melee reach")

	// -- attack, now in reach after closing the rest of the gap herself --
	// and damage applies --
	attackResp, err := h.handler.Attack(ctx, &sessionpb.AttackRequest{
		Session: "acceptance-run", Attacker: "alice", Target: "skel-1",
		DeclarationId: currentDeclarationID(ctx, t, h.handler, "acceptance-run", "alice", sessionpb.Verb_VERB_ATTACK),
	})
	require.NoError(t, err)
	t.Logf("attack: roll=%d total=%d against=%d hit=%v damage=%d",
		attackResp.GetRoll(), attackResp.GetTotal(), attackResp.GetAgainst(), attackResp.GetHit(), attackResp.GetDamage())

	// -- the fight ends ITSELF, because the skeleton stopped standing --
	//
	// This leg used to dissolve the fight BY DECISION. It cannot any more, and
	// the reason is a capability arriving rather than a regression: since
	// session/v0.15.0 a bubble left with nobody upright on one side dissolves
	// itself, with cause BY_DEFEAT, in the same sight refresh that notices it
	// (rpg-toolkit#1078). This suite's dice are rigged to the maximum face, so
	// the swing above is always a natural 20 -- a crit for 19 against a
	// skeleton's 13 hit points. There is no fight left to walk away from.
	//
	// Nobody announced it and no verb reported it: the world noticed. So the
	// observable proof is that alice is back on the WORLD clock without having
	// asked to be.
	require.True(t, attackResp.GetHit(), "the rigged dice must land this swing for the rest of this leg to mean anything")

	turnResp, err := h.handler.Turn(ctx, &sessionpb.TurnRequest{
		Session: "acceptance-run", Member: "alice",
	})
	require.NoError(t, err)
	require.Equal(t, sessionpb.ClockKind_CLOCK_KIND_WORLD, turnResp.GetClock(),
		"the killing blow must have ended the fight on its own and returned alice to free roam")

	// And Dissolve now refuses, which is the same fact stated from the other
	// side. Asserted rather than skipped: a client that offers a "disengage"
	// button needs to know this is the answer once the last enemy drops.
	_, err = h.handler.Dissolve(ctx, &sessionpb.DissolveRequest{
		Session: "acceptance-run", Member: "alice", Cause: sessionpb.DissolveKind_DISSOLVE_KIND_BY_DECISION,
	})
	requireGRPCCode(t, err, codes.FailedPrecondition)

	// -- disconnect and resume: a cold client learns its own position from
	// GetWhere (design rule 11's destination, live since session v0.13.0 /
	// rpg-toolkit#1051) rather than only from remembering its last Move. She
	// did not move during the dissolve, but she DID move during the fight --
	// closing the reach gap above -- so this must be exactly where THAT walk
	// left her, not where the first one stopped.
	closeLastStep := close2Resp.GetSteps()[len(close2Resp.GetSteps())-1]
	whereResp, err := h.handler.GetWhere(ctx, &sessionpb.GetWhereRequest{
		Session: "acceptance-run", Member: "alice",
	})
	require.NoError(t, err)
	require.Equal(t, closeLastStep.GetPosition().GetX(), whereResp.GetPosition().GetX(), "GetWhere must recover the walk's actual stopping cell")
	require.Equal(t, closeLastStep.GetPosition().GetY(), whereResp.GetPosition().GetY())

	// -- resync from the start and see the whole story, in record order --
	// (the v1 strictly-increasing seq became the act stream's id order: acts
	// that share an id are one run, so ids never go BACKWARDS)
	story := storyOf(ctx, t, h.story, "acceptance-run", "alice")
	require.NotEmpty(t, story)
	t.Logf("story replay: %d acts from the start", len(story))
	for i := 1; i < len(story); i++ {
		require.GreaterOrEqual(t, story[i].GetId(), story[i-1].GetId(), "story ids must never go backwards")
	}
	beats := storyBeats(ctx, t, h, "acceptance-run", "alice")
	for _, want := range []string{"clock:fight_formed", "walk", "attack", "state:downed", "clock:fight_dissolved"} {
		require.Contains(t, beats, want, "the resync replays the whole loop -- walk, fight, swing, fall, dissolve: %v", beats)
	}
}

// TestGetRoster_ServesTheLaunchWrittenRow drives the read side of
// rpg-project#264 against the real handler and the real character store: a
// roster row shaped exactly as launch writes it (see the lobby stack suite's
// TestStartEncounter_WritesTheRosterRow for the write side) serves alice her
// party's public identity — her own class/race refs read FRESH from the
// character record, the skeleton's authored ref and name from the row — and
// nothing else.
func TestGetRoster_UsesSessionRoster(t *testing.T) {
	h := newAcceptanceHarness(t)
	ctx := auth.WithPlayerID(context.Background(), "player-alice")
	appearance := acceptanceHairAppearance()

	data := armedFighter("alice", "player-alice")
	data.Appearance = appearance
	_, err := h.charRepo.Create(context.Background(), characterrepo.CreateInput{
		Character: &entities.Character{Data: data},
	})
	require.NoError(t, err)

	h.launch(t, "roster-run",
		withMonsters(buildThreeRoomTomb(t), monsterAt("skeleton-1", refs.Monsters.Skeleton().String(), 2, 1)),
		seatAt("alice", 1, 1))

	resp, err := h.handler.GetRoster(ctx, &sessionpb.GetRosterRequest{Session: "roster-run", Member: "alice"})
	require.NoError(t, err)
	require.Len(t, resp.GetMembers(), 2)

	alice := resp.GetMembers()[0]
	require.Equal(t, sessionpb.MemberKind_MEMBER_KIND_PLAYER, alice.GetKind())
	require.Equal(t, classes.Fighter, alice.GetClassRef())
	require.Equal(t, string(races.Human), alice.GetRaceRef())
	hair := alice.GetCustomization().GetHair()
	require.NotNil(t, hair)
	require.Equal(t, "modular-fantasy-hero:hair:38", hair.GetScalp().GetStyleRef())
	require.NotNil(t, hair.GetFacialHair().GetNone())
	require.NotNil(t, hair.ColorSrgb)
	require.Equal(t, uint32(0x123456), hair.GetColorSrgb())
	require.NotNil(t, hair.Roughness)
	require.InDelta(t, 0.33, hair.GetRoughness(), 0.000001)
	outfit := alice.GetCustomization().GetOutfit()
	require.NotNil(t, outfit)
	require.NotNil(t, outfit.PrimaryColorSrgb)
	require.Zero(t, outfit.GetPrimaryColorSrgb())
	require.NotNil(t, outfit.SecondaryColorSrgb)
	require.Zero(t, outfit.GetSecondaryColorSrgb())

	skel := resp.GetMembers()[1]
	require.Equal(t, sessionpb.MemberKind_MEMBER_KIND_MONSTER, skel.GetKind())
	require.Equal(t, "dnd5e:monsters:skeleton", skel.GetMonsterRef())
	require.Equal(t, "Skeleton", skel.GetName())
	require.NotNil(t, skel.GetCustomization())
	require.Nil(t, skel.GetCustomization().GetHair())

	strangerCtx := auth.WithPlayerID(context.Background(), "player-nobody")
	_, err = h.handler.GetRoster(strangerCtx, &sessionpb.GetRosterRequest{Session: "roster-run", Member: "alice"})
	requireGRPCCode(t, err, codes.PermissionDenied)
}

// TestFightEndsByDecisionWhenThePartyWalksAway covers the OTHER half of ending
// a fight, which the main acceptance loop can no longer reach.
//
// Since session/v0.15.0 the loop above ends by DEFEAT -- its rigged maximum-face
// dice always crit, and a skeleton does not survive that. Dissolve-by-decision
// is still a real verb and the only cause a caller can honestly declare, so it
// gets its own scene: the party sees the skeleton, decides it wants no part of
// this, and breaks off WITHOUT swinging.
//
// The two tests together are the whole vocabulary of DissolveKind: one cause
// nobody declares and one nobody else can.
func TestFightEndsByDecisionWhenThePartyWalksAway(t *testing.T) {
	h := newAcceptanceHarness(t)
	ctx := auth.WithPlayerID(context.Background(), "player-alice")

	_, err := h.charRepo.Create(context.Background(), characterrepo.CreateInput{
		Character: &entities.Character{Data: armedFighter("alice", "player-alice")},
	})
	require.NoError(t, err)

	h.launch(t, "decision-run",
		withMonsters(buildThreeRoomTomb(t), monsterAt("skel-1", refs.Monsters.Skeleton().String(), 19, 3)),
		seatAt("alice", 1, 1))

	moveResp, err := h.handler.Move(ctx, &sessionpb.MoveRequest{
		Session: "decision-run", Member: "alice", Path: tombRoute(),
	})
	require.NoError(t, err)
	require.NotNil(t, moveResp.GetFormed(), "sight must have formed a fight during the walk into the tomb")

	// Break off without swinging. Nobody is defeated, so the only honest cause
	// is the one this verb IS.
	dissolveResp, err := h.handler.Dissolve(ctx, &sessionpb.DissolveRequest{
		Session: "decision-run", Member: "alice", Cause: sessionpb.DissolveKind_DISSOLVE_KIND_BY_DECISION,
	})
	require.NoError(t, err)
	require.Contains(t, dissolveResp.GetMembers(), "alice")
	require.Equal(t, sessionpb.DissolveKind_DISSOLVE_KIND_BY_DECISION, dissolveResp.GetCause(),
		"a fight the party chose to leave must be reported as such, not as a defeat")

	// Back on the world clock, with the skeleton still standing behind her.
	turnResp, err := h.handler.Turn(ctx, &sessionpb.TurnRequest{
		Session: "decision-run", Member: "alice",
	})
	require.NoError(t, err)
	require.Equal(t, sessionpb.ClockKind_CLOCK_KIND_WORLD, turnResp.GetClock())
}

// TestAWalkCannotCrossAWallWhereThereIsNoDoorway pins the seams that
// buildThreeRoomTomb draws, and it exists because nothing else here would
// notice if they vanished.
//
// This is the migration hazard of rpg-toolkit#1130 stated as a test. On one
// canvas, "entrance" and "hall" are two rectangles that happen to touch: their
// separation is NOT implied by being different rooms, it is only the boundary
// list. Delete those boundaries and every other test in this file still passes,
// because they all walk through the doorway anyway -- the party would simply
// also be able to stroll through the stone on any other row, and nobody would
// be told.
//
// Row 2 is the assertion. The entrance-hall door is on row 1, so (5,2)->(6,2)
// is a pair of adjacent cells with a wall between them: adjacency is not
// permission. The walk retains completed steps and stops before the crossing;
// an ordinary obstruction does not discard movement already performed.
func TestAWalkCannotCrossAWallWhereThereIsNoDoorway(t *testing.T) {
	h := newAcceptanceHarness(t)
	ctx := auth.WithPlayerID(context.Background(), "player-alice")

	_, err := h.charRepo.Create(context.Background(), characterrepo.CreateInput{
		Character: &entities.Character{Data: armedFighter("alice", "player-alice")},
	})
	require.NoError(t, err)

	h.launch(t, "wall-run", buildThreeRoomTomb(t), seatAt("alice", 1, 2))

	// Walk the entrance freely along row 2, then try to keep going into the
	// hall where there is no door.
	resp, err := h.handler.Move(ctx, &sessionpb.MoveRequest{
		Session: "wall-run", Member: "alice",
		Path: []*sessionpb.Position{pbAt(2, 2), pbAt(3, 2), pbAt(4, 2), pbAt(5, 2), pbAt(6, 2)},
	})
	require.NoError(t, err)
	require.Equal(t, sessionpb.MovementStatus_MOVEMENT_STATUS_STOPPED, resp.GetStatus())
	require.Len(t, resp.GetSteps(), 4, "the completed prefix is retained")

	// The persisted position agrees with the last completed step.
	whereResp, err := h.handler.GetWhere(ctx, &sessionpb.GetWhereRequest{
		Session: "wall-run", Member: "alice",
	})
	require.NoError(t, err)
	require.Equal(t, at(5, 2).X, whereResp.GetPosition().GetX())
	require.Equal(t, at(5, 2).Y, whereResp.GetPosition().GetY())
}

// storyBeats reads member's whole story off the act stream (StoryService
// GetStory) and returns one word per act, in order: the act's body name
// ("walk", "attack", "table_answer", ...), with a clock act spelled by its
// mark ("clock:turn_ended") and a state act by its change ("state:downed"),
// since those two bodies carry many different facts. It is the act-stream
// restatement of the v1 beat-name list (rpg-project#631): a scene asserts
// ORDER and PRESENCE with it, and reads the acts themselves for values.
func storyBeats(ctx context.Context, t *testing.T, h *acceptanceHarness, session, member string) []string {
	t.Helper()
	acts := storyOf(ctx, t, h.story, session, member)
	beats := make([]string, len(acts))
	for i, act := range acts {
		beats[i] = actBeat(act)
	}
	return beats
}

// actBeat is one act's word for storyBeats.
func actBeat(act *storypb.Act) string {
	switch {
	case act.GetClock() != nil:
		return "clock:" + strings.ToLower(strings.TrimPrefix(act.GetClock().GetMark().String(), "CLOCK_MARK_"))
	case act.GetState() != nil:
		return "state:" + strings.ToLower(strings.TrimPrefix(act.GetState().GetChange().String(), "STATE_KIND_"))
	}
	m := act.ProtoReflect()
	if field := m.WhichOneof(m.Descriptor().Oneofs().ByName("body")); field != nil {
		return string(field.Name())
	}
	return "none"
}

// TestSkeletonsDrivenTurnStrikesFromRange is rpg-project#254's own acceptance
// criterion made executable at the handler level: with session.Behavior()
// wired as the SessionService's TurnDriver (internal/orchestrators/session),
// a player's EndTurn on a fight with an unplayed monster drives that
// monster's WHOLE turn synchronously -- entirely inside the one EndTurn call
// -- and hands the fight cleanly back to whoever is left playing. Since
// dnd5e v0.99.0's inert action definitions (rpg-toolkit#1198) the skeleton
// carries an authored shortbow (range 80/320), so three cells out is already
// in range: its driven turn strikes from where it stands without inventing
// an approach, the same shape the toolkit's own
// TestSkeletonAttacksFromRange pins.
//
// Alice joins already inside the tomb room, three cells from the skeleton
// and in its line of sight along the pillar gap row (buildThreeRoomTomb's
// own geometry -- see its doc comment) -- Join's own first-light contact
// check forms the fight on the spot, the same rule NewEncounter's does
// (encounter.SetupInput's TurnDriver doc). The fixed maximum-face dice break
// the tied initiative roll to alice (lexicographically first, the same
// tie-break the toolkit's own tombManager tests pin), so it is HER turn
// first: with no movement spent and no reach without it, ending immediately
// is the honest move, and it is what puts the skeleton's own turn under
// test.
func TestSkeletonsDrivenTurnStrikesFromRange(t *testing.T) {
	h := newAcceptanceHarness(t)
	ctx := auth.WithPlayerID(context.Background(), "player-alice")

	_, err := h.charRepo.Create(context.Background(), characterrepo.CreateInput{
		Character: &entities.Character{Data: armedFighter("alice", "player-alice")},
	})
	require.NoError(t, err)

	// Alice seats inside the tomb, on the pillar gap row, three cells out.
	launched := h.launch(t, "monster-turn-run",
		withMonsters(buildThreeRoomTomb(t), monsterAt("skel-1", refs.Monsters.Skeleton().String(), 19, 3)),
		seatAt("alice", 16, 3))
	require.Len(t, launched.Formed, 1, "in sight and in range at first light: the fight forms at launch")
	require.Equal(t, []string{"alice", "skel-1"}, launched.Formed[0].Order,
		"the tied roll breaks to alice -- it must be her turn first, not the skeleton's")

	before := len(storyOf(ctx, t, h.story, "monster-turn-run", "alice"))

	// She has nothing to do this turn -- three cells out with no movement
	// spent, and no reach without it -- so passing is the honest move, and
	// what happens next belongs entirely to the skeleton's own driven turn.
	endResp, err := h.handler.EndTurn(ctx, &sessionpb.EndTurnRequest{
		Session: "monster-turn-run", Member: "alice",
		DeclarationId: currentDeclarationID(ctx, t, h.handler, "monster-turn-run", "alice", sessionpb.Verb_VERB_END_TURN),
	})
	require.NoError(t, err, "the skeleton's whole turn -- strike, end -- drives inside this one call")

	// Isolated to what THIS EndTurn call itself produced: alice's own turn
	// passing, the skeleton's pick, its swing, and its turn closing back to
	// her.
	//
	// ASSERTED BY SHAPE, NOT BY COUNT (rpg-project#465). What this test is
	// about is that the shortbow swings FROM WHERE IT STANDS, inside this one
	// call, and hands the fight back -- not how many acts that takes.
	//
	// THE `walk` CHECK IS THE ONE A COUNT WOULD REALLY MAKE. It excludes an
	// approach by name, which is the claim rpg-project#254 cares about and the
	// one a bow at 80/320 feet is supposed to make true.
	acts := storyOf(ctx, t, h.story, "monster-turn-run", "alice")[before:]
	beats := storyBeats(ctx, t, h, "monster-turn-run", "alice")[before:]
	require.Equal(t, "clock:turn_ended", beats[0], "alice's own end-turn comes first: %v", beats)
	require.Equal(t, "alice", acts[0].GetClock().GetTurn().GetMember().GetId(), "the first turn passing is alice's own")
	require.NotContains(t, beats, "walk",
		"the shortbow reaches three cells out, so nothing closes the distance first: %v", beats)

	swing := slices.Index(beats, "attack")
	require.Positive(t, swing, "the skeleton swings inside this one call: %v", beats)
	require.Equal(t, "skel-1", acts[swing].GetAttack().GetBy().GetId(), "the swing is the skeleton's")
	require.Equal(t, "alice", acts[swing].GetAttack().GetTo().GetId())
	require.Equal(t, "dnd5e:weapons:shortbow", acts[swing].GetAttack().GetAttack().GetRef(), "it swings the bow it carries")
	// THE PICK IS WHY IT SWUNG, and it is on an act before the swing: the
	// creature's table rolled `attack` off its own default, which is what a
	// reader follows back when they ask why a monster did anything.
	pick := slices.IndexFunc(acts[:swing], func(act *storypb.Act) bool {
		return act.GetTableAnswer().GetWho().GetId() == "skel-1" && act.GetTableAnswer().GetWord() == "attack"
	})
	require.GreaterOrEqual(t, pick, 0, "the swing is preceded by the pick that chose it: %v", beats)

	closing := slices.IndexFunc(acts[swing:], func(act *storypb.Act) bool {
		return act.GetClock().GetMark() == storypb.ClockMark_CLOCK_MARK_TURN_ENDED &&
			act.GetClock().GetTurn().GetMember().GetId() == "skel-1"
	})
	require.Positive(t, closing, "the skeleton's own turn closes after the swing: %v", beats)
	require.Equal(t, "alice", acts[swing+closing].GetClock().GetTurn().GetNext().GetId(),
		"and names alice as next")

	require.Equal(t, "alice", endResp.GetNext(), "turn_ended{next: player} -- the fight hands cleanly back")
	require.True(t, endResp.GetRoundWrapped(), "a two-member fight wraps straight back to whoever led it")
}

// TestTheRunEndsWhenTheBossFalls is the journey's Done-when as one test
// (rpg-project#253, slice rpg-project#268): the locked door refuses the walk
// BY NAME, the lock is beaten server-side and the attempt narrated with its
// numbers, what the door revealed starts the fight, and the boss going down
// closes the encounter with a recorded outcome — on the world clock, with
// the beat order Kirk ruled (rpg-project#269 §6.6): down, fight over, ended.
func TestTheRunEndsWhenTheBossFalls(t *testing.T) {
	h := newAcceptanceHarness(t)
	ctx := auth.WithPlayerID(context.Background(), "player-alice")

	_, err := h.charRepo.Create(context.Background(), characterrepo.CreateInput{
		Character: &entities.Character{Data: armedFighter("alice", "player-alice")},
	})
	require.NoError(t, err)

	// The same tomb, with the second door locked at the reference tomb's DC
	// and the doom declared over the monster the launch is about to spawn —
	// an ending may name a member that joins later.
	world := buildTomb(t, func(in *tkdungeonspec.Compiled) {
		in.Field.Doors[1].State = tkencounter.DoorIsLocked(tkencounter.Lock{Approaches: []tkencounter.CheckApproach{{Ability: "dex", DC: 12}}})
	})
	// The skeleton is the boss: a launch declares boss-down over the one
	// placement that carries the flag, the way a compiled dungeon says it.
	skeleton := monsterAt("skel-1", refs.Monsters.Skeleton().String(), 19, 3)
	skeleton.Boss = true

	// Seat in the hall, on the locked door's row, with the door shut between
	// alice and the skeleton: no fight forms — the lock blocks sight.
	launched := h.launch(t, "doom-run", withMonsters(world, skeleton), seatAt("alice", 12, 3))
	require.Empty(t, launched.Formed, "the locked door is dark: nothing on the far side is in sight")

	// -- GetDoors: the live half of the atlas's doorways --
	doorsResp, err := h.handler.GetDoors(ctx, &sessionpb.GetDoorsRequest{Session: "doom-run", Member: "alice"})
	require.NoError(t, err)
	require.Len(t, doorsResp.GetDoors(), 2)
	byID := map[string]*sessionpb.DoorInfo{}
	for _, d := range doorsResp.GetDoors() {
		byID[d.GetDoor()] = d
	}
	require.Equal(t, sessionpb.DoorState_DOOR_STATE_OPEN, byID["entrance-hall"].GetState())
	require.Nil(t, byID["entrance-hall"].GetLock(), "an open door carries no lock")
	require.Equal(t, sessionpb.DoorState_DOOR_STATE_LOCKED, byID["hall-tomb"].GetState())
	require.Len(t, byID["hall-tomb"].GetLock().GetApproaches(), 1)
	require.Equal(t, int32(12), byID["hall-tomb"].GetLock().GetApproaches()[0].GetDc(), "the DC is public — full data until v1.0")

	// The locked crossing stops the route after its first completed step.
	stopped, err := h.handler.Move(ctx, &sessionpb.MoveRequest{
		Session: "doom-run", Member: "alice", Path: []*sessionpb.Position{pbAt(13, 3), pbAt(14, 3)},
	})
	require.NoError(t, err)
	require.Equal(t, sessionpb.MovementStatus_MOVEMENT_STATUS_STOPPED, stopped.GetStatus())
	require.Len(t, stopped.GetSteps(), 1)
	require.Contains(t, stopped.GetStopReason(), "hall-tomb")
	require.Contains(t, stopped.GetStopReason(), "DC 12")

	// -- the check rolls server-side: d20 max face 20 + dex 2 beats DC 12,
	// and a beaten lock OPENS the door --
	unlockResp, err := h.handler.Unlock(ctx, &sessionpb.UnlockRequest{
		Session: "doom-run", Member: "alice", Door: "hall-tomb",
	})
	require.NoError(t, err)
	require.True(t, unlockResp.GetBeaten())
	require.Equal(t, int32(22), unlockResp.GetTotal(), "the roll is public down to the number")
	require.Equal(t, int32(12), unlockResp.GetDc())
	require.Equal(t, sessionpb.DoorState_DOOR_STATE_OPEN, unlockResp.GetDoor().GetState())

	// The attempt is narrated with its author and its numbers, typed.
	var door *storypb.DoorAct
	for _, act := range storyOf(ctx, t, h.story, "doom-run", "alice") {
		if act.GetDoor() != nil {
			door = act.GetDoor()
		}
	}
	require.NotNil(t, door, "the door act reaches the wire typed")
	require.Equal(t, "hall-tomb", door.GetDoor())
	require.Equal(t, "open", door.GetState())
	require.Equal(t, "alice", door.GetBy().GetId(), "the story says whose hands")
	require.Equal(t, int32(12), door.GetRoll().GetAgainst())
	require.Equal(t, int32(22), door.GetRoll().GetTotal())
	require.True(t, door.GetRoll().GetBeaten())

	// -- what the door revealed started the fight: the sightline down row 3
	// reaches the skeleton through the pillar gap --
	turnResp, err := h.handler.Turn(ctx, &sessionpb.TurnRequest{Session: "doom-run", Member: "alice"})
	require.NoError(t, err)
	require.Equal(t, sessionpb.ClockKind_CLOCK_KIND_TURN, turnResp.GetClock(), "opening the door started the fight")

	// -- her turn: close to reach (five cells, within a fighter's 30 ft)
	// and put the boss down. The max-face roller crits: 2d8 maxed plus
	// strength is past a skeleton's whole pool in one swing.
	_, err = h.handler.Move(ctx, &sessionpb.MoveRequest{
		Session: "doom-run", Member: "alice",
		DeclarationId: currentDeclarationID(ctx, t, h.handler, "doom-run", "alice", sessionpb.Verb_VERB_MOVE),
		Path:          []*sessionpb.Position{pbAt(14, 3), pbAt(15, 3), pbAt(16, 3), pbAt(17, 3), pbAt(18, 3)},
	})
	require.NoError(t, err)

	attackResp, err := h.handler.Attack(ctx, &sessionpb.AttackRequest{
		Session: "doom-run", Attacker: "alice", Target: "skel-1",
		DeclarationId: currentDeclarationID(ctx, t, h.handler, "doom-run", "alice", sessionpb.Verb_VERB_ATTACK),
	})
	require.NoError(t, err)
	require.NotNil(t, attackResp.GetAttack(), "the swing resolved")

	// -- the run is over: the boss fell, the fight dissolved FIRST, and the
	// encounter closed on the world clock (ruling §6.6), with the outcome
	// recorded and readable forever --
	statusResp, err := h.handler.GetStatus(ctx, &sessionpb.GetStatusRequest{Session: "doom-run"})
	require.NoError(t, err)
	require.False(t, statusResp.GetOpen(), "the run is over and nobody had to say so")
	require.Equal(t, "boss-down", statusResp.GetOutcome().GetEnding())

	acts := storyOf(ctx, t, h.story, "doom-run", "alice")
	beats := storyBeats(ctx, t, h, "doom-run", "alice")
	require.GreaterOrEqual(t, len(beats), 5)
	tail := beats[len(beats)-4:]
	require.Equal(t, []string{"state:downed", "clock:fight_dissolved", "clock:ended", "state:experience"}, tail,
		"the ruled order: the body is news, the fight ends, then the run -- "+
			"and the party's receipt closes the act, because the settlement is "+
			"written at commit time after every beat the verb itself produced "+
			"(rpg-project#496, R5)")
	require.Equal(t, "skel-1", acts[len(acts)-4].GetState().GetParty().GetId(), "the body that fell is the boss")
	require.Equal(t, "defeat", acts[len(acts)-3].GetClock().GetDissolved().GetCause(), "nobody decided: the fight ended by defeat")

	// The typed ending carries the key a client maps to its sentence. It is
	// FOUND, not read off the end: since the experience settlement lands
	// after it, the ending is no longer the last act in the story, and a test
	// that assumed so would be asserting the settlement's position rather
	// than the ending's content.
	var ended *storypb.ClockEntry
	var gained *storypb.StateChange
	for _, act := range acts {
		if act.GetClock().GetMark() == storypb.ClockMark_CLOCK_MARK_ENDED {
			ended = act.GetClock()
		}
		if act.GetState().GetChange() == storypb.StateKind_STATE_KIND_EXPERIENCE {
			gained = act.GetState()
		}
	}
	require.NotNil(t, ended)
	require.Equal(t, "boss-down", ended.GetEnding(),
		"a client following the stream finally hears HOW the run ended")

	// -- and it hears that the fall PAID (rpg-project#496). The skeleton's
	// authored worth is 50 and alice is the whole roster, so she takes all of
	// it; the act names the monster as the cause and carries her new total,
	// which is the number the store now holds. Nothing she did asked for
	// this and no RPC could: experience is read-only over the wire, so this
	// act is the only way the table learns the sheet moved.
	require.NotNil(t, gained, "the receipt reaches the wire typed")
	require.Equal(t, "skel-1", gained.GetParty().GetId(), "the cause is the monster that fell")
	require.Len(t, gained.GetExperience(), 1, "one player on the roster, one share")
	require.Equal(t, "alice", gained.GetExperience()[0].GetCharacter())
	require.Equal(t, int32(50), gained.GetExperience()[0].GetAmount(), "a skeleton's whole worth, undivided")
	require.Equal(t, int32(50), gained.GetExperience()[0].GetTotal())

	// The total is not a claim the wire makes alone: the sheet was saved
	// before the beat was ever written, so the store agrees with it.
	stored, err := h.charRepo.Get(context.Background(), characterrepo.GetInput{ID: "alice"})
	require.NoError(t, err)
	require.Equal(t, 50, stored.Character.Data.Experience,
		"the beat's total is what the character store holds, not a number only the stream believes")

	// A closed run refuses verbs in FAILED_PRECONDITION's vocabulary.
	_, err = h.handler.Move(ctx, &sessionpb.MoveRequest{
		Session: "doom-run", Member: "alice", Path: []*sessionpb.Position{pbAt(17, 3)},
	})
	requireGRPCCode(t, err, codes.FailedPrecondition)
}
