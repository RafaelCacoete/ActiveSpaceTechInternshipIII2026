package payload

import (
	"encoding/hex"
	"missioncontrol/backend/models/packet/commandid"
	"missioncontrol/backend/models/packet/communicatorid"
	"strings"
	"testing"
)

// cortexDefaults is DEFAULT_ROUTES, DEFAULT_SENSORS and DEFAULT_LIFTS as of
// 2026-10-01 (src/cortex/src/reconciler.cpp, aggregator.cpp): PRESSURE_COPV
// added on HYDRA_LF input 1. 2026-12-01: PRESSURE_MAIN on HYDRA_LF input 2,
// TEMP_MAIN unrouted.
func cortexDefaults() Routing {
	const (
		uf  = communicatorid.HydraUF
		lf  = communicatorid.HydraLF
		n2  = communicatorid.HydraN2
		n2o = communicatorid.HydraN2O
	)
	return Routing{
		Valves: [RoutedValveCount]Route{
			{uf, 3}, {uf, 0}, {lf, 1}, {lf, 0}, {n2o, 0},
			{n2o, 1}, {n2, 0}, {n2, 1}, {n2o, 2}, {n2, 3},
		},
		Pressures: [RoutedPressureCount]Route{
			{uf, 0}, {uf, 1}, {uf, 2}, {n2, 0}, {n2o, 0}, {n2o, 1}, {lf, 0},
			{lf, 1}, // PRESSURE_MAIN, the main valve -> injector cross
		},
		Temperatures: [RoutedTemperatureCount]Route{
			{uf, 0}, {uf, 1}, {uf, 2}, {lf, 0}, {lf, 1}, {lf, 2}, {n2, 0}, {n2o, 0},
			{Unrouted, 0}, // TEMP_INJECTOR, unrouted until the config page places it
			{Unrouted, 0}, // TEMP_MAIN, likewise: no rocket hydra thermocouple input is free
		},
		Weights: [RoutedWeightCount]Route{
			{communicatorid.LiftTank, 0}, {communicatorid.LiftBottle, 0},
			{communicatorid.LiftThrust, 0}, {communicatorid.LiftThrust, 1}, {communicatorid.LiftThrust, 2},
		},
		HydraRoles: [communicatorid.HydraCount]communicatorid.CommunicatorID{uf, lf, n2, n2o},
	}
}

// The defaults as the firmware's routing_to_wire() writes them (2026-12-01).
// The full frames, from encode_packet(), are in parser/parser_test.go.
const defaultsHex = "" +
	"0203" + "0200" + "0301" + "0300" + "0500" + "0501" + "0400" + "0401" + "0502" + "0403" + // valves
	"0200" + "0201" + "0202" + "0400" + "0500" + "0501" + "0300" + "0301" + // pressures
	"0200" + "0201" + "0202" + "0300" + "0301" + "0302" + "0400" + "0500" + "0c00" + "0c00" + // temperatures
	"0800" + "0700" + "0600" + "0601" + "0602" + // weights
	"02030405" // hydra roles

func TestRoutingLayout(t *testing.T) {
	r := cortexDefaults()
	got := r.ToBytes()

	if len(got) != RoutingSize || RoutingSize != 70 {
		t.Fatalf("encoded %d bytes, RoutingSize %d, want 70", len(got), RoutingSize)
	}
	if hex.EncodeToString(got) != defaultsHex {
		t.Errorf("got  %x\nwant %s", got, defaultsHex)
	}

	back, err := DecodeRouting(got)
	if err != nil {
		t.Fatal(err)
	}
	if *back != r {
		t.Errorf("round trip changed the table: %+v", back)
	}
}

func TestCortexDefaultsAreValid(t *testing.T) {
	r := cortexDefaults()
	if err := r.Validate(); err != nil {
		t.Errorf("DEFAULT_* tables rejected: %v", err)
	}
}

