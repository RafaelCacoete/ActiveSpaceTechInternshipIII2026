package parser

import (
	"encoding/hex"
	"missioncontrol/backend/models/command"
	"missioncontrol/backend/models/packet"
	"missioncontrol/backend/models/packet/commandid"
	"missioncontrol/backend/models/packet/communicatorid"
	"missioncontrol/backend/models/packet/payload"
	"missioncontrol/backend/models/packet/programid"
	"missioncontrol/backend/models/valve"
	"missioncontrol/backend/models/valve/valveoverride"
	"missioncontrol/backend/models/valve/valvestate"
	"reflect"
	"testing"
	"time"
)

// Reference frames produced by the FIRMWARE's own encode_packet(), not by this
// package. That is the whole point of them: they catch a disagreement between
// the two implementations, which is exactly the class of bug that left the old
// ARX unable to talk to any board while every one of its own tests passed.
//
// Regenerate by compiling a program against lib/comms + lib/CRC that calls
// packet_init/encode_packet and hexdumps the result.
var golden = map[string]string{
	"status_mc_to_cortex":   "55010001010043db",
	"abort_mc_to_cortex":    "5501000102001d1f",
	"setvalve_n2ofill_open": "550100010703602002040199e6",
	"setvalve_main_auto":    "5501000107036020020300ef2d",
	"setoutputs_1and3":      "5501000107062b16030100010000066c",
	"ack_hydra_status":      "55010500080ef8d701d2042909800d9cfffa00f40115c189",
	"ack_cortex_rocket":     "550101000885bdcf010405681004100a00606d2c013601141ee1106affcd00d200d700dc00b80bb40006ff8a0cc9ffc200edffdc05c409a086010030f8ffff030000000005feff03ff33ff0c000108a400dfff0700068d010087001f8801001801e1ef8618770fdefa34980100e2040000570009801bb96a40e20100ebfcffffe110825a2efb004000c0a51a033f44",
	"ack_cortex_manualexec": "5501010008016609073e41",
	"stop_mc_to_cortex":     "550100010300d75c",
	// Navigator tare (2026-09-27): MAN_CMD_NAV_TARE, and cortex refusing one
	// once armed.
	"navtare_mc_to_cortex":   "550100010701ff530401c6",
	"nack_cortex_manualexec": "550101000901ac4a07a763",
	"arm_mc_to_cortex":       "550100010400d446",
	"fire_mc_to_cortex":      "5501000105001e05",
	// One per fill program, each with a band that is asymmetric in every field
	// so a swapped or mis-endianed argument cannot pass.
	"fillexec_n2":        "5501000106093c0f01e80394119cfffa0096f6",
	"fillexec_prepress":  "5501000106093c0f02d007501438ff2c013db6",
	"fillexec_n2o":       "5501000106093c0f03dc05a00fd4fe960029a4",
	"fillexec_postpress": "5501000106093c0f04c4097c1570fe5e01e531",
	// Routing config (2026-09-22): cortex's DEFAULT_* tables through
	// routing_to_wire, then packet_init / encode_packet. Regenerated 2026-10-01
	// for PRESSURE_COPV, and ack_cortex_rocket for copv_pressure (77.00 bar),
	// everything else in it unchanged. Regenerated 2026-10-02 for TEMP_INJECTOR
	// (unrouted, 0c00) and injector_temp (321.0 C), the rest unchanged; and
	// ack_cortex_rocket once more for the link quality (-91 dBm, 6.5 dB).
	// 2026-11-05: the two routing frames for hydra_roles (02030405 at the end).
	// 2026-10-21: ack_cortex_rocket with cortex_flags = 0x03 (log on and
	// writing) appended, the rest byte for byte the same.
	// 2026-12-01: PRESSURE_MAIN (HYDRA_LF input 2, 0301) and TEMP_MAIN
	// (unrouted, 0c00) in both routing frames; ack_cortex_rocket with
	// main_pressure 43.21 bar and main_temp -5.5 C, every other field moved
	// over from the previous frame unchanged.
	"setrouting_defaults":     "550100010b46f15d020302000301030005030501040004010502040202000201020204000500050103000301020002010202030003010302040005000c000c00080007000600060106020203040569dd",
	"getrouting_mc_to_cortex": "550100010a00d272",
	"ack_cortex_getrouting":   "5501010008478f650a020302000301030005030501040004010502040202000201020204000500050103000301020002010202030003010302040005000c000c0008000700060006010602020304055f99",
	"nack_cortex_setrouting":  "550101000901ac4a0b909b",
	// The fire handshake (2026-10-02): ignition's answer to mission control's
	// FIRE, and cortex's, both addressed to mission control.
	"ack_ignition_fire":  "55010900080195d0056175",
	"nack_ignition_fire": "5501090009015f9305f857",
	"ack_cortex_fire":    "550101000801660905a132",
	"nack_cortex_fire":   "550101000901ac4a053810",
	// Ignition's STATUS report (2026-10-02): key on, fired, heard, not primed;
	// -87 dBm, 6.25 dB, 70000 s up, 4.987 V, -12.5 C.
	"status_mc_to_ignition": "5501000901006db9",
	"ack_ignition_status":   "55010900080cd7f9010da919701101007b1383ffd328",
}

