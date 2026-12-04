package command

import (
	"encoding/hex"
	"testing"
)

// Golden frames: the firmware's encode_packet produces exactly these
// (INV2_Firmware test/shared/test_buzzer_wire, 2026-10-05).
func TestBuzzerGoldenFrames(t *testing.T) {
	cases := []struct {
		cmd  BuzzerCommand
		want string
	}{
		{BuzzerCommand{FreqHz: 1760, DurationMs: 250}, "550100000c04875ce006fa00fd66"},
		{BuzzerCommand{}, "550100000c04875c00000000f95c"},
	}
	for _, c := range cases {
		pkt := c.cmd.ToPacket()
		if got := hex.EncodeToString(pkt.ToBytes()); got != c.want {
			t.Errorf("%s: got %s, want %s", c.cmd.ToString(), got, c.want)
		}
	}
}
