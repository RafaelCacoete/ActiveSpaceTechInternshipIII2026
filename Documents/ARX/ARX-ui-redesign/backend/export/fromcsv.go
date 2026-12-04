package export

import (
	"bufio"
	"bytes"
	"encoding/csv"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"time"

	"missioncontrol/backend/models/missionstate"
	"missioncontrol/backend/models/packet"
	"missioncontrol/backend/models/packet/payload"
	"missioncontrol/backend/recording"
)

// The way back: a CSV that StatusCSV wrote, made into a recording again, so a
// test another ARX only sent as a spreadsheet can be replayed and analysed.
//
// Each row becomes the STATUS answer that would have produced it: the
// columns are turned back into rocket_data_t's wire units and encoded as
// cortex encodes them, so the parser, the replay and the analysis read the
// rows as they read a board. What the CSV never had stays missing: the
// commands ARX sent (so the analysis finds no commands and no answers),
// anything that is not in the STATUS (the tank lift's weight), and the
// precision the display units dropped.

// CSVStats says what a conversion made.
type CSVStats struct {
	Rows    int     `json:"rows"`
	Skipped int     `json:"skipped"` // rows whose time could not be read
	SpanS   float64 `json:"spanS"`
}

// IsStatusCSV reports whether data looks like StatusCSV's output.
func IsStatusCSV(data []byte) bool {
	data = bytes.TrimPrefix(data, []byte("\xEF\xBB\xBF"))
	return bytes.HasPrefix(data, []byte("t_s,")) && bytes.Contains(firstLine(data), []byte("obc.state"))
}

func firstLine(data []byte) []byte {
	if i := bytes.IndexByte(data, '\n'); i >= 0 {
		return data[:i]
	}
	return data
}

// renamed are columns whose name changed since a CSV could have been written,
// old name to new. PI-UF was "tankTopPressure" before ARX 3089479.
var renamed = map[string]string{
	"hydraUf.tankTopPressure": "hydraUf.regOutPressure",
}

// CSVToRecording writes the CSV in r as an .arxlog at dst. The rows' own
// time_utc dates it; a CSV without one is dated now.
func CSVToRecording(r io.Reader, dst string) (CSVStats, error) {
	var st CSVStats

	in := csv.NewReader(bufio.NewReader(r))
	in.ReuseRecord = true
	head, err := in.Read()
	if err != nil {
		return st, fmt.Errorf("not an ARX CSV: %w", err)
	}
	col := map[string]int{}
	for i, h := range head {
		h = strings.TrimPrefix(strings.TrimSpace(h), "\xEF\xBB\xBF")
		if n, ok := renamed[h]; ok {
			h = n
		}
		col[h] = i
	}
	if _, ok := col["t_s"]; !ok {
		return st, fmt.Errorf("not an ARX CSV: no t_s column")
	}
	if _, ok := col["obc.state"]; !ok {
		return st, fmt.Errorf("not an ARX CSV: no obc.state column")
	}

	var (
		w      *recording.Writer
		last   time.Duration
		offset time.Duration
	)
	for {
		row, err := in.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			if w != nil {
				w.Close()
			}
			return st, fmt.Errorf("CSV line %d: %w", st.Rows+st.Skipped+2, err)
		}
		get := func(name string) string {
			if i, ok := col[name]; ok && i < len(row) {
				return strings.TrimSpace(row[i])
			}
			return ""
		}

		ts, err := strconv.ParseFloat(get("t_s"), 64)
		if err != nil || ts < 0 {
			st.Skipped++
			continue
		}
		offset = time.Duration(ts * float64(time.Second))

		if w == nil {
			start := time.Now().Add(-offset)
			if t, err := time.Parse("2006-01-02T15:04:05.000Z", get("time_utc")); err == nil {
				start = t.Add(-offset)
			}
			if w, err = recording.CreateAt(dst, start); err != nil {
				return st, err
			}
		}
		// The player walks the file in order; a row out of order is drawn at
		// the time of the one before it.
		if offset < last {
			offset = last
		}
		last = offset

		frame, err := packet.CortexStatusAck(rocketData(get))
		if err != nil {
			w.Close()
			return st, err
		}
		if err := w.WriteAt(offset, recording.DirRX, frame); err != nil {
			w.Close()
			return st, err
		}
		st.Rows++
	}

	if w == nil {
		return st, fmt.Errorf("the CSV has no rows")
	}
	st.SpanS = last.Seconds()
	return st, w.Close()
}

