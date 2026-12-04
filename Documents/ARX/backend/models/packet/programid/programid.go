package programid

// ProgramID mirrors programm_id_t in lib/comms/comms.h: the four fill programs
// CMD_FILL_EXEC can start.
//
// The id is not a state. Cortex turns it into an sm_event_t
// (EV_CMD_FILL_N2, EV_CMD_PRE_PRESSURIZE, ...) and the state machine decides
// whether that event is legal from where it already is, so sending a program
// is a request, never an assignment.
type ProgramID byte

const (
	None ProgramID = iota
	FillN2
	PrePressurize
	FillN2O
	PostPressurize
	Count
)

// IsValid mirrors cortex's valid_fill_program(): PROG_NONE is not a program to
// run, it is the absence of one. A packet carrying it reaches the dispatcher,
// which latches no parameters and raises no event.
func (p ProgramID) IsValid() bool { return p > None && p < Count }

func (p ProgramID) String() string {
	switch p {
	case None:
		return "None"
	case FillN2:
		return "Fill N2"
	case PrePressurize:
		return "Pre Pressurize"
	case FillN2O:
		return "Fill N2O"
	case PostPressurize:
		return "Post Pressurize"
	default:
		return "Unknown"
	}
}
