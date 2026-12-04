# ARX (Alex's fork)

Ground software for INVICTUS II: a Go backend that talks to mission control over USB
serial using the firmware's `lib/comms` wire format, and a React/Vite frontend.
The firmware is `../INV2_Firmware`; its `CLAUDE.md` is the record for the protocol and the
boards. This file is the record for ARX.

## Running it on this machine

Docker here is **Docker Engine** (context `default`, since 2026-10-03), not Docker Desktop.
Engine runs containers on the host kernel, so `backend-dev` (privileged, `/dev:/dev`) sees
`/dev/ttyACM*` and `make up` runs the whole stack in compose, in the foreground. Docker
Desktop put every container in a VM that never sees the serial port and cost a constant
12-thread `qemu`; the `Makefile` still falls back to a native backend if its context is
selected again. Grafana is gone (2026-09-27, see "Charts").

`make up` passes `--build -V` (2026-10-13): the dev images install the dependencies at build
time, and the frontend's `node_modules` is an anonymous volume that kept the old image's copy
across rebuilds. **After a dependency change, also rebuild the hook's image**
(`docker compose --profile dev build frontend-test`): the pre-push hook runs in it, and a stale
one failed the push on uPlot's types.

For people who are not developers the README has the start: `run.cmd` (Windows), `run.command`
(macOS), `sh run.sh` (Linux), each needing only Docker. `run.sh` is `run.ps1` for macOS/Linux:
Docker builds the backend for the host (built as the container's root, because the shared
`arx-gomod` cache volume is root's, then `chown`ed back) and it runs on the host, where it can
open USB; the page runs in `frontend-dev`. `compose.yml` maps `host.docker.internal` to
`host-gateway`, which Linux Docker Engine does not define. `.gitattributes` keeps `*.sh` and
`*.command` LF. Tested on Linux; macOS and Windows starts not yet tried on a real machine.

Remotes: `origin` is the fork (`AlexSMFerreira/ARX_forkalex`), `upstream` the team's
`PortoSpaceTeamNI/ARX`. Both `main`s carry the same history (fast-forwards from the fork).

With nothing plugged in the backend starts in IDLE ("No valid device responded to status
probe") and logs "Sending Status command / Retrying command" a few times a second until
mission control appears. That is the poll, not a fault. Containers write root-owned files
into the bind mounts. Running both natively still works:

```bash
cd backend && /usr/local/go/bin/go run .
cd frontend && BACKEND_URL=http://localhost:8080 npm run dev      # http://localhost:3000
```

Checks that actually check something:

```bash
cd backend  && /usr/local/go/bin/go vet ./... && /usr/local/go/bin/go test ./...
cd frontend && npx biome check src && npx tsc --noEmit -p tsconfig.app.json && npx vitest run
```

**`npx tsc --noEmit -p .` checks nothing** — the root `tsconfig.json` is `files: []` with
project references, so it exits 0 whatever the code says. Use `-p tsconfig.app.json`.
`npx biome check --write` reformats; a string patch against TSX after biome has run will
silently miss, so rewrite a file whole rather than patching it twice. `vite build` fails on a
root-owned `dist/` left by Docker; irrelevant to dev.

**When ARX "will not start", check 8080 first.** An orphaned backend holding the port is the
usual cause, and `make up` starts the containers before the backend, so you get a
half-started stack and an error that does not name the real problem. `ss -ltnp | grep 8080`.
Piping `go run .` into something like `head` orphans the compiled child when the pipe
closes — the parent dies, the binary keeps the port.

## Offline (2026-10-20)

ARX must work at the launch site with no internet. What used to need it, and what now does:

- **Font**: Geist Sans is `@fontsource/geist-sans`, imported in `main.tsx` (Space Mono, the
  old UI's, was a Google Fonts `@import` until 2026-10-20; since 2026-11-09 it is
  `@fontsource/space-mono` again, for the splash only).
- **Map tiles**: the page asks `GET /api/tiles/{z}/{x}/{y}.png` (`backend/tiles`), which
  serves `backend/tiles/` (gitignored; `ARX_TILES` overrides) and on a miss fetches from
  tile.openstreetmap.org and keeps it. Offline miss = 404 = blank square.
  `make map-tiles LAT= LON= [RADIUS=km] [ZOOM=10-17]` (`cmd/tiles`) fills one site; it refuses
  more than 2000 tiles because OSM's tile policy forbids bulk downloads (2 km at 10-17 is a
  few hundred).
- **Starting**: `make up`, `run.sh`, `run.ps1` build first and, if the build fails, start the
  images/binary built last time. A build only works offline when every `FROM` image is in
  the local store (BuildKit then resolves it locally: "load metadata … 0.0s"); node 25.2.1
  was not, only in the build cache. **`make offline`** pulls the base images, builds the dev
  and hook images and downloads the Go modules (host and the `arx-gomod` volume). Done on the
  bench PC 2026-10-20.
- Still online-only: `make sim-wasm` (wasi-sdk image). The drei `useGLTF` Draco decoder comes from a CDN only
  for a Draco-compressed model; `rocket.glb` is not one.

Checked with headless Chrome and `--host-resolver-rules="MAP * ~NOTFOUND, EXCLUDE
localhost"` plus `--log-net-log`: the old /filling, /launch, /recovery made no outside request
(Chrome's own google.com/googleapis housekeeping aside). Not re-checked on the new console.

## Protocol layer (2026-09-14)

`backend/parser`, `backend/models/packet/payload` speak `lib/comms` exactly: version byte,
header CRC and packet CRC (CRC-16 poly 0xD175, little-endian), `packet_init`-compatible
headers, payload structs laid out as the firmware's packed structs. It is tested against
golden frames produced by the firmware's own `encode_packet` (`parser_test.go`), not against
its own encoder — that is what catches a cross-implementation disagreement.

- `valves_t` bit order is not `valve_id_t` order; go through the named bit constants in
  `payload/response.go`.
- An ACK's payload shape is chosen by sender: cortex sends `rocket_data_t`, a hydra
  `hydra_raw_data_t`, a lift `lift_raw_data_t`.
- Wire units are centi-bar, deci-degC, decagrams. `bar()`, `degC()`, `kg16()/kg32()` in
  `models/command/status.go` are the only conversions.
- `HeartbeatInterval` is **50 ms (20 Hz, since 2026-10-02)** and `CommandTimeout` 300 ms
  (`globals`): ARX polls STATUS with one command outstanding. Measured RTT through MC is 36 ms
  and polls queue at ~28 Hz, so 50 ms is the reasonable ceiling (firmware CLAUDE.md). The
  timeout ticker runs at the heartbeat, not at `CommandTimeout`. `MAX_SAMPLES` is 12000 so the
  history is still ~10 minutes. Cortex only ever answers, so nothing collides on the
  half-duplex air link. Do not raise the interval past 1.5 s without changing cortex's
  `DOWNLINK_PERIOD_MS`.

## Fire (2026-10-02)

FIRE is answered twice. Mission control no longer forwards ARX's `CMD_FIRE` to cortex: it
asks ignition first, and only on ignition's ACK sends FIRE to cortex (firmware CLAUDE.md,
*The fire handshake*). ARX hears both answers, and `handleFireAnswer` in
`missioncontrol/missioncontrol.go` keeps the FIRE outstanding until cortex's:

- Ignition ACK → still outstanding, log "Ignition primed". **No STATUS poll and no queued
  command goes out until cortex answers**: `Heartbeat` skips while a command is outstanding,
  and `HandleResponse` now drains the queue only once nothing is.
- Ignition NACK → done, "[ERR] … arm key". Cortex ACK → done. Cortex NACK → done, "[ERR] …
  only fires from Armed".
- `FireCommand` waits `FireTimeout` (1 s, via the new optional `Timeouter`) instead of
  `CommandTimeout`, and is **never re-sent** (`MaxRetries` 0). A second FIRE is the operator's.
- `ParsedNackResponse` now carries `Sender`, like the ACK. Golden frames
  `ack_/nack_ignition_fire` and `ack_/nack_cortex_fire` come from the firmware's
  `encode_packet`.

Cortex's ACK of FIRE is what ignition lights the e-match on, and cortex gives it only from
Armed. An older cortex ACKs FIRE in any state: do not fire against one.

## Link (2026-10-02)

**`status.link`** `{rssiDbm, snrDb}`: the ground link as cortex hears it, from
`ground_rssi_dbm` / `ground_snr_qdb` appended to `rocket_data_t` (-128 = no reading → null).
`RocketDataSize` 127, `MaxPayloadSize` 128, `MaxPacketSize` 138; `ack_cortex_rocket`
regenerated (-91 dBm, 6.5 dB) and the demo rebuilt with a free-space link model. Sensors shows
it under Cortex; Arm & Fire shows Sparky (the ignition board, `sparky.zip`).

## Ignition report (2026-10-02)

The ignition board answers a STATUS of its own (`IgnitionStatusCommand`, MC → Ignition).
`Heartbeat` polls it instead of cortex every `IgnitionPollLive` (10) beats while it answers,
every `IgnitionPollQuiet` (40) while it does not, so a board that is off costs cortex one poll
in forty. The poll gives up after `IgnitionTimeout` (150 ms), is never re-sent and logs
nothing. `telemetry.ignition` is `{key, primed, fired, rssiDbm, snrDb, uptimeS, vsysV,
mcuTempC, live, ageS}` (null until it answers once; `live` = heard within `IgnitionStale`,
2 s); Arm & Fire shows it. Golden frames
`status_mc_to_ignition` and `ack_ignition_status` come from the firmware's `encode_packet`.

**Polled only from Arm & Fire and Flight (2026-10-04, routes since 2026-11-07).** Each page sends
`{type:"page", data:{path}}` on every route change and every connect (`reportPage`, `App.tsx`).
The hub polls ignition only while the page *holding control* is on `/arm` or `/flight`
(`hub.ArmPage`, `hub.FlightPage`, `watchesIgnition`): unlocking, releasing,
changing route or closing the page re-decides it and, on a change, sends mission control the
internal `IgnitionPollCommand` (local, not in `CommandRegistry`). Off by default. Not polled,
`telemetry.ignitionPolled` is false and the last report goes stale on its own. FIRE is unaffected — MC asks ignition itself.

## Telemetry JSON (2026-09-17)

`ParsedStatusResponse` in `models/command/status.go` is the frontend contract, organised by
board (`hydraUf`, `hydraLf`, `hydraFs`, `liftFs`, `liftR`, …) while `rocket_data_t` is
organised by function; `statusFromRocketData` is the one place that knows the mapping.

**A reading the board does not have is `null`, never a number.** The wire sentinels are
`PRESSURE_NO_READING = UINT16_MAX` and `TEMP_NO_READING = INT16_MIN` (both in `comms.h`
since 2026-09-22; the hydra's `HYDRA_TEMP_NO_READING` is now an alias of the second, because
cortex writes it too); `Reading` is
`*float64` and `bar()`/`degC()` return nil for them (`reading_test.go`). Before this the UI
showed −3276.8 °C and 655.35 bar. A chart draws a
null as a gap. The frontend type is `Reading = number | null`, rendered through
`Readout` (or `fmtReading()` on the debug page) as "—".

Pressure fields, after the P&IDs (`../INV2_Firmware/docs/rocket_pid.jpeg`,
`hydraulic_pid.jpeg`):

| JSON | wire | P&ID |
|---|---|---|
| `hydraUf.regOutPressure` | `reg_out_pressure` | PI-UF: N2 line below the regulator, above the pressurizing valve. **Not the tank** (2026-10-22); PI-LF is the tank's only transducer |
| `hydraLf.tankBottomPressure` | `tank_bottom_pressure` | PI-LF, main tank bottom |
| `hydraLf.chamberPressure` | `chamber_pressure` | PI-CC |
| `hydraFs.n2.pressure` | `n2_pressure` | P1 N2, ground N2 line |
| `hydraFs.n2o.pressure` | `n2o_pressure` | P2 N2O, ground N2O line |
| `hydraFs.quickDc.pressure` | `qd_pressure` | P2 N2, quick-disconnect circuit |

`hydraFs.n2o.temperature` (T2 N2O, `n2o_temp`) is the N2O line's thermocouple.
`hydraFs.n2.temperature` (`n2_temp`) is on the wire and in the JSON, but **the N2 line has no
temperature sensor** (Alex, 2026-11-07), so no page shows it.
| `hydraUf.copvPressure` | `copv_pressure` | the rocket's N2 (pressurizing) tank |
| `hydraLf.mainPressure` | `main_pressure` | "Pressure Main", the cross between the main valve and the injector |
| `hydraLf.mainTemperature` | `main_temp` | "T-Main", the thermocouple on that cross |

**2026-10-01: wire break.** `copv_pressure` was appended to `pressures_t` and
`n2o_qd_pressure` renamed `n2o_pressure`. `RocketDataSize` is 123, `MaxPayloadSize` 124,
`MaxPacketSize` 134, `RoutingSize` 60 (`PRESSURE_COPV` is the seventh pressure route, default
`HYDRA_LF` input 1). The golden frames `ack_cortex_rocket`, `setrouting_defaults` and
`ack_cortex_getrouting` were regenerated from the firmware's `encode_packet`. Recordings
made before this cannot be replayed, and the demo was rebuilt with `go run ./cmd/demolog`.
A hydra's own pressures (`HydraRaw.Pressure1..3`, the bench's direct report) are now
**ADS1115 counts, not centi-bar**: cortex decodes per signal, because only it knows which
transducer is on an input. `ParsedHydraResponse.pressureCounts` carries them raw.

