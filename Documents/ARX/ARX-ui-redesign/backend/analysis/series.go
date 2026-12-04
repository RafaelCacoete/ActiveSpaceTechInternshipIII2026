// Package analysis turns a whole recording into columns for the analysis
// page: every channel at the rate it was recorded, the valves and the mission
// state beside them, and every command that went up with the answer it got.
//
// Replay streams a recording in real time and the page only ever holds what
// has played; analysis needs the whole file at once, to zoom, to find events
// and to correlate. Both decode with the same parser and the same
// statusFromRocketData, so they cannot disagree about what was recorded.
//
// The page never holds the whole of a long recording. A cortex card is 100 Hz
// for hours, a million frames, so the columns stay here: the page gets an
// overview thinned to what a plot can show (window.go), asks again for the
// stretch it zooms into, and everything that must see every frame -- derived
// channels, events, the summary, window statistics, correlation -- is
// computed here, on all of them.
package analysis

import (
	"encoding/binary"
	"fmt"
	"math"
	"time"

	"missioncontrol/backend/models/command"
	"missioncontrol/backend/models/packet"
	"missioncontrol/backend/models/packet/commandid"
	"missioncontrol/backend/models/packet/communicatorid"
	"missioncontrol/backend/models/packet/programid"
	"missioncontrol/backend/models/valve"
	"missioncontrol/backend/models/valve/valveoverride"
	"missioncontrol/backend/models/valve/valvestate"
	"missioncontrol/backend/parser"
	"missioncontrol/backend/recording"
)

// Channel is one numeric signal. Values line up with Series.T; NaN is no
// reading (a gap, never a zero). float32 and NaN rather than *float64: an
// hour at 100 Hz is ten million values, and a pointer each would be ten
// million allocations and four times the memory.
type Channel struct {
	ID    string
	Label string
	Unit  string
	Group string
	// Computed here rather than recorded (a rate, a flow).
	Derived bool
	Values  []float32
}

// gap is the value of a missing reading.
var gap = float32(math.NaN())

func isGap(v float32) bool { return v != v }

// ValveTrack is one valve's state per frame (valvestate numbers).
type ValveTrack struct {
	ID     int
	Name   string
	States []uint8
}

// Command is one command that went up, and what came back for it.
type Command struct {
	T       int64  `json:"t"` // ms from the recording's start
	Kind    string `json:"kind"`
	Text    string `json:"text"`
	Valve   *int   `json:"valve,omitempty"`
	Open    *bool  `json:"open,omitempty"` // a valve command: open, closed; nil for auto
	Answer  string `json:"answer,omitempty"`
	From    string `json:"from,omitempty"` // who answered
	AnswerT int64  `json:"answerT,omitempty"`
}

// Series is a whole recording, decoded. It stays on the backend; the page
// gets views of it (view.go).
type Series struct {
	File        string
	StartUnixMs int64
	DurationMs  int64
	T           []int64 // ms from the start, one per STATUS frame
	Channels    []*Channel
	Valves      []ValveTrack
	State       []uint8
	Substate    []uint8
	Commands    []Command
}

// End is the time of the last STATUS frame, which is where the plots end.
func (s *Series) End() int64 {
	if len(s.T) == 0 {
		return 0
	}
	return s.T[len(s.T)-1]
}

// Channel by id, or nil.
func (s *Series) Channel(id string) *Channel {
	for _, c := range s.Channels {
		if c.ID == id {
			return c
		}
	}
	return nil
}

type channelDef struct {
	id, label, unit, group string
	get                    func(*command.ParsedStatusResponse) *float64
}

func val(f float64) *float64 { return &f }

func sum(vs ...float64) *float64 {
	t := 0.0
	for _, v := range vs {
		t += v
	}
	return &t
}

