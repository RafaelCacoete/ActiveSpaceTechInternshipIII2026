package commandid

// CommandID mirrors command_id_t in lib/comms/comms.h. These values already
// agreed with the firmware before the 2026-09-14 rewrite and are unchanged.
type CommandID byte

const (
	None CommandID = iota
	Status
	Abort
	Stop
	Arm
	Fire
	FillExec
	ManualExec
	Ack
	Nack
	// The routing tables (2026-09-22, PROPOSED -- the firmware does not have
	// these yet; see docs/routing-config.md). Appended, so every id above keeps
	// its value.
	GetRouting
	SetRouting
	// Buzzer plays one tone on mission control's own buzzer (2026-10-05,
	// PROPOSED -- the firmware does not have it yet; see docs/buzzer-music.md).
	// Addressed to mission control, which acts on it and forwards nothing.
	Buzzer
	Count
)

func (c CommandID) IsValid() bool { return c < Count }

func (c CommandID) String() string {
	switch c {
	case None:
		return "None"
	case Status:
		return "Status"
	case Abort:
		return "Abort"
	case Stop:
		return "Stop"
	case Arm:
		return "Arm"
	case Fire:
		return "Fire"
	case FillExec:
		return "FillExec"
	case ManualExec:
		return "ManualExec"
	case Ack:
		return "Ack"
	case Nack:
		return "Nack"
	case GetRouting:
		return "GetRouting"
	case SetRouting:
		return "SetRouting"
	case Buzzer:
		return "Buzzer"
	default:
		return "Unknown"
	}
}

// ManualCommandID mirrors manual_command_id_t. The old set (SDStatus, ValveMs,
// ManualAck) is gone: the firmware defines exactly these five, and SET_OUTPUTS
// -- cortex addressing one hydra's five raw channels -- has no old equivalent.
type ManualCommandID byte

const (
	ManualStartLog ManualCommandID = iota
	ManualStopLog
	ManualSetValve
	ManualSetOutputs
	// ManualNavTare tells cortex to have the navigator take "up", "1 g" and
	// the pad from the next second of stillness. Cortex refuses it once armed.
	ManualNavTare
	ManualCount
)

func (m ManualCommandID) IsValid() bool { return m < ManualCount }

func (m ManualCommandID) String() string {
	switch m {
	case ManualStartLog:
		return "StartLog"
	case ManualStopLog:
		return "StopLog"
	case ManualSetValve:
		return "SetValve"
	case ManualSetOutputs:
		return "SetOutputs"
	case ManualNavTare:
		return "NavTare"
	default:
		return "Unknown"
	}
}