**2026-10-02: wire break again** for the injector thermocouple, which launches the motor
(cortex opens the main valve when it reaches 300 °C or on its ignition timer, whichever is
first). `injector_temp` was appended to `temperatures_t` and `TEMP_INJECTOR` to the routes:
`RocketDataSize` 125, `MaxPayloadSize` 126, `MaxPacketSize` 136, `RoutingSize` 62. JSON
`hydraLf.injectorTemperature`, shown on the chamber card, on the debug page and on the
Arm/Fire panel. Its default route is **unrouted** (`0c00` on the wire), so it reads null until the config page
places it. Golden frames `ack_cortex_rocket` (injector 321.0 °C), `setrouting_defaults` and
`ack_cortex_getrouting` were regenerated from the firmware's `encode_packet`. The demo was
rebuilt, with the injector following the chamber at 0.6×. Older recordings do not replay.

**2026-12-01: wire break** for the main line, a cross between the main valve and the
injector with a 0-5 V / 100 bar transducer (Pressure Main) and a thermocouple (T-Main).
Both are telemetry only: cortex's automatic processes do not read them.
- **Firmware:** `main_pressure` was appended to `pressures_t` and `main_temp` to
  `temperatures_t`.
- **Sizes:** `RocketDataSize` 132, `MaxPayloadSize` 133, `MaxPacketSize` 143, `RoutingSize` 70.
- **Default routes:** Pressure Main on `HYDRA_LF` input 2 (`0301`); T-Main unrouted (`0c00`).
- **Where they show:** JSON `hydraLf.mainPressure` / `hydraLf.mainTemperature`, the Sensors
  page, the Arm/Fire stats, the analysis channels `mainPressure` / `mainTemp` (the Main
  valve's event map looks at both), the CSV import, and the /config and fault-picker names.
- **Chamber:** the firmware now decodes it as 0-5 V too.
- **Simulator:** the plant puts the cross at the injector's share of the drop across main
  valve + feed + injector. It reads the chamber with Main shut and is chilled by the N2O while
  it flows.
- **Wasm:** `backend/sim/cortex.wasm` was compiled from the firmware *working tree*,
  `cortex.rev` `60da5d8+main-line`. The downloaded firmware has no git, so `build.sh` could not
  `git archive` it. Rebuild with `make sim-wasm` once the change is committed.
- **Tests and demo:** golden frames `ack_cortex_rocket` (main 43.21 bar, -5.5 °C),
  `setrouting_defaults` and `ack_cortex_getrouting` were regenerated from the firmware's
  `encode_packet`. The demo was rebuilt. Older recordings do not replay.

`hydraFs.n2o.pressure` used to carry the tank *bottom* tap as a stand-in for a bottle
sensor that does not exist; `n2o_qd_pressure` was never mapped. Both fixed 2026-09-17.

## Board health (2026-09-22)

`rocket_data_t` grew `board_health_t` — four bytes, one per hydra in `HYDRA_ID` order,
deciseconds since that board last answered cortex's poll. This closed the staleness open
item: cortex now writes the `NO_READING` sentinels over the readings of a board quiet for
`BOARD_STALE_DS` (5 ds), so a dead board's numbers go to `null` instead of freezing.

**The struct got 4 bytes longer, and three constants moved with it**: `RocketDataSize`
48 → 52, `MaxPayloadSize` 49 → 53, `MaxPacketSize` 59 → 63. The parser rejects a declared
payload above `MaxPayloadSize`, so a stale value there refuses every STATUS ACK outright —
that is the failure mode, not a short read. Sizes are asserted in `packet_test.go` against
firmware `sizeof()`, and the `ack_cortex_rocket` golden frame was regenerated.
**Recordings made before this cannot be replayed**: the frames are four bytes short and the
parser rejects them. Rebuild the demo with `go run ./cmd/demolog`.

`status.boards` is the JSON: `{board, ageS, saturated, live}` per hydra. Three states, not
two — `ageS: null` is `BOARD_AGE_NEVER`, a board that has not answered once since cortex
booted (a wiring fault), and `saturated` means the age is a floor because the byte tops out
at 25.4 s. `live` repeats cortex's own `board_is_live` comparison rather than inventing a
threshold, so the dashes on the page and the chip always have the same cause.
The console names only a board that is not answering (`BoardRow` in `pages/console/parts.tsx`);
Sensors lists all of them.

Lift boards are polled and cortex tracks `lift_ever_heard`, but **no lift age is on the
wire**, so a weight still has no sentinel and no `boards` entry — it reads 0 whether the
cell is empty or the board is gone.

**Valves get the same treatment through a second `valves_t`.** A valve bit is one bit wide
and cannot hold a sentinel the way a pressure holds `PRESSURE_NO_READING`, and cortex's
`collect_valves` writes `VALVE_CLOSED` for a valve it cannot reach — so a hydra that went
quiet left its vent reading "closed" on the ground, which is the one thing nobody may infer
from silence. `rocket_data_t.valves_known` is a parallel mask in the same bit order:
`health_apply_valves` (cortex) sets a bit only when that valve's route is a hydra AND that
hydra is live, and `statusFromRocketData` maps a cleared bit to `ValveState.Unknown`. The
mask never edits the state bits, so a consumer that ignores it sees what it always saw.
This took `rocket_data_t` to 54, `MaxPayloadSize` to 55 and `MaxPacketSize` to 65
(2026-09-22), and the golden frame was regenerated again — it now clears vent and N2 fill
so the mask cannot pass as all-ones.

## Valve names and the P&IDs

The old filling page (2026-09-17 to 2026-11-07) is gone; the console's `StationDiagram` replaced
it. Kept from it: labels are the firmware names only ("Vent", "N2 Fill", …), and the assumed
pairing with the P&ID tags (`../INV2_Firmware/docs/rocket_pid.jpeg`, `hydraulic_pid.jpeg`) is
Vent=VSV-1, Pressurizing=VSRV-1, Abort=VSA-1, Main=VSRM-1, N2 Fill=VSV1, N2 Purge=VSV2,
N2O Fill=VSL3, N2O Purge=VSL4, N2 disconnect=VSL1, N2O disconnect=VSL2. Passive hardware (hand
valves, check valves, regulator, burst disk, relief valves) is not drawn. A click sends the
opposite of what is shown; right-click sends Auto.

## Modes: one world per tab (2026-10-12)

**Superseding the in-page replay described under "Operators and control" below.** A tab is
exactly one of live, replay or simulator, chosen from its URL prefix at boot
(`frontend/src/utils/mode.ts`): `/fill` live, `/replay/fill?file=NAME&t=SECONDS`,
`/sim/fill`. Every page exists in every mode; routes are mounted under `BASE` in `App.tsx`,
and links are client-side `Link`s that keep the prefix (`inMode`), so the socket — and
a replay's place — lives as long as the tab.

- **The store holds one view**, this tab's stream. `replayView` is gone. `webSocketManager`
  keeps a frame only if `frameBelongs(MODE, msg.type)`: untyped = live, `replay`, `sim`.
  `useTelemetry`/`useHistory`/`useCommandLog` read the one view; the `TelemetrySource`
  context survives only for what must behave differently (a diagram valve under `replay` is inert).
- **The page message carries the mode** (`{path, mode}`). The hub sends live telemetry only to
  live tabs (`client.live()`) and refuses `unlock` from a replay/sim tab.
- **Replay tab**: Review lists recordings (`panels/RecordingsPanel`) with "Replay" →
  `window.open(replayUrl(...))` (`utils/recordings.ts`). The tab's `ReplayStrip`
  (`pages/console/Strips.tsx`) is the amber transport (play/pause, scrubber, ×0.5–×50, CSV),
  opened from the URL once connected. Recording, SD, control, Abort and the diagram switch are hidden.
- **A seek shows the playhead and backfills the charts.** `Seek` drops skipped records, so the
  session decodes the last STATUS before the position (`statusAt`) and sends it at once; the
  page then asks `replay_backfill {at}` 300 ms after the scrubber settles (a drag is dozens of
  seeks), and gets ≤1200 frames from the 10 minutes before (`backfill`, `hub/session.go`).
- **The backend's channels are a `globals.Link`** (`globals.Live` is the real board's).
  `NewMissionControlOn(link)`, `NewStreamManagerOn(link)` / `NewSimStreamManager(link)` (own
  recording flag, files `sim_*.arxlog`), `Parser.Link`. A nil `PortMonitor` scans nothing.
  This is what lets a simulator session run its own mission control.
