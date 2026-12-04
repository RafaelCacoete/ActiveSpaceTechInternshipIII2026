package export

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"missioncontrol/backend/models/missionstate"
	"missioncontrol/backend/models/packet"
	"missioncontrol/backend/models/packet/payload"
	"missioncontrol/backend/recording"
)

func statusRows() []payload.RocketData {
	a := payload.RocketData{
		State:              uint8(missionstate.FillN2O),
		Substate:           uint8(missionstate.SubFillOx),
		RegOutPressure:     4213,
		TankBottomPressure: 0xFFFF,
		COPVPressure:       16300,
		ProbeTemp1:         -412,
		ProbeTemp2:         -32768,
		InjectorTemp:       3210,
		N2Temp:             -32768,
		Valves:             payload.ValveN2OFill | payload.ValveVent,
		ValvesKnown:        payload.ValveN2OFill | payload.ValveVent | payload.ValveMain,
		Thrust1:            -1234,
		BottleWeight:       2471,
		HydraAgeDS:         [4]uint8{0, 3, payload.BoardAgeMax, payload.BoardAgeNever},
		NavigatorAgeDS:     payload.BoardAgeNever,
		GroundRSSIDbm:      -71,
		GroundSNRQdB:       37,
		CortexFlags:        payload.CortexFlagLogOn | payload.CortexFlagLogWriting,
	}

	b := a
	b.State = uint8(missionstate.Boost)
	b.Substate = 0
	b.GroundRSSIDbm, b.GroundSNRQdB = -128, -128
	b.NavigatorAgeDS = 2
	b.Navigator = payload.NavigatorData{
		Flags: payload.NavFlagIMU | payload.NavFlagBaro2 | payload.NavFlagGPSTalking |
			payload.NavFlagGPSFix | payload.NavFlagFilterValid | payload.NavFlagOrientation,
		AccX: 9216, AccZ: -2048, GyrY: 164,
		Baro2Pressure: 95021, Baro2Temp: 213,
		GPSLat: 387223411, GPSLon: -91393844, GPSAlt: 120500, GPSSpeed: 4200,
		GPSHdop: 0xFFFF, GPSSats: 9, GPSTime: 1792620000,
		Altitude: 152034, VelocityZ: 23411, AccelerationZ: 4512,
		QuatW: 32767, QuatX: -120, QuatY: 3000, QuatZ: 7,
	}
	return []payload.RocketData{a, b}
}

// A CSV made into a recording and exported again is the same CSV: every
// column comes back to the wire unit it was read from.
func TestCSVRoundTrip(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src.arxlog")
	w, err := recording.CreateAt(src, time.Date(2026, 10, 21, 22, 58, 22, 37e6, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	for i, r := range statusRows() {
		frame, err := packet.CortexStatusAck(r)
		if err != nil {
			t.Fatal(err)
		}
		w.WriteAt(time.Duration(i)*51*time.Millisecond+15*time.Millisecond, recording.DirRX, frame)
	}
	w.Close()

	var first bytes.Buffer
	if err := StatusCSV(src, &first); err != nil {
		t.Fatal(err)
	}
	if !IsStatusCSV(first.Bytes()) {
		t.Fatal("does not know its own CSV")
	}

	back := filepath.Join(dir, "back.arxlog")
	st, err := CSVToRecording(bytes.NewReader(first.Bytes()), back)
	if err != nil {
		t.Fatal(err)
	}
	if st.Rows != 2 || st.Skipped != 0 {
		t.Errorf("stats %+v", st)
	}

	var second bytes.Buffer
	if err := StatusCSV(back, &second); err != nil {
		t.Fatal(err)
	}
	if first.String() != second.String() {
		a, b := strings.Split(first.String(), "\n"), strings.Split(second.String(), "\n")
		for i := range min(len(a), len(b)) {
			if a[i] != b[i] {
				t.Fatalf("line %d differs:\n%s\n%s", i, a[i], b[i])
			}
		}
		t.Fatalf("%d lines, then %d", len(a), len(b))
	}
}

// A CSV from before ARX 3089479 calls PI-UF tankTopPressure.
func TestCSVOldColumnName(t *testing.T) {
	csv := "t_s,time_utc,obc.state,hydraUf.tankTopPressure\n0.015,2026-10-21T22:58:22.037Z,Idle,42.5\n"
	path := filepath.Join(t.TempDir(), "x.arxlog")
	if _, err := CSVToRecording(strings.NewReader(csv), path); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := StatusCSV(path, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), ",42.5,") {
		t.Errorf("PI-UF lost: %s", out.String())
	}
}

func TestCSVRefusesOtherTables(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.arxlog")
	if _, err := CSVToRecording(strings.NewReader("time,pressure\n0,1\n"), path); err == nil {
		t.Error("took a CSV ARX did not write")
	}
	if IsStatusCSV([]byte("time,pressure\n")) {
		t.Error("IsStatusCSV on a foreign table")
	}
}
