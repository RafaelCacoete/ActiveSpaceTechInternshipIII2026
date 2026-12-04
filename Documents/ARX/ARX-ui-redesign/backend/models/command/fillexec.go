package command

import (
	"fmt"
	"math"
	"missioncontrol/backend/models/packet"
	"missioncontrol/backend/models/packet/commandid"
	"missioncontrol/backend/models/packet/communicatorid"
	"missioncontrol/backend/models/packet/payload"
	"missioncontrol/backend/models/packet/programid"
)

// FillExecCommand starts one of the four fill programs, with the band it runs
// against.
//
// The band is in HUMAN units here -- bar and degrees C -- and goes on the wire
// as centi-bar and deci-degC. That is the same split as telemetry, where
// bar() and degC() in status.go are the only place the wire's integers are
// understood; this is their inverse and the only place going the other way.
// The frontend never sees a centi-bar.
//
// What the band means is cortex's business: the dispatcher latches these four
// numbers into sm_context_t before event_from_packet turns the program id into
// an event, so the parameters are always in place before the state that reads
// them is entered. Sending a program cortex will not accept from its current
// state is not an error here -- it NACKs, or ignores the event.
type FillExecCommand struct {
	RemoteCommand
	Program  programid.ProgramID `json:"program"`
	TriggerP float64             `json:"triggerP"` // bar
	TargetP  float64             `json:"targetP"`  // bar
	TriggerT float64             `json:"triggerT"` // degC
	TargetT  float64             `json:"targetT"`  // degC
}

// The ranges the wire can carry at all: uint16 centi-bar tops out at 655.35 bar
// and int16 deci-degC spans -3276.8 to 3276.7 C. A value outside these does not
// clamp -- it wraps into a different, plausible number, which is exactly the
// kind of silent wrong the sentinels elsewhere exist to avoid.
const (
	maxBar  = 655.34 // 655.35 is PRESSURE_NO_READING
	minDegC = -3276.7
	maxDegC = 3276.7
)

// The most a program that works on the N2O tank may ask for (Alex, 2026-11-24):
// cortex's ox safety (OX_SAFETY_TRIGGER_P) vents the tank at this pressure
// whatever the program wants. Fill N2 works on the N2 tank and is not held to it.
const maxTankBar = 52.0

// Validate is called at the websocket boundary, before the command is queued.
// A fill band is four numbers an operator typed; none of them should reach the
// encoder unchecked.
func (c *FillExecCommand) Validate() error {
	if !c.Program.IsValid() {
		return fmt.Errorf("fill_exec: %d is not a program", c.Program)
	}

	limit := maxBar
	if c.Program != programid.FillN2 {
		limit = maxTankBar
	}

	for _, p := range []struct {
		name string
		v    float64
	}{{"triggerP", c.TriggerP}, {"targetP", c.TargetP}} {
		if math.IsNaN(p.v) || p.v < 0 || p.v > limit {
			return fmt.Errorf("fill_exec: %s %.2f bar out of range [0, %.2f]", p.name, p.v, limit)
		}
	}

	for _, t := range []struct {
		name string
		v    float64
	}{{"triggerT", c.TriggerT}, {"targetT", c.TargetT}} {
		if math.IsNaN(t.v) || t.v < minDegC || t.v > maxDegC {
			return fmt.Errorf("fill_exec: %s %.1f C out of range [%.1f, %.1f]", t.name, t.v, minDegC, maxDegC)
		}
	}

	return nil
}

func (c *FillExecCommand) ToString() string {
	return fmt.Sprintf("%s [P %.2f->%.2f bar, T %.1f->%.1f C]",
		c.Program, c.TriggerP, c.TargetP, c.TriggerT, c.TargetT)
}

func (c *FillExecCommand) ToPacket() packet.Packet {
	return packet.New(communicatorid.MissionControl, communicatorid.Cortex, commandid.FillExec,
		&payload.FillExec{
			Program:  c.Program,
			TriggerP: centibar(c.TriggerP),
			TargetP:  centibar(c.TargetP),
			TriggerT: decidegC(c.TriggerT),
			TargetT:  decidegC(c.TargetT),
		})
}

// The inverses of bar() and degC() in status.go. Rounded, not truncated: 4.999
// bar typed as 5 must not go out as 4.99. Validate has already bounded the
// input, so neither can overflow here.
func centibar(bar float64) uint16 { return uint16(math.Round(bar * 100.0)) }
func decidegC(degC float64) int16 { return int16(math.Round(degC * 10.0)) }
