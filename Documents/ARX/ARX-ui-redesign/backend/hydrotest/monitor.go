package hydrotest

import (
	"math"

	"missioncontrol/backend/models/command"
	"missioncontrol/backend/models/valve"
	"missioncontrol/backend/models/valve/valvestate"
)

// Status says whether a section's rate can be read at all.
type Status string

const (
	StatusNone        Status = ""
	StatusOpen        Status = "open"        // a bounding valve is not closed
	StatusNoReading   Status = "noReading"   // the transducer has no value
	StatusSaturated   Status = "saturated"   // at the top of the transducer's range
	StatusUnpressured Status = "unpressured" // nothing in it to lose
	StatusCollecting  Status = "collecting"  // closed, not long enough to fit
	StatusSettling    Status = "settling"    // the temperature is still moving
	StatusMeasured    Status = "measured"    // the rate is the section's
)

// Finding is what the measurement shows. It is not a judgement of the loss.
type Finding string

const (
	FindingNone   Finding = ""     // nothing to report yet
	FindingLoss   Finding = "loss" // falling, beyond the measurement's uncertainty
	FindingStable Finding = "stable"
	FindingRise   Finding = "rise" // rising: something is feeding it
)

const (
	// A rate has to clear this many sigma to be called a loss or a rise. The
	// call is made afresh every second, so at 3 sigma a sealed tank was
	// called leaking for a moment in most 20-minute holds.
	significance = 4.0
	// Only a change faster than 1 bar in 10 minutes is called a loss or a rise
	// (Alex, 2026-11-16, first 20 min, then 10); slower ones are reported as their rate alone.
	reportBarS = 1.0 / 600
	// Once called, a loss or rise stays until its rate falls under this share of
	// reportBarS or exitSignificance sigma, so a rate near the line does not
	// flicker between two words every second.
	exitFrac         = 0.75
	exitSignificance = 2.0
	// A reading that goes missing, or a bounding valve that reads Unknown, for
	// no longer than this does not end the hold: one lost frame threw a long
	// hold away. A valve known open ends it at once.
	graceS = 3.0
	// A changed finding is shown once it has held this long, so one
	// second's fit does not change the word on the screen.
	confirmS = 4.0
	// Until the curvature window is full, a fitted settling term holds the
	// finding back for this many time constants: e^-3 is 5 % left. After that
	// the curvature alone says whether it is still settling.
	settledTaus = 3.0
	// A hold shorter than this says too little about any section.
	minHoldS = 10.0
	// Below this a transducer is reading its own zero.
	minPressureBar = 2.0
	// A transducer this close to full scale may have clipped.
	saturatedAt = 0.98
	// Bins kept per section: half an hour at one per second.
	maxBins = 1800
)

// ValveRef is a valve bounding a section, as the page draws it.
type ValveRef struct {
	ID     valve.Valve           `json:"id"`
	Name   string                `json:"name"`
	State  valvestate.ValveState `json:"state"`
	Closed bool                  `json:"closed"`
}

// SectionReport is one section's measurement, sent with every frame.
type SectionReport struct {
	ID       string     `json:"id"`
	Name     string     `json:"name"`
	Sensor   string     `json:"sensor"`
	Pressure *float64   `json:"pressure"`
	Status   Status     `json:"status"`
	Finding  Finding    `json:"finding"`
	Valves   []ValveRef `json:"valves"`
	// What ARX cannot see and the crew has to close by hand.
	ManualValves []string `json:"manualValves"`
	Note         string   `json:"note,omitempty"`

	HeldS float64 `json:"heldS"`
	// Drop since the hold began: positive is pressure lost.
	DropBar float64 `json:"dropBar"`
	Fit     *Fit    `json:"fit"`
	// Hold time at which it last stopped settling; 0 if it never settled.
	SettledAtS float64 `json:"settledAtS"`
	// The rate of p*T0/T: only where the section has thermocouples.
	TempCorrectedBarS *float64 `json:"tempCorrectedBarS"`
}

// Report is every section, on every frame.
type Report struct {
	Sections []SectionReport `json:"sections"`
}

type section struct {
	id, name, sensor string
	fullScale        float64
	note             string
	manual           []string
	valves           []valveDef
	pressure         func(*command.ParsedStatusResponse) *float64
	temperature      func(*command.ParsedStatusResponse) *float64

	held    []bin
	current bin
	second  int64
	started bool
	t0      float64
	cached  *cachedFit
	finding Finding
	// A finding that differs from the one shown, and since when.
	pending      Finding
	pendingSince float64
	// Whether it was settling at the last report, and the hold time when
	// settling was last seen to end (0 if it never settled).
	settling   bool
	settledAt  float64
	clearSince float64
	// When the reading or a valve state went missing, during a hold.
	lostAt float64
	lost   bool
}

