package command

import (
	"missioncontrol/backend/models/missionstate"
	"missioncontrol/backend/models/packet"
	"missioncontrol/backend/models/packet/commandid"
	"missioncontrol/backend/models/packet/communicatorid"
	"missioncontrol/backend/models/packet/payload"
	"missioncontrol/backend/models/valve/valvestate"
)

// The JSON shape below is the frontend's contract and is deliberately
// unchanged: it is organised by BOARD (hydraUf, hydraLf, hydraFs), while
// rocket_data_t is organised by FUNCTION (tank pressure, chamber pressure).
// statusFromRocketData is where the two meet, and it is the only place that
// knows the correspondence -- nothing else may assume a field lives on a
// particular board.
type ParsedStatusResponse struct {
	OBC       OBC       `json:"obc"`
	HydraUF   HydraUF   `json:"hydraUf"`
	HydraLF   HydraLF   `json:"hydraLf"`
	HydraFS   HydraFS   `json:"hydraFs"`
	Navigator Navigator `json:"navigator"`
	// The ground link as cortex hears it (2026-10-02).
	Link   Link   `json:"link"`
	LiftR  LiftR  `json:"liftR"`
	LiftFS LiftFS `json:"liftFs"`
	Elytra Elytra `json:"elytra"`

	// One entry per hydra, in HYDRA_ID order. The only part of the status that
	// is about the link rather than the rocket: everything else above is a
	// reading, and a reading that has gone away looks exactly like a sensor
	// that was never fitted unless something says which board stopped talking.
	Boards []BoardHealth `json:"boards"`
}

// BoardHealth is one board's entry in board_health_t: how long ago cortex last
// heard from it, and whether cortex still counts it as live.
//
// Live is cortex's own verdict recomputed here, not a second opinion -- when it
// is false, cortex has already written PRESSURE_NO_READING and TEMP_NO_READING
// over that board's readings, so the dashes on the page and this flag have the
// same cause and must never disagree.
type BoardHealth struct {
	Board string `json:"board"`
	// Seconds since that board last answered, or nil when it has never
	// answered since cortex booted. nil is not "0 s ago": a board that has
	// never spoken is a wiring fault, and the two read differently on the pad.
	AgeS Reading `json:"ageS"`
	// Whether AgeS is a floor rather than a measurement: the wire saturates at
	// 25.4 s, so anything quieter than that reports the same number.
	Saturated bool `json:"saturated"`
	Live      bool `json:"live"`
}

// boardHealthFromRocketData reads board_health_t out into one entry per hydra,
// in HYDRA_ID order, then the navigator from navigator_age_ds -- the same
// byte semantics, so the same chip.
func boardHealthFromRocketData(r *payload.RocketData) []BoardHealth {
	out := make([]BoardHealth, 0, communicatorid.HydraCount+1)

	for i := range r.HydraAgeDS {
		id := communicatorid.FirstHydra + communicatorid.CommunicatorID(i)
		out = append(out, boardHealth(id, r.HydraAgeDS[i]))
	}

	return append(out, boardHealth(communicatorid.Navigator, r.NavigatorAgeDS))
}

func boardHealth(id communicatorid.CommunicatorID, age uint8) BoardHealth {
	h := BoardHealth{
		Board: id.String(),
		Live:  payload.BoardIsLive(age),
	}
	if age != payload.BoardAgeNever {
		s := float64(age) / 10.0
		h.AgeS = &s
		h.Saturated = age == payload.BoardAgeMax
	}

	return h
}

type OBC struct {
	State     missionstate.MissionState `json:"state"`
	Substate  missionstate.Substate     `json:"substate"`
	SdLogging bool                      `json:"sdLogging"`
	// SdWriting: a log file is open. SdLogging without it is a missing or
	// failed card on cortex.
	SdWriting bool `json:"sdWriting"`
}

type HydraUF struct {
	PressurizingValve valvestate.ValveState `json:"pressurizingValve"`
	VentValve         valvestate.ValveState `json:"ventValve"`
	ProbeThermo1      Reading               `json:"probeThermo1"`
	ProbeThermo2      Reading               `json:"probeThermo2"`
	ProbeThermo3      Reading               `json:"probeThermo3"`
	RegOutPressure    Reading               `json:"regOutPressure"`
	// The rocket's pressurizing tank, the N2 tank above the upper feed.
	// copv_pressure, added 2026-10-01.
	COPVPressure Reading `json:"copvPressure"`
}

