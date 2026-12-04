package recording

import (
	"encoding/binary"
	"path/filepath"
	"testing"
	"time"

	"missioncontrol/backend/models/packet"
	"missioncontrol/backend/models/packet/commandid"
	"missioncontrol/backend/models/packet/communicatorid"
	"missioncontrol/backend/models/packet/payload"
)

// cortexFile builds a card file the way log_record_encode writes one.
type cortexFile []byte

func newCortexFile() cortexFile { return cortexFile(CortexMagic) }

func (c *cortexFile) add(tMs uint32, sender, target communicatorid.CommunicatorID, cmd commandid.CommandID, body []byte) {
	p := packet.Packet{Header: packet.Header{SenderID: sender, TargetID: target, CommandID: cmd}, Raw: body}
	*c = binary.LittleEndian.AppendUint32(*c, tMs)
	*c = append(*c, p.ToBytes()...)
}

// status is a STATUS ACK: what a tick logs, and what answers a STATUS command.
func (c *cortexFile) status(tMs uint32) {
	body := make([]byte, payload.AckCmdSize+8)
	body[0] = byte(commandid.Status)
	c.add(tMs, communicatorid.Cortex, communicatorid.MissionControl, commandid.Ack, body)
}

func convert(t *testing.T, c cortexFile) ([]Record, CortexStats) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "c.arxlog")
	st, err := ConvertCortex(c, time.UnixMilli(1_700_000_000_000), path)
	if err != nil {
		t.Fatalf("convert: %v", err)
	}
	recs, start, err := ReadAll(path)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if !start.Equal(time.UnixMilli(1_700_000_000_000)) {
		t.Errorf("start %v", start)
	}
	return recs, st
}

func TestCortexDirectionsAndBusTraffic(t *testing.T) {
	c := newCortexFile()
	c.status(1000)
	c.add(1010, communicatorid.MissionControl, communicatorid.Cortex, commandid.Arm, nil)
	c.add(1010, communicatorid.Cortex, communicatorid.MissionControl, commandid.Ack, []byte{byte(commandid.Arm)})
	c.add(1012, communicatorid.HydraUF, communicatorid.Cortex, commandid.Ack, []byte{byte(commandid.Status), 1, 2})

	recs, st := convert(t, c)
	if st.Records != 4 || st.Kept != 3 || st.Bus != 1 {
		t.Fatalf("stats %+v", st)
	}
	want := []Direction{DirRX, DirTX, DirRX}
	for i, r := range recs {
		if r.Direction != want[i] {
			t.Errorf("record %d is %s, want %s", i, r.Direction, want[i])
		}
	}
	if recs[0].Offset != 0 || recs[1].Offset != 10*time.Millisecond {
		t.Errorf("offsets %v %v", recs[0].Offset, recs[1].Offset)
	}
}

// Every tick is kept: the card's 100 Hz is the point of reading it.
func TestCortexKeepsEveryTick(t *testing.T) {
	c := newCortexFile()
	for ms := uint32(0); ms < 1000; ms += 10 {
		c.status(ms)
	}
	c.add(505, communicatorid.MissionControl, communicatorid.Cortex, commandid.Status, nil)
	c.status(505)

	_, st := convert(t, c)
	// 100 ticks in a second, the command and its answer.
	if st.Kept != 102 {
		t.Errorf("kept %d, want 102 (%+v)", st.Kept, st)
	}
}

// A torn record costs itself, not the rest of the card.
func TestCortexSkipsGarbage(t *testing.T) {
	c := newCortexFile()
	c.status(0)
	c = append(c, 0x01, 0x02, 0x55, 0x01, 0x07)
	c.status(100)
	c = append(c, 0x09, 0x00) // the file ends mid-record

	recs, st := convert(t, c)
	if len(recs) != 2 || st.BadBytes != 7 {
		t.Errorf("%d records, %d bad bytes", len(recs), st.BadBytes)
	}
	if recs[1].Offset != 100*time.Millisecond {
		t.Errorf("second record at %v", recs[1].Offset)
	}
}

// millis() can be a millisecond behind the record before it (two tasks share
// the queue); the offsets must still not go back.
func TestCortexOffsetsNeverGoBack(t *testing.T) {
	c := newCortexFile()
	c.status(2000)
	c.add(1999, communicatorid.MissionControl, communicatorid.Cortex, commandid.Abort, nil)
	c.status(2100)

	recs, _ := convert(t, c)
	if recs[1].Offset != 0 || recs[2].Offset != 100*time.Millisecond {
		t.Errorf("offsets %v %v %v", recs[0].Offset, recs[1].Offset, recs[2].Offset)
	}
}

func TestCortexRefusesOtherFiles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "x.arxlog")
	if _, err := ConvertCortex([]byte("ARXLOG\x00\x00 not a card"), time.Now(), path); err == nil {
		t.Error("converted a file that is not a cortex log")
	}
}
