// Package sim is ARX's simulator: a rocket, a filling station and the pad's
// boards, run in the backend for one browser tab (frontend utils/mode, /sim).
//
// The cortex in it is not a model. It is the flight firmware's own tick --
// state machine, fill loops, ox safety, routing, pressure decoding, board
// health -- compiled to WebAssembly from a committed firmware revision
// (sim/cortex/build.sh) and run here with wazero. What is simulated is
// everything around it: the physics of the tanks and the engine (plant.go),
// the hydras, lifts and navigator that answer its bus (boards.go), and
// mission control and Sparky on the ground (ground.go). ARX talks to the lot
// through a fake serial port (port.go) with its own mission control, parser
// and recorder, so a simulated mission is driven, logged and replayed exactly
// like a real one.
package sim

import (
	"context"
	_ "embed"
	"fmt"
	"strings"
	"sync"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"

	"missioncontrol/backend/models/packet"
	"missioncontrol/backend/models/packet/payload"
)

//go:embed cortex.wasm
var cortexWasm []byte

// FirmwareRev is the firmware commit the embedded cortex was built from.
//
//go:embed cortex.rev
var firmwareRev string

func FirmwareRev() string { return strings.TrimSpace(firmwareRev) }

// One runtime and one compiled module for the process; every simulator
// instantiates its own copy, with its own memory, from them.
var (
	compileOnce sync.Once
	runtime     wazero.Runtime
	compiled    wazero.CompiledModule
	compileErr  error
)

func compile(ctx context.Context) error {
	compileOnce.Do(func() {
		runtime = wazero.NewRuntime(context.Background())
		if _, err := wasi_snapshot_preview1.Instantiate(context.Background(), runtime); err != nil {
			compileErr = err
			return
		}
		compiled, compileErr = runtime.CompileModule(context.Background(), cortexWasm)
	})
	return compileErr
}

// Cortex is one simulated cortex. Not safe for concurrent use: the simulator's
// loop owns it.
type Cortex struct {
	ctx context.Context
	mod api.Module
	mem api.Memory
	in  uint32
	out uint32
	fn  map[string]api.Function
}

var exports = []string{
	"sim_in", "sim_out", "sim_rev", "sim_size", "sim_init", "sim_ground", "sim_tick",
	"sim_bus_next", "sim_bus_reply", "sim_bus_timeout", "sim_nav", "sim_nav_next",
	"sim_state", "sim_routing", "sim_pressure_spec",
}

// NewCortex instantiates a cortex, checks it speaks ARX's wire revision, and
// boots it at t_ms.
func NewCortex(tMs uint32) (*Cortex, error) {
	ctx := context.Background()
	if err := compile(ctx); err != nil {
		return nil, fmt.Errorf("compiling the cortex module: %w", err)
	}

	mod, err := runtime.InstantiateModule(ctx, compiled,
		wazero.NewModuleConfig().WithName("").WithStartFunctions("_initialize"))
	if err != nil {
		return nil, fmt.Errorf("instantiating the cortex module: %w", err)
	}

	c := &Cortex{ctx: ctx, mod: mod, mem: mod.Memory(), fn: map[string]api.Function{}}
	for _, name := range exports {
		f := mod.ExportedFunction(name)
		if f == nil {
			mod.Close(ctx)
			return nil, fmt.Errorf("cortex module has no %s", name)
		}
		c.fn[name] = f
	}
	c.in = uint32(c.call("sim_in"))
	c.out = uint32(c.call("sim_out"))

	if err := c.checkWire(); err != nil {
		mod.Close(ctx)
		return nil, err
	}

	c.call("sim_init", uint64(tMs))
	return c, nil
}

