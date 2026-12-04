# Simulator: assumptions and open questions

The simulator (`backend/sim/`) runs the real cortex firmware. Everything around
it is a model, and this file says where each number comes from. Read it before
you trust a simulator result.

- **Sources** are the team's documents, as gathered in the Obsidian vault
  (`PST_Vault`): the INVICTUS II technical report and 2026 rework, the
  INVICTUS III Ground CDR and Propulsion PDR, and the 2026 propulsion and ground
  reports. The vault note that holds each source is named in brackets.
- **Estimate** means no document gives the value. It is a reasoned guess.
- **Question** means someone on the team can answer it, and the answer should
  replace the guess. Each section says who.

All values are in `DefaultConfig()` in `backend/sim/plant.go`. To see what the
plant does with them, run the report:

```bash
cd backend
SIM_REPORT=1 go test ./sim -run Report -v
```

It flies the INVICTUS II pad checklist end to end (static fire, a weak
regulator, a launch) and prints fill time, burn, Isp, apogee and the events.

Status: 2026-10-31, firmware `27e2b85`. Calibrated to the two cold flows of
2026-10-28 (section 1, *Cold flows*).

---

## 0. Which vehicle the simulator is

**INVICTUS II, as it is now** (answered by Alex, 2026-10-14). The firmware, ARX
and the simulator are all for INVICTUS II. That means the vehicle after the
changes made since EuRoC 2025 (the 2026 rework: new regulator, cleaner feed
line, new operating point), not the EuRoC configuration.

The INVICTUS III documents in the vault (Ground CDR, Propulsion PDR) describe
the next vehicle. They are not what the code targets. An INVICTUS III
configuration would need a 17.8 L tank, 60 bar at −15 °C, 300 bar N2, a 4.5 L or
larger N2 tank, a servo MV-17 main valve, a cavitating venturi, a 72 bar burst
disk and a 60 bar relief valve. Each is one number in `Config`, except the
venturi, which needs a model of its own.

The earlier values (a 7.8 L tank and a 15 minute fill) came from rough pad
observations. Alex said on 2026-10-14 that they were only estimates, so the
simulator does not calibrate to them.

## 1. Propulsion (Propulsion Department)

### Run tank

| Item | Value | Source |
|---|---|---|
| Volume | 9.0 L | INVICTUS II structural tank [INVICTUS II overview] |
| Height | 0.50 m | Estimate: 9 L in a 152 mm bore |
| Wall heat capacity | 3200 J/K | Estimate: about 3.5 kg of 6082-T6 |
| Wall to N2O heat transfer | 300 W/m²K wetted, 20 W/m²K dry, over 0.275 m² | Estimate: boiling against the wall, and natural convection in the vapour |
| Air to wall | 4 W/K | Estimate |
| Dip tube of the vent | ends at 90 % of the height | Ground CDR, upper feed U5B (10 % ullage) |

- **Question:** what is the real INVICTUS II tank volume? The rework says 7.46
  kg of liquid available at 0 °C, which fits 9 L.
- **Checked against the pad:** the coldest temperature reached in real
  fillings was about −20 °C (Alex, 2026-10-14). In the simulator the coldest
  probe reading in a fill is about −22 °C. The contents themselves dip much
  colder, about −65 °C, for the few seconds of the first flash into the warm,
  empty tank. The 4 s probe lag hides that dip, and a real probe is slow too
  (the TC84 rod has a "slow response"). Whether the liquid really gets that
  cold is not known; only the probes are checked.

### Pressurization

