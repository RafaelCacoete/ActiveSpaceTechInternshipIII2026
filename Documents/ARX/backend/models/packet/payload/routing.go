package payload

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"missioncontrol/backend/models/packet/communicatorid"
)

// Routing is routing_config_t: which board and channel every named signal is
// wired to. It is the payload of CMD_SET_ROUTING, and cortex answers both
// CMD_GET_ROUTING and CMD_SET_ROUTING with an ACK carrying the table it is now
// running, so a SET's ACK is also its read-back.
//
// Every array is in its firmware enum's order: valve_id_t, pressure_id_t,
// temperature_id_t, weight_id_t. See docs/routing-config.md.
type Routing struct {
	Valves       [RoutedValveCount]Route
	Pressures    [RoutedPressureCount]Route
	Temperatures [RoutedTemperatureCount]Route
	Weights      [RoutedWeightCount]Route

	// HydraRoles says which role (HYDRA_UF..HYDRA_N2O, the board every route
	// above names) the hydra at each fixed bus address plays. Index 0 is the
	// board built as hydra_1. Added 2026-11-05.
	HydraRoles [communicatorid.HydraCount]communicatorid.CommunicatorID
}

// Route is one wire_route_t: two bytes, a board_id_t and a channel whose enum
// depends on the table -- hydra_valve_id_t, hydra_sensor_id_t or
// lift_loadcell_id_t.
type Route struct {
	Board   communicatorid.CommunicatorID
	Channel uint8
}

const (
	RoutedValveCount       = 10 // VALVE_COUNT
	RoutedPressureCount    = 8  // PRESSURE_COUNT, PRESSURE_COPV appended 2026-10-01, PRESSURE_MAIN 2026-12-01
	RoutedTemperatureCount = 10 // TEMP_COUNT, TEMP_INJECTOR appended 2026-10-02, TEMP_MAIN 2026-12-01
	RoutedWeightCount      = 5  // WEIGHT_COUNT

	RouteSize   = 2
	RoutingSize = RouteSize*(RoutedValveCount+RoutedPressureCount+
		RoutedTemperatureCount+RoutedWeightCount) + communicatorid.HydraCount // 70

	// Channels per board, from hydra_valve_id_t, hydra_sensor_id_t and
	// lift_loadcell_id_t.
	HydraOutputCount = 5
	HydraSensorCount = 3
	LoadcellCount    = 3
)

// Unrouted is a signal wired to nothing. It is BOARD_COUNT, the value cortex's
// host tests already use for the purpose (UNROUTED): aggregate() gives such a
// field its NO_READING sentinel and reconcile() never drives it.
const Unrouted = communicatorid.Count

func (r *Route) IsUnrouted() bool { return r.Board == Unrouted }

func (p *Routing) ToBytes() []byte {
	var buf bytes.Buffer
	// Cannot fail: every field is a fixed-size byte.
	_ = binary.Write(&buf, binary.LittleEndian, p)
	return buf.Bytes()
}

// DecodeRouting reads a routing_config_t. It does not validate it: what cortex
// says it is running is reported as it is, and Validate is for what ARX is
// about to send.
func DecodeRouting(b []byte) (*Routing, error) {
	if len(b) < RoutingSize {
		return nil, fmt.Errorf("routing: got %d bytes, want %d", len(b), RoutingSize)
	}

	r := &Routing{}
	if err := binary.Read(bytes.NewReader(b[:RoutingSize]), binary.LittleEndian, r); err != nil {
		return nil, err
	}
	return r, nil
}

// Validate is routes_valid, sensors_valid and lifts_valid in one, with one
// change the firmware needs too: an unrouted signal is allowed. A board with
// nothing plugged into a slot is normal, and a table that must name a channel
// for every signal forces the operator to lie about the wiring.
//
// Pressures and temperatures are separate inputs on a hydra (pressure_n and
// temperature_n are different fields of hydra_raw_data_t), so a pressure and a
// temperature may share a channel number on one board; two pressures may not.
func (p *Routing) Validate() error {
	check := func(table string, routes []Route, boardOK func(communicatorid.CommunicatorID) bool, channels uint8) error {
		for i, r := range routes {
			if r.IsUnrouted() {
				continue
			}
			if !boardOK(r.Board) {
				return fmt.Errorf("%s %d: %s cannot carry it", table, i, r.Board)
			}
			if r.Channel >= channels {
				return fmt.Errorf("%s %d: channel %d out of range", table, i, r.Channel)
			}
			for j := i + 1; j < len(routes); j++ {
				if routes[j] == r {
					return fmt.Errorf("%s %d and %d are both on %s channel %d", table, i, j, r.Board, r.Channel)
				}
			}
		}
		return nil
	}

	isHydra := communicatorid.CommunicatorID.IsHydra
	isLift := communicatorid.CommunicatorID.IsLift

	if err := check("valve", p.Valves[:], isHydra, HydraOutputCount); err != nil {
		return err
	}
	if err := check("pressure", p.Pressures[:], isHydra, HydraSensorCount); err != nil {
		return err
	}
	if err := check("temperature", p.Temperatures[:], isHydra, HydraSensorCount); err != nil {
		return err
	}
	if err := check("weight", p.Weights[:], isLift, LoadcellCount); err != nil {
		return err
	}

	// Four roles over four hydras: each played exactly once.
	for i, role := range p.HydraRoles {
		if !role.IsHydra() {
			return fmt.Errorf("hydra %d: %s is not a hydra role", i+1, role)
		}
		for j := i + 1; j < len(p.HydraRoles); j++ {
			if p.HydraRoles[j] == role {
				return fmt.Errorf("hydras %d and %d are both %s", i+1, j+1, role)
			}
		}
	}
	return nil
}
