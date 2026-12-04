package sim

import (
	"math"
	"math/rand"

	"missioncontrol/backend/models/valve"
)

// Config is the physical rocket and pad. Every number has its source beside
// it; where there is none, it is an estimate and ARX/Unknowns.md says so. The
// vehicle is INVICTUS II as it is now, after the 2026 rework -- the one the
// firmware and ARX are written for (Alex, 2026-10-14): a 9 L structural tank,
// 200 bar N2, the 873-D dome regulator, the solenoid main valve, the new
// 30-hole injector and the new nozzle. It has not hot-fired since the rework,
// so the engine is a prediction; the feed and the pressurant are fitted to the
// cold flows of 2026-10-28 (coldflow_test.go). The vault (PST_Vault) has the documents behind each
// value.
type Config struct {
	AmbientC float64

	// Run tank.
	OxTankL        float64 // INVICTUS II structural tank, 9 L
	OxTankHeight   float64 // m: 9 L in a 152 mm bore
	TankWallJK     float64 // J/K: about 3.5 kg of 6082-T6
	TankAreaM2     float64 // inner wall area: a 152 mm bore, 0.5 m long, two ends
	WallHLiquid    float64 // W/(m^2 K) where liquid wets the wall: boiling against it
	WallHVapour    float64 // W/(m^2 K) where only vapour touches it
	TankAirHA      float64 // W/K air to wall: natural convection and radiation on ~0.3 m^2
	VentTubeLevel  float64 // the vent dip tube ends at 10 % ullage (Ground CDR, upper feed U5B)
	UllageEvapFrac float64 // of the space draining liquid leaves, the part N2O vapour fills (fitted, 2026-10-28; 1 = equilibrium)
	UllageEvapTauS float64 // s for the ullage's N2O vapour to catch up once the draining stops

	// Pressurant.
	COPVL           float64 // the rocket's N2 tank, L: 3 L (Alex, 2026-10-31)
	COPVRatingBar   float64
	RegulatorSetBar float64 // dome regulator outlet, gauge: "50 bar regulator" + its losses
	RegulatorCdA    float64 // m^2, fully open: Aqua Environment 873-D, Cv 0.8 (the one fitted now)
	RegulatorWeak   float64 // m^2: the old INVICTUS II regulator as measured (~0.01 kg/s, INV-PROP-NC-042)
	RegulatorBand   float64 // bar from lock-up to fully open: the droop
	PressurizingCdA float64 // m^2: servo ball valve (Cv 1.6) and its line, fitted to the cold flows' drop

	// Relief devices on the run tank (INVICTUS II values).
	ReliefSetBar, ReliefReseatBar float64 // VPR-2, 55 bar
	ReliefCdA                     float64 // proportional relief, Cv ~0.35
	BurstDiskBar, BurstDiskSpread float64 // COTS disk, 59.5 bar +-5 %
	BurstDiskCdA                  float64

	// Vehicle and flight.
	DryMassKg float64 // without N2O, fuel or N2: ~55 kg wet measured in 2026
	RefAreaM2 float64 // 160 mm airframe
	RailM     float64 // launch rail length
	ShearPinN float64 // HDRM shear pins break at ~2000-2100 N of thrust; 0 for none
	DrogueMs  float64 // descent under the drogue (INVICTUS II recovery, 41.5 kg)
	MainMs    float64 // descent under the main
	MainAltM  float64 // main deploys at this height AGL

	// Motor.
	GrainLenM, PortDiaM, GrainOutDiaM float64 // round-port stand-in for the star grain
	FuelRho                           float64 // paraffin
	RegA, RegN                        float64 // rdot = a*G^n, mm/s
	CstarMs                           float64 // real c* (PDR: 1538 m/s at eta 0.94)
	CstarColdMs                       float64 // a cold N2O flow through the throat
	ThroatM2, Expansion, Gamma        float64 // the new nozzle: throat 36.2 mm, eps 4.3
	MainValveCdA                      float64 // INVICTUS II main valve: NC solenoid, Kv 4.1
	InjectorCdA                       float64 // new plate: 30 holes of 1.25 mm, Cd 0.73 (CFD)
	FeedCdA                           float64 // the line between them: fitted to cold flow 2; see Unknowns
	IgniterS                          float64 // s the igniter burns

	// Filling station.
	N2BottleL, N2BottleBar                  float64
	N2OBottleKg, N2OBottleL, N2OBottleTare  float64 // a standard 40 L cylinder of 30 kg
	QDSupplyBar, QDMinBar, QDReleaseMaxLine float64 // the QD branch, and what a release needs

	// Discharge areas, Cd*A in m^2.
	N2FillCdA, N2OFillCdA, VentCdA, AbortCdA float64
	PurgeTauS                                float64 // s for a purge to bleed a line down
	// s for a purge that does not seal (fault leaky_valve) to bleed a line
	// down through its seat. Not LeakOpen: half open empties a gas line in
	// seconds, too fast for the leak test to measure. Chosen, not measured.
	PurgeSeatLeakTauS float64

	// Valves.
	AbortNormallyOpen bool    // VSA-1 / VSA1: a NO solenoid, open when unpowered
	SolenoidS, ServoS float64 // full travel, s
	LeakOpen          float64 // where a leaky valve stops when closed: run 1's N2O fill, 2026-10-28

	// Sensors.
	PressureNoiseFS float64 // rms noise as a fraction of full scale
	PressureZeroBar float64 // what a powered A-10 reads at atmosphere (bench, 2026)
	PressureZeroFS  float64 // spread of the zero, fraction of full scale (A-10: <=0.2 %)
	PressureGainFS  float64 // spread of the span error
	ProbeTauS       float64 // tank thermocouple lag (TC84 rod: "slow response")
	ProbeSpreadC    float64 // fixed error per thermocouple (type K)
	InjectorTauS    float64
	ChamberHeatTauS float64
	ChamberCoolTauS float64 // a chamber holds its heat long after burnout
	ThrustCellSPS   float64 // HX711 rate on the thrust lift
	ScaleSPS        float64 // HX711 rate on the bottle and tank lifts
	LoadcellAvg     int     // get_units(10)
	LoadcellNoiseKg float64
}