type valveDef struct {
	id    valve.Valve
	name  string
	state func(*command.ParsedStatusResponse) valvestate.ValveState
}

type bin struct {
	t, p, temp float64
	n, nTemp   int
}

type cachedFit struct {
	fit       Fit
	corrected *float64
}

func vPressurizing(s *command.ParsedStatusResponse) valvestate.ValveState {
	return s.HydraUF.PressurizingValve
}
func vVent(s *command.ParsedStatusResponse) valvestate.ValveState  { return s.HydraUF.VentValve }
func vAbort(s *command.ParsedStatusResponse) valvestate.ValveState { return s.HydraLF.AbortValve }
func vMain(s *command.ParsedStatusResponse) valvestate.ValveState  { return s.HydraLF.MainValve }
func vN2Fill(s *command.ParsedStatusResponse) valvestate.ValveState {
	return s.HydraFS.N2.FillValve
}
func vN2Purge(s *command.ParsedStatusResponse) valvestate.ValveState {
	return s.HydraFS.N2.PurgeValve
}
func vN2OFill(s *command.ParsedStatusResponse) valvestate.ValveState {
	return s.HydraFS.N2O.FillValve
}
func vN2QD(s *command.ParsedStatusResponse) valvestate.ValveState { return s.HydraFS.QuickDC.N2Valve }
func vN2OQD(s *command.ParsedStatusResponse) valvestate.ValveState {
	return s.HydraFS.QuickDC.N2OValve
}

// The mean of a tank's five thermocouples, skipping those with no reading.
func tankTemperature(s *command.ParsedStatusResponse) *float64 {
	sum, n := 0.0, 0
	for _, r := range []*float64{
		s.HydraUF.ProbeThermo1, s.HydraUF.ProbeThermo2, s.HydraUF.ProbeThermo3,
		s.HydraLF.ProbeThermo1, s.HydraLF.ProbeThermo2,
	} {
		if r != nil {
			sum += *r
			n++
		}
	}
	if n == 0 {
		return nil
	}
	v := sum / float64(n)
	return &v
}

func newSections() []*section {
	return []*section{
		{
			// P1 N2 is after N2 Fill, before N2 Purge's tee (Alex, 2026-11-07): the
			// fill closes the bottle off, and the rocket's check valve the far end.
			id: "n2Line", name: "N2 ground line", sensor: "P1 N2", fullScale: 250,
			valves: []valveDef{
				{valve.N2Fill, "N2 Fill", vN2Fill},
				{valve.N2Purge, "N2 Purge", vN2Purge},
			},
			pressure: func(s *command.ParsedStatusResponse) *float64 { return s.HydraFS.N2.Pressure },
		},
		{
			// Leak-tested with N2 in it, not N2O (Alex, 2026-11-07).
			id: "n2oLine", name: "N2O ground line", sensor: "P2 N2O", fullScale: 100,
			note:   "Pressurise it with N2 for this test: with N2O in the line, pressure follows temperature and hides a leak.",
			manual: []string{"Hand valve feeding the N2O line"},
			// P2 N2O is on the bottle's side of N2O Fill; the purge tees in after the
			// fill, so it does not bound this section (Alex, 2026-11-07).
			valves: []valveDef{
				{valve.N2OFill, "N2O Fill", vN2OFill},
			},
			pressure:    func(s *command.ParsedStatusResponse) *float64 { return s.HydraFS.N2O.Pressure },
			temperature: func(s *command.ParsedStatusResponse) *float64 { return s.HydraFS.N2O.Temperature },
		},
		{
			id: "copv", name: "N2 tank (COPV)", sensor: "COPV", fullScale: 250,
			note: "Includes the regulator outlet, which the regulator keeps fed from here.",
			valves: []valveDef{
				{valve.N2Fill, "N2 Fill", vN2Fill},
				{valve.Pressurizing, "Pressurizing", vPressurizing},
			},
			pressure: func(s *command.ParsedStatusResponse) *float64 { return s.HydraUF.COPVPressure },
		},
		{
			id: "regOut", name: "Regulator outlet", sensor: "PI-UF", fullScale: 100,
			note: "The regulator feeds a leak here from the COPV, so read this with the COPV's rate.",
			valves: []valveDef{
				{valve.Pressurizing, "Pressurizing", vPressurizing},
			},
			pressure: func(s *command.ParsedStatusResponse) *float64 { return s.HydraUF.RegOutPressure },
		},
		{
			id: "tank", name: "N2O tank", sensor: "PI-LF", fullScale: 100,
			note: "Valid with N2 only: with liquid N2O in the tank, pressure follows temperature and hides a leak.",
			valves: []valveDef{
				{valve.Pressurizing, "Pressurizing", vPressurizing},
				{valve.Vent, "Vent", vVent},
				{valve.Abort, "Abort", vAbort},
				{valve.Main, "Main", vMain},
				{valve.N2OFill, "N2O Fill", vN2OFill},
			},
			pressure:    func(s *command.ParsedStatusResponse) *float64 { return s.HydraLF.TankBottomPressure },
			temperature: tankTemperature,
		},
		{
			id: "qd", name: "Quick-disconnect circuit", sensor: "P2 N2", fullScale: 100,
			manual: []string{"QD bottle hand valve"},
			valves: []valveDef{
				{valve.N2QuickDc, "N2 disconnect", vN2QD},
				{valve.N2OQuickDc, "N2O disconnect", vN2OQD},
			},
			pressure: func(s *command.ParsedStatusResponse) *float64 { return s.HydraFS.QuickDC.Pressure },
		},
	}
}

