package payload

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"missioncontrol/backend/models/packet/commandid"
	"missioncontrol/backend/models/packet/communicatorid"
)

// Sizes are the firmware's, checked against sizeof() rather than counted by
// hand. payload_size() in comms.cpp derives an ACK's size from the *sender*,
// which is why decoding below switches on sender id and not on anything in the
// payload itself.
const (
	AckCmdSize        = 1   // the command_id_t an ACK leads with
	HydraRawSize      = 13  // hydra_raw_data_t
	LiftRawSize       = 6   // lift_raw_data_t
	IgnitionSize      = 11  // ignition_data_t (2026-10-02; was 1)
	RocketDataSize    = 132 // rocket_data_t: 62 through board_health_t (+4 2026-12-01, main line), the navigator, cortex's link quality (+2 2026-10-02), cortex_flags (+1 2026-10-21)
	NavigatorDataSize = 66  // navigator_data_t, with the attitude quaternion
	NackPayloadSize   = 1   // nack_payload_t
)

// HydraRaw is hydra_raw_data_t: what one hydra reports when polled.
//
// The valve bits are *commanded* state, not sensed -- a solenoid has no
// feedback contact -- so they say what cortex last told the board, which is
// exactly what the divergence gate compares.
type HydraRaw struct {
	NoBody
	// ADS1115 counts, 0..INT16_MAX, or PRESSURE_NO_READING (2026-10-01).
	// Not centi-bar: which transducer is on an input is cortex's routing, so
	// cortex decodes and a hydra cannot.
	Pressure1    uint16
	Pressure2    uint16
	Pressure3    uint16
	Temperature1 int16 // deci-degC
	Temperature2 int16
	Temperature3 int16
	Bits         uint8
}

// Bit positions within HydraRaw.Bits, verified against the compiled struct.
// GCC packs bitfields LSB-first on little endian, so valve_1 is bit 0.
const (
	HydraValve1 uint8 = 1 << iota
	HydraValve2
	HydraValve3
	HydraServo1
	HydraServo2
)

func (h *HydraRaw) Channel(i int) bool { return h.Bits&(1<<uint(i)) != 0 }

// LiftRaw is lift_raw_data_t: three loadcells in decagrams. Conversion is done
// on the lift board, so these are already scaled -- no calibration here.
type LiftRaw struct {
	NoBody
	Loadcell1 int16
	Loadcell2 int16
	Loadcell3 int16
}

// IgnitionData is ignition_data_t: the ignition board's answer to a STATUS
// from mission control (2026-10-02).
type IgnitionData struct {
	NoBody
	Flags   uint8 // IgnitionFlag* bits
	RSSIDbm int8  // last frame ignition received
	SNRQdB  int8  // its SNR, quarter-dB
	UptimeS uint32
	VsysMV  uint16 // the Pico's VSYS
	MCUTemp int16  // RP2040 die, deci-degC
}

// ignition_flag_t.
const (
	IgnitionFlagKey    = 1 << 0 // arm key on
	IgnitionFlagPrimed = 1 << 1 // mission control's FIRE ACKed, cortex's answer pending
	IgnitionFlagFired  = 1 << 2 // e-match output driven; latched
	IgnitionFlagHeard  = 1 << 3 // RSSI/SNR are from a real frame
	IgnitionFlagOutput = 1 << 4 // LGC_IGNITE (GP11) high now; drops after the 5 s burn
)

