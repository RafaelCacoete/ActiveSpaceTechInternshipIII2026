package sim

import (
	"fmt"
	"math"
	"os"
	"strings"
	"testing"

	"missioncontrol/backend/models/valve"
)

// The cold flows of 2026-10-28, the first N2O through INVICTUS II since the
// rework (new 30-hole plate, new nozzle). Both started with the run tank full
// of liquid to the vent's dip tube and the pressurizing valve open, then the
// main valve opened; the transducers below are 0.5 s samples from that
// moment (ARX logs log_28_10_2026_184020.csv and _163026.csv, bar gauge).
//
// Run 2 is the reference: the N2O fill was isolated by hand, so nothing but
// the main valve moved the tank. The liquid ran out 5.9 s after the main
// opened (the hiss stops on the video). Run 1 leaked through the N2O fill
// valve, which had not sealed, so it is checked only loosely.
type coldFlowRun struct {
	name      string
	liquidC   float64 // the liquid's temperature: saturated at the fill line's pressure
	tankBar   float64 // tank before the main opened
	copvBar   float64
	regBar    float64 // the regulator's lock-up that day (PI-UF with the tank shut)
	ambientC  float64
	bottleC   float64 // the N2O bottle, when its fill valve leaked
	liquidS   float64 // s from main open until the liquid ran out
	liquidTol float64
	tank      []float64 // PI-LF, every 0.5 s from main open
	copv      []float64
	regOut    []float64 // PI-UF
}

var coldFlow2 = coldFlowRun{
	name: "run 2 (18:40)", liquidC: 6.6, tankBar: 47.2, copvBar: 110.2, regBar: 47.2, ambientC: 15,
	liquidS: 5.9, liquidTol: 0.5,
	tank:   []float64{47.2, 43.7, 42.5, 42.4, 42.2, 42.2, 42.2, 41.8, 38.8, 35.0, 30.2, 27.8, 24.0, 21.2, 18.0, 16.0, 13.5, 12.5, 11.4, 11.3, 10.0, 8.0, 6.8, 6.0},
	copv:   []float64{110.3, 103.9, 95.8, 85.6, 78.1, 69.0, 61.0, 55.4, 46.1, 40.8, 35.2, 30.7, 27.8, 24.3, 22.0, 19.3, 17.3, 15.2, 13.3, 12.0, 10.7, 9.9, 8.7, 7.8},
	regOut: []float64{47.2, 45.6, 45.5, 45.4, 45.3, 45.1, 44.8, 44.4, 43.1, 38.7, 33.6, 29.2, 26.5, 23.0, 20.6, 17.8, 15.9, 13.8, 12.0, 10.9, 9.5, 8.7, 7.7, 6.8},
}

// Run 1: the tank was topped up from the bottle to 48.5 bar (above the
// regulator's lock-up) with warmer liquid, and the leaking fill valve kept
// feeding it. The ox flowed for about 8 s.
var coldFlow1 = coldFlowRun{
	name: "run 1 (16:30)", liquidC: 15, tankBar: 48.5, copvBar: 139.9, regBar: 47.2, ambientC: 18, bottleC: 16.5,
	liquidS: 8, liquidTol: 1.5,
	tank:   []float64{48.6, 42.7, 42.9, 42.8, 42.8, 42.6, 42.7, 42.5, 42.3, 42.4, 42.3, 41.9, 41.8, 41.6, 41.0, 38.4, 34.9, 30.3, 27.2, 24.3, 22.8, 22.9, 20.0, 16.8},
	copv:   []float64{139.9, 131.7, 120.4, 112.3, 101.9, 92.4, 85.5, 77.0, 71.0, 63.4, 58.6, 52.7, 47.4, 44.3, 42.1, 40.5, 37.2, 33.2, 30.6, 27.3, 25.1, 22.6, 20.4, 19.0},
	regOut: []float64{48.5, 46.0, 46.0, 46.0, 45.9, 45.8, 45.7, 45.6, 45.4, 45.1, 44.9, 44.3, 44.0, 43.2, 41.6, 40.0, 36.3, 32.0, 29.2, 26.0, 23.9, 21.5, 19.4, 18.0},
}