// Monitor watches every section all the time. A section is held from the moment
// every valve bounding it is known closed until one is not, or a reading goes
// away. It moves nothing.
//
// One per telemetry stream, and not safe for concurrent use.
type Monitor struct {
	sections []*section
	lastT    float64
	seen     bool
}

func NewMonitor() *Monitor {
	return &Monitor{sections: newSections()}
}

// Update takes one status at t seconds and returns every section's report.
func (m *Monitor) Update(t float64, st *command.ParsedStatusResponse) *Report {
	if st == nil {
		return nil
	}
	// A clock going backwards is a simulator reset: nothing before it counts.
	if m.seen && t < m.lastT {
		for _, s := range m.sections {
			s.reset()
		}
	}
	m.lastT, m.seen = t, true

	out := &Report{Sections: make([]SectionReport, 0, len(m.sections))}
	for _, s := range m.sections {
		out.Sections = append(out.Sections, s.update(t, st))
	}
	return out
}

func (s *section) reset() {
	s.held = nil
	s.current = bin{}
	s.started = false
	s.cached = nil
	s.finding = FindingNone
	s.pending = FindingNone
	s.settling, s.settledAt, s.clearSince = false, 0, 0
	s.lost = false
}

func (s *section) update(t float64, st *command.ParsedStatusResponse) SectionReport {
	r := SectionReport{
		ID: s.id, Name: s.name, Sensor: s.sensor, Note: s.note,
		ManualValves: s.manual,
		Pressure:     s.pressure(st),
		Valves:       make([]ValveRef, 0, len(s.valves)),
	}

	shut, open := true, false
	for _, v := range s.valves {
		state := v.state(st)
		closed := state == valvestate.Closed
		shut = shut && closed
		open = open || (state != valvestate.Closed && state != valvestate.Unknown)
		r.Valves = append(r.Valves, ValveRef{ID: v.id, Name: v.name, State: state, Closed: closed})
	}

	missing := StatusNone
	switch {
	case !shut:
		missing = StatusOpen
	case r.Pressure == nil:
		missing = StatusNoReading
	}
	if missing != StatusNone {
		// A gap of a few frames rides through, keeping the last measurement.
		if !open && s.started {
			if !s.lost {
				s.lost, s.lostAt = true, t
			}
			if t-s.lostAt <= graceS {
				return s.report(r, t)
			}
		}
		s.reset()
		r.Status = missing
		return r
	}
	s.lost = false

	switch {
	case *r.Pressure >= s.fullScale*saturatedAt:
		s.reset()
		r.Status = StatusSaturated
		return r
	case *r.Pressure < minPressureBar:
		s.reset()
		r.Status = StatusUnpressured
		return r
	}

	s.add(t, *r.Pressure, s.temperatureOf(st))
	return s.report(r, t)
}

// report fills in the hold's measurement as it stands at t.
func (s *section) report(r SectionReport, t float64) SectionReport {
	r.HeldS = t - s.t0
	if len(s.held) > 0 && r.Pressure != nil {
		r.DropBar = s.held[0].p - *r.Pressure
	}
	r.Status = StatusCollecting

	if s.cached == nil {
		return r
	}
	fit := s.cached.fit
	r.Fit = &fit
	r.TempCorrectedBarS = s.cached.corrected
	if r.HeldS < minHoldS {
		return r
	}

	early := r.HeldS < curvWindows[0] && fit.Tau > 0 && r.HeldS < settledTaus*fit.Tau
	if fit.Settling || early {
		s.settling, s.settledAt, s.clearSince = true, 0, 0
	} else if s.settling {
		// Settling ends once the curvature has been clear for confirmS, so it
		// does not flick between two words as it fades into the noise.
		if s.clearSince == 0 {
			s.clearSince = r.HeldS
		}
		if r.HeldS-s.clearSince >= confirmS {
			s.settling, s.settledAt = false, s.clearSince
		}
	}
	if s.settling {
		s.finding, s.pending = FindingNone, FindingNone
		r.Status = StatusSettling
		return r
	}
	r.SettledAtS = s.settledAt
	r.Status = StatusMeasured
	r.Finding = s.finding
	if r.Finding == FindingNone {
		r.Finding = FindingStable
	}
	return r
}