// RocketData is rocket_data_t: cortex's aggregated view of the whole rocket,
// and the payload the status panel is built from. Field order and types are the
// C struct's, so binary.Read maps it directly.
//
// Nothing produces one yet -- cortex's tick has no caller as of 2026-09-14 --
// but the layout is settled, so decoding it now costs nothing and means the day
// cortex answers a CMD_STATUS there is no second round of protocol work.
type RocketData struct {
	NoBody
	State    uint8
	Substate uint8

	// pressures_t, centi-bar, in pressure_id_t order. COPVPressure was
	// appended 2026-10-01 and shifted everything below it by two bytes.
	RegOutPressure     uint16
	TankBottomPressure uint16
	ChamberPressure    uint16
	N2Pressure         uint16 // filling-station N2 supply line
	QDPressure         uint16 // quick disconnect
	N2OPressure        uint16 // filling-station N2O supply line (was n2o_qd_pressure)
	COPVPressure       uint16 // rocket pressurizing tank
	// main_pressure, appended 2026-12-01: the cross between the main valve
	// and the injector ("Pressure Main"). Telemetry only.
	MainPressure uint16

	// temperatures_t, deci-degC
	ProbeTemp1  int16
	ProbeTemp2  int16
	ProbeTemp3  int16
	ProbeTemp4  int16
	ProbeTemp5  int16
	ChamberTemp int16
	N2Temp      int16
	N2OTemp     int16
	// injector_temp, appended 2026-10-02: cortex launches on it reaching
	// IGNITION_INJECTOR_TEMP or on its timer, whichever is first.
	InjectorTemp int16
	// main_temp, appended 2026-12-01: T-Main, the thermocouple on the same
	// cross. Telemetry only.
	MainTemp int16

	// valves_t -- see the bit constants below, which are NOT valve_id_t order
	Valves uint16

	// valves_t again: which bits of Valves are a claim, same bit order.
	//
	// A valve bit is one bit wide and cannot carry a sentinel the way a
	// pressure carries PRESSURE_NO_READING, and cortex writes VALVE_CLOSED for
	// a valve it cannot reach -- so a hydra that went quiet used to leave its
	// vent reading "closed" on the ground. A cleared bit here means the state
	// beside it is a leftover, not a report. Added 2026-09-22.
	ValvesKnown uint16

	// weights_t, decagrams
	TankWeight   int16
	BottleWeight int16
	Thrust1      int32
	Thrust2      int32
	Thrust3      int32

	// board_health_t: how long ago each hydra last answered cortex's poll,
	// deciseconds, indexed by HYDRA_ID -- UF, LF, N2, N2O. Appended to
	// rocket_data_t on 2026-09-22; a frame from firmware older than that is
	// four bytes short and the parser rejects it on length rather than
	// silently reading a truncated struct.
	HydraAgeDS [communicatorid.HydraCount]uint8

	// The navigator's last report as cortex holds it, and how long ago it
	// came (deciseconds, BoardAgeNever until it has spoken). Appended on
	// 2026-09-27 so every offset above is unchanged.
	NavigatorAgeDS uint8
	Navigator      NavigatorData

	// The ground link as cortex hears it (2026-10-02): RSSI dBm and SNR
	// quarter-dB of the last frame from mission control, -128 until one.
	GroundRSSIDbm int8
	GroundSNRQdB  int8

	// cortex_flags (2026-10-21): CortexFlagLogOn and friends.
	CortexFlags uint8
}

// rocket_data_t.cortex_flags.
const (
	CortexFlagLogOn      = 1 << 0 // the ground started the SD log and it is on
	CortexFlagLogWriting = 1 << 1 // a log file is open; LogOn without it: no card, or it failed
)

// NavigatorData is navigator_data_t: raw readings in sensor units, the GPS,
// and the three filtered fields cortex's flight detectors read. Flags says
// which of them the navigator vouches for.
type NavigatorData struct {
	Flags uint8

	AccX, AccY, AccZ int16 // counts, NavAccLSBPerG
	GyrX, GyrY, GyrZ int16 // counts, NavGyrLSBPerDPS

	Baro1Pressure uint32 // BMP280, Pa
	Baro1Temp     int16  // deci-degC
	Baro2Pressure uint32 // BMP388, Pa
	Baro2Temp     int16

	GPSLat   int32 // 1e-7 deg
	GPSLon   int32
	GPSAlt   int32 // mm above MSL
	GPSSpeed int32 // mm/s over ground
	GPSHdop  uint16
	GPSSats  uint8
	GPSTime  uint32 // unix s, 0 until the GPS has a date

	Altitude      int32 // cm AGL
	VelocityZ     int32 // cm/s, up
	AccelerationZ int16 // milli-g, up, gravity removed

	// Attitude, rocket frame -> earth (z up), each part over 32767.
	QuatW, QuatX, QuatY, QuatZ int16
}

// navigator_flag_t.
const (
	NavFlagIMU uint8 = 1 << iota
	NavFlagBaro1
	NavFlagBaro2
	NavFlagGPSTalking
	NavFlagGPSFix
	NavFlagFilterValid
	NavFlagTared
	NavFlagOrientation
)

// Wire units of NavigatorData, from lib/comms/comms.h.
const (
	NavAccLSBPerG        = 2048.0
	NavGyrLSBPerDPS      = 16.4
	NavPressureNoReading = uint32(0xFFFFFFFF)
)

func (n *NavigatorData) Has(flag uint8) bool { return n.Flags&flag != 0 }

// Wire vocabulary for HydraAgeDS, from lib/comms/comms.h. Deciseconds in a
// uint8_t, so the range tops out at 25.4 s and the top two values are reserved.
const (
	// BoardAgeMax is a saturated age: the board has been quiet for at least
	// this long. A floor, not a measurement.
	BoardAgeMax uint8 = 254
	// BoardAgeNever is a board that has not answered once since cortex booted
	// -- a wiring fault rather than a board that died, and the ground says
	// different things about the two, which is why they are not the same value.
	BoardAgeNever uint8 = 255
	// BoardStaleDS is cortex's own threshold: at or past it, cortex stops
	// presenting that board's readings as live and writes the NO_READING
	// sentinels over them. ARX repeats the comparison rather than inventing
	// one, so the ground and the board agree on what "gone" means.
	BoardStaleDS uint8 = 5
)

