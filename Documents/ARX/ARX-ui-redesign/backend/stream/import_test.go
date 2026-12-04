package stream

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
	"time"

	"missioncontrol/backend/models/packet"
	"missioncontrol/backend/models/packet/commandid"
	"missioncontrol/backend/models/packet/communicatorid"
	"missioncontrol/backend/recording"
)

func cortexCard(spanMs uint32) []byte {
	out := []byte(recording.CortexMagic)
	for _, t := range []uint32{0, spanMs} {
		p := packet.New(communicatorid.Cortex, communicatorid.MissionControl, commandid.Ack, nil)
		p.Raw = []byte{byte(commandid.Status), 0, 0}
		out = binary.LittleEndian.AppendUint32(out, t)
		out = append(out, p.ToBytes()...)
	}
	return out
}

func TestImportCortexIsDatedFromTheCard(t *testing.T) {
	t.Chdir(t.TempDir())

	end := time.Date(2026, 10, 21, 23, 0, 0, 0, time.Local)
	got, err := Import(cortexCard(60_000), `E:\cortex_003.bin`, end)
	if err != nil {
		t.Fatal(err)
	}
	if got.Kind != "cortex" || got.File != "cortex_003_21_10_2026_225900.arxlog" {
		t.Fatalf("imported %+v", got)
	}
	_, start, err := recording.ReadAll(filepath.Join(LogDir, got.File))
	if err != nil {
		t.Fatal(err)
	}
	if !start.Equal(end.Add(-time.Minute)) {
		t.Errorf("starts %v, want a minute before the file closed", start)
	}

	// The same card again is a second file, not an overwrite.
	again, err := Import(cortexCard(60_000), "cortex_003.bin", end)
	if err != nil || again.File != "cortex_003_21_10_2026_225900-2.arxlog" {
		t.Errorf("second import %+v %v", again, err)
	}
	if logs := ListLogs(); len(logs) != 2 {
		t.Errorf("library %v", logs)
	}
}

func TestImportARXLog(t *testing.T) {
	src := filepath.Join(t.TempDir(), "log_21_10_2026_225822.arxlog")
	w, err := recording.Create(src)
	if err != nil {
		t.Fatal(err)
	}
	w.Write(recording.DirRX, []byte{0x55})
	w.Close()
	data, _ := os.ReadFile(src)

	t.Chdir(t.TempDir())
	got, err := Import(data, "../../etc/log_21_10_2026_225822.arxlog", time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if got.Kind != "arxlog" || got.File != "log_21_10_2026_225822.arxlog" {
		t.Errorf("imported %+v", got)
	}
	if _, err := os.Stat(filepath.Join(LogDir, got.File)); err != nil {
		t.Error(err)
	}
}

func TestImportRefusesOtherFiles(t *testing.T) {
	t.Chdir(t.TempDir())
	if _, err := Import([]byte("t_s,time_utc\n0,0\n"), "log.csv", time.Time{}); err == nil {
		t.Error("imported a CSV")
	}
	if entries, _ := os.ReadDir(LogDir); len(entries) != 0 {
		t.Errorf("left %d files behind", len(entries))
	}
}
