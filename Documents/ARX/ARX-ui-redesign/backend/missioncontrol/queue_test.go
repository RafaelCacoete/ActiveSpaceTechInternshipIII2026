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

func drainRequests() int {
	n := 0
	for {
		select {
		case <-globals.Live.Requests:
			n++
		default:
			return n
		}
	}
}

// A local command uses the air link not at all, so it must not wait behind a
// remote one that is timing out. Before this, pressing record with no boards
// attached did nothing: the command sat in a queue that only a response drains.
func TestLocalCommandsDoNotQueueBehindARemoteOne(t *testing.T) {
	mc := NewMissionControl()
	drainRequests()

	// A remote command is outstanding and will not be answered.
	mc.HandleCommand(&command.StatusCommand{})
	drainRequests()

	if mc.CurrentCommand == nil {
		t.Fatal("expected a command to be outstanding")
	}

	mc.HandleCommand(&command.LocalLogCommand{Command: command.LogStart})

	if n := drainRequests(); n != 1 {
		t.Errorf("the local command produced %d requests, want 1", n)
	}
	if len(mc.CommandQueue) != 0 {
		t.Errorf("it was queued instead: %d waiting", len(mc.CommandQueue))
	}
}

// Replay is the hub's business now, one session per page: mission control
// polls the boards and knows nothing about recordings, so the heartbeat is
// never suspended by somebody else opening yesterday's fill.
func TestTheHeartbeatKeepsPolling(t *testing.T) {
	mc := NewMissionControl()
	drainRequests()

	mc.Heartbeat()

	if n := drainRequests(); n != 1 {
		t.Errorf("the heartbeat sent %d commands, want 1", n)
	}
}

func drainTelemetry() {
	for {
		select {
		case <-globals.Live.Telemetry:
		default:
			return
		}
	}
}

// A cortex built before routing existed drops CMD_GET_ROUTING unanswered.
// Retried forever like a valve command, it would stop the STATUS poll for
// good; it has to be given up on so the heartbeat comes back.
func TestAnUnansweredRoutingCommandIsGivenUp(t *testing.T) {
	mc := NewMissionControl()
	drainRequests()

	mc.HandleCommand(&command.GetRoutingCommand{})
	drainRequests()

	for i := 0; i < 10 && mc.CurrentCommand != nil; i++ {
		mc.LastCommandSentTime = mc.LastCommandSentTime.Add(-time.Second)
		mc.CheckTimeout()
	}
	drainRequests()
	drainTelemetry()

	if mc.CurrentCommand != nil {
		t.Fatal("still waiting on the routing command")
	}

	mc.Heartbeat()
	if _, ok := mc.CurrentCommand.(*command.StatusCommand); !ok {
		t.Errorf("the poll did not resume: outstanding %T", mc.CurrentCommand)
	}
	drainRequests()
}

// The first status proves the link; routing is asked for once after it, not
// on every poll.
func TestRoutingIsAskedForOnce(t *testing.T) {
	mc := NewMissionControl()
	drainRequests()

	asked := 0
	for i := 0; i < 3; i++ {
		mc.HandleCommand(&command.StatusCommand{})
		drainRequests()
		mc.HandleResponse(command.Response{Data: command.ParsedStatusResponse{}})
		drainTelemetry()

		if _, ok := mc.CurrentCommand.(*command.GetRoutingCommand); ok {
			asked++
			mc.CurrentCommand = nil
		}
		drainRequests()
	}

	if asked != 1 {
		t.Errorf("asked for routing %d times, want 1", asked)
	}
}

func TestASetRoutingReadBackThatDiffersIsReported(t *testing.T) {
	board := communicatorid.HydraUF
	other := communicatorid.HydraLF
	table := func(b communicatorid.CommunicatorID) command.RoutingConfig {
		return command.RoutingConfig{Valves: []command.RouteJSON{{Board: &b, Channel: 1}}}
	}

	for _, c := range []struct {
		name   string
		echo   command.RoutingConfig
		prefix string
	}{
		{"same", table(board), "[RCV]"},
		{"different", table(other), "[ERR]"},
	} {
		t.Run(c.name, func(t *testing.T) {
			mc := NewMissionControl()
			mc.HandleCommand(&command.SetRoutingCommand{Routing: table(board)})
			drainRequests()

			mc.HandleResponse(command.Response{Data: command.ParsedRoutingResponse{
				Cmd: commandid.SetRouting, Routing: c.echo,
			}})
			drainTelemetry()
			drainRequests()

			if !strings.HasPrefix(mc.Telemetry.CommandLog, c.prefix) {
				t.Errorf("log %q, want %s", mc.Telemetry.CommandLog, c.prefix)
			}
			if mc.Telemetry.Routing == nil {
				t.Error("cortex's table was not kept")
			}
			if _, ok := mc.CurrentCommand.(*command.SetRoutingCommand); ok {
				t.Error("the SET is still outstanding")
			}
		})
	}
}
