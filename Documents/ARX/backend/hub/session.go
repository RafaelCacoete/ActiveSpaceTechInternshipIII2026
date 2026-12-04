package hub

import (
	"fmt"
	"log"
	"time"

	"missioncontrol/backend/models/command"
	"missioncontrol/backend/models/telemetry"
	"missioncontrol/backend/parser"
	"missioncontrol/backend/replay"
)

// session is one page's private replay.
//
// Its telemetry goes to that page tagged "replay" and never touches the live
// Telemetry; the live link goes on reaching the same page untagged. The page
// keeps the two in separate places, so a replay is isolated from the present
// in both directions.
//
// Analysis used to be a mode of the whole backend: loading a recording stopped
// the poll, fed the shared parser and pushed the result at every open page. So
// one person opening yesterday's fill took the live link away from everyone
// else, including whoever was mid-fill.
//
// A session gives that page its own player, its own parser and its own
// telemetry, and the live link carries on untouched for everyone who is not
// replaying. What the analyst sees never leaves their own socket.
type session struct {
	player *replay.Player
	bytes  chan []byte
	parser *parser.Parser
	stop   chan struct{}
	done   chan struct{}
	// Bracket loading a recording (see open): nothing from the last one may
	// still be on the page when the next one opens.
	pause  chan struct{}
	resume chan struct{}
	// The state at the playhead after a seek. A seek drops the records it
	// skips, so while paused nothing would come out to say what the rocket
	// was doing there.
	jump chan *command.ParsedStatusResponse

	// Built up as frames come out of the recording, and sent to this page
	// alone. Deliberately not the live Telemetry: a replayed frame is no
	// evidence about the port, the packet loss or the round trip.
	telem telemetry.Telemetry
}

func newSession() *session {
	bytes := make(chan []byte, 64)

	return &session{
		player: replay.NewPlayer(bytes),
		bytes:  bytes,
		parser: parser.NewParser(),
		stop:   make(chan struct{}),
		done:   make(chan struct{}),
		pause:  make(chan struct{}),
		resume: make(chan struct{}),
		jump:   make(chan *command.ParsedStatusResponse, 1),
	}
}

// ReplayEvery is the least recording time between two STATUS frames a
// session sends. The live UI is built for the link's 20 Hz; a cortex card
// keeps 100 Hz, and played as it is the charts and their history would take
// five times the frames. Under the link's 50 ms, so a 20 Hz recording whose
// polls jitter loses none. What is held back is never lost: the latest
// status goes out with the next frame or the transport tick.
const ReplayEvery = 40 * time.Millisecond

// replayMsg is a session's telemetry on the wire. The type is what keeps it
// apart from live telemetry, which arrives on the same socket untyped.
type replayMsg struct {
	Type string `json:"type"` // "replay"
	telemetry.Telemetry
}

// run turns the player's bytes into telemetry for one page.
func (s *session) run(c *client) {
	defer close(s.done)

	// The playhead moves whether or not a frame comes out of it -- a quiet
	// stretch of recording is still time passing -- so the transport is
	// refreshed on a tick as well as on a frame.
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()

	paused := false
	// The recording time of the last STATUS sent; -1 sends the next at once.
	sent := time.Duration(-1)

	for {
		select {
		case <-s.stop:
			return

		case <-s.pause:
			paused = true
			sent = -1
			s.parser = parser.NewParser()
			s.telem = telemetry.Telemetry{}

		case <-s.resume:
			paused = false
			s.telem.Replay = s.player.Status()
			if err := c.send(replayMsg{"replay", s.telem}); err != nil {
				return
			}

		case st := <-s.jump:
			if paused {
				continue
			}
			s.telem.Status = st
			s.telem.Replay = s.player.Status()
			sent = time.Duration(s.telem.Replay.Position) * time.Millisecond
			if err := c.send(replayMsg{"replay", s.telem}); err != nil {
				return
			}

		case <-tick.C:
			if paused {
				continue
			}
			s.telem.Replay = s.player.Status()
			if err := c.send(replayMsg{"replay", s.telem}); err != nil {
				return
			}

		case data := <-s.bytes:
			// Still drained while paused -- the old player may be blocked
			// handing over its last bytes -- but they belong to the recording
			// being closed.
			if paused {
				continue
			}
			changed := false

			for _, b := range data {
				pkt, err := s.parser.ParseByte(b)
				if err != nil || pkt == nil {
					continue
				}

				res, err := command.ResponseFromPacket(pkt, time.Now())
				if err != nil {
					continue
				}

				if status, ok := res.Data.(command.ParsedStatusResponse); ok {
					copied := status
					s.telem.Status = &copied
					changed = true
				}
			}

			if changed {
				st := s.player.Status()
				at := time.Duration(st.Position) * time.Millisecond
				// A seek back starts over; otherwise no closer than ReplayEvery.
				if sent >= 0 && at >= sent && at-sent < ReplayEvery {
					continue
				}
				sent = at
				s.telem.Replay = st
				if err := c.send(replayMsg{"replay", s.telem}); err != nil {
					return
				}
			}
		}
	}
}

