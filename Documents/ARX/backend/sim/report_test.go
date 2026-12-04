package sim

import (
	"math"
	"os"
	"testing"

	"missioncontrol/backend/models/command"
	"missioncontrol/backend/models/packet/programid"
	"missioncontrol/backend/models/valve"
	"missioncontrol/backend/models/valve/valveoverride"
)

// TestReport flies the INVICTUS II pad procedure through the firmware cortex
// and prints what the plant did: the numbers to hold against the propulsion
// team's data (and ARX/Unknowns.md). It checks nothing; run it with
//
//	SIM_REPORT=1 go test ./sim -run Report -v
func TestReport(t *testing.T) {
	if os.Getenv("SIM_REPORT") == "" {
		t.Skip("set SIM_REPORT=1 to print the simulator's report")
	}
	for _, c := range []struct {
		name string
		sc   Scenario
		weak bool
	}{
		{"static fire", StaticFire, false},
		{"static fire, weak regulator", StaticFire, true},
		{"launch", Launch, false},
	} {
		t.Run(c.name, func(t *testing.T) { report(t, c.sc, c.weak) })
	}
}

func report(t *testing.T, sc Scenario, weak bool) {
	s := stopped(t, sc)
	p := s.plant
	bar := func(pa float64) float64 { return (pa - atmosphere) / 1e5 }
	s.advance(1)

	// Fill N2 (INVICTUS II: FILL_COPV 200; the lessons use 150).
	s.send(t, fill(programid.FillN2, 0, 150, 0, 0))
	t0 := p.T
	peakC := 0.0
	for i := 0; i < 6000 && !(s.sub() == subIdle && p.T-t0 > 1); i++ {
		s.advance(0.1)
		peakC = math.Max(peakC, p.COPV.T-kelvin)
	}
	t.Logf("Fill N2 to 150 bar: %.0f s, COPV gas peaked at %.0f C; N2 bottle now %.0f bar", p.T-t0, peakC, bar(p.N2BottlePressure()))
	s.advance(120)
	t.Logf("  two minutes later: COPV %.1f bar at %.1f C (cortex substate %d)", bar(p.COPVPressure()), p.COPV.T-kelvin, s.sub())

	// FILL_N_PRE: trigger 7, target 5.
	s.send(t, fill(programid.PrePressurize, 7, 5, 0, 0))
	peak := 0.0
	for i := 0; i < 300; i++ {
		s.advance(0.1)
		peak = math.Max(peak, bar(p.TankPressure()))
	}
	t.Logf("Pre Pressurize 7/5: peaked at %.1f bar, settled at %.1f bar", peak, bar(p.TankPressure()))

	// FILL_N2O: trigger 38, target 35; vent only with the supply at 7 C or
	// more, never below 2 C.
	s.send(t, fill(programid.FillN2O, 38, 35, 2, 7))
	t0 = p.T
	b0 := p.Bottle.M
	minT, minProbe, maxP := 99.0, 99.0, 0.0
	for i := 0; i < 3600 && p.VentPlume != PlumeWhite; i++ {
		s.advance(1)
		minT = math.Min(minT, p.Ox.T-kelvin)
		for id := TProbe1; id <= TProbe5; id++ {
			minProbe = math.Min(minProbe, p.Temperature(id))
		}
		if p.T-t0 > 60 {
			maxP = math.Max(maxP, bar(p.TankPressure()))
		}
	}
	t.Logf("Fill N2O 38/35: white plume after %.1f min, %.2f kg in the tank (%.2f kg off the bottle), level %.0f %%, tank %.1f bar / %.1f C (coldest %.1f C, probes %.1f C; pad: about -20 C), band peak %.1f bar",
		(p.T-t0)/60, p.Ox.M, b0-p.Bottle.M, 100*p.LiquidLevel(), bar(p.TankPressure()), p.Ox.T-kelvin, minT, minProbe, maxP)

	// Close off: STOP, purge both lines, disconnect, post-pressurise.
	s.send(t, &command.StopCommand{})
	for _, v := range []valve.Valve{valve.N2OPurge, valve.N2Purge} {
		s.send(t, &command.UpdateValveCommand{Valve: v, Override: valveoverride.Open})
	}
	s.advance(15)
	for _, v := range []valve.Valve{valve.N2OPurge, valve.N2Purge} {
		s.send(t, &command.UpdateValveCommand{Valve: v, Override: valveoverride.Closed})
	}
	for _, v := range []valve.Valve{valve.N2OQuickDc, valve.N2QuickDc} {
		s.send(t, &command.UpdateValveCommand{Valve: v, Override: valveoverride.Open})
	}
	s.advance(2)
	for _, v := range []valve.Valve{valve.N2OQuickDc, valve.N2QuickDc} {
		s.send(t, &command.UpdateValveCommand{Valve: v, Override: valveoverride.Closed})
	}
	t.Logf("Disconnect: N2 %v, N2O %v (still connected = true)", p.N2Connected, p.N2OConnected)
	s.send(t, fill(programid.PostPressurize, 52, 50, 0, 0))
	t0 = p.T
	for i := 0; i < 600 && bar(p.TankPressure()) < 50; i++ {
		s.advance(0.1)
	}
	s.advance(5)
	t.Logf("Post Pressurize 52/50: %.1f s to 50 bar; tank %.1f bar, COPV %.1f bar", p.T-t0-5, bar(p.TankPressure()), bar(p.COPVPressure()))
	if weak {
		s.Apply(Control{Action: "fault", Fault: "regulator_weak", On: true})
	}

	// Arm, key, fire.
	s.send(t, &command.ArmCommand{})
	s.Apply(Control{Action: "key", On: true})
	s.send(t, &command.FireCommand{})
	oxAtFire := p.Ox.M
	fuelAtFire := p.FuelKg()
	var burnS, impulse, peakF, peakPc, minTank, sumOF, nOF float64
	minTank = 1e9
	maxTank := 0.0
	burnStart := -1.0
	for i := 0; i < 4000; i++ {
		s.step()
		if p.Burning {
			if burnStart < 0 {
				burnStart = p.T
			}
			burnS += dt
			minTank = math.Min(minTank, bar(p.TankPressure()))
			maxTank = math.Max(maxTank, bar(p.TankPressure()))
			if p.FuelFlow > 0 {
				sumOF += p.OxFlow / p.FuelFlow
				nOF++
			}
		}
		impulse += p.Thrust * dt
		peakF = math.Max(peakF, p.Thrust)
		peakPc = math.Max(peakPc, bar(p.Chamber))
		if burnStart > 0 && !p.Burning && p.T-burnStart > 1 {
			break
		}
	}
	t.Logf("Burn: %.1f s, peak %.0f N (%.0f kgf), avg %.0f N, impulse %.0f N s, peak Pc %.1f bar, tank %.1f..%.1f bar, avg O/F %.1f",
		burnS, peakF, peakF/gravity, impulse/math.Max(burnS, 0.01), impulse, peakPc, minTank, maxTank, sumOF/math.Max(nOF, 1))
	t.Logf("  used %.2f kg N2O and %.2f kg fuel; Isp %.0f s; COPV after %.0f bar at %.0f C",
		oxAtFire-p.Ox.M, fuelAtFire-p.FuelKg(), impulse/((oxAtFire-p.Ox.M+fuelAtFire-p.FuelKg())*gravity), bar(p.COPVPressure()), p.COPV.T-kelvin)

	if sc == Launch {
		apogee, vmax := 0.0, 0.0
		for i := 0; i < 60000 && !p.Landed; i++ {
			s.step()
			apogee = math.Max(apogee, p.Alt)
			vmax = math.Max(vmax, p.Vz)
		}
		t.Logf("Flight: off the rail at %.1f m/s, top speed %.0f m/s (Mach %.2f), apogee %.0f m, landed %v after %.0f s",
			p.OffRailMs, vmax, vmax/soundSpeed(0), apogee, p.Landed, p.FlightS)
	}
	for _, e := range s.events {
		if e.Kind != "fault" {
			t.Logf("  event %7.1f %-8s %s", e.TimeS, e.Kind, e.Text)
		}
	}
}

func (s *Sim) sub() uint8 {
	_, sub, _ := s.cortex.State()
	return sub
}