type HydraLF struct {
	AbortValve         valvestate.ValveState `json:"abortValve"`
	MainValve          valvestate.ValveState `json:"mainValve"`
	ProbeThermo1       Reading               `json:"probeThermo1"`
	ProbeThermo2       Reading               `json:"probeThermo2"`
	ChamberTemperature Reading               `json:"chamberTemperature"`
	// The injector thermocouple (2026-10-02); null until routed.
	InjectorTemperature Reading `json:"injectorTemperature"`
	TankBottomPressure  Reading `json:"tankBottomPressure"`
	ChamberPressure     Reading `json:"chamberPressure"`
	// The cross between the main valve and the injector (2026-12-01):
	// "Pressure Main" and "T-Main". Telemetry only; T-Main is null until routed.
	MainPressure    Reading `json:"mainPressure"`
	MainTemperature Reading `json:"mainTemperature"`
}

type HydraFS struct {
	N2      N2      `json:"n2"`
	N2O     N2O     `json:"n2o"`
	QuickDC QuickDC `json:"quickDc"`
}

type N2 struct {
	FillValve  valvestate.ValveState `json:"fillValve"`
	PurgeValve valvestate.ValveState `json:"purgeValve"`
	Pressure   Reading               `json:"pressure"`
	// T1 N2, at the station. On the wire since the start, sent since 2026-11-07.
	Temperature Reading `json:"temperature"`
}

// The filling-station N2O line: P2 N2O and T2 N2O on the hydraulic P&ID,
// between the ball valve and the fill solenoid. The tank's own top and bottom
// taps are on HydraUF / HydraLF, not here.
type N2O struct {
	FillValve   valvestate.ValveState `json:"fillValve"`
	PurgeValve  valvestate.ValveState `json:"purgeValve"`
	Pressure    Reading               `json:"pressure"`
	Temperature Reading               `json:"temperature"`
}

// QuickDC.Pressure is P2 N2 on the P&ID: the transducer at the N2 supply
// panel, on the far side of the N2 quick connector from the rocket.
type QuickDC struct {
	N2Valve  valvestate.ValveState `json:"n2Valve"`
	N2OValve valvestate.ValveState `json:"n2oValve"`
	Pressure Reading               `json:"pressure"`
}

// Link is the ground link as cortex measured it on the last frame it received
// from mission control. Null until cortex has heard one.
type Link struct {
	RSSIDbm Reading `json:"rssiDbm"`
	SNRDb   Reading `json:"snrDb"`
}

// linkNoReading is LINK_NO_READING: a real reading is clamped to -127.
const linkNoReading = -128

func linkFromRocketData(r *payload.RocketData) Link {
	if r.GroundRSSIDbm == linkNoReading || r.GroundSNRQdB == linkNoReading {
		return Link{}
	}
	rssi := float64(r.GroundRSSIDbm)
	snr := float64(r.GroundSNRQdB) / 4
	return Link{RSSIDbm: &rssi, SNRDb: &snr}
}

// Navigator is navigator_data_t in display units, and whether to believe it.
//
// Every number is a Reading because every one of them can be absent: the
// navigator has never spoken (AgeS nil), or its flags do not vouch for that
// sensor, or the field holds the wire's own no-reading value. nil is drawn as
// a dash, never as a zero that looks like a measurement -- 0 m of altitude, a
// fix at the equator.
type Navigator struct {
	// Seconds since cortex last heard the navigator, nil if never. Live is
	// cortex's own staleness verdict, the one the hydras get.
	AgeS Reading `json:"ageS"`
	Live bool    `json:"live"`

	// navigator_flag_t, spelled out.
	IMUOk       bool `json:"imuOk"`
	Baro1Ok     bool `json:"baro1Ok"`
	Baro2Ok     bool `json:"baro2Ok"`
	GPSTalking  bool `json:"gpsTalking"`
	GPSFix      bool `json:"gpsFix"`
	FilterValid bool `json:"filterValid"`
	Tared       bool `json:"tared"`

	IMU    IMU    `json:"imu"`
	Baro1  Baro   `json:"baro1"` // BMP280
	Baro2  Baro   `json:"baro2"` // BMP388, the one the filter prefers
	GPS    GPS    `json:"gps"`
	Kalman Kalman `json:"kalman"`

	// The rocket's attitude, rocket frame -> earth frame (z up), from the
	// navigator's Madgwick filter. nil until that filter runs. Yaw has no
	// magnetometer behind it and drifts; roll and pitch are held by gravity.
	Orientation *Quaternion `json:"orientation"`
}

