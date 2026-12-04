package command

import (
	"encoding/json"
	"missioncontrol/backend/models/packet/payload"
	"testing"
)

// The cross between the main valve and the injector (2026-12-01): "Pressure
// Main" and "T-Main" sit with the chamber's readings under hydraLf. Distinct
// values beside the chamber's, so a field crossed with its neighbour fails.
func TestTheMainLineReachesItsJSONFields(t *testing.T) {
	r := &payload.RocketData{
		ChamberPressure: 1500, MainPressure: 4321,
		ChamberTemp: 1110, MainTemp: -55,
	}

	b, err := json.Marshal(statusFromRocketData(r))
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		HydraLF struct {
			ChamberPressure    float64 `json:"chamberPressure"`
			MainPressure       float64 `json:"mainPressure"`
			ChamberTemperature float64 `json:"chamberTemperature"`
			MainTemperature    float64 `json:"mainTemperature"`
		} `json:"hydraLf"`
	}
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	if got.HydraLF.MainPressure != 43.21 || got.HydraLF.ChamberPressure != 15 {
		t.Errorf("pressures: %+v", got.HydraLF)
	}
	if got.HydraLF.MainTemperature != -5.5 || got.HydraLF.ChamberTemperature != 111 {
		t.Errorf("temperatures: %+v", got.HydraLF)
	}
}

// T-Main starts unrouted, and a quiet LF hydra turns Pressure Main into the
// sentinel too: both are null, never 655.35 bar or -3276.8 C.
func TestAnUnreadMainLineIsNull(t *testing.T) {
	r := &payload.RocketData{MainPressure: 0xFFFF, MainTemp: -32768}

	s := statusFromRocketData(r)
	if v := s.HydraLF.MainPressure; v != nil {
		t.Errorf("main pressure = %v, want null", *v)
	}
	if v := s.HydraLF.MainTemperature; v != nil {
		t.Errorf("main temperature = %v, want null", *v)
	}
}