// DefaultConfig is the pad as best the vault describes it (2026-10-14), fitted
// to the cold flows of 2026-10-28.
func DefaultConfig() Config {
	return Config{
		AmbientC: 20,

		OxTankL: 9.0, OxTankHeight: 0.50,
		TankWallJK: 3200, TankAreaM2: 0.275, WallHLiquid: 300, WallHVapour: 20, TankAirHA: 4,
		VentTubeLevel: 0.9, UllageEvapFrac: 0.35, UllageEvapTauS: 20,

		COPVL: 3, COPVRatingBar: 300,
		RegulatorSetBar: 51, RegulatorCdA: cvToCdA(0.8), RegulatorWeak: 8.5e-7, RegulatorBand: 3,
		PressurizingCdA: cvToCdA(0.4),

		ReliefSetBar: 55, ReliefReseatBar: 52, ReliefCdA: cvToCdA(0.35),
		BurstDiskBar: 59.5, BurstDiskSpread: 0.05, BurstDiskCdA: 0.6 * math.Pi * 0.003 * 0.003,

		DryMassKg: 44, RefAreaM2: math.Pi * 0.08 * 0.08,
		RailM: 12, ShearPinN: 2050,
		DrogueMs: 31, MainMs: 7, MainAltM: 450,

		GrainLenM: 0.30, PortDiaM: 0.050, GrainOutDiaM: 0.113,
		FuelRho: 900, RegA: 0.132, RegN: 0.555,
		CstarMs: 1500, CstarColdMs: 350,
		ThroatM2: math.Pi * 0.0181 * 0.0181, Expansion: 4.3, Gamma: 1.22,
		MainValveCdA: kvToCdA(4.1),
		InjectorCdA:  0.73 * 30 * math.Pi * 0.000625 * 0.000625,
		FeedCdA:      4.5e-5,
		IgniterS:     5,

		N2BottleL: 50, N2BottleBar: 200,
		N2OBottleKg: 30, N2OBottleL: 40, N2OBottleTare: 50,
		QDSupplyBar: 10, QDMinBar: 6, QDReleaseMaxLine: 10,

		N2FillCdA: 3e-7,
		// The N2O path: fill valve (Cv ~1, not documented), the QD coupling
		// (QF1NH-4T, Cv 2.2) and the inlet check valve (CVH1-H-4T, Cv 0.67).
		// In series with them, the station's manual needle valve (VNP), which
		// is what really sets the fill rate. Its setting is not documented:
		// Cv ~0.03, a needle valve partly open. Fully open, a fill takes about
		// a minute; the INVICTUS II checklist budgets 60 minutes for the fill.
		N2OFillCdA: series(cvToCdA(1), cvToCdA(2.2), cvToCdA(0.67)), VentCdA: 1.2e-6, AbortCdA: kvToCdA(0.15),
		PurgeTauS: 2, PurgeSeatLeakTauS: 3000,

		AbortNormallyOpen: true,
		SolenoidS:         0.05, ServoS: 0.6, LeakOpen: 0.5,

		PressureNoiseFS: 0.0005, PressureZeroBar: 0.14, PressureZeroFS: 0.001, PressureGainFS: 0.002,
		ProbeTauS: 4, ProbeSpreadC: 0.5,
		InjectorTauS: 1.0, ChamberHeatTauS: 1.5, ChamberCoolTauS: 90,
		ThrustCellSPS: 80, ScaleSPS: 10, LoadcellAvg: 10, LoadcellNoiseKg: 0.02,
	}
}

// Faults are what an instructor (or a practice run) breaks. Zero is healthy.
type Faults struct {
	StuckValve    [valve.Count]bool      // does not move whatever it is told
	LeakyValve    [valve.Count]bool      // told to close, stops short of its seat (Config.LeakOpen)
	SensorDead    [PressureCount]bool    // reads as an open wire
	SensorOffset  [PressureCount]float64 // bar added to the truth
	ThermoDead    [TempCount]bool        // an open thermocouple: TEMP_NO_READING
	TankLeakCdA   float64                // a leak out of the run tank's ullage
	HydraOffline  [4]bool                // the board has lost power
	LinkLoss      bool                   // mission control hears nothing from cortex
	EmatchDud     bool                   // the igniter does not light
	RegulatorWeak bool                   // the regulator flows what INVICTUS II's did
	QDStuck       bool                   // a quick connector does not let go
}

// Pressure and temperature signals, in pressure_id_t / temperature_id_t order.
const (
	PRegOut = iota
	PTankBottom
	PChamber
	PN2
	PQD
	PN2O
	PCOPV
	PMain // the cross between the main valve and the injector (2026-12-01)
	PressureCount
)

const (
	TProbe1 = iota
	TProbe2
	TProbe3
	TProbe4
	TProbe5
	TChamber
	TN2
	TN2O
	TInjector
	TMain // T-Main, on the same cross (2026-12-01)
	TempCount
)

const (
	WTank = iota
	WBottle
	WThrust1
	WThrust2
	WThrust3
	WeightCount
)