type coldFlowResult struct {
	liquidS            float64
	tank, copv, regOut []float64
	peakFlow, ox0      float64
	rmsTank, rmsCOPV   float64
	rmsRegOut          float64
}

// flyColdFlow sets the pad as the run began and opens the main valve.
func flyColdFlow(cfg Config, r coldFlowRun) coldFlowResult {
	cfg.AmbientC, cfg.RegulatorSetBar = r.ambientC, r.regBar
	// No chamber on the stand: the injector sprayed straight into the air
	// (Alex, 2026-10-31), so nothing pushes back on it.
	cfg.CstarColdMs = 0
	p := NewPlant(cfg, 1, true)
	t := r.liquidC + kelvin
	// Full to the dip tube, saturated at the liquid's temperature, the wall
	// chilled with it; N2 in the ullage makes up the rest of the pressure.
	v := cfg.OxTankL / 1000
	fill := cfg.VentTubeLevel
	m := fill*v*n2oRhoL(t) + (1-fill)*v*n2oRhoV(t)
	p.Ox = newVessel(v, m, t, cfg.TankWallJK, cfg.TankAreaM2*cfg.WallHLiquid)
	_, ullage, pN2O, _ := p.ox()
	p.UllageN2 = math.Max(0, r.tankBar*1e5+atmosphere-pN2O) * ullage / (n2R * t)
	amb := p.ambientK()
	p.COPV.M, p.COPV.T, p.COPV.Twall = p.COPV.massAt(r.copvBar*1e5+atmosphere, amb), amb, amb
	p.Command[valve.Pressurizing], p.Pos[valve.Pressurizing] = true, 1
	p.N2OConnected = false // run 2: the fill line was shut off by hand
	if r.bottleC != 0 {
		// Run 1: the fill valve was told to close and did not seal, with the
		// bottle still open behind it.
		p.N2OConnected = true
		p.Bottle = newVessel(cfg.N2OBottleL/1000, 15, r.bottleC+kelvin, 24000, 150)
		p.Faults.LeakyValve[valve.N2OFill] = true
		p.Pos[valve.N2OFill] = cfg.LeakOpen
	}
	p.Command[valve.Main] = true

	res := coldFlowResult{liquidS: math.NaN(), ox0: p.Ox.liquid()}
	g := func(pa float64) float64 { return (pa - atmosphere) / 1e5 }
	n := len(r.tank)
	for i := 0; i <= int(float64(n-1)*0.5/dt)+1; i++ {
		if i%int(0.5/dt) == 0 && len(res.tank) < n {
			res.tank = append(res.tank, g(p.TankPressure()))
			res.copv = append(res.copv, g(p.COPVPressure()))
			res.regOut = append(res.regOut, g(p.RegulatorOutlet()))
		}
		p.Step()
		res.peakFlow = math.Max(res.peakFlow, p.OxFlow)
		if math.IsNaN(res.liquidS) && p.Ox.liquid() <= 0 {
			res.liquidS = p.T
		}
	}
	rms := func(a, b []float64) float64 {
		s := 0.0
		for i := range a {
			s += (a[i] - b[i]) * (a[i] - b[i])
		}
		return math.Sqrt(s / float64(len(a)))
	}
	res.rmsTank, res.rmsCOPV, res.rmsRegOut = rms(res.tank, r.tank), rms(res.copv, r.copv), rms(res.regOut, r.regOut)
	return res
}

func (res coldFlowResult) String() string {
	var b strings.Builder
	fmt.Fprintf(&b, "liquid %.1f kg out in %.2f s, peak %.2f kg/s; rms tank %.2f, COPV %.2f, PI-UF %.2f bar\n",
		res.ox0, res.liquidS, res.peakFlow, res.rmsTank, res.rmsCOPV, res.rmsRegOut)
	return b.String()
}