| Item | Value | Source |
|---|---|---|
| N2 tank (COPV) volume | 3 L | Alex, 2026-10-31. The INVICTUS III PDR needs at least 4.5 L at 275–300 bar. |
| N2 tank rating | 300 bar | Estimate |
| Regulator set point | 51 bar | INVICTUS II: "50 bar regulator". Set 1 bar above, because the regulator is set above the target by its losses [Oxidizer tank and pressurization]. **On 2026-10-28 it locked up at 47.2 bar**, which the cold-flow test uses. |
| Regulator, fully open | Cv 0.8 | Aqua Environment 873-D [Rocket feed system] |
| Regulator proportional band | 3 bar, on its own outlet | Cold flows: PI-UF drooped to 45.5 bar from a 47.2 bar lock-up under ~0.07 kg/s of N2 |
| "Weak regulator" fault | Cd·A 8.5e-7 m² | Fitted to the INVICTUS II cold flow: about 0.01 kg/s of N2 against about 0.02 kg/s of demand (INV-PROP-NC-042) |
| Pressurizing valve and its line | Cv 0.4 | **Fitted:** in both cold flows the tank sat 3.2 bar under PI-UF while the liquid flowed. The valve alone is Cv 1.6 (Ground upgrade sheet, April 2026); the rest is the line, or a dynamic drop at PI-LF. |
| Ullage out of equilibrium | of the space the draining liquid leaves, 35 % fills with N2O vapour and the regulator fills the rest with N2; the vapour catches up in 20 s once the draining stops | **Fitted** to cold flow 2. With an equilibrium ullage a 3 L COPV would have fallen about three times slower than on the pad (CoolProp: 0.14 kg of N2 left it in 3.5 s, where equilibrium needs 0.04 kg). |
| N2 compressibility | Z(p, T), fitted to CoolProp over 170–340 K and 1–320 bar (1.4 % above 200 K) | Since 2026-10-31. Before, a room-temperature fit, which read a COPV chilled by its blowdown 5–10 % light. |

- **Answered:** the regulator to be used now is the **873-D** (Alex,
  2026-10-14). That is the default. The "weak regulator" fault is the old
  INVICTUS II one, kept for training.
- **Question:** the 873-D flow under load is taken from its catalogue (Cv 0.8).
  The old regulator flowed far below its catalogue value. Measure the new one
  before trusting the burn pressure.
- **Consequence to check on the pad:** a regulator sized for the burn fills an
  empty tank very fast. Pre Pressurize with the checklist band (7/5 bar)
  overshoots to about 11 bar before the servo valve closes, and cortex vents it
  back. INVICTUS II's 7/5 band worked with its weak regulator. Is the overshoot
  real, and does it matter?
- **Consequence:** since `480a9f3` cortex keeps the pressurizing valve open
  through `STATE_LAUNCH`. Cortex never leaves that state (there is no flight
  detection). After burnout, the N2 tank therefore blows down through the empty
  tank and the engine. In the simulator that empties a 150 bar N2 tank in a few
  seconds. This is what the current firmware does.

### Engine

| Item | Value | Source |
|---|---|---|
| Main valve | Kv 4.1 | INVICTUS II NC solenoid main valve [INVICTUS II fluid system and GSE] |
| Injector | 30 × Ø1.25 mm, Cd 0.73 | The new plate (Alex, 2026-10-31). Cd from Lino's Ansys CFD; a typical plate is about 0.6, which the fitted feed line absorbs. |
| Feed line between them | Cd·A 4.5e-5 m² | **Fitted** to cold flow 2: 7.1 kg out in 5.9 s, the injector spraying straight into the air (no chamber on the stand, Alex 2026-10-31). Only the series total of valve, line and plate is measured (about 22 mm²); how it splits is not. |
| Injector flow model | Dyer NHNE, weights the right way round | INVICTUS II motor analysis, May 2025. The published code had the weights swapped. |
| Nozzle | throat Ø36.2 mm, ε 4.3, γ 1.22 | The new nozzle, which the next hot fire uses (Alex, 2026-10-31). γ is an estimate. |
| Nozzle flow separation | exit pressure floored at 0.4 atm | Summerfield criterion |
| c* | 1500 m/s | Estimate near the PDR's 1538 m/s (η 0.94) |
| Fuel | paraffin, 900 kg/m³, ṙ = 0.132·G^0.555 mm/s | INVICTUS II motor analysis, May 2025. That fit was for the INVICTUS 1.0 grain. |
| Grain | round port Ø50 mm, outer Ø113 mm, 0.30 m long (2.18 kg) | **Estimate.** A round-port stand-in for the six-point star, sized to the rework's 2.18 kg grain and 115 mm liner. It gives the rework design point: 1.39 kg/s of N2O, O/F 6.5. |
| Igniter | burns 5 s | Estimate (135 g KNO3/sorbitol) |