- `packet.CortexStatusAck(RocketData)` encodes cortex's STATUS reply (demolog uses it).

Plan for the simulator, training and analysis: `~/.claude/plans/i-have-a-few-buzzing-lampson.md`.

## Simulator (2026-10-12)

A sim tab (`/sim/...`; the start page's "Simulator and training" opens `/sim/` in a new tab) gets
**its own pad in the backend**, per connection: `hub/simsession.go` builds a `globals.Link`, a
`MissionControl` on it (no port monitor), a `NewSimStreamManager` whose `Opener` returns the
simulator's `serial.Port`, and a parser; then opens port `sim` and starts recording
(`log/sim_*.arxlog`). The tab's commands go to that mission control with no password (they
cannot reach hardware); it gets `control: granted` on `start_sim`. Its telemetry is tagged
`sim` and carries `telemetry.sim` (`sim.Status`: clock, speed, Sparky's key, faults, the plant's
**truth**, events). A reconnect is a new pad.

- **Cortex is the flight firmware, not a model.** `sim/cortex/shim.cpp` wraps the pure tick API
  (`tick.h`: `cortex_on_ground_packet`/`cortex_step`/`cortex_reply`/`cortex_next_tx`/
  `cortex_on_bus_reply`/`cortex_on_navigator_packet`…) and is compiled with
  `tick state_machine dispatcher reconciler aggregator health routing pressure downlink schedule
  link` + `lib/comms` + `lib/CRC` to `backend/sim/cortex.wasm` (~17 KB) by `make sim-wasm`
  (`sim/cortex/build.sh`: `git archive` of a **committed** firmware rev — never the working tree —
  and wasi-sdk 25 in Docker). `backend/sim/cortex.go` runs it with **wazero (pure Go, so
  `CGO_ENABLED=0` and run.ps1 still work)**. `NewCortex` refuses a module whose
  `rocket_data_t`/`MAX_PACKET_SIZE`/`routing_config_t`/`hydra_raw_data_t`/`hydra_outputs_t`/
  `navigator_data_t` sizes differ from ARX's: **after a wire break, rebuild the wasm with ARX.**
  The rev is in `backend/sim/cortex.rev` and on the sim bar.
