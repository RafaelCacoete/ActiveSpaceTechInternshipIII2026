// Command demolog writes a recording of a fill and a launch that never
// happened.
//
// It exists so the whole of ARX can be exercised with no boards on the bench:
// load the file on the analysis page and every panel, chart and state display
// is driven by it exactly as a real session would drive them -- through the
// same parser, the same mission-control loop and the same telemetry JSON.
//
// The frames are built with ARX's own encoder, so this is not a substitute for
// the golden frames in parser/parser_test.go, which are the firmware's and are
// what proves the two agree. This proves nothing; it is a puppet show with the
// right number of strings.
//
//	go run ./cmd/demolog            # writes log/demo_fill_and_launch.arxlog
//	go run ./cmd/demolog -out x.arxlog -rate 20
package main

import (
	"flag"
	"fmt"
	"log"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"time"

	"missioncontrol/backend/models/command"
	"missioncontrol/backend/models/packet"
	"missioncontrol/backend/models/packet/communicatorid"
	"missioncontrol/backend/models/packet/payload"
	"missioncontrol/backend/recording"
)

// The mission states, mirroring rocket_state_t.
const (
	stIdle uint8 = iota
	stAbort
	stFillN2
	stPrePressurize
	stFillN2O
	stPostPressurize
	stArmed
	stIgnition
	stLaunch
	stBoost
	stCoast
	stDrogue
	stMain
	stRecovery
)

// Substates, mirroring rocket_substate_t.
const (
	subNone uint8 = iota
	subIdle
	subVent
	subFillCOPV
	subPressurize
	subFillOx
	subVentFillOx
)

// The profile, in seconds from the start. Chosen to be watchable rather than
// true to the clock: a real ox fill is twenty minutes of very little, and the
// point here is that every panel has something to show.
const (
	tFillN2        = 15.0
	tPrePressurize = 55.0
	tFillN2O       = 95.0
	tPostPress     = 215.0
	tArmed         = 245.0
	tIgnition      = 262.0
	tLaunch        = 265.0
	tBurnout       = 273.0
	tApogee        = 305.0
	tMainChute     = 330.0
	tTouchdown     = 360.0
	tEnd           = 375.0
)

// What the boards would be reporting at one instant.
type frame struct {
	state, substate uint8
	valves          uint16

	tank, tankBottom, chamber    float64 // bar: tank is the ullage, tankBottom PI-LF
	n2, qd, n2o, copv            float64 // bar
	probes                       [5]float64
	chamberTemp, n2Temp, n2oTemp float64 // degC
	injectorTemp                 float64 // degC, follows the chamber at a distance
	tankWeight, bottleWeight     float64 // kg
	thrust                       float64 // newtons

	// The navigator's view: altitude above the pad, vertical velocity and
	// kinematic vertical acceleration (gravity removed), and seconds since
	// launch for the GPS drift.
	alt, vz, az float64 // m, m/s, m/s^2
	sinceLaunch float64
}

// The flight, kept simple and consistent: a constant-acceleration burn, a
// coast whose deceleration is whatever brings the rocket to rest exactly at
// tApogee, then the drogue (eased in from rest) and the main as straight-line
// descents that land at tTouchdown. The timeline is compressed for watching, so the descent
// rates are not a parachute's; the shape is what the charts need.
const (
	gravity    = 9.80665
	boostAccel = 4.5 * gravity // kinematic, m/s^2
	mainAltM   = 450.0         // where the main opens
	padMSL     = 104.5         // GPS altitude of the pad, m
	padLat     = 41.1496417
	padLon     = -8.6110345
)

