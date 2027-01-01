package session_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	storypb "github.com/KirkDiggler/rpg-api-protos/gen/go/dnd5e/api/session/v1alpha2"
)

// TestAcceptance_KeyedDoorStoryByRecipient compares each recipient's actual
// cursor suffix with their own history, not with the other recipient's view.
func TestAcceptance_KeyedDoorStoryByRecipient(t *testing.T) {
	s := newKeyedScene(t)
	s.holdKey("alice")
	s.stepToTheServantsDoor("alice")
	cursors := map[string]string{}
	before := map[string][]*storypb.Act{}
	for _, member := range []string{"alice", "bob"} {
		history := storyOf(s.ctx(member), t, s.h.story, s.run, member)
		require.NotEmpty(t, history)
		walk := walkBy(history, "alice")
		require.NotNil(t, walk, "%s sees the approach", member)
		require.Len(t, walk.GetWalk().GetPath(), 1)
		require.EqualValues(t, -5, walk.GetWalk().GetPath()[0].GetCell().GetX())
		require.EqualValues(t, 12, walk.GetWalk().GetPath()[0].GetCell().GetY())
		last := history[len(history)-1]
		require.True(t, last.GetRunEnd())
		require.NotEmpty(t, last.GetId())
		cursors[member], before[member] = last.GetId(), history
	}
	live := watchActs(s.ctx("alice"), t, s.h, s.run, "alice", func() {
		_, err := s.unlock("alice", twoWayDoor)
		require.NoError(t, err)
	})
	requireLiveIsStory(s.ctx("alice"), t, s.h, s.run, "alice", live)
	for _, member := range []string{"alice", "bob"} {
		t.Run(member, func(t *testing.T) {
			page, err := s.h.story.GetStory(s.ctx(member), &storypb.GetStoryRequest{Session: s.run, Member: member, AfterId: cursors[member]})
			require.NoError(t, err)
			require.False(t, page.GetMore())
			require.False(t, page.GetRestarted(), "the pre-unlock cursor was honored")
			suffix := page.GetActs()
			require.NotEmpty(t, suffix)
			history := storyOf(s.ctx(member), t, s.h.story, s.run, member)
			require.Len(t, history, len(before[member])+len(suffix))
			for i, a := range suffix {
				require.True(t, proto.Equal(a, history[len(before[member])+i]))
			}
			if member == "alice" {
				require.Len(t, live, len(suffix))
				for i := range live {
					require.True(t, proto.Equal(live[i], suffix[i]))
				}
			}
			var door *storypb.Act
			var ownCells, sharedCells, ticks int
			for i, a := range suffix {
				require.False(t, a.GetRefused(), "the personal suffix must not contain refused acts")
				require.Greater(t, a.GetId(), cursors[member])
				if i > 0 {
					require.GreaterOrEqual(t, a.GetId(), suffix[i-1].GetId())
					require.GreaterOrEqual(t, a.GetAt(), suffix[i-1].GetAt())
				}
				if a.GetDoor() != nil {
					require.Nil(t, door)
					door = a
				}
				if p := a.GetPerception(); p != nil && p.GetSense() == storypb.Sense_SENSE_CELLS {
					require.NotNil(t, door, "cells follow the opening")
					require.Equal(t, door.GetAct(), a.GetAct())
					if p.GetObserver().GetId() == member {
						ownCells++
						require.Empty(t, a.GetPerceived().GetVia())
					} else {
						sharedCells++
						require.Len(t, a.GetPerceived().GetVia(), 1)
						require.Equal(t, p.GetObserver().GetId(), a.GetPerceived().GetVia()[0].GetId())
					}
				}
				if a.GetClock().GetMark() == storypb.ClockMark_CLOCK_MARK_TICK {
					require.NotNil(t, door)
					require.Equal(t, door.GetAct(), a.GetAct())
					require.Greater(t, a.GetAt(), door.GetAt())
					ticks++
				}
			}
			require.NotNil(t, door, "opening must be in the personal suffix")
			require.Equal(t, twoWayDoor, door.GetDoor().GetDoor())
			require.Equal(t, "open", door.GetDoor().GetState())
			require.Equal(t, "alice", door.GetDoor().GetBy().GetId())
			require.Equal(t, heldKeyProp, door.GetDoor().GetKey())
			require.Nil(t, door.GetDoor().GetRoll())
			require.Positive(t, ownCells)
			require.Positive(t, sharedCells)
			require.Positive(t, ticks)
			last := suffix[len(suffix)-1]
			require.True(t, last.GetRunEnd())
			resumed, err := s.h.story.GetStory(s.ctx(member), &storypb.GetStoryRequest{Session: s.run, Member: member, AfterId: last.GetId()})
			require.NoError(t, err)
			require.False(t, resumed.GetRestarted(), "the last complete delivery cursor was honored")
			require.Empty(t, resumed.GetActs())
			require.False(t, resumed.GetMore())
		})
	}
}