// The simulator, set as the pad was, empties the tank when the pad did and
// follows the transducers through the regulated plateau and the blowdown.
// Run 2 is held; run 1 is only logged: its liquid lasted about 2 s longer
// than the simulator can explain from what is known of it (see Unknowns.md).
func TestTheColdFlowsOf28October(t *testing.T) {
	cfg := DefaultConfig()
	for _, r := range []coldFlowRun{coldFlow2, coldFlow1} {
		res := flyColdFlow(cfg, r)
		t.Logf("%s: %s", r.name, res)
		if os.Getenv("SIM_REPORT") != "" {
			for i := range r.tank {
				t.Logf("  %4.1f s  tank %5.1f / %5.1f   COPV %5.1f / %5.1f   PI-UF %5.1f / %5.1f",
					float64(i)*0.5, res.tank[i], r.tank[i], res.copv[i], r.copv[i], res.regOut[i], r.regOut[i])
			}
		}
	}
	r := coldFlow2
	res := flyColdFlow(cfg, r)
	if math.Abs(res.liquidS-r.liquidS) > r.liquidTol {
		t.Errorf("%s: liquid ran out at %.2f s, the pad's at %.1f", r.name, res.liquidS, r.liquidS)
	}
	if res.rmsTank > 4 || res.rmsCOPV > 5.5 || res.rmsRegOut > 3.5 {
		t.Errorf("%s drifted from the log: %s", r.name, res)
	}
	// The plateau: the tank sits ~5 bar under the lock-up, PI-UF ~2 under it.
	if d := res.tank[4] - r.tank[4]; math.Abs(d) > 2 {
		t.Errorf("tank at 2 s: %.1f bar, the pad's %.1f", res.tank[4], r.tank[4])
	}
	if d := res.regOut[4] - r.regOut[4]; math.Abs(d) > 1.5 {
		t.Errorf("PI-UF at 2 s: %.1f bar, the pad's %.1f", res.regOut[4], r.regOut[4])
	}
}

// A run 2 fill: about a minute from empty to the dip tube (2026-10-28: fill
// opened at 247.9 s, vent at 263.4 s, closed full at 304.9 s), the tank near
// 40 bar before the vent opens.
func TestAFillTakesAboutAMinute(t *testing.T) {
	cfg := DefaultConfig()
	cfg.AmbientC = 15
	p := NewPlant(cfg, 1, true)
	p.Bottle = newVessel(cfg.N2OBottleL/1000, 20, 10+kelvin, 24000, 150)
	p.Command[valve.N2OFill] = true
	full, atVent := math.NaN(), 0.0
	for i := 0; i < int(300/dt) && math.IsNaN(full); i++ {
		if p.T >= 15.5 && !p.Command[valve.Vent] {
			atVent = gauge(p.TankPressure())
			p.Command[valve.Vent] = true
		}
		p.Step()
		if p.LiquidLevel() >= cfg.VentTubeLevel {
			full = p.T
		}
	}
	t.Logf("full at %.0f s, %.1f kg; %.1f bar when the vent opened", full, p.Ox.M, atVent)
	if !(full > 40 && full < 80) {
		t.Errorf("full at %.0f s, the pad's 57 s", full)
	}
}

// A scratch fit, not a check: SIM_FIT=1 go test ./sim -run Fit -v.
func TestFitColdFlow(t *testing.T) {
	if os.Getenv("SIM_FIT") == "" {
		t.Skip("SIM_FIT=1 to fit")
	}
	base := DefaultConfig()
	best, bestCfg := math.Inf(1), base
	for _, feed := range []float64{3.5e-5, 4e-5, 4.5e-5, 5e-5} {
		for _, copv := range []float64{3} {
			for _, press := range []float64{0.3, 0.4, 0.5, 0.6} {
				for _, tau := range []float64{0.25, 0.35, 0.45} {
					cfg := base
					cfg.FeedCdA, cfg.COPVL, cfg.PressurizingCdA, cfg.UllageEvapFrac = feed, copv, cvToCdA(press), tau
					r := flyColdFlow(cfg, coldFlow2)
					score := r.rmsTank + r.rmsCOPV/2 + r.rmsRegOut + 4*math.Abs(r.liquidS-coldFlow2.liquidS)
					if score < best {
						best, bestCfg = score, cfg
						t.Logf("feed %.1e copv %.1f L press Cv %.2f frac %.2f: %s", feed, copv, press, tau, r)
					}
				}
			}
		}
	}
	_, _ = best, bestCfg
}