// defaultRouting is cortex's DEFAULT_* tables in the page's shape, decoded
// from the firmware's own bytes rather than written out again here.
func defaultRouting(t *testing.T) command.RoutingConfig {
	t.Helper()
	b, _ := hex.DecodeString(golden["setrouting_defaults"])
	w, err := payload.DecodeRouting(b[packet.HeaderSize:])
	if err != nil {
		t.Fatal(err)
	}
	return command.RoutingFromWire(w)
}

func mustHex(t *testing.T, name string) []byte {
	t.Helper()
	b, err := hex.DecodeString(golden[name])
	if err != nil || len(b) == 0 {
		t.Fatalf("bad golden vector %q", name)
	}
	return b
}

// feed returns the first packet the parser completes, and the last error.
func feed(t *testing.T, p *Parser, data []byte) (*packet.Packet, error) {
	t.Helper()
	var lastErr error
	for _, b := range data {
		pkt, err := p.ParseByte(b)
		if err != nil {
			lastErr = err
		}
		if pkt != nil {
			return pkt, lastErr
		}
	}
	return nil, lastErr
}

// -- encoding: what ARX puts on the wire must be byte-identical to the firmware

func TestEncodeMatchesFirmware(t *testing.T) {
	cases := []struct {
		name string
		cmd  command.ICommand
	}{
		{"status_mc_to_cortex", &command.StatusCommand{}},
		{"abort_mc_to_cortex", &command.AbortCommand{}},
		{"setvalve_n2ofill_open", &command.UpdateValveCommand{
			Valve: valve.N2OFill, Override: valveoverride.Open}},
		{"setvalve_main_auto", &command.UpdateValveCommand{
			Valve: valve.Main, Override: valveoverride.Auto}},
		{"setoutputs_1and3", &command.SetOutputsCommand{
			Channels: [5]valvestate.ValveState{valvestate.Opened, valvestate.Closed,
				valvestate.Opened, valvestate.Closed, valvestate.Closed}}},
		{"stop_mc_to_cortex", &command.StopCommand{}},
		{"arm_mc_to_cortex", &command.ArmCommand{}},
		{"fire_mc_to_cortex", &command.FireCommand{}},
		{"navtare_mc_to_cortex", &command.NavTareCommand{}},
		{"status_mc_to_ignition", &command.IgnitionStatusCommand{}},
		// The bands are in bar and degC here and centi-bar / deci-degC on the
		// wire, so these also pin the conversion: 10.00 bar -> 1000,
		// -10.0 C -> -100.
		{"fillexec_n2", &command.FillExecCommand{
			Program: programid.FillN2, TriggerP: 10, TargetP: 45, TriggerT: -10, TargetT: 25}},
		{"fillexec_prepress", &command.FillExecCommand{
			Program: programid.PrePressurize, TriggerP: 20, TargetP: 52, TriggerT: -20, TargetT: 30}},
		{"fillexec_n2o", &command.FillExecCommand{
			Program: programid.FillN2O, TriggerP: 15, TargetP: 40, TriggerT: -30, TargetT: 15}},
		{"fillexec_postpress", &command.FillExecCommand{
			Program: programid.PostPressurize, TriggerP: 25, TargetP: 55, TriggerT: -40, TargetT: 35}},
	}

	cases = append(cases,
		struct {
			name string
			cmd  command.ICommand
		}{"getrouting_mc_to_cortex", &command.GetRoutingCommand{}},
		struct {
			name string
			cmd  command.ICommand
		}{"setrouting_defaults", &command.SetRoutingCommand{Routing: defaultRouting(t)}},
	)

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			pkt := c.cmd.ToPacket()
			got := pkt.ToBytes()
			want := mustHex(t, c.name)

			if string(got) != string(want) {
				t.Errorf("frame mismatch\n got %x\nwant %x", got, want)
			}
		})
	}
}

