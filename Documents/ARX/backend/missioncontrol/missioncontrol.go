package missioncontrol

import (
	"fmt"
	"log"
	"missioncontrol/backend/globals"
	"missioncontrol/backend/models/command"
	"missioncontrol/backend/models/packet/commandid"
	"missioncontrol/backend/models/packet/communicatorid"
	"missioncontrol/backend/models/telemetry"
	"missioncontrol/backend/models/valve"
	"missioncontrol/backend/models/valve/valveoverride"
	"missioncontrol/backend/models/valve/valvestate"
	"missioncontrol/backend/stream"
	"reflect"
	"time"
)

type MissionControl struct {
	// The channels this mission control is joined by: globals.Live for the
	// real board, a session's own for a simulated one.
	Link *globals.Link
	// Whether the stream on this link is recording. stream.Recording for the
	// live link.
	Recording func() bool

	CommandQueue  []command.ICommand
	PendingValves map[valve.Valve]valvestate.ValveState
	Telemetry     telemetry.Telemetry
	PortMonitor   *PortMonitor

	ValveStateDoubtTimer *time.Timer

	CurrentCommand      command.ICommand
	LastCommandSentTime time.Time
	// Re-sends of CurrentCommand so far, for commands that give up.
	retries int
	// When CurrentCommand was first sent, for commands with a retry window.
	commandStartedAt time.Time

	// Whether cortex has been asked for its routing on this link. Asked once,
	// after the first status proves the link is up; a cortex that does not
	// answer is not asked again until the port changes -- the config page has
	// a button for that.
	routingAsked bool

	// Heartbeats so far, which decides when ignition is polled instead of
	// cortex, and when ignition last answered.
	beats           int
	ignitionHeardAt time.Time

	// Whether the last STATUS to cortex went unanswered. While it is, ignition
	// gets every other beat: cortex's timeouts slow the beat to ~3 Hz, and at
	// one beat in ten a live ignition would go stale before it was asked again.
	cortexSilent bool

	// Whether ignition is polled at all. Off until the hub says the page
	// holding control is on the launch page (command.IgnitionPollCommand).
	ignitionPoll bool
}

// Ignition is polled every IgnitionPollLive beats while it answers (2 Hz at
// 20 Hz), every IgnitionPollQuiet while it does not, so a board that is off
// costs cortex one poll in forty, and every IgnitionPollCortexSilent while
// cortex does not answer. It reads not live after IgnitionStale. None of it
// happens unless ignitionPoll is on.
const (
	IgnitionPollLive         = 10
	IgnitionPollQuiet        = 40
	IgnitionPollCortexSilent = 2
	IgnitionStale            = 2 * time.Second
)

func (mc *MissionControl) ignitionLive() bool {
	return !mc.ignitionHeardAt.IsZero() && time.Since(mc.ignitionHeardAt) < IgnitionStale
}

// refreshIgnition ages the last ignition report before telemetry goes out.
func (mc *MissionControl) refreshIgnition() {
	if mc.Telemetry.Ignition == nil {
		return
	}
	age := time.Since(mc.ignitionHeardAt).Seconds()
	mc.Telemetry.Ignition.AgeS = &age
	mc.Telemetry.Ignition.Live = mc.ignitionLive()
}

func NewMissionControl() *MissionControl {
	return NewMissionControlOn(globals.Live)
}

// NewMissionControlOn builds a mission control on its own link, without the
// port monitor's scans mattering: a simulated rocket has no ports to find.
func NewMissionControlOn(link *globals.Link) *MissionControl {
	return &MissionControl{
		Link:          link,
		Recording:     stream.Recording,
		PendingValves: make(map[valve.Valve]valvestate.ValveState),
		Telemetry: telemetry.Telemetry{
			AvailablePorts: []telemetry.AvailablePort{},
		},
		PortMonitor:          NewPortMonitor(),
		ValveStateDoubtTimer: time.NewTimer(globals.DoubtInterval),
	}
}