// HydraAge returns how long ago a hydra last answered, or false when id is not
// a hydra -- lift and ignition boards are polled but carry no age on the wire.
func (r *RocketData) HydraAge(id communicatorid.CommunicatorID) (uint8, bool) {
	if !id.IsHydra() {
		return 0, false
	}
	return r.HydraAgeDS[id-communicatorid.FirstHydra], true
}

// BoardIsLive mirrors board_is_live() in src/cortex/src/health.cpp.
func BoardIsLive(ageDS uint8) bool { return ageDS < BoardStaleDS }

// Bit positions within RocketData.Valves, verified against the compiled struct.
//
// **This is not valve_id_t order.** valve_id_t runs Pressurizing, Vent, Abort,
// Main...; valves_t declares Abort, Vent, Main, Pressurizing... Indexing this
// bitfield by valve id transposes four valves and still round-trips any
// symmetric pattern, so always go through these names.
const (
	ValveAbort uint16 = 1 << iota
	ValveVent
	ValveMain
	ValvePressurizing
	ValveN2Fill
	ValveN2Purge
	ValveN2QuickDC
	ValveN2OFill
	ValveN2OPurge
	ValveN2OQuickDC
)

func (r *RocketData) IsOpen(bit uint16) bool { return r.Valves&bit != 0 }

// IsKnown says whether cortex is vouching for that valve's state: its hydra is
// routed and still answering. When false, IsOpen is a leftover and the ground
// must show the valve as unknown rather than as whatever it last was.
func (r *RocketData) IsKnown(bit uint16) bool { return r.ValvesKnown&bit != 0 }

// Ack is an ack_payload_t: the command being acknowledged, then the sender's
// status data if that command was CMD_STATUS.
type Ack struct {
	NoBody
	Cmd commandid.CommandID

	// At most one of these is non-nil, chosen by the sender -- or, for
	// Routing, by the command being acknowledged.
	Rocket   *RocketData
	Hydra    *HydraRaw
	Lift     *LiftRaw
	Ignition *IgnitionData
	Routing  *Routing
}

// Nack is a nack_payload_t.
type Nack struct {
	NoBody
	Cmd commandid.CommandID
}

// DecodeAck maps an ACK payload onto its typed form.
//
// The sender decides the shape, exactly as payload_size() does. An ACK of
// anything other than CMD_STATUS carries no data beyond the command id, which
// is what a hydra's SET_OUTPUTS acknowledgement looks like.
func DecodeAck(sender communicatorid.CommunicatorID, body []byte) (*Ack, error) {
	if len(body) < AckCmdSize {
		return nil, fmt.Errorf("ack payload is empty")
	}

	ack := &Ack{Cmd: commandid.CommandID(body[0])}
	rest := body[AckCmdSize:]

	// Cortex answers both routing commands with the table it is running. Only
	// cortex holds one, so the sender is checked rather than assumed.
	if ack.Cmd == commandid.GetRouting || ack.Cmd == commandid.SetRouting {
		if sender != communicatorid.Cortex {
			return nil, fmt.Errorf("routing ack from %s, which holds no routing", sender)
		}
		r, err := DecodeRouting(rest)
		if err != nil {
			return nil, err
		}
		ack.Routing = r
		return ack, nil
	}

	if ack.Cmd != commandid.Status {
		return ack, nil
	}

	read := func(into any, want int) error {
		if len(rest) < want {
			return fmt.Errorf("status ack from %s: got %d payload bytes, want %d",
				sender, len(rest), want)
		}
		return binary.Read(bytes.NewReader(rest[:want]), binary.LittleEndian, into)
	}

	switch {
	case sender == communicatorid.Cortex:
		ack.Rocket = &RocketData{}
		return ack, read(ack.Rocket, RocketDataSize)

	case sender.IsHydra():
		ack.Hydra = &HydraRaw{}
		return ack, read(ack.Hydra, HydraRawSize)

	case sender.IsLift():
		ack.Lift = &LiftRaw{}
		return ack, read(ack.Lift, LiftRawSize)

	case sender == communicatorid.Ignition:
		ack.Ignition = &IgnitionData{}
		return ack, read(ack.Ignition, IgnitionSize)

	default:
		return nil, fmt.Errorf("status ack from %s, which sends no status data", sender)
	}
}
