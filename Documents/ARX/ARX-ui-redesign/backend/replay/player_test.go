package replay

import (
	"path/filepath"
	"testing"
	"time"

	"missioncontrol/backend/recording"
)

// A recording with one record every 100 ms, alternating direction.
func fixture(t *testing.T) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "s.arxlog")
	w, err := recording.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()

	for i := 0; i < 5; i++ {
		dir := recording.DirRX
		if i%2 == 1 {
			dir = recording.DirTX
		}
		if err := w.Write(dir, []byte{byte(i)}); err != nil {
			t.Fatal(err)
		}
		time.Sleep(100 * time.Millisecond)
	}
	return path
}

func drain(out chan []byte, d time.Duration) [][]byte {
	var got [][]byte
	deadline := time.After(d)
	for {
		select {
		case b := <-out:
			got = append(got, b)
		case <-deadline:
			return got
		}
	}
}

func TestPlaysOnlyWhatArrived(t *testing.T) {
	out := make(chan []byte, 16)
	p := NewPlayer(out)
	defer p.Close()

	if err := p.Load(fixture(t)); err != nil {
		t.Fatal(err)
	}

	p.SetSpeed(50)
	p.Play()

	got := drain(out, 500*time.Millisecond)

	// Records 0, 2 and 4 are RX; 1 and 3 are commands ARX itself sent, and
	// replaying those would have the ground station parsing its own traffic.
	if len(got) != 3 {
		t.Fatalf("got %d records, want the 3 RX ones", len(got))
	}
	for i, want := range []byte{0, 2, 4} {
		if got[i][0] != want {
			t.Errorf("record %d is %d, want %d", i, got[i][0], want)
		}
	}
}

func TestPausedEmitsNothing(t *testing.T) {
	out := make(chan []byte, 16)
	p := NewPlayer(out)
	defer p.Close()

	p.Load(fixture(t))
	p.SetSpeed(50)
	p.Play()
	p.Pause()

	if got := drain(out, 200*time.Millisecond); len(got) > 1 {
		t.Errorf("a paused player emitted %d records", len(got))
	}
}

// Seeking drops what was skipped rather than dumping it into the parser.
func TestSeekSkipsRatherThanCatchesUp(t *testing.T) {
	out := make(chan []byte, 16)
	p := NewPlayer(out)
	defer p.Close()

	p.Load(fixture(t))
	p.Seek(350 * time.Millisecond)
	p.SetSpeed(50)
	p.Play()

	got := drain(out, 500*time.Millisecond)

	if len(got) != 1 || got[0][0] != 4 {
		t.Errorf("after seeking past them, got %v; want only record 4", got)
	}
}

func TestStatusTracksThePlayhead(t *testing.T) {
	out := make(chan []byte, 16)
	p := NewPlayer(out)
	defer p.Close()

	p.Load(fixture(t))

	s := p.Status()
	if !s.Active || s.Playing || s.Position != 0 {
		t.Errorf("a freshly loaded player should be parked at the start: %+v", s)
	}
	if s.Duration < 300 {
		t.Errorf("duration %d ms is too short for a 400 ms recording", s.Duration)
	}

	p.SetSpeed(50)
	p.Play()
	time.Sleep(300 * time.Millisecond)

	if s := p.Status(); s.Playing {
		t.Error("the player should have stopped at the end of the recording")
	}
}

func TestSpeedIsBounded(t *testing.T) {
	p := NewPlayer(make(chan []byte, 1))
	defer p.Close()
	p.Load(fixture(t))

	p.SetSpeed(0)
	if s := p.Status(); s.Speed <= 0 {
		t.Errorf("speed %v would stall the playhead", s.Speed)
	}

	p.SetSpeed(1e6)
	if s := p.Status(); s.Speed > 50 {
		t.Errorf("speed %v is past the ceiling", s.Speed)
	}
}

func TestClosedPlayerIsInactive(t *testing.T) {
	p := NewPlayer(make(chan []byte, 1))
	p.Load(fixture(t))
	p.Close()

	if s := p.Status(); s.Active || s.Playing {
		t.Errorf("a closed player is still reporting %+v", s)
	}
}