type Quaternion struct {
	W float64 `json:"w"`
	X float64 `json:"x"`
	Y float64 `json:"y"`
	Z float64 `json:"z"`
}

type IMU struct {
	AccelX Reading `json:"accelX"` // g
	AccelY Reading `json:"accelY"`
	AccelZ Reading `json:"accelZ"`
	GyroX  Reading `json:"gyroX"` // deg/s
	GyroY  Reading `json:"gyroY"`
	GyroZ  Reading `json:"gyroZ"`
}

type Baro struct {
	Pressure    Reading `json:"pressure"`    // hPa
	Temperature Reading `json:"temperature"` // degC
}

type GPS struct {
	Latitude           Reading `json:"latitude"`           // deg
	Longitude          Reading `json:"longitude"`          // deg
	Altitude           Reading `json:"altitude"`           // m above MSL
	HorizontalVelocity Reading `json:"horizontalVelocity"` // m/s
	SatCount           Reading `json:"satCount"`
	Hdop               Reading `json:"hdop"`
	Time               Reading `json:"time"` // unix s
}

// Kalman is the navigator's filter: altitude above the pad, vertical velocity
// and vertical acceleration with gravity removed.
type Kalman struct {
	Altitude      Reading `json:"altitude"`      // m AGL
	VelocityZ     Reading `json:"velocityZ"`     // m/s, up
	AccelerationZ Reading `json:"accelerationZ"` // g, up
}

func num(v float64) Reading { return &v }

// navigatorFromRocketData is the only place navigator_data_t's units and
// flags are interpreted.
func navigatorFromRocketData(r *payload.RocketData) Navigator {
	out := Navigator{}
	if r.NavigatorAgeDS == payload.BoardAgeNever {
		return out
	}

	n := &r.Navigator
	out.AgeS = num(float64(r.NavigatorAgeDS) / 10.0)
	out.Live = payload.BoardIsLive(r.NavigatorAgeDS)
	out.IMUOk = n.Has(payload.NavFlagIMU)
	out.Baro1Ok = n.Has(payload.NavFlagBaro1)
	out.Baro2Ok = n.Has(payload.NavFlagBaro2)
	out.GPSTalking = n.Has(payload.NavFlagGPSTalking)
	out.GPSFix = n.Has(payload.NavFlagGPSFix)
	out.FilterValid = n.Has(payload.NavFlagFilterValid)
	out.Tared = n.Has(payload.NavFlagTared)

	if out.IMUOk {
		g := func(c int16) Reading { return num(float64(c) / payload.NavAccLSBPerG) }
		dps := func(c int16) Reading { return num(float64(c) / payload.NavGyrLSBPerDPS) }
		out.IMU = IMU{
			AccelX: g(n.AccX), AccelY: g(n.AccY), AccelZ: g(n.AccZ),
			GyroX: dps(n.GyrX), GyroY: dps(n.GyrY), GyroZ: dps(n.GyrZ),
		}
	}

	baro := func(ok bool, pa uint32, t int16) Baro {
		if !ok {
			return Baro{}
		}
		b := Baro{Temperature: degC(t)}
		if pa != payload.NavPressureNoReading {
			b.Pressure = num(float64(pa) / 100.0)
		}
		return b
	}
	out.Baro1 = baro(out.Baro1Ok, n.Baro1Pressure, n.Baro1Temp)
	out.Baro2 = baro(out.Baro2Ok, n.Baro2Pressure, n.Baro2Temp)

	if out.GPSTalking {
		out.GPS.SatCount = num(float64(n.GPSSats))
		if n.GPSHdop != 0xFFFF {
			out.GPS.Hdop = num(float64(n.GPSHdop) / 100.0)
		}
		if n.GPSTime != 0 {
			out.GPS.Time = num(float64(n.GPSTime))
		}
	}
	if out.GPSFix {
		out.GPS.Latitude = num(float64(n.GPSLat) / 1e7)
		out.GPS.Longitude = num(float64(n.GPSLon) / 1e7)
		out.GPS.Altitude = num(float64(n.GPSAlt) / 1000.0)
		out.GPS.HorizontalVelocity = num(float64(n.GPSSpeed) / 1000.0)
	}

	if n.Has(payload.NavFlagOrientation) {
		unit := func(v int16) float64 { return float64(v) / 32767.0 }
		out.Orientation = &Quaternion{W: unit(n.QuatW), X: unit(n.QuatX), Y: unit(n.QuatY), Z: unit(n.QuatZ)}
	}

	if out.FilterValid {
		out.Kalman = Kalman{
			Altitude:      num(float64(n.Altitude) / 100.0),
			VelocityZ:     num(float64(n.VelocityZ) / 100.0),
			AccelerationZ: num(float64(n.AccelerationZ) / 1000.0),
		}
	}

	return out
}

