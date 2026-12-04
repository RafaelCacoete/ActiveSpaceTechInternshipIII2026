// Package replay turns a recording back into a byte stream.
//
// It feeds the same channel the serial port does, so the parser, mission
// control, the hub and every panel see a replay exactly as they see a live
// link. Nothing downstream knows the difference, which is what makes analysis
// worth having: it is the real software looking at the real bytes, not a
// second implementation of the protocol that can drift from the first.
package replay

import (
	"sync"
	"time"

	"missioncontrol/backend/recording"
)

// Status is what the transport shows: where the playhead is and how it is
// moving. Sent to the UI with the telemetry.
type Status struct {
	Active   bool    `json:"active"`
	File     string  `json:"file"`
	Playing  bool    `json:"playing"`
	Speed    float64 `json:"speed"`
	// Both in milliseconds from the start of the recording.
	Position int64 `json:"positionMs"`
	Duration int64 `json:"durationMs"`
}

// Player walks a loaded recording, emitting RX bytes on Out.
//
// One goroutine owns the playhead and the clock; every control is a method
// that takes the lock and nudges it. The loop wakes on a short tick rather
// than sleeping the whole gap to the next record, so a pause or a seek takes
// effect immediately instead of after however long the recording happens to
// have gone quiet.
type Player struct {
	Out chan<- []byte

	mu      sync.Mutex
	records []recording.Record
	file    string
	// index of the next record to emit
	next     int
	position time.Duration
	duration time.Duration
	playing  bool
	speed    float64
	loaded   bool

	stop chan struct{}
	done chan struct{}
}

const tick = 10 * time.Millisecond

func NewPlayer(out chan<- []byte) *Player {
	return &Player{Out: out, speed: 1}
}

// Load reads a recording and parks the playhead at its start.
func (p *Player) Load(path string) error {
	recs, _, err := recording.ReadAll(path)
	if err != nil {
		return err
	}

	p.Close()

	p.mu.Lock()
	p.records = recs
	p.file = path
	p.next = 0
	p.position = 0
	p.playing = false
	p.speed = 1
	p.loaded = true
	p.duration = 0
	if len(recs) > 0 {
		p.duration = recs[len(recs)-1].Offset
	}
	p.stop = make(chan struct{})
	p.done = make(chan struct{})
	p.mu.Unlock()

	go p.run()
	return nil
}

func (p *Player) run() {
	defer close(p.done)

	t := time.NewTicker(tick)
	defer t.Stop()

	last := time.Now()

	for {
		select {
		case <-p.stop:
			return
		case now := <-t.C:
			elapsed := now.Sub(last)
			last = now

			p.mu.Lock()
			if !p.playing {
				p.mu.Unlock()
				continue
			}

			p.position += time.Duration(float64(elapsed) * p.speed)

			// Everything the playhead has passed goes out in one go. At high
			// speed that is several records per tick, which is the point of
			// advancing by position rather than by record.
			var out [][]byte
			for p.next < len(p.records) && p.records[p.next].Offset <= p.position {
				rec := p.records[p.next]
				p.next++
				if rec.Direction == recording.DirRX {
					out = append(out, rec.Data)
				}
			}

			if p.next >= len(p.records) {
				p.playing = false
				p.position = p.duration
			}
			p.mu.Unlock()

			for _, b := range out {
				p.Out <- b
			}
		}
	}
}

func (p *Player) Play() {
	p.mu.Lock()
	defer p.mu.Unlock()

	if !p.loaded {
		return
	}
	// Playing from the end restarts, rather than doing nothing and looking
	// broken.
	if p.next >= len(p.records) {
		p.next = 0
		p.position = 0
	}
	p.playing = true
}

func (p *Player) Pause() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.playing = false
}

// Seek moves the playhead. Records between the old and new position are
// dropped rather than emitted: catching up by flooding the parser with a
// minute of frames would leave the UI showing a jumble of stale states.
func (p *Player) Seek(pos time.Duration) {
	p.mu.Lock()
	defer p.mu.Unlock()

	if pos < 0 {
		pos = 0
	}
	if pos > p.duration {
		pos = p.duration
	}

	p.position = pos
	p.next = 0
	for p.next < len(p.records) && p.records[p.next].Offset < pos {
		p.next++
	}
}

func (p *Player) SetSpeed(s float64) {
	p.mu.Lock()
	defer p.mu.Unlock()

	if s < 0.1 {
		s = 0.1
	}
	if s > 50 {
		s = 50
	}
	p.speed = s
}

func (p *Player) Close() {
	p.mu.Lock()
	stop, done, loaded := p.stop, p.done, p.loaded
	p.loaded = false
	p.playing = false
	p.records = nil
	p.file = ""
	p.position = 0
	p.duration = 0
	p.next = 0
	p.mu.Unlock()

	if loaded && stop != nil {
		close(stop)
		<-done
	}
}

// Received returns the RX records with from <= offset < to, oldest first. The
// data is shared with the player and must not be written to.
func (p *Player) Received(from, to time.Duration) []recording.Record {
	p.mu.Lock()
	defer p.mu.Unlock()

	var out []recording.Record
	for _, r := range p.records {
		if r.Offset >= to {
			break
		}
		if r.Offset >= from && r.Direction == recording.DirRX {
			out = append(out, r)
		}
	}
	return out
}

func (p *Player) Status() Status {
	p.mu.Lock()
	defer p.mu.Unlock()

	return Status{
		Active:   p.loaded,
		File:     p.file,
		Playing:  p.playing,
		Speed:    p.speed,
		Position: p.position.Milliseconds(),
		Duration: p.duration.Milliseconds(),
	}
}