// The channels, in the order the page lists them. IDs are the frontend's.
var channelDefs = []channelDef{
	{"tankBottom", "Tank (PI-LF)", "bar", "N2O tank", func(s *command.ParsedStatusResponse) *float64 { return s.HydraLF.TankBottomPressure }},
	{"probe1", "Probe T1 (top)", "°C", "N2O tank", func(s *command.ParsedStatusResponse) *float64 { return s.HydraUF.ProbeThermo1 }},
	{"probe2", "Probe T2", "°C", "N2O tank", func(s *command.ParsedStatusResponse) *float64 { return s.HydraUF.ProbeThermo2 }},
	{"probe3", "Probe T3", "°C", "N2O tank", func(s *command.ParsedStatusResponse) *float64 { return s.HydraUF.ProbeThermo3 }},
	{"probe4", "Probe T4", "°C", "N2O tank", func(s *command.ParsedStatusResponse) *float64 { return s.HydraLF.ProbeThermo1 }},
	{"probe5", "Probe T5 (bottom)", "°C", "N2O tank", func(s *command.ParsedStatusResponse) *float64 { return s.HydraLF.ProbeThermo2 }},
	{"copv", "N2 tank (COPV)", "bar", "Pressurant", func(s *command.ParsedStatusResponse) *float64 { return s.HydraUF.COPVPressure }},
	{"regOut", "Regulator outlet (PI-UF)", "bar", "Pressurant", func(s *command.ParsedStatusResponse) *float64 { return s.HydraUF.RegOutPressure }},
	{"chamber", "Chamber (PI-CC)", "bar", "Engine", func(s *command.ParsedStatusResponse) *float64 { return s.HydraLF.ChamberPressure }},
	{"chamberTemp", "Chamber temperature", "°C", "Engine", func(s *command.ParsedStatusResponse) *float64 { return s.HydraLF.ChamberTemperature }},
	{"injectorTemp", "Injector temperature", "°C", "Engine", func(s *command.ParsedStatusResponse) *float64 { return s.HydraLF.InjectorTemperature }},
	{"mainPressure", "Pressure Main (main valve → injector)", "bar", "Engine", func(s *command.ParsedStatusResponse) *float64 { return s.HydraLF.MainPressure }},
	{"mainTemp", "T-Main (main valve → injector)", "°C", "Engine", func(s *command.ParsedStatusResponse) *float64 { return s.HydraLF.MainTemperature }},
	{"thrust1", "Thrust cell 1", "kgf", "Engine", func(s *command.ParsedStatusResponse) *float64 { return val(s.LiftR.Loadcell1) }},
	{"thrust2", "Thrust cell 2", "kgf", "Engine", func(s *command.ParsedStatusResponse) *float64 { return val(s.LiftR.Loadcell2) }},
	{"thrust3", "Thrust cell 3", "kgf", "Engine", func(s *command.ParsedStatusResponse) *float64 { return val(s.LiftR.Loadcell3) }},
	{"thrust", "Thrust (total)", "kgf", "Engine", func(s *command.ParsedStatusResponse) *float64 {
		return sum(s.LiftR.Loadcell1, s.LiftR.Loadcell2, s.LiftR.Loadcell3)
	}},
	{"n2Supply", "N2 supply (P1 N2)", "bar", "Filling station", func(s *command.ParsedStatusResponse) *float64 { return s.HydraFS.N2.Pressure }},
	{"n2oSupply", "N2O supply (P2 N2O)", "bar", "Filling station", func(s *command.ParsedStatusResponse) *float64 { return s.HydraFS.N2O.Pressure }},
	{"n2oSupplyTemp", "N2O supply temperature", "°C", "Filling station", func(s *command.ParsedStatusResponse) *float64 { return s.HydraFS.N2O.Temperature }},
	{"qd", "Quick disconnect (P2 N2)", "bar", "Filling station", func(s *command.ParsedStatusResponse) *float64 { return s.HydraFS.QuickDC.Pressure }},
	{"bottleWeight", "N2O bottle weight", "kg", "Filling station", func(s *command.ParsedStatusResponse) *float64 { return val(s.LiftFS.N2OLoadcell) }},
	{"altitude", "Altitude (filter)", "m", "Flight", func(s *command.ParsedStatusResponse) *float64 { return s.Navigator.Kalman.Altitude }},
	{"velocityZ", "Vertical velocity", "m/s", "Flight", func(s *command.ParsedStatusResponse) *float64 { return s.Navigator.Kalman.VelocityZ }},
	{"accelerationZ", "Vertical acceleration", "g", "Flight", func(s *command.ParsedStatusResponse) *float64 { return s.Navigator.Kalman.AccelerationZ }},
	{"gpsAltitude", "GPS altitude (MSL)", "m", "Flight", func(s *command.ParsedStatusResponse) *float64 { return s.Navigator.GPS.Altitude }},
	{"baroPressure", "Barometer (BMP388)", "hPa", "Flight", func(s *command.ParsedStatusResponse) *float64 { return s.Navigator.Baro2.Pressure }},
	{"rssi", "Cortex RSSI", "dBm", "Link", func(s *command.ParsedStatusResponse) *float64 { return s.Link.RSSIDbm }},
	{"snr", "Cortex SNR", "dB", "Link", func(s *command.ParsedStatusResponse) *float64 { return s.Link.SNRDb }},
}

