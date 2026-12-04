package hub

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"missioncontrol/backend/globals"
	"missioncontrol/backend/models/command"
	"missioncontrol/backend/stream"
)

// A sim tab starts its own pad, gets its telemetry tagged "sim" with the
// simulator's state on it, commands it without a password, and none of it
// touches the live link.
func TestASimTabRunsItsOwnRocket(t *testing.T) {
	drainCommands()
	dir := t.TempDir()
	wd, _ := os.Getwd()
	os.Chdir(dir)
	t.Cleanup(func() { os.Chdir(wd) })

	h, url := serve(t)
	c := dial(t, url)
	nextControl(t, c)

	send(t, c, "page", map[string]any{"path": "/fill", "mode": "sim"})
	send(t, c, "start_sim", map[string]any{"scenario": "test"})

	type simWire struct {
		Type   string `json:"type"`
		Status *struct {
			HydraUF struct {
				VentValve int `json:"ventValve"`
			} `json:"hydraUf"`
		} `json:"status"`
		Sim *struct {
			Scenario string `json:"scenario"`
			Firmware string `json:"firmware"`
		} `json:"sim"`
		Granted bool `json:"granted"`
	}

	read := func(want func(simWire) bool, what string) {
		t.Helper()
		c.SetReadDeadline(time.Now().Add(5 * time.Second))
		for {
			_, raw, err := c.ReadMessage()
			if err != nil {
				t.Fatalf("waiting for %s: %v", what, err)
			}
			var m simWire
			json.Unmarshal(raw, &m)
			if m.Type == "" && m.Status != nil {
				t.Fatal("a sim tab was sent live telemetry")
			}
			if want(m) {
				return
			}
		}
	}

	read(func(m simWire) bool { return m.Type == "control" && m.Granted }, "control of the sim")
	read(func(m simWire) bool {
		return m.Type == "sim" && m.Status != nil && m.Sim != nil && m.Sim.Scenario == "test" && m.Sim.Firmware != ""
	}, "sim telemetry with a status")

	send(t, c, "update_valve", map[string]any{"valve": 1, "override": 1}) // vent, open
	read(func(m simWire) bool { return m.Type == "sim" && m.Status != nil && m.Status.HydraUF.VentValve == 1 }, "the vent to open")

	// Nothing reached the live mission control.
	select {
	case cmd := <-liveCommands():
		t.Fatalf("the live link got %s", cmd.ToString())
	default:
	}

	// It is being recorded, as sim_*.
	logs := stream.ListLogs()
	if len(logs) == 0 || filepath.Ext(logs[0]) != ".arxlog" || logs[0][:4] != "sim_" {
		t.Fatalf("recordings: %v", logs)
	}
	_ = h
}

func liveCommands() <-chan command.ICommand { return globals.Live.Commands }
