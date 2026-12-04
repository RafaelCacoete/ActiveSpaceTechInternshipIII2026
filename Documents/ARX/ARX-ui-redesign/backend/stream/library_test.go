package stream

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func inTempLogDir(t *testing.T) {
	t.Helper()
	wd, _ := os.Getwd()
	dir := t.TempDir()
	os.Chdir(dir)
	t.Cleanup(func() { os.Chdir(wd) })
	os.MkdirAll(LogDir, 0o755)
}

func touch(t *testing.T, name string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(LogDir, name), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// A starred recording cannot be deleted until it is unstarred; deleting takes
// its notes with it.
func TestAStarProtectsARecording(t *testing.T) {
	inTempLogDir(t)
	touch(t, "a.arxlog")
	touch(t, "a.notes.json")

	if err := SetStar("a.arxlog", true); err != nil {
		t.Fatal(err)
	}
	if got := Starred(); len(got) != 1 || got[0] != "a.arxlog" {
		t.Fatalf("starred %v", got)
	}
	if err := DeleteLog("a.arxlog"); err == nil {
		t.Fatal("deleted a starred recording")
	}

	SetStar("a.arxlog", false)
	if err := DeleteLog("a.arxlog"); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"a.arxlog", "a.notes.json"} {
		if _, err := os.Stat(filepath.Join(LogDir, f)); err == nil {
			t.Fatalf("%s survived", f)
		}
	}
}

func TestOnlyPlainRecordingNamesAreTouched(t *testing.T) {
	inTempLogDir(t)
	for _, bad := range []string{"../a.arxlog", "stars.json", "x/../../etc.arxlog"} {
		if DeleteLog(bad) == nil || SetStar(bad, true) == nil {
			t.Fatalf("%q was taken", bad)
		}
	}
}

func TestARecordingBeingWrittenCannotBeDeleted(t *testing.T) {
	inTempLogDir(t)
	touch(t, "live.arxlog")
	noteWriting("live.arxlog", true)
	defer noteWriting("live.arxlog", false)
	if DeleteLog("live.arxlog") == nil {
		t.Fatal("deleted a recording in progress")
	}
}

// A starred recording and its notes are what git sees of the log folder;
// unstarring hides it again.
func TestAStarIsCommitted(t *testing.T) {
	inTempLogDir(t)
	touch(t, "a.arxlog")
	touch(t, "b.arxlog")

	read := func() string {
		b, err := os.ReadFile(filepath.Join(LogDir, ".gitignore"))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}

	SetStar("a.arxlog", true)
	got := read()
	for _, want := range []string{"\n*\n", "!stars.json\n", "!a.arxlog\n", "!a.notes.json\n"} {
		if !strings.Contains(got, want) {
			t.Errorf("log/.gitignore lacks %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "b.arxlog") {
		t.Error("an unstarred recording is let through")
	}

	SetStar("a.arxlog", false)
	if strings.Contains(read(), "a.arxlog") {
		t.Error("still let through after unstarring")
	}
}