func flight(t float64) (alt, vz, az float64) {
	tb := tBurnout - tLaunch
	vb := boostAccel * tb
	hb := 0.5 * boostAccel * tb * tb
	tc := tApogee - tBurnout
	decel := vb / tc
	hAp := hb + vb*tc/2

	switch {
	case t < tLaunch:
		return 0, 0, 0
	case t < tBurnout:
		dt := t - tLaunch
		return 0.5 * boostAccel * dt * dt, boostAccel * dt, boostAccel
	case t < tApogee:
		dt := t - tBurnout
		return hb + vb*dt - 0.5*decel*dt*dt, vb - decel*dt, -decel
	case t < tMainChute:
		// Eases from rest to the drogue rate over the first rampS seconds, so
		// the velocity passes through zero at the top instead of jumping.
		const rampS = 5.0
		rate := (hAp - mainAltM) / (tMainChute - tApogee - rampS/2)
		dt := t - tApogee
		if dt < rampS {
			return hAp - rate*dt*dt/(2*rampS), -rate * dt / rampS, -rate / rampS
		}
		return hAp - rate*rampS/2 - rate*(dt-rampS), -rate, 0
	case t < tTouchdown:
		rate := mainAltM / (tTouchdown - tMainChute)
		return mainAltM - rate*(t-tMainChute), -rate, 0
	default:
		return 0, 0, 0
	}
}

func lerp(a, b, t float64) float64 {
	if t < 0 {
		t = 0
	}
	if t > 1 {
		t = 1
	}
	return a + (b-a)*t
}

// ramp is the fraction of the way from t0 to t1 at time t.
func ramp(t, t0, t1 float64) float64 { return (t - t0) / (t1 - t0) }

// A fill loop does not hold a pressure, it saws between the trigger and the
// target, and that saw is the most recognisable thing on the chart.
func saw(t, period, low, high float64) float64 {
	phase := math.Mod(t, period) / period
	if phase < 0.5 {
		return lerp(low, high, phase*2)
	}
	return lerp(high, low, (phase-0.5)*2)
}