// The valves in valve_id_t order, read off the status by board.
var valveDefs = []func(*command.ParsedStatusResponse) valvestate.ValveState{
	func(s *command.ParsedStatusResponse) valvestate.ValveState { return s.HydraUF.PressurizingValve },
	func(s *command.ParsedStatusResponse) valvestate.ValveState { return s.HydraUF.VentValve },
	func(s *command.ParsedStatusResponse) valvestate.ValveState { return s.HydraLF.AbortValve },
	func(s *command.ParsedStatusResponse) valvestate.ValveState { return s.HydraLF.MainValve },
	func(s *command.ParsedStatusResponse) valvestate.ValveState { return s.HydraFS.N2O.FillValve },
	func(s *command.ParsedStatusResponse) valvestate.ValveState { return s.HydraFS.N2O.PurgeValve },
	func(s *command.ParsedStatusResponse) valvestate.ValveState { return s.HydraFS.N2.FillValve },
	func(s *command.ParsedStatusResponse) valvestate.ValveState { return s.HydraFS.N2.PurgeValve },
	func(s *command.ParsedStatusResponse) valvestate.ValveState { return s.HydraFS.QuickDC.N2OValve },
	func(s *command.ParsedStatusResponse) valvestate.ValveState { return s.HydraFS.QuickDC.N2Valve },
}

// reading is a status field as a column value: nil, NaN and Inf are gaps.
func reading(v *float64) float32 {
	if v == nil || math.IsNaN(*v) || math.IsInf(*v, 0) {
		return gap
	}
	return float32(*v)
}

// Decode reads a recording whole.
func Decode(path, name string) (*Series, error) {
	recs, start, err := recording.ReadAll(path)
	if err != nil {
		return nil, err
	}

	s := &Series{File: name, StartUnixMs: start.UnixMilli()}
	if len(recs) > 0 {
		s.DurationMs = recs[len(recs)-1].Offset.Milliseconds()
	}
	for _, d := range channelDefs {
		s.Channels = append(s.Channels, &Channel{ID: d.id, Label: d.label, Unit: d.unit, Group: d.group})
	}
	for v := valve.Valve(0); v < valve.Count; v++ {
		s.Valves = append(s.Valves, ValveTrack{ID: int(v), Name: v.ToString()})
	}

	rx := parser.NewParser()
	rx.NoTimeout = true
	tx := parser.NewParser()
	tx.AnyTarget, tx.NoTimeout = true, true
	// The command each answer belongs to: FIRE is answered twice, Sparky first.
	var waiting []int

	for _, rec := range recs {
		ms := rec.Offset.Milliseconds()

		if rec.Direction == recording.DirTX {
			for _, b := range rec.Data {
				pkt, err := tx.ParseByte(b)
				if err != nil || pkt == nil {
					continue
				}
				if c, ok := describe(pkt); ok {
					c.T = ms
					s.Commands = append(s.Commands, c)
					waiting = append(waiting, len(s.Commands)-1)
				}
			}
			continue
		}

		for _, b := range rec.Data {
			pkt, err := rx.ParseByte(b)
			if err != nil || pkt == nil {
				continue
			}
			res, err := command.ResponseFromPacket(pkt, start.Add(rec.Offset))
			if err != nil {
				continue
			}

			switch d := res.Data.(type) {
			case command.ParsedStatusResponse:
				s.add(ms, &d)
			case command.ParsedAckResponse:
				waiting = s.answer(waiting, d.Cmd, "ack", d.Sender, ms)
			case command.ParsedNackResponse:
				waiting = s.answer(waiting, d.Cmd, "nack", d.Sender, ms)
			}
		}
	}
	withDerived(s)
	return s, nil
}