// Plant is the physical state, in SI units, stepped at a fixed dt.
type Plant struct {
	Cfg    Config
	Faults Faults
	rng    *rand.Rand

	T float64 // s since the simulator started

	// Commanded (by the hydras' outputs) and actual valve position, 0..1.
	// Hold: nothing drives the valve (a servo with no pulse); it stays put.
	Command [valve.Count]bool
	Hold    [valve.Count]bool
	Pos     [valve.Count]float64

	// Rocket
	Ox       *vessel  // the run tank's N2O
	UllageN2 float64  // N2 in the run tank's ullage, kg
	COPV     *gasTank // the rocket's N2 tank
	regOut   float64  // Pa at PI-UF, between the regulator and the pressurizing valve
	// The N2O vapour's partial pressure in the ullage, Pa, when it lags the
	// liquid's vapour pressure; 0 when it does not. See Step.
	ullVap, ullPrev float64
	grain           grain
	nz              nozzle

	Chamber   float64 // Pa, absolute
	OxFlow    float64 // kg/s through the main valve
	FuelFlow  float64 // kg/s
	InjectorT float64 // K, the thermocouple that can launch the motor
	ChamberT  float64 // K
	// The cross between the main valve and the injector, where Pressure Main
	// and T-Main sit (2026-12-01): Pa absolute, and the line's K.
	MainLine  float64
	MainLineT float64
	Thrust    float64 // N
	Burning   bool
	Ignited   bool    // the e-match has lit the igniter
	IgniterS  float64 // s the igniter has burned

	// Relief devices.
	ReliefOpen float64 // 0..1
	BurstAt    float64 // Pa absolute: this disk's own burst pressure
	Burst      bool

	// Flight. OnStand: a static fire, held by the thrust cells.
	OnStand     bool
	Alt, Vz, Az float64
	LiftedOff   bool
	OffRailMs   float64 // speed at the end of the rail, once past it
	Apogee      bool
	Landed      bool
	FlightS     float64 // s since liftoff
	massTare    float64 // what the tank/rail scale was tared at

	// What comes out of the vent, as the pad crew sees it.
	VentPlume Plume

	// Filling station
	N2Bottle                  *gasTank
	Bottle                    *vessel    // the N2O supply bottle, upside down: liquid out
	N2Line, N2OLine           float64    // Pa in the fill lines downstream of the fill valves
	QDSupply                  float64    // Pa in the QD branch
	N2LineT, N2OLineT         float64    // K at the station thermocouples T1 and T2
	N2Connected, N2OConnected bool       // the quick connectors
	qdHeld                    [2]float64 // s a disconnect has been held open
	qdRefused                 [2]bool    // already reported a connector that did not let go

	// Sensor state: fixed errors drawn per run, filtered readings.
	pFS     [PressureCount]float64 // full scale of each transducer, bar (from cortex)
	pZero   [PressureCount]float64 // bar
	pGain   [PressureCount]float64
	tErr    [TempCount]float64 // degC
	tSeen   [TempCount]float64 // K, what the junction has caught up to
	wFilter [WeightCount]loadcell

	// Events the simulator turns into lines in the debrief.
	notes []string
}

// loadcell is an HX711 read by get_units(LoadcellAvg): a moving average of
// samples taken at the chip's rate.
type loadcell struct {
	buf   []float64 // the last LoadcellAvg samples, a ring
	n, i  int       // samples held, next slot
	next  float64   // s of the next sample
	value float64
}

const dt = 0.01 // s

// Plume is what the vent is blowing.
type Plume string

const (
	PlumeNone  Plume = "none"  // shut, or nothing behind it
	PlumeClear Plume = "clear" // vapour: still filling
	PlumeWhite Plume = "white" // liquid at the dip tube: full
)

// NewPlant is a rocket on the pad, empty, connected, every valve shut.
func NewPlant(cfg Config, seed int64, onStand bool) *Plant {
	amb := cfg.AmbientC + kelvin
	rng := rand.New(rand.NewSource(seed))
	p := &Plant{
		Cfg: cfg, rng: rng,
		InjectorT: amb, ChamberT: amb, MainLineT: amb,
		MainLine: atmosphere,
		Ox:       newVessel(cfg.OxTankL/1000, 0.01, amb, cfg.TankWallJK, cfg.TankAreaM2*cfg.WallHVapour),
		Bottle:   newVessel(cfg.N2OBottleL/1000, cfg.N2OBottleKg, amb, 24000, 150),
		// A small composite tank: the fill jet stirs the gas against the liner
		// (~10 W/K), and the overwrap keeps the heat in (~2 W/K to the air).
		COPV: newGasTank(cfg.COPVL/1000, atmosphere, amb, 2000, 10, 2),
		// A 50 L steel bottle: some 60 kg of wall behind the gas.
		N2Bottle: newGasTank(cfg.N2BottleL/1000, cfg.N2BottleBar*1e5+atmosphere, amb, 28000, 20, 10),
		grain: grain{
			L: cfg.GrainLenM, R0: cfg.PortDiaM / 2, R: cfg.PortDiaM / 2, Rout: cfg.GrainOutDiaM / 2,
			Rho: cfg.FuelRho, A: cfg.RegA, N: cfg.RegN,
		},
		nz:      newNozzle(cfg.ThroatM2, cfg.Expansion, cfg.Gamma),
		OnStand: onStand,
		N2Line:  atmosphere, N2OLine: atmosphere,
		QDSupply: cfg.QDSupplyBar*1e5 + atmosphere,
		N2LineT:  amb, N2OLineT: amb,
		N2Connected: true, N2OConnected: true,
		Chamber: atmosphere,
	}
	// A run tank at atmosphere: a breath of N2.
	p.UllageN2 = atmosphere * cfg.OxTankL / 1000 / (n2R * amb)
	// This disk's burst pressure, somewhere in its acceptance band.
	p.BurstAt = (cfg.BurstDiskBar*(1+cfg.BurstDiskSpread*(2*rng.Float64()-1)))*1e5 + atmosphere
	for i := range p.tErr {
		p.tErr[i] = rng.NormFloat64() * cfg.ProbeSpreadC
	}
	for i := range p.tSeen {
		p.tSeen[i] = amb
	}
	for i := range p.wFilter {
		p.wFilter[i].buf = make([]float64, max(1, cfg.LoadcellAvg))
	}
	p.massTare = p.mass()
	return p
}

// SetPressureScales gives the plant each transducer's full scale, as cortex
// decodes it, and draws each unit's own zero and span error from it.
func (p *Plant) SetPressureScales(fs [PressureCount]int) {
	for i, f := range fs {
		p.pFS[i] = float64(f)
		p.pZero[i] = p.Cfg.PressureZeroBar + p.rng.NormFloat64()*p.Cfg.PressureZeroFS*float64(f)
		p.pGain[i] = 1 + p.rng.NormFloat64()*p.Cfg.PressureGainFS
	}
}

// The tank's view at its temperature: liquid mass, ullage volume, and the
// partial pressures that make up the total.
func (p *Plant) ox() (ml, ullage, pN2O, pN2 float64) {
	ml = p.Ox.liquid()
	ullage = math.Max(p.Ox.V-ml/n2oRhoL(p.Ox.T), 1e-5)
	pN2O = p.Ox.pressure()
	if p.ullVap > 0 && p.ullVap < pN2O {
		pN2O = p.ullVap
	}
	pN2 = p.UllageN2 * n2R * p.Ox.T / ullage
	return
}

// TankPressure is the run tank's total (ullage) pressure, Pa.
func (p *Plant) TankPressure() float64 {
	_, _, a, b := p.ox()
	return a + b
}