func NewLiveMissionControl() *MissionControl {
	mc := NewMissionControl()

	port, err := stream.FindAvailablePort(mc.Telemetry.CurrentPort.Port)
	if err != nil {
		log.Printf("Mission Control initialized in IDLE mode: %v", err)

	} else {
		log.Printf("Valid Port Found: %s", port)
		mc.updateSerialPort(port)
	}

	return mc
}

func (mc *MissionControl) Run() {
	defer close(mc.Link.Telemetry)
	defer close(mc.Link.Requests)

	// A simulated rocket has no ports to scan: its PortMonitor is nil, and a
	// nil channel in the select below is simply never ready.
	var portScans <-chan []telemetry.AvailablePort
	if mc.PortMonitor != nil {
		go mc.PortMonitor.Run()
		portScans = mc.PortMonitor.RespChan
	}

	heartbeatTicker := time.NewTicker(globals.HeartbeatInterval)
	defer heartbeatTicker.Stop()

	// As often as the heartbeat: an ignition poll gives up after
	// IgnitionTimeout, and a ticker at CommandTimeout would hold it twice that.
	timeoutTicker := time.NewTicker(globals.HeartbeatInterval)
	defer timeoutTicker.Stop()

	for {
		select {
		case res, ok := <-mc.Link.Responses:
			if !ok { // ResponseChannel was closed
				return
			}

			mc.HandleResponse(res)

		case cmd, ok := <-mc.Link.Commands:
			if !ok { // CommandChannel was closed
				return
			}

			// Mission control's own buzzer: straight onto the serial line,
			// never outstanding, never queued behind a STATUS.
			if _, ok := cmd.(command.FireAndForgetter); ok {
				mc.Link.Requests <- cmd
				continue
			}

			// Only REMOTE commands wait their turn: the queue exists because
			// one command may be outstanding on the air link at a time, and a
			// local one uses the link not at all. Queued, they were stuck
			// behind a STATUS that never gets answered -- with no boards
			// attached, pressing record did nothing at all until a board came
			// back, because nothing drains the queue but a response.
			if mc.CurrentCommand == nil || !cmd.IsRemote() {
				mc.HandleCommand(cmd)

			} else {
				mc.CommandQueue = append(mc.CommandQueue, cmd)
			}

		case availablePorts := <-portScans:
			mc.Telemetry.AvailablePorts = availablePorts
			if port, ok := portToTake(mc.Telemetry.CurrentPort, availablePorts); ok {
				log.Printf("Mission control answered on %s: connecting", port)
				mc.updateSerialPort(port)
			}

		case <-mc.ValveStateDoubtTimer.C:
			mc.HandleValveStateDoubtTimeout()

		case <-heartbeatTicker.C:
			mc.Heartbeat()

		case <-timeoutTicker.C:
			mc.CheckTimeout()
		}
	}
}

