package sim

import (
	"testing"

	"missioncontrol/backend/models/valve"
)

// A purge that does not seal bleeds the N2 line slowly through its seat, at
// a rate the leak test can measure; before, the fault left the line untouched.
func TestALeakyPurgeBleedsTheLineSlowly(t *testing.T) {
	for _, c := range []struct {
		name  string
		purge valve.Valve
		line  func(p *Plant) *float64
	}{
		{"N2", valve.N2Purge, func(p *Plant) *float64 { return &p.N2Line }},
		{"N2O", valve.N2OPurge, func(p *Plant) *float64 { return &p.N2OLine }},
	} {
		p := NewPlant(DefaultConfig(), 1, true)
		p.N2Connected, p.N2OConnected = false, false
		*c.line(p) = 35e5 + atmosphere
		p.Faults.LeakyValve[c.purge] = true
		start := *c.line(p)
		for i := 0; i < int(60/dt); i++ {
			p.Step()
		}
		rate := (start - *c.line(p)) / 1e5 / 60 // bar/s
		if rate < 0.005 || rate > 0.03 {
			t.Errorf("%s line lost %.4f bar/s through a leaky purge, want ~0.011", c.name, rate)
		}
	}
}

// A fill valve that does not seal shows on its line: on the rocket the line
// follows the COPV up as the leak fills it; off the rocket the hose fills to
// the bottle. Before, the line kept whatever it read when the valve closed.
func TestALeakyN2FillShowsOnItsLine(t *testing.T) {
	p := NewPlant(DefaultConfig(), 1, true)
	p.N2Connected = true
	p.Faults.LeakyValve[valve.N2Fill] = true
	p.N2Line = p.COPVPressure()
	before := p.N2Line
	for i := 0; i < int(5/dt); i++ {
		p.Step()
	}
	if p.N2Line <= before || p.N2Line < p.COPVPressure()-1 {
		t.Errorf("on the rocket: line %.2f bar (was %.2f), COPV %.2f",
			p.N2Line/1e5, before/1e5, p.COPVPressure()/1e5)
	}

	q := NewPlant(DefaultConfig(), 1, true)
	q.N2Connected = false
	q.Faults.LeakyValve[valve.N2Fill] = true
	for i := 0; i < int(30/dt); i++ {
		q.Step()
	}
	if b := q.N2BottlePressure(); q.N2Line < 0.99*b {
		t.Errorf("off the rocket: line %.2f bar, bottle %.2f", q.N2Line/1e5, b/1e5)
	}
}

func TestALeakyN2OFillFillsItsHose(t *testing.T) {
	p := NewPlant(DefaultConfig(), 1, true)
	p.N2OConnected = false
	p.Faults.LeakyValve[valve.N2OFill] = true
	// A servo at half travel passes a quarter of the flow: tau 8 s.
	for i := 0; i < int(60/dt); i++ {
		p.Step()
	}
	if b := p.Bottle.pressure(); p.N2OLine < 0.99*b {
		t.Errorf("line %.2f bar, bottle %.2f", p.N2OLine/1e5, b/1e5)
	}
}