// rocketData is statusFromRocketData (models/command) run backwards.
func rocketData(get func(string) string) payload.RocketData {
	var r payload.RocketData

	r.State = uint8(stateByName(get("obc.state")))
	r.Substate = uint8(substateByName(get("obc.substate")))
	if get("obc.sdLogging") == "true" {
		r.CortexFlags |= payload.CortexFlagLogOn
	}
	if get("obc.sdWriting") == "true" {
		r.CortexFlags |= payload.CortexFlagLogWriting
	}

	for name, bit := range map[string]uint16{
		"hydraUf.pressurizingValve": payload.ValvePressurizing,
		"hydraUf.ventValve":         payload.ValveVent,
		"hydraLf.abortValve":        payload.ValveAbort,
		"hydraLf.mainValve":         payload.ValveMain,
		"hydraFs.n2.fillValve":      payload.ValveN2Fill,
		"hydraFs.n2.purgeValve":     payload.ValveN2Purge,
		"hydraFs.n2o.fillValve":     payload.ValveN2OFill,
		"hydraFs.n2o.purgeValve":    payload.ValveN2OPurge,
		"hydraFs.quickDc.n2Valve":   payload.ValveN2QuickDC,
		"hydraFs.quickDc.n2oValve":  payload.ValveN2OQuickDC,
	} {
		switch get(name) {
		case "Open", "Opening", "Opening Not Acked":
			r.Valves |= bit
			r.ValvesKnown |= bit
		case "Close", "Closing", "Closing Not Acked":
			r.ValvesKnown |= bit
		}
	}

	bar := func(name string) uint16 { return uint16(scaled(get(name), 100, 0, 0xFFFE, 0xFFFF)) }
	degC := func(name string) int16 { return int16(scaled(get(name), 10, -32767, 32767, -32768)) }

	r.RegOutPressure = bar("hydraUf.regOutPressure")
	r.TankBottomPressure = bar("hydraLf.tankBottomPressure")
	r.ChamberPressure = bar("hydraLf.chamberPressure")
	r.N2Pressure = bar("hydraFs.n2.pressure")
	r.QDPressure = bar("hydraFs.quickDc.pressure")
	r.N2OPressure = bar("hydraFs.n2o.pressure")
	r.COPVPressure = bar("hydraUf.copvPressure")
	r.MainPressure = bar("hydraLf.mainPressure")

	r.ProbeTemp1 = degC("hydraUf.probeThermo1")
	r.ProbeTemp2 = degC("hydraUf.probeThermo2")
	r.ProbeTemp3 = degC("hydraUf.probeThermo3")
	r.ProbeTemp4 = degC("hydraLf.probeThermo1")
	r.ProbeTemp5 = degC("hydraLf.probeThermo2")
	r.ChamberTemp = degC("hydraLf.chamberTemperature")
	r.N2OTemp = degC("hydraFs.n2o.temperature")
	r.InjectorTemp = degC("hydraLf.injectorTemperature")
	r.MainTemp = degC("hydraLf.mainTemperature")
	// N2Temp is on the wire but not in the status, so not in the CSV.
	r.N2Temp = -32768

	r.Thrust1 = int32(scaled(get("liftR.loadcell1"), 100, math.MinInt32, math.MaxInt32, 0))
	r.Thrust2 = int32(scaled(get("liftR.loadcell2"), 100, math.MinInt32, math.MaxInt32, 0))
	r.Thrust3 = int32(scaled(get("liftR.loadcell3"), 100, math.MinInt32, math.MaxInt32, 0))
	r.BottleWeight = int16(scaled(get("liftFs.n2oLoadcell"), 100, math.MinInt16, math.MaxInt16, 0))

	age := func(name string) uint8 {
		return uint8(scaled(get(name), 10, 0, float64(payload.BoardAgeMax), float64(payload.BoardAgeNever)))
	}
	for i, b := range []string{"HydraUF", "HydraLF", "HydraN2", "HydraN2O"} {
		r.HydraAgeDS[i] = age("boards." + b + ".ageS")
	}
	r.NavigatorAgeDS = age("navigator.ageS")
	if r.NavigatorAgeDS != payload.BoardAgeNever {
		r.Navigator = navigatorData(get)
	}

	r.GroundRSSIDbm, r.GroundSNRQdB = -128, -128
	if get("link.rssiDbm") != "" && get("link.snrDb") != "" {
		r.GroundRSSIDbm = int8(scaled(get("link.rssiDbm"), 1, -127, 127, -128))
		r.GroundSNRQdB = int8(scaled(get("link.snrDb"), 4, -127, 127, -128))
	}

	return r
}

