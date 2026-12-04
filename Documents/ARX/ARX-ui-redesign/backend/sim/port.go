package sim

import (
	"errors"
	"sync"
	"time"

	"go.bug.st/serial"
)

// PortName is what ARX's stream opens to reach a simulator.
const PortName = "sim"

// Port is a serial.Port with a simulator on the other end instead of mission
// control on a USB cable. ARX writes whole frames (stream.go writes one
// ToBytes per command), which go to the simulator as they are; what comes
// back is read out a frame at a time.
type Port struct {
	sim     *Sim
	mu      sync.Mutex
	rest    []byte
	timeout time.Duration
	closed  chan struct{}
	once    sync.Once
}

func (s *Sim) Port() *Port {
	return &Port{sim: s, timeout: serial.NoTimeout, closed: make(chan struct{})}
}

var errClosed = errors.New("sim port closed")

func (p *Port) Write(b []byte) (int, error) {
	select {
	case <-p.closed:
		return 0, errClosed
	case p.sim.fromARX <- append([]byte(nil), b...):
		return len(b), nil
	}
}

func (p *Port) Read(b []byte) (int, error) {
	p.mu.Lock()
	if len(p.rest) > 0 {
		n := copy(b, p.rest)
		p.rest = p.rest[n:]
		p.mu.Unlock()
		return n, nil
	}
	timeout := p.timeout
	p.mu.Unlock()

	var after <-chan time.Time
	if timeout > 0 {
		after = time.After(timeout)
	}
	select {
	case <-p.closed:
		return 0, errClosed
	case <-after:
		return 0, nil
	case f := <-p.sim.toARX:
		n := copy(b, f)
		p.mu.Lock()
		p.rest = append(p.rest, f[n:]...)
		p.mu.Unlock()
		return n, nil
	}
}

func (p *Port) Close() error {
	p.once.Do(func() { close(p.closed) })
	return nil
}

func (p *Port) SetReadTimeout(t time.Duration) error {
	p.mu.Lock()
	p.timeout = t
	p.mu.Unlock()
	return nil
}

func (p *Port) SetMode(*serial.Mode) error { return nil }
func (p *Port) Drain() error               { return nil }
func (p *Port) ResetInputBuffer() error    { return nil }
func (p *Port) ResetOutputBuffer() error   { return nil }
func (p *Port) SetDTR(bool) error          { return nil }
func (p *Port) SetRTS(bool) error          { return nil }
func (p *Port) GetModemStatusBits() (*serial.ModemStatusBits, error) {
	return &serial.ModemStatusBits{}, nil
}
func (p *Port) Break(time.Duration) error { return nil }
