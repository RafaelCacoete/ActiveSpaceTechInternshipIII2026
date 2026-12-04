package command

import (
	"encoding/json"
	"missioncontrol/backend/models/packet/payload"
	"testing"
)

// The injector thermocouple (2026-10-02): cortex launches on it reaching 300 C
// or on its timer, whichever is first. It sits with the chamber's readings.
func TestTheInjectorTemperatureReachesItsJSONField(t *testing.T) {
	r := &payload.RocketData{ChamberTemp: 1110, InjectorTemp: 3210}

	b, err := json.Marshal(statusFromRocketData(r))
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		HydraLF struct {
			ChamberTemperature  float64 `json:"chamberTemperature"`
			InjectorTemperature float64 `json:"injectorTemperature"`
		} `json:"hydraLf"`
	}
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	if got.HydraLF.InjectorTemperature != 321.0 || got.HydraLF.ChamberTemperature != 111.0 {
		t.Errorf("got %+v", got.HydraLF)
	}
}

// Unrouted by default, so the usual case is the sentinel: null, not -3276.8.
func TestAnUnreadInjectorIsNull(t *testing.T) {
	r := &payload.RocketData{InjectorTemp: -32768}

	if v := statusFromRocketData(r).HydraLF.InjectorTemperature; v != nil {
		t.Errorf("got %v, want null", *v)
	}
}
