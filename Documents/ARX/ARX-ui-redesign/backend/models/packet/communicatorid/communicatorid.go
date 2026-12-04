package communicatorid

// CommunicatorID mirrors board_id_t in lib/comms/comms.h.
//
// The values travel on the wire as single bytes, so the order is load-bearing
// and must not be rearranged for tidiness. HYDRA_* and LIFT_* are each
// contiguous on purpose -- the firmware indexes arrays by (id - first).
type CommunicatorID byte

const (
	MissionControl CommunicatorID = iota
	Cortex
	HydraUF
	HydraLF
	HydraN2
	HydraN2O
	LiftThrust
	LiftBottle
	LiftTank
	Ignition
	Navigator
	Gspot
	Count
)

// Broadcast is accepted by every board's parser as a target, alongside its own
// id. It is 0xFF and deliberately outside the contiguous range above.
const Broadcast CommunicatorID = 0xFF

const (
	FirstHydra = HydraUF
	HydraCount = 4
	FirstLift  = LiftThrust
	LiftCount  = 3
)

func (id CommunicatorID) IsValid() bool { return id < Count }

func (id CommunicatorID) IsHydra() bool {
	return id >= FirstHydra && id < FirstHydra+HydraCount
}

func (id CommunicatorID) IsLift() bool {
	return id >= FirstLift && id < FirstLift+LiftCount
}

func (id CommunicatorID) String() string {
	switch id {
	case MissionControl:
		return "MissionControl"
	case Cortex:
		return "Cortex"
	case HydraUF:
		return "HydraUF"
	case HydraLF:
		return "HydraLF"
	case HydraN2:
		return "HydraN2"
	case HydraN2O:
		return "HydraN2O"
	case LiftThrust:
		return "LiftThrust"
	case LiftBottle:
		return "LiftBottle"
	case LiftTank:
		return "LiftTank"
	case Ignition:
		return "Ignition"
	case Navigator:
		return "Navigator"
	case Gspot:
		return "Gspot"
	case Broadcast:
		return "Broadcast"
	default:
		return "Unknown"
	}
}
