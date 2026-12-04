package hydrotest

import (
	"math"
	"math/rand"
	"testing"

	"missioncontrol/backend/models/command"
	"missioncontrol/backend/models/valve/valvestate"
)

func hold(seconds int, p func(t float64) float64, noise float64) []Point {
	r := rand.New(rand.NewSource(1))
	out := make([]Point, seconds)
	for i := range out {
		t := float64(i)
		out[i] = Point{t, p(t) + r.NormFloat64()*noise}
	}
	return out
}

func TestASteadyLeakIsMeasured(t *testing.T) {
	f, ok := fitHold(hold(120, func(t float64) float64 { return 47 - 0.01*t }, 0.02))
	if !ok {
		t.Fatal("no fit")
	}
	if math.Abs(f.Rate+0.01) > 0.0005 {
		t.Errorf("rate %.5f bar/s, want -0.01", f.Rate)
	}
	if f.Tau != 0 {
		t.Errorf("a straight line was given a settling time of %.0f s", f.Tau)
	}
	if findingOf(f) != FindingLoss {
		t.Errorf("finding %q", findingOf(f))
	}
}

// The reason the fit has an exponential at all: after a fast fill the COPV falls
// as it cools, and a straight line reads that as a leak.
func TestCoolingAfterAFillIsNotALeak(t *testing.T) {
	cooling := func(t float64) float64 { return 110 + 3*math.Exp(-t/60) }
	pts := hold(400, cooling, 0.05)

	line, _, _ := fitLinear(pts)
	if line.Rate > -0.002 {
		t.Fatalf("a straight line should be fooled here, got %.5f bar/s", line.Rate)
	}

	f, ok := fitHold(pts)
	if !ok {
		t.Fatal("no fit")
	}
	if f.Tau == 0 {
		t.Fatal("settling not recognised")
	}
	if f.Tau < 35 || f.Tau > 100 {
		t.Errorf("tau %.0f s, want about 60", f.Tau)
	}
	if findingOf(f) != FindingStable {
		t.Errorf("finding %q at %.5f +- %.5f bar/s", findingOf(f), f.Rate, f.Sigma)
	}
}

func TestALeakIsFoundUnderTheCooling(t *testing.T) {
	const leak = -0.005
	f, ok := fitHold(hold(600, func(t float64) float64 {
		return 110 + 3*math.Exp(-t/60) + leak*t
	}, 0.05))
	if !ok {
		t.Fatal("no fit")
	}
	if math.Abs(f.Rate-leak) > 2*f.Sigma {
		t.Errorf("rate %.5f +- %.5f bar/s, want %.5f", f.Rate, f.Sigma, leak)
	}
	if findingOf(f) != FindingLoss {
		t.Errorf("finding %q", findingOf(f))
	}
}

// A fixed hole empties a tank exponentially towards zero. That is a leak, and
// the settling term must not take it for cooling.
func TestAnOrificeLeakIsNotCalledSettling(t *testing.T) {
	f, ok := fitHold(hold(240, func(t float64) float64 { return 37 * math.Exp(-t/120) }, 0.02))
	if !ok {
		t.Fatal("no fit")
	}
	if f.Tau != 0 {
		t.Errorf("called settling, tau %.0f s, A %.1f bar", f.Tau, f.A)
	}
	if findingOf(f) != FindingLoss {
		t.Errorf("finding %q at %.4f bar/s", findingOf(f), f.Rate)
	}
	// What it is losing now, not its average since the start: 0.15 bar/s then,
	// 0.04 at the end of this hold, 0.06 over the last stretch.
	if f.FromS == 0 || f.Rate < -0.075 || f.Rate > -0.04 {
		t.Errorf("rate %.4f bar/s from %.0f s", f.Rate, f.FromS)
	}
}

func TestALeakThatStartsMidHoldReadsAtItsCurrentRate(t *testing.T) {
	f, ok := fitHold(hold(300, func(t float64) float64 {
		if t < 100 {
			return 40
		}
		return 40 - 0.02*(t-100)
	}, 0.01))
	if !ok {
		t.Fatal("no fit")
	}
	if math.Abs(f.Rate+0.02) > 0.001 {
		t.Errorf("rate %.4f bar/s from %.0f s, want -0.02", f.Rate, f.FromS)
	}
}