// The loadcells DO come off the wire, so they stay numbers. What cortex sends
// for a lift board it has never heard from is 0, which is indistinguishable
// from an empty cell here. board_health_t covers the hydras only, so unlike a
// pressure or a temperature a weight still has no sentinel and no entry in
// Boards -- cortex tracks lift_ever_heard internally but does not send it, so
// there is nothing here to read and nothing ARX can fix by guessing.
type LiftR struct {
	MainEmatch *bool   `json:"mainEmatch"`
	Loadcell1  float64 `json:"loadcell1"`
	Loadcell2  float64 `json:"loadcell2"`
	Loadcell3  float64 `json:"loadcell3"`
}

type LiftFS struct {
	N2OLoadcell float64 `json:"n2oLoadcell"`
}

type Elytra struct {
	DrogueChuteEmatch *bool `json:"drogueChuteEmatch"`
	MainChuteEmatch   *bool `json:"mainChuteEmatch"`
}

// Unit conversions out of the wire's integer units. The old code divided
// everything by 100; only pressure was ever right.
// A sensor reading, or nil when the board reported it has none: the wire
// carries PRESSURE_NO_READING (UINT16_MAX) for a transducer whose ADC did not
// answer and HYDRA_TEMP_NO_READING (INT16_MIN) for a faulted or unplugged
// thermocouple (lib/comms/comms.h, src/hydra/include/thermo.h). nil encodes as
// JSON null, which the frontend renders as "not connected" -- never as
// 655.35 bar or -3276.8 degC, which is what showing the raw sentinel did.
type Reading = *float64

const (
	pressureNoReading    uint16 = 0xFFFF
	temperatureNoReading int16  = -32768
)

func bar(centibar uint16) Reading { // centi-bar
	if centibar == pressureNoReading {
		return nil
	}
	v := float64(centibar) / 100.0
	return &v
}

func degC(decidegC int16) Reading { // deci-degC
	if decidegC == temperatureNoReading {
		return nil
	}
	v := float64(decidegC) / 10.0
	return &v
}

// counts is a hydra's raw pressure: an ADS1115 count, or nil for the sentinel.
func counts(c uint16) *uint16 {
	if c == pressureNoReading {
		return nil
	}
	return &c
}

func kg16(decagrams int16) float64 { return float64(decagrams) / 100.0 } // decagrams
func kg32(decagrams int32) float64 { return float64(decagrams) / 100.0 }