func navigatorData(get func(string) string) payload.NavigatorData {
	var n payload.NavigatorData

	for name, flag := range map[string]uint8{
		"navigator.imuOk":       payload.NavFlagIMU,
		"navigator.baro1Ok":     payload.NavFlagBaro1,
		"navigator.baro2Ok":     payload.NavFlagBaro2,
		"navigator.gpsTalking":  payload.NavFlagGPSTalking,
		"navigator.gpsFix":      payload.NavFlagGPSFix,
		"navigator.filterValid": payload.NavFlagFilterValid,
		"navigator.tared":       payload.NavFlagTared,
	} {
		if get(name) == "true" {
			n.Flags |= flag
		}
	}

	i16 := func(name string, per float64) int16 {
		return int16(scaled(get(name), per, math.MinInt16, math.MaxInt16, 0))
	}
	i32 := func(name string, per float64) int32 {
		return int32(scaled(get(name), per, math.MinInt32, math.MaxInt32, 0))
	}

	n.AccX = i16("navigator.imu.accelX", payload.NavAccLSBPerG)
	n.AccY = i16("navigator.imu.accelY", payload.NavAccLSBPerG)
	n.AccZ = i16("navigator.imu.accelZ", payload.NavAccLSBPerG)
	n.GyrX = i16("navigator.imu.gyroX", payload.NavGyrLSBPerDPS)
	n.GyrY = i16("navigator.imu.gyroY", payload.NavGyrLSBPerDPS)
	n.GyrZ = i16("navigator.imu.gyroZ", payload.NavGyrLSBPerDPS)

	pa := func(name string) uint32 {
		return uint32(scaled(get(name), 100, 0, math.MaxUint32-1, float64(payload.NavPressureNoReading)))
	}
	n.Baro1Pressure = pa("navigator.baro1.pressure")
	n.Baro1Temp = int16(scaled(get("navigator.baro1.temperature"), 10, -32767, 32767, -32768))
	n.Baro2Pressure = pa("navigator.baro2.pressure")
	n.Baro2Temp = int16(scaled(get("navigator.baro2.temperature"), 10, -32767, 32767, -32768))

	n.GPSLat = i32("navigator.gps.latitude", 1e7)
	n.GPSLon = i32("navigator.gps.longitude", 1e7)
	n.GPSAlt = i32("navigator.gps.altitude", 1000)
	n.GPSSpeed = i32("navigator.gps.horizontalVelocity", 1000)
	n.GPSSats = uint8(scaled(get("navigator.gps.satCount"), 1, 0, 255, 0))
	n.GPSHdop = uint16(scaled(get("navigator.gps.hdop"), 100, 0, 0xFFFE, 0xFFFF))
	n.GPSTime = uint32(scaled(get("navigator.gps.time"), 1, 0, math.MaxUint32, 0))

	n.Altitude = i32("navigator.kalman.altitude", 100)
	n.VelocityZ = i32("navigator.kalman.velocityZ", 100)
	n.AccelerationZ = i16("navigator.kalman.accelerationZ", 1000)

	if get("navigator.orientation.w") != "" {
		n.Flags |= payload.NavFlagOrientation
		n.QuatW = i16("navigator.orientation.w", 32767)
		n.QuatX = i16("navigator.orientation.x", 32767)
		n.QuatY = i16("navigator.orientation.y", 32767)
		n.QuatZ = i16("navigator.orientation.z", 32767)
	}

	return n
}

// scaled is a display-unit cell back in wire units: v*per, rounded and held
// to [lo, hi]. An empty or unreadable cell is none, the field's no-reading.
func scaled(cell string, per, lo, hi, none float64) float64 {
	v, err := strconv.ParseFloat(cell, 64)
	if cell == "" || err != nil || math.IsNaN(v) {
		return none
	}
	return math.Max(lo, math.Min(hi, math.Round(v*per)))
}

func stateByName(name string) missionstate.MissionState {
	for s := missionstate.MissionState(0); s < missionstate.Count; s++ {
		if s.String() == name {
			return s
		}
	}
	return missionstate.Idle
}

func substateByName(name string) missionstate.Substate {
	for s := missionstate.Substate(0); s < missionstate.SubCount; s++ {
		if s.String() == name {
			return s
		}
	}
	return missionstate.SubNone
}