func (p *Plant) COPVPressure() float64      { return p.COPV.pressure() }
func (p *Plant) N2BottlePressure() float64  { return p.N2Bottle.pressure() }
func (p *Plant) N2OBottlePressure() float64 { return p.Bottle.pressure() }
func (p *Plant) ambientK() float64          { return p.Cfg.AmbientC + kelvin }

// RegulatorOutlet is the N2 line between the dome regulator and the
// pressurizing valve, Pa: where PI-UF (reg_out_pressure) sits. It is not in
// the tank (Alex, 2026-10-22). Shut, the line locks up at the set point, or
// follows the COPV once that is below it; open, it sits between the
// regulator and the tank by the flow through each (see Step).
func (p *Plant) RegulatorOutlet() float64 {
	if p.regOut == 0 {
		return math.Min(p.COPVPressure(), p.Cfg.RegulatorSetBar*1e5+atmosphere)
	}
	return p.regOut
}

// LiquidLevel is the liquid's height as a fraction of the run tank.
func (p *Plant) LiquidLevel() float64 {
	ml, _, _, _ := p.ox()
	return ml / n2oRhoL(p.Ox.T) / p.Ox.V
}

// isServo: pressurizing and N2O fill are the servos (firmware 27e2b85);
// everything else is a solenoid.
func isServo(v valve.Valve) bool { return v == valve.Pressurizing || v == valve.N2OFill }

func (p *Plant) travel(v valve.Valve) float64 {
	if isServo(v) {
		return p.Cfg.ServoS
	}
	return p.Cfg.SolenoidS
}

// open is how much of a valve's flow area is open. A ball valve passes
// little until it is well open; a solenoid is on or off.
func (p *Plant) open(v valve.Valve) float64 {
	x := p.Pos[v]
	if isServo(v) {
		return x * x
	}
	return x
}

// fillLine is the pressure in a ground line below its fill valve, from source
// (the bottle) towards downstream (the COPV or the run tank, through the quick
// connector and a check valve). Open past half, the line is the bottle. Partly
// open (a valve that does not seal stops at LeakOpen) and flowing into the
// rocket, the line feeds it, so it is at least the rocket's pressure and rises
// with it; dead-ended (off the rocket, or nothing flowing) it fills towards the
// bottle as fast as the opening lets it. Closed and on the rocket, it drains
// down to the rocket's pressure. Before, anything short of half open left the
// reading where it was, and a leaky fill never showed on its line (2026-11-26).
func (p *Plant) fillLine(v valve.Valve, line, source, downstream float64, connected, flowing bool) float64 {
	o := p.open(v)
	switch {
	case o > 0.5:
		return source
	case o > 0 && connected && flowing:
		return math.Min(math.Max(line, downstream), math.Max(source, line))
	case o > 0:
		return source + (line-source)*math.Exp(-dt*o/p.Cfg.PurgeTauS)
	case connected && line > downstream:
		return downstream
	}
	return line
}

// purge bleeds a ground line through its purge valve: fully when the valve is
// open, slowly through its seat when it is closed but does not seal. The line
// is a pressure, not a vessel, so either is a decay towards atmosphere. A
// leaky valve stops at LeakOpen (0.5), which the old "open past half" test
// read as closed: the fault did nothing to a purge (2026-11-26).
func (p *Plant) purge(v valve.Valve, line float64) float64 {
	tau := 0.0
	switch {
	case p.open(v) > 0.5:
		tau = p.Cfg.PurgeTauS
	case p.Faults.LeakyValve[v] && !p.Command[v]:
		tau = p.Cfg.PurgeSeatLeakTauS
	default:
		return line
	}
	return atmosphere + (line-atmosphere)*math.Exp(-dt/tau)
}

// ambientP is the air pressure at the rocket's height.
func (p *Plant) ambientP() float64 {
	return atmosphere * math.Pow(1-2.25577e-5*math.Max(0, p.Alt), 5.25588)
}

