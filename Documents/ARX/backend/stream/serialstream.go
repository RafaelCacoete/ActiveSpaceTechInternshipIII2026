package stream

import (
	"fmt"
	"log"
	"missioncontrol/backend/globals"
	"missioncontrol/backend/models/command"
	"missioncontrol/backend/parser"
	"runtime"
	"strings"
	"time"

	"go.bug.st/serial"
)

type SerialStream struct {
}

func isCandidatePort(portName string) bool {
	switch runtime.GOOS {
	case "darwin":
		return strings.HasPrefix(portName, "/dev/cu.usb")
	case "linux":
		return strings.HasPrefix(portName, "/dev/ttyUSB") ||
			strings.HasPrefix(portName, "/dev/ttyACM")
	case "windows":
		return strings.HasPrefix(strings.ToUpper(portName), "COM")
	default:
		return true
	}

}

func FindAvailablePort(currentPort string) (string, error) {
	ports, err := ListPorts()
	if err != nil {
		return "", err
	}

	log.Printf("Looking for mission control on %d serial port(s): %v", len(ports), ports)

	cmd := &command.StatusCommand{}
	pkt := cmd.ToPacket()
	probe := pkt.ToBytes()

	for _, portName := range ports {
		if !isCandidatePort(portName) {
			continue
		}

		if portName == currentPort {
			continue
		}

		found, err := ProbePort(portName, probe)
		if err != nil {
			log.Printf("Port %s failed probe: %v", portName, err)
			continue
		}

		if found {
			return portName, nil
		}
	}

	return "", fmt.Errorf("No valid device responded to status probe")
}

// probeLimit bounds a whole probe, open and write included. The read loop
// stops itself at CommandTimeout, but serial.Open and Write have no timeout of
// their own and a port that never answers them would hang the caller -- at
// startup, before the web server is up.
const probeLimit = globals.CommandTimeout + 700*time.Millisecond

// ProbePort is probePort with a time limit. A probe that runs out is
// abandoned, not stopped: its goroutine keeps the port open until the OS gives
// up, and a later probe of that port fails at once on "port busy" rather than
// hanging again.
func ProbePort(portName string, probe []byte) (bool, error) {
	type result struct {
		found bool
		err   error
	}

	done := make(chan result, 1)
	go func() {
		found, err := probePort(portName, probe)
		done <- result{found, err}
	}()

	select {
	case r := <-done:
		return r.found, r.err
	case <-time.After(probeLimit):
		return false, fmt.Errorf("no answer to open/write within %v, skipped", probeLimit)
	}
}

// probePort sends a status poll and decides whether the thing on the other end
// speaks our protocol.
//
// It runs the answer through a real parser rather than matching a byte prefix.
// The old prefix check assumed the reply always came from one fixed sender, and
// that is not true any more: cortex forwards a board's own ACK with that board's
// sender id intact, so a hydra's reply is as valid a sign of life as cortex's.
// What identifies us is the frame itself -- sync, version, header CRC, and a
// target of MissionControl -- all of which the parser already checks.
func probePort(portName string, probe []byte) (bool, error) {
	mode := &serial.Mode{
		BaudRate: 115200,
	}

	p, err := serial.Open(portName, mode)
	if err != nil {
		return false, err
	}
	defer p.Close()

	// One short read at a time, fed to the parser as the bytes come. The USB CDC
	// port on the Pico hands a 61-byte status ACK over in fragments, so a single
	// Read followed by a parse of only that fragment saw half a frame and
	// declared the board absent (2026-09-16). The deadline is the whole
	// CommandTimeout; the round trip to cortex over the air is ~26 ms.
	p.SetReadTimeout(20 * time.Millisecond)

	if _, err = p.Write(probe); err != nil {
		return false, err
	}

	pr := parser.NewParser()
	buf := make([]byte, 256)
	deadline := time.Now().Add(globals.CommandTimeout)

	for time.Now().Before(deadline) {
		n, err := p.Read(buf)
		if err != nil {
			return false, nil
		}

		for _, b := range buf[:n] {
			// A payload we cannot type still means a well-formed frame addressed to
			// us arrived, which is all a probe needs to know.
			if pkt, _ := pr.ParseByte(b); pkt != nil {
				return true, nil
			}
		}
	}

	return false, nil
}
