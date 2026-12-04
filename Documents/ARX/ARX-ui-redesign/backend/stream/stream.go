package stream

import (
	"fmt"
	"io"
	"log"
	"missioncontrol/backend/globals"
	"missioncontrol/backend/models/command"
	"missioncontrol/backend/recording"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"go.bug.st/serial"
)

type Stream interface {
	io.ReadWriteCloser
}

type StreamManager struct {
	mu            sync.RWMutex
	activePort    serial.Port
	currentConfig *serial.Mode
	log           *recording.Writer
	link          *globals.Link

	// Whether this manager is writing a recording, and what its files are
	// called. The live manager's flag is the package-level one Recording()
	// reads; a simulator's is its own, so a sim session never lights the
	// live record button.
	recording *atomic.Bool
	prefix    string

	// Opener opens a port by name: serial.Open for the live link, a
	// simulator's own port for a sim session.
	Opener func(name string, mode *serial.Mode) (serial.Port, error)
	closed atomic.Bool

	// Clock, when set, is the time records are stamped with instead of the
	// wall's: a simulator's, so a run at 20x replays and analyses on the time
	// the rocket lived through. clockBase is its reading when the file opened.
	Clock func() time.Duration
	// MinKeep: a recording shorter than this on Clock is deleted when it is
	// closed. A sim tab opened and shut, or reset straight away, is not a run
	// anyone will want to analyse, and there would be dozens of them.
	MinKeep time.Duration
	// The offset of the last record written, which is the file's length in
	// time whatever the clock has done since (a reset sends it back to 0).
	// Written under the read lock by both the reader and the writer, hence atomic.
	lastOffset atomic.Int64
	file       string
	clockBase  time.Duration
}

// LogDir is where recordings are written and where replay looks for them.
const LogDir = "log"

// recording is read by the telemetry loop to tell the UI whether a session is
// being written. Package level rather than a field because the process has
// exactly one StreamManager and the loop that reports it never sees the
// instance.
var isRecording atomic.Bool

// Recording reports whether a session is being written to disk.
func Recording() bool { return isRecording.Load() }

func NewStreamManager() *StreamManager {
	return NewStreamManagerOn(globals.Live)
}

// NewStreamManagerOn builds a stream manager on its own link.
func NewStreamManagerOn(link *globals.Link) *StreamManager {
	return &StreamManager{link: link, recording: &isRecording, prefix: "log", Opener: serial.Open}
}

// NewSimStreamManager builds the stream manager of a simulated rocket: its
// own link, its own recording flag, and files named sim_*.
func NewSimStreamManager(link *globals.Link) *StreamManager {
	return &StreamManager{link: link, recording: &atomic.Bool{}, prefix: "sim", Opener: serial.Open}
}

// File is the recording being written, or "".
func (m *StreamManager) File() string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.file
}

// Recording reports whether this manager is writing a recording.
func (m *StreamManager) Recording() bool { return m.recording.Load() }

func (m *StreamManager) OpenPort(portName string, baud int) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.activePort != nil {
		m.activePort.Close()
	}

	mode := &serial.Mode{
		BaudRate: baud,
	}

	port, err := m.Opener(portName, mode)
	if err != nil {
		return err
	}

	m.activePort = port
	log.Printf("Switched to serial port: %s at %d baud", portName, baud)
	return nil
}

func (m *StreamManager) StartLogging() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.log != nil {
		return nil
	}

	if err := os.MkdirAll(LogDir, 0755); err != nil {
		return fmt.Errorf("could not create log directory: %w", err)
	}

	// .arxlog, not the old .bin: every record carries a time and a direction,
	// which is what makes the file replayable and what makes anything
	// measurable from it afterwards. See package recording.
	// Two in one second (a simulator reset) must not overwrite each other.
	fileName := freeName(m.prefix + time.Now().Format("_02_01_2006_150405"))

	w, err := recording.Create(filepath.Join(LogDir, fileName))
	if err != nil {
		return err
	}

	m.log = w
	m.file = fileName
	noteWriting(fileName, true)
	m.lastOffset.Store(0)
	if m.Clock != nil {
		m.clockBase = m.Clock()
	}
	m.recording.Store(true)
	log.Printf("Started recording to: %s", fileName)
	return nil
}