// Step advances the world by dt.
func (p *Plant) Step() {
	p.T += dt
	amb := p.ambientK()
	cfg := &p.Cfg

	for v := valve.Valve(0); v < valve.Count; v++ {
		if p.Faults.StuckValve[v] || p.Hold[v] {
			continue
		}
		target := 0.0
		if p.Command[v] {
			target = 1
		} else if p.Faults.LeakyValve[v] {
			target = cfg.LeakOpen
		}
		rate := dt / p.travel(v)
		p.Pos[v] += math.Max(-rate, math.Min(rate, target-p.Pos[v]))
	}

	_, _, pN2O, pN2 := p.ox()
	pTank := pN2O + pN2

	// --- N2: bottle -> fill valve -> line -> quick connector -> check valve -> COPV
	pBottle := p.N2BottlePressure()
	n2Flowing := false
	if p.N2Connected {
		in := gasFlow(cfg.N2FillCdA*p.open(valve.N2Fill), pBottle, p.COPVPressure(), p.N2Bottle.T, n2R, n2Gamma)
		if in > 0 {
			n2Flowing = true
			dm := math.Min(in*dt, p.N2Bottle.M*0.999)
			p.N2Bottle.add(-dm, p.N2Bottle.T)
			p.COPV.add(dm, p.N2Bottle.T)
		}
		// Closed, what is trapped in the line drains through the check valve
		// until it matches the COPV, and stays until purged.
		p.N2Line = p.fillLine(valve.N2Fill, p.N2Line, pBottle, p.COPVPressure(), true, n2Flowing)
	} else {
		// Off the rocket the coupling's poppet seals the hose: it fills to the
		// bottle and holds it.
		p.N2Line = p.fillLine(valve.N2Fill, p.N2Line, pBottle, 0, false, false)
	}
	p.N2Line = p.purge(valve.N2Purge, p.N2Line)

	// The QD branch: 10 bar off the N2 bottle's own regulator.
	qdTarget := math.Min(cfg.QDSupplyBar*1e5+atmosphere, pBottle)
	p.QDSupply += (qdTarget - p.QDSupply) * dt / 2

	// --- COPV -> regulator -> pressurizing valve -> ullage ---------------------
	// A dome regulator senses its own outlet: it opens in proportion to how
	// far the outlet is under its set point and locks up at it. Between it and
	// the tank is the pressurizing valve and its line, which drop pressure in
	// proportion to the flow. So under a burn's demand the outlet droops a
	// little and the tank sits further below it: on 2026-10-28 PI-UF read
	// 45.5 bar and the tank 42.3 against a 47.2 bar lock-up, in both cold
	// flows. The outlet is the pressure at which the two flows agree. With a
	// weak regulator (INVICTUS II's) the tank falls back to the N2O's own
	// vapour pressure.
	set := cfg.RegulatorSetBar*1e5 + atmosphere
	regCdA := cfg.RegulatorCdA
	if p.Faults.RegulatorWeak {
		regCdA = cfg.RegulatorWeak
	}
	pC := p.COPVPressure()
	pressCdA := cfg.PressurizingCdA * p.open(valve.Pressurizing)
	p.regOut = math.Min(pC, set) // shut: locked up, or the COPV below it
	if pressCdA > 0 {
		p.regOut = math.Max(p.regOut, pTank) // open: joined to the tank
	}
	if hi := math.Min(pC, set); pressCdA > 0 && hi > pTank {
		through := func(out float64) float64 {
			open := math.Max(0, math.Min(1, (set-out)/(cfg.RegulatorBand*1e5)))
			return gasFlow(regCdA*open, pC, out, p.COPV.T, n2R, n2Gamma)
		}
		lo := pTank
		for i := 0; i < 40; i++ {
			mid := (lo + hi) / 2
			if through(mid) > gasFlow(pressCdA, mid, pTank, p.COPV.T, n2R, n2Gamma) {
				lo = mid
			} else {
				hi = mid
			}
		}
		p.regOut = (lo + hi) / 2
		if f := gasFlow(pressCdA, p.regOut, pTank, p.COPV.T, n2R, n2Gamma); f > 0 {
			// The regulator acts continuously; a 10 ms step into a small
			// ullage must not carry it past the set point it locks up at.
			_, ullage, _, _ := p.ox()
			dmMax := math.Max(0, (set-pTank)*ullage/(n2R*p.Ox.T))
			dm := math.Min(math.Min(f*dt, p.COPV.M*0.999), dmMax)
			p.COPV.add(-dm, p.COPV.T)
			p.UllageN2 += dm
		}
	}

	// --- N2O: bottle -> fill valve -> line -> quick connector -> check -> tank
	// Liquid off the inverted bottle while it has any, vapour after. What
	// arrives carries the bottle's enthalpy, so filling a warm empty tank
	// flashes and chills it.
	oxFlowing := false
	if p.open(valve.N2OFill) > 0 && p.Bottle.M > 0.05 {
		pB := p.Bottle.pressure()
		if p.N2OConnected {
			hl, hv := n2oH(p.Bottle.T)
			h := hl
			var f float64
			if p.Bottle.liquid() > 0 {
				f = n2oLiquidFlow(cfg.N2OFillCdA*p.open(valve.N2OFill), pB, pTank, p.Bottle.T)
			} else {
				f = gasFlow(cfg.N2OFillCdA*p.open(valve.N2OFill), pB, pTank, p.Bottle.T, n2oR, n2oGamma)
				h = hv
			}
			// A tank full of liquid takes no more: the line locks up hydraulically.
			if p.LiquidLevel() >= 0.98 {
				f = 0
			}
			dm := math.Min(f*dt, p.Bottle.M)
			p.Bottle.add(-dm, h, 0)
			p.Ox.add(dm, h, 0)
			oxFlowing = dm > 0
		}
		p.N2OLine = p.fillLine(valve.N2OFill, p.N2OLine, pB, pTank, p.N2OConnected, oxFlowing)
	} else if p.N2OConnected && p.N2OLine > pTank {
		p.N2OLine = pTank
	}
	p.N2OLine = p.purge(valve.N2OPurge, p.N2OLine)

	// --- Ullage out: the vent, the relief valve, the burst disk, a leak ---------
	// A proportional relief valve: it cracks at its set pressure, is fully
	// open 10 % above it, and closes down gradually to reseat below it.
	pTankGauge := (pTank - atmosphere) / 1e5
	if p.ReliefOpen > 0 || pTankGauge >= cfg.ReliefSetBar {
		full := 1.1 * cfg.ReliefSetBar
		p.ReliefOpen = math.Max(0, math.Min(1, (pTankGauge-cfg.ReliefReseatBar)/(full-cfg.ReliefReseatBar)))
	}
	if !p.Burst && pTank >= p.BurstAt {
		p.Burst = true
		p.notes = append(p.notes, "burst")
	}
	burstCdA := 0.0
	if p.Burst {
		burstCdA = cfg.BurstDiskCdA
	}
	gasCdA := cfg.ReliefCdA*p.ReliefOpen + burstCdA + p.Faults.TankLeakCdA
	p.VentPlume = PlumeNone
	if p.LiquidLevel() >= cfg.VentTubeLevel && p.open(valve.Vent) > 0 {
		// Full: the dip tube is under the surface and the vent blows liquid,
		// a white plume where vapour is clear. That is how the pad knows the
		// tank is full, and it is what stops it overfilling.
		p.VentPlume = PlumeWhite
		hl, _ := n2oH(p.Ox.T)
		out := n2oLiquidFlow(cfg.VentCdA*p.open(valve.Vent), pTank, atmosphere, p.Ox.T)
		p.Ox.add(-math.Min(out*dt, p.Ox.M), hl, 0)
	} else {
		gasCdA += cfg.VentCdA * p.open(valve.Vent)
	}
	// Vapour leaves with its enthalpy; the liquid left behind boils to
	// replace it and cools. The ullage's N2 goes with it in proportion.
	if out := gasFlow(gasCdA, pTank, atmosphere, p.Ox.T, n2oR, n2oGamma); out > 0 {
		if p.open(valve.Vent) > 0 && p.VentPlume == PlumeNone {
			p.VentPlume = PlumeClear
		}
		frac := pN2 / pTank
		p.UllageN2 = math.Max(0, p.UllageN2-out*frac*dt)
		_, hv := n2oH(p.Ox.T)
		p.Ox.add(-math.Min(out*(1-frac)*dt, p.Ox.M), hv, 0)
	}

	// --- Out of the bottom: abort (overboard) and main (to the injector) --------
	_, _, pN2O, pN2 = p.ox()
	pTank = pN2O + pN2
	pa := p.ambientP()
	var mainFlow float64
	pUp := pTank      // what pushes on the main valve: the bottom's head with liquid
	draining := false // liquid leaving by the bottom: see the ullage below
	if p.Ox.M > 0.01 {
		hl, hv := n2oH(p.Ox.T)
		var abort float64
		h := hl
		mainCdA := series(cfg.MainValveCdA*p.open(valve.Main), cfg.FeedCdA, cfg.InjectorCdA)
		if p.Ox.liquid() > 0 {
			// The liquid is pushed by the ullage and its own head.
			pBottom := pTank + n2oRhoL(p.Ox.T)*gravity*p.LiquidLevel()*cfg.OxTankHeight
			pUp = pBottom
			abort = n2oLiquidFlow(cfg.AbortCdA*p.open(valve.Abort), pBottom, pa, p.Ox.T)
			// The chamber pushes back on the injector, and its pressure
			// follows the flow: find the pair that agree.
			pc := math.Max(p.Chamber, pa)
			for i := 0; i < 8; i++ {
				m := n2oLiquidFlow(mainCdA, pBottom, pc, p.Ox.T)
				mainFlow = 0.5*mainFlow + 0.5*m
				pc = math.Max(pa, p.chamberFor(mainFlow, pa))
			}
			draining = abort+mainFlow > 0.01
		} else {
			// Vapour phase: the tail of a burn, or N2 blowing through.
			h = hv
			abort = gasFlow(cfg.AbortCdA*p.open(valve.Abort), pTank, pa, p.Ox.T, n2oR, n2oGamma)
			mainFlow = gasFlow(mainCdA, pTank, math.Max(p.Chamber, pa), p.Ox.T, n2oR, n2oGamma)
			frac := pN2 / math.Max(pTank, 1)
			p.UllageN2 = math.Max(0, p.UllageN2-(abort+mainFlow)*frac*dt)
		}
		p.Ox.add(-math.Min((abort+mainFlow)*dt, p.Ox.M), h, 0)
	} else if p.UllageN2 > 0 {
		// An empty tank with the pressurant still coming: N2 out of the main.
		mainCdA := series(cfg.MainValveCdA*p.open(valve.Main), cfg.FeedCdA, cfg.InjectorCdA)
		out := gasFlow(mainCdA+cfg.AbortCdA*p.open(valve.Abort), pTank, pa, p.Ox.T, n2R, n2Gamma)
		p.UllageN2 = math.Max(0, p.UllageN2-out*dt)
	}
	p.OxFlow = mainFlow

	// Heat from outside, then the temperatures that go with it all. The wall
	// gives heat fastest where the liquid boils against it.
	lvl := math.Min(1, p.LiquidLevel())
	p.Ox.HA = cfg.TankAreaM2 * (cfg.WallHLiquid*lvl + cfg.WallHVapour*(1-lvl))
	p.Ox.exchange(amb, cfg.TankAirHA, dt)
	p.Bottle.exchange(amb, 25, dt)
	p.COPV.exchange(amb, dt)
	p.N2Bottle.exchange(amb, dt)
	p.Ox.solve()
	p.Bottle.solve()

	// The ullage is not in equilibrium while the liquid is pushed out. The
	// liquid boils into the space it leaves only so fast: of each litre the
	// liquid gives up, a fraction cfg.UllageEvapFrac fills with N2O vapour at
	// the vapour pressure and the regulator fills the rest with N2. So the N2O
	// vapour's partial pressure in the ullage falls below the vapour pressure,
	// and the burn takes much more N2 than an equilibrium ullage would: on
	// 2026-10-28 a 3 L COPV fell from 110 to 55 bar in 3.5 s, about three times
	// what equilibrium needs. Once the draining stops the vapour catches up in
	// cfg.UllageEvapTauS, within a second while liquid boils against a vent or
	// a fill, and with no step when the last liquid leaves.
	if _, ullage, _, _ := p.ox(); cfg.UllageEvapFrac < 1 && (p.Ox.liquid() > 0 || p.ullVap > 0) {
		eq := p.Ox.pressure()
		v := p.ullVap
		if v <= 0 {
			v = eq
		}
		tau := cfg.UllageEvapTauS
		if draining && p.ullPrev > 0 && ullage > p.ullPrev {
			v = (v*p.ullPrev + cfg.UllageEvapFrac*eq*(ullage-p.ullPrev)) / ullage
		} else if p.Ox.liquid() > 0 {
			tau = 1
		}
		if !draining {
			v += (eq - v) * math.Min(1, dt/tau)
		}
		p.ullVap = math.Min(v, eq)
		p.ullPrev = ullage
	} else {
		p.ullVap, p.ullPrev = 0, 0
	}

	// --- Ignition and the engine -------------------------------------------------
	if p.Ignited && p.IgniterS < cfg.IgniterS {
		p.IgniterS += dt
	}
	igniterHot := p.Ignited && p.IgniterS < cfg.IgniterS
	if igniterHot && mainFlow > 0.05 && p.grain.R < p.grain.Rout {
		p.Burning = true
	}
	if mainFlow < 0.02 || p.grain.R >= p.grain.Rout {
		p.Burning = false
	}
	p.FuelFlow = 0
	if p.Burning {
		p.FuelFlow = p.grain.burn(mainFlow, dt)
	}
	p.Chamber = math.Max(pa, p.chamberFor(mainFlow, pa))
	p.Thrust = p.nz.thrust(p.Chamber, pa)

	// The cross between the main valve and the injector. A flow drops its
	// pressure across the orifices in series each in proportion to 1/CdA^2,
	// so the cross holds the injector's share above the chamber. Shut, it
	// vents through the injector and reads the chamber.
	p.MainLine = p.Chamber
	if mainCdA := cfg.MainValveCdA * p.open(valve.Main); mainCdA > 0 && pUp > p.Chamber {
		inv := func(c float64) float64 { return 1 / (c * c) }
		share := inv(cfg.InjectorCdA) / (inv(mainCdA) + inv(cfg.FeedCdA) + inv(cfg.InjectorCdA))
		p.MainLine = p.Chamber + share*(pUp-p.Chamber)
	}

	// Thermocouples at the injector and in the chamber: the flame heats them
	// in a second or two; the chamber holds its heat for minutes after.
	hot := amb
	switch {
	case p.Burning:
		hot = 1100 + kelvin
	case igniterHot:
		hot = 650 + kelvin
	case mainFlow > 0.05:
		hot = math.Min(amb, p.Ox.T) // cold N2O through a dead motor
	}
	p.InjectorT += (hot - p.InjectorT) * dt / cfg.InjectorTauS
	tau := cfg.ChamberHeatTauS
	if hot < p.ChamberT {
		tau = cfg.ChamberCoolTauS
	}
	p.ChamberT += (hot - p.ChamberT) * dt / tau

	// T-Main: chilled by the N2O through the line, drifting back to the air
	// once it stops. Upstream of the injector, so the flame barely reaches it.
	lineT, lineTau := amb, 60.0
	if mainFlow > 0.05 {
		lineT, lineTau = math.Min(amb, p.Ox.T), 2
	}
	p.MainLineT += (lineT - p.MainLineT) * dt / lineTau

	// --- Station thermocouples ---------------------------------------------------
	// T2 sits on the N2O line on the bottle's side of the fill valve (the
	// INVICTUS II station; the INVICTUS III drawing moves it downstream).
	// While liquid flows it reads the supply, which cools as the bottle boils
	// to feed it; still, the line drifts back to the air.
	t2 := amb
	t2Tau := 300.0
	if oxFlowing {
		t2 = p.Bottle.T
		t2Tau = 5
	}
	p.N2OLineT += (t2 - p.N2OLineT) * dt / t2Tau
	// T1 on the N2 line: a throttled gas cools (Joule-Thomson, ~0.2 K/bar).
	t1 := amb
	t1Tau := 120.0
	if n2Flowing {
		t1 = p.N2Bottle.T - 0.2*math.Max(0, (pBottle-p.COPVPressure())/1e5)
		t1Tau = 5
	}
	p.N2LineT += (t1 - p.N2LineT) * dt / t1Tau

	// --- Quick disconnects -------------------------------------------------------
	// The QD solenoid sends the branch's N2 to two cylinders that pull the
	// coupling off. It needs the branch at pressure and a hose near 0 bar (the
	// CDR releases only at 0 bar; the 2025 PEC never tested one under
	// pressure); otherwise the coupling holds. Off, it stays off: on a real pad
	// someone walks out to put it back (Reset).
	for i, v := range []valve.Valve{valve.N2QuickDc, valve.N2OQuickDc} {
		if p.open(v) > 0.9 {
			p.qdHeld[i] += dt
			p.QDSupply -= 0.5e5 * dt // the cylinders draw on the branch
		} else {
			p.qdHeld[i] = 0
			p.qdRefused[i] = false
		}
		if p.qdHeld[i] < 0.5 {
			continue
		}
		line := p.N2Line
		connected := &p.N2Connected
		if i == 1 {
			line = p.N2OLine
			connected = &p.N2OConnected
		}
		if !*connected {
			continue
		}
		ok := !p.Faults.QDStuck &&
			p.QDSupply-atmosphere >= cfg.QDMinBar*1e5 &&
			line-atmosphere <= cfg.QDReleaseMaxLine*1e5
		if ok {
			*connected = false
		} else if !p.qdRefused[i] {
			p.qdRefused[i] = true
			p.notes = append(p.notes, []string{"qd_n2", "qd_n2o"}[i])
		}
	}

	p.fly()
	p.sense()
}