func TestQuietNoiseIsNotALoss(t *testing.T) {
	for seed := 0; seed < 20; seed++ {
		r := rand.New(rand.NewSource(int64(seed)))
		pts := make([]Point, 90)
		for i := range pts {
			pts[i] = Point{float64(i), 47.5 + r.NormFloat64()*0.05}
		}
		f, ok := fitHold(pts)
		if !ok {
			t.Fatal("no fit")
		}
		if got := findingOf(f); got != FindingStable {
			t.Errorf("seed %d: finding %q at %.5f +- %.5f", seed, got, f.Rate, f.Sigma)
		}
	}
}

func TestARisingSectionIsCalledRising(t *testing.T) {
	f, _ := fitHold(hold(120, func(t float64) float64 { return 20 + 0.01*t }, 0.02))
	if findingOf(f) != FindingRise {
		t.Errorf("finding %q", findingOf(f))
	}
}

func bar(v float64) *float64 { return &v }

// A rig with every valve shut and the tank at p.
func shutIn(p *float64) *command.ParsedStatusResponse {
	s := &command.ParsedStatusResponse{}
	s.HydraUF.PressurizingValve = valvestate.Closed
	s.HydraUF.VentValve = valvestate.Closed
	s.HydraLF.AbortValve = valvestate.Closed
	s.HydraLF.MainValve = valvestate.Closed
	s.HydraFS.N2O.FillValve = valvestate.Closed
	s.HydraLF.TankBottomPressure = p
	return s
}

func tankOf(t *testing.T, r *Report) SectionReport {
	t.Helper()
	for _, s := range r.Sections {
		if s.ID == "tank" {
			return s
		}
	}
	t.Fatal("no tank section")
	return SectionReport{}
}

func TestAHoldMeasuresOnlyWhileShutIn(t *testing.T) {
	m := NewMonitor()
	feed := func(from, to, rate float64) SectionReport {
		var last SectionReport
		for tt := from; tt < to; tt += 0.05 {
			last = tankOf(t, m.Update(tt, shutIn(bar(40+rate*(tt-from)))))
		}
		return last
	}

	if s := feed(0, 10, -0.02); s.Status != StatusCollecting {
		t.Errorf("after 10 s: %q", s.Status)
	}
	s := feed(10, 60, -0.02)
	if s.Status != StatusMeasured || s.Finding != FindingLoss {
		t.Errorf("after 60 s: %q / %q", s.Status, s.Finding)
	}
	if s.Fit == nil || math.Abs(s.Fit.Rate+0.02) > 0.002 {
		t.Errorf("fit %+v", s.Fit)
	}

	// The vent opens: the hold is over and the next one starts from nothing.
	open := shutIn(bar(30))
	open.HydraUF.VentValve = valvestate.Opened
	if s := tankOf(t, m.Update(60, open)); s.Status != StatusOpen || s.Fit != nil {
		t.Errorf("vent open: %q fit %+v", s.Status, s.Fit)
	}
	if s := tankOf(t, m.Update(60.05, shutIn(bar(30)))); s.Status != StatusCollecting || s.HeldS != 0 {
		t.Errorf("shut again: %q held %.1f", s.Status, s.HeldS)
	}
}

// Shut must be known: a valve ARX has no state for cannot bound a measurement.
func TestAnUnknownValveIsNotShut(t *testing.T) {
	s := shutIn(bar(40))
	s.HydraLF.MainValve = valvestate.Unknown
	if got := tankOf(t, NewMonitor().Update(0, s)).Status; got != StatusOpen {
		t.Errorf("status %q", got)
	}
}

