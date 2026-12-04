package sim

import (
	"bytes"
	"encoding/binary"
	"math"

	"missioncontrol/backend/models/packet"
	"missioncontrol/backend/models/packet/commandid"
	"missioncontrol/backend/models/packet/communicatorid"
	"missioncontrol/backend/models/packet/payload"
	"missioncontrol/backend/models/valve"
	"missioncontrol/backend/parser"
)

// Wire sentinels, comms.h.
const (
	pressureNoReading = 0xFFFF
	tempNoReading     = math.MinInt16
	liveZeroFloor     = 2400                               // PRESSURE_LIVE_ZERO_MIN: a floating input reads below it
	floatingCounts    = 1333                               // an open ADS1115 input sits near 0.25 V (bench, 2026)
	hydraSensorS      = 0.05                               // HYDRA_SENSORS_POLL_MS: the hydra reads its inputs at 20 Hz
	manCmdSetOutputs  = 3                                  // MAN_CMD_SET_OUTPUTS
	hydraServoFirst   = 3                                  // HYDRA_SERVO_VALVE_1; SERVO_2 follows
	hydraServoCount   = 2                                  // HYDRA_SERVO_COUNT
	hydraServoSize    = 3                                  // servo_angles_t: closed, open, slew step
	hydraOutputsSize  = 5 + hydraServoSize*hydraServoCount // hydra_outputs_t: channels, then the servos
)

// frame encodes one packet as lib/comms does.
func frame(from, to communicatorid.CommunicatorID, cmd commandid.CommandID, body []byte) []byte {
	pkt := packet.Packet{
		Header: packet.Header{
			Sync: packet.SyncByte, Version: packet.ProtocolVersion,
			SenderID: from, TargetID: to, CommandID: cmd, PayloadSize: byte(len(body)),
		},
		Raw: body,
	}
	return pkt.ToBytes()
}

func ackBody(cmd commandid.CommandID, data any) []byte {
	var b bytes.Buffer
	b.WriteByte(byte(cmd))
	if data != nil {
		binary.Write(&b, binary.LittleEndian, data)
	}
	return b.Bytes()
}

// decode reads one whole frame, whoever it is for.
func decode(f []byte) *packet.Packet {
	p := parser.NewParser()
	p.AnyTarget = true
	for _, b := range f {
		pkt, err := p.ParseByte(b)
		if err != nil {
			return nil
		}
		if pkt != nil {
			return pkt
		}
	}
	return nil
}

type spec struct {
	fullScale int
	liveZero  bool
}

// Boards are the hydras and lifts on cortex's RS485 bus, and the navigator on
// its UART. They do what the firmware's boards do with the plant's truth:
// each puts on its channels whatever signal cortex's routing says is wired
// there, as raw counts or deci-degC or decagrams, and drives its outputs as
// cortex last told it.
type Boards struct {
	plant   *Plant
	routing payload.Routing
	specs   [PressureCount]spec
	outputs [communicatorid.HydraCount][5]bool
	tared   bool

	// What each hydra's sensor task last read, and when it reads next: the
	// hydra answers a poll with its latest reading, not a fresh one.
	read     [communicatorid.HydraCount]hydraRead
	readNext [communicatorid.HydraCount]float64
	// A hydra that was off boots like a real one: every channel closed
	// (hydra_init), until cortex's next SET_OUTPUTS.
	wasOff [communicatorid.HydraCount]bool
}

type hydraRead struct {
	p [3]uint16
	t [3]int16
}

func NewBoards(p *Plant, c *Cortex) *Boards {
	b := &Boards{plant: p, routing: c.Routing()}
	var fs [PressureCount]int
	for i := range b.specs {
		f, lz := c.PressureSpec(i)
		b.specs[i] = spec{f, lz}
		fs[i] = f
	}
	p.SetPressureScales(fs)
	return b
}

// SetRouting follows cortex's table after a SET_ROUTING: the simulated
// wiring is whatever cortex believes it is, which keeps the routing page
// meaningful without asking anyone to move a wire.
func (b *Boards) SetRouting(r payload.Routing) {
	b.routing = r
	b.applyOutputs()
}

