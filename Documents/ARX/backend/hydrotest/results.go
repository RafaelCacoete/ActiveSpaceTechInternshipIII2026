package hydrotest

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"sync"
)

// Result is a measurement the crew chose to keep. It holds what was measured,
// never a verdict on it: the team decides what a rate means.
type Result struct {
	Name      string  `json:"name"`
	At        string  `json:"at"`
	Section   string  `json:"section"`
	Sensor    string  `json:"sensor"`
	Pressure  float64 `json:"pressure"`
	RateBarS  float64 `json:"rateBarS"`
	SigmaBarS float64 `json:"sigmaBarS"`
	HeldS     float64 `json:"heldS"`
	ChangeBar float64 `json:"changeBar"`
	// Where the number comes from: "live" or "sim". Kept apart on the page.
	Source string `json:"source"`
}

// Results keeps them in one JSON file, oldest first.
type Results struct {
	Path string
	mu   sync.Mutex
}

// List returns what is kept. A file not written yet is an empty list.
func (r *Results) List() ([]Result, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.read()
}

// Add keeps one more, writing through a temporary file so a crash cannot lose
// the ones already there.
func (r *Results) Add(res Result) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	all, err := r.read()
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(append(all, res), "", "  ")
	if err != nil {
		return err
	}
	tmp := r.Path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, r.Path)
}

func (r *Results) read() ([]Result, error) {
	data, err := os.ReadFile(r.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return []Result{}, nil
	}
	if err != nil {
		return nil, err
	}
	out := []Result{}
	return out, json.Unmarshal(data, &out)
}
