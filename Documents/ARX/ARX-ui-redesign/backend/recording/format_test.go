package recording

import (
	"bytes"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func write(t *testing.T, recs [][]byte, dirs []Direction) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "s.arxlog")
	w, err := Create(path)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	for i, r := range recs {
		if err := w.Write(dirs[i], r); err != nil {
			t.Fatalf("write: %v", err)
		}
		time.Sleep(time.Millisecond)
	}
	if err := w.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	return path
}

func TestRoundTrip(t *testing.T) {
	in := [][]byte{{0x55, 0x01}, {0xAA}, {0x55, 0x02, 0x03}}
	dirs := []Direction{DirRX, DirTX, DirRX}

	got, _, err := ReadAll(write(t, in, dirs))
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if len(got) != len(in) {
		t.Fatalf("got %d records, want %d", len(got), len(in))
	}

	for i, rec := range got {
		if string(rec.Data) != string(in[i]) {
			t.Errorf("record %d: got % x, want % x", i, rec.Data, in[i])
		}
		if rec.Direction != dirs[i] {
			t.Errorf("record %d: got %s, want %s", i, rec.Direction, dirs[i])
		}
	}
}

// The gap between records is the whole reason the format exists: without it a
// replay has no idea how fast to go.
func TestOffsetsIncrease(t *testing.T) {
	got, _, _ := ReadAll(write(t, [][]byte{{1}, {2}, {3}}, []Direction{DirRX, DirRX, DirRX}))

	for i := 1; i < len(got); i++ {
		if got[i].Offset <= got[i-1].Offset {
			t.Errorf("record %d at %v is not after %v", i, got[i].Offset, got[i-1].Offset)
		}
	}
}

// A session that was killed rather than stopped ends mid-record. Losing those
// last bytes must not cost the rest of the log.
func TestTruncatedTailIsNotFatal(t *testing.T) {
	path := write(t, [][]byte{{1, 2}, {3, 4}}, []Direction{DirRX, DirRX})

	whole, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, whole[:len(whole)-3], 0o644); err != nil {
		t.Fatal(err)
	}

	got, _, err := ReadAll(path)
	if err != nil {
		t.Fatalf("a truncated log should still read: %v", err)
	}
	if len(got) != 1 {
		t.Errorf("got %d records, want the 1 that was whole", len(got))
	}
}

func TestRejectsWhatIsNotALog(t *testing.T) {
	path := filepath.Join(t.TempDir(), "not.arxlog")
	if err := os.WriteFile(path, []byte("just some bytes that are long enough"), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, _, err := ReadAll(path); err == nil {
		t.Error("a file with no magic was accepted")
	}
}

func TestRejectsAFutureVersion(t *testing.T) {
	path := write(t, [][]byte{{1}}, []Direction{DirRX})

	whole, _ := os.ReadFile(path)
	whole[8] = Version + 1
	os.WriteFile(path, whole, 0o644)

	if _, _, err := ReadAll(path); err == nil {
		t.Error("a newer format version was accepted")
	}
}

// A generated log is written with the gaps it is meant to have rather than by
// waiting them out, so the offsets come from the caller.
func TestWriteAtKeepsTheOffsetItIsGiven(t *testing.T) {
	path := filepath.Join(t.TempDir(), "gen.arxlog")

	w, err := Create(path)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		if err := w.WriteAt(time.Duration(i)*time.Minute, DirRX, []byte{byte(i)}); err != nil {
			t.Fatal(err)
		}
	}
	w.Close()

	got, _, err := ReadAll(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("got %d records, want 3", len(got))
	}
	for i, rec := range got {
		if want := time.Duration(i) * time.Minute; rec.Offset != want {
			t.Errorf("record %d is at %v, want %v", i, rec.Offset, want)
		}
	}
}

func TestWriteAtRejectsANegativeOffset(t *testing.T) {
	path := filepath.Join(t.TempDir(), "gen.arxlog")
	w, _ := Create(path)
	defer w.Close()

	if err := w.WriteAt(-time.Second, DirRX, []byte{1}); err == nil {
		t.Error("a negative offset was accepted")
	}
}

// Records written from two goroutines at once come back whole: the stream
// writes RX and TX concurrently.
func TestConcurrentWritesStayWhole(t *testing.T) {
	path := filepath.Join(t.TempDir(), "c.arxlog")
	w, err := Create(path)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for g := 0; g < 2; g++ {
		wg.Add(1)
		go func(dir Direction) {
			defer wg.Done()
			for i := 0; i < 500; i++ {
				w.WriteAt(time.Duration(i)*time.Millisecond, dir, bytes.Repeat([]byte{byte(dir) + 1}, 1+i%40))
			}
		}(Direction(g))
	}
	wg.Wait()
	w.Close()

	recs, _, err := ReadAll(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(recs) != 1000 {
		t.Fatalf("%d records back, want 1000", len(recs))
	}
	for _, r := range recs {
		for _, b := range r.Data {
			if b != byte(r.Direction)+1 {
				t.Fatalf("a %v record holds the other's bytes", r.Direction)
			}
		}
	}
}