func at(t float64, rng *rand.Rand) frame {
	f := frame{
		state:        stIdle,
		substate:     subNone,
		tank:         1.0,
		tankBottom:   1.0,
		chamber:      1.0,
		n2:           1.0,
		qd:           1.0,
		n2o:          1.0,
		copv:         1.0,
		chamberTemp:  20,
		n2Temp:       20,
		n2oTemp:      20,
		bottleWeight: 25.0,
	}
	for i := range f.probes {
		f.probes[i] = 20
	}

	switch {
	case t < tFillN2:
		// Sitting on the pad with everything shut.

	case t < tPrePressurize:
		// The COPV fills from the ground bottle: copv_pressure is what the
		// program watches (n2_pressure if the COPV has no reading), and
		// nothing else moves.
		f.state, f.substate = stFillN2, subFillCOPV
		f.valves = payload.ValveN2Fill
		p := ramp(t, tFillN2, tPrePressurize)
		f.n2 = lerp(1, 200, p)
		f.qd = lerp(1, 200, p)
		f.n2Temp = lerp(20, 32, p) // a bottle warms as it is charged

	case t < tFillN2O:
		// N2 into the ox tank, sawing between trigger and target with the
		// vent as the other half of the loop.
		f.state = stPrePressurize
		f.n2 = 200
		f.qd = 200
		f.tank = saw(t-tPrePressurize, 12, 17, 20)
		f.tankBottom = f.tank + 0.1
		if math.Mod(t-tPrePressurize, 12) < 6 {
			f.state, f.substate = stPrePressurize, subPressurize
			f.valves = payload.ValvePressurizing | payload.ValveN2Fill
		} else {
			f.substate = subVent
			f.valves = payload.ValveVent | payload.ValveN2Fill
		}

	case t < tPostPress:
		// The ox fill: the bottle empties into the tank, the tank chills as
		// the liquid flashes, and the pressure saws in its band.
		f.state = stFillN2O
		f.n2 = 200
		f.qd = 200
		p := ramp(t, tFillN2O, tPostPress)

		f.bottleWeight = lerp(25, 7.5, p)
		f.tankWeight = lerp(0, 17.5, p)
		f.n2o = lerp(1, 48, math.Min(1, p*4))
		f.tank = saw(t-tFillN2O, 16, 44, 50)
		f.tankBottom = f.tank + 0.2

		// Cold arrives at the bottom first and works up, which is what makes
		// the five probes worth having.
		f.n2oTemp = lerp(20, -12, p)
		for i := range f.probes {
			delay := float64(4-i) * 0.12 // probe 5 is the bottom
			f.probes[i] = lerp(20, -10, math.Max(0, p-delay)/(1-delay))
		}

		if math.Mod(t-tFillN2O, 16) < 11 {
			f.substate = subFillOx
			f.valves = payload.ValveN2OFill
		} else {
			f.substate = subVentFillOx
			f.valves = payload.ValveN2OFill | payload.ValveVent
		}

	case t < tArmed:
		// Topping the tank up to flight pressure.
		f.state = stPostPressurize
		f.n2, f.qd = 200, 200
		f.bottleWeight, f.tankWeight = 7.5, 17.5
		f.n2oTemp = -12
		for i := range f.probes {
			f.probes[i] = -10
		}
		f.tank = lerp(50, 51.5, ramp(t, tPostPress, tArmed))
		f.tankBottom = f.tank + 0.2
		f.n2o = 48

		if math.Mod(t-tPostPress, 10) < 7 {
			f.substate = subPressurize
			f.valves = payload.ValvePressurizing | payload.ValveN2Fill
		} else {
			f.substate = subIdle
			f.valves = payload.ValveN2Fill
		}

	case t < tIgnition:
		// Armed: the quick disconnects go, and the ground lines drop to
		// atmosphere behind them.
		f.state, f.substate = stArmed, subNone
		f.valves = payload.ValveN2QuickDC | payload.ValveN2OQuickDC
		f.tank, f.tankBottom = 51.5, 51.7
		f.tankWeight, f.bottleWeight = 17.5, 7.5
		f.n2oTemp = -12
		for i := range f.probes {
			f.probes[i] = -10
		}
		f.n2 = lerp(200, 2, ramp(t, tArmed, tIgnition))
		f.qd = f.n2
		f.n2o = lerp(48, 1, ramp(t, tArmed, tIgnition))

	case t < tLaunch:
		// Ignition: the igniter lights the chamber before the main valve.
		f.state, f.substate = stIgnition, subNone
		f.tank, f.tankBottom = 51.5, 51.7
		f.tankWeight, f.bottleWeight = 17.5, 7.5
		f.n2oTemp = -12
		for i := range f.probes {
			f.probes[i] = -10
		}
		p := ramp(t, tIgnition, tLaunch)
		f.chamberTemp = lerp(20, 700, p)
		f.chamber = lerp(1, 3, p)

	case t < tBurnout:
		// The burn. Main open, tank draining, thrust on the cells.
		f.state, f.substate = stBoost, subNone
		f.valves = payload.ValveMain
		p := ramp(t, tLaunch, tBurnout)

		f.tankWeight = lerp(17.5, 1.5, p)
		f.tank = lerp(51.5, 32, p)
		f.tankBottom = f.tank - 0.4
		f.chamber = lerp(3, 26, math.Min(1, p*6)) * lerp(1, 0.82, p)
		f.chamberTemp = lerp(700, 1650, math.Min(1, p*4))
		f.thrust = lerp(0, 2600, math.Min(1, p*5)) * lerp(1, 0.85, p)
		f.n2oTemp = lerp(-12, -20, p)
		for i := range f.probes {
			f.probes[i] = lerp(-10, -18, p)
		}

	case t < tApogee:
		// Coasting: the chamber cools, the tank is empty and warming back up.
		f.state, f.substate = stCoast, subNone
		p := ramp(t, tBurnout, tApogee)
		f.tankWeight = 1.5
		f.tank = lerp(32, 12, p)
		f.tankBottom = f.tank
		f.chamber = lerp(26, 1, math.Min(1, p*3))
		f.chamberTemp = lerp(1650, 300, p)
		f.n2oTemp = lerp(-20, -6, p)
		for i := range f.probes {
			f.probes[i] = lerp(-18, -4, p)
		}

	case t < tMainChute:
		f.state, f.substate = stDrogue, subNone
		f.tankWeight = 1.5
		f.tank, f.tankBottom = 12, 12
		f.chamberTemp = lerp(300, 120, ramp(t, tApogee, tMainChute))

	case t < tTouchdown:
		f.state, f.substate = stMain, subNone
		f.tankWeight = 1.5
		f.tank, f.tankBottom = 12, 12
		f.chamberTemp = lerp(120, 60, ramp(t, tMainChute, tTouchdown))

	default:
		f.state, f.substate = stRecovery, subNone
		f.tankWeight = 1.5
		f.tank, f.tankBottom = 11, 11
		f.chamberTemp = 45
	}

	// The COPV fills with the ground N2 line and keeps its charge when the
	// quick disconnect lets go; in the burn it feeds the tank.
	switch {
	case t < tArmed:
		f.copv = f.n2
	case t < tLaunch:
		f.copv = 200
	default:
		f.copv = lerp(200, 60, ramp(t, tLaunch, tBurnout))
	}

	// A little noise on every analogue channel. A chart of perfectly smooth
	// ramps looks like what it is, and a flat line is also how a dead sensor
	// looks -- which is worth not teaching anyone to expect.
	n := func(v, amp float64) float64 { return v + (rng.Float64()-0.5)*amp }

	f.tank = n(f.tank, 0.15)
	f.tankBottom = n(f.tankBottom, 0.15)
	f.chamber = n(f.chamber, 0.2)
	f.n2 = n(f.n2, 0.5)
	f.qd = n(f.qd, 0.5)
	f.n2o = n(f.n2o, 0.2)
	f.copv = n(f.copv, 0.5)
	f.chamberTemp = n(f.chamberTemp, 2)
	// The igniter heats the injector after the chamber: crosses the 300 C
	// launch threshold partway through the ignition dwell.
	f.injectorTemp = n(20+(f.chamberTemp-20)*0.6, 2)
	f.n2Temp = n(f.n2Temp, 0.3)
	f.n2oTemp = n(f.n2oTemp, 0.3)
	f.tankWeight = n(f.tankWeight, 0.02)
	f.bottleWeight = n(f.bottleWeight, 0.02)
	if f.thrust > 0 {
		f.thrust = n(f.thrust, 25)
	}
	for i := range f.probes {
		f.probes[i] = n(f.probes[i], 0.25)
	}

	f.alt, f.vz, f.az = flight(t)
	f.alt = n(f.alt, 0.3)
	f.vz = n(f.vz, 0.1)
	f.az = n(f.az, 0.2)
	f.sinceLaunch = math.Max(0, t-tLaunch)

	return f
}