func TestRoutingValidate(t *testing.T) {
	cases := []struct {
		name  string
		edit  func(r *Routing)
		wants string // substring of the error, "" for valid
	}{
		{"unrouted valve is fine", func(r *Routing) { r.Valves[0] = Route{Board: Unrouted} }, ""},
		{"unrouted weight is fine", func(r *Routing) { r.Weights[4] = Route{Board: Unrouted, Channel: 9} }, ""},
		{"pressure and temperature share an input number", func(r *Routing) {
			r.Pressures[0] = Route{communicatorid.HydraLF, 2}
		}, ""},
		{"two hydras swap roles", func(r *Routing) {
			r.HydraRoles[0], r.HydraRoles[2] = r.HydraRoles[2], r.HydraRoles[0]
		}, ""},
		{"two hydras in one role", func(r *Routing) { r.HydraRoles[1] = r.HydraRoles[0] }, "are both"},
		{"a hydra in a lift's role", func(r *Routing) { r.HydraRoles[0] = communicatorid.LiftTank }, "not a hydra role"},
		{"a hydra with no role", func(r *Routing) { r.HydraRoles[0] = Unrouted }, "not a hydra role"},
		{"two valves on one output", func(r *Routing) { r.Valves[1] = r.Valves[0] }, "both on"},
		{"two pressures on one input", func(r *Routing) { r.Pressures[5] = r.Pressures[0] }, "both on"},
		{"valve on a lift", func(r *Routing) { r.Valves[3] = Route{communicatorid.LiftTank, 0} }, "cannot carry"},
		{"weight on a hydra", func(r *Routing) { r.Weights[0] = Route{communicatorid.HydraUF, 0} }, "cannot carry"},
		{"valve on cortex", func(r *Routing) { r.Valves[3] = Route{communicatorid.Cortex, 0} }, "cannot carry"},
		{"servo 2 exists", func(r *Routing) { r.Valves[0] = Route{communicatorid.HydraUF, 4} }, ""},
		{"no sixth output", func(r *Routing) { r.Valves[0] = Route{communicatorid.HydraUF, 5} }, "out of range"},
		{"no fourth sensor", func(r *Routing) { r.Temperatures[7] = Route{communicatorid.HydraN2O, 3} }, "out of range"},
		{"no fourth loadcell", func(r *Routing) { r.Weights[0] = Route{communicatorid.LiftTank, 3} }, "out of range"},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := cortexDefaults()
			c.edit(&r)
			err := r.Validate()

			switch {
			case c.wants == "" && err != nil:
				t.Errorf("rejected: %v", err)
			case c.wants != "" && err == nil:
				t.Errorf("accepted, want an error containing %q", c.wants)
			case c.wants != "" && !strings.Contains(err.Error(), c.wants):
				t.Errorf("error %q, want one containing %q", err, c.wants)
			}
		})
	}
}

func TestDecodeRoutingAck(t *testing.T) {
	r := cortexDefaults()
	body := append([]byte{byte(commandid.GetRouting)}, r.ToBytes()...)

	ack, err := DecodeAck(communicatorid.Cortex, body)
	if err != nil {
		t.Fatal(err)
	}
	if ack.Routing == nil || *ack.Routing != r {
		t.Fatalf("routing not decoded: %+v", ack)
	}
	if ack.Rocket != nil {
		t.Error("a routing ack also decoded as rocket data")
	}

	// A SET is acknowledged with the same body.
	body[0] = byte(commandid.SetRouting)
	if ack, err := DecodeAck(communicatorid.Cortex, body); err != nil || ack.Routing == nil {
		t.Errorf("set-routing ack: %v, %+v", err, ack)
	}

	if _, err := DecodeAck(communicatorid.Cortex, body[:30]); err == nil {
		t.Error("a short routing ack was accepted")
	}
	if _, err := DecodeAck(communicatorid.HydraUF, body); err == nil {
		t.Error("a routing ack from a hydra was accepted")
	}
}
