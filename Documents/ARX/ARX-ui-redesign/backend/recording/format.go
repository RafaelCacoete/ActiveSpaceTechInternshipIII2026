// Package recording is ARX's on-disk log of a session: every byte that crossed
// the serial link, with a time and a direction against it.
//
// The previous log was a raw .bin of the port's bytes with RX and TX
// interleaved, no timestamps and no direction marker. It could be replayed
// only by guessing, and nothing could be said about rates or latencies from
// it, which is most of what a log is for afterwards.
//
// The frames inside a record are the wire's own bytes, untouched, so a replay
// feeds the same parser the live link does. That is the point: analysis reuses
// the whole pipeline rather than reimplementing the protocol.
package recording

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"sync"
	"time"
)

// File layout, little endian throughout (same as the wire):
//
//	0  magic      "ARXLOG\x00"  8 bytes
//	8  version    uint8
//	9  _reserved  3 bytes, zero
//	12 startUnixMicros int64    wall clock of the first record
//	20 records...
//
// Each record:
//
//	0  offsetMicros uint64   since startUnixMicros
//	8  direction    uint8    DirRX | DirTX
//	9  length       uint16
//	11 payload      length bytes
const (
	Version    byte = 1
	headerSize      = 20
	recordHead      = 11
)

var magic = [8]byte{'A', 'R', 'X', 'L', 'O', 'G', 0, 0}

type Direction uint8

const (
	// DirRX is a byte that arrived from the boards. Only these are replayed:
	// a recorded TX is a command ARX itself sent, and feeding it back would
	// have the ground station parsing its own commands as telemetry.
	DirRX Direction = 0
	DirTX Direction = 1
)

func (d Direction) String() string {
	if d == DirTX {
		return "TX"
	}
	return "RX"
}

type Record struct {
	Offset    time.Duration
	Direction Direction
	Data      []byte
}

// Writer appends records to a file. Safe for one goroutine; StreamManager
// already serialises its writes behind its own lock.
type Writer struct {
	// The stream writes RX from its reader and TX from its writer at once,
	// both under its read lock: a record must go down whole, or a TX header
	// lands between an RX header and its bytes and the file is garbage from
	// there on.
	mu    sync.Mutex
	f     *os.File
	start time.Time
}

func Create(path string) (*Writer, error) {
	return CreateAt(path, time.Now())
}

// CreateAt starts a recording whose first record was at start: for a file
// made from another log (cortex's SD card), whose session is long over.
func CreateAt(path string, start time.Time) (*Writer, error) {
	f, err := os.Create(path)
	if err != nil {
		return nil, err
	}

	head := make([]byte, headerSize)
	copy(head, magic[:])
	head[8] = Version
	binary.LittleEndian.PutUint64(head[12:], uint64(start.UnixMicro()))

	if _, err := f.Write(head); err != nil {
		f.Close()
		return nil, err
	}

	return &Writer{f: f, start: start}, nil
}

// Write records bytes as having arrived now.
func (w *Writer) Write(dir Direction, data []byte) error {
	return w.WriteAt(time.Since(w.start), dir, data)
}

// WriteAt records bytes at a given offset from the start of the recording.
//
// For a generated log: the offsets in the file are what a replay is paced by,
// and a generator that had to wait out its own timeline would take as long to
// write a six-minute session as the session takes to watch. Nothing checks
// that offsets ascend -- the player walks the records in file order, so it is
// the caller's job to write them in the order they happened.
func (w *Writer) WriteAt(offset time.Duration, dir Direction, data []byte) error {
	if len(data) == 0 {
		return nil
	}
	if len(data) > 0xFFFF {
		return fmt.Errorf("recording: %d bytes is past what one record holds", len(data))
	}
	if offset < 0 {
		return fmt.Errorf("recording: offset %v is before the start", offset)
	}

	rec := make([]byte, recordHead+len(data))
	binary.LittleEndian.PutUint64(rec, uint64(offset.Microseconds()))
	rec[8] = byte(dir)
	binary.LittleEndian.PutUint16(rec[9:], uint16(len(data)))
	copy(rec[recordHead:], data)

	w.mu.Lock()
	defer w.mu.Unlock()
	_, err := w.f.Write(rec)
	return err
}

func (w *Writer) Close() error { return w.f.Close() }

// Reader walks a recording. A log from a session that was killed rather than
// stopped ends in a half-written record; that is a truncated file, not a
// corrupt one, so Next returns io.EOF for it rather than an error -- losing
// the last few milliseconds of a crashed run must not cost the rest of it.
type Reader struct {
	f *os.File
	// Buffered: a record is a few dozen bytes, and two reads of the file per
	// record were a fifth of the time an hour of a 100 Hz card took to load.
	b     *bufio.Reader
	Start time.Time
}

func Open(path string) (*Reader, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}

	head := make([]byte, headerSize)
	if _, err := io.ReadFull(f, head); err != nil {
		f.Close()
		return nil, fmt.Errorf("recording: %s is too short to be a log", path)
	}

	if string(head[:8]) != string(magic[:]) {
		f.Close()
		return nil, fmt.Errorf("recording: %s is not an ARX log", path)
	}
	if head[8] != Version {
		f.Close()
		return nil, fmt.Errorf("recording: %s is format version %d, this build reads %d",
			path, head[8], Version)
	}

	start := time.UnixMicro(int64(binary.LittleEndian.Uint64(head[12:])))

	return &Reader{f: f, b: bufio.NewReaderSize(f, 1<<16), Start: start}, nil
}

func (r *Reader) Next() (Record, error) {
	head := make([]byte, recordHead)
	if _, err := io.ReadFull(r.b, head); err != nil {
		return Record{}, io.EOF // includes a half-written trailing record
	}

	n := binary.LittleEndian.Uint16(head[9:])
	data := make([]byte, n)
	if _, err := io.ReadFull(r.b, data); err != nil {
		return Record{}, io.EOF
	}

	return Record{
		Offset:    time.Duration(binary.LittleEndian.Uint64(head)) * time.Microsecond,
		Direction: Direction(head[8]),
		Data:      data,
	}, nil
}

func (r *Reader) Close() error { return r.f.Close() }

// ReadAll loads a whole recording into memory.
//
// A 10 Hz session logs on the order of a kilobyte a second, so an hour is a
// few megabytes: holding it all is what makes seeking and re-running a section
// instant, which is what analysis is actually for.
func ReadAll(path string) ([]Record, time.Time, error) {
	r, err := Open(path)
	if err != nil {
		return nil, time.Time{}, err
	}
	defer r.Close()

	var out []Record
	for {
		rec, err := r.Next()
		if err != nil {
			return out, r.Start, nil
		}
		out = append(out, rec)
	}
}

// IsARXLog reports whether data starts like a recording this build reads.
func IsARXLog(data []byte) bool {
	return len(data) >= headerSize && string(data[:8]) == string(magic[:]) && data[8] == Version
}

// SetStart rewrites the wall time a recording starts at. The records are
// offsets from it, so they move with it.
func SetStart(path string, start time.Time) error {
	f, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	var b [8]byte
	binary.LittleEndian.PutUint64(b[:], uint64(start.UnixMicro()))
	if _, err := f.WriteAt(b[:], 12); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