func (mc *MissionControl) HandleResponse(res command.Response) {
	if res.Data == nil { // Not a command response but a status for the network conditions
		mc.Telemetry.DataRate = res.DataRate
		return
	}

	mc.Telemetry.Latency = float64(res.SyncByteTime.Sub(mc.LastCommandSentTime).Microseconds()) / 1e3
	if mc.CurrentCommand != nil {
		mc.Telemetry.CommandLog = fmt.Sprintf("[RCV]: %s Ack", mc.CurrentCommand.ToString())
	}

	if _, firing := mc.CurrentCommand.(*command.FireCommand); firing && mc.handleFireAnswer(res.Data) {
		mc.Telemetry.CurrentPort.State = true
		mc.Telemetry.Recording = mc.Recording()
		mc.Link.Telemetry <- mc.Telemetry
		if mc.CurrentCommand == nil {
			mc.HandleQueue()
		}
		return
	}

	switch r := res.Data.(type) {
	case command.ParsedAckResponse: // TODO: assumes the first ack back belongs to CurrentCommand, which is not guaranteed
		if valveCmd, ok := mc.CurrentCommand.(*command.UpdateValveCommand); ok {
			pendingState := mc.PendingValves[valveCmd.Valve]

			if valveCmd.Override == valveoverride.Open && pendingState == valvestate.OpeningNotAcked {
				mc.PendingValves[valveCmd.Valve] = valvestate.Opening

			} else if valveCmd.Override == valveoverride.Closed && pendingState == valvestate.ClosingNotAcked {
				mc.PendingValves[valveCmd.Valve] = valvestate.Closing
			}
		}

		log.Printf("Ack from %s for %s", r.Sender, r.Cmd)

		mc.CurrentCommand = nil

	case command.ParsedNackResponse:
		log.Printf("Nack from %s for %s", r.Sender, r.Cmd)
		mc.Telemetry.CommandLog = fmt.Sprintf("[ERR]: %s rejected", r.Cmd)
		if r.Cmd == commandid.SetRouting {
			mc.Telemetry.CommandLog = "[ERR]: Cortex refused the routing (it only takes one in IDLE, and only a valid one)"
		}
		mc.CurrentCommand = nil

	case command.ParsedRoutingResponse:
		mc.handleRouting(r)

	// A hydra answering the poll directly. Not the flight path -- in flight
	// cortex aggregates and ARX never hears from a hydra -- but it is what the
	// bench does while cortex's tick has no caller.
	case command.ParsedHydraResponse:
		if _, ok := mc.CurrentCommand.(*command.StatusCommand); ok {
			mc.CurrentCommand = nil
			mc.cortexSilent = false
		}

		if mc.Telemetry.Hydras == nil {
			mc.Telemetry.Hydras = make(map[string]command.ParsedHydraResponse)
		}
		mc.Telemetry.Hydras[r.Board] = r

	case command.ParsedIgnitionResponse:
		if _, ok := mc.CurrentCommand.(*command.IgnitionStatusCommand); ok {
			mc.CurrentCommand = nil
		}
		mc.ignitionHeardAt = time.Now()
		report := r
		mc.Telemetry.Ignition = &report

	case command.ParsedStatusResponse:
		if _, ok := mc.CurrentCommand.(*command.StatusCommand); ok {
			mc.CurrentCommand = nil
		}
		mc.cortexSilent = false

		log.Println("Received status response")

		statusCopy := r
		mc.Telemetry.Status = &statusCopy
		mc.Telemetry.StatusSeq++

		if !mc.routingAsked {
			mc.routingAsked = true
			mc.CommandQueue = append(mc.CommandQueue, &command.GetRoutingCommand{})
		}

		//mc.resolveValvesState(mc.Telemetry.Status)
		for valve := range mc.PendingValves {
			delete(mc.PendingValves, valve)
		}

		if !mc.ValveStateDoubtTimer.Stop() {
			select {
			case <-mc.ValveStateDoubtTimer.C: // Drain the channel if it already expired
			default:
			}
		}
		mc.ValveStateDoubtTimer.Reset(globals.DoubtInterval)
	}

	mc.Telemetry.CurrentPort.State = true
	mc.Telemetry.Recording = mc.Recording()
	mc.refreshIgnition()

	mc.Link.Telemetry <- mc.Telemetry
	// One command outstanding at a time: a response that did not end the
	// current one (a hydra's report, someone else's ACK) must not send the next.
	if mc.CurrentCommand == nil {
		mc.HandleQueue()
	}
}

// handleFireAnswer moves the fire handshake on. Ignition answers first: its ACK
// means primed and mission control is now asking cortex, so the FIRE stays
// outstanding; its NACK (arm key off) ends it. Cortex's answer ends it either
// way -- ignition lights the e-match on cortex's ACK, not on anything ARX does.
// Returns false for a response that is not about the FIRE.
func (mc *MissionControl) handleFireAnswer(data command.IResponse) bool {
	var from communicatorid.CommunicatorID
	var acked bool

	switch r := data.(type) {
	case command.ParsedAckResponse:
		if r.Cmd != commandid.Fire {
			return false
		}
		from, acked = r.Sender, true
	case command.ParsedNackResponse:
		if r.Cmd != commandid.Fire {
			return false
		}
		from, acked = r.Sender, false
	default:
		return false
	}

	switch {
	case from == communicatorid.Ignition && acked:
		mc.Telemetry.CommandLog = "[RCV]: Ignition primed, asking cortex to fire"
		return true
	case from == communicatorid.Ignition:
		mc.Telemetry.CommandLog = "[ERR]: Ignition refused Fire -- is its arm key on?"
	case from == communicatorid.Cortex && acked:
		mc.Telemetry.CommandLog = "[RCV]: Cortex accepted Fire"
	case from == communicatorid.Cortex:
		mc.Telemetry.CommandLog = "[ERR]: Cortex refused Fire -- it only fires from Armed"
	default:
		return false
	}

	log.Printf("Fire answered by %s (ack=%v)", from, acked)
	mc.CurrentCommand = nil
	return true
}