// chamberFor is the chamber pressure an oxidiser flow makes, absolute: c* and
// the throat over the oxidiser and the fuel it burns while burning, a cold
// flow's trickle otherwise.
func (p *Plant) chamberFor(mOx, pa float64) float64 {
	if p.Burning || (p.Ignited && p.IgniterS < p.Cfg.IgniterS && mOx > 0.05) {
		mf := 0.0
		if p.grain.R < p.grain.Rout && mOx > 0 {
			g := p.grain // a copy: estimating must not burn the grain
			mf = g.burn(mOx, 0)
		}
		return (mOx + mf) * p.Cfg.CstarMs / p.Cfg.ThroatM2
	}
	return pa + mOx*p.Cfg.CstarColdMs/p.Cfg.ThroatM2
}

// FuelKg is the fuel left in the grain.
func (p *Plant) FuelKg() float64 { return p.grain.mass() }

// Mass of the rocket now.
func (p *Plant) mass() float64 {
	return p.Cfg.DryMassKg + p.grain.mass() + p.Ox.M + p.UllageN2 + p.COPV.M
}

// isaDensity and soundSpeed: the standard atmosphere's troposphere.
func isaDensity(alt float64) float64 {
	t := 288.15 - 0.0065*alt
	return 1.225 * math.Pow(t/288.15, 4.2559)
}

