package missioncontrol

import (
	"missioncontrol/backend/models/command"
	"strings"
	"testing"
	"time"
)

// An unanswered Arm is re-sent for 5 s from the first send and then dropped
// (Alex, 2026-10-02): an Arm that lands long after the click is not one the
// operator is still asking for.
func TestArmRetriesWithinItsWindow(t *testing.T) {
	mc := NewMissionControl()
	drainRequests()
	mc.HandleCommand(&command.ArmCommand{})
	drainRequests()

	mc.commandStartedAt = time.Now().Add(-(command.ArmRetryWindow - time.Second))
	timeOut(mc)

	if _, ok := mc.CurrentCommand.(*command.ArmCommand); !ok {
		t.Fatalf("current = %T, want the Arm still outstanding", mc.CurrentCommand)
	}
	if n := drainRequests(); n != 1 {
		t.Errorf("re-sent %d times, want 1", n)
	}
}

func TestArmIsDroppedAfterItsWindow(t *testing.T) {
	mc := NewMissionControl()
	drainRequests()
	mc.HandleCommand(&command.ArmCommand{})
	drainRequests()

	mc.commandStartedAt = time.Now().Add(-command.ArmRetryWindow)
	timeOut(mc)

	if mc.CurrentCommand != nil {
		t.Fatalf("current = %T, want the Arm dropped", mc.CurrentCommand)
	}
	if n := drainRequests(); n != 0 {
		t.Errorf("re-sent %d times after the window, want 0", n)
	}
	if !strings.Contains(mc.Telemetry.CommandLog, "Arm") {
		t.Errorf("log %q does not say the Arm was dropped", mc.Telemetry.CommandLog)
	}
}

// The window runs from the click, not from the last re-send.
func TestArmWindowRunsFromTheFirstSend(t *testing.T) {
	mc := NewMissionControl()
	drainRequests()
	before := time.Now()
	mc.HandleCommand(&command.ArmCommand{})
	drainRequests()

	if mc.commandStartedAt.Before(before) {
		t.Fatalf("started %v, before the command was handled", mc.commandStartedAt)
	}
	started := mc.commandStartedAt
	timeOut(mc) // a re-send
	drainRequests()
	if !mc.commandStartedAt.Equal(started) {
		t.Errorf("a re-send moved the start from %v to %v", started, mc.commandStartedAt)
	}
}

func TestArmRetryWindowIsFiveSeconds(t *testing.T) {
	if command.ArmRetryWindow != 5*time.Second {
		t.Errorf("window = %v, want 5s", command.ArmRetryWindow)
	}
}
