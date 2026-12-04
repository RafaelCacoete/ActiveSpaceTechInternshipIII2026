package recording

import (
	"encoding/binary"
	"fmt"
	"time"

	"missioncontrol/backend/models/packet"
	"missioncontrol/backend/models/packet/communicatorid"
)

// Cortex's SD log (firmware src/cortex/include/log_record.h): "INV2CTX1",
// then records back to back, each cortex's millis() as a uint32 LE and then
// one whole frame exactly as encode_packet writes it. There is no length
// field: the frame's own header says how long it is.
//
// Converting it to an .arxlog is what lets the card go through replay,
// analysis and CSV unchanged -- they all read the wire's frames, and the card
// holds the wire's frames.

// CortexMagic is the first 8 bytes of a cortex SD log.
const CortexMagic = "INV2CTX1"

// Every tick cortex logged is kept: the card is 100 Hz, five times what the
// live link brings, and that is what it is for. It used to be thinned to
// 20 Hz here because the analysis page loaded a whole file at once; the
// backend now thins only what it sends to a plot (package analysis), and the
// replay session sends the live UI no more than the link would (hub).

// CortexStats says what a conversion kept and why the rest is not there.
type CortexStats struct {
	Records  int           `json:"records"`  // frames in the card file
	Kept     int           `json:"kept"`     // written to the .arxlog
	Bus      int           `json:"bus"`      // bus traffic: never on the ground link
	BadBytes int           `json:"badBytes"` // skipped to find the next good record
	Span     time.Duration `json:"-"`        // first record to last
	SpanS    float64       `json:"spanS"`    //
}

// ConvertCortex writes the cortex log in src as an .arxlog at dst.
//
// start is the wall time of the first record: the card has only cortex's
// millis(), which starts at boot.
//
// The ground's commands as cortex received them become TX, frames cortex
// addressed to the ground become RX, the same directions as a recording made
// at the ground station. Bus replies (hydras and lifts answering cortex) are
// left out: ARX never sees them live, and its parser drops any frame not
// addressed to it -- a drop that can lose sync on the frame after.
func ConvertCortex(src []byte, start time.Time, dst string) (CortexStats, error) {
	var st CortexStats
	if len(src) < len(CortexMagic) || string(src[:len(CortexMagic)]) != CortexMagic {
		return st, fmt.Errorf("not a cortex SD log (no %s header)", CortexMagic)
	}

	w, err := CreateAt(dst, start)
	if err != nil {
		return st, err
	}

	var (
		prev   uint32
		begun  bool
		offset time.Duration
	)

	for p := len(CortexMagic); p < len(src); {
		n, ok := cortexRecordAt(src, p)
		if !ok {
			// A torn write or a card error. Look for the next record that
			// checks out rather than lose the rest of the file; a short tail
			// is the file ending mid-record, which is just the end.
			if len(src)-p < 4+packet.HeaderSize {
				st.BadBytes += len(src) - p
				break
			}
			st.BadBytes++
			p++
			continue
		}

		t := binary.LittleEndian.Uint32(src[p:])
		frame := src[p+4 : p+n]
		p += n
		st.Records++

		if !begun {
			prev, begun = t, true
		}
		// Unsigned, so millis() wrapping (49 days) still counts forward. The
		// tick and the ground are separate tasks queueing to the card, so a
		// record can be a millisecond behind the one before it; the player
		// walks the file in order, so the offset only ever moves forward.
		if d := t - prev; d < 1<<31 {
			offset += time.Duration(d) * time.Millisecond
			prev = t
		}

		sender := communicatorid.CommunicatorID(frame[2])
		target := communicatorid.CommunicatorID(frame[3])

		var dir Direction
		switch {
		case sender == communicatorid.MissionControl:
			dir = DirTX
		case target == communicatorid.MissionControl || target == communicatorid.Broadcast:
			dir = DirRX
		default:
			st.Bus++
			continue
		}

		if err := w.WriteAt(offset, dir, frame); err != nil {
			w.Close()
			return st, err
		}
		st.Kept++
	}

	st.Span = offset
	st.SpanS = offset.Seconds()
	if st.Kept == 0 {
		w.Close()
		return st, fmt.Errorf("the cortex log has no frames for the ground link")
	}
	return st, w.Close()
}

// cortexRecordAt returns the length of the record at p (time and frame) if a
// whole one with good CRCs starts there.
func cortexRecordAt(src []byte, p int) (int, bool) {
	f := p + 4
	if f+packet.HeaderSize > len(src) {
		return 0, false
	}
	h := src[f:]
	if h[0] != packet.SyncByte || h[1] != packet.ProtocolVersion {
		return 0, false
	}
	if binary.LittleEndian.Uint16(h[packet.HeaderFieldsSize:]) != packet.CRC(h[:packet.HeaderFieldsSize]) {
		return 0, false
	}

	size := int(h[5])
	if size == 0 {
		return 4 + packet.HeaderSize, true
	}
	end := packet.HeaderSize + size
	if size > packet.MaxPayloadSize || f+end+packet.CRCSize > len(src) {
		return 0, false
	}
	if binary.LittleEndian.Uint16(h[end:]) != packet.CRC(h[:end]) {
		return 0, false
	}
	return 4 + end + packet.CRCSize, true
}