func (s *Series) add(ms int64, st *command.ParsedStatusResponse) {
	s.T = append(s.T, ms)
	for i, d := range channelDefs {
		s.Channels[i].Values = append(s.Channels[i].Values, reading(d.get(st)))
	}
	for i, get := range valveDefs {
		s.Valves[i].States = append(s.Valves[i].States, uint8(get(st)))
	}
	s.State = append(s.State, uint8(st.OBC.State))
	s.Substate = append(s.Substate, uint8(st.OBC.Substate))
}

// answer gives an ACK or NACK to the latest command it can belong to.
// Sparky's ACK of a FIRE is not its last answer: cortex's is.
func (s *Series) answer(waiting []int, cmd commandid.CommandID, how string, from communicatorid.CommunicatorID, ms int64) []int {
	for j := len(waiting) - 1; j >= 0; j-- {
		c := &s.Commands[waiting[j]]
		if commandOf(c.Kind) != cmd {
			continue
		}
		c.Answer, c.From, c.AnswerT = how, from.String(), ms
		if cmd == commandid.Fire && from == communicatorid.Ignition && how == "ack" {
			return waiting // still waiting for cortex
		}
		return append(waiting[:j], waiting[j+1:]...)
	}
	return waiting
}

func commandOf(kind string) commandid.CommandID {
	switch kind {
	case "fill":
		return commandid.FillExec
	case "valve", "tare":
		return commandid.ManualExec
	case "arm":
		return commandid.Arm
	case "fire":
		return commandid.Fire
	case "abort":
		return commandid.Abort
	case "stop":
		return commandid.Stop
	case "routing":
		return commandid.SetRouting
	}
	return commandid.None
}

// describe names a command ARX sent, or false for the STATUS poll and the
// rest of the link's housekeeping.
func describe(pkt *packet.Packet) (Command, bool) {
	raw := pkt.Raw
	switch pkt.Header.CommandID {
	case commandid.Arm:
		return Command{Kind: "arm", Text: "ARM"}, true
	case commandid.Fire:
		return Command{Kind: "fire", Text: "FIRE"}, true
	case commandid.Abort:
		return Command{Kind: "abort", Text: "ABORT"}, true
	case commandid.Stop:
		return Command{Kind: "stop", Text: "STOP"}, true
	case commandid.SetRouting:
		return Command{Kind: "routing", Text: "Set routing"}, true
	case commandid.FillExec:
		if len(raw) < 9 {
			return Command{}, false
		}
		prog := programid.ProgramID(raw[0])
		trigP := float64(binary.LittleEndian.Uint16(raw[1:])) / 100
		targP := float64(binary.LittleEndian.Uint16(raw[3:])) / 100
		trigT := float64(int16(binary.LittleEndian.Uint16(raw[5:]))) / 10
		targT := float64(int16(binary.LittleEndian.Uint16(raw[7:]))) / 10
		return Command{Kind: "fill", Text: fmt.Sprintf("%s · P %.1f→%.1f bar · T %.1f→%.1f °C", prog, trigP, targP, trigT, targT)}, true
	case commandid.ManualExec:
		if len(raw) >= 3 && raw[0] == byte(commandid.ManualSetValve) {
			v := int(raw[1])
			o := valveoverride.ValveOverride(raw[2])
			c := Command{Kind: "valve", Valve: &v, Text: fmt.Sprintf("%s → %s", valve.Valve(v).ToString(), o)}
			switch o {
			case valveoverride.Open:
				t := true
				c.Open = &t
			case valveoverride.Closed:
				f := false
				c.Open = &f
			}
			return c, true
		}
		if len(raw) >= 1 && raw[0] == byte(commandid.ManualNavTare) {
			return Command{Kind: "tare", Text: "Navigator tare"}, true
		}
	}
	return Command{}, false
}

// Elapsed is a convenience for tests: the time of frame i.
func (s *Series) Elapsed(i int) time.Duration { return time.Duration(s.T[i]) * time.Millisecond }
