package missioncontrol

import (
	"testing"
	"time"

	"missioncontrol/backend/globals"
	"missioncontrol/backend/models/command"
)

// Ignition answers a STATUS of its own (firmware 2026-10-02). ARX polls it in
// between cortex's polls, never alongside: one command outstanding, so nothing
// collides on the half-duplex link.

func TestThePollRateIs20Hz(t *testing.T) {
	if globals.HeartbeatInterval != 50*time.Millisecond {
		t.Errorf("HeartbeatInterval = %v, want 50ms", globals.HeartbeatInterval)
	}
}

// beat runs one heartbeat, answers whatever it sent, and says what that was.
func beat(mc *MissionControl, ignitionAnswers bool) string {
	mc.Heartbeat()
	drainRequests()
	switch mc.CurrentCommand.(type) {
	case *command.StatusCommand:
		mc.HandleResponse(command.Response{Data: command.ParsedStatusResponse{}})
		drainTelemetry()
		mc.CurrentCommand = nil // a routing GET may follow the first status
		drainRequests()
		return "cortex"
	case *command.IgnitionStatusCommand:
		if ignitionAnswers {
			mc.HandleResponse(command.Response{Data: command.ParsedIgnitionResponse{Key: true}})
			drainTelemetry()
		} else {
			mc.CurrentCommand = nil
		}
		return "ignition"
	}
	return "other"
}

// pollingMissionControl is one the hub has told to poll ignition: the page
// holding control is on the launch page.
func pollingMissionControl() *MissionControl {
	mc := NewMissionControl()
	drainRequests()
	mc.HandleCommand(&command.IgnitionPollCommand{Enabled: true})
	drainTelemetry()
	return mc
}

func count(mc *MissionControl, beats int, answers bool) (cortex, ignition int) {
	for i := 0; i < beats; i++ {
		switch beat(mc, answers) {
		case "cortex":
			cortex++
		case "ignition":
			ignition++
		}
	}
	return
}

// Off until the hub turns it on: ignition is only watched from the launch
// page, and a poll nobody looks at is air time cortex does not get.
func TestIgnitionIsNotPolledUntilTurnedOn(t *testing.T) {
	mc := NewMissionControl()
	drainRequests()

	cortex, ignition := count(mc, 2*IgnitionPollQuiet, true)

	if ignition != 0 {
		t.Errorf("polled ignition %d times with polling off", ignition)
	}
	if cortex != 2*IgnitionPollQuiet {
		t.Errorf("cortex polled %d times in %d beats", cortex, 2*IgnitionPollQuiet)
	}
}

// Turned off, it stops -- even a live board -- and the telemetry says so.
func TestTurningPollingOffStopsIt(t *testing.T) {
	mc := pollingMissionControl()
	count(mc, IgnitionPollQuiet, true) // live now
	if !mc.Telemetry.IgnitionPolled {
		t.Fatal("telemetry does not say ignition is polled")
	}

	mc.HandleCommand(&command.IgnitionPollCommand{Enabled: false})
	drainTelemetry()
	if n := drainRequests(); n != 0 {
		t.Errorf("turning polls off sent %d requests", n)
	}

	_, ignition := count(mc, 2*IgnitionPollQuiet, true)

	if ignition != 0 {
		t.Errorf("polled ignition %d times after polling was turned off", ignition)
	}
	if mc.Telemetry.IgnitionPolled {
		t.Error("telemetry still says ignition is polled")
	}
}

// Silent (never heard, or not lately): asked every IgnitionPollQuiet beats,
// so a missing board costs cortex almost nothing.
func TestASilentIgnitionIsPolledRarely(t *testing.T) {
	mc := pollingMissionControl()

	cortex, ignition := count(mc, 2*IgnitionPollQuiet, false)

	if ignition != 2 {
		t.Errorf("polled a silent ignition %d times in %d beats, want 2", ignition, 2*IgnitionPollQuiet)
	}
	if cortex != 2*IgnitionPollQuiet-2 {
		t.Errorf("cortex polled %d times", cortex)
	}
}

// Once it answers, every IgnitionPollLive beats.
func TestALiveIgnitionIsPolledOften(t *testing.T) {
	mc := pollingMissionControl()
	count(mc, IgnitionPollQuiet, true) // until the first answer

	_, ignition := count(mc, 2*IgnitionPollLive, true)

	if ignition != 2 {
		t.Errorf("polled a live ignition %d times in %d beats, want 2", ignition, 2*IgnitionPollLive)
	}
}

func TestAnIgnitionReportReachesTheTelemetry(t *testing.T) {
	mc := NewMissionControl()
	drainRequests()
	mc.HandleCommand(&command.IgnitionStatusCommand{})
	drainRequests()

	mc.HandleResponse(command.Response{Data: command.ParsedIgnitionResponse{Key: true, Fired: true}})
	drainTelemetry()

	if mc.CurrentCommand != nil {
		t.Fatalf("still outstanding: %T", mc.CurrentCommand)
	}
	ig := mc.Telemetry.Ignition
	if ig == nil || !ig.Key || !ig.Fired || !ig.Live {
		t.Errorf("telemetry.ignition = %+v", ig)
	}
}