func soundSpeed(alt float64) float64 { return math.Sqrt(1.4 * 287.05 * (288.15 - 0.0065*alt)) }

// dragCd is a slender rocket's drag coefficient against Mach: flat subsonic,
// the transonic rise, falling off past it. Shape only; the airframe's own
// curve (RASAero) is not in the vault for INVICTUS II.
func dragCd(m float64) float64 {
	switch {
	case m < 0.6:
		return 0.45
	case m < 1.05:
		return 0.45 + (m-0.6)/0.45*0.25
	case m < 1.5:
		return 0.70 - (m-1.05)/0.45*0.15
	default:
		return 0.55
	}
}

// fly integrates the vertical flight. On the stand nothing moves; on the rail
// the shear pins hold the rocket until the thrust breaks them.
func (p *Plant) fly() {
	if p.OnStand || p.Landed {
		p.Az = 0
		return
	}
	m := p.mass()
	if !p.LiftedOff {
		if p.Thrust > m*gravity && p.Thrust >= p.Cfg.ShearPinN {
			p.LiftedOff = true
		} else {
			p.Az = 0
			return
		}
	}
	p.FlightS += dt

	rho := isaDensity(math.Max(0, p.Alt))
	mach := math.Abs(p.Vz) / soundSpeed(math.Max(0, p.Alt))
	drag := 0.5 * rho * p.Vz * math.Abs(p.Vz) * dragCd(mach) * p.Cfg.RefAreaM2

	if !p.Apogee && p.Vz < 0 && p.FlightS > 1 {
		p.Apogee = true // recovery fires the drogue on its own
	}
	if p.Apogee {
		// Under canopy: relax to the descent rate, drogue then main.
		target := -p.Cfg.DrogueMs
		if p.Alt < p.Cfg.MainAltM {
			target = -p.Cfg.MainMs
		}
		a := (target - p.Vz) / 1.5
		p.Az = a
		p.Vz += a * dt
	} else {
		a := (p.Thrust-drag)/m - gravity
		p.Az = a
		p.Vz += a * dt
	}
	p.Alt += p.Vz * dt
	if p.OffRailMs == 0 && p.Alt >= p.Cfg.RailM {
		p.OffRailMs = p.Vz
	}
	if p.Alt <= 0 && p.FlightS > 2 {
		p.Alt, p.Vz, p.Az = 0, 0, 0
		p.Landed = true
	}
}

