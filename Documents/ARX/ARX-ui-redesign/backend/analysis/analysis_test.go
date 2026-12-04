package analysis

import (
	"math"
	"strings"
	"testing"

	"missioncontrol/backend/models/missionstate"
	"missioncontrol/backend/models/valve/valvestate"
)

// Ported from the frontend's tests/analysis.test.ts when the analysis moved
// here: the same cases, so the numbers did not change on the way.

// tAxis is 60 s at 10 Hz.
func tAxis() []int64 {
	t := make([]int64, 600)
	for i := range t {
		t[i] = int64(i) * 100
	}
	return t
}

func chanOf(id, unit string, f func(t float64) float64) *Channel {
	c := &Channel{ID: id, Label: id, Unit: unit, Group: "test"}
	for _, t := range tAxis() {
		c.Values = append(c.Values, float32(f(float64(t))))
	}
	return c
}

func testSeries(chans ...*Channel) *Series {
	t := tAxis()
	s := &Series{File: "test.arxlog", DurationMs: 59900, T: t, Channels: chans,
		State: make([]uint8, len(t)), Substate: make([]uint8, len(t))}
	for id := 0; id < 10; id++ {
		s.Valves = append(s.Valves, ValveTrack{ID: id, Name: "V" + string(rune('0'+id)), States: make([]uint8, len(t))})
	}
	return s
}

func near(t *testing.T, what string, got, want, tol float64) {
	t.Helper()
	if math.Abs(got-want) > tol {
		t.Errorf("%s = %v, want %v ± %v", what, got, want, tol)
	}
}

func TestWindowStatsOfARamp(t *testing.T) {
	ramp := chanOf("x", "bar", func(t float64) float64 { return t / 1000 })
	w := windowStats(tAxis(), ramp.Values, 10000, 20000)
	near(t, "min", w.Min, 10, 1e-6)
	near(t, "max", w.Max, 20, 1e-6)
	near(t, "mean", w.Mean, 15, 1e-6)
	near(t, "slope", w.Slope, 1, 1e-6)
	near(t, "delta", w.Delta, 10, 1e-6)
}

func TestWindowStatsSkipGaps(t *testing.T) {
	v := chanOf("x", "bar", func(t float64) float64 {
		if t < 30000 {
			return math.NaN()
		}
		return 5
	}).Values
	if windowStats(tAxis(), v, 0, 20000) != nil {
		t.Error("stats over a window with no reading")
	}
	if n := windowStats(tAxis(), v, 0, 40000).N; n != 101 {
		t.Errorf("n = %d", n)
	}
}

func TestResampleIsLinear(t *testing.T) {
	r := resample([]int64{0, 1000}, []float32{0, 10}, 0, 1000, 250)
	want := []float64{0, 2.5, 5, 7.5, 10}
	if len(r) != len(want) {
		t.Fatalf("%v", r)
	}
	for i := range want {
		near(t, "resampled", r[i], want[i], 1e-6)
	}
}

func TestCrossCorrelationFindsTheLag(t *testing.T) {
	pulse := func(t float64) float64 {
		return math.Exp(-math.Pow((t-25000)/3000, 2)) + 0.3*math.Sin(t/2100)
	}
	a := chanOf("a", "", pulse)
	b := chanOf("b", "", func(t float64) float64 { return pulse(t - 1500) }) // a, 1.5 s later
	x := crossCorrelate(tAxis(), a.Values, b.Values, 5000, 50000, 5000)
	if x == nil || x.Lag < 1400 || x.Lag > 1600 || x.R < 0.95 {
		t.Fatalf("%+v", x)
	}
	m := chanOf("m", "", func(t float64) float64 { return -math.Sin(t / 3000) })
	s := chanOf("s", "", func(t float64) float64 { return math.Sin(t / 3000) })
	if x := crossCorrelate(tAxis(), s.Values, m.Values, 0, 59000, 2000); x == nil || x.R > -0.95 {
		t.Fatalf("mirror %+v", x)
	}
}

// The vent opens at 20 s; the tank, flat at 40 bar with a little noise,
// falls 3 bar over the next two seconds.
func ventSeries() *Series {
	tank := chanOf("regOut", "bar", func(t float64) float64 {
		if t < 20000 {
			return 40 + 0.02*math.Sin(t)
		}
		return 40 - 3*math.Min(1, (t-20000)/2000)
	})
	s := testSeries(tank)
	for i, t := range s.T {
		if t >= 20000 {
			s.Valves[1].States[i] = uint8(valvestate.Opened)
		}
	}
	v, open := 1, true
	s.Commands = []Command{{T: 19900, Kind: "valve", Text: "Vent → Open", Valve: &v, Open: &open,
		Answer: "ack", From: "Cortex", AnswerT: 19930}}
	return s
}

func TestAValveMovingAndWhatTheTankDid(t *testing.T) {
	var moved, resp *Event
	ev := findEvents(ventSeries())
	for i := range ev {
		switch ev[i].Kind {
		case "valve":
			moved = &ev[i]
		case "response":
			resp = &ev[i]
		}
	}
	if moved == nil || moved.Title != "V1 opened" || moved.Detail != "commanded 100 ms before" {
		t.Fatalf("moved %+v", moved)
	}
	if resp == nil || resp.Channel != "regOut" || *resp.T2 != 22000 || !strings.Contains(resp.Title, "drop") {
		t.Fatalf("response %+v", resp)
	}
	near(t, "delta", *resp.Delta, -3, 0.05)
}