func (m *StreamManager) StopLogging() {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.log != nil {
		m.log.Close()
		m.log = nil
		noteWriting(m.file, false)
		if m.MinKeep > 0 && time.Duration(m.lastOffset.Load()) < m.MinKeep && !isStarred(m.file) {
			os.Remove(filepath.Join(LogDir, m.file))
			log.Printf("Dropped %s: under %v of sim time", m.file, m.MinKeep)
		}
		m.recording.Store(false)
		log.Println("Stopped recording.")
	}
}

func (m *StreamManager) WriteToLog(dir recording.Direction, data []byte) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	if m.log != nil {
		var err error
		if m.Clock != nil {
			at := max(0, m.Clock()-m.clockBase)
			for {
				old := m.lastOffset.Load()
				if int64(at) <= old || m.lastOffset.CompareAndSwap(old, int64(at)) {
					break
				}
			}
			err = m.log.WriteAt(at, dir, data)
		} else {
			err = m.log.Write(dir, data)
		}
		if err != nil {
			log.Printf("Recording error: %v", err)
		}
	}
}

// ListLogs returns the recordings on disk, newest first.
func ListLogs() []string {
	entries, err := os.ReadDir(LogDir)
	if err != nil {
		return nil
	}

	type entry struct {
		name string
		mod  time.Time
	}
	var found []entry

	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) != ".arxlog" {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		found = append(found, entry{e.Name(), info.ModTime()})
	}

	sort.Slice(found, func(i, j int) bool { return found[i].mod.After(found[j].mod) })

	names := make([]string, 0, len(found))
	for _, f := range found {
		names = append(names, f.name)
	}
	return names
}

// Close stops the reader for good, closes the port and any recording. The
// writer stops when mission control closes the requests channel. For a sim
// session; the live stream lives as long as the process.
func (m *StreamManager) Close() {
	m.closed.Store(true)
	m.mu.Lock()
	if m.activePort != nil {
		m.activePort.Close()
		m.activePort = nil
	}
	m.mu.Unlock()
	m.StopLogging()
}

func (m *StreamManager) Run() {
	go func() {
		// The parser ends when its bytes do.
		defer close(m.link.Bytes)
		buf := make([]byte, 256)
		for {
			if m.closed.Load() {
				return
			}
			m.mu.RLock()
			port := m.activePort
			m.mu.RUnlock()

			if port == nil {
				time.Sleep(500 * time.Millisecond)
				continue
			}

			n, err := port.Read(buf)
			if n > 0 {
				data := make([]byte, n)
				copy(data, buf[:n])
				m.WriteToLog(recording.DirRX, data)
				m.link.Bytes <- data
			}

			if err != nil {
				if m.closed.Load() {
					return
				}
				log.Printf("Read error: %v. Waiting for port recovery...", err)
				time.Sleep(1 * time.Second)
			}
		}
	}()

	go func() {
		for req := range m.link.Requests {
			if req.IsRemote() {
				m.mu.RLock()
				if m.activePort != nil {
					pkt := req.ToPacket()
					bytes := pkt.ToBytes()

					m.WriteToLog(recording.DirTX, bytes)
					_, err := m.activePort.Write(bytes)
					if err != nil {
						log.Printf("Write error: %v", err)
					}
				}
				m.mu.RUnlock()

			} else {
				if portCmd, ok := req.(*command.UpdateSerialPortCommand); ok {
					err := m.OpenPort(portCmd.SerialPort, 115200)
					if err != nil {
						log.Printf("Failed to switch to %s: %v", portCmd.SerialPort, err)
					}

				} else if logCmd, ok := req.(*command.LocalLogCommand); ok {
					if logCmd.Command == command.LogStart {
						if err := m.StartLogging(); err != nil {
							log.Printf("Failed to start log: %v", err)
						}
					} else {
						m.StopLogging()
					}
				}
			}
		}
	}()
}
