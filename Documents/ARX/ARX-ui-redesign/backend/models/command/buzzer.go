package command

import (
	"fmt"
	"missioncontrol/backend/models/packet"
	"missioncontrol/backend/models/packet/commandid"
	"missioncontrol/backend/models/packet/communicatorid"
	"missioncontrol/backend/models/packet/payload"
)

// BuzzerCommand sounds one tone on mission control's buzzer. It goes on the
// serial line but never on the air: mission control plays it and answers
// nothing, so it is never the outstanding command and never waits behind one.
// See FireAndForget.
type BuzzerCommand struct {
	RemoteCommand
	FreqHz     uint16
	DurationMs uint16
}

func (c *BuzzerCommand) FireAndForget() {}

func (c *BuzzerCommand) ToString() string {
	if c.FreqHz == 0 {
		return "Buzzer off"
	}
	return fmt.Sprintf("Buzzer %d Hz for %d ms", c.FreqHz, c.DurationMs)
}

func (c *BuzzerCommand) ToPacket() packet.Packet {
	return packet.New(communicatorid.MissionControl, communicatorid.MissionControl, commandid.Buzzer,
		&payload.Tone{FreqHz: c.FreqHz, DurationMs: c.DurationMs})
}

// FireAndForgetter marks a command that is written to the serial line at once
// and expects no answer: it skips the queue and never becomes CurrentCommand,
// so the STATUS polls carry on around it.
type FireAndForgetter interface {
	FireAndForget()
}
