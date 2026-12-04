package command

import (
	"missioncontrol/backend/models/packet/payload"
	"missioncontrol/backend/models/valve/valvestate"
	"testing"
)

// A valve bit cannot carry a sentinel the way a pressure carries
// PRESSURE_NO_READING, and cortex writes VALVE_CLOSED for a valve whose hydra
// it cannot reach. Without the mask a dead board's vent reads "closed" on the
// ground, which is the one thing nobody may infer from silence.

func TestAnUnclaimedValveIsUnknown(t *testing.T) {
	r := &payload.RocketData{
		Valves:      payload.ValveVent, // the leftover says open
		ValvesKnown: 0,                 // and nothing is vouching for it
	}

	if got := statusFromRocketData(r).HydraUF.VentValve; got != valvestate.Unknown {
		t.Errorf("vent = %v, want Unknown", got)
	}
}

// The failure this exists for: closed-because-nobody-answered must not read
// the same as closed-because-it-is-closed.
func TestAnUnclaimedClosedValveIsNotReportedClosed(t *testing.T) {
	r := &payload.RocketData{Valves: 0, ValvesKnown: 0}

	if got := statusFromRocketData(r).HydraUF.VentValve; got == valvestate.Closed {
		t.Error("a valve with no board behind it must not report Closed")
	}
}

func TestAClaimedValveKeepsItsState(t *testing.T) {
	r := &payload.RocketData{
		Valves:      payload.ValveVent,
		ValvesKnown: payload.ValveVent | payload.ValveMain,
	}

	s := statusFromRocketData(r)
	if s.HydraUF.VentValve != valvestate.Opened {
		t.Errorf("vent = %v, want Opened", s.HydraUF.VentValve)
	}
	if s.HydraLF.MainValve != valvestate.Closed {
		t.Errorf("main = %v, want Closed", s.HydraLF.MainValve)
	}
}

// Per valve, not all at once: one dead hydra must not make the whole station
// unknown, or a degraded fill would look like no fill at all.
func TestOnlyTheUnclaimedValvesGoUnknown(t *testing.T) {
	r := &payload.RocketData{
		Valves:      payload.ValveVent | payload.ValveN2Fill,
		ValvesKnown: ^uint16(0) &^ payload.ValveVent,
	}

	s := statusFromRocketData(r)
	if s.HydraUF.VentValve != valvestate.Unknown {
		t.Errorf("vent = %v, want Unknown", s.HydraUF.VentValve)
	}
	if s.HydraFS.N2.FillValve != valvestate.Opened {
		t.Errorf("n2 fill = %v, want Opened", s.HydraFS.N2.FillValve)
	}
}