// attitude is the rocket frame -> earth quaternion for this frame: upright on
// the pad, then pitching over downrange (north, +y) through boost and coast
// while rolling at 30 deg/s, and lying over under the chutes and on the
// ground. Pitch first in the earth frame, roll about the rocket's own axis.
func (f frame) attitude() (w, x, y, z float64) {
	if f.sinceLaunch == 0 {
		return 1, 0, 0, 0
	}
	t := f.sinceLaunch
	var tilt float64 // degrees from vertical
	switch {
	case t < tApogee-tLaunch:
		tilt = 1.5 * t
	case t < tMainChute-tLaunch:
		tilt = 70
	default:
		tilt = 85
	}
	roll := 30 * math.Min(t, tApogee-tLaunch) // stops once the chutes are out

	th := -tilt * math.Pi / 180 / 2 // about -x tips +z towards +y
	ps := roll * math.Pi / 180 / 2
	// (cos th + sin th x) * (cos ps + sin ps z)
	return math.Cos(th) * math.Cos(ps),
		math.Sin(th) * math.Cos(ps),
		-math.Sin(th) * math.Sin(ps),
		math.Cos(th) * math.Sin(ps)
}

// navigator is navigator_data_t for one frame, in wire units: a board tared on
// the pad, every sensor answering, a GPS fix drifting downrange after launch.
func (f frame) navigator() payload.NavigatorData {
	sat := func(v float64) int16 { return int16(math.Max(-32768, math.Min(32767, math.Round(v)))) }
	pressure := func(offsetPa float64) uint32 {
		return uint32(math.Round(101325*math.Pow(1-f.alt/44330.77, 5.25588) + offsetPa))
	}
	drift := f.sinceLaunch * 6.0 // m downrange, north
	up := (f.az/gravity + 1) * payload.NavAccLSBPerG

	qw, qx, qy, qz := f.attitude()
	unit := func(v float64) int16 { return int16(math.Round(v * 32767)) }

	return payload.NavigatorData{
		Flags: payload.NavFlagIMU | payload.NavFlagBaro1 | payload.NavFlagBaro2 |
			payload.NavFlagGPSTalking | payload.NavFlagGPSFix | payload.NavFlagFilterValid |
			payload.NavFlagTared | payload.NavFlagOrientation,
		QuatW: unit(qw), QuatX: unit(qx), QuatY: unit(qy), QuatZ: unit(qz),
		AccX: sat(0.01 * payload.NavAccLSBPerG), AccY: sat(-0.02 * payload.NavAccLSBPerG), AccZ: sat(up),
		GyrX: 3, GyrY: -2, GyrZ: sat(f.sinceLaunch * 0.4 * payload.NavGyrLSBPerDPS),
		Baro1Pressure: pressure(60), Baro1Temp: ddeg(20 - f.alt*0.0065),
		Baro2Pressure: pressure(0), Baro2Temp: ddeg(21 - f.alt*0.0065),
		GPSLat:        int32(math.Round((padLat + drift/111320.0) * 1e7)),
		GPSLon:        int32(math.Round(padLon * 1e7)),
		GPSAlt:        int32(math.Round((padMSL + f.alt) * 1000)),
		GPSSpeed:      int32(math.Round(math.Min(f.sinceLaunch, 1) * 6000)),
		GPSHdop:       92,
		GPSSats:       11,
		GPSTime:       uint32(1790516096 + f.sinceLaunch),
		Altitude:      int32(math.Round(f.alt * 100)),
		VelocityZ:     int32(math.Round(f.vz * 100)),
		AccelerationZ: sat(f.az / gravity * 1000),
	}
}