// -- decoding

func TestParseHydraStatusAck(t *testing.T) {
	p := NewParser()
	pkt, err := feed(t, p, mustHex(t, "ack_hydra_status"))
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}
	if pkt == nil {
		t.Fatal("no packet")
	}

	if pkt.Header.SenderID != communicatorid.HydraN2O {
		t.Errorf("sender = %s, want HydraN2O", pkt.Header.SenderID)
	}
	if pkt.Header.CommandID != commandid.Ack {
		t.Errorf("command = %s, want Ack", pkt.Header.CommandID)
	}

	ack, ok := pkt.Payload.(*payload.Ack)
	if !ok {
		t.Fatalf("payload is %T, want *payload.Ack", pkt.Payload)
	}
	if ack.Hydra == nil {
		t.Fatal("hydra data not decoded")
	}

	h := ack.Hydra
	if h.Pressure1 != 1234 || h.Pressure2 != 2345 || h.Pressure3 != 3456 {
		t.Errorf("pressures = %d,%d,%d want 1234,2345,3456", h.Pressure1, h.Pressure2, h.Pressure3)
	}
	if h.Temperature1 != -100 || h.Temperature2 != 250 || h.Temperature3 != 500 {
		t.Errorf("temps = %d,%d,%d want -100,250,500", h.Temperature1, h.Temperature2, h.Temperature3)
	}

	// valve_1 and valve_3 and servo_2 were set; walked one at a time because a
	// transposed bit order survives any symmetric pattern.
	want := []bool{true, false, true, false, true}
	for i, w := range want {
		if h.Channel(i) != w {
			t.Errorf("channel %d = %v, want %v", i, h.Channel(i), w)
		}
	}
}

