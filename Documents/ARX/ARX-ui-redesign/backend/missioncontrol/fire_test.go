package missioncontrol

import (
	"strings"
	"testing"
	"time"

	"missioncontrol/backend/globals"
	"missioncontrol/backend/models/command"
	"missioncontrol/backend/models/packet/commandid"
	"missioncontrol/backend/models/packet/communicatorid"
)

// The fire handshake (firmware 2026-10-02): mission control turns ARX's FIRE
// into FIRE to ignition, then -- on ignition's ACK -- FIRE to cortex. ARX hears
// both answers. The FIRE stays outstanding until cortex has answered, so no
// STATUS poll and no queued command goes on the air in between: the link is
// the handshake's.

func ack(from communicatorid.CommunicatorID, cmd commandid.CommandID) command.Response {
	return command.Response{Data: command.ParsedAckResponse{Sender: from, Cmd: cmd}}
}

func nack(from communicatorid.CommunicatorID, cmd commandid.CommandID) command.Response {
	return command.Response{Data: command.ParsedNackResponse{Sender: from, Cmd: cmd}}
}

func firing(t *testing.T) *MissionControl {
	t.Helper()
	mc := NewMissionControl()
	drainRequests()
	mc.HandleCommand(&command.FireCommand{})
	if n := drainRequests(); n != 1 {
		t.Fatalf("FIRE produced %d requests, want 1", n)
	}
	return mc
}

func fireOutstanding(mc *MissionControl) bool {
	_, ok := mc.CurrentCommand.(*command.FireCommand)
	return ok
}

func TestIgnitionsAckKeepsTheFireOutstanding(t *testing.T) {
	mc := firing(t)

	mc.HandleResponse(ack(communicatorid.Ignition, commandid.Fire))
	drainTelemetry()

	if !fireOutstanding(mc) {
		t.Fatalf("FIRE was cleared by ignition's ACK: outstanding %T", mc.CurrentCommand)
	}
	if !strings.Contains(mc.Telemetry.CommandLog, "Ignition") {
		t.Errorf("log %q does not say ignition answered", mc.Telemetry.CommandLog)
	}
}

// The point of it: nothing else on the air while cortex is being asked.
func TestNoPollWhileWaitingOnTheHandshake(t *testing.T) {
	mc := firing(t)

	mc.Heartbeat()
	if n := drainRequests(); n != 0 {
		t.Errorf("polled %d times before ignition answered", n)
	}

	mc.HandleResponse(ack(communicatorid.Ignition, commandid.Fire))
	drainTelemetry()
	mc.Heartbeat()
	if n := drainRequests(); n != 0 {
		t.Errorf("polled %d times between ignition's answer and cortex's", n)
	}
}

func TestAQueuedCommandWaitsForCortexsAnswer(t *testing.T) {
	mc := firing(t)
	mc.CommandQueue = append(mc.CommandQueue, &command.ArmCommand{})

	mc.HandleResponse(ack(communicatorid.Ignition, commandid.Fire))
	drainTelemetry()

	if n := drainRequests(); n != 0 {
		t.Errorf("sent %d queued commands while cortex was being asked", n)
	}
	if len(mc.CommandQueue) != 1 {
		t.Errorf("queue holds %d, want the ARM still waiting", len(mc.CommandQueue))
	}
}

func TestCortexsAckEndsTheFire(t *testing.T) {
	mc := firing(t)
	mc.HandleResponse(ack(communicatorid.Ignition, commandid.Fire))
	mc.HandleResponse(ack(communicatorid.Cortex, commandid.Fire))
	drainTelemetry()

	if mc.CurrentCommand != nil {
		t.Fatalf("still outstanding: %T", mc.CurrentCommand)
	}
	mc.Heartbeat()
	if n := drainRequests(); n != 1 {
		t.Errorf("the poll did not resume: %d requests", n)
	}
}

func TestIgnitionsNackEndsTheFire(t *testing.T) {
	mc := firing(t)

	mc.HandleResponse(nack(communicatorid.Ignition, commandid.Fire))
	drainTelemetry()

	if mc.CurrentCommand != nil {
		t.Fatalf("still outstanding: %T", mc.CurrentCommand)
	}
	if !strings.HasPrefix(mc.Telemetry.CommandLog, "[ERR]") ||
		!strings.Contains(mc.Telemetry.CommandLog, "Ignition") {
		t.Errorf("log %q does not report ignition's refusal", mc.Telemetry.CommandLog)
	}
}

func TestCortexsNackEndsTheFire(t *testing.T) {
	mc := firing(t)
	mc.HandleResponse(ack(communicatorid.Ignition, commandid.Fire))
	mc.HandleResponse(nack(communicatorid.Cortex, commandid.Fire))
	drainTelemetry()

	if mc.CurrentCommand != nil {
		t.Fatalf("still outstanding: %T", mc.CurrentCommand)
	}
	if !strings.HasPrefix(mc.Telemetry.CommandLog, "[ERR]") ||
		!strings.Contains(mc.Telemetry.CommandLog, "Cortex") {
		t.Errorf("log %q does not report cortex's refusal", mc.Telemetry.CommandLog)
	}
}

// Two hops take longer than one poll's timeout, and a FIRE is never re-sent
// on its own: a second FIRE is the operator's decision.
func TestFireOutlastsAPollTimeoutAndIsNotRetried(t *testing.T) {
	mc := firing(t)

	mc.LastCommandSentTime = time.Now().Add(-(globals.CommandTimeout + 50*time.Millisecond))
	mc.CheckTimeout()
	drainTelemetry()
	if !fireOutstanding(mc) {
		t.Fatal("FIRE timed out at a poll's timeout")
	}
	if n := drainRequests(); n != 0 {
		t.Errorf("re-sent %d times inside its own timeout", n)
	}

	mc.LastCommandSentTime = time.Now().Add(-(command.FireTimeout + 50*time.Millisecond))
	mc.CheckTimeout()
	drainTelemetry()
	if mc.CurrentCommand != nil {
		t.Fatalf("still outstanding after its timeout: %T", mc.CurrentCommand)
	}
	if n := drainRequests(); n != 0 {
		t.Errorf("FIRE was re-sent %d times", n)
	}
	if !strings.HasPrefix(mc.Telemetry.CommandLog, "[ERR]") {
		t.Errorf("log %q does not report the timeout", mc.Telemetry.CommandLog)
	}
}