// handleRouting takes cortex's routing table. For a SET it is also the
// read-back: cortex answers with the table it is now running, and one that is
// not what was sent is reported rather than trusted.
func (mc *MissionControl) handleRouting(r command.ParsedRoutingResponse) {
	routing := r.Routing
	mc.Telemetry.Routing = &routing

	sent, wasSet := mc.CurrentCommand.(*command.SetRoutingCommand)

	switch {
	case wasSet && r.Cmd == commandid.SetRouting:
		if reflect.DeepEqual(normalizedRouting(sent.Routing), normalizedRouting(routing)) {
			mc.Telemetry.CommandLog = "[RCV]: Cortex is running the new routing"
		} else {
			mc.Telemetry.CommandLog = "[ERR]: Cortex acknowledged a routing that is not the one sent"
		}
	default:
		mc.Telemetry.CommandLog = "[RCV]: Cortex routing"
	}

	log.Printf("Routing from cortex (%s)", r.Cmd)

	if _, ok := mc.CurrentCommand.(*command.GetRoutingCommand); ok || wasSet {
		mc.CurrentCommand = nil
	}
}

// normalizedRouting drops the channel of an unrouted entry, which carries no
// meaning and need not round-trip.
func normalizedRouting(c command.RoutingConfig) command.RoutingConfig {
	norm := func(in []command.RouteJSON) []command.RouteJSON {
		out := make([]command.RouteJSON, len(in))
		for i, r := range in {
			out[i] = r
			if r.Board == nil {
				out[i].Channel = 0
			}
		}
		return out
	}
	return command.RoutingConfig{
		Valves:       norm(c.Valves),
		Pressures:    norm(c.Pressures),
		Temperatures: norm(c.Temperatures),
		Weights:      norm(c.Weights),
		HydraRoles:   c.HydraRoles,
	}
}

func (mc *MissionControl) sendCommand(cmd command.ICommand) {
	log.Printf("Sending %s command", cmd.ToString())

	mc.LastCommandSentTime = time.Now()

	mc.Link.Requests <- cmd
}

func (mc *MissionControl) HandleCommand(cmd command.ICommand) {
	if cmd.IsRemote() {
		if valveCmd, ok := cmd.(*command.UpdateValveCommand); ok {
			switch valveCmd.Override {
			case valveoverride.Closed:
				mc.PendingValves[valveCmd.Valve] = valvestate.ClosingNotAcked

			case valveoverride.Open:
				mc.PendingValves[valveCmd.Valve] = valvestate.OpeningNotAcked

			case valveoverride.Auto:
				// Handing the valve back: what it does next is the fill
				// program's decision, so there is no state to be pending on.
				delete(mc.PendingValves, valveCmd.Valve)
			}
		}

		mc.CurrentCommand = cmd
		mc.retries = 0
		mc.commandStartedAt = time.Now()

	} else {
		// Mission control's own business: nothing goes to the stream.
		if pollCmd, ok := cmd.(*command.IgnitionPollCommand); ok {
			log.Printf("%s", pollCmd.ToString())
			mc.ignitionPoll = pollCmd.Enabled
			mc.Telemetry.IgnitionPolled = pollCmd.Enabled
			mc.refreshIgnition()
			mc.Link.Telemetry <- mc.Telemetry
			return
		}

		if updateCmd, ok := cmd.(*command.UpdateSerialPortCommand); ok {
			if !mc.handleSerialPortUpdate(updateCmd) {
				return
			}
		}
	}

	mc.sendCommand(cmd)

	// The recording button has to light up on the click, and with no boards
	// attached there is no response coming to carry the news. Optimistic: the
	// stream goroutine acts a moment later and the next push corrects it if
	// the file could not be opened.
	if logCmd, ok := cmd.(*command.LocalLogCommand); ok {
		mc.Telemetry.Recording = logCmd.Command == command.LogStart
		mc.Link.Telemetry <- mc.Telemetry
	}
}

