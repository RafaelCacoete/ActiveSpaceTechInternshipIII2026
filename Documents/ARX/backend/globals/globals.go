package globals

import (
	"missioncontrol/backend/models/command"
	"missioncontrol/backend/models/telemetry"
	"time"
)

const (
	RsByteTimeout time.Duration = 1000 * time.Millisecond
	// 20 Hz (2026-10-02, was 10). Heartbeat() skips a beat while a command is
	// outstanding, so this is a poll rate, not a queue depth. Bounded by the
	// air round trip (~30 ms with the 136-byte STATUS ACK: ~18 ms of it on the
	// air at SF7/1625 kHz) and by the sources (RS485 cycle ~40 Hz, navigator
	// ~44 Hz): 50 ms leaves ~40% of the air for ignition polls and the console.
	// It must stay well under the cortex's DOWNLINK_PERIOD_MS (1500 ms) so it
	// never transmits on its own clock -- see INV2_Firmware/CLAUDE.md.
	HeartbeatInterval time.Duration = 50 * time.Millisecond
	// A lost command must not stall the heartbeat for a second: ~8x the round trip.
	CommandTimeout   time.Duration = 300 * time.Millisecond
	DoubtInterval    time.Duration = 10 * time.Second // TODO: Doubt state
	PortScanInterval time.Duration = 5 * time.Second
)

// Link is the set of channels that joins one stream, one parser and one
// mission control. The process has one live link (Live), to the board on the
// USB port; a simulator session builds its own, so a simulated rocket runs
// through the same mission control, parser and recorder without ever touching
// the live one.
type Link struct {
	// Stream -> Parser
	Bytes chan []byte
	// Parser -> MissionControl
	Responses chan command.Response
	// Hub -> MissionControl
	Commands chan command.ICommand
	// MissionControl -> Hub
	Telemetry chan telemetry.Telemetry
	// MissionControl -> Stream
	Requests chan command.ICommand
}

func NewLink() *Link {
	return &Link{
		Bytes:     make(chan []byte, 100),
		Responses: make(chan command.Response, 100),
		Commands:  make(chan command.ICommand, 100),
		Telemetry: make(chan telemetry.Telemetry, 100),
		Requests:  make(chan command.ICommand, 100),
	}
}

// Live is the link to the real board.
var Live = NewLink()