// Wire units: centi-bar, deci-degC, decagrams. A decagram of force is
// 0.0981 N, which is how a thrust in newtons becomes a loadcell reading.
func cbar(bar float64) uint16    { return uint16(math.Round(math.Max(0, bar) * 100)) }
func ddeg(degC float64) int16    { return int16(math.Round(degC * 10)) }
func dag(kg float64) int16       { return int16(math.Round(kg * 100)) }
func dagF(newtons float64) int32 { return int32(math.Round(newtons / 0.0981)) }

// groundLink is the link as cortex would hear it: strong on the pad (the
// antennas are a few hundred metres apart), free-space loss with altitude after.
func (f frame) groundLink() (rssi, snrQdB int8) {
	d := math.Hypot(300, math.Max(f.alt, 0))
	dbm := -38 - 20*math.Log10(d/300)
	snr := math.Min(12, math.Max(-15, (dbm+105)/2))
	return int8(math.Round(dbm)), int8(math.Round(snr * 4))
}

// regOut is PI-UF, the regulator outlet above the pressurizing valve: the
// tank while that valve is open, else the lock-up (51 bar) or the COPV below it.
func (f frame) regOut() float64 {
	if f.valves&payload.ValvePressurizing != 0 {
		return f.tank
	}
	return math.Min(f.copv, 51)
}

// mainLine is the cross between the main valve and the injector: with main
// open it sits between the tank and the chamber, the injector taking most of
// the drop; shut, it holds only what the chamber leaves (2026-12-01). The
// line is chilled by the N2O through it, at ambient otherwise.
func (f frame) mainLine() (bar, degC float64) {
	if f.valves&payload.ValveMain == 0 {
		return f.chamber, 20
	}
	return f.chamber + 0.8*(f.tankBottom-f.chamber), f.n2oTemp
}