func (mc *MissionControl) HandleQueue() {
	if len(mc.CommandQueue) == 0 {
		return
	}

	nextCmd := mc.CommandQueue[0]
	mc.CommandQueue = mc.CommandQueue[1:]

	mc.HandleCommand(nextCmd)
}

func (mc *MissionControl) Heartbeat() {
	if mc.CurrentCommand != nil {
		return
	}

	if len(mc.CommandQueue) > 0 {
		mc.HandleQueue()
		return
	}

	mc.beats++
	every := IgnitionPollQuiet
	if mc.ignitionLive() {
		every = IgnitionPollLive
	}
	if mc.cortexSilent {
		every = IgnitionPollCortexSilent
	}
	if mc.ignitionPoll && mc.beats%every == 0 {
		mc.HandleCommand(&command.IgnitionStatusCommand{})
		return
	}

	//log.Println("Sending status command")
	mc.HandleCommand(&command.StatusCommand{})
}

func (mc *MissionControl) HandleValveStateDoubtTimeout() {
	if mc.Telemetry.Status != nil {
		mc.Telemetry.SetValveStatesToUnknown()
		mc.Telemetry.CommandLog = fmt.Sprintf("[ERR]: No Status received in %.0f seconds", globals.DoubtInterval.Seconds())
		mc.Link.Telemetry <- mc.Telemetry
	}
}

