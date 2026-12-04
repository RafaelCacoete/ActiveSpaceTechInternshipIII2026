package stream

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

// The recordings on disk as a library: which are starred, which are being
// written, and deleting the rest. A star is the team saying "keep this one":
// a starred recording cannot be deleted until it is unstarred.
//
// It also means "share this one": the log folder is ignored by git except
// for the starred recordings, their notes and stars.json, which
// log/.gitignore lets through. ARX rewrites that file whenever the stars
// change, so committing the folder commits exactly the starred set.

const (
	starsFile     = "stars.json"
	gitignoreFile = ".gitignore"
)

// writeGitignoreLocked lets git see the starred recordings and nothing else
// in the log folder. libraryMu held.
func writeGitignoreLocked(starred []string) error {
	var b strings.Builder
	b.WriteString("# Written by ARX (stream/library.go) whenever a recording is starred or\n")
	b.WriteString("# unstarred: only the starred ones are committed. Do not edit by hand.\n")
	b.WriteString("*\n!" + gitignoreFile + "\n!" + starsFile + "\n")
	for _, n := range starred {
		b.WriteString("!" + n + "\n")
		b.WriteString("!" + strings.TrimSuffix(n, ".arxlog") + ".notes.json\n")
	}
	return os.WriteFile(filepath.Join(LogDir, gitignoreFile), []byte(b.String()), 0o644)
}

var (
	libraryMu sync.Mutex
	// Files a StreamManager is writing right now, live or simulated.
	writing = map[string]bool{}
)

func noteWriting(name string, on bool) {
	libraryMu.Lock()
	defer libraryMu.Unlock()
	if on {
		writing[name] = true
	} else {
		delete(writing, name)
	}
}

// Starred returns the starred recordings, sorted. libraryMu held or not: it
// reads the file afresh.
func Starred() []string {
	libraryMu.Lock()
	defer libraryMu.Unlock()
	return starredLocked()
}

func starredLocked() []string {
	b, err := os.ReadFile(filepath.Join(LogDir, starsFile))
	if err != nil {
		return []string{}
	}
	var names []string
	if json.Unmarshal(b, &names) != nil {
		return []string{}
	}
	sort.Strings(names)
	return names
}

// cleanName refuses anything that is not a plain recording name in LogDir.
func cleanName(name string) (string, error) {
	clean := filepath.Base(name)
	if clean != name || !strings.HasSuffix(clean, ".arxlog") {
		return "", fmt.Errorf("%q is not a recording", name)
	}
	return clean, nil
}

// SetStar stars or unstars a recording.
func SetStar(name string, on bool) error {
	name, err := cleanName(name)
	if err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(LogDir, name)); err != nil {
		return fmt.Errorf("no recording %s", name)
	}

	libraryMu.Lock()
	defer libraryMu.Unlock()
	set := map[string]bool{}
	for _, n := range starredLocked() {
		set[n] = true
	}
	if on {
		set[name] = true
	} else {
		delete(set, name)
	}
	names := make([]string, 0, len(set))
	for n := range set {
		names = append(names, n)
	}
	sort.Strings(names)
	b, _ := json.MarshalIndent(names, "", "  ")
	if err := os.WriteFile(filepath.Join(LogDir, starsFile), b, 0o644); err != nil {
		return err
	}
	return writeGitignoreLocked(names)
}

// DeleteLog removes a recording and its notes. Refused for a starred one and
// for one still being written.
func DeleteLog(name string) error {
	name, err := cleanName(name)
	if err != nil {
		return err
	}

	libraryMu.Lock()
	defer libraryMu.Unlock()
	for _, n := range starredLocked() {
		if n == name {
			return fmt.Errorf("%s is starred: unstar it first", name)
		}
	}
	if writing[name] {
		return fmt.Errorf("%s is still being recorded", name)
	}
	if err := os.Remove(filepath.Join(LogDir, name)); err != nil {
		return err
	}
	os.Remove(filepath.Join(LogDir, strings.TrimSuffix(name, ".arxlog")+".notes.json"))
	return nil
}

func isStarred(name string) bool {
	for _, n := range Starred() {
		if n == name {
			return true
		}
	}
	return false
}
