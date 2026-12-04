package valveoverride

// ValveOverride mirrors valve_override_t in lib/comms/comms.h: who is driving a
// valve, the fill program or mission control.
//
// It is what MAN_CMD_SET_VALVE carries (changed firmware-side 2026-09-14). The
// payload used to be a plain open/closed state, which meant ARX could seize a
// valve and had no way to hand it back -- Auto below is the value that did not
// exist. Auto is 0 so a zeroed override table means nothing is seized.
type ValveOverride byte

const (
	Auto ValveOverride = iota
	Open
	Closed
	Count
)

func (o ValveOverride) IsValid() bool { return o < Count }

func (o ValveOverride) String() string {
	switch o {
	case Auto:
		return "Auto"
	case Open:
		return "Open"
	case Closed:
		return "Closed"
	default:
		return "Unknown"
	}
}