// judge updates the section's finding from a new fit at hold time t. The first
// finding of a hold shows at once; a change shows once it has held confirmS.
func (s *section) judge(t float64) {
	fit := s.cached.fit
	next := findingAfter(fit, s.finding)
	switch {
	case next == s.finding:
		s.pending = FindingNone
	case s.finding == FindingNone, decisive(fit, next):
		s.finding, s.pending = next, FindingNone
	case next != s.pending:
		s.pending, s.pendingSince = next, t
	case t-s.pendingSince >= confirmS:
		s.finding, s.pending = next, FindingNone
	}
}

// decisive is a loss or rise so far past the line that waiting to confirm it
// would only delay it.
func decisive(f Fit, n Finding) bool {
	if n != FindingLoss && n != FindingRise {
		return false
	}
	return math.Abs(f.Rate) > 2*math.Max(significance*f.Sigma, reportBarS)
}

func findingOf(f Fit) Finding { return findingAfter(f, FindingNone) }

// findingAfter is the finding of f for a section whose last one was prev: a
// loss or rise already called is kept until the rate is clearly back under the
// line, not the moment it touches it.
func findingAfter(f Fit, prev Finding) Finding {
	enter := math.Max(significance*f.Sigma, reportBarS)
	exit := math.Max(exitSignificance*f.Sigma, exitFrac*reportBarS)
	switch {
	case f.Rate < -enter, prev == FindingLoss && f.Rate < -exit:
		return FindingLoss
	case f.Rate > enter, prev == FindingRise && f.Rate > exit:
		return FindingRise
	}
	return FindingStable
}

func (s *section) temperatureOf(st *command.ParsedStatusResponse) *float64 {
	if s.temperature == nil {
		return nil
	}
	return s.temperature(st)
}

// add folds a reading into one-second bins and refits when a bin completes. The
// rate of a hold changes slowly, and a 20 Hz refit of half an hour's data would
// cost the whole frame.
func (s *section) add(t, p float64, temp *float64) {
	if !s.started {
		s.started = true
		s.t0 = t
		s.second = 0
	}
	sec := int64(t - s.t0)
	if sec != s.second && s.current.n > 0 {
		s.held = append(s.held, s.current.mean())
		if len(s.held) > maxBins {
			s.held = s.held[len(s.held)-maxBins:]
		}
		s.current = bin{}
		s.refit()
	}
	s.second = sec
	s.current.t += t - s.t0
	s.current.p += p
	s.current.n++
	if temp != nil {
		s.current.temp += *temp
		s.current.nTemp++
	}
}

func (b bin) mean() bin {
	out := bin{t: b.t / float64(b.n), p: b.p / float64(b.n), n: 1}
	if b.nTemp > 0 {
		out.temp = b.temp / float64(b.nTemp)
		out.nTemp = 1
	}
	return out
}

func (s *section) refit() {
	pts := make([]Point, len(s.held))
	for i, b := range s.held {
		pts[i] = Point{b.t, b.p}
	}
	fit, ok := fitHold(pts)
	if !ok {
		return
	}
	s.cached = &cachedFit{fit: fit, corrected: s.correctedRate()}
	if len(pts) > 0 && pts[len(pts)-1].T >= minHoldS-1 {
		s.judge(pts[len(pts)-1].T)
	}
}

// correctedRate fits p*T0/T: at fixed volume and mass, a gas's pressure follows
// its absolute temperature, so what is left is mass leaving. It stays beside the
// raw rate rather than replacing it, because a thermocouple lags the gas.
func (s *section) correctedRate() *float64 {
	const kelvin = 273.15
	pts := make([]Point, 0, len(s.held))
	t0 := 0.0
	for _, b := range s.held {
		if b.nTemp == 0 {
			return nil
		}
		if len(pts) == 0 {
			t0 = b.temp + kelvin
		}
		pts = append(pts, Point{b.t, b.p * t0 / (b.temp + kelvin)})
	}
	if len(pts) == 0 {
		return nil
	}
	f, ok := fitHold(pts)
	if !ok {
		return nil
	}
	return &f.Rate
}