// A frame or two without a reading, or with a valve state lost, keeps the hold:
// one missed frame a minute kept a long hold from ever forming (2026-11-16).
func TestAShortDropoutKeepsTheHold(t *testing.T) {
	m := NewMonitor()
	for tt := 0.0; tt < 30; tt += 0.05 {
		m.Update(tt, shutIn(bar(40)))
	}
	if got := tankOf(t, m.Update(30, shutIn(nil))); got.HeldS < 29 || got.Fit == nil {
		t.Errorf("one missing reading: held %.1f fit %+v", got.HeldS, got.Fit)
	}
	unknown := shutIn(bar(40))
	unknown.HydraLF.MainValve = valvestate.Unknown
	if got := tankOf(t, m.Update(30.05, unknown)); got.HeldS < 29 {
		t.Errorf("one unknown valve: held %.1f", got.HeldS)
	}
	if got := tankOf(t, m.Update(30.1, shutIn(bar(40)))); got.HeldS < 29 {
		t.Errorf("after the gap: held %.1f", got.HeldS)
	}
}

func TestAMissingReadingEndsTheHold(t *testing.T) {
	m := NewMonitor()
	for tt := 0.0; tt < 30; tt += 0.05 {
		m.Update(tt, shutIn(bar(40)))
	}
	var got SectionReport
	for tt := 30.0; tt < 34; tt += 0.05 {
		got = tankOf(t, m.Update(tt, shutIn(nil)))
	}
	if got.Status != StatusNoReading {
		t.Errorf("status %q", got.Status)
	}
	if got := tankOf(t, m.Update(34.05, shutIn(bar(40)))); got.HeldS != 0 {
		t.Errorf("held %.1f s across a dropout", got.HeldS)
	}
}

// A valve known open ends the hold at once: gas is moving.
func TestAnOpenValveEndsTheHoldAtOnce(t *testing.T) {
	m := NewMonitor()
	for tt := 0.0; tt < 30; tt += 0.05 {
		m.Update(tt, shutIn(bar(40)))
	}
	open := shutIn(bar(40))
	open.HydraLF.MainValve = valvestate.Opening
	if got := tankOf(t, m.Update(30, open)); got.Status != StatusOpen || got.Fit != nil {
		t.Errorf("opening: %q fit %+v", got.Status, got.Fit)
	}
}

// Only more than 1 bar in 10 minutes is called a loss or a rise (Alex,
// 2026-11-16), and once called it holds until the rate is clearly back under.
func TestOnlyMoreThanABarIn10MinutesIsCalled(t *testing.T) {
	limit := 1.0 / 600
	for _, c := range []struct {
		rate float64
		want Finding
	}{
		{-2 * limit, FindingLoss},
		{-0.5 * limit, FindingStable},
		{2 * limit, FindingRise},
		{0.5 * limit, FindingStable},
	} {
		if got := findingOf(Fit{Rate: c.rate, Sigma: 1e-6}); got != c.want {
			t.Errorf("%.5f bar/s: %q, want %q", c.rate, got, c.want)
		}
	}
	just := Fit{Rate: -0.9 * limit, Sigma: 1e-6}
	if got := findingAfter(just, FindingLoss); got != FindingLoss {
		t.Errorf("a called loss dropped at 0.9 of the line: %q", got)
	}
	if got := findingAfter(just, FindingStable); got != FindingStable {
		t.Errorf("0.9 of the line called from stable: %q", got)
	}
	if got := findingAfter(Fit{Rate: -0.5 * limit, Sigma: 1e-6}, FindingLoss); got != FindingStable {
		t.Errorf("half the line still a loss: %q", got)
	}
}

func TestASensorAtFullScaleOrZeroMeasuresNothing(t *testing.T) {
	if got := tankOf(t, NewMonitor().Update(0, shutIn(bar(99.5)))).Status; got != StatusSaturated {
		t.Errorf("at full scale: %q", got)
	}
	if got := tankOf(t, NewMonitor().Update(0, shutIn(bar(0.2)))).Status; got != StatusUnpressured {
		t.Errorf("at zero: %q", got)
	}
}

func TestASimulatorResetStartsOver(t *testing.T) {
	m := NewMonitor()
	for tt := 0.0; tt < 30; tt += 0.05 {
		m.Update(tt, shutIn(bar(40)))
	}
	if got := tankOf(t, m.Update(0, shutIn(bar(40)))); got.HeldS != 0 || got.Fit != nil {
		t.Errorf("after a reset: held %.1f fit %+v", got.HeldS, got.Fit)
	}
}