func (f frame) rocket() payload.RocketData {
	mainBar, mainC := f.mainLine()
	rssi, snr := f.groundLink()
	return payload.RocketData{
		GroundRSSIDbm:      rssi,
		GroundSNRQdB:       snr,
		State:              f.state,
		Substate:           f.substate,
		RegOutPressure:     cbar(f.regOut()),
		TankBottomPressure: cbar(f.tankBottom),
		ChamberPressure:    cbar(f.chamber),
		N2Pressure:         cbar(f.n2),
		QDPressure:         cbar(f.qd),
		N2OPressure:        cbar(f.n2o),
		COPVPressure:       cbar(f.copv),
		MainPressure:       cbar(mainBar),
		ProbeTemp1:         ddeg(f.probes[0]),
		ProbeTemp2:         ddeg(f.probes[1]),
		ProbeTemp3:         ddeg(f.probes[2]),
		ProbeTemp4:         ddeg(f.probes[3]),
		ProbeTemp5:         ddeg(f.probes[4]),
		ChamberTemp:        ddeg(f.chamberTemp),
		N2Temp:             ddeg(f.n2Temp),
		N2OTemp:            ddeg(f.n2oTemp),
		InjectorTemp:       ddeg(f.injectorTemp),
		MainTemp:           ddeg(mainC),
		Valves:             f.valves,
		// Every valve a claim: a demo is a fill that went well, with all four
		// hydras answering. A zero mask would replay as ten unknown valves.
		ValvesKnown:  0xFFFF,
		TankWeight:   dag(f.tankWeight),
		BottleWeight: dag(f.bottleWeight),
		Thrust1:      dagF(f.thrust),
		Thrust2:      dagF(f.thrust * 0.98),
		Thrust3:      dagF(f.thrust * 1.01),
		// Every hydra answering on this poll. A demo is a fill that went well,
		// so there is no dropout to reproduce; zero is the honest value rather
		// than a stand-in, and a page replaying this shows four live boards.
		HydraAgeDS: [communicatorid.HydraCount]uint8{},
		// The navigator answering on its own UART at 50 Hz.
		NavigatorAgeDS: 0,
		Navigator:      f.navigator(),
	}
}

// statusAck builds what cortex answers a poll with: CMD_ACK, the command being
// acked, then rocket_data_t.
func statusAck(f frame) ([]byte, error) {
	return packet.CortexStatusAck(f.rocket())
}

func main() {
	out := flag.String("out", filepath.Join("log", "demo_fill_and_launch.arxlog"),
		"where to write the recording")
	rate := flag.Float64("rate", 10, "polls per second, as ARX's heartbeat")
	seed := flag.Int64("seed", 1, "noise seed, so a run is repeatable")
	flag.Parse()

	if err := os.MkdirAll(filepath.Dir(*out), 0o755); err != nil {
		log.Fatalf("could not make the log directory: %v", err)
	}

	if err := write(*out, *rate, *seed); err != nil {
		log.Fatal(err)
	}

	log.Printf("wrote %s: %.0f s of mission at %g Hz", *out, tEnd, *rate)
}

// write generates the whole session into one recording.
//
// The offsets are written rather than waited out: a generator that slept
// through its own timeline would take six minutes to produce six minutes.
func write(path string, rate float64, seed int64) error {
	w, err := recording.Create(path)
	if err != nil {
		return fmt.Errorf("could not create %s: %w", path, err)
	}
	defer w.Close()

	period := time.Duration(float64(time.Second) / rate)
	status := (&command.StatusCommand{}).ToPacket()
	statusBytes := status.ToBytes()

	rng := rand.New(rand.NewSource(seed))

	for i := 0; i < int(tEnd*rate); i++ {
		t := float64(i) / rate

		ack, err := statusAck(at(t, rng))
		if err != nil {
			return fmt.Errorf("at t=%.1f: %w", t, err)
		}

		// A poll out and its answer back, as the live link records them.
		offset := period * time.Duration(i)
		if err := w.WriteAt(offset, recording.DirTX, statusBytes); err != nil {
			return err
		}
		if err := w.WriteAt(offset+4*time.Millisecond, recording.DirRX, ack); err != nil {
			return err
		}
	}

	return nil
}