func TestNoiseIsNotAResponse(t *testing.T) {
	flat := chanOf("regOut", "bar", func(t float64) float64 { return 40 + 0.05*math.Sin(t/7) })
	if r := responseAt(tAxis(), flat, 20000, 26000); r != nil {
		t.Fatalf("%+v", r)
	}
}

func TestARefusalIsAWarningAndAStoppedReadingADropout(t *testing.T) {
	gone := chanOf("chamber", "bar", func(t float64) float64 {
		if t > 30000 && t < 35000 {
			return math.NaN()
		}
		return 1
	})
	s := testSeries(gone)
	s.Commands = []Command{{T: 1000, Kind: "fire", Text: "FIRE", Answer: "nack", From: "Cortex", AnswerT: 1040}}
	var cmd, drop *Event
	ev := findEvents(s)
	for i := range ev {
		switch ev[i].Kind {
		case "command":
			cmd = &ev[i]
		case "dropout":
			drop = &ev[i]
		}
	}
	if cmd.Severity != "warning" {
		t.Errorf("command %+v", cmd)
	}
	if drop == nil || drop.T != 30100 || *drop.T2 != 35000 {
		t.Fatalf("dropout %+v", drop)
	}
}

func TestPhasesAreTheStretchesOfOneState(t *testing.T) {
	s := testSeries()
	for i, t := range s.T {
		switch {
		case t < 10000:
			s.State[i] = 0
		case t < 30000:
			s.State[i] = 2
		default:
			s.State[i] = 4
		}
	}
	ps := phases(s)
	if len(ps) != 3 || ps[0].T0 != 0 || ps[1].State != 2 || ps[1].T0 != 10000 || ps[2].State != 4 || ps[2].T0 != 30000 {
		t.Fatalf("%+v", ps)
	}
	n := 0
	for _, e := range findEvents(s) {
		if e.Kind == "state" {
			n++
		}
	}
	if n != 2 {
		t.Errorf("%d state events", n)
	}
	if ev := findEvents(s); ev[0].Title != "Idle → Fill N2" {
		t.Errorf("title %q", ev[0].Title)
	}
	_ = missionstate.Idle
}

// 200 kgf for 10 s from T+20 s: 19.6 kN·s.
func TestTheSummaryFindsTheBurnAndItsImpulse(t *testing.T) {
	thrust := chanOf("thrust", "kgf", func(t float64) float64 {
		if t >= 20000 && t < 30000 {
			return 200
		}
		return 0
	})
	s := testSeries(thrust)
	if b := burn(s); b == nil || b.T0 != 20000 || b.T1 != 29900 || b.Peak != 200 {
		t.Fatalf("burn %+v", b)
	}
	m := map[string]string{}
	for _, x := range summarise(s) {
		m[x.Label] = x.Value
	}
	if !strings.Contains(m["Peak thrust"], "200 kgf") {
		t.Errorf("peak %q", m["Peak thrust"])
	}
	// 99.5 frames of 200 kgf: the trapezoid ramps in over the first one.
	if !strings.HasPrefix(m["Total impulse"], "19.5") {
		t.Errorf("impulse %q", m["Total impulse"])
	}
}

func TestDerivesTheTankRateAndTheBottleFlow(t *testing.T) {
	s := testSeries(
		chanOf("tankBottom", "bar", func(t float64) float64 { return t / 1000 }),
		chanOf("bottleWeight", "kg", func(t float64) float64 { return 30 - 0.05*t/1000 }),
	)
	withDerived(s)
	near(t, "tank rate", float64(s.Channel("tankRate").Values[300]), 1, 0.01)
	near(t, "N2O flow", float64(s.Channel("n2oFlow").Values[300]), 0.05, 0.001)
}

// A thinned window keeps each bucket's extremes: a one-frame spike in a
// thousand frames still reaches its height, and a quiet stretch stays a gap.
func TestAThinnedWindowKeepsTheSpike(t *testing.T) {
	n := 100000 // 1000 s at 100 Hz
	s := &Series{T: make([]int64, n)}
	c := &Channel{ID: "p", Values: make([]float32, n)}
	for i := range s.T {
		s.T[i] = int64(i) * 10
		c.Values[i] = 40
		if i >= 60000 && i < 70000 {
			c.Values[i] = gap
		}
	}
	c.Values[12345] = 75 // one frame
	s.Channels = []*Channel{c}

	w := window(s, 0, s.End(), 500, []string{"p"})
	if w.Raw || len(w.T) > 1000 || len(w.T) != len(w.Channels["p"]) {
		t.Fatalf("raw %v, %d rows, %d values", w.Raw, len(w.T), len(w.Channels["p"]))
	}
	peak, gaps := float32(0), 0
	for i, v := range w.Channels["p"] {
		if isGap(v) {
			gaps++
			if w.T[i] < 600000 || w.T[i] >= 700000 {
				t.Errorf("a gap at %d", w.T[i])
			}
		} else if v > peak {
			peak = v
		}
		if i > 0 && w.T[i] < w.T[i-1] {
			t.Fatalf("time goes back at %d", i)
		}
	}
	if peak != 75 {
		t.Errorf("the spike reads %v", peak)
	}
	if gaps == 0 {
		t.Error("the quiet stretch was filled in")
	}

	// Zoomed to two seconds: every frame, as recorded.
	z := window(s, 123000, 125000, 500, []string{"p"})
	if !z.Raw || len(z.T) != 201 || z.T[0] != 123000 || z.Channels["p"][45] != 75 {
		t.Fatalf("raw %v, %d rows, starts %d", z.Raw, len(z.T), z.T[0])
	}
}