// applyOutputs turns the hydras' channels back into named valves for the
// plant. A hydra that has lost power drives nothing: its solenoids drop to
// their rest position (normally closed, but the abort valve is normally
// open: it dumps the tank), and its servos get no pulse and stay where they
// are. Run every step, so a board going down acts at once.
func (b *Boards) applyOutputs() {
	for v := valve.Valve(0); v < valve.Count; v++ {
		r := b.routing.Valves[v]
		b.plant.Command[v] = false
		b.plant.Hold[v] = false
		if !r.Board.IsHydra() || r.Channel >= 5 {
			continue
		}
		h := r.Board - communicatorid.FirstHydra
		if b.plant.Faults.HydraOffline[h] {
			b.wasOff[h] = true
			if int(r.Channel) >= hydraServoFirst {
				b.plant.Hold[v] = true
			} else {
				b.plant.Command[v] = v == valve.Abort && b.plant.Cfg.AbortNormallyOpen
			}
			continue
		}
		if b.wasOff[h] {
			b.wasOff[h] = false
			b.outputs[h] = [5]bool{}
		}
		b.plant.Command[v] = b.outputs[h][r.Channel]
	}
}

// Answer is a board's reply to one bus frame from cortex, or nil if nobody
// answers (an offline hydra, a frame for no one).
func (b *Boards) Answer(f []byte) []byte {
	pkt := decode(f)
	if pkt == nil {
		return nil
	}
	to := pkt.Header.TargetID

	switch {
	case to.IsHydra():
		// A frame is addressed to a hydra's fixed ID, and everything here is kept
		// by the role cortex's table says it plays. The reply stays from the ID.
		role := b.routing.HydraRoles[to-communicatorid.FirstHydra]
		h := int(role - communicatorid.FirstHydra)
		if b.plant.Faults.HydraOffline[h] {
			return nil
		}
		if pkt.Header.CommandID == commandid.ManualExec && len(pkt.Raw) >= 1+hydraOutputsSize && pkt.Raw[0] == manCmdSetOutputs {
			for ch := 0; ch < hydraServoFirst; ch++ {
				b.outputs[h][ch] = pkt.Raw[1+ch] == 1
			}
			// A servo moves only with angles: without them the hydra puts no
			// pulse on the pin, and the horn stays wherever it was.
			for s := 0; s < hydraServoCount; s++ {
				a := pkt.Raw[1+5+hydraServoSize*s:]
				if a[0] <= 180 && a[1] <= 180 {
					b.outputs[h][hydraServoFirst+s] = pkt.Raw[1+hydraServoFirst+s] == 1
				}
			}
			b.applyOutputs()
		}
		// Every packet gets the report back, a SET_OUTPUTS included.
		raw := b.hydraReport(role)
		return frame(to, communicatorid.Cortex, commandid.Ack, ackBody(commandid.Status, &raw))

	case to.IsLift():
		raw := b.liftReport(to)
		return frame(to, communicatorid.Cortex, commandid.Ack, ackBody(commandid.Status, &raw))
	}
	return nil
}

// counts is the ADS1115 reading for bar on a transducer: the inverse of
// cortex's pressure_decode.
func counts(bar float64, s spec) uint16 {
	if math.IsNaN(bar) {
		// An open wire floats near 0.25 V: under a live zero's floor, so
		// "no reading"; on the 0-5 V QD transducer, a steady ~5 bar.
		return floatingCounts
	}
	cbar := math.Max(0, bar*100)
	var c float64
	if s.liveZero {
		c = (cbar*640/float64(s.fullScale) + 8000) / 3
	} else {
		c = cbar * 800 / (3 * float64(s.fullScale))
	}
	return uint16(math.Max(0, math.Min(32767, math.Round(c))))
}

// sample is one pass of a hydra's sensor task: every input it has, through
// whatever the routing says is wired to it.
func (b *Boards) sample(board communicatorid.CommunicatorID) hydraRead {
	in := hydraRead{
		p: [3]uint16{floatingCounts, floatingCounts, floatingCounts}, // nothing wired
		t: [3]int16{tempNoReading, tempNoReading, tempNoReading},
	}
	for id, r := range b.routing.Pressures {
		if r.Board == board && r.Channel < 3 {
			in.p[r.Channel] = counts(b.plant.Pressure(id), b.specs[id])
		}
	}
	for id, r := range b.routing.Temperatures {
		if r.Board == board && r.Channel < 3 {
			if c := b.plant.Temperature(id); math.IsNaN(c) {
				in.t[r.Channel] = tempNoReading
			} else {
				in.t[r.Channel] = int16(math.Round(c * 10))
			}
		}
	}
	return in
}