func TestParseCortexRocketAck(t *testing.T) {
	p := NewParser()
	pkt, err := feed(t, p, mustHex(t, "ack_cortex_rocket"))
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}

	ack := pkt.Payload.(*payload.Ack)
	if ack.Rocket == nil {
		t.Fatal("rocket data not decoded")
	}
	r := ack.Rocket

	if r.State != 4 || r.Substate != 5 { // STATE_FILL_N2O, SUB_FILL_OX
		t.Errorf("state/substate = %d/%d, want 4/5", r.State, r.Substate)
	}
	if r.RegOutPressure != 4200 || r.N2Pressure != 28000 || r.N2OPressure != 310 {
		t.Errorf("pressures wrong: %+v", r)
	}
	// Appended to pressures_t on 2026-10-01. Everything after it moved two
	// bytes, so the temperatures and thrusts below are what pin the shift.
	if r.COPVPressure != 7700 {
		t.Errorf("copv = %d, want 7700", r.COPVPressure)
	}
	if r.ProbeTemp1 != -150 || r.ChamberTemp != 3000 || r.N2OTemp != -250 {
		t.Errorf("temperatures wrong: %+v", r)
	}
	// Appended to temperatures_t on 2026-10-02; the thrusts below pin the shift.
	if r.InjectorTemp != 3210 {
		t.Errorf("injector = %d, want 3210", r.InjectorTemp)
	}
	// The main valve -> injector cross (2026-12-01), appended to each struct:
	// main_pressure after copv_pressure and main_temp after injector_temp.
	if r.MainPressure != 4321 || r.MainTemp != -55 {
		t.Errorf("main line = %d cbar / %d ddegC, want 4321 / -55", r.MainPressure, r.MainTemp)
	}
	// Cortex's link quality, appended after the navigator (2026-10-02).
	if r.GroundRSSIDbm != -91 || r.GroundSNRQdB != 26 {
		t.Errorf("link = %d dBm / %d qdB, want -91 / 26", r.GroundRSSIDbm, r.GroundSNRQdB)
	}
	// cortex_flags, appended after the link quality (2026-10-21).
	if r.CortexFlags != payload.CortexFlagLogOn|payload.CortexFlagLogWriting {
		t.Errorf("cortex flags = %#x, want 0x03", r.CortexFlags)
	}
	if r.Thrust1 != 100000 || r.Thrust2 != -2000 || r.Thrust3 != 3 {
		t.Errorf("thrust = %d,%d,%d want 100000,-2000,3", r.Thrust1, r.Thrust2, r.Thrust3)
	}
	if r.TankWeight != 1500 || r.BottleWeight != 2500 {
		t.Errorf("weights = %d,%d want 1500,2500", r.TankWeight, r.BottleWeight)
	}

	// Vent, N2O fill and N2 quick-disconnect were set and nothing else. This is
	// the case that catches indexing valves_t by valve_id_t: the two orders
	// disagree on the first four valves.
	set := map[uint16]bool{
		payload.ValveVent: true, payload.ValveN2OFill: true, payload.ValveN2QuickDC: true,
	}
	for _, b := range []struct {
		name string
		bit  uint16
	}{
		{"abort", payload.ValveAbort}, {"vent", payload.ValveVent},
		{"main", payload.ValveMain}, {"pressurizing", payload.ValvePressurizing},
		{"n2Fill", payload.ValveN2Fill}, {"n2Purge", payload.ValveN2Purge},
		{"n2QuickDC", payload.ValveN2QuickDC}, {"n2oFill", payload.ValveN2OFill},
		{"n2oPurge", payload.ValveN2OPurge}, {"n2oQuickDC", payload.ValveN2OQuickDC},
	} {
		if r.IsOpen(b.bit) != set[b.bit] {
			t.Errorf("valve %s open = %v, want %v", b.name, r.IsOpen(b.bit), set[b.bit])
		}
	}

	// board_health_t, the four bytes rocket_data_t grew on 2026-09-22. One age
	// per board and all four different, spanning the whole vocabulary: an array
	// read at the wrong offset, or a frame truncated to the old 48-byte struct,
	// cannot reproduce this.
	for _, b := range []struct {
		id   communicatorid.CommunicatorID
		age  uint8
		live bool
	}{
		{communicatorid.HydraUF, 0, true},                       // answered this poll
		{communicatorid.HydraLF, payload.BoardStaleDS, false},   // exactly at the threshold
		{communicatorid.HydraN2, payload.BoardAgeMax, false},    // saturated
		{communicatorid.HydraN2O, payload.BoardAgeNever, false}, // never answered
	} {
		got, ok := r.HydraAge(b.id)
		if !ok {
			t.Fatalf("%s is not a hydra", b.id)
		}
		if got != b.age {
			t.Errorf("%s age = %d ds, want %d", b.id, got, b.age)
		}
		if payload.BoardIsLive(got) != b.live {
			t.Errorf("%s live = %v, want %v", b.id, payload.BoardIsLive(got), b.live)
		}
	}

	// A lift board is polled too, but carries no age on the wire: asking for
	// one has to fail rather than index HydraAgeDS past its end.
	if _, ok := r.HydraAge(communicatorid.LiftTank); ok {
		t.Error("LiftTank reported a hydra age")
	}

	// valves_known, the second valves_t. Vent and N2 fill are cleared in this
	// frame and everything else is set, so the mask cannot pass as all-ones or
	// all-zeroes and its bit order is checked against the states beside it.
	notClaimed := map[uint16]bool{
		payload.ValveVent: true, payload.ValveN2Fill: true,
	}
	for _, b := range []struct {
		name string
		bit  uint16
	}{
		{"abort", payload.ValveAbort}, {"vent", payload.ValveVent},
		{"main", payload.ValveMain}, {"pressurizing", payload.ValvePressurizing},
		{"n2Fill", payload.ValveN2Fill}, {"n2Purge", payload.ValveN2Purge},
		{"n2QuickDC", payload.ValveN2QuickDC}, {"n2oFill", payload.ValveN2OFill},
		{"n2oPurge", payload.ValveN2OPurge}, {"n2oQuickDC", payload.ValveN2OQuickDC},
	} {
		if want := !notClaimed[b.bit]; r.IsKnown(b.bit) != want {
			t.Errorf("valve %s known = %v, want %v", b.name, r.IsKnown(b.bit), want)
		}
	}

	// The navigator's report, appended on 2026-09-27. Every field distinct and
	// signed ones negative where they can be, so an offset or a sign error
	// cannot pass.
	if r.NavigatorAgeDS != 3 {
		t.Errorf("navigator age = %d ds, want 3", r.NavigatorAgeDS)
	}
	n := r.Navigator
	if n.Flags != 0xFF {
		t.Errorf("navigator flags = %#x, want 0xff", n.Flags)
	}
	if n.AccX != -205 || n.AccY != 12 || n.AccZ != 2049 {
		t.Errorf("acc = %d,%d,%d want -205,12,2049", n.AccX, n.AccY, n.AccZ)
	}
	if n.GyrX != 164 || n.GyrY != -33 || n.GyrZ != 7 {
		t.Errorf("gyr = %d,%d,%d want 164,-33,7", n.GyrX, n.GyrY, n.GyrZ)
	}
	if n.Baro1Pressure != 101638 || n.Baro1Temp != 135 || n.Baro2Pressure != 100383 || n.Baro2Temp != 280 {
		t.Errorf("baros wrong: %+v", n)
	}
	if n.GPSLat != 411496417 || n.GPSLon != -86110345 || n.GPSAlt != 104500 || n.GPSSpeed != 1250 {
		t.Errorf("gps position wrong: %+v", n)
	}
	if n.GPSHdop != 87 || n.GPSSats != 9 || n.GPSTime != 1790516096 {
		t.Errorf("gps quality wrong: %+v", n)
	}
	if n.Altitude != 123456 || n.VelocityZ != -789 || n.AccelerationZ != 4321 {
		t.Errorf("filtered = %d,%d,%d want 123456,-789,4321", n.Altitude, n.VelocityZ, n.AccelerationZ)
	}
	if n.QuatW != 23170 || n.QuatX != -1234 || n.QuatY != 16384 || n.QuatZ != -16384 {
		t.Errorf("quat = %d,%d,%d,%d want 23170,-1234,16384,-16384", n.QuatW, n.QuatX, n.QuatY, n.QuatZ)
	}

	// Vent's state bit says open and its known bit says do not believe it.
	// That pairing is the whole point: the mask never edits the states, so a
	// consumer that ignores it sees exactly what it used to see.
	if !r.IsOpen(payload.ValveVent) {
		t.Error("the vent state bit should be untouched by the mask")
	}
}