func TestTemperatureCorrectionRemovesAThermalDrift(t *testing.T) {
	m := NewMonitor()
	var s SectionReport
	for tt := 0.0; tt < 120; tt += 0.05 {
		// Sealed gas cooling a tenth of a kelvin every four seconds.
		temp := 20 - 0.025*tt
		st := shutIn(bar(40 * (temp + 273.15) / 293.15))
		st.HydraUF.ProbeThermo1 = bar(temp)
		s = tankOf(t, m.Update(tt, st))
	}
	if s.Fit == nil || s.Fit.Rate > -0.002 {
		t.Fatalf("raw rate should show the drift: %+v", s.Fit)
	}
	if s.TempCorrectedBarS == nil || math.Abs(*s.TempCorrectedBarS) > 0.0002 {
		t.Errorf("corrected rate %v", s.TempCorrectedBarS)
	}
}

// The N2O line is leak-tested with N2 in it (Alex, 2026-11-07): read on P2 N2O,
// on the bottle's side of N2O Fill, so N2O Fill and the hand valve bound it and
// the purge, teed in after the fill, does not.
func TestTheN2OLineIsASection(t *testing.T) {
	m := NewMonitor()
	var s SectionReport
	for tt := 0.0; tt < 80; tt += 0.05 {
		st := &command.ParsedStatusResponse{}
		st.HydraFS.N2O.FillValve = valvestate.Closed
		st.HydraFS.N2O.PurgeValve = valvestate.Closed
		st.HydraFS.N2O.Pressure = bar(30 - 0.01*tt)
		for _, r := range m.Update(tt, st).Sections {
			if r.ID == "n2oLine" {
				s = r
			}
		}
	}
	if s.ID != "n2oLine" || s.Sensor != "P2 N2O" {
		t.Fatalf("section %+v", s)
	}
	if len(s.ManualValves) == 0 {
		t.Error("no hand valve for the crew to close")
	}
	if s.Status != StatusMeasured || s.Finding != FindingLoss {
		t.Errorf("%q / %q", s.Status, s.Finding)
	}
	if s.Fit == nil || math.Abs(s.Fit.Rate+0.01) > 0.001 {
		t.Errorf("fit %+v", s.Fit)
	}

	// The purge is after the fill: opening it does not end the hold.
	st := &command.ParsedStatusResponse{}
	st.HydraFS.N2O.FillValve = valvestate.Closed
	st.HydraFS.N2O.PurgeValve = valvestate.Opened
	st.HydraFS.N2O.Pressure = bar(29.2)
	for _, r := range m.Update(80, st).Sections {
		if r.ID == "n2oLine" && r.Status == StatusOpen {
			t.Error("the purge ended a hold it does not bound")
		}
	}

	// The fill does.
	st.HydraFS.N2O.FillValve = valvestate.Opened
	for _, r := range m.Update(80.05, st).Sections {
		if r.ID == "n2oLine" && r.Status != StatusOpen {
			t.Errorf("fill open: %q", r.Status)
		}
	}
}

// The rate is the leak now. Over the whole hold, ten minutes of an old rate kept
// a changed leak hidden for minutes (Alex, 2026-11-10).
func TestAChangedLeakIsReadWithinAMinute(t *testing.T) {
	for _, c := range []struct {
		name          string
		before, after float64
	}{
		{"slows", -0.01, -0.002},
		{"stops", -0.01, 0},
		{"starts", 0, -0.005},
	} {
		p := func(t float64) float64 {
			if t < 600 {
				return 47 + c.before*t
			}
			return 47 + c.before*600 + c.after*(t-600)
		}
		pts := hold(660, p, 0.02)
		f, ok := fitHold(pts)
		if !ok {
			t.Fatal("no fit")
		}
		if math.Abs(f.Rate-c.after) > 0.001 {
			t.Errorf("%s: 60 s after the change, rate %.4f bar/s from %.0f s, want %.4f",
				c.name, f.Rate, f.FromS, c.after)
		}
	}
}

