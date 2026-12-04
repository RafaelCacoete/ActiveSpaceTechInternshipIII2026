package command

import (
	"time"

	"missioncontrol/backend/models/packet"
	"missioncontrol/backend/models/packet/commandid"
	"missioncontrol/backend/models/packet/communicatorid"
)

// The commands that carry no payload. Each is one byte of command id and an
// eight-byte frame -- no trailing packet CRC, because there is no payload.
//
// ARM, FIRE and ABORT also originate from the physical console on the mission
// control board itself, in parallel with these. Both paths build the same
// packet; the board does not treat its own buttons specially.

type AbortCommand struct{ RemoteCommand }

func (c *AbortCommand) ToString() string { return "Abort" }
func (c *AbortCommand) ToPacket() packet.Packet {
	return packet.NewEmpty(communicatorid.MissionControl, communicatorid.Cortex, commandid.Abort)
}

type StopCommand struct{ RemoteCommand }

func (c *StopCommand) ToString() string { return "Stop" }
func (c *StopCommand) ToPacket() packet.Packet {
	return packet.NewEmpty(communicatorid.MissionControl, communicatorid.Cortex, commandid.Stop)
}

// ArmRetryWindow is how long an unanswered Arm keeps being re-sent (Alex,
// 2026-10-02). An Arm that lands long after the click is not one the operator
// is still asking for.
const ArmRetryWindow = 5 * time.Second

type ArmCommand struct{ RemoteCommand }

func (c *ArmCommand) RetryWindow() time.Duration { return ArmRetryWindow }
func (c *ArmCommand) ToString() string           { return "Arm" }
func (c *ArmCommand) ToPacket() packet.Packet {
	return packet.NewEmpty(communicatorid.MissionControl, communicatorid.Cortex, commandid.Arm)
}

// FireTimeout is how long a FIRE waits for the whole handshake: mission
// control asks ignition, then cortex, each step allowed FIRE_SEQ_REPLY_TIMEOUT_MS
// (300 ms) on the board. Two steps and the gate fit inside a second.
const FireTimeout = time.Second

// FireCommand is answered twice (firmware 2026-10-02). Mission control turns
// it into FIRE to ignition and, on ignition's ACK, FIRE to cortex; ARX hears
// both answers and the FIRE stays outstanding until cortex's, so nothing else
// goes on the air in between. It is never re-sent on its own: a second FIRE is
// the operator's call.
type FireCommand struct{ RemoteCommand }

func (c *FireCommand) MaxRetries() int        { return 0 }
func (c *FireCommand) Timeout() time.Duration { return FireTimeout }
func (c *FireCommand) ToString() string       { return "Fire" }
func (c *FireCommand) ToPacket() packet.Packet {
	return packet.NewEmpty(communicatorid.MissionControl, communicatorid.Cortex, commandid.Fire)
}
