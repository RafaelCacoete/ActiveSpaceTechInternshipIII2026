package command

import (
	"missioncontrol/backend/models/packet"
	"missioncontrol/backend/models/packet/commandid"
	"missioncontrol/backend/models/packet/communicatorid"
	"missioncontrol/backend/models/packet/payload"
	"time"
)

// IgnitionTimeout is how long an ignition poll waits. The reply is 21 bytes,
// a few ms on the air; a poll that misses must give the link back to cortex
// well before a cortex poll would have timed out.
const IgnitionTimeout = 150 * time.Millisecond

// IgnitionStatusCommand asks the ignition board for its report (firmware
// 2026-10-02). Never re-sent: the next poll is a few hundred ms away anyway.
type IgnitionStatusCommand struct{ RemoteCommand }

func (c *IgnitionStatusCommand) MaxRetries() int        { return 0 }
func (c *IgnitionStatusCommand) Timeout() time.Duration { return IgnitionTimeout }
func (c *IgnitionStatusCommand) ToString() string       { return "Ignition Status" }
func (c *IgnitionStatusCommand) ToPacket() packet.Packet {
	return packet.NewEmpty(communicatorid.MissionControl, communicatorid.Ignition, commandid.Status)
}

// ParsedIgnitionResponse is ignition_data_t in display units: the telemetry
// JSON's "ignition". Live and AgeS are mission control's, filled in when the
// telemetry is sent.
type ParsedIgnitionResponse struct {
	Key      bool     `json:"key"`    // arm key on
	Primed   bool     `json:"primed"` // waiting on cortex's answer to a FIRE
	Fired    bool     `json:"fired"`  // e-match output driven (latched)
	Output   bool     `json:"output"` // GP11 high right now: the burn itself
	RSSIDbm  *float64 `json:"rssiDbm"`
	SNRDb    *float64 `json:"snrDb"`
	UptimeS  uint32   `json:"uptimeS"`
	VsysV    float64  `json:"vsysV"`
	MCUTempC float64  `json:"mcuTempC"`

	Live bool     `json:"live"`
	AgeS *float64 `json:"ageS"`
}

func (ParsedIgnitionResponse) IsResponse() {}

func ignitionFromData(d *payload.IgnitionData) ParsedIgnitionResponse {
	r := ParsedIgnitionResponse{
		Key:      d.Flags&payload.IgnitionFlagKey != 0,
		Primed:   d.Flags&payload.IgnitionFlagPrimed != 0,
		Fired:    d.Flags&payload.IgnitionFlagFired != 0,
		Output:   d.Flags&payload.IgnitionFlagOutput != 0,
		UptimeS:  d.UptimeS,
		VsysV:    float64(d.VsysMV) / 1000,
		MCUTempC: float64(d.MCUTemp) / 10,
	}
	if d.Flags&payload.IgnitionFlagHeard != 0 {
		rssi := float64(d.RSSIDbm)
		snr := float64(d.SNRQdB) / 4
		r.RSSIDbm, r.SNRDb = &rssi, &snr
	}
	return r
}
