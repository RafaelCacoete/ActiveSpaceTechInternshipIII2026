# ARX

ARX is the ground station for INVICTUS: the screen the team uses to fill, arm, fire and
follow the rocket. It also has a **simulator** with an operator-training course, so you can
learn and practise without any hardware.

You only need to install one program, **Docker**, and download ARX. Everything else is
handled for you.

---

## 1. Install Docker (once)

| Your computer | What to install |
|---|---|
| **Windows** | [Docker Desktop for Windows](https://docs.docker.com/desktop/setup/install/windows-install/). Restart if it asks. |
| **macOS** | [Docker Desktop for Mac](https://docs.docker.com/desktop/setup/install/mac-install/). Pick *Apple chip* or *Intel chip* to match your Mac. |
| **Linux** | [Docker Engine](https://docs.docker.com/engine/install/) (or Docker Desktop). Then run `sudo usermod -aG docker,dialout $USER` and log out and back in. |

Open Docker Desktop once and wait until it says it is running. On Windows and macOS, Docker
must be running every time you use ARX.

## 2. Download ARX (once)

- **The easy way:** on the GitHub page, click the green **Code** button → **Download ZIP**,
  then unzip it somewhere you will find it again, such as your Documents folder.
- **If you use git:** `git clone https://github.com/PortoSpaceTeamNI/ARX.git`

## 3. Start ARX

| Your computer | How to start |
|---|---|
| **Windows** | Open the ARX folder and **double-click `run.cmd`**. |
| **macOS** | Open the ARX folder and **double-click `run.command`**. |
| **Linux** | Open a terminal in the ARX folder and type `sh run.sh`. |

A window with text opens. **Leave it open.** That window *is* ARX running.

- **The first start takes a few minutes** while ARX gets ready. Later starts take seconds.
- When it is ready, your browser opens **http://localhost:3000** on its own. If it doesn't,
  open that address yourself.
- **Windows only:** the first time, Windows asks for administrator permission to let ARX
  through the firewall. Say **Yes**.

**To stop ARX**, click the text window and press **Ctrl + C**, or just close the window.

### At the launch site (no internet)

ARX runs with no internet once it has **started once with internet on that computer**: the
first start downloads everything it needs and keeps it. If a start can't download an update,
it says so and starts the version it already has.

The **map** is the exception: it only has the places it has already shown. Before going out,
with internet, fetch the launch site's map (developers:
`make map-tiles LAT=.. LON=..`). Without it ARX still shows the GPS position as numbers.

The **Extras** page's YouTube songs need internet; the MIDI library and uploads don't.

## 4. Using it

### With the rocket (live)
1. Plug mission control (the USB ground board) into your computer. ARX finds it by itself
   within a few seconds: **Connection Status** in the Telemetry panel turns **On**. (The dot
   at the top right is different: green means the page is talking to ARX.)
2. ARX starts in *watching* mode: you can see everything but cannot command anything. To
   take control, click the **padlock** at the top and type the control password (ask the
   team). Only one person can hold control at a time.

### Without hardware: the Simulator
Click **SIMULATOR** in the top bar. A new tab opens with a simulated pad, running the
rocket's real flight software. Nothing you do there reaches the real rocket. Choose:

- **Operator training**: a step-by-step course of nine chapters, from finding your way
  around to a static fire, handling failures, and a full launch. A coach card tells you
  what to do and why.
- **Practice**: fly it yourself. Pick a free simulation to experiment, or a *marked run*
  that can throw failures at you and gives you a score and a debrief at the end.

Type your name on the training page and your progress is saved.

### After a test: Analysis
Recording starts with the round **record** button in the top bar. **ANALYSIS** lists every
recording. Click one to see all its charts (drag on a chart to zoom in), the events ARX
found, and a summary. **Replay** opens the recording in its own tab, exactly as it
looked live.

---

## If something goes wrong

| What you see | What to do |
|---|---|
| "Docker is not installed / not running" | Install Docker (step 1), or open Docker Desktop and wait until it is running. Then start ARX again. |
| **macOS:** "run.command cannot be opened because it is from an unidentified developer" | Right-click `run.command` → **Open** → **Open**. You only need to do this once. |
| **macOS:** double-clicking `run.command` does nothing | Open **Terminal**, type `sh ` (with a space), drag `run.sh` from the ARX folder into the Terminal window, and press Enter. |
| **Windows:** "Windows protected your PC" | Click **More info** → **Run anyway**. |
| The dot at the top right stays **red** | **Windows:** you probably said *No* to the firewall question. Close ARX and start it again, then say Yes. **All:** make sure the text window is still open. |
| The board is plugged in but Connection Status stays **Off** | Close any other program using it (Arduino IDE serial monitor, PuTTY, another ARX). Unplug it and plug it back in. **Linux:** make sure you ran the `usermod` command in step 1 and logged out and back in. |
| "address already in use" / port 8080 | ARX is already running somewhere, maybe in another window. Close it, or restart the computer. |
| The page looks broken after an update | Stop ARX and start it again. It rebuilds what changed. |

To **update ARX**, download the ZIP again (or run `git pull`) and start it as usual.

---

## For developers

Everything runs in Docker with live reload:

```
make up        # frontend on :3000, backend on :8080; Ctrl+C to stop
make down
```

On Linux with Docker Engine the backend container can reach the USB port. Docker Desktop
(macOS, Windows, and Linux if you use it there) cannot pass USB into containers, which is why
`run.sh` / `run.ps1` build the backend in Docker and run it on the host. Running natively
needs Go and Node:

```
cd backend  && go run .
cd frontend && BACKEND_URL=http://localhost:8080 npm run dev
```

Checks:

```
cd backend  && go vet ./... && go test ./...
cd frontend && npx biome check src && npx tsc --noEmit -p tsconfig.app.json && npx vitest run
```

The simulator's cortex is the flight firmware compiled to WebAssembly: after the firmware's
packet format changes, rebuild it with `make sim-wasm` (needs Docker and `../INV2_Firmware`).
How everything fits together is in [`CLAUDE.md`](CLAUDE.md).

### TODO
- [X] Home Page
- [X] Tabs para outras páginas: Debug
- [X] Página de config para configurar as os atuadores das hydras a cada válvula
- [X] Gráficos no frontend (desenhados na página, sem Grafana)
- [X] Página Principal pra selecionar o modo
- [X] Poder configurar layouts
- [X] API Maps para coordenadas gps
- [X] Diagrama 3d do rocket
- [X] Simulador, treino de operadores e análise pós-missão
- [ ] Mapeamento dos bar e temp para estado do óxido nitroso
- [ ] Escrever para 2 ficheiros (ter um backup de logs) para evitar ficheiros corrompidos