What these give (from the report, 2026-10-31): a peak of about 2.5 kN and
17 bar in the chamber for about 6 s of liquid, then a long gas tail (the
report's burn is about 11 s at Isp about 190 s). Off the rail at 26 m/s (EuRoC asks 30). Before the cold flows the same
report gave 3.3 kN for 5.6 s and 37 bar. The rework predicted 25 bar Pc, O/F
6.5, a 5.2 s burn, Isp 223.1 s and about 3.5 kN.

- **Answered:** there were **no hot fires in 2026** (Alex, 2026-10-14). The
  engine numbers are predictions with nothing measured behind them since the
  INVICTUS II hot fire after EuRoC 2025, which gave 9–10 bar and 0.9–1.0 kN
  with the old feed line and regulator. The feed line Cd·A, c* and γ should be
  fitted to the first hot fire.
- **Answered:** the next hot fire uses the new plate (30 × Ø1.25 mm) and the
  new nozzle (Alex, 2026-10-31).

### Cold flows of 2026-10-28

The first N2O through the vehicle since the rework, logged by ARX
(`log_28_10_2026_163026.csv` and `_184020.csv`). `backend/sim/coldflow_test.go`
sets the pad as each run began, opens the main valve and compares the tank,
the COPV and PI-UF every 0.5 s with the logs. Run 2 is held: the liquid runs
out at 5.9 s (pad: 5.9 s, from the video), with an rms error of 3–5 bar (the
model's COPV falls a little fast on the plateau and slow in the blowdown).
`SIM_FIT=1 go test ./sim -run Fit -v` refits after the next test.

- **Run 2** (the reference): N2O fill closed by hand, liquid at 6.6 °C, tank
  47.2 bar, COPV 110 bar. The regulated plateau lasted 3.5 s, then the COPV
  fell under the regulator and both blew down with the tank.
- **Run 1** is not reproduced. Its liquid lasted about 7.5 s, 2 s longer than
  the simulator gives from the same tank, while the COPV fell at the same rate
  as in run 2 (so the volume flow was the same). The N2O fill valve had not
  sealed, with the bottle open behind it, but even fully open the fill path
  adds only a fraction of a second in the model. **Question:** was the tank
  heavier than run 2's, or did the bottle feed it faster than the model's fill
  path allows?
- **Consequence:** in a hot fire (the chamber pushing back, about 1.1 kg/s)
  150 bar in the 3 L COPV keeps the tank above about 40 bar while the liquid
  lasts; 300 bar adds only 1–2 bar. What holds the tank down is the
  pressurizing path (regulator, valve and line), which droops it 5–10 bar
  under the set point at a burn's flow.
- **Question:** is there a chamber thermocouple, and how fast does it cool?
  `STATE_ABORT` opens the abort valve only while `chamber_temp` < 300 °C. The
  simulator cools the chamber with a 90 s time constant (an estimate). An abort
  shortly after a burn therefore waits for the chamber to cool before the abort
  valve opens. The instrumentation plan has no chamber thermocouple at all.
- O/F drifts through the burn. c* does not follow it: the simulator keeps c*
  constant.

## 2. Ground systems (Ground Department)

### Relief devices (INVICTUS II values)

| Item | Value | Source |
|---|---|---|
| Relief valve (VPR-2) | cracks at 55 bar, fully open at 60.5 bar, reseats at 52 bar, Cv 0.35 | 55 bar from the INVICTUS II report. Cv and reseat are estimates (Swagelok proportional relief). |
| Burst disk | 59.5 bar ± 5 %, drawn at random for each run | INVICTUS II COTS disk |
| Burst disk flow | Ø6 mm, Cd 0.6 | Estimate |

- Ox safety is 52 bar (firmware, since 2026-11-22), 3 bar under the 55 bar relief valve here.
  On INVICTUS II both opened at 55. For INVICTUS III the order was given as 55 / 60 / 72 bar.
- A burst disk stays open until the instructor fits a new one (instructor
  drawer).

### Filling station

| Item | Value | Source |
|---|---|---|
| N2 supply bottle | 50 L, 200 bar | INVICTUS II ("open to 200 bar"). A 50 L size is an estimate. |
| N2O supply bottle | 40 L, 30 kg N2O, 50 kg empty, upside down | **Estimate:** a standard 40 L cylinder at a 0.75 fill ratio. The vault has no bottle data. |
| N2O fill path | fill valve Cv 1 (estimate), QD coupling Cv 2.2, check valve Cv 0.67; the needle valve not throttling | QD and check valve from the Ground CDR. The pad filled in about a minute on 2026-10-28 (run 2: 57 s from fill open to full, the vent open after 15.5 s), which needs the needle valve well open. |
| Resulting fill | about 1 minute, 6.9 kg | Result; `TestAFillTakesAboutAMinute` holds it to run 2 |
| N2 fill path | Cd·A 3e-7 m² | Estimate |
| Vent | Cd·A 1.2e-6 m² (Ø1.6 mm, Cd 0.6) | INV-PROP-VENT-001 |
| Abort valve | Kv 0.15, **normally open** | INVICTUS II VSA1 (R2IC). INVICTUS III uses Kv 0.47. |
| Purge | lines bleed down with a 2 s time constant | Estimate |
| Leaky purge (fault) | a purge that does not seal bleeds its line through the seat with a 3000 s time constant (~0.011 bar/s at 35 bar, ~7x the leak test's 1 bar / 10 min line); other leaky valves stop at 50 % open | Chosen for the leak test, not measured (2026-11-26) |
| Leaky fill (fault) | stops at 50 % travel (`LeakOpen`, run 1's N2O fill); its line feeds the rocket at no less than the rocket's pressure, or, dead-ended, fills to the bottle with a time constant of 2 s / opening (4 s solenoid, 8 s servo) | Line behaviour chosen 2026-11-26, not measured |

- **Answered by the log:** the needle valves were not throttling on
  2026-10-28; a fill took about a minute. The INVICTUS II checklist budgets 60
  minutes for the whole fill.
- **Consequence:** a fast fill boils off less, so the tank ends warmer than
  with a slow one (the report: 42 bar and 13 °C with a 20 °C bottle). On the pad
  the tank sat near 28 bar after run 2's fill. The tank temperatures were not
  logged (T1–T5 unrouted), so this is not checked.
- **Fault "Valve doesn't seal":** a valve told to close stops at 50 % of its
  travel (25 % of its flow area). On 2026-10-28 the N2O fill servo did this
  after 552.5 s. The fault on 21 Oct, the servo slipping off the valve's gear,
  is the existing stuck-valve fault.
- **Answered (X15 in the vault):** the vent and abort valves work at 60 bar
  (Alex, 2026-10-14), so the R2G data-sheet limits do not apply to the fitted
  parts. The simulator lets them open at any tank pressure.
- **Question (X2 in the vault):** the abort valve is normally open. The
  simulator assumes that the hydra's "closed" output keeps it energized and
  closed, and that a hydra that **loses power** lets it open and dump the tank.
  This is what the "Board loses power" fault does for `HYDRA_LF`. Confirm the
  output stage.

### Quick disconnects

| Item | Value | Source |
|---|---|---|
| QD branch | 10 bar, from the N2 supply | Ground CDR / INVICTUS II |
| Release needs | the QD valve held open ≥ 0.5 s, the branch ≥ 6 bar, the hose ≤ 10 bar | 10 bar is an estimate. The CDR releases only at 0 bar. The 2025 PEC said that a release with 10–15 bar in the hose "can be necessary" and never tested one. |
| A released hose | sealed by the coupling's poppet; it holds its pressure until purged | Estimate (NV / ISO B couplings) |

- **Question:** what hose pressure does a release survive?
- **Answered:** **purge first, then release the QDs** (Alex, 2026-10-14). The
  lessons follow this order. The INVICTUS II checklist PDF shows the opposite
  order; it is out of date on this point. Confirmed 2026-11-07, for the static
  fire too: fill valves closed, purge valves open, then the QDs.
- **Answered (Alex, 2026-11-07):** P1 N2 sees a purge and P2 N2O does not. The sim's
  P1 N2 reads the line past the fill valve, as it read 0 before a fill on 2026-10-28.

### Launch rail

| Item | Value | Source |
|---|---|---|
| Rail | 12 m, vertical | 12 m from INVICTUS II. The 84° EuRoC angle is not modelled (1-D flight). |
| HDRM shear pins | the rocket leaves only above 2050 N of thrust | INVICTUS II: two M5 PA612-CF pins break at about 2000–2100 N |
| Rail-exit speed | reported as an event (EuRoC asks for 30 m/s) | — |

- **Question:** is the HDRM still used? A motor that cannot break the pins
  burns on the rail. The simulator reports this as an event.

## 3. Structures and recovery

| Item | Value | Source |
|---|---|---|
| Dry mass | 44 kg (without N2O, fuel or N2) | Estimate from "about 55 kg wet measured in 2026". The final report said 47.5 kg wet. |
| Drag | Cd 0.45 subsonic, rising to 0.70 at Mach 1.05, 0.55 supersonic; 160 mm reference | **Estimate**, shape only. The INVICTUS II RASAero curve is not in the vault. |
| Atmosphere | ISA troposphere | — |
| Drogue | 31 m/s from apogee | INVICTUS II recovery (41.5 kg row) |
| Main | 7 m/s below 450 m AGL | Same |

With these the launch reaches about 3.9 km and leaves the rail at about 35
m/s. The rework predicted 3.65 km and more than 31 m/s.

- **Question:** the measured dry mass and the drag curve.

## 4. Avionics and sensors (Electronics, Software)

| Item | Value | Source |
|---|---|---|
| Pressure transducers | zero +0.14 bar (σ 0.1 % FS), span σ 0.2 %, noise 0.05 % FS rms, saturate just above FS | 0.14 bar from the bench. The spreads follow the WIKA A-10 data sheet (±0.5 % accuracy, zero ≤ 0.2 %). The noise is an estimate. |
| Full scale per signal | cortex's own `PRESSURE_SPECS` | Firmware |
| Open wire | the ADS1115 input floats near 0.25 V: "no reading" on a live-zero sensor, a steady ~5 bar on the 0–5 V QD sensor | Bench data [Pressure decode] |
| Hydra sampling | inputs read every 50 ms; a poll returns the last reading | `HYDRA_SENSORS_POLL_MS` |
| Thermocouples | MAX31855 quarter-degree steps, σ 0.5 °C fixed error, 0.1 °C noise; tank probes lag 4 s | The lag is an estimate (the TC84 rod has a "slow response") |
| Probe heights | T1 at 90 %, then 70, 50, 30, T5 at 10 % of the tank | Alex, 2026-09-20. INVICTUS II had three probes on the upper feed and two on the lower. |
| T2 (N2O line) | upstream of the fill valve: it reads the supply while liquid flows | INVICTUS II station drawing. On the INVICTUS III drawing T2 is **downstream**. The 2 °C / 7 °C fill band only makes sense upstream. |
| T1 (N2 line) | cools by Joule–Thomson (0.2 K/bar) while N2 flows | Estimate |
| Load cells | HX711, `get_units(10)`: thrust at 80 SPS, scales at 10 SPS | The rates are estimates. The lift scales are 1.0 in the firmware: **the simulator assumes calibrated cells.** |
| Tank scale | stand: the tank's N2O and N2; rail: the whole rocket against an empty tare | Estimate |
| Thrust cells | three, 34/33/33 % of the thrust | Estimate |
| `PRESSURE_REG_OUT` (was `PRESSURE_TANK_TOP`) | the N2 line below the regulator, above the pressurizing valve | **Answered 2026-10-22 (Alex):** PI-UF is on the N2 side, not in the tank; PI-LF is the tank's only transducer. |
| Tank transducer range | 100 bar, as cortex decodes it | **Question (Y2):** the instrumentation plan specifies 250 bar parts. Cortex would then read 40 % of the truth. |

- **Firmware note:** after a hydra restarts with all valves commanded closed,
  cortex does not send the servo angles again until a valve changes, because
  the report matches. Its servo channels get no pulse. The simulator does the
  same: a servo on a hydra with no angles, or an unpowered one, holds its
  position.
- The ARX `set_outputs` bring-up command is still 5 bytes. Since `b6427c5`
  the hydra needs 9 and ignores it. The simulator does not use this command.

## 5. Procedures (the training lessons)

The lessons now use the INVICTUS II checklist bands: Pre Pressurize 7/5 bar,
Fill N2O 38/35 bar with 2/7 °C, Post Pressurize 52/50 bar (the checklist
said 55; ox safety now vents at 52). The exception is the
N2 fill, which goes to 150 bar, not the checklist's 200: a 200 bar supply
bottle cannot quite reach 200 bar in the N2 tank.

- **Question:** what is the approved INVICTUS III pad procedure? The lessons
  are not one. They should follow it once it exists.
- **Question:** the checklist stopped the N2O fill at 6.5 kg on the bottle
  scale. The firmware has no mass target, so the lessons stop on the white
  plume (X14).

## 6. What the simulator does not model

- Two-phase flow in the fill line, or flashing in the feed line upstream of the
  main valve. That flashing was INVICTUS II's main loss.
- Stratification in the tank. Each probe reads the liquid or the vapour at one
  temperature.
- N2 dissolving into the N2O.
- Water hammer, and the pressure drop of the fill hose. Valve leakage only as
  the "Valve doesn't seal" fault.
- 2-D flight, wind, weathercocking and the rail angle.
- The radio link beyond a free-space loss with altitude.
- Thermal effects on the electronics, battery state, and servo current or
  stall.