func (mc *MissionControl) CheckTimeout() {
	if mc.CurrentCommand == nil {
		return
	}
	timeout := globals.CommandTimeout
	if t, ok := mc.CurrentCommand.(command.Timeouter); ok {
		timeout = t.Timeout()
	}
	if time.Since(mc.LastCommandSentTime) <= timeout {
		return
	}

	portCmdIndex := -1
	for i, cmd := range mc.CommandQueue {
		if _, ok := cmd.(*command.UpdateSerialPortCommand); ok {
			portCmdIndex = i
			break
		}
	}

	if portCmdIndex != -1 {
		log.Println("Timeout: Jumping queue with Port Update")

		portCmd := mc.CommandQueue[portCmdIndex]
		updateCmd := portCmd.(*command.UpdateSerialPortCommand)

		if mc.handleSerialPortUpdate(updateCmd) {
			mc.CommandQueue = append(mc.CommandQueue[:portCmdIndex], mc.CommandQueue[portCmdIndex+1:]...)
			mc.Link.Requests <- portCmd

			mc.Telemetry.CommandLog = "[SYS]: Attempting rescue port swap"
			mc.Link.Telemetry <- mc.Telemetry

			if mc.CurrentCommand != nil {
				mc.sendCommand(mc.CurrentCommand)
			}
			return
		}
	}

	// A silent ignition gives the link straight back, without a word: the
	// telemetry's ignition.live says it, and a log line twice a second would
	// bury everything else.
	if _, ok := mc.CurrentCommand.(*command.IgnitionStatusCommand); ok {
		mc.CurrentCommand = nil
		mc.refreshIgnition()
		mc.Link.Telemetry <- mc.Telemetry
		mc.HandleQueue()
		return
	}

	// Nor is a STATUS re-sent: the next heartbeat asks again anyway, and
	// holding the link for cortex would starve ignition -- with cortex silent,
	// re-sending forever meant ignition was never polled at all.
	_, isStatus := mc.CurrentCommand.(*command.StatusCommand)
	if isStatus {
		mc.cortexSilent = true
	}

	if r, ok := mc.CurrentCommand.(command.Retrier); ok && mc.retries >= r.MaxRetries() {
		log.Printf("Giving up on %s after %d retries", mc.CurrentCommand.ToString(), mc.retries)
		mc.Telemetry.CommandLog = fmt.Sprintf("[ERR]: No answer to %s -- is cortex's firmware older than this command?", mc.CurrentCommand.ToString())
		if _, ok := mc.CurrentCommand.(*command.FireCommand); ok {
			mc.Telemetry.CommandLog = "[ERR]: Fire got no answer and was not retried -- check the log before firing again"
		}
		mc.CurrentCommand = nil
		mc.Link.Telemetry <- mc.Telemetry
		mc.HandleQueue()
		return
	}
	if w, ok := mc.CurrentCommand.(command.RetryWindower); ok && time.Since(mc.commandStartedAt) >= w.RetryWindow() {
		log.Printf("Giving up on %s after %v", mc.CurrentCommand.ToString(), w.RetryWindow())
		mc.Telemetry.CommandLog = fmt.Sprintf("[ERR]: No answer to %s in %v -- gave up", mc.CurrentCommand.ToString(), w.RetryWindow())
		mc.CurrentCommand = nil
		mc.Link.Telemetry <- mc.Telemetry
		mc.HandleQueue()
		return
	}
	mc.retries++

	log.Println("Retrying command")
	mc.Telemetry.PacketLoss++
	mc.Telemetry.Latency = 0
	mc.Telemetry.CommandLog = fmt.Sprintf("[ERR]: Retrying %s", mc.CurrentCommand.ToString())
	// Off, but still named: the port is still open, only the far end went
	// quiet, and a rescue scan must skip the port the stream holds.
	mc.Telemetry.CurrentPort.State = false
	if isStatus {
		mc.Telemetry.CommandLog = "[ERR]: No answer to Status"
		mc.CurrentCommand = nil
		mc.refreshIgnition()
		mc.Link.Telemetry <- mc.Telemetry
		mc.HandleQueue()
		return
	}
	mc.Link.Telemetry <- mc.Telemetry

	mc.sendCommand(mc.CurrentCommand)
}

func (mc *MissionControl) handleSerialPortUpdate(updateCmd *command.UpdateSerialPortCommand) bool {
	if updateCmd.SerialPort == "find" {
		if !mc.Telemetry.CurrentPort.State {
			port, err := stream.FindAvailablePort(mc.Telemetry.CurrentPort.Port)
			if err == nil && port != "" {
				updateCmd.SerialPort = port
			} else {
				return false
			}
		} else {
			return false
		}
	}

	mc.Telemetry.CurrentPort = telemetry.AvailablePort{Port: updateCmd.SerialPort, State: true}
	// Possibly a different cortex on the other end: forget what the last one
	// said and ask again once this one answers.
	mc.Telemetry.Routing = nil
	mc.routingAsked = false
	if mc.PortMonitor != nil {
		select {
		case mc.PortMonitor.UpdatePortChan <- updateCmd.SerialPort:
		default:
		}
	}

	return true
}

// portToTake is the port to switch to after a scan: one where mission control
// answered the probe, taken only while this one holds no port that answers. The
// startup search runs once, so without this a board plugged in after the
// backend started was never connected (2026-11-07).
func portToTake(current telemetry.AvailablePort, scanned []telemetry.AvailablePort) (string, bool) {
	if current.State {
		return "", false
	}
	for _, p := range scanned {
		if p.State && p.Port != current.Port {
			return p.Port, true
		}
	}
	return "", false
}

func (mc *MissionControl) updateSerialPort(port string) {
	updateCmd := &command.UpdateSerialPortCommand{
		SerialPort: port,
	}

	if mc.handleSerialPortUpdate(updateCmd) {
		mc.Link.Requests <- updateCmd
		if mc.CurrentCommand != nil {
			mc.sendCommand(mc.CurrentCommand)
		}
	}
}