// An ACK of anything but CMD_STATUS carries only the acknowledged command id.
func TestParseBareAck(t *testing.T) {
	p := NewParser()
	pkt, err := feed(t, p, mustHex(t, "ack_cortex_manualexec"))
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}

	ack := pkt.Payload.(*payload.Ack)
	if ack.Cmd != commandid.ManualExec {
		t.Errorf("acked command = %s, want ManualExec", ack.Cmd)
	}
	if ack.Rocket != nil || ack.Hydra != nil {
		t.Error("a non-status ack must carry no status data")
	}
}

// The largest frame in the protocol: a whole routing table behind the ACK.
func TestParseRoutingAck(t *testing.T) {
	p := NewParser()
	pkt, err := feed(t, p, mustHex(t, "ack_cortex_getrouting"))
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}

	res, err := command.ResponseFromPacket(pkt, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	r, ok := res.Data.(command.ParsedRoutingResponse)
	if !ok {
		t.Fatalf("got %T, want ParsedRoutingResponse", res.Data)
	}
	if r.Cmd != commandid.GetRouting {
		t.Errorf("cmd = %s", r.Cmd)
	}
	if !reflect.DeepEqual(r.Routing, defaultRouting(t)) {
		t.Errorf("routing does not match the defaults:\n%+v", r.Routing)
	}

	// Spot-check the positions, since both sides of the comparison above come
	// from the same bytes: Vent on UF valve 1, the third thrust on LiftThrust 3.
	vent := r.Routing.Valves[1]
	if vent.Board == nil || *vent.Board != communicatorid.HydraUF || vent.Channel != 0 {
		t.Errorf("vent = %+v", vent)
	}
	thrust3 := r.Routing.Weights[4]
	if thrust3.Board == nil || *thrust3.Board != communicatorid.LiftThrust || thrust3.Channel != 2 {
		t.Errorf("thrust 3 = %+v", thrust3)
	}
}

func TestParseRoutingNack(t *testing.T) {
	p := NewParser()
	pkt, err := feed(t, p, mustHex(t, "nack_cortex_setrouting"))
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}
	if n, ok := pkt.Payload.(*payload.Nack); !ok || n.Cmd != commandid.SetRouting {
		t.Errorf("got %+v", pkt.Payload)
	}
}

