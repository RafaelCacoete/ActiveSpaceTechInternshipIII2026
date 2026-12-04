package payload

import (
	"encoding/binary"
	"missioncontrol/backend/models/packet/commandid"
	"missioncontrol/backend/models/packet/programid"
	"missioncontrol/backend/models/valve"
	"missioncontrol/backend/models/valve/valveoverride"
	"missioncontrol/backend/models/valve/valvestate"
)

// SetValve is manual_exec_payload_t with MAN_CMD_SET_VALVE: 3 bytes.
//
// Addresses a *logical* valve (valve_id_t), not a hydra channel. Cortex's
// reconciler owns the logical-to-hydra mapping, so ARX never needs to know
// which board drives which valve -- that table lives in DEFAULT_ROUTES and
// must not be duplicated here.
type SetValve struct {
	Valve    valve.Valve
	Override valveoverride.ValveOverride
}

func (p *SetValve) ToBytes() []byte {
	return []byte{byte(commandid.ManualSetValve), byte(p.Valve), byte(p.Override)}
}

// SetOutputs is manual_exec_payload_t with MAN_CMD_SET_OUTPUTS: 6 bytes.
//
// Cortex normally builds these itself from the reconciler; ARX sends one only
// when driving a hydra's five raw channels directly, which is a bench and
// bring-up path rather than a flight one.
type SetOutputs struct {
	Channels [5]valvestate.ValveState
}

func (p *SetOutputs) ToBytes() []byte {
	out := make([]byte, 0, 6)
	out = append(out, byte(commandid.ManualSetOutputs))
	for _, c := range p.Channels {
		out = append(out, byte(c))
	}
	return out
}

// LogControl is MAN_CMD_START_LOG / MAN_CMD_STOP_LOG: 1 byte, no arguments.
type LogControl struct {
	Start bool
}

func (p *LogControl) ToBytes() []byte {
	if p.Start {
		return []byte{byte(commandid.ManualStartLog)}
	}
	return []byte{byte(commandid.ManualStopLog)}
}

// NavTare is MAN_CMD_NAV_TARE: 1 byte, no arguments.
type NavTare struct{}

func (p *NavTare) ToBytes() []byte { return []byte{byte(commandid.ManualNavTare)} }

// FillExec is fill_exec_payload_t: program id plus the band it runs against.
// Units match the telemetry they are compared to -- centi-bar and deci-degC.
type FillExec struct {
	Program  programid.ProgramID
	TriggerP uint16
	TargetP  uint16
	TriggerT int16
	TargetT  int16
}

func (p *FillExec) ToBytes() []byte {
	out := make([]byte, 9)
	out[0] = byte(p.Program)
	binary.LittleEndian.PutUint16(out[1:], p.TriggerP)
	binary.LittleEndian.PutUint16(out[3:], p.TargetP)
	binary.LittleEndian.PutUint16(out[5:], uint16(p.TriggerT))
	binary.LittleEndian.PutUint16(out[7:], uint16(p.TargetT))
	return out
}

// Tone is buzzer_payload_t (PROPOSED, docs/buzzer-music.md): 4 bytes. A
// frequency of 0 silences the buzzer; otherwise it sounds for DurationMs and
// stops on its own, so a lost "stop" cannot leave it screaming.
type Tone struct {
	FreqHz     uint16
	DurationMs uint16
}

func (p *Tone) ToBytes() []byte {
	out := make([]byte, 4)
	binary.LittleEndian.PutUint16(out[0:], p.FreqHz)
	binary.LittleEndian.PutUint16(out[2:], p.DurationMs)
	return out
}
