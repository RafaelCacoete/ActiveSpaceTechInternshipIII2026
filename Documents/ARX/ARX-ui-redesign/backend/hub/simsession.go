package hub

import (
	"encoding/json"
	"log"
	"time"

	"go.bug.st/serial"

	"missioncontrol/backend/globals"
	"missioncontrol/backend/hydrotest"
	"missioncontrol/backend/missioncontrol"
	"missioncontrol/backend/models/command"
	"missioncontrol/backend/models/telemetry"
	"missioncontrol/backend/parser"
	"missioncontrol/backend/sim"
	"missioncontrol/backend/stream"
)

// simSession is one sim tab's pad: a simulator, and in front of it a mission
// control, stream and parser of its own on a link of its own. Commands from
// that tab go to it and nowhere else; the live link never sees them, and the
// tab never sees the live link (it is not live, so the hub does not send it).
//
// Everything a sim run does is recorded (log/sim_*.arxlog) the way a real one
// is, so it replays and analyses like a real one.
type simSession struct {
	sim    *sim.Sim
	link   *globals.Link
	mc     *missioncontrol.MissionControl
	stream *stream.StreamManager
	done   chan struct{}
}

type simMsg struct {
	Type string `json:"type"` // "sim"
	telemetry.Telemetry
}

func startSim(c *client, scenario sim.Scenario) (*simSession, error) {
	s, err := sim.New(scenario, time.Now().UnixNano())
	if err != nil {
		return nil, err
	}

	link := globals.NewLink()
	sm := stream.NewSimStreamManager(link)
	sm.Opener = func(string, *serial.Mode) (serial.Port, error) { return s.Port(), nil }
	sm.Clock = s.Elapsed
	sm.MinKeep = 30 * time.Second
	p := parser.NewParser()
	p.Link = link
	mc := missioncontrol.NewMissionControlOn(link)
	mc.PortMonitor = nil
	mc.Recording = sm.Recording

	ss := &simSession{sim: s, link: link, mc: mc, stream: sm, done: make(chan struct{})}

	go sm.Run()
	go p.Run()
	go mc.Run()

	link.Commands <- &command.UpdateSerialPortCommand{SerialPort: sim.PortName}
	link.Commands <- &command.LocalLogCommand{Command: command.LogStart}

	// The tab's telemetry: mission control's, with the simulator's own state.
	go func() {
		defer close(ss.done)
		leaks := hydrotest.NewMonitor()
		for t := range link.Telemetry {
			st := s.Status()
			t.Hydrotest = leaks.Update(s.Elapsed().Seconds(), t.Status)
			st.Recording = sm.File()
			t.Sim = st
			if err := c.send(simMsg{"sim", t}); err != nil {
				log.Printf("sim tab gone: %v", err)
			}
		}
	}()

	log.Printf("%v started a %s simulation (firmware %s)", c.conn.RemoteAddr(), scenario, sim.FirmwareRev())
	return ss, nil
}

// close takes the whole pad down: mission control first (its channels close
// behind it and stop the stream's writer and the forwarder), then the port.
func (ss *simSession) close() {
	close(ss.link.Commands)
	<-ss.done
	ss.stream.Close()
	ss.sim.Close()
}

// command hands one of the tab's commands to its mission control.
func (ss *simSession) command(cmd command.ICommand) {
	select {
	case ss.link.Commands <- cmd:
	default:
		log.Printf("sim: command queue full, dropped %s", cmd.ToString())
	}
}

// handleSimCommand deals with start_sim and sim_control, and reports whether
// it took the message.
func (h *Hub) handleSimCommand(c *client, wc command.WebCommand) bool {
	switch wc.Type {
	case "start_sim":
		var req struct {
			Scenario sim.Scenario `json:"scenario"`
		}
		json.Unmarshal(wc.Data, &req)

		c.mu.Lock()
		old := c.sim
		c.sim = nil
		c.mu.Unlock()
		if old != nil {
			old.close()
		}

		ss, err := startSim(c, req.Scenario)
		if err != nil {
			log.Printf("Could not start a simulation: %v", err)
			c.send(controlMsg{Type: "control", Granted: false, Reason: err.Error()})
			return true
		}
		c.mu.Lock()
		c.sim = ss
		c.mu.Unlock()

		// A sim tab commands its own rocket; there is nothing to unlock.
		c.send(controlMsg{Type: "control", Granted: true})
		h.Mu.Lock()
		page := c.page
		h.Mu.Unlock()
		ss.command(&command.IgnitionPollCommand{Enabled: watchesIgnition(page)})

	case "sim_control":
		var ctl sim.Control
		if err := json.Unmarshal(wc.Data, &ctl); err != nil {
			return true
		}
		c.mu.Lock()
		ss := c.sim
		c.mu.Unlock()
		if ss == nil {
			return true
		}
		if err := ss.sim.Apply(ctl); err != nil {
			c.send(controlMsg{Type: "control", Granted: true, Reason: err.Error()})
		}
		// A reset is a new run on a clock back at zero: a new recording.
		if ctl.Action == "reset" {
			ss.command(&command.LocalLogCommand{Command: command.LogStop})
			ss.command(&command.LocalLogCommand{Command: command.LogStart})
		}

	default:
		return false
	}
	return true
}