// checkWire refuses a module built from a firmware whose structs are not the
// ones ARX decodes: after a wire break the module has to be rebuilt with ARX.
func (c *Cortex) checkWire() error {
	want := []struct {
		which uint64
		name  string
		size  int
	}{
		{0, "rocket_data_t", payload.RocketDataSize},
		{2, "MAX_PACKET_SIZE", packet.MaxPacketSize},
		{3, "routing_config_t", payload.RoutingSize},
		{4, "hydra_raw_data_t", payload.HydraRawSize},
		{5, "hydra_outputs_t", hydraOutputsSize},
		{6, "navigator_data_t", payload.NavigatorDataSize},
	}
	for _, w := range want {
		if got := int(c.call("sim_size", w.which)); got != w.size {
			return fmt.Errorf("the simulator's cortex (firmware %s) has %s %d bytes, ARX %d: rebuild it with sim/cortex/build.sh",
				FirmwareRev(), w.name, got, w.size)
		}
	}
	return nil
}

func (c *Cortex) Close() { c.mod.Close(c.ctx) }

func (c *Cortex) call(name string, args ...uint64) uint64 {
	res, err := c.fn[name].Call(c.ctx, args...)
	if err != nil {
		// A trap in the firmware is a bug worth seeing, not a state to limp on in.
		panic(fmt.Sprintf("cortex %s: %v", name, err))
	}
	if len(res) == 0 {
		return 0
	}
	return res[0]
}

func (c *Cortex) put(frame []byte) uint64 {
	if len(frame) > 512 {
		frame = frame[:512]
	}
	c.mem.Write(c.in, frame)
	return uint64(len(frame))
}

func (c *Cortex) take(n uint64) []byte {
	if n == 0 {
		return nil
	}
	b, _ := c.mem.Read(c.out, uint32(n))
	return append([]byte(nil), b...)
}

// Ground hands cortex one frame from mission control, with the link quality
// the radio measured on it, and returns cortex's reply (nil for none).
func (c *Cortex) Ground(frame []byte, tMs uint32, rssiDbm, snrQdB int32) []byte {
	n := c.put(frame)
	return c.take(c.call("sim_ground", n, uint64(tMs), uint64(uint32(rssiDbm)), uint64(uint32(snrQdB))))
}

// Tick is cortex_tick: one pass of the machine with no event.
func (c *Cortex) Tick(tMs uint32) { c.call("sim_tick", uint64(tMs)) }

// BusNext is cortex's next frame on the RS485 bus.
func (c *Cortex) BusNext(tMs uint32) []byte { return c.take(c.call("sim_bus_next", uint64(tMs))) }

// BusReply hands cortex a board's reply. False if it did not parse.
func (c *Cortex) BusReply(frame []byte, tMs uint32) bool {
	n := c.put(frame)
	return c.call("sim_bus_reply", n, uint64(tMs)) != 0
}

func (c *Cortex) BusTimeout(tMs uint32) { c.call("sim_bus_timeout", uint64(tMs)) }

// Navigator hands cortex a frame off the navigator UART.
func (c *Cortex) Navigator(frame []byte, tMs uint32) bool {
	n := c.put(frame)
	return c.call("sim_nav", n, uint64(tMs)) != 0
}

// NavigatorNext is what cortex sends the navigator, if anything (a tare).
func (c *Cortex) NavigatorNext() []byte { return c.take(c.call("sim_nav_next")) }

// State is cortex's state, substate and ox-safety region.
func (c *Cortex) State() (state, substate, oxSafety uint8) {
	v := c.call("sim_state")
	return uint8(v), uint8(v >> 8), uint8(v >> 16)
}

// Routing is the table cortex runs.
func (c *Cortex) Routing() payload.Routing {
	b := c.take(c.call("sim_routing"))
	r, err := payload.DecodeRouting(b)
	if err != nil {
		panic(fmt.Sprintf("cortex routing: %v", err))
	}
	return *r
}

// PressureSpec is the transducer behind a pressure id: full scale in bar, and
// whether it is a 0.5-4.5 V live-zero unit (else 0-5 V).
func (c *Cortex) PressureSpec(id int) (fullScaleBar int, liveZero bool) {
	v := c.call("sim_pressure_spec", uint64(id))
	return int(v & 0xFFFF), (v>>16)&0xFF == 1
}
