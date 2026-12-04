package sim

import (
	"testing"

	"missioncontrol/backend/models/command"
	"missioncontrol/backend/models/packet/communicatorid"
	"missioncontrol/backend/parser"
)

func decodeOne(t *testing.T, frame []byte) command.Response {
	t.Helper()
	p := parser.NewParser()
	p.AnyTarget = true
	for _, b := range frame {
		pkt, err := p.ParseByte(b)
		if err != nil {
			t.Fatalf("parse: %v", err)
		}
		if pkt != nil {
			res, err := command.ResponseFromPacket(pkt, timeZero)
			if err != nil {
				t.Fatalf("response: %v", err)
			}
			return res
		}
	}
	t.Fatalf("no frame in % x", frame)
	return command.Response{}
}

// The module boots, matches ARX's wire, and answers a STATUS from mission
// control with rocket_data_t, idle.
func TestTheFirmwareCortexAnswersAStatus(t *testing.T) {
	c, err := NewCortex(0)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()

	st := (&command.StatusCommand{}).ToPacket()
	reply := c.Ground(st.ToBytes(), 100, -60, 40)
	res := decodeOne(t, reply)
	status, ok := res.Data.(command.ParsedStatusResponse)
	if !ok {
		t.Fatalf("want a status, got %T", res.Data)
	}
	if status.OBC.State != 0 {
		t.Fatalf("state %d, want idle", status.OBC.State)
	}
	if s, _, _ := c.State(); s != 0 {
		t.Fatalf("cortex state %d", s)
	}

	// And it polls its bus: the first frame is a STATUS to HYDRA_UF.
	bus := c.BusNext(110)
	if len(bus) < 8 || communicatorid.CommunicatorID(bus[3]) != communicatorid.HydraUF {
		t.Fatalf("first bus frame % x", bus)
	}
	if fs, lz := c.PressureSpec(4); fs != 100 || lz {
		t.Fatalf("QD spec %d %v, want 100 bar 0-5 V", fs, lz)
	}
}
