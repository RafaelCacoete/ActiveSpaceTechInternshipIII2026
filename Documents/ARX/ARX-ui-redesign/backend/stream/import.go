package stream

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"missioncontrol/backend/export"
	"missioncontrol/backend/recording"
)

// Importing a log made elsewhere: an .arxlog from another ground station, a
// CSV another ARX exported, or cortex's SD card. Each ends up as an .arxlog in LogDir, so the library,
// replay, analysis and CSV take it like any recording made here.

// MaxImportBytes caps an upload. Cortex writes ~220 MB in three hours, and
// the file is held in memory while it is converted.
const MaxImportBytes = 512 << 20

// Imported is what an import made.
type Imported struct {
	File   string                 `json:"file"`
	Kind   string                 `json:"kind"` // "arxlog", "csv" or "cortex"
	Cortex *recording.CortexStats `json:"cortex,omitempty"`
	CSV    *export.CSVStats       `json:"csv,omitempty"`
}

// freeName is base.arxlog, or base-2.arxlog and so on when that is taken.
func freeName(base string) string {
	name := base + ".arxlog"
	for n := 2; ; n++ {
		if _, err := os.Stat(filepath.Join(LogDir, name)); err != nil {
			return name
		}
		name = fmt.Sprintf("%s-%d.arxlog", base, n)
	}
}

var unsafeChars = regexp.MustCompile(`[^A-Za-z0-9_.-]+`)

// importBase turns an uploaded file's name into a plain base name: a client
// does not get to name a path.
func importBase(original string) string {
	base := filepath.Base(strings.ReplaceAll(original, `\`, "/"))
	base = strings.TrimSuffix(base, filepath.Ext(base))
	base = strings.Trim(unsafeChars.ReplaceAllString(base, "_"), "._-")
	if base == "" {
		base = "imported"
	}
	return base
}

// Import stores the log in data under LogDir. original is the uploaded file's
// name; modified is its last-modified time, the only wall clock a cortex card
// has (zero if unknown).
func Import(data []byte, original string, modified time.Time) (Imported, error) {
	if err := os.MkdirAll(LogDir, 0755); err != nil {
		return Imported{}, fmt.Errorf("could not create log directory: %w", err)
	}

	libraryMu.Lock()
	defer libraryMu.Unlock()

	switch {
	case bytes.HasPrefix(data, []byte(recording.CortexMagic)):
		return importCortex(data, original, modified)
	case recording.IsARXLog(data):
		return importARXLog(data, original)
	case export.IsStatusCSV(data):
		return importCSV(data, original)
	default:
		return Imported{}, fmt.Errorf("%s is not an ARX recording (.arxlog), an ARX CSV export or a cortex SD log", filepath.Base(original))
	}
}

func importARXLog(data []byte, original string) (Imported, error) {
	name := freeName(importBase(original))
	// Written beside its final name and renamed: the library lists only
	// .arxlog files, so no page sees half a file.
	tmp := filepath.Join(LogDir, name+".part")
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return Imported{}, err
	}
	if _, _, err := recording.ReadAll(tmp); err != nil {
		os.Remove(tmp)
		return Imported{}, err
	}
	if err := os.Rename(tmp, filepath.Join(LogDir, name)); err != nil {
		os.Remove(tmp)
		return Imported{}, err
	}
	return Imported{File: name, Kind: "arxlog"}, nil
}

func importCortex(data []byte, original string, modified time.Time) (Imported, error) {
	tmp, err := os.CreateTemp(LogDir, "cortex-*.part")
	if err != nil {
		return Imported{}, err
	}
	tmp.Close()
	defer os.Remove(tmp.Name())

	// The time is not known until the file has been read, and the name says
	// when; so convert under a placeholder start and stamp it after.
	st, err := recording.ConvertCortex(data, time.Time{}, tmp.Name())
	if err != nil {
		return Imported{}, err
	}

	// The card's file is closed when the log stops, so its last-modified time
	// is the end of the session. A card with no clock reads 1980 or 2000.
	end := modified
	if end.Year() < 2020 {
		end = time.Now()
	}
	start := end.Add(-st.Span)
	if err := recording.SetStart(tmp.Name(), start); err != nil {
		return Imported{}, err
	}

	name := freeName(importBase(original) + start.Format("_02_01_2006_150405"))
	if err := os.Rename(tmp.Name(), filepath.Join(LogDir, name)); err != nil {
		return Imported{}, err
	}
	return Imported{File: name, Kind: "cortex", Cortex: &st}, nil
}

// importCSV: a CSV has only the telemetry, so the name says where it came
// from -- the analysis of it finds no commands, and that should not surprise.
func importCSV(data []byte, original string) (Imported, error) {
	name := freeName(importBase(original) + "_csv")
	tmp := filepath.Join(LogDir, name+".part")
	st, err := export.CSVToRecording(bytes.NewReader(data), tmp)
	if err != nil {
		os.Remove(tmp)
		return Imported{}, err
	}
	if err := os.Rename(tmp, filepath.Join(LogDir, name)); err != nil {
		os.Remove(tmp)
		return Imported{}, err
	}
	return Imported{File: name, Kind: "csv", CSV: &st}, nil
}
