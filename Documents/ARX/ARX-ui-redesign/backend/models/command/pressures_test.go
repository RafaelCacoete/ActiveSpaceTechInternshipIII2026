package command

import (
	"encoding/json"
	"missioncontrol/backend/models/packet/communicatorid"
	"missioncontrol/backend/models/packet/payload"
	"testing"
)

// Every pressures_t field has exactly one place in the telemetry JSON, and a
// distinct value in each catches two fields wired to the same place.
// copv_pressure (the rocket's pressurizing tank) was added 2026-10-01 and
// n2o_qd_pressure renamed n2o_pressure: it is the N2O supply line.
func TestEveryPressureReachesItsJSONField(t *testing.T) {
	r := &payload.RocketData{
		RegOutPressure:     101,
		TankBottomPressure: 202,
		ChamberPressure:    303,
		N2Pressure:         404,
		QDPressure:         505,
		N2OPressure:        606,
		COPVPressure:       707,
	}

	b, err := json.Marshal(statusFromRocketData(r))
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		HydraUF struct {
			RegOutPressure float64 `json:"regOutPressure"`
			COPVPressure   float64 `json:"copvPressure"`
		} `json:"hydraUf"`
		HydraLF struct {
			TankBottomPressure float64 `json:"tankBottomPressure"`
			ChamberPressure    float64 `json:"chamberPressure"`
		} `json:"hydraLf"`
		HydraFS struct {
			N2      struct{ Pressure float64 } `json:"n2"`
			N2O     struct{ Pressure float64 } `json:"n2o"`
			QuickDC struct{ Pressure float64 } `json:"quickDc"`
		} `json:"hydraFs"`
	}
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}

	for _, c := range []struct {
		name      string
		got, want float64
	}{
		{"hydraUf.regOutPressure", got.HydraUF.RegOutPressure, 1.01},
		{"hydraLf.tankBottomPressure", got.HydraLF.TankBottomPressure, 2.02},
		{"hydraLf.chamberPressure", got.HydraLF.ChamberPressure, 3.03},
		{"hydraFs.n2.pressure", got.HydraFS.N2.Pressure, 4.04},
		{"hydraFs.quickDc.pressure", got.HydraFS.QuickDC.Pressure, 5.05},
		{"hydraFs.n2o.pressure", got.HydraFS.N2O.Pressure, 6.06},
		{"hydraUf.copvPressure", got.HydraUF.COPVPressure, 7.07},
	} {
		if c.got != c.want {
			t.Errorf("%s = %v, want %v", c.name, c.got, c.want)
		}
	}
}

func TestACopvWithNoReadingIsNull(t *testing.T) {
	r := &payload.RocketData{COPVPressure: 0xFFFF}

	if got := statusFromRocketData(r).HydraUF.COPVPressure; got != nil {
		t.Errorf("copv = %v, want nil", *got)
	}
}

// Since 2026-10-01 a hydra reports ADS1115 counts, not centi-bar: which
// transducer is on its input is cortex's routing, so only cortex can decode.
// The direct hydra report (the bench) shows the counts as they came, and the
// sentinel as null.
func TestAHydraReportCarriesCountsNotBar(t *testing.T) {
	h := &payload.HydraRaw{Pressure1: 24000, Pressure2: 0, Pressure3: 0xFFFF}

	got := hydraFromRaw(communicatorid.HydraN2O, h).PressureCounts
	if len(got) != 3 {
		t.Fatalf("%d pressures, want 3", len(got))
	}
	if got[0] == nil || *got[0] != 24000 {
		t.Errorf("input 1 = %v, want 24000 counts", got[0])
	}
	if got[1] == nil || *got[1] != 0 {
		t.Errorf("input 2 = %v, want 0 counts, which is a reading", got[1])
	}
	if got[2] != nil {
		t.Errorf("input 3 = %v, want nil for PRESSURE_NO_READING", *got[2])
	}
}
