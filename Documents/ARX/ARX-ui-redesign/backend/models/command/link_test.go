package command

import (
	"encoding/json"
	"missioncontrol/backend/models/packet/payload"
	"testing"
)

// Cortex reports the ground link as it hears it (2026-10-02): status.link.
func TestCortexLinkQualityReachesItsJSONField(t *testing.T) {
	r := &payload.RocketData{GroundRSSIDbm: -91, GroundSNRQdB: 26}

	b, err := json.Marshal(statusFromRocketData(r))
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Link struct {
			RSSIDbm *float64 `json:"rssiDbm"`
			SNRDb   *float64 `json:"snrDb"`
		} `json:"link"`
	}
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	if got.Link.RSSIDbm == nil || *got.Link.RSSIDbm != -91 || got.Link.SNRDb == nil || *got.Link.SNRDb != 6.5 {
		t.Errorf("link = %s", b)
	}
}

// LINK_NO_READING (-128) until cortex has heard a frame: null, not -128 dBm.
func TestNoLinkReadingIsNull(t *testing.T) {
	r := &payload.RocketData{GroundRSSIDbm: -128, GroundSNRQdB: -128}
	l := statusFromRocketData(r).Link

	if l.RSSIDbm != nil || l.SNRDb != nil {
		t.Errorf("got %+v, want nulls", l)
	}
}
