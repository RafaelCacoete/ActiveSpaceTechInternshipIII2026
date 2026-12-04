package main

import (
	"math"
	"path/filepath"
	"testing"
	"time"

	"missioncontrol/backend/models/command"
	"missioncontrol/backend/models/valve/valvestate"
	"missioncontrol/backend/parser"
	"missioncontrol/backend/recording"
)

// Feeds the generated frames back through ARX's own parser, which is what a
// replay does, and checks the mission reads the way it is meant to. A demo log
// nobody has decoded is a file of plausible-looking bytes.
func decode(t *testing.T, path string) map[float64]command.ParsedStatusResponse {
	t.Helper()

	recs, _, err := recording.ReadAll(path)
	if err != nil {
		t.Fatalf("read: %v", err)
	}

	p := parser.NewParser()
	out := make(map[float64]command.ParsedStatusResponse)

	for _, rec := range recs {
		if rec.Direction != recording.DirRX {
			continue
		}

		for _, b := range rec.Data {
			pkt, err := p.ParseByte(b)
			if err != nil {
				t.Fatalf("at %v: %v", rec.Offset, err)
			}
			if pkt == nil {
				continue
			}

			res, err := command.ResponseFromPacket(pkt, time.Now())
			if err != nil {
				t.Fatalf("at %v: %v", rec.Offset, err)
			}

			status, ok := res.Data.(command.ParsedStatusResponse)
			if !ok {
				t.Fatalf("at %v: got %T, want a rocket status", rec.Offset, res.Data)
			}
			out[rec.Offset.Seconds()] = status
		}
	}

	return out
}

// nearest returns the sample closest to t seconds.
func nearest(samples map[float64]command.ParsedStatusResponse, t float64) command.ParsedStatusResponse {
	best, bestDiff := command.ParsedStatusResponse{}, 1e9

	for at, s := range samples {
		if d := at - t; d < bestDiff && d > -bestDiff {
			if d < 0 {
				d = -d
			}
			if d < bestDiff {
				best, bestDiff = s, d
			}
		}
	}

	return best
}

func generate(t *testing.T) map[float64]command.ParsedStatusResponse {
	t.Helper()

	path := filepath.Join(t.TempDir(), "demo.arxlog")
	if err := write(path, 10, 1); err != nil {
		t.Fatalf("generate: %v", err)
	}

	return decode(t, path)
}

func TestEveryFrameParsesAsARocketStatus(t *testing.T) {
	samples := generate(t)

	// 375 s at 10 Hz, one ACK each.
	if len(samples) < 3700 {
		t.Errorf("got %d decoded frames, want one per poll", len(samples))
	}
}

func TestTheMissionRunsInOrder(t *testing.T) {
	samples := generate(t)

	for _, c := range []struct {
		at    float64
		state string
	}{
		{5, "Idle"},
		{35, "Fill N2"},
		{75, "Pre Pressurize"},
		{160, "Fill N2O"},
		{230, "Post Pressurize"},
		{255, "Armed"},
		{263, "Ignition"},
		{269, "Boost"},
		{290, "Coast"},
		{320, "Drogue Descent"},
		{340, "Main Descent"},
		{370, "Recovery"},
	} {
		if got := nearest(samples, c.at).OBC.State.String(); got != c.state {
			t.Errorf("at %.0f s the rocket is %q, want %q", c.at, got, c.state)
		}
	}
}

func TestTheNumbersMoveTheWayAFillDoes(t *testing.T) {
	samples := generate(t)

	bar := func(r command.Reading) float64 {
		if r == nil {
			t.Fatal("a reading came back nil; the demo fills every field")
		}
		return *r
	}

	idle := nearest(samples, 5)
	copv := nearest(samples, 50)
	ox := nearest(samples, 200)
	burn := nearest(samples, 269)

	// The COPV fills before anything else moves.
	if bar(copv.HydraFS.N2.Pressure) < 150 {
		t.Errorf("N2 is only at %.1f bar by the end of the COPV fill", bar(copv.HydraFS.N2.Pressure))
	}
	if bar(copv.HydraLF.TankBottomPressure) > 3 {
		t.Errorf("the ox tank moved during the COPV fill: %.1f bar", bar(copv.HydraLF.TankBottomPressure))
	}

	// The ox fill moves mass from the bottle into the tank and chills it.
	// The loadcells are plain numbers off the wire, not Readings: cortex has
	// no sentinel for a weight.
	if ox.LiftFS.N2OLoadcell >= idle.LiftFS.N2OLoadcell {
		t.Errorf("the bottle did not empty during the ox fill: %.2f kg then %.2f kg",
			idle.LiftFS.N2OLoadcell, ox.LiftFS.N2OLoadcell)
	}
	if *ox.HydraLF.ProbeThermo2 >= *idle.HydraLF.ProbeThermo2 {
		t.Error("the tank did not get colder during the ox fill")
	}

	// The tank chills bottom-first, so probe 5 leads probe 1.
	mid := nearest(samples, 140)
	if *mid.HydraLF.ProbeThermo2 > *mid.HydraUF.ProbeThermo1 {
		t.Errorf("the tank is chilling top-first: T1 %.1f, T5 %.1f",
			*mid.HydraUF.ProbeThermo1, *mid.HydraLF.ProbeThermo2)
	}

	// The burn: chamber lit, thrust on the cells, main open.
	if bar(burn.HydraLF.ChamberPressure) < 15 {
		t.Errorf("chamber pressure is %.1f bar mid-burn", bar(burn.HydraLF.ChamberPressure))
	}
	if *burn.HydraLF.ChamberTemperature < 1000 {
		t.Errorf("chamber temperature is %.0f C mid-burn", *burn.HydraLF.ChamberTemperature)
	}
	if burn.LiftR.Loadcell1 < 100 {
		t.Errorf("thrust is %.1f mid-burn", burn.LiftR.Loadcell1)
	}
}