// Both boards answer a FIRE, and which one did is the whole point: ignition's
// ACK keeps the FIRE outstanding, cortex's ends it.
func TestParseFireAnswersKeepTheirSender(t *testing.T) {
	for _, c := range []struct {
		name   string
		sender communicatorid.CommunicatorID
		isAck  bool
	}{
		{"ack_ignition_fire", communicatorid.Ignition, true},
		{"nack_ignition_fire", communicatorid.Ignition, false},
		{"ack_cortex_fire", communicatorid.Cortex, true},
		{"nack_cortex_fire", communicatorid.Cortex, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			pkt, err := feed(t, NewParser(), mustHex(t, c.name))
			if err != nil {
				t.Fatalf("parse error: %v", err)
			}
			res, err := command.ResponseFromPacket(pkt, time.Time{})
			if err != nil {
				t.Fatal(err)
			}

			switch r := res.Data.(type) {
			case command.ParsedAckResponse:
				if !c.isAck || r.Sender != c.sender || r.Cmd != commandid.Fire {
					t.Errorf("got ACK %+v", r)
				}
			case command.ParsedNackResponse:
				if c.isAck || r.Sender != c.sender || r.Cmd != commandid.Fire {
					t.Errorf("got NACK %+v", r)
				}
			default:
				t.Errorf("got %T", res.Data)
			}
		})
	}
}

func TestParseIgnitionStatus(t *testing.T) {
	pkt, err := feed(t, NewParser(), mustHex(t, "ack_ignition_status"))
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}
	res, err := command.ResponseFromPacket(pkt, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	r, ok := res.Data.(command.ParsedIgnitionResponse)
	if !ok {
		t.Fatalf("got %T, want ParsedIgnitionResponse", res.Data)
	}
	if !r.Key || r.Primed || !r.Fired {
		t.Errorf("flags: %+v", r)
	}
	if r.RSSIDbm == nil || *r.RSSIDbm != -87 || r.SNRDb == nil || *r.SNRDb != 6.25 {
		t.Errorf("link: %+v", r)
	}
	if r.UptimeS != 70000 || r.VsysV != 4.987 || r.MCUTempC != -12.5 {
		t.Errorf("board: %+v", r)
	}
}

// -- rejection: each of these used to be accepted by the old parser

func TestParserRejects(t *testing.T) {
	good := golden["ack_hydra_status"]

	corrupt := func(index int, value byte) []byte {
		b, _ := hex.DecodeString(good)
		b[index] = value
		return b
	}

	cases := []struct {
		name  string
		frame []byte
	}{
		{"wrong protocol version", corrupt(1, 0x02)},
		{"invalid sender id", corrupt(2, 0x7E)},
		{"target is not us", corrupt(3, byte(communicatorid.Cortex))},
		{"invalid command id", corrupt(4, 0x7E)},
		{"payload size above sizeof(payload_t)", corrupt(5, 0xFE)},
		{"header CRC", corrupt(6, 0x00)},
		{"packet CRC", corrupt(len(good)/2-1, 0x00)},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := NewParser()
			pkt, err := feed(t, p, c.frame)
			if pkt != nil {
				t.Errorf("accepted a frame with a bad %s", c.name)
			}
			if err == nil {
				t.Errorf("no error reported for bad %s", c.name)
			}
		})
	}
}

// The line is noisy and frames arrive mid-stream. Leading rubbish must not cost
// the frame that follows it.
func TestParserResynchronises(t *testing.T) {
	p := NewParser()
	frame := mustHex(t, "ack_hydra_status")

	noisy := append([]byte{0x00, 0xFF, 0x55, 0x12, 0xAB}, frame...)

	pkt, _ := feed(t, p, noisy)
	if pkt == nil {
		t.Fatal("did not recover the frame after leading noise")
	}
	if pkt.Header.SenderID != communicatorid.HydraN2O {
		t.Errorf("sender = %s, want HydraN2O", pkt.Header.SenderID)
	}
}

// Two frames back to back: the second must not inherit anything from the first.
func TestParserBackToBackFrames(t *testing.T) {
	p := NewParser()
	first := mustHex(t, "ack_hydra_status")
	second := mustHex(t, "ack_cortex_manualexec")

	pkt, err := feed(t, p, first)
	if pkt == nil || err != nil {
		t.Fatalf("first frame: %v", err)
	}

	pkt, err = feed(t, p, second)
	if pkt == nil || err != nil {
		t.Fatalf("second frame: %v", err)
	}
	if pkt.Header.SenderID != communicatorid.Cortex {
		t.Errorf("second frame sender = %s, want Cortex", pkt.Header.SenderID)
	}
}
