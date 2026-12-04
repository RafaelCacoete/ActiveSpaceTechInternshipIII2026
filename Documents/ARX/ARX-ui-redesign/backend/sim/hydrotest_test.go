package sim

import (
	"testing"

	"missioncontrol/backend/hydrotest"
	"missioncontrol/backend/models/command"
	"missioncontrol/backend/models/valve"
	"missioncontrol/backend/models/valve/valveoverride"
)

// holdTank pressurises the run tank with N2 through the real firmware, shuts it
// in, and returns what the monitor says after holding for seconds.
func holdTank(t *testing.T, leak bool, seconds int) hydrotest.SectionReport {
	t.Helper()
	s := stopped(t, StaticFire)
	if err := s.applyPreset("n2_filled"); err != nil {
		t.Fatal(err)
	}
	s.send(t, &command.UpdateValveCommand{Valve: valve.Pressurizing, Override: valveoverride.Open})
	s.advance(40)
	s.send(t, &command.UpdateValveCommand{Valve: valve.Pressurizing, Override: valveoverride.Closed})
	s.advance(2)
	if leak {
		s.plant.Faults.TankLeakCdA = 3e-7
	}

	m := hydrotest.NewMonitor()
	var out hydrotest.SectionReport
	for i := 0; i < seconds*5; i++ {
		s.advance(0.2)
		st := s.status(t)
		for _, sec := range m.Update(float64(i)*0.2, &st).Sections {
			if sec.ID == "tank" {
				out = sec
			}
		}
	}
	return out
}

// The sim's run tank leak, through the wasm cortex and the same parser as the
// real link: the monitor has to find it, and find nothing without it.
func TestTheMonitorFindsTheSimulatedTankLeak(t *testing.T) {
	sealed := holdTank(t, false, 240)
	t.Logf("sealed: %s %q %+v", sealed.Status, sealed.Finding, sealed.Fit)
	if sealed.Pressure == nil || *sealed.Pressure < 20 {
		t.Fatalf("tank never pressurised: %v", sealed.Pressure)
	}
	if sealed.Finding == hydrotest.FindingLoss {
		t.Errorf("a sealed tank was reported losing %.5f bar/s", sealed.Fit.Rate)
	}

	leaking := holdTank(t, true, 240)
	t.Logf("leaking: %s %q %+v", leaking.Status, leaking.Finding, leaking.Fit)
	if leaking.Fit == nil || leaking.Fit.Rate > -0.001 {
		t.Fatalf("leak not measured: %+v", leaking.Fit)
	}
	if leaking.Status != hydrotest.StatusMeasured || leaking.Finding != hydrotest.FindingLoss {
		t.Errorf("leak not reported: %s %q", leaking.Status, leaking.Finding)
	}
}