- **Servos (firmware b6427c5 + 27e2b85, 2026-10-14)**: the only servo valves are pressurizing
  (`HYDRA_UF` servo 1) and N2O fill (`HYDRA_N2O` servo 1); everything else is a solenoid, and
  the N2 disconnect is back on `HYDRA_N2` valve 3. SET_OUTPUTS carries each servo channel's
  `{closed, open}` degrees after the five channel states (`hydra_outputs_t` 9 bytes, 11 since
  2026-11-05 with each servo's `slew_step_us`). The sim
  hydra moves a servo channel only when its angles are known (0..180), as the real one puts no
  pulse otherwise, and `Plant.travel` gives the two servos `ServoS`
  (`TestAServoValveMovesOnlyWithItsAngles`). The routing golden frames follow the new defaults.
- **Pressurise holds N2 Fill open (firmware c04a461, 2026-10-31)**: Pre and Post Pressurize keep
  N2 Fill open in every substate, so the ground bottle keeps the COPV topped up (it cannot exceed
  the COPV's rating); before, N2 Fill opened only in Fill N2 / Fill COPV.
- **Everything around cortex is simulated**, and since 2026-10-14 every plant number comes from
  the team's documents where one exists (Alex asked for "the most realistic you can", from the
  Obsidian vault `PST_Vault`); each assumption and open question is in **`Unknowns.md`** at the
  repo root -- read it before trusting a number, and update it with any you change. The vehicle
  is INVICTUS II as it is now, after the 2026 rework -- what the firmware and ARX are for (Alex,
  2026-10-14; there were no 2026 hot fires, so the engine is a prediction): 9 L
  tank, 200 bar N2, 3 L COPV, a dome regulator set to 51 bar (873-D, Cv 0.8; fault
  the one fitted now; fault `regulator_weak` is the old one as measured), Kv 4.1 solenoid main valve, the new
  plate (30 × Ø1.25 mm) and the new nozzle (throat Ø36.2 mm, ε 4.3). Alex's pad numbers (7.8 L, 15-minute fill, wall HA 8)
  were estimates and were dropped on his word. What he did confirm (2026-10-14): fills bottom
  out at about −20 °C (the sim's probes: −22 °C), the vent and abort open at 60 bar, purge
  before the quick disconnects.
  - `sim/n2o.go`: ESDU 91022 saturation; tanks are `vessel`s tracked by **mass and internal
    energy**, T by bisection. Above the dew point of its density the contents are superheated
    vapour (`Tdew`, cv 700): the old all-vapour branch used the saturated enthalpy at T, which
    falls near critical, and a tank that emptied mid-burn solved to 36 °C / 68 bar and burst.
  - `sim/flow.go`: liquid N2O by **Dyer NHNE** (choked HEM tabulated once on T × p), Kv/Cv to
    Cd·A, orifices in `series`. `sim/n2.go`: N2 bottles with energy and Z(p) (a fast fill heats
    the COPV ~60 K, then it sags and Fill N2 reopens; a burn chills it). `sim/engine.go`: a·Gⁿ
    regression on a round port standing in for the star grain (sized to the rework's 1.39 kg/s,
    O/F 6.5, 2.18 kg), isentropic nozzle with the ambient pressure term, Summerfield floor.
  - `sim/plant.go`: regulator (proportional band, lock-up; a step never carries it past its set
    point), 55 bar relief valve and a 59.5 ± 5 % burst disk (event; `replace_disk`), the run
    tank wall's heat transfer by wetted area, vent dip tube at 90 % (white plume), quick
    connectors that only let go with ≥ 6 bar in the QD branch and ≤ 10 bar in the hose (and stay
    sealed off), HDRM shear pins (2050 N), Cd(M) drag, ISA, drogue 31 / main 7 m/s, rail-exit
    event. Sensors: per-unit zero/span from the A-10 sheet, open wires float at ~0.25 V (so the
    0-5 V QD transducer reads ~5 bar), MAX31855 quarter degrees with lag, HX711 `get_units(10)`.
  - `sim/boards.go`: hydras/lifts answer by cortex's **routing**; a hydra samples every 50 ms;
    one that **loses power** drops its solenoids (the NO abort valve opens) and its servos hold.
  - `SIM_REPORT=1 go test ./sim -run Report -v` flies the INVICTUS II checklist and prints fill
    time, burn, Isp, apogee: the numbers to hold against propulsion's data.
- **Fitted to the cold flows of 2026-10-28 (2026-10-31)**: `sim/coldflow_test.go` sets the pad
  as each run began, opens the main and compares tank, COPV and PI-UF with the logs every 0.5 s
  (run 2 held: liquid out 5.9 s vs 5.9; run 1 only logged, see Unknowns.md). What it took: the
  feed line (Cd·A 4.5e-5; the stand had no chamber, the injector sprayed into the air), PI-UF as its own node between the regulator (which senses its
  outlet) and the pressurizing valve + line (Cv 0.4, the 3 bar drop under flow), N2 Z(p, T) fitted
  to CoolProp, and a **non-equilibrium ullage**: of the space draining liquid leaves only
  `UllageEvapFrac` (0.35) fills with N2O vapour and the regulator fills the rest with N2 -- the
  3 L COPV (Alex) emptied ~3x faster than an equilibrium ullage allows. The N2O
  fill path lost its Cv 0.03 needle valve: the pad fills in about a minute
  (`TestAFillTakesAboutAMinute`). Refit after the next test: `SIM_FIT=1 go test ./sim -run Fit -v`.
- Faults: stuck valve, valve that doesn't seal (`leaky_valve`, `LeakOpen` 0.5), open-wire or offset transducer, open thermocouple, run tank leak, hydra
  power loss, ground link lost, dud e-match, weak regulator, sticky quick connectors. Arm key off
  by default (the pad crew turns it).
- Lessons use the INVICTUS II checklist bands (pre 7/5, N2O 38/35 with 2/7 °C, post 52/50: the checklist's 55, lowered to ox safety's 52); N2
  to 150 bar, which a 200 bar bottle can actually reach.
- Firmware never raises LIFTOFF/BURNOUT/APOGEE…, so a sim launch sits in LAUNCH exactly like a
  real cortex; the navigator data still flies. `TEMP_INJECTOR` is unrouted by default, so the
  ignition timer (2 s) is what opens the main valve unless the routing places it.
- The sim runs ~47× real time on this PC; speed is capped at 20×. Sim charts run on the sim clock
  (`telemetry.sim.timeS`). Tests: `backend/sim/sim_test.go` flies a static fire from empty to
  burnout through the wasm cortex; `hub/simsession_test.go` drives one over the websocket.

## Analysis (2026-10-12)

Review (`/review`, `pages/console/ReviewPage`) is post-mission analysis of a whole recording;
replay is the Replay button (a tab).

- **The frames stay on the backend (2026-10-23).** `backend/analysis` decodes a recording with
  the same parser and `statusFromRocketData` as replay into float32 columns (NaN = gap; an hour
  of a 100 Hz card is ~50 MB, `*float64` per value was 4× that and ten million allocations),
  cached by mtime under a 512 MB budget, one decode shared by concurrent requests. Everything
  that must see every frame is computed there: derived channels (`derive.go`: tank rate, N2O
  flow, thrust per chamber bar), events (`events.go`), the summary (`summary.go`), window
  statistics and cross-correlation (`stats.go`). Ported from the frontend's TS with its tests
  (`analysis_test.go`); parity on three real recordings: same 479 events and summary, seven
  peak-rate readouts differing in the last digit (float32).
- **`GET /api/logs/series?file=`** is the *overview*: channel list (`hasData`), phases,
  commands **matched to their ACK/NACK** (FIRE takes cortex's answer, not Sparky's), events,
  summary, frames, `rateHz`, and every channel thinned to `OverviewPoints` (2000) buckets
  (`window.go`). Thinning keeps each bucket's **min and max in the order they happened**, two
  rows per bucket on one time axis, so a one-frame spike keeps its height; a whole-null bucket
  stays a gap. 61 KB gzipped for a 57-minute card (was 19 MB). JSON numbers are 3 decimals.
- **`GET /api/logs/window?file=&from=&to=&points=&ids=`**: the same for a stretch, raw (every
  frame) when ≤ 2·points fit; `&format=csv` is every frame of it as a file (the charts' CSV
  button). **`/api/logs/stats?...&ids=`** window statistics, **`/api/logs/correlate?a=&b=`**
  cross-correlation + the scatter grid. All behind `hub.AnalysisHandler` (`safeLogPath`).
- Decoding a recording uses `Parser.NoTimeout` (the wire's 150 ms timeout means nothing for a
  file, and asking the clock per byte was 70% of decode) and a buffered `recording.Reader`:
  the 477k-frame card went 8.5 s → 2.2 s.
- **Cortex cards import at their full 100 Hz** (`ConvertCortex` thins nothing since
  2026-10-23). Replay sends the live UI at most one STATUS per `ReplayEvery` (40 ms) of
  recording time (`hub/session.go`), so the charts still see ~20 Hz.
- **`GET/PUT /api/logs/notes?file=`**: the team's notes on a recording, `NAME.notes.json` beside it.
- **Stars and deleting (2026-10-13)**: `star_log {file, on}` / `delete_log {file}` over the
  websocket, open to any page like replay (`stream/library.go`). Stars live in
  `log/stars.json`; a starred recording, or one being written (live or sim), cannot be deleted;
  deleting takes its notes. The new list goes to every page (`logs` carries `starred`); a refusal
  comes back as `{type:"notice", text}` and the page alerts it. A short sim run's automatic
  removal spares a starred one.
- Frontend `utils/analysis/`: its **own zustand store** (`useAnalysis`, never the live store),
  holding the overview (`rec`) and a **detail** window: 120 ms after the view or the plotted
  channels change, if the overview is coarser than `DETAIL_BUCKETS` (1500) across the view and
  the held detail does not cover it finely enough, it fetches the view ± half a view at that
  density (`data.ts`: `needsDetail`, `detailRequest`, `splice`). Each plot splices the detail
  into the overview and `setData`s in place. The toolbar's hint line says the density shown
  ("thinned · 41 ms per point", "every frame · 120 Hz"). Insights' Window and Correlate ask the
  backend once the view settles (200 ms).
- **uPlot 1.6.32** (`components/AnalysisPlot`): one unit per plot, the five TimeChart slots in
  fixed order, one shared view and cursor (`cursor.sync`, the store's `view`): drag zooms, wheel
  zooms about the cursor, shift-drag pans, double-click shows everything. Phase bands behind,
  command (cyan/red NACK), valve (dashed) and note (violet) lines across every plot, the selected
  event in yellow. Live pages keep `TimeChart`.
- **Simulator runs are analysed in a sim tab** (Alex, 2026-11-07): a live tab's Review lists every
  recording but `sim_*`, a sim tab's only `sim_*` (`recordingsFor`), a replay tab all; a training
  report's Review opens `/sim/review`.
- Panels: Recordings (click to analyse, SIM tag), Events (filter, search, click to zoom, replay
  from 5 s before), Charts (timeline strip of phases/commands with a brush; add plots, channel
  chips of the same unit, window CSV, PNG per plot), Insights (Summary, Window, Correlate with
  scatter, Notes).
- **Sim recordings are stamped on the sim clock** (`StreamManager.Clock`), so a 20× run analyses
  on the time the rocket lived; a reset starts a new file. At high speed frames are sparse
  (mission control still polls at 20 Hz of wall time).

## Operator training (2026-10-12)

A sim tab's start page offers Operator training (`/sim/train`, a game-style tutorial on the
tab's own pad) and Practice (`/sim/practice`: a free simulation, or a marked run); the simulation
strip has Training too. Lessons and runs switch the tab to Pad and clear the fill steps.

- **Lessons** (`frontend/src/training/lessons.ts`): nine chapters, unlocked in order (an
  instructor can open them all): getting around, valves by hand, Fill N2, pressurise and vent,
  Fill N2O (vent-fill), arming (post-press, purge, disconnect, arm), static fire (key, fire,
  burn, make safe), faults (a leak → abort; a dud e-match → abort), launch to recovery. A lesson
  is a scenario, a **preset** (`sim_control reset {preset: empty|n2_filled|n2o_filled}`: the
  tanks set physically, cortex still IDLE) and steps; **a step is done when the pad says so**
  (`done(ctx)` over telemetry, the sim's truth and events, the command log), or is `manual`.
  Steps can inject faults or reset the pad on entry (`onEnter`), warn, hint, and point at a
  `data-tour` target (fill-program, diagram, diagram-lock, arm-fire, make-safe, abort,
  cortex-state, arm-key, `valve-<id>`), ringed by `components/Coach`. Rewritten for the console
  2026-11-07: chapter 2 starts by unlocking the diagram (`ctx.diagramOpen`). The procedures follow the firmware; the
  numbers follow `DefaultConfig` — both to be checked against the team's real procedure.
- **Practice runs** (`training/engine.ts`, `grader.ts`): static fire or launch, calm / one fault /
  two faults drawn at random times; no hints. The grader marks every tick against one table
  (`LIMITS`): overpressure, ox safety venting, COPV, connector let go with a pressurised line,
  liftoff with a connector on, fired short of N2O or pressure, no reaction to a fault within
  60 s, stand not safe after burnout, refused commands (−3), and **a command cortex ACKed but
  did not obey** (e.g. Fill N2O straight from Fill N2: cortex ACKs and stays put). Ends on
  safe/recovered/abort or "End the run". `/sim/train/report`: grade, score, mistakes with T+
  and "replay from here", time per phase, the limits, Review (opens `/review?file=`) and
  Replay.
- Progress per operator: `GET/PUT /api/training/progress?operator=` → `backend/training/
  progress.json` (gitignored); the operator's name is remembered per browser. Dev builds expose
  `window.arxTraining` beside `window.arx`.

## Operators and control (2026-09-21)

The hub keeps **every** open page, not one: it used to close the previous
connection when a new one arrived, so two people watching the same fill took
turns without knowing why. Each connection has its own write mutex (gorilla
allows one writer at a time), its own `control` flag and its own replay
session.

**Control is exclusive.** One page holds it at a time; a second unlock is
refused with `held: true` rather than taking it, because two people commanding
the same rocket — neither knowing the other had — is how a valve moves twice.
It comes back when the holder sends `release` or their connection drops, so a
closed laptop cannot lock the pad out.

- The password is `ARX_CONTROL_PASSWORD`, else the built-in default. Compared
  in constant time.
- The browser holds it in memory for the tab's life so a reconnect can unlock
  again; never localStorage. A refusal for the wrong password forgets it, a
  refusal because someone else holds control keeps it.

**Analysis is private and needs no control.** Each page that opens a recording
gets its own `replay.Player`, its own parser and its own telemetry
(`hub/session.go`); the live link carries on untouched for everyone else, and
One person can walk yesterday's fill while another runs today's. Replay used
to be a mode of the whole backend, which took the live link away from every
other page.

**Replay is isolated from the live link inside one tab too (2026-09-28).** The
hub sends live telemetry to every page, replaying or not, and the session sends
its own frames tagged `type: "replay"` on the same socket. The store keeps them
apart: live in `telemetry`/`history`/`log`, the replay in `replayView`. A page
picks one with `utils/source.ts`: `AnalysisPage` wraps itself in
`<TelemetrySource value="replay">`, every other page takes the default `live`,
and panels read through `useTelemetry`/`useHistory`/`useCommandLog` without
naming a stream. So a recording open on /analysis no longer takes over /filling
in the same tab (it used to: the hub stopped sending that connection live
frames), and /analysis with nothing loaded is empty, not live.

- Opening a recording is bracketed by `pause`/`resume` in the session
  (`session.open`): the parser and telemetry start over and nothing is sent in
  between, so the last recording's state never appears under the next one's
  name. The frontend clears `replayView` on open and close as well.
- `Valve` under the replay source is inert. The analysis page draws the same
  diagram as /filling, and before this a click on a recorded valve sent a real
  command if the tab held control.
- Commanding panels (fill program, arm/fire) and the live-only pages
  (config, debug, home) read the live fields directly. The navbar's SD and
  record buttons stay live on /analysis; its GPS clock follows the page's source.

Server-side messages that are not telemetry carry a `type` (`control`,
`presence`, `logs`); telemetry has none, which is how the client tells them
apart.

**This is an interlock, not security.** The link is plain ws on the pad's
network, so anyone who can read one packet has the password. It stops the wrong
window being in focus and a second operator forgetting they are on the live
link. The network is the real boundary.

## Config page (2026-09-22)

`/config` (`pages/console/ConfigPage`, Bench) edits cortex's routing: which board and channel each valve,
pressure, temperature and weight is on. It is laid out **by board** (four hydra cards with
5 outputs + 3 pressure + 3 temperature inputs, three lift cards with 3 loadcells), while
the table is **by signal**; `utils/routing.ts` translates. Picking a signal for a channel
moves it — it leaves its old channel and unplugs whatever was there — so a duplicate
cannot be built. Edits are a draft, marked yellow against what cortex runs; apply is a
hold, only with control and only in IDLE, and sends the whole table.

The wire format is in `docs/routing-config.md` and **the firmware implements it (2026-09-22)**:
`CMD_GET_ROUTING` / `CMD_SET_ROUTING` (10, 11), a 58-byte `routing_config_t`, cortex ACKs both
with the table it runs, NACKs a SET outside IDLE or an invalid one, and keeps it in flash.
`MaxPayloadSize` 59, `MaxPacketSize` 69. The four routing golden frames in
`parser/parser_test.go` come from the firmware's `encode_packet`.

**Hydra IDs (2026-11-05).** The page's first section gives each physical hydra (ID 1..4, the
number it was flashed with) a role. `routing.hydraRoles` is that list by ID, as board ids; picking
a role another hydra holds swaps the two (`setHydraRole`), so a table cortex would refuse cannot be
built. The hydra cards stay by role and say which ID plays it. `routing_config_t` is **66 bytes**.
In the simulator a frame's address goes through the same table, and faults stay by role.
**SET_OUTPUTS' `servo_angles_t` is 3 bytes** with `slew_step_us`, which the simulator reads past and
does not model: `Plant.travel` still gives both servos `ServoS`. Recordings from before this hold
62-byte routing frames, which no longer decode.

ARX asks for the routing once, after the first STATUS on a port. Routing commands implement
`Retrier` and are dropped after 3 retries: every other command retries forever, and a
cortex without routing drops the frame unanswered, which would have stopped the STATUS poll
for good. `telemetry.routing` is null until cortex answers.

## Navigator (2026-09-27)

The navigator's report reaches ARX inside cortex's STATUS ACK. Firmware appended
`navigator_age_ds` plus the 58-byte `navigator_data_t` to `rocket_data_t`:
`RocketDataSize` 54 → 113, `MaxPayloadSize` 114 (the STATUS ACK is the largest again,
ahead of routing), `MaxPacketSize` 124 — then 121 / 122 / 132 the same day with the attitude
quaternion. The `ack_cortex_rocket` golden frame was
regenerated from the firmware's `encode_packet`: same 54 bytes, then distinct navigator
values. **Recordings older than this do not replay.** The demo was rebuilt, and it now
flies the navigator: a 4.5 g burn, a coast to apogee at 305 s, an eased drogue, then the
main.

- **JSON** (`status.navigator`, `navigatorFromRocketData` in `models/command/status.go`,
  7 cases in `navigator_test.go`):
  - `{ageS, live, imuOk, baro1Ok, baro2Ok, gpsTalking, gpsFix, filterValid, tared, imu,
    baro1, baro2, gps, kalman}`, in display units: g, deg/s, hPa, degC, degrees, m, m/s,
    unix s.
  - **A number is only a number when cortex has heard the navigator AND its flag vouches
    for that sensor.** Otherwise it is null. Position is null without a fix; sats and HDOP
    are shown while the GPS is talking.
  - The old placeholder fields are gone (quaternions, magnetometer, `maxAltitude`,
    `barometerAlt1/2`). The bench GY-91 is an MPU6500 and has no magnetometer.
- **Tare**: `nav_tare` → `NavTareCommand` → `MAN_CMD_NAV_TARE` (golden
  `navtare_mc_to_cortex`). Cortex NACKs it from Armed on, and no page offers it then
  (`tareAllowed`). Preflight (whose check asks for it) and Sensors have the hold-to-tare
  button; Sensors lists every navigator field and Flight the filter's numbers.
- **Git hooks** (`frontend/.husky`, 2026-10-03): pre-commit lints and pre-push runs
  `npm run test && npm run build`, both in the `frontend-test` container through plain
  `docker` (alex is in the `docker` group on this, the bench PC). The image is Node 25,
  whose own `localStorage` shadows jsdom's and lacks `clear()`; `compose.yml` sets
  `NODE_OPTIONS=--no-experimental-webstorage` for that container. They pass now, so
  `--no-verify` is no longer needed.

### Attitude and the 3D model (2026-09-27)

`status.navigator.orientation` is `{w,x,y,z}` or null: rocket frame → earth (z up), from the
navigator's Madgwick filter, `int16/32767` on the wire behind `NavFlagOrientation`.
`utils/attitude.ts` `toThreeQuaternion` changes basis to three.js (a quarter turn about x:
earth +z → three +y, earth +y → three −z). The model's long axis is its +y, so one
conjugation serves both sides. `tests/attitude.test.ts` pins upright, a tip north (three −z),
a tip east (+x), and a roll.

`Rocket3DPanel` wraps the model in a group and slerps towards the latest sample every frame
(`1 − e^(−15·dt)`). The data is 10 Hz and the screen 60, and a jump would stutter; the panel
reads through `getState` so a sample does not re-render the scene. **The canvas draws on
demand (2026-10-03)**: a store subscription invalidates when the attitude's value changes,
and the frame loop invalidates again only while the model is more than `SETTLED` (1e-4 rad)
from it. drei's `Bounds` and `OrbitControls` invalidate for themselves. It used to draw at
60 Hz for as long as the old /launch was open, which kept the laptop's iGPU from ever sleeping. The caption says whether
the attitude is tared, and that yaw drifts (no magnetometer).

**The model (2026-11-06)** is `frontend/public/models/rocket.glb`, tessellated from
`docs/prelim_geom_inv_3_no_airbrakes.step` with OCCT (`BRepMesh`, 2 mm, 0.2 rad): 3.9 m long,
Ø160 mm, four fins, no airbrakes, in metres with the nose at the origin and the tail at -y. One
plain material, because the STEP carries no parts or colours. It is preliminary geometry: when
the CAD changes, rebuild it with `frontend/scripts/step_to_glb.py` (usage in the file). It replaced
the placeholder `rocket_atlas.glb`.

Flight shows the model beside the map. The demo recording pitches over at 1.5 °/s and rolls at
30 °/s through the flight.

Headless screenshots of the 3D panel need WebGL: `--use-angle=swiftshader
--enable-unsafe-swiftshader`, and without `--disable-gpu`.

## Charts (2026-09-27)

Every live chart is drawn in the page from the store's `history` (`utils/history.ts`, one
`Sample` per telemetry frame, ~10 min): the console's `TraceChart`, one series and one scale
per chart. Grafana is gone entirely (2026-09-27). The old `TimeChart`, its registry and the
dockview layouts went with the old UI (2026-11-07). The navigator's GPS clock is `gpsClock` in
`utils/navigator.ts`, and `status.boards` ends with a `Navigator` entry from `navigator_age_ds`.

### The frozen tab (2026-10-05)

A /filling tab on the dev server froze at ~8 GB after an hour. What still applies:

- **React's dev build adds a `performance.measure` per component render** and nothing clears
  them. `main.tsx` clears measures every 5 s under `import.meta.env.DEV`. The prod build makes none.
- **Charts take no data props.** A 12000-sample prop shifting by one per frame was deep-diffed
  by React's timeline. Charts read the history themselves (`useChartHistory`), at most every
  `CHART_REDRAW_MS` (250 ms).

With the history full, a page that cannot keep up does not drop frames: they queue in the
browser and the memory grows without bound.

**The hub had no write deadline.** A page that stopped reading blocked `Broadcast` forever:
telemetry backed up, mission control stopped polling, and every other page's disconnect
hung on the stuck client's lock. `client.write` now sets `writeWait` (2 s); a timed-out
connection is broken for good and the next broadcast drops it
(`TestAPageThatStopsReadingIsDropped`).

## CSV export (2026-09-28)

The download buttons (the recordings list, the replay bar) fetch
`GET /api/logs/csv?file=NAME` (`hub.CSVHandler`, same `safeLogPath` as replay). The backend
runs the whole recording through its own fresh parser (`backend/export`), independent of
the playhead, and writes one row per STATUS ACK: `t_s` (offset from the recording's start),
`time_utc`, then the telemetry JSON flattened to dotted paths (`hydraLf.tankBottomPressure`,
`boards.Navigator.ageS`). A null reading is an empty cell, enums are their names, and a
nil `navigator.orientation` still has its four columns. The columns come from the Go
types by reflection, so a field added to `ParsedStatusResponse` shows up without touching
the exporter.

## The console (2026-11-06; the only UI since 2026-11-07, branch `ux-rework`)

`frontend/src/pages/console/`, at the root routes in every mode (`/sim/...`, `/replay/...`). The
old pages, navbar, dockview panels and layouts were deleted 2026-11-07 (Alex: "only the new
UI"); an old bookmark (`/filling`, `/launch`, `/v2/...`) lands on the start page.

- **Routes**: `/` the splash (`SplashPage`, as before the rewrite: ARX and three real
  lights, in Space Mono with the old glow on the wordmark and rule (Alex, 2026-11-09); any key or click goes on), `/start` ARX top left, SELECT OPERATION MODE above four alike cards (name and one line each) in a 2x2, each outlined in its world's colour on hover (Bench blue, Pad
  green, Simulator violet, Analysis amber): Bench, Pad, Simulator (a new tab) and Analysis
  (`/review`). A sim tab has no Pad card (Alex, 2026-11-10): Bench, Practice, Training and
  Analysis (`/sim/review`, simulator runs only); lessons and practice runs switch it to Pad. Pad: `/preflight`,
  `/fill`, `/arm`, `/flight`, `/recovery`, `/review`. Bench: `/fill` (Console), `/test`,
  `/sensors`, `/config`, `/review`. Sim only: `/train`, `/practice`, `/train/report`.
- **Shell** (`Shell.tsx`) is every page's frame: stages, state (`data-tour="cortex-state"`),
  recording, SD, control, Abort, the command bar. `Strips.tsx` holds the sim strip (pause,
  speed, presets, arm key, Training, End run, Instructor) and the replay transport.
- **Sheet pages** (Sensors, Config, Training, Practice, Report) share `sheet.module.scss`;
  Review lays the four analysis panels out in a fixed grid (`review.module.scss`).
- **Shared widgets** restyled to the tokens: `elements/Button`, `elements/Select`,
  `components/HoldButton`, `ControlLock`, `LoadBar`, `InstructorDrawer`, `Coach`, the analysis
  panels, `AnalysisPlot` (reads the theme's colours when the canvas is built) and `Timeline`.
  `styles/global.scss` is the reset; the old SCSS variables and mixins are gone.
- **Port** (`PortPicker.tsx`, a strip under the header on every live page but the splash and
  `/start`): pick mission control's serial port or Search (`update_serial_port`, `find`); needs
  control (the header's lock), greyed without it. The backend also connects by itself when a scan finds mission control answering and it
  holds no port that answers (`portToTake`, 2026-11-07). The old UI's picker was lost in the
  rewrite and restored the same day. An unknown valve reads **?** (Alex, 2026-11-07).
- **The diagram switch** is one store (`useDiagramLock`, `utils/profile.ts`), locked again on a
  mode change, so lessons can see it.
- Removed with the old UI: dockview; `components/{Navbar, ModeBar,
  FillingDiagram, Valve, TimeChart, Readout, BoardHealth, IgnitionStatus, …}` and their tests.

- **Themes** (`utils/theme.ts`, `pages/console/tokens.scss`, loaded in `main.tsx`): dark, light, Frutiger Aero, picked in the
  header and remembered per browser. Components use tokens only, so a theme is a block in that
  file. `data-theme` is set on the document from boot (`App.tsx`).
  **Each world has its colours (2026-11-07)**: `data-mode` (live, sim, replay) is set on the root
  too, and tokens.scss gives a sim tab violet and a replay amber backgrounds and accents in every
  theme; live stays blue, and ok/warn/crit never change. Aero's face is Open Sans
  (`@fontsource/open-sans`, imported in `main.tsx`).
- **The look (Alex, 2026-11-06)**: the layout of the Operator mockup, the thin lines and light type of
  Linework, the navy, blue and white of Helm. Nothing under 16 px and no captions or tiny labels.
  A valve reads **Open / Closed, never "shut"**. **Stop and Abort are one click, with no hold**;
  starting a program, ARM, FIRE, applying the wiring and the tare still hold.
- **What the Fill page may claim (2026-11-07)**: the big number names its vessel and follows the
  step (N2 tank for Fill N2, else the run tank). `utils/fillProgress.ts` ticks a program once it reached its
  band while running, from a store subscription that runs on every page (sessionStorage on a live
  tab, none on a sim tab), so one stopped short stays the next step; for Fill N2O that is pressure
  only, not a full tank. The operator can click any step while idle. Above the trigger with the vent closed
  while a program runs is a warning, in words (above it with the vent open is normal for a
  vent-fill, Alex 2026-11-07); the band is on the chart. `telemetry.statusSeq` counts STATUS
  answers, because telemetry keeps flowing with the last status: no change for 1.5 s on the page's
  own clock raises the red bar (`utils/freshness.ts`). A bottle weight of exactly 0 is shown as no
  weight, as no lift age is on the wire. Locked valves have a quiet edge, clickable ones a blue one.
- **The diagram (`pages/console/StationDiagram`)** is a diagram, not a map of the airframe (Alex,
  2026-11-07): the CAD's outline, nose right, with Main and Pressurizing inside it and Vent and Abort
  leaving it up and down; below it three alike groups of two valves teeing into one reading: the
  two QDs on the left, as a circuit of their own, then N2O and N2 with each fill valve straight below
  its tank. Every position
  is a constant at the top of the file. Since 2026-11-07 (Alex): vent and abort are smaller cards
  with no line past them, the probes above the tank carry no T1–T5 names, and every vessel's label
  (N2O tank, N2 tank, Chamber, Regulator) is set like an inline valve: name, then reading. The
  run tank is called **N2O tank** everywhere the operator reads it. Each purge is drawn teeing in above its fill
  valve; P1 N2 is a dot on the line between N2 Fill and that tee, with a dashed leader to its
  reading in the usual place below, and the line under N2 Fill is a short stub to the bottle.
- **Leaving Abort**: during Abort the header's ABORT becomes EXIT ABORT on every new page. It sends
  STOP, which cortex takes from every state, to Idle, where its rebuilt valve vector closes the abort
  valve. It stays disabled for its first 2 s, so a double click on ABORT cannot undo the abort.
- **Fill sequence past the programs** (Alex, 2026-11-07, static fire included): Purge lines, with fills
  closed and purges open, then Quick disconnects. Post Pressurize keeps running through both. The crew
  ticks each, as ARX cannot see a connector let go. "Lines are purged" needs both purges to have been
  open, all four valves closed and the N2 line under 1 bar. P1 N2 sees a purge and P2 N2O does not
  (Alex, 2026-11-07), so the N2O side is the crew's eye; the sim's P1 N2 reads the line to match.
- **Nothing moves between steps**: the left panel is a fixed head (with a slot always kept for the warning), the fixed step list, a detail area under it for what the step needs, and the buttons at the panel's foot.
- **The Pad journey (2026-11-07)**: `/preflight` (go or no-go from `utils/preflight.ts`; it
  commands only the navigator's tare, which its own check asks for), `/fill`, `/arm` (ARM and FIRE
  stay held, FIRE for 2 s; ignition is polled from here and `/flight`, `hub.watchesIgnition`),
  `/flight`, `/recovery`, `/review`. Shared pieces: `parts.tsx`, `console.module.scss`.
- **Command feedback**: new pages send through `utils/commands.ts`, and `utils/commandWatch.ts` watches
  each until telemetry shows it took effect, since cortex can ACK what it then does not obey. The bar at
  the foot of every page says the result, or the backend's `[ERR]` as the reason. Poll misses are left to
  the stale bar.
- **Ox safety** (`utils/oxSafety.ts`) mirrors cortex's 52/50 bar latch from PI-LF, since cortex does not
  report it: it names why the vent is open, and is an inference.
- **Valves on the leak test (2026-11-07)**: the diagram takes clicks there as on Fill (`useValveLock`/`ValveTools` in `parts.tsx`: Bench unlocked, Pad behind the switch); each test draws only its section (its lines, bounding valves and reading) and crops to it (`SECTIONS` in `StationDiagram`, 2026-11-09).
- **Weight (Alex, 2026-11-09)**: on the diagram and the leak test's section list the numbers are bold and the names plain.
- **Charts hold their scale**: `TraceChart` snaps the y range to whole ticks and keeps it while the data fits (`steady`); refitting every frame made noise move the axis.
- **Saved leak tests**: `GET/POST /api/hydrotest/results`, `log/hydrotest_results.json`, kept by source
  (live or sim) and exported as CSV. The file holds measurements, never a verdict.
- **Sizes**: built for 1920x1080. The whole diagram has a minimum size and scrolls in a smaller window
  rather than shrinking its text under 16 px.
- **Bench / Pad** (`utils/profile.ts`) is browser-side for now and shapes the UI only. Pad starts the
  recording once on the live link, as soon as a page has control and a port is up, and the old
  /config applies nothing once Pad has been chosen. Moving it to the hub, so every page agrees and
  the backend enforces it, is still to do.
- **`backend/hydrotest`** measures how fast each closed-off N2 section loses pressure and sends it
  as `telemetry.hydrotest` on the live and sim streams (not replay yet). **It reports bar/s and
  never says whether a loss is acceptable** (Alex: the team decides). It moves nothing.
  - A section is held while every bounding valve is known closed and its reading is valid.
  - `fitHold` fits `C + A·exp(-t/τ) + rate·t` on 1 Hz bins. The exponential takes out cooling
    after a fill; `|A|` is capped at 15 % of the pressure, because a choked leak also decays
    exponentially and would otherwise be explained away. The settling is only believed if it
    fits within 2.5× a recent line's residual: a leak that stops looks like cooling that ends.
  - **The rate is the slope of the last 30 s** (`rateNow`, `rateWindowS`, `fromS`), a fixed
    rolling window with the settling subtracted (Alex, 2026-11-26; before, a 20 s stretch doubled
    up to the whole hold while longer ones agreed). About 4x noisier on a steady hold than the
    long stretch; a stopped leak reads ~0 within 30 s.
  - **Settling is read from the second derivative** (`curvature`, Alex 2026-11-26): a quadratic
    over the last 30 s and the last 60 s (`curvWindows`), slope and curvature taken at each
    window's middle. It is settling while either window shows a curvature beyond 4 sigma that
    slows the change (a leak that speeds up is never settling) towards a level within 15 % of
    the pressure (b^2/|a|; a hole emptying the tank slows towards zero), **and** the raw 30 s
    slope is still past 0.75 of the line (under it the word is "under the line" either way).
    Sigma comes from the readings' second differences (`noiseOf`), not the fit's residual.
    Raw slope, not `Rate`: Rate has the fitted exponential taken out, so a good fit ended
    settling early on a sealed tank and held it on a leaking one. Until 30 s the old 3 tau of the
    fitted exponential holds the finding back. Settling ends after 4 s clear (`confirmS`);
    `settledAtS` tells the chart where to stop shading.
    - Same-day history: slope at the newest point + residual as noise read a sim N2 line
      levelling off after a fill as "Losing"; then one 60 s (or 120 s) window held settling a
      minute after the curve had visibly flattened, because the hold's steep start stayed in view.
    - Settling ends (sealed, 0.003 bar): tau 10 at 77 s, the screenshot's two-tau curve at 118 s,
      tau 60 at 235 s, tau 200 at 408 s: about when the raw slope falls under 0.75 of the line.
      30 s alone ended sooner but called the screenshot's curve a loss ~25 s per hold.
    - Cost: a leak under cooling is held as settling until the cooling's own slope is under the
      line (~120 s for tau 10, ~320 s for tau 60). Slow cooldowns can still read as a loss for
      ~20 s at the very start of a hold, before any curvature can show.
  - **The finding is the leak now, never what was lost** (Alex, 2026-11-10). A 2026-11-09
    attempt reported the hold's total change ("Lost 109 bar in the hold"); it was taken out
    before being committed. A leaky valve between two closed sections stops leaking once they
    meet, and the rate after that is ~0: with equal pressure either side a valve's leak cannot
    show, so test it across a difference.
  - The hand valves ARX cannot see feed a section from its bottle, so the page shows no result
    for that section until the crew ticks them.
  - Sections: N2 ground line, N2O ground line, N2 tank (COPV), regulator outlet, run tank, QD
    circuit. The N2O line is tested with N2 in it (Alex, 2026-11-07). **Every ground purge tees in
    after its fill valve, towards the rocket** (Alex, 2026-11-07): P1 N2 sits between N2 Fill and
    N2 Purge's tee, so the N2 line is bounded by those two (and the rocket's check valve); P2 N2O is
    on the bottle's side of N2O Fill, so the N2O line is bounded by N2O Fill and the hand valve
    feeding it, not by the purge. T2 N2O gives that line a temperature-corrected rate; the N2 line has
    no thermocouple.
  - Only meaningful with N2: with liquid N2O, pressure follows temperature. A rate says nothing
    about which side of the boundary it went, and the thresholds are unproven on real hardware:
    no recording so far is a deliberate hold.

## Rework on `ui-redesign` (2026-11-10)

Branched from `ux-rework` (Alex: "total creative freedom", loved by its users, dumb-proof,
helpful insight). Same pages and procedures; what changed is the frame and what the console says.

- **Advisor** (`pages/console/Advisor.tsx`, the foot of every Shell page; it replaced the command
  bar and still shows the last command on the right): the worst thing ARX has noticed, in a
  sentence, with the rest behind "N more". The rules are `insightsFor` in `utils/insights.ts`, pure
  over telemetry + history and tested (`tests/insights.test.ts`): no backend / no board / cortex
  silent (alone, since nothing else is known then), abort, a board not answering, unknown valves,
  ox safety, not recording while something runs, a fill that gets nowhere ("Is the N2 bottle
  open?", after 20 s in the state), the running program's rate and time to target, a closed tank
  that is warming, valves open in Idle, a weak radio link, Pad's diagram unlocked, watching only.
  It measures and names; it gives no verdict on a leak. `useInsights` runs it once a second.
  On Pad, a page that is not the one cortex's state belongs to says where the controls are.
- **Header**: Pad's stages are a numbered journey; the step cortex's state is on pulses
  (`stageOfState`), earlier ones tick. Status is chips of one shape (dot + word): link (the first
  thing wrong, else `linkWord` of the RSSI), cortex's state as a coloured pill (hidden until cortex
  answers, when the link chip says why), Recording and SD (still the buttons), control in words
  (`ControlLock`: Take control / In control / Control taken). The theme button is an icon.
- **Fill**: under the big number a `BandGauge` (reading against target/trigger, band shaded) and a
  `Trend` (Rising 268 bar/min, 150 bar in about 24 s; `rateOf` is a least-squares slope over 20 s).
  Steps are numbered, tick when done and say Running. `Blocked` / `NeedsControl` (`parts.tsx`) say
  why a button does nothing, where the operator is looking.
- **Diagram**: dashes run along a line behind an open valve, the way the gas can go (`AGAINST`
  lists the paths drawn against their flow). Topology and positions untouched. No fill level is
  drawn in a vessel: pressure is not level.
- **Preflight**: failing rows first, each with what to do (`FIX`); while the backend, mission
  control or cortex is down, every check that reads the rocket says "Waiting on X" instead of ten
  red rows. **Arm & Fire** names the fill steps not done (Pad; cortex arms from Idle, so it only
  warns). **Flight** has highest and fastest so far. **Start** shows the chain to the rocket above
  the cards, icons, and why a card is closed mid-test.
- **Alex's review (2026-11-10)**:
  - Charts flipped between 0-200 and 35-50 bar: `settle` in `TraceChart` takes a larger range at
    once but a smaller one only after `SHRINK_AFTER` (8) frames in a row, and a new `label` starts
    a fresh scale; the leak test's chart drops the hold's first second, which held a reading from
    before the hold.
  - Leak test: the finding is the leak now, not the amount lost (see `backend/hydrotest`); the
    page's "Change" stat is gone.
  - `BoardRow` shows every board, green, or red with its silent time (`N2 6 s`).
  - Fill presets (`CHECKLIST` in `utils/fillProgress.ts`): N2 to 200; Pre 26/24; N2O 26/24 bar,
    -15/-10 degC; Post 51/49 (Alex, 2026-11-24; cortex vents above the trigger down to the
    target). No tank program may ask for more than 52 bar (`bandError`, `FillExecCommand.Validate`).
  - The band is a card straight under the number (`stepPanel`, a fixed height so the list never
    moves), one column header, a big box per number. A band the wrong way round is warned about,
    not refused (`program.test.ts` keeps "physical sense is cortex's business").
  - Post Pressurize no longer moves the list to Purge lines when it reaches its band: the operator
    does, with "Next: Purge lines" once the N2 tank equals the N2 line (`EQUAL_BAR` 2.5, in
    `utils/insights.ts`). Until then the Post panel says "Do not stop yet" with both pressures,
    and the advisor says it on every other page.
- Dark and light now draw the two panels as cards (`--panel-*` in `tokens.scss`), as Aero did.
- Checked at 1920x1080 and 1440x900 in headless Chrome, live with no board and in a sim tab
  (Fill N2 running, abort), all three themes. Not yet seen on hardware.

## Buzzer (2026-10-05)

The Extras page's jukebox (YouTube or MIDI to mission control's buzzer) was removed 2026-11-07
with the old UI, with `backend/music`, its `/api/music/*` handlers, yt-dlp and ffmpeg in the dev
image, `make midi-library`, `docs/buzzer-music.md` and `ARX_MC_BUZZER`. The wire command stays:
`CMD_BUZZER` (12), `BuzzerCommand` and its golden frames (`TestBuzzerGoldenFrames`); nothing
sends it now.
