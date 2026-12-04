package command

import (
	"fmt"
	"missioncontrol/backend/models/packet"
	"missioncontrol/backend/models/packet/commandid"
	"missioncontrol/backend/models/packet/communicatorid"
	"missioncontrol/backend/models/packet/payload"
	"missioncontrol/backend/models/valve"
	"missioncontrol/backend/models/valve/valveoverride"
	"missioncontrol/backend/models/valve/valvestate"
)

// UpdateValveCommand drives one logical valve.
//
// It carries a valve_override_t, not an open/closed state: Auto hands the valve
// back to the fill program. Before the firmware change of 2026-09-14 there was
// no way to express that, so seizing a valve was one-way until a state change
// released every valve at once.
type UpdateValveCommand struct {
	RemoteCommand
	Valve    valve.Valve                 `json:"valve"`
	Override valveoverride.ValveOverride `json:"override"`
}

func (c *UpdateValveCommand) ToString() string {
	return fmt.Sprintf("%s valve -> %s", c.Valve.ToString(), c.Override)
}

func (c *UpdateValveCommand) ToPacket() packet.Packet {
	return packet.New(communicatorid.MissionControl, communicatorid.Cortex, commandid.ManualExec,
		&payload.SetValve{Valve: c.Valve, Override: c.Override})
}

// SetOutputsCommand addresses one hydra's five raw channels.
//
// Bring-up only. In flight cortex builds these itself from the reconciler, and
// ARX has no business knowing which channel drives which valve -- DEFAULT_ROUTES
// owns that. It exists so the bench can be driven before cortex's tick is
// wired up.
type SetOutputsCommand struct {
	RemoteCommand
	Channels [5]valvestate.ValveState `json:"channels"`
}

func (c *SetOutputsCommand) ToString() string {
	return fmt.Sprintf("Set hydra outputs %v", c.Channels)
}

func (c *SetOutputsCommand) ToPacket() packet.Packet {
	return packet.New(communicatorid.MissionControl, communicatorid.Cortex, commandid.ManualExec,
		&payload.SetOutputs{Channels: c.Channels})
}

// SdLogCommand starts or stops cortex's own SD logging (firmware 2026-10-21):
// a new file per start, closed on stop, off at boot. Cortex takes both in
// every state, and reports the result in rocket_data_t.cortex_flags, which is
// OBC.SdLogging / SdWriting.
type SdLogCommand struct {
	RemoteCommand
	Start bool `json:"start"`
}

func (c *SdLogCommand) ToString() string {
	if c.Start {
		return "Start cortex SD log"
	}
	return "Stop cortex SD log"
}

func (c *SdLogCommand) ToPacket() packet.Packet {
	return packet.New(communicatorid.MissionControl, communicatorid.Cortex, commandid.ManualExec,
		&payload.LogControl{Start: c.Start})
}

// NavTareCommand has cortex tell the navigator to take "up", "1 g" and the pad
// from the next second of stillness: the board's mounting, the
// accelerometer's bias along that axis and the altitude zero, all at once.
//
// Cortex takes it only before arming and NACKs it after; the navigator
// refuses a window in which the board moved or read far from 1 g, and says
// so by leaving its tared flag clear.
type NavTareCommand struct {
	RemoteCommand
}

func (c *NavTareCommand) ToString() string { return "Tare navigator" }

func (c *NavTareCommand) ToPacket() packet.Packet {
	return packet.New(communicatorid.MissionControl, communicatorid.Cortex, commandid.ManualExec,
		&payload.NavTare{})
}
