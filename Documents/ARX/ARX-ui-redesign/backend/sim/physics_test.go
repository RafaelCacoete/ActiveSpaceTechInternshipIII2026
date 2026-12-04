package sim

import (
	"math"
	"testing"

	"missioncontrol/backend/models/command"
	"missioncontrol/backend/models/packet/programid"
	"missioncontrol/backend/models/valve"
	"missioncontrol/backend/models/valve/valveoverride"
)

func gauge(pa float64) float64 { return (pa - atmosphere) / 1e5 }

// Dyer NHNE: a saturated feed (self-pressurised) flows far less than the
// same pressure drop of a subcooled one, and both less than pure SPI.
func TestNHNEASaturatedFeedFlowsLess(t *testing.T) {
	tK := 273.15
	pv := n2oPsat(tK)
	cda := 1e-5
	sat := n2oLiquidFlow(cda, pv, 20e5, tK)
	sub := n2oLiquidFlow(cda, pv+20e5, 40e5, tK) // same 11-ish bar drop... and more
	spi := cda * math.Sqrt(2*n2oRhoL(tK)*(pv-20e5))
	if !(sat < spi*0.8) {
		t.Fatalf("saturated %.3f kg/s, SPI %.3f: HEM should pull it well down", sat, spi)
	}
	if sub <= 0 || sat <= 0 {
		t.Fatalf("flows %v %v", sat, sub)
	}
	// Far above the vapour pressure the outlet cannot flash: pure SPI.
	if got, want := n2oLiquidFlow(cda, 60e5, 40e5, 260), cda*math.Sqrt(2*n2oRhoL(260)*20e5); math.Abs(got-want) > 1e-9 {
		t.Fatalf("subcooled to above pv: %v, want SPI %v", got, want)
	}
}

// The N2 tank heats as it fills and cools after: its pressure sags back.
func TestTheCOPVHeatsAsItFills(t *testing.T) {
	s := stopped(t, StaticFire)
	s.advance(1)
	s.send(t, fill(programid.FillN2, 0, 150, 0, 0))
	for i := 0; i < 1200 && s.sub() != subIdle || s.plant.T < 3; i++ {
		s.advance(0.1)
	}
	hot := s.plant.COPV.T
	if hot < s.plant.ambientK()+15 {
		t.Fatalf("COPV at %.0f C after a fast fill", hot-kelvin)
	}
	s.send(t, &command.StopCommand{})
	p0 := s.plant.COPVPressure()
	s.advance(600)
	if s.plant.COPVPressure() > p0-5e5 {
		t.Fatalf("COPV went %.1f -> %.1f bar as it cooled", gauge(p0), gauge(s.plant.COPVPressure()))
	}
}

// The regulator locks the tank up at its set point however long the
// pressurizing valve stays open.
func TestTheRegulatorLocksUpAtItsSetPoint(t *testing.T) {
	s := stopped(t, StaticFire)
	s.Apply(Control{Action: "reset", Scenario: StaticFire, Preset: "n2o_filled"})
	s.advance(1)
	s.send(t, &command.UpdateValveCommand{Valve: valve.Pressurizing, Override: valveoverride.Open})
	s.advance(20)
	set := s.plant.Cfg.RegulatorSetBar
	if got := gauge(s.plant.TankPressure()); got < set-1 || got > set+0.3 {
		t.Fatalf("tank at %.2f bar with the regulator set to %.1f", got, set)
	}
}

// A tank that runs out of liquid in a burn drops off: no spike when the
// last liquid goes (the vapour-only branch of the energy).
func TestTheTankFallsWhenTheLiquidRunsOut(t *testing.T) {
	s := stopped(t, StaticFire)
	s.Apply(Control{Action: "reset", Scenario: StaticFire, Preset: "n2o_filled"})
	p := s.plant
	s.advance(1)
	s.send(t, &command.UpdateValveCommand{Valve: valve.Abort, Override: valveoverride.Open})
	peak := 0.0
	for i := 0; i < 30000 && p.Ox.liquid() > 0; i++ {
		s.step()
	}
	for i := 0; i < 500; i++ {
		s.step()
		peak = math.Max(peak, gauge(p.TankPressure()))
	}
	if peak > 45 || p.Burst {
		t.Fatalf("after the liquid ran out the tank went to %.1f bar (burst %v)", peak, p.Burst)
	}
}