// open loads a recording into this session, starting its telemetry over.
//
// Loading is bracketed by pause and resume so that nothing is sent in between:
// a tick landing after the new recording loaded but before the telemetry was
// cleared would show the previous recording's last state under the new one's
// name.
func (s *session) open(path string) error {
	select {
	case s.pause <- struct{}{}:
	case <-s.done:
		return fmt.Errorf("replay session has ended")
	}

	err := s.player.Load(path)

	select {
	case s.resume <- struct{}{}:
	case <-s.done:
	}

	return err
}

func (s *session) close() {
	s.player.Close()
	close(s.stop)
	<-s.done
}

// openReplay loads a recording into this page's own session.
func (h *Hub) openReplay(c *client, name string) {
	path, err := safeLogPath(name)
	if err != nil {
		c.send(controlMsg{Type: "control", Granted: c.control, Reason: err.Error()})
		return
	}

	c.mu.Lock()
	s := c.session
	c.mu.Unlock()

	if s == nil {
		s = newSession()
		go s.run(c)

		c.mu.Lock()
		c.session = s
		c.mu.Unlock()
	}

	if err := s.open(path); err != nil {
		log.Printf("Could not open recording %s: %v", name, err)
		c.send(controlMsg{Type: "control", Granted: c.control, Reason: err.Error()})
		return
	}

	log.Printf("%v is replaying %s", c.conn.RemoteAddr(), name)
}

// replayControl drives this page's own playhead.
func (h *Hub) replayControl(c *client, action command.ReplayAction, value float64) {
	c.mu.Lock()
	s := c.session
	c.mu.Unlock()

	if s == nil {
		return
	}

	switch action {
	case command.ReplayPlay:
		s.player.Play()
	case command.ReplayPause:
		s.player.Pause()
	case command.ReplaySeek:
		pos := time.Duration(value) * time.Millisecond
		s.player.Seek(pos)
		if st := statusAt(s.player, pos); st != nil {
			select {
			case s.jump <- st:
			default:
			}
		}
	case command.ReplaySpeed:
		s.player.SetSpeed(value)
	case command.ReplayClose:
		// Back to the live link: the player stops and the next live
		// broadcast reaches this page again.
		s.player.Close()
	}
}

// BackfillWindow is how much of the recording before a seek the charts get:
// what the page's history holds (MAX_SAMPLES at 20 Hz).
const BackfillWindow = 10 * time.Minute

// BackfillFrames caps the frames sent. Ten minutes across a chart is about
// two seconds a pixel, so 2 Hz draws nearly the same lines as 20.
const BackfillFrames = 1200

type backfillFrame struct {
	T      int64                         `json:"t"` // ms from the recording's start
	Status *command.ParsedStatusResponse `json:"status"`
}

type backfillMsg struct {
	Type   string          `json:"type"` // "replay_backfill"
	At     int64           `json:"at"`   // the seek it answers, ms
	Frames []backfillFrame `json:"frames"`
}

// replayBackfill answers a page's request for the charts before a seek. Asked
// for separately, once the scrubber has settled, rather than on every seek:
// dragging the playhead is dozens of seeks, and each answer is megabytes.
func (h *Hub) replayBackfill(c *client, at float64) {
	c.mu.Lock()
	s := c.session
	c.mu.Unlock()

	if s == nil {
		return
	}
	c.send(backfill(s.player, time.Duration(at)*time.Millisecond))
}

// statusAt is the last STATUS before pos, from the few seconds before it.
func statusAt(p *replay.Player, pos time.Duration) *command.ParsedStatusResponse {
	pr := parser.NewParser()
	pr.NoTimeout = true // the recording's bytes, read at once
	var last *command.ParsedStatusResponse
	for _, rec := range p.Received(pos-5*time.Second, pos+time.Millisecond) {
		for _, b := range rec.Data {
			pkt, err := pr.ParseByte(b)
			if err != nil || pkt == nil {
				continue
			}
			res, err := command.ResponseFromPacket(pkt, time.Now())
			if err != nil {
				continue
			}
			if status, ok := res.Data.(command.ParsedStatusResponse); ok {
				copied := status
				last = &copied
			}
		}
	}
	return last
}

// backfill decodes the stretch of recording before pos with a parser of its
// own, so the session's parser is never fed out of order.
func backfill(p *replay.Player, pos time.Duration) backfillMsg {
	from := pos - BackfillWindow
	if from < 0 {
		from = 0
	}

	pr := parser.NewParser()
	pr.NoTimeout = true // the recording's bytes, read at once
	var frames []backfillFrame
	for _, rec := range p.Received(from, pos) {
		for _, b := range rec.Data {
			pkt, err := pr.ParseByte(b)
			if err != nil || pkt == nil {
				continue
			}
			res, err := command.ResponseFromPacket(pkt, time.Now())
			if err != nil {
				continue
			}
			if status, ok := res.Data.(command.ParsedStatusResponse); ok {
				copied := status
				frames = append(frames, backfillFrame{rec.Offset.Milliseconds(), &copied})
			}
		}
	}

	// Evenly thinned, always keeping the last: it is the moment the playhead
	// is at.
	if n := len(frames); n > BackfillFrames {
		thinned := make([]backfillFrame, 0, BackfillFrames)
		for i := 0; i < BackfillFrames; i++ {
			thinned = append(thinned, frames[(i+1)*n/BackfillFrames-1])
		}
		frames = thinned
	}

	return backfillMsg{Type: "replay_backfill", At: pos.Milliseconds(), Frames: frames}
}