func statusFromRocketData(r *payload.RocketData) ParsedStatusResponse {
	// Unknown when the hydra driving that valve has gone quiet, or when no
	// board is routed to it. Cortex writes VALVE_CLOSED for a valve it cannot
	// reach, so without this check a dead board's vent reads "closed" on the
	// ground -- the one thing nobody may infer from silence. Same treatment
	// the readings get: the frontend draws it grey and dashed and says so.
	open := func(bit uint16) valvestate.ValveState {
		if !r.IsKnown(bit) {
			return valvestate.Unknown
		}
		if r.IsOpen(bit) {
			return valvestate.Opened
		}
		return valvestate.Closed
	}

	return ParsedStatusResponse{
		OBC: OBC{
			State:     missionstate.MissionState(r.State),
			Substate:  missionstate.Substate(r.Substate),
			SdLogging: r.CortexFlags&payload.CortexFlagLogOn != 0,
			SdWriting: r.CortexFlags&payload.CortexFlagLogWriting != 0,
		},
		HydraUF: HydraUF{
			PressurizingValve: open(payload.ValvePressurizing),
			VentValve:         open(payload.ValveVent),
			ProbeThermo1:      degC(r.ProbeTemp1),
			ProbeThermo2:      degC(r.ProbeTemp2),
			ProbeThermo3:      degC(r.ProbeTemp3),
			RegOutPressure:    bar(r.RegOutPressure),
			COPVPressure:      bar(r.COPVPressure),
		},
		HydraLF: HydraLF{
			AbortValve:          open(payload.ValveAbort),
			MainValve:           open(payload.ValveMain),
			ProbeThermo1:        degC(r.ProbeTemp4),
			ProbeThermo2:        degC(r.ProbeTemp5),
			ChamberTemperature:  degC(r.ChamberTemp),
			InjectorTemperature: degC(r.InjectorTemp),
			TankBottomPressure:  bar(r.TankBottomPressure),
			ChamberPressure:     bar(r.ChamberPressure),
			MainPressure:        bar(r.MainPressure),
			MainTemperature:     degC(r.MainTemp),
		},
		HydraFS: HydraFS{
			N2: N2{
				FillValve:   open(payload.ValveN2Fill),
				PurgeValve:  open(payload.ValveN2Purge),
				Pressure:    bar(r.N2Pressure),
				Temperature: degC(r.N2Temp),
			},
			N2O: N2O{
				FillValve:   open(payload.ValveN2OFill),
				PurgeValve:  open(payload.ValveN2OPurge),
				Pressure:    bar(r.N2OPressure),
				Temperature: degC(r.N2OTemp),
			},
			QuickDC: QuickDC{
				N2Valve:  open(payload.ValveN2QuickDC),
				N2OValve: open(payload.ValveN2OQuickDC),
				Pressure: bar(r.QDPressure),
			},
		},
		Navigator: navigatorFromRocketData(r),
		Link:      linkFromRocketData(r),
		LiftR: LiftR{
			Loadcell1: kg32(r.Thrust1),
			Loadcell2: kg32(r.Thrust2),
			Loadcell3: kg32(r.Thrust3),
			// No ematch or recovery flags in rocket_data_t yet -- cortex has
			// RECOVERY_1/2/3 pins and nothing reading them. nil, not false:
			// "not fired" is a claim nothing has made.
			MainEmatch: nil,
		},
		LiftFS: LiftFS{N2OLoadcell: kg16(r.BottleWeight)},
		Elytra: Elytra{},
		Boards: boardHealthFromRocketData(r),
	}
}

// ParsedHydraResponse is one hydra answering a poll directly.
//
// Not part of the flight path -- in flight cortex aggregates and ARX never
// hears from a hydra. It exists because the bench does exactly that, and
// because raw per-board numbers are what you want when a reading looks wrong.
type ParsedHydraResponse struct {
	Board string `json:"board"`
	// ADS1115 counts as the hydra sent them, null = no reading. Not bar:
	// since 2026-10-01 only cortex knows which transducer is on an input.
	PressureCounts []*uint16 `json:"pressureCounts"`
	Temperature    []Reading `json:"temperatures"` // degC, null = no reading
	Channels       []bool    `json:"channels"`     // valve_1..3, servo_1..2, commanded
}

func hydraFromRaw(sender communicatorid.CommunicatorID, h *payload.HydraRaw) ParsedHydraResponse {
	channels := make([]bool, 5)
	for i := range channels {
		channels[i] = h.Channel(i)
	}

	return ParsedHydraResponse{
		Board:          sender.String(),
		PressureCounts: []*uint16{counts(h.Pressure1), counts(h.Pressure2), counts(h.Pressure3)},
		Temperature:    []Reading{degC(h.Temperature1), degC(h.Temperature2), degC(h.Temperature3)},
		Channels:       channels,
	}
}

// StatusCommand is the poll ARX sends on its heartbeat.
type StatusCommand struct {
	RemoteCommand
}

func (c *StatusCommand) ToString() string { return "Status" }

func (c *StatusCommand) ToPacket() packet.Packet {
	return packet.NewEmpty(communicatorid.MissionControl, communicatorid.Cortex, commandid.Status)
}
