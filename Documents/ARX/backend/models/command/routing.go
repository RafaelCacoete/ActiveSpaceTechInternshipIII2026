package command

import (
	"fmt"
	"missioncontrol/backend/models/packet"
	"missioncontrol/backend/models/packet/commandid"
	"missioncontrol/backend/models/packet/communicatorid"
	"missioncontrol/backend/models/packet/payload"
)

// RoutingConfig is the routing table as the config page sees it: one entry
// per named signal, in firmware enum order, with a null board for a signal
// wired to nothing.
//
// Slices rather than arrays so a short list from the page is an error and not
// silently padded: a zero RouteJSON is an unrouted signal, so padding would
// unplug the main valve without anyone having asked.
type RoutingConfig struct {
	Valves       []RouteJSON `json:"valves"`
	Pressures    []RouteJSON `json:"pressures"`
	Temperatures []RouteJSON `json:"temperatures"`
	Weights      []RouteJSON `json:"weights"`

	// HydraRoles: the role each hydra plays, as a board id, by fixed ID -- index
	// 0 is Hydra 1. Ints, not CommunicatorID: a slice of a uint8 type would go to
	// the page as a base64 string.
	HydraRoles []int `json:"hydraRoles"`
}

type RouteJSON struct {
	Board   *communicatorid.CommunicatorID `json:"board"` // null: unrouted
	Channel uint8                          `json:"channel"`
}

func routeToJSON(r payload.Route) RouteJSON {
	if r.IsUnrouted() {
		return RouteJSON{Board: nil, Channel: 0}
	}
	b := r.Board
	return RouteJSON{Board: &b, Channel: r.Channel}
}

func routeFromJSON(r RouteJSON) payload.Route {
	if r.Board == nil {
		return payload.Route{Board: payload.Unrouted}
	}
	return payload.Route{Board: *r.Board, Channel: r.Channel}
}

// RoutingFromWire is the only place that turns a routing_config_t into the
// page's shape.
func RoutingFromWire(w *payload.Routing) RoutingConfig {
	conv := func(in []payload.Route) []RouteJSON {
		out := make([]RouteJSON, len(in))
		for i, r := range in {
			out[i] = routeToJSON(r)
		}
		return out
	}

	roles := make([]int, len(w.HydraRoles))
	for i, r := range w.HydraRoles {
		roles[i] = int(r)
	}

	return RoutingConfig{
		Valves:       conv(w.Valves[:]),
		Pressures:    conv(w.Pressures[:]),
		Temperatures: conv(w.Temperatures[:]),
		Weights:      conv(w.Weights[:]),
		HydraRoles:   roles,
	}
}

// ToWire is the inverse, and refuses a table of the wrong shape.
func (c *RoutingConfig) ToWire() (*payload.Routing, error) {
	w := &payload.Routing{}

	fill := func(name string, dst []payload.Route, src []RouteJSON) error {
		if len(src) != len(dst) {
			return fmt.Errorf("%s: got %d entries, want %d", name, len(src), len(dst))
		}
		for i, r := range src {
			if r.Board != nil && *r.Board == payload.Unrouted {
				// Spelled null on this side; the sentinel is a wire detail.
				return fmt.Errorf("%s %d: board %d is not a board", name, i, *r.Board)
			}
			dst[i] = routeFromJSON(r)
		}
		return nil
	}

	if err := fill("valves", w.Valves[:], c.Valves); err != nil {
		return nil, err
	}
	if err := fill("pressures", w.Pressures[:], c.Pressures); err != nil {
		return nil, err
	}
	if err := fill("temperatures", w.Temperatures[:], c.Temperatures); err != nil {
		return nil, err
	}
	if err := fill("weights", w.Weights[:], c.Weights); err != nil {
		return nil, err
	}

	if len(c.HydraRoles) != len(w.HydraRoles) {
		return nil, fmt.Errorf("hydra roles: got %d entries, want %d", len(c.HydraRoles), len(w.HydraRoles))
	}
	for i, r := range c.HydraRoles {
		if r < 0 || r >= int(communicatorid.Count) {
			return nil, fmt.Errorf("hydra %d: role %d is not a board", i+1, r)
		}
		w.HydraRoles[i] = communicatorid.CommunicatorID(r)
	}

	return w, w.Validate()
}

// routingRetries is how often a routing command is re-sent before ARX gives up
// on it. Every other command is retried forever, which is right for a valve
// but wrong here: a cortex built before routing existed drops the frame
// unanswered, and retrying it forever would stop the STATUS poll for good.
const routingRetries = 3

// GetRoutingCommand asks cortex which board and channel each signal is on.
type GetRoutingCommand struct{ RemoteCommand }

func (c *GetRoutingCommand) ToString() string { return "Get routing" }
func (c *GetRoutingCommand) MaxRetries() int  { return routingRetries }
func (c *GetRoutingCommand) ToPacket() packet.Packet {
	return packet.NewEmpty(communicatorid.MissionControl, communicatorid.Cortex, commandid.GetRouting)
}

// SetRoutingCommand replaces cortex's routing tables whole. Whole, not one
// entry at a time: swapping two valves is two edits, and the table in between
// has both on one channel, which cortex must refuse.
//
// Cortex refuses it outside IDLE (a NACK), so a valve cannot be re-pointed
// under a running fill. The page enforces the same thing, but the rocket is
// the one that decides.
type SetRoutingCommand struct {
	RemoteCommand
	Routing RoutingConfig `json:"routing"`
}

func (c *SetRoutingCommand) ToString() string { return "Set routing" }
func (c *SetRoutingCommand) MaxRetries() int  { return routingRetries }

func (c *SetRoutingCommand) Validate() error {
	_, err := c.Routing.ToWire()
	return err
}

func (c *SetRoutingCommand) ToPacket() packet.Packet {
	w, err := c.Routing.ToWire()
	if err != nil {
		// Validate ran at the websocket boundary, so this is a programming
		// error; an empty frame of the right command is refused by cortex's
		// payload_size check rather than applied.
		return packet.NewEmpty(communicatorid.MissionControl, communicatorid.Cortex, commandid.SetRouting)
	}
	return packet.New(communicatorid.MissionControl, communicatorid.Cortex, commandid.SetRouting, w)
}

// ParsedRoutingResponse is cortex's answer to either routing command: the
// table it is running now.
type ParsedRoutingResponse struct {
	Cmd     commandid.CommandID
	Routing RoutingConfig
}

func (ParsedRoutingResponse) IsResponse() {}
