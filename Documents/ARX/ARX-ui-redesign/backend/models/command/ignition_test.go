package command

import (
	"missioncontrol/backend/models/packet/payload"
	"testing"
)

// Link quality is only a number when ignition has heard a frame to measure.
func TestAnUnheardIgnitionHasNoLinkQuality(t *testing.T) {
	r := ignitionFromData(&payload.IgnitionData{Flags: payload.IgnitionFlagKey, RSSIDbm: -50, SNRQdB: 8})

	if r.RSSIDbm != nil || r.SNRDb != nil {
		t.Errorf("got rssi %v snr %v, want null", r.RSSIDbm, r.SNRDb)
	}
	if !r.Key || r.Primed || r.Fired {
		t.Errorf("flags: %+v", r)
	}
}

// Output is GP11 now; Fired is latched. After the 5 s burn only Fired is set.
func TestIgnitionOutputIsItsOwnFlag(t *testing.T) {
	r := ignitionFromData(&payload.IgnitionData{Flags: payload.IgnitionFlagFired | payload.IgnitionFlagOutput})
	if !r.Fired || !r.Output {
		t.Errorf("burning: %+v", r)
	}

	r = ignitionFromData(&payload.IgnitionData{Flags: payload.IgnitionFlagFired})
	if !r.Fired || r.Output {
		t.Errorf("after the burn: %+v", r)
	}
}