func TestTheValvesDoWhatTheStateSays(t *testing.T) {
	samples := generate(t)

	open := func(v valvestate.ValveState) bool { return v == valvestate.Opened }

	if !open(nearest(samples, 40).HydraFS.N2.FillValve) {
		t.Error("the N2 fill valve is shut during the COPV fill")
	}
	if !open(nearest(samples, 269).HydraLF.MainValve) {
		t.Error("the main valve is shut during the burn")
	}
	if open(nearest(samples, 5).HydraLF.AbortValve) {
		t.Error("the abort valve is open on the pad")
	}
	if !open(nearest(samples, 255).HydraFS.QuickDC.N2Valve) {
		t.Error("the quick disconnects did not fire when armed")
	}
}

// The navigator flies the same mission: sitting on the pad tared and live,
// climbing hard in boost, stopping at apogee and back on the ground at
// touchdown. What the navigator panel and the launch charts replay.
func TestTheNavigatorFlies(t *testing.T) {
	samples := generate(t)
	alt := func(at float64) float64 {
		k := nearest(samples, at).Navigator.Kalman.Altitude
		if k == nil {
			t.Fatalf("no altitude at %v s", at)
		}
		return *k
	}

	pad := nearest(samples, 100).Navigator
	if !pad.Live || !pad.Tared || !pad.FilterValid || !pad.GPSFix {
		t.Errorf("navigator on the pad not live/tared/filtered/fixed: %+v", pad)
	}
	if a := alt(100); a < -1 || a > 1 {
		t.Errorf("altitude on the pad = %.1f m, want ~0", a)
	}

	boost := nearest(samples, 269).Navigator.Kalman
	if boost.AccelerationZ == nil || *boost.AccelerationZ < 3 {
		t.Errorf("boost acceleration = %v g, want several g", boost.AccelerationZ)
	}

	apogee := alt(305)
	if apogee < 1000 || alt(290) >= apogee || alt(320) >= apogee {
		t.Errorf("apogee %.0f m at 305 s is not the top of the flight", apogee)
	}
	if v := nearest(samples, 305).Navigator.Kalman.VelocityZ; v == nil || *v < -5 || *v > 5 {
		t.Errorf("velocity at apogee = %v m/s, want ~0", v)
	}

	if a := alt(365); a < -1 || a > 1 {
		t.Errorf("altitude after touchdown = %.1f m, want ~0", a)
	}
}

// The demo rocket stands upright on the pad and pitches over through the
// flight, so the 3D model on a replay has something to do.
func TestTheDemoRocketTurns(t *testing.T) {
	samples := generate(t)

	pad := nearest(samples, 100).Navigator.Orientation
	if pad == nil || pad.W < 0.999 {
		t.Fatalf("on the pad orientation = %+v, want upright", pad)
	}

	// Tilt of the body axis from vertical: cos(tilt) = 1 - 2(x^2 + y^2).
	tilt := func(at float64) float64 {
		o := nearest(samples, at).Navigator.Orientation
		if o == nil {
			t.Fatalf("no orientation at %v s", at)
		}
		return math.Acos(1-2*(o.X*o.X+o.Y*o.Y)) * 180 / math.Pi
	}
	if a, b := tilt(280), tilt(300); !(a > 2 && b > a) {
		t.Errorf("tilt at 280 s = %.1f deg, at 300 s = %.1f: want it growing through the coast", a, b)
	}
}