// Over its rating the relief valve lifts, and past its band the disk goes.
func TestReliefThenBurstDisk(t *testing.T) {
	s := stopped(t, StaticFire)
	p := s.plant
	// A full tank warming in the sun, with ox safety's vent stuck shut.
	p.Faults.StuckValve[valve.Vent] = true
	p.Ox = newVessel(p.Ox.V, 7.0, 288, p.Cfg.TankWallJK, 50)
	p.UllageN2 = 0
	if g := gauge(p.TankPressure()); g > 50 {
		t.Fatalf("starts at %.1f bar", g)
	}
	liftedAt := -1.0
	for i := 0; i < 120000 && !p.Burst; i++ {
		p.Ox.Twall = 330 // a hot sun on it
		s.step()
		if liftedAt < 0 && p.ReliefOpen > 0 {
			liftedAt = p.T
			if g := gauge(p.TankPressure()); g < p.Cfg.ReliefSetBar-0.5 {
				t.Fatalf("lifted at %.1f bar", g)
			}
		}
	}
	if liftedAt < 0 {
		t.Fatalf("the relief valve never lifted; tank %.1f bar", gauge(p.TankPressure()))
	}
	if p.Burst {
		t.Fatalf("the disk went at %.1f bar with the relief valve working", gauge(p.TankPressure()))
	}

	// Without the relief valve the disk goes, inside its band.
	p.Cfg.ReliefSetBar, p.Cfg.ReliefReseatBar, p.ReliefOpen = 1000, 999, 0
	p.Ox = newVessel(p.Ox.V, 7.0, 288, p.Cfg.TankWallJK, 50)
	p.UllageN2 = 0
	for i := 0; i < 120000 && !p.Burst; i++ {
		p.Ox.Twall = 330
		s.step()
	}
	band := p.Cfg.BurstDiskBar * p.Cfg.BurstDiskSpread
	if !p.Burst || math.Abs(gauge(p.BurstAt)-p.Cfg.BurstDiskBar) > band+0.01 {
		t.Fatalf("burst %v at %.1f bar", p.Burst, gauge(p.BurstAt))
	}
	s.advance(20)
	if g := gauge(p.TankPressure()); g > 50 {
		t.Fatalf("still %.1f bar 20 s after the disk went", g)
	}
}

// A hydra that loses power drops its solenoids: on the lower feed the
// normally-open abort valve opens and dumps the tank.
func TestALowerFeedPowerLossOpensTheAbortValve(t *testing.T) {
	s := stopped(t, StaticFire)
	s.Apply(Control{Action: "reset", Scenario: StaticFire, Preset: "n2o_filled"})
	s.advance(1)
	m0 := s.plant.Ox.M
	s.Apply(Control{Action: "fault", Fault: "hydra_offline", Target: 1, On: true}) // HYDRA_LF
	s.advance(5)
	if s.plant.Pos[valve.Abort] < 1 {
		t.Fatalf("abort at %.2f with HYDRA_LF unpowered", s.plant.Pos[valve.Abort])
	}
	if s.plant.Ox.M > m0-0.1 {
		t.Fatalf("tank still holds %.2f of %.2f kg", s.plant.Ox.M, m0)
	}
	// The upper feed's servo holds where it is: no pulse, no torque.
	s.Apply(Control{Action: "fault", Fault: "hydra_offline", Target: 1, On: false})
	s.send(t, &command.UpdateValveCommand{Valve: valve.Pressurizing, Override: valveoverride.Open})
	s.advance(2)
	s.Apply(Control{Action: "fault", Fault: "hydra_offline", Target: 0, On: true}) // HYDRA_UF
	s.send(t, &command.UpdateValveCommand{Valve: valve.Pressurizing, Override: valveoverride.Closed})
	s.advance(2)
	if s.plant.Pos[valve.Pressurizing] < 1 {
		t.Fatalf("a servo on an unpowered hydra moved to %.2f", s.plant.Pos[valve.Pressurizing])
	}
}

