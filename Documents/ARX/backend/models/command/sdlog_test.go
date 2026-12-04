package command

import (
	"encoding/json"
	"missioncontrol/backend/models/packet/payload"
	"testing"
)

// Cortex reports its SD log in rocket_data_t.cortex_flags (2026-10-21):
// status.obc.sdLogging is "the ground started it", sdWriting "a file is open".
func TestCortexSdLogFlagsReachTheirJSONFields(t *testing.T) {
	cases := []struct {
		flags            uint8
		logging, writing bool
	}{
		{0, false, false},
		{payload.CortexFlagLogOn, true, false}, // asked for, no card
		{payload.CortexFlagLogOn | payload.CortexFlagLogWriting, true, true},
	}
	for _, c := range cases {
		b, err := json.Marshal(statusFromRocketData(&payload.RocketData{CortexFlags: c.flags}))
		if err != nil {
			t.Fatal(err)
		}
		var got struct {
			OBC struct {
				SdLogging bool `json:"sdLogging"`
				SdWriting bool `json:"sdWriting"`
			} `json:"obc"`
		}
		if err := json.Unmarshal(b, &got); err != nil {
			t.Fatal(err)
		}
		if got.OBC.SdLogging != c.logging || got.OBC.SdWriting != c.writing {
			t.Errorf("flags %#x: obc = %+v, want logging %v writing %v", c.flags, got.OBC, c.logging, c.writing)
		}
	}
}
