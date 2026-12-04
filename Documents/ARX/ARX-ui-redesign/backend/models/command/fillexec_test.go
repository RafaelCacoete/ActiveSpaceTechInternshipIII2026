package command

import (
	"missioncontrol/backend/models/packet/programid"
	"testing"
)

func valid() FillExecCommand {
	return FillExecCommand{Program: programid.FillN2, TriggerP: 10, TargetP: 45, TriggerT: -10, TargetT: 25}
}

func TestFillExecRounds(t *testing.T) {
	// The reason these round rather than truncate: 4.999 typed as 5 bar must
	// not reach cortex as 4.99, which is a different trigger.
	if got := centibar(4.999); got != 500 {
		t.Errorf("centibar(4.999) = %d, want 500", got)
	}
	if got := decidegC(-19.99); got != -200 {
		t.Errorf("decidegC(-19.99) = %d, want -200", got)
	}
}

func TestFillExecRejects(t *testing.T) {
	cases := map[string]func(*FillExecCommand){
		"program none":     func(c *FillExecCommand) { c.Program = programid.None },
		"program past end": func(c *FillExecCommand) { c.Program = programid.Count },
		"negative bar":     func(c *FillExecCommand) { c.TriggerP = -1 },
		// 655.35 bar is PRESSURE_NO_READING; a band may not reach the sentinel.
		"pressure at the sentinel": func(c *FillExecCommand) { c.TargetP = 655.35 },
		"temperature past int16":   func(c *FillExecCommand) { c.TargetT = 4000 },
	}

	for name, break_ := range cases {
		t.Run(name, func(t *testing.T) {
			c := valid()
			break_(&c)
			if err := c.Validate(); err == nil {
				t.Errorf("%s was accepted", name)
			}
		})
	}
}

// Ox safety vents the N2O tank at 52 bar, so no program on it may ask for more.
// Fill N2 is the N2 tank's, and goes to 200.
func TestFillExecHoldsTheTankProgramsTo52(t *testing.T) {
	for _, p := range []programid.ProgramID{programid.PrePressurize, programid.FillN2O, programid.PostPressurize} {
		at := FillExecCommand{Program: p, TriggerP: 52, TargetP: 52}
		if err := at.Validate(); err != nil {
			t.Errorf("%s at 52 bar was rejected: %v", p, err)
		}
		trigger := FillExecCommand{Program: p, TriggerP: 52.01, TargetP: 50}
		if trigger.Validate() == nil {
			t.Errorf("%s accepted a trigger of 52.01 bar", p)
		}
		target := FillExecCommand{Program: p, TriggerP: 50, TargetP: 52.01}
		if target.Validate() == nil {
			t.Errorf("%s accepted a target of 52.01 bar", p)
		}
	}
	n2 := FillExecCommand{Program: programid.FillN2, TargetP: 200}
	if err := n2.Validate(); err != nil {
		t.Errorf("Fill N2 to 200 bar was rejected: %v", err)
	}
}

func TestFillExecAcceptsABand(t *testing.T) {
	c := valid()
	if err := c.Validate(); err != nil {
		t.Fatalf("a plain band was rejected: %v", err)
	}
}

// A band cortex will not act on from its current state is still a legal
// command: the state machine decides, not ARX.
func TestFillExecAcceptsAnInvertedBand(t *testing.T) {
	c := valid()
	c.TriggerP, c.TargetP = c.TargetP, c.TriggerP
	if err := c.Validate(); err != nil {
		t.Fatalf("an inverted band was rejected here: %v", err)
	}
}
