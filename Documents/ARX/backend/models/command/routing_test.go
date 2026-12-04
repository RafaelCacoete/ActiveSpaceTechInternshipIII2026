package command

import (
	"encoding/json"
	"missioncontrol/backend/models/packet/commandid"
	"missioncontrol/backend/models/packet/communicatorid"
	"missioncontrol/backend/models/packet/payload"
	"strings"
	"testing"
)

// What the config page sends: a full table, null for anything unplugged.
const pageRouting = `{"routing":{
	"valves":[{"board":2,"channel":3},{"board":2,"channel":0},{"board":3,"channel":1},{"board":3,"channel":0},{"board":5,"channel":0},
	          {"board":5,"channel":1},{"board":4,"channel":0},{"board":4,"channel":1},{"board":5,"channel":2},{"board":null,"channel":0}],
	"pressures":[{"board":2,"channel":0},{"board":2,"channel":1},{"board":2,"channel":2},{"board":4,"channel":0},{"board":5,"channel":0},{"board":5,"channel":1},{"board":3,"channel":0},{"board":3,"channel":1}],
	"temperatures":[{"board":2,"channel":0},{"board":2,"channel":1},{"board":2,"channel":2},{"board":3,"channel":0},{"board":3,"channel":1},{"board":3,"channel":2},{"board":4,"channel":0},{"board":5,"channel":0},{"board":null,"channel":0},{"board":null,"channel":0}],
	"weights":[{"board":8,"channel":0},{"board":7,"channel":0},{"board":6,"channel":0},{"board":6,"channel":1},{"board":6,"channel":2}],
	"hydraRoles":[2,3,4,5]
}}`

func TestSetRoutingFromThePage(t *testing.T) {
	var cmd SetRoutingCommand
	if err := json.Unmarshal([]byte(pageRouting), &cmd); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Validate(); err != nil {
		t.Fatalf("rejected: %v", err)
	}

	pkt := cmd.ToPacket()
	if pkt.Header.CommandID != commandid.SetRouting || pkt.Header.TargetID != communicatorid.Cortex {
		t.Errorf("header %+v", pkt.Header)
	}
	if int(pkt.Header.PayloadSize) != payload.RoutingSize {
		t.Errorf("payload %d bytes, want %d", pkt.Header.PayloadSize, payload.RoutingSize)
	}

	// null goes out as the UNROUTED sentinel.
	w, _ := cmd.Routing.ToWire()
	if !w.Valves[9].IsUnrouted() {
		t.Errorf("N2 quick disconnect should be unrouted, got %+v", w.Valves[9])
	}
}

func TestSetRoutingRejects(t *testing.T) {
	cases := map[string]func(c *RoutingConfig){
		"a short table": func(c *RoutingConfig) { c.Valves = c.Valves[:9] },
		// A page built before PRESSURE_COPV (2026-10-01) sends six.
		"a table without the COPV": func(c *RoutingConfig) { c.Pressures = c.Pressures[:6] },
		// A page built before the main line (2026-12-01) sends seven and nine.
		"a table without Pressure Main": func(c *RoutingConfig) { c.Pressures = c.Pressures[:7] },
		"a table without T-Main":        func(c *RoutingConfig) { c.Temperatures = c.Temperatures[:9] },
		"a duplicate":                   func(c *RoutingConfig) { c.Valves[1] = c.Valves[0] },
		// A page built before the roles (2026-11-05) sends none.
		"a table without roles":  func(c *RoutingConfig) { c.HydraRoles = nil },
		"two hydras in one role": func(c *RoutingConfig) { c.HydraRoles[1] = c.HydraRoles[0] },
		"a role off the end":     func(c *RoutingConfig) { c.HydraRoles[0] = 300 },
		"the sentinel spelled as a board": func(c *RoutingConfig) {
			b := payload.Unrouted
			c.Weights[0].Board = &b
		},
	}

	for name, edit := range cases {
		t.Run(name, func(t *testing.T) {
			var cmd SetRoutingCommand
			if err := json.Unmarshal([]byte(pageRouting), &cmd); err != nil {
				t.Fatal(err)
			}
			edit(&cmd.Routing)
			if err := cmd.Validate(); err == nil {
				t.Error("accepted")
			}
		})
	}
}

// The page reads a list of numbers. A slice of a uint8 type would marshal as a
// base64 string, and the page would have no roles to show.
func TestHydraRolesReachThePageAsNumbers(t *testing.T) {
	w := payload.Routing{}
	w.HydraRoles = [communicatorid.HydraCount]communicatorid.CommunicatorID{
		communicatorid.HydraN2, communicatorid.HydraLF, communicatorid.HydraUF, communicatorid.HydraN2O,
	}

	b, err := json.Marshal(RoutingFromWire(&w))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"hydraRoles":[4,3,2,5]`) {
		t.Errorf("got %s", b)
	}
}

func TestRoutingRoundTripsThroughTheWire(t *testing.T) {
	var cmd SetRoutingCommand
	if err := json.Unmarshal([]byte(pageRouting), &cmd); err != nil {
		t.Fatal(err)
	}
	w, err := cmd.Routing.ToWire()
	if err != nil {
		t.Fatal(err)
	}

	back := RoutingFromWire(w)
	a, _ := json.Marshal(cmd.Routing)
	b, _ := json.Marshal(back)
	if string(a) != string(b) {
		t.Errorf("round trip changed it:\n%s\n%s", a, b)
	}
}