// A silent ignition must not hold the link: its poll gives up after a short
// timeout, is never re-sent, and logs nothing -- liveness says it.
func TestASilentIgnitionGivesUpQuicklyAndQuietly(t *testing.T) {
	mc := NewMissionControl()
	drainRequests()
	mc.HandleCommand(&command.IgnitionStatusCommand{})
	drainRequests()

	if command.IgnitionTimeout >= globals.CommandTimeout {
		t.Errorf("IgnitionTimeout %v is not shorter than a cortex poll's", command.IgnitionTimeout)
	}

	mc.LastCommandSentTime = time.Now().Add(-(command.IgnitionTimeout + 10*time.Millisecond))
	mc.CheckTimeout()
	drainTelemetry()

	if mc.CurrentCommand != nil {
		t.Fatalf("still outstanding: %T", mc.CurrentCommand)
	}
	if n := drainRequests(); n != 0 {
		t.Errorf("re-sent %d times", n)
	}
	if mc.Telemetry.CommandLog != "" {
		t.Errorf("logged %q", mc.Telemetry.CommandLog)
	}
}

// Liveness ages: an ignition not heard for IgnitionStale reads not live.
func TestIgnitionLivenessAges(t *testing.T) {
	mc := NewMissionControl()
	mc.HandleResponse(command.Response{Data: command.ParsedIgnitionResponse{}})
	drainTelemetry()

	mc.ignitionHeardAt = time.Now().Add(-(IgnitionStale + time.Second))
	mc.refreshIgnition()

	if mc.Telemetry.Ignition.Live {
		t.Error("still live after IgnitionStale")
	}
}

// timeOut lets the outstanding command's timeout expire.
func timeOut(mc *MissionControl) {
	mc.LastCommandSentTime = time.Now().Add(-(globals.CommandTimeout + 10*time.Millisecond))
	mc.CheckTimeout()
	drainTelemetry()
}

// A cortex that does not answer must not take ignition down with it: a STATUS
// that times out gives the link back instead of being re-sent forever, and
// while cortex stays silent ignition gets every other beat.
func TestASilentCortexDoesNotStopIgnitionPolls(t *testing.T) {
	mc := pollingMissionControl()

	ignition := 0
	for i := 0; i < 4*IgnitionPollCortexSilent; i++ {
		mc.Heartbeat()
		drainRequests()
		switch mc.CurrentCommand.(type) {
		case *command.StatusCommand:
			timeOut(mc)
			if mc.CurrentCommand != nil {
				t.Fatalf("beat %d: STATUS still outstanding after its timeout", i)
			}
		case *command.IgnitionStatusCommand:
			ignition++
			mc.HandleResponse(command.Response{Data: command.ParsedIgnitionResponse{Key: true}})
			drainTelemetry()
		default:
			t.Fatalf("beat %d: sent %T", i, mc.CurrentCommand)
		}
	}

	if ignition != 4 {
		t.Errorf("polled ignition %d times in %d beats with cortex silent, want 4", ignition, 4*IgnitionPollCortexSilent)
	}
	if !mc.Telemetry.Ignition.Live {
		t.Error("ignition reads not live")
	}
}

// Once cortex answers again, ignition goes back to one beat in IgnitionPollLive.
func TestCortexAnsweringRestoresTheNormalRate(t *testing.T) {
	mc := NewMissionControl()
	drainRequests()
	mc.HandleCommand(&command.StatusCommand{})
	drainRequests()
	timeOut(mc)
	if !mc.cortexSilent {
		t.Fatal("a timed-out STATUS did not mark cortex silent")
	}

	beat(mc, true) // the status answers this time

	if mc.cortexSilent {
		t.Error("still silent after a status answer")
	}
}

// A timeout marks the link down but keeps the port's name: the next answer
// brings it back up, and the config page still says which port it is.
func TestATimeoutKeepsThePortName(t *testing.T) {
	mc := NewMissionControl()
	drainRequests()
	mc.Telemetry.CurrentPort.Port = "/dev/ttyACM0"
	mc.Telemetry.CurrentPort.State = true
	mc.HandleCommand(&command.StatusCommand{})
	drainRequests()

	timeOut(mc)

	if p := mc.Telemetry.CurrentPort; p.Port != "/dev/ttyACM0" || p.State {
		t.Errorf("after a timeout currentPort = %+v, want /dev/ttyACM0 off", p)
	}

	beat(mc, true)

	if p := mc.Telemetry.CurrentPort; p.Port != "/dev/ttyACM0" || !p.State {
		t.Errorf("after an answer currentPort = %+v, want /dev/ttyACM0 on", p)
	}
}
