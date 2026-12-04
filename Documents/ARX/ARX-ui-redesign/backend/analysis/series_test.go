package analysis

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"missioncontrol/backend/models/command"
	"missioncontrol/backend/models/packet"
	"missioncontrol/backend/models/packet/commandid"
	"missioncontrol/backend/models/packet/communicatorid"
	"missioncontrol/backend/models/packet/payload"
	"missioncontrol/backend/models/packet/programid"
	"missioncontrol/backend/models/valve"
	"missioncontrol/backend/models/valve/valveoverride"
	"missioncontrol/backend/recording"
)

func answer(from communicatorid.CommunicatorID, how, cmd commandid.CommandID) []byte {
	p := packet.Packet{
		Header: packet.Header{Sync: packet.SyncByte, Version: packet.ProtocolVersion,
			SenderID: from, TargetID: communicatorid.MissionControl, CommandID: how, PayloadSize: 1},
		Raw: []byte{byte(cmd)},
	}
	return p.ToBytes()
}

func status(t *testing.T, tankTopCbar uint16, state uint8) []byte {
	t.Helper()
	b, err := packet.CortexStatusAck(payload.RocketData{State: state, RegOutPressure: tankTopCbar, ValvesKnown: 0xFFFF})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestARecordingDecodesToColumnsAndAnsweredCommands(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.arxlog")
	w, err := recording.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	ms := func(n int) time.Duration { return time.Duration(n) * time.Millisecond }
	tx := func(at int, c command.ICommand) { p := c.ToPacket(); w.WriteAt(ms(at), recording.DirTX, p.ToBytes()) }
	rx := func(at int, b []byte) { w.WriteAt(ms(at), recording.DirRX, b) }

	tx(0, &command.StatusCommand{})
	rx(30, status(t, 120, 0))
	tx(100, &command.FillExecCommand{Program: programid.FillN2, TargetP: 150})
	rx(130, answer(communicatorid.Cortex, commandid.Ack, commandid.FillExec))
	tx(200, &command.UpdateValveCommand{Valve: valve.Vent, Override: valveoverride.Open})
	rx(230, answer(communicatorid.Cortex, commandid.Ack, commandid.ManualExec))
	tx(300, &command.FireCommand{})
	rx(320, answer(communicatorid.Ignition, commandid.Ack, commandid.Fire))
	rx(350, answer(communicatorid.Cortex, commandid.Nack, commandid.Fire))
	rx(430, status(t, 4512, 2))
	w.Close()

	s, err := Decode(path, "x.arxlog")
	if err != nil {
		t.Fatal(err)
	}
	if len(s.T) != 2 || s.T[0] != 30 || s.T[1] != 430 {
		t.Fatalf("frames at %v", s.T)
	}
	var top *Channel
	for _, c := range s.Channels {
		if c.ID == "regOut" {
			top = c
		}
		if len(c.Values) != 2 {
			t.Fatalf("%s has %d values", c.ID, len(c.Values))
		}
	}
	if top.Values[0] != 1.2 || top.Values[1] != 45.12 {
		t.Fatalf("regulator outlet %v %v", top.Values[0], top.Values[1])
	}
	if s.State[1] != 2 {
		t.Fatalf("state %v", s.State)
	}
	// The page's JSON: three decimals from float32 columns, null for a gap,
	// and the phases as numbers.
	b, _ := json.Marshal(overview(s))
	if !strings.Contains(string(b), `"regOut":[1.2,45.12]`) || !strings.Contains(string(b), `"altitude":[null,null]`) {
		t.Fatalf("columns encoded as %s", b)
	}
	if !strings.Contains(string(b), `"phases":[{"state":0,"t0":30,"t1":30},{"state":2,"t0":430,"t1":430}]`) {
		t.Fatalf("phases encoded as %s", b)
	}

	if len(s.Commands) != 3 {
		t.Fatalf("commands %+v", s.Commands)
	}
	fill, vent, fire := s.Commands[0], s.Commands[1], s.Commands[2]
	if fill.Kind != "fill" || fill.Answer != "ack" || fill.AnswerT != 130 {
		t.Fatalf("fill %+v", fill)
	}
	if vent.Kind != "valve" || *vent.Valve != int(valve.Vent) || !*vent.Open || vent.Answer != "ack" {
		t.Fatalf("vent %+v", vent)
	}
	// Sparky ACKed, cortex NACKed: the NACK is the answer.
	if fire.Answer != "nack" || fire.From != communicatorid.Cortex.String() || fire.AnswerT != 350 {
		t.Fatalf("fire %+v", fire)
	}
}
