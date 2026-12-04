package command

import (
	"missioncontrol/backend/models/packet/communicatorid"
	"missioncontrol/backend/models/packet/payload"
	"testing"
)

// board_health_t carries deciseconds with two reserved values at the top, and
// the difference between them is what the ground says out loud: a board that
// has gone quiet has failed, a board that never spoke is miswired.

func TestBoardHealthIsOnePerHydraInWireOrderThenNavigator(t *testing.T) {
	r := &payload.RocketData{}
	r.HydraAgeDS = [communicatorid.HydraCount]uint8{0, 1, 2, 3}
	r.NavigatorAgeDS = 4

	got := boardHealthFromRocketData(r)
	if len(got) != communicatorid.HydraCount+1 {
		t.Fatalf("got %d boards, want %d", len(got), communicatorid.HydraCount+1)
	}

	// HYDRA_ID order, which is the board id order and not alphabetical: the
	// index IS the board, so a reordering here renames every reading. The
	// navigator comes last, from navigator_age_ds.
	want := []string{"HydraUF", "HydraLF", "HydraN2", "HydraN2O", "Navigator"}
	for i, name := range want {
		if got[i].Board != name {
			t.Errorf("board %d = %q, want %q", i, got[i].Board, name)
		}
		if got[i].AgeS == nil || *got[i].AgeS != float64(i)/10 {
			t.Errorf("%s age = %v, want %v s", name, got[i].AgeS, float64(i)/10)
		}
	}
}

func TestBoardHealthLivenessMatchesCortex(t *testing.T) {
	for _, c := range []struct {
		age  uint8
		live bool
	}{
		{0, true},
		{payload.BoardStaleDS - 1, true},
		{payload.BoardStaleDS, false}, // the threshold itself is already stale
		{payload.BoardAgeMax, false},
		{payload.BoardAgeNever, false},
	} {
		r := &payload.RocketData{}
		r.HydraAgeDS[0] = c.age

		if got := boardHealthFromRocketData(r)[0].Live; got != c.live {
			t.Errorf("age %d ds: live = %v, want %v", c.age, got, c.live)
		}
	}
}

// BOARD_AGE_NEVER is not 25.5 s of silence and must not be rendered as a
// number: nothing has ever answered on that route, which is a different fault
// with a different fix.
func TestBoardNeverHeardHasNoAge(t *testing.T) {
	r := &payload.RocketData{}
	r.HydraAgeDS[0] = payload.BoardAgeNever

	h := boardHealthFromRocketData(r)[0]
	if h.AgeS != nil {
		t.Errorf("age = %v, want nil for a board that never answered", *h.AgeS)
	}
	if h.Saturated {
		t.Error("a board that never answered is not a saturated age")
	}
}

// BOARD_AGE_MAX is a floor, not a measurement: 25.4 s and ten minutes report
// the same byte, so the page must not claim the board has been gone 25.4 s.
func TestSaturatedAgeIsFlagged(t *testing.T) {
	r := &payload.RocketData{}
	r.HydraAgeDS[0] = payload.BoardAgeMax

	h := boardHealthFromRocketData(r)[0]
	if !h.Saturated {
		t.Error("BOARD_AGE_MAX must be flagged as a floor")
	}
	if h.AgeS == nil || *h.AgeS != 25.4 {
		t.Errorf("age = %v, want 25.4 s", h.AgeS)
	}
	if h := boardHealthFromRocketData(&payload.RocketData{})[0]; h.Saturated {
		t.Error("a fresh board must not be flagged as saturated")
	}
}

// The navigator's age is the same byte with the same reserved values, so its
// chip must say "never" for a navigator cortex has not heard.
func TestNavigatorHealthUsesTheSameSemantics(t *testing.T) {
	r := &payload.RocketData{}
	r.NavigatorAgeDS = payload.BoardAgeNever

	nav := boardHealthFromRocketData(r)[communicatorid.HydraCount]
	if nav.Board != "Navigator" || nav.AgeS != nil || nav.Live {
		t.Errorf("never-heard navigator = %+v", nav)
	}

	r.NavigatorAgeDS = payload.BoardStaleDS
	nav = boardHealthFromRocketData(r)[communicatorid.HydraCount]
	if nav.Live || nav.AgeS == nil {
		t.Errorf("stale navigator = %+v, want an age and not live", nav)
	}
}