func (b *Boards) hydraReport(board communicatorid.CommunicatorID) payload.HydraRaw {
	h := int(board - communicatorid.FirstHydra)
	if b.plant.T >= b.readNext[h] {
		b.read[h] = b.sample(board)
		b.readNext[h] = b.plant.T + hydraSensorS
	}
	p, t := b.read[h].p, b.read[h].t

	var bits uint8
	for ch := 0; ch < 5; ch++ {
		if b.outputs[h][ch] {
			bits |= 1 << ch
		}
	}
	return payload.HydraRaw{
		Pressure1: p[0], Pressure2: p[1], Pressure3: p[2],
		Temperature1: t[0], Temperature2: t[1], Temperature3: t[2],
		Bits: bits,
	}
}

func (b *Boards) liftReport(board communicatorid.CommunicatorID) payload.LiftRaw {
	var w [3]int16
	for id, r := range b.routing.Weights {
		if r.Board == board && r.Channel < 3 {
			w[r.Channel] = int16(math.Max(-32768, math.Min(32767, math.Round(b.plant.Weight(id)*100))))
		}
	}
	return payload.LiftRaw{Loadcell1: w[0], Loadcell2: w[1], Loadcell3: w[2]}
}

// The pad the demo flies from, and the simulator too.
const (
	padLat = 41.152482
	padLon = -8.611035
	padMSL = 98.0
)

// NavigatorFrame is the navigator's push to cortex: its sensors, its filter
// and its attitude, from the plant's flight.
func (b *Boards) NavigatorFrame(unixS uint32) []byte {
	p := b.plant
	sat := func(v float64) int16 { return int16(math.Max(-32768, math.Min(32767, math.Round(v)))) }
	baro := func(off float64) uint32 {
		return uint32(math.Round(101325*math.Pow(1-p.Alt/44330.77, 5.25588) + off))
	}
	up := (p.Az/gravity + 1) * payload.NavAccLSBPerG
	drift := p.FlightS * 6

	// Upright, leaning a little downrange as it flies; under canopy it swings.
	tilt := math.Min(p.FlightS, 30) * 0.004
	if p.Apogee {
		tilt = 0.3 + 0.1*math.Sin(p.FlightS)
	}
	unit := func(v float64) int16 { return int16(math.Round(v * 32767)) }

	flags := payload.NavFlagIMU | payload.NavFlagBaro1 | payload.NavFlagBaro2 |
		payload.NavFlagGPSTalking | payload.NavFlagGPSFix | payload.NavFlagFilterValid |
		payload.NavFlagOrientation
	if b.tared {
		flags |= payload.NavFlagTared
	}

	d := payload.NavigatorData{
		Flags: flags,
		AccX:  sat(p.noise(0.01) * payload.NavAccLSBPerG), AccY: sat(p.noise(0.01) * payload.NavAccLSBPerG),
		AccZ: sat(up + p.noise(0.01)*payload.NavAccLSBPerG),
		GyrX: sat(p.noise(0.2) * payload.NavGyrLSBPerDPS), GyrY: sat(p.noise(0.2) * payload.NavGyrLSBPerDPS),
		GyrZ:          sat(math.Min(p.FlightS, 10) * 2 * payload.NavGyrLSBPerDPS),
		Baro1Pressure: baro(60 + p.noise(3)), Baro1Temp: sat((p.Cfg.AmbientC - p.Alt*0.0065) * 10),
		Baro2Pressure: baro(p.noise(2)), Baro2Temp: sat((p.Cfg.AmbientC + 1 - p.Alt*0.0065) * 10),
		GPSLat:   int32(math.Round((padLat + drift/111320.0) * 1e7)),
		GPSLon:   int32(math.Round(padLon * 1e7)),
		GPSAlt:   int32(math.Round((padMSL + p.Alt) * 1000)),
		GPSSpeed: int32(math.Round(math.Min(p.FlightS, 1) * 6000)),
		GPSHdop:  92, GPSSats: 11, GPSTime: unixS,
		Altitude:      int32(math.Round(p.Alt * 100)),
		VelocityZ:     int32(math.Round(p.Vz * 100)),
		AccelerationZ: sat(p.Az / gravity * 1000),
		QuatW:         unit(math.Cos(tilt / 2)), QuatY: unit(math.Sin(tilt / 2)),
	}
	return frame(communicatorid.Navigator, communicatorid.Cortex, commandid.Ack, ackBody(commandid.Status, &d))
}

// NavigatorTold takes what cortex sent down the navigator UART: a tare.
func (b *Boards) NavigatorTold(f []byte) {
	if pkt := decode(f); pkt != nil && pkt.Header.CommandID == commandid.ManualExec {
		b.tared = true
	}
}