// The rate is read over a fixed rolling window ending at the newest point.
func TestTheRateIsReadOverTheLastWindow(t *testing.T) {
	f, ok := fitHold(hold(600, func(t float64) float64 { return 47 - 0.003*t }, 0.05))
	if !ok {
		t.Fatal("no fit")
	}
	if want := 599 - rateWindowS; math.Abs(f.FromS-want) > 1 {
		t.Errorf("rate from %.0f s, want %.0f", f.FromS, want)
	}
	if math.Abs(f.Rate+0.003) > 2*f.Sigma {
		t.Errorf("rate %.5f +- %.5f, want -0.003", f.Rate, f.Sigma)
	}
}

// The second derivative tells settling from a leak once the curvature window
// is full.
func TestCurvatureSaysWhetherItIsStillSettling(t *testing.T) {
	cooling := func(tau float64) func(float64) float64 {
		return func(t float64) float64 { return 110 + 3*math.Exp(-t/tau) }
	}
	for _, c := range []struct {
		name     string
		seconds  int
		p        func(float64) float64
		settling bool
	}{
		{"cooling, 2 tau in", 120, cooling(60), true},
		{"cooling, 10 tau in", 600, cooling(60), false},
		{"slow cooldown, 1 tau in", 200, cooling(200), true},
		{"sealed", 600, func(float64) float64 { return 47 }, false},
		{"steady leak", 600, func(t float64) float64 { return 47 - 0.003*t }, false},
		{"leak speeding up", 300, func(t float64) float64 { return 47 - 1e-5*t*t }, false},
		{"orifice emptying the tank", 300, func(t float64) float64 { return 47 * math.Exp(-t/150) }, false},
	} {
		// A 1 s bin averages ~20 readings quantised to 0.01 bar, so ~0.001 bar
		// of noise; 0.003 is pessimistic.
		f, ok := fitHold(hold(c.seconds, c.p, 0.003))
		if !ok {
			t.Fatalf("%s: no fit", c.name)
		}
		if f.Settling != c.settling {
			t.Errorf("%s: settling %v, want %v (curv %.2g +- %.2g bar/s2)",
				c.name, f.Settling, c.settling, f.Curv, f.CurvSigma)
		}
	}
}

// A slow cooldown used to be called a loss until the exponential showed. The
// curvature holds it as settling instead.
func TestASlowCooldownIsSettlingNotALoss(t *testing.T) {
	pts := hold(300, func(t float64) float64 { return 110 + 3*math.Exp(-t/200) }, 0.01)
	for _, end := range []int{90, 150, 300} {
		f, ok := fitHold(pts[:end])
		if !ok {
			t.Fatal("no fit")
		}
		if !f.Settling && findingOf(f) == FindingLoss {
			t.Errorf("%d s in: called a loss at %.5f bar/s, curv %.2g +- %.2g",
				end, f.Rate, f.Curv, f.CurvSigma)
		}
	}
}

// The sim N2 line 42 s after a fill (2026-11-26): 40 bar levelling off to 35,
// a fast and a slow settling. It was called a loss: the parabola's slope at the
// newest point read flat, and its misfit was counted as noise.
func TestASettlingLineAfterAFillIsNotALoss(t *testing.T) {
	p := func(t float64) float64 { return 35 + 4.4*math.Exp(-t/7) + 0.6*math.Exp(-t/40) }
	pts := hold(43, p, 0.003)
	for i := range pts {
		pts[i].P = math.Round(pts[i].P*100) / 100
	}
	f, ok := fitHold(pts)
	if !ok {
		t.Fatal("no fit")
	}
	if !f.Settling {
		t.Errorf("not settling: curv %.2g +- %.2g, rate %.4f", f.Curv, f.CurvSigma, f.Rate)
	}
}

// Settling ends once the curve has flattened, not a window's length later: a
// 60 s window alone held a 10 s cooldown as settling for two minutes.
func TestSettlingEndsWhenTheCurveFlattens(t *testing.T) {
	p := func(t float64) float64 { return 35 + 5*math.Exp(-t/10) }
	pts := hold(80, p, 0.003)
	for i := range pts {
		pts[i].P = math.Round(pts[i].P*100) / 100
	}
	f, ok := fitHold(pts)
	if !ok {
		t.Fatal("no fit")
	}
	if f.Settling || findingOf(f) != FindingStable {
		t.Errorf("80 s in (8 tau): settling %v, finding %q, rate %.5f", f.Settling, findingOf(f), f.Rate)
	}
}
