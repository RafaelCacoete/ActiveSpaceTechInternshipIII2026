package telemetry

import (
	"missioncontrol/backend/hydrotest"
	"missioncontrol/backend/models/command"
	"missioncontrol/backend/models/valve/valvestate"
	"missioncontrol/backend/replay"
)

type AvailablePort struct {
	Port  string `json:"port"`
	State bool   `json:"state"`
}

type Telemetry struct {
	PacketLoss int                           `json:"packetLoss"`
	Latency    float64                       `json:"latency"`
	DataRate   int                           `json:"dataRate"`
	Status     *command.ParsedStatusResponse `json:"status"`
	// Counts cortex's STATUS answers. Telemetry keeps flowing with the last status
	// when cortex goes quiet, so this is how a page knows its readings are old,
	// on its own clock and whatever the backend's says.
	StatusSeq uint64 `json:"statusSeq"`

	// Per-board raw reports, keyed by board name. Populated only when a board
	// answers the poll itself, which on the bench it does and in flight it does
	// not -- cortex aggregates and Status above is the flight path.
	Hydras map[string]command.ParsedHydraResponse `json:"hydras,omitempty"`

	// Which board and channel cortex has each signal on, as it last said.
	// Null until cortex has answered a GetRouting -- and a cortex built before
	// routing existed never will, so null is a state the config page shows,
	// not a loading spinner.
	Routing *command.RoutingConfig `json:"routing"`

	// The ignition board's own report, polled in between cortex's polls
	// (2026-10-02). Null until it has answered once.
	Ignition *command.ParsedIgnitionResponse `json:"ignition"`
	// Whether ARX is polling ignition at all: only while the page holding
	// control is on the launch page. Not polled, Ignition is the last report
	// and goes stale on its own.
	IgnitionPolled bool `json:"ignitionPolled"`

	CommandLog     string          `json:"commandLog"`
	AvailablePorts []AvailablePort `json:"availablePorts"`
	CurrentPort    AvailablePort   `json:"currentPort"`

	// Where this page's own playhead is. Only a session fills it in; live
	// telemetry leaves it inactive, and the UI has to be able to tell the two
	// apart at a glance because every number means something different.
	Replay replay.Status `json:"replay"`
	// Whether a session is being written right now. ARX's own recording, not
	// cortex's SD card -- those are two different logs and two different
	// buttons.
	Recording bool `json:"recording"`

	// How fast each shut-in section of the N2 system is losing pressure. Filled
	// in by the hub on the live and sim streams; absent on a replay for now.
	Hydrotest *hydrotest.Report `json:"hydrotest,omitempty"`

	// The simulator's own state, on a sim tab's telemetry only (sim.Status).
	Sim any `json:"sim,omitempty"`
}

func (t *Telemetry) SetValveStatesToUnknown() {
	t.Status.HydraUF.PressurizingValve = valvestate.Unknown
	t.Status.HydraUF.VentValve = valvestate.Unknown
	t.Status.HydraLF.AbortValve = valvestate.Unknown
	t.Status.HydraLF.MainValve = valvestate.Unknown
	t.Status.HydraFS.N2O.FillValve = valvestate.Unknown
	t.Status.HydraFS.N2O.PurgeValve = valvestate.Unknown
	t.Status.HydraFS.N2.FillValve = valvestate.Unknown
	t.Status.HydraFS.N2.PurgeValve = valvestate.Unknown
	t.Status.HydraFS.QuickDC.N2OValve = valvestate.Unknown
	t.Status.HydraFS.QuickDC.N2Valve = valvestate.Unknown
}