// A quick connector does not let go of a hose under pressure.
func TestAQuickConnectorHoldsUnderPressure(t *testing.T) {
	s := stopped(t, StaticFire)
	s.Apply(Control{Action: "reset", Scenario: StaticFire, Preset: "n2o_filled"})
	s.advance(1)
	s.send(t, &command.UpdateValveCommand{Valve: valve.N2OQuickDc, Override: valveoverride.Open})
	s.advance(2)
	if !s.plant.N2OConnected {
		t.Fatalf("let go with %.0f bar in the N2O line", gauge(s.plant.N2OLine))
	}
	s.send(t, &command.UpdateValveCommand{Valve: valve.N2OQuickDc, Override: valveoverride.Closed})
	s.send(t, &command.UpdateValveCommand{Valve: valve.N2OPurge, Override: valveoverride.Open})
	s.advance(20)
	s.send(t, &command.UpdateValveCommand{Valve: valve.N2OQuickDc, Override: valveoverride.Open})
	s.advance(2)
	if s.plant.N2OConnected {
		t.Fatalf("held on with the line purged to %.1f bar", gauge(s.plant.N2OLine))
	}
}

// On the rail, a motor that cannot break the shear pins stays put.
func TestTheShearPinsHoldAWeakMotor(t *testing.T) {
	s := stopped(t, Launch)
	p := s.plant
	p.Cfg.ShearPinN = 1e6
	s.Apply(Control{Action: "key", On: true})
	p.Ox = newVessel(p.Ox.V, 7, 276, p.Cfg.TankWallJK, 50)
	p.Ignited = true
	p.Command[valve.Main] = true
	for i := 0; i < 300; i++ {
		s.boards.applyOutputs() // leave the main valve where it is
		p.Command[valve.Main] = true
		p.Step()
	}
	if !p.Burning || p.LiftedOff {
		t.Fatalf("burning %v, lifted off %v", p.Burning, p.LiftedOff)
	}
}

// Sensors: an open wire on the 0-5 V QD transducer reads a steady ~5 bar
// (it has no live zero), and an open thermocouple reads nothing.
func TestOpenWires(t *testing.T) {
	s := stopped(t, StaticFire)
	s.Apply(Control{Action: "fault", Fault: "sensor_dead", Target: PQD, On: true})
	s.Apply(Control{Action: "fault", Fault: "thermo_dead", Target: TProbe1, On: true})
	s.advance(0.5)
	st := s.status(t)
	if q := st.HydraFS.QuickDC.Pressure; q == nil || *q < 4 || *q > 6 {
		t.Fatalf("an open QD wire reads %v", q)
	}
	if st.HydraUF.ProbeThermo1 != nil {
		t.Fatalf("an open thermocouple reads %v", *st.HydraUF.ProbeThermo1)
	}
}

// Nitrogen's compressibility against CoolProp (PropsSI, 2026-10-31): room
// temperature at the bottle's and the COPV's pressures, and a COPV chilled
// by its blowdown.
func TestN2CompressibilityMatchesCoolProp(t *testing.T) {
	for _, c := range []struct{ bar, tK, rho float64 }{
		{111.3, 288, 130.2}, {200, 288, 223.3}, {300, 288, 308.5},
		{56.4, 235.3, 84.9}, {110, 230, 174.3}, {56.4, 200, 106.5},
	} {
		rho := c.bar * 1e5 / (n2Z(c.bar, c.tK) * n2R * c.tK)
		if math.Abs(rho-c.rho)/c.rho > 0.015 {
			t.Errorf("%.0f bar, %.0f K: %.1f kg/m3, CoolProp %.1f", c.bar, c.tK, rho, c.rho)
		}
	}
}
