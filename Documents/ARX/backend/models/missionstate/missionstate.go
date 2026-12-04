package missionstate

// MissionState mirrors rocket_state_t in lib/comms/comms.h.
//
// Rewritten 2026-09-14: the previous list (Filling, SafeIdle, Ready, Flight...)
// was the old firmware's and agreed with the current one on nothing but Idle.
// The flight states are contiguous and must stay last -- the firmware leans on
// that to assert no byte off the wire can raise a flight event.
type MissionState byte

const (
	Idle MissionState = iota
	Abort
	FillN2
	PrePressurize
	FillN2O
	PostPressurize
	Armed
	Ignition
	Launch
	// flight states start
	Boost
	Coast
	DrogueDescent
	MainDescent
	// flight states end
	Recovery
	Count
)

func (ms MissionState) IsAMissionState() bool { return ms < Count }

func (ms MissionState) String() string {
	switch ms {
	case Idle:
		return "Idle"
	case Abort:
		return "Abort"
	case FillN2:
		return "Fill N2"
	case PrePressurize:
		return "Pre Pressurize"
	case FillN2O:
		return "Fill N2O"
	case PostPressurize:
		return "Post Pressurize"
	case Armed:
		return "Armed"
	case Ignition:
		return "Ignition"
	case Launch:
		return "Launch"
	case Boost:
		return "Boost"
	case Coast:
		return "Coast"
	case DrogueDescent:
		return "Drogue Descent"
	case MainDescent:
		return "Main Descent"
	case Recovery:
		return "Recovery"
	default:
		return "Unknown"
	}
}

// Substate mirrors rocket_substate_t.
type Substate byte

const (
	SubNone Substate = iota
	SubIdle
	SubVent
	SubFillCOPV
	SubPressurize
	SubFillOx
	SubVentFillOx
	SubCount
)

func (s Substate) String() string {
	switch s {
	case SubNone:
		return "None"
	case SubIdle:
		return "Idle"
	case SubVent:
		return "Vent"
	case SubFillCOPV:
		return "Fill COPV"
	case SubPressurize:
		return "Pressurize"
	case SubFillOx:
		return "Fill Ox"
	case SubVentFillOx:
		return "Vent + Fill Ox"
	default:
		return "Unknown"
	}
}