// --- What the sensors read ---------------------------------------------------

func (p *Plant) noise(sd float64) float64 { return p.rng.NormFloat64() * sd }

// trueTemp is what each thermocouple's junction is exposed to, K.
func (p *Plant) trueTemp(id int) float64 {
	amb := p.ambientK()
	switch {
	case id <= TProbe5:
		// Under the surface a probe reads the liquid; above it, the ullage,
		// which the wall keeps a little warmer.
		t := p.Ox.T
		if p.LiquidLevel() < probeHeights[id] {
			t += 0.35 * (p.Ox.Twall - t)
		}
		return t
	case id == TChamber:
		return p.ChamberT
	case id == TN2:
		return p.N2LineT
	case id == TN2O:
		return p.N2OLineT
	case id == TInjector:
		return p.InjectorT
	case id == TMain:
		return p.MainLineT
	}
	return amb
}

// sense moves the slow sensors on: thermocouple junctions and load cells.
func (p *Plant) sense() {
	for id := 0; id < TempCount; id++ {
		tau := p.Cfg.ProbeTauS
		switch id {
		case TChamber, TInjector, TMain:
			tau = 0.3 // the junction is quick; the metal around it is not (above)
		case TN2, TN2O:
			tau = 1
		}
		p.tSeen[id] += (p.trueTemp(id) - p.tSeen[id]) * dt / tau
	}
	for id := 0; id < WeightCount; id++ {
		sps := p.Cfg.ScaleSPS
		if id >= WThrust1 {
			sps = p.Cfg.ThrustCellSPS
		}
		lc := &p.wFilter[id]
		if p.T < lc.next {
			continue
		}
		lc.next = p.T + 1/sps
		lc.buf[lc.i] = p.trueWeight(id) + p.noise(p.Cfg.LoadcellNoiseKg)
		lc.i = (lc.i + 1) % len(lc.buf)
		lc.n = min(lc.n+1, len(lc.buf))
		sum := 0.0
		for k := 0; k < lc.n; k++ {
			sum += lc.buf[k]
		}
		lc.value = sum / float64(lc.n)
	}
}

// Pressure is what transducer id reads, bar gauge, or NaN for an open wire.
// Each unit has its own zero (a powered A-10 reads ~0.14 bar at atmosphere)
// and span error, and saturates at its full scale.
func (p *Plant) Pressure(id int) float64 {
	if p.Faults.SensorDead[id] {
		return math.NaN()
	}
	var pa float64
	switch id {
	case PRegOut:
		pa = p.RegulatorOutlet()
	case PTankBottom:
		ml, _, _, _ := p.ox()
		head := 0.0
		if ml > 0 {
			head = n2oRhoL(p.Ox.T) * gravity * p.LiquidLevel() * p.Cfg.OxTankHeight
		}
		pa = p.TankPressure() + head
	case PChamber:
		pa = p.Chamber
	case PN2:
		// In the line past the fill valve: it reads 0 before a fill and falls with
		// a purge (cold flows of 2026-10-28, Alex 2026-11-07). P2 N2O reads the
		// bottle's side and does not.
		pa = p.N2Line
	case PQD:
		pa = p.QDSupply
	case PN2O:
		pa = p.N2OBottlePressure()
	case PCOPV:
		pa = p.COPVPressure()
	case PMain:
		pa = p.MainLine
	}
	// Gauge, as the transducers are, against the air where the rocket is.
	g := (pa - p.ambientP()) / 1e5
	fs := p.pFS[id]
	if fs == 0 {
		fs = 100
	}
	r := g*p.gainOf(id) + p.pZero[id] + p.Faults.SensorOffset[id] + p.noise(p.Cfg.PressureNoiseFS*fs)
	return math.Max(0, math.Min(fs*1.05, r))
}

func (p *Plant) gainOf(id int) float64 {
	if p.pGain[id] == 0 {
		return 1
	}
	return p.pGain[id]
}

// probeHeights are probes 1..5 as fractions of the tank from the bottom; they
// run top to bottom (Alex, 2026-09-20).
var probeHeights = [5]float64{0.9, 0.7, 0.5, 0.3, 0.1}

// Temperature is what thermocouple id reads, degC, or NaN for an open one:
// the junction's lagged temperature with its own error, in the MAX31855's
// quarter-degree steps.
func (p *Plant) Temperature(id int) float64 {
	if p.Faults.ThermoDead[id] {
		return math.NaN()
	}
	t := p.tSeen[id] - kelvin + p.tErr[id] + p.noise(0.1)
	return math.Round(t*4) / 4
}

// trueWeight is what load cell id carries, kg (kg-force for the thrust cells).
func (p *Plant) trueWeight(id int) float64 {
	switch id {
	case WTank:
		// Tared with the rocket empty: on the stand the run tank sits on its
		// own plate; on the rail the scale carries the whole rocket.
		if p.OnStand {
			return p.Ox.M + p.UllageN2
		}
		if p.LiftedOff {
			return 0
		}
		return p.mass() - p.massTare
	case WBottle:
		return p.Bottle.M + p.Cfg.N2OBottleTare
	case WThrust1, WThrust2, WThrust3:
		if !p.OnStand {
			return 0
		}
		share := [3]float64{0.34, 0.33, 0.33}[id-WThrust1]
		return p.Thrust / gravity * share
	}
	return 0
}

// Weight is what load cell id reads, kg: get_units(10), a moving average.
func (p *Plant) Weight(id int) float64 { return p.wFilter[id].value }
