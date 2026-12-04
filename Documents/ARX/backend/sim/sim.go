package sim

import (
	"fmt"
	"math"
	"sync"
	"time"

	"missioncontrol/backend/models/packet/commandid"
	"missioncontrol/backend/models/packet/communicatorid"
	"missioncontrol/backend/models/packet/payload"
	"missioncontrol/backend/models/valve"
)

// Scenario is what is on the pad.
type Scenario string

const (
	// StaticFire: the rocket on the test stand, held by the thrust cells.
	StaticFire Scenario = "test"
	// Launch: the rocket on the rail; it leaves when thrust beats weight.
	Launch Scenario = "launch"
)

// Event is something worth a line in the debrief: a fault injected, the
// e-match firing, liftoff. The training grader reads these beside the
// telemetry.
type Event struct {
	TimeS float64 `json:"t"`
	Kind  string  `json:"kind"`
	Text  string  `json:"text"`
}

// Truth is the plant as it really is, which no sensor reports. For the
// instructor's panel and the debrief, never for the operator's screens.
type Truth struct {
	OxKg         float64              `json:"oxKg"`
	LiquidLevel  float64              `json:"liquidLevel"`
	TankBar      float64              `json:"tankBar"`
	TankC        float64              `json:"tankC"`
	COPVBar      float64              `json:"copvBar"`
	BottleKg     float64              `json:"bottleKg"`
	N2LineBar    float64              `json:"n2LineBar"`
	N2OLineBar   float64              `json:"n2oLineBar"`
	N2Connected  bool                 `json:"n2Connected"`
	N2OConnected bool                 `json:"n2oConnected"`
	ThrustN      float64              `json:"thrustN"`
	Burning      bool                 `json:"burning"`
	Ignited      bool                 `json:"ignited"`
	AltitudeM    float64              `json:"altitudeM"`
	VelocityMs   float64              `json:"velocityMs"`
	LiftedOff    bool                 `json:"liftedOff"`
	Landed       bool                 `json:"landed"`
	ValveOpen    [valve.Count]float64 `json:"valveOpen"`
	// What the vent is blowing: clear vapour while filling, a white plume
	// once liquid reaches its dip tube. Seen by eye on the pad, not sensed.
	VentPlume Plume `json:"ventPlume"`

	COPVC       float64 `json:"copvC"`       // the N2 in the COPV: hot after a fast fill, cold after a burn
	ChamberBar  float64 `json:"chamberBar"`  // gauge
	MainLineBar float64 `json:"mainLineBar"` // gauge, the main valve -> injector cross
	OxFlowKgS   float64 `json:"oxFlowKgS"`   // through the main valve
	OF          float64 `json:"of"`          // oxidiser to fuel, while burning
	FuelKg      float64 `json:"fuelKg"`      // grain left
	ReliefOpen  bool    `json:"reliefOpen"`  // the tank's relief valve is lifting
	BurstDisk   bool    `json:"burstDisk"`   // the burst disk has gone
	OffRailMs   float64 `json:"offRailMs"`   // speed at the end of the rail, 0 before
	BurstAtBar  float64 `json:"burstAtBar"`  // where this run's disk would go, gauge
	RegulatorOK bool    `json:"regulatorOk"` // false with the weak-regulator fault
}

// Status is the simulator's own state, sent to its tab with the telemetry.
type Status struct {
	Scenario  Scenario `json:"scenario"`
	TimeS     float64  `json:"timeS"`
	Speed     float64  `json:"speed"`
	Paused    bool     `json:"paused"`
	SparkyKey bool     `json:"sparkyKey"`
	Faults    Faults   `json:"faults"`
	Firmware  string   `json:"firmware"`
	Truth     Truth    `json:"truth"`
	Events    []Event  `json:"events"`
	// The recording this run is going to, for the debrief to open.
	Recording string `json:"recording"`
}

// Sim is one simulated pad: the firmware cortex, the plant, the boards, and
// mission control with Sparky in front of them. One goroutine (run) steps it;
// the port and the controls hand it work under mu.
type Sim struct {
	mu       sync.Mutex
	scenario Scenario
	seed     int64
	cortex   *Cortex
	plant    *Plant
	boards   *Boards
	tMs      uint32
	carry    float64 // fractional steps owed at slow speeds
	speed    float64
	paused   bool
	events   []Event
	started  time.Time

	sparkyKey   bool
	held        bool    // reported a motor burning on the rail
	burnAt      float64 // sim s the burn started
	primedAt    float64 // sim s, or -1
	fired       bool
	outputUntil float64

	fromARX chan []byte
	toARX   chan []byte
	pending []delayed

	stop chan struct{}
	done chan struct{}
}

type delayed struct {
	due   time.Time
	frame []byte
}

// The air round trip through mission control, as measured on the bench
// (36 ms, ARX CLAUDE.md): half of it before a reply arrives.
const replyDelay = 18 * time.Millisecond

// New builds a pad in its starting state and starts it.
func New(scenario Scenario, seed int64) (*Sim, error) {
	s := &Sim{
		fromARX: make(chan []byte, 64),
		toARX:   make(chan []byte, 256),
		stop:    make(chan struct{}),
		done:    make(chan struct{}),
		speed:   1,
		seed:    seed,
	}
	if err := s.reset(scenario); err != nil {
		return nil, err
	}
	go s.run()
	return s, nil
}

// reset puts a fresh rocket on the pad. Under mu, or before run starts.
func (s *Sim) reset(scenario Scenario) error {
	if scenario != StaticFire && scenario != Launch {
		scenario = StaticFire
	}
	c, err := NewCortex(0)
	if err != nil {
		return err
	}
	if s.cortex != nil {
		s.cortex.Close()
	}
	s.scenario = scenario
	s.cortex = c
	s.plant = NewPlant(DefaultConfig(), s.seed, scenario == StaticFire)
	s.boards = NewBoards(s.plant, c)
	s.tMs = 0
	s.carry = 0
	s.events = nil
	s.sparkyKey = false
	s.held = false
	s.primedAt = -1
	s.fired = false
	s.outputUntil = 0
	s.started = time.Now()
	s.note("reset", fmt.Sprintf("New %s on the pad, firmware %s", scenarioName(scenario), FirmwareRev()))
	return nil
}

func scenarioName(s Scenario) string {
	if s == Launch {
		return "launch"
	}
	return "static fire"
}

func (s *Sim) note(kind, text string) {
	s.events = append(s.events, Event{TimeS: float64(s.tMs) / 1000, Kind: kind, Text: text})
}

func (s *Sim) Close() {
	select {
	case <-s.stop:
	default:
		close(s.stop)
	}
	<-s.done
	s.mu.Lock()
	s.cortex.Close()
	s.mu.Unlock()
}

// --- the loop -----------------------------------------------------------------

const wallTick = 10 * time.Millisecond

func (s *Sim) run() {
	defer close(s.done)
	t := time.NewTicker(wallTick)
	defer t.Stop()

	for {
		select {
		case <-s.stop:
			return
		case f := <-s.fromARX:
			s.mu.Lock()
			s.fromGround(f)
			s.mu.Unlock()
		case now := <-t.C:
			s.mu.Lock()
			if !s.paused {
				s.carry += s.speed
				for ; s.carry >= 1; s.carry-- {
					s.step()
				}
			}
			s.flush(now)
			s.mu.Unlock()
		}
	}
}

// step is 10 ms of the pad: physics, cortex's tick, two bus transactions and,
// every 50 ms, the navigator.
func (s *Sim) step() {
	p := s.plant
	before := struct{ lift, apogee, land, burn, relief bool }{p.LiftedOff, p.Apogee, p.Landed, p.Burning, p.ReliefOpen > 0}
	plume := p.VentPlume
	offRail := p.OffRailMs

	s.boards.applyOutputs()
	p.Step()
	s.tMs += 10
	s.cortex.Tick(s.tMs)

	for i := 0; i < 2; i++ {
		tx := s.cortex.BusNext(s.tMs)
		if reply := s.boards.Answer(tx); reply != nil {
			s.cortex.BusReply(reply, s.tMs)
		} else {
			s.cortex.BusTimeout(s.tMs)
		}
	}

	if s.tMs%50 == 0 {
		s.cortex.Navigator(s.boards.NavigatorFrame(uint32(s.started.Unix())+s.tMs/1000), s.tMs)
		if f := s.cortex.NavigatorNext(); f != nil {
			s.boards.NavigatorTold(f)
		}
	}

	now := float64(s.tMs) / 1000
	if s.fired && now > s.outputUntil && s.outputUntil > 0 {
		s.outputUntil = 0 // Sparky drops the igniter after its burn; fired stays latched
	}
	if plume != PlumeWhite && p.VentPlume == PlumeWhite {
		s.note("plume", fmt.Sprintf("The vent is blowing white: liquid at the dip tube, the tank is full (%.1f kg)", p.Ox.M))
	}
	if !before.burn && p.Burning {
		s.note("burn", "Combustion: the motor is burning")
	}
	if before.burn && !p.Burning {
		s.note("burnout", fmt.Sprintf("Burnout, %.1f kg of N2O left in the tank", p.Ox.M))
	}
	if !before.lift && p.LiftedOff {
		s.note("liftoff", "Liftoff")
	}
	if !before.apogee && p.Apogee {
		s.note("apogee", fmt.Sprintf("Apogee at %.0f m", p.Alt))
	}
	if !before.land && p.Landed {
		s.note("landed", "Touchdown")
	}
	if !before.relief && p.ReliefOpen > 0 {
		s.note("relief", fmt.Sprintf("The tank's relief valve lifted at %.1f bar", (p.TankPressure()-atmosphere)/1e5))
	}
	if offRail == 0 && p.OffRailMs != 0 {
		s.note("rail", fmt.Sprintf("Off the %.0f m rail at %.1f m/s (EuRoC asks for 30)", p.Cfg.RailM, p.OffRailMs))
	}
	if p.Burning && !before.burn {
		s.burnAt = float64(s.tMs) / 1000
	}
	if !p.OnStand && !p.LiftedOff && p.Burning && !s.held && float64(s.tMs)/1000-s.burnAt > 0.5 {
		s.held = true
		s.note("held", fmt.Sprintf("Burning but still on the rail: %.0f N of thrust against the shear pins' %.0f N", p.Thrust, p.Cfg.ShearPinN))
	}
	for _, n := range p.notes {
		switch n {
		case "burst":
			s.note("burst", fmt.Sprintf("BURST DISK: it went at %.1f bar and the tank is venting through it", (p.TankPressure()-atmosphere)/1e5))
		case "qd_n2", "qd_n2o":
			which, line := "N2", p.N2Line
			if n == "qd_n2o" {
				which, line = "N2O", p.N2OLine
			}
			s.note("qd", fmt.Sprintf("The %s quick connector did not let go (hose at %.1f bar, QD branch at %.1f bar)", which, (line-atmosphere)/1e5, (p.QDSupply-atmosphere)/1e5))
		}
	}
	p.notes = p.notes[:0]
}

// --- mission control and Sparky ---------------------------------------------

// link quality as cortex hears the ground: strong on the pad, free-space loss
// with altitude after.
func (s *Sim) link() (rssi, snrQ int32) {
	d := math.Hypot(300, math.Max(s.plant.Alt, 0))
	dbm := -38 - 20*math.Log10(d/300)
	snr := math.Min(12, math.Max(-15, (dbm+105)/2))
	return int32(math.Round(dbm)), int32(math.Round(snr * 4))
}

// fromGround is one frame from ARX, as mission control handles it.
func (s *Sim) fromGround(f []byte) {
	pkt := decode(f)
	if pkt == nil {
		return
	}
	switch {
	case pkt.Header.CommandID == commandid.Buzzer:
		return // mission control's own buzzer: no reply
	case pkt.Header.TargetID == communicatorid.Ignition:
		s.reply(s.sparkyStatus())
	case pkt.Header.CommandID == commandid.Fire:
		s.fire(f)
	default:
		rssi, snr := s.link()
		r := s.cortex.Ground(f, s.tMs, rssi, snr)
		if pkt.Header.CommandID == commandid.SetRouting {
			s.boards.SetRouting(s.cortex.Routing())
		}
		s.reply(r)
	}
}

// fire is mission control's fire handshake (firmware fire_seq.cpp): Sparky
// first, cortex only on Sparky's ACK, and Sparky lights the e-match on
// hearing cortex's ACK.
func (s *Sim) fire(f []byte) {
	now := float64(s.tMs) / 1000
	if !s.sparkyKey {
		s.reply(frame(communicatorid.Ignition, communicatorid.MissionControl, commandid.Nack, []byte{byte(commandid.Fire)}))
		s.note("fire", "FIRE refused by Sparky: the arm key is off")
		return
	}
	s.primedAt = now
	s.reply(frame(communicatorid.Ignition, communicatorid.MissionControl, commandid.Ack, []byte{byte(commandid.Fire)}))

	rssi, snr := s.link()
	r := s.cortex.Ground(f, s.tMs, rssi, snr)
	s.reply(r)
	if pkt := decode(r); pkt != nil && pkt.Header.CommandID == commandid.Ack && s.sparkyKey {
		s.fired = true
		s.outputUntil = now + 5
		if s.plant.Faults.EmatchDud {
			s.note("fire", "FIRE: Sparky drove the e-match, which did not light")
		} else {
			s.plant.Ignited = true
			s.note("fire", "FIRE: e-match lit")
		}
	} else {
		s.note("fire", "FIRE refused by cortex: not armed")
	}
	s.primedAt = -1
}

func (s *Sim) sparkyStatus() []byte {
	now := float64(s.tMs) / 1000
	var flags uint8 = payload.IgnitionFlagHeard
	if s.sparkyKey {
		flags |= payload.IgnitionFlagKey
	}
	if s.primedAt >= 0 && now-s.primedAt < 1 {
		flags |= payload.IgnitionFlagPrimed
	}
	if s.fired {
		flags |= payload.IgnitionFlagFired
	}
	if s.outputUntil > now {
		flags |= payload.IgnitionFlagOutput
	}
	d := payload.IgnitionData{
		Flags: flags, RSSIDbm: -47, SNRQdB: 38,
		UptimeS: uint32(time.Since(s.started).Seconds()), VsysMV: 4980, MCUTemp: 312,
	}
	return frame(communicatorid.Ignition, communicatorid.MissionControl, commandid.Ack, ackBody(commandid.Status, &d))
}

// reply queues a frame for ARX after the air's round trip, unless the link
// is down.
func (s *Sim) reply(f []byte) {
	if f == nil || s.plant.Faults.LinkLoss {
		return
	}
	s.pending = append(s.pending, delayed{time.Now().Add(replyDelay), f})
}

func (s *Sim) flush(now time.Time) {
	kept := s.pending[:0]
	for _, d := range s.pending {
		if now.Before(d.due) {
			kept = append(kept, d)
			continue
		}
		select {
		case s.toARX <- d.frame:
		default: // nobody reading: the port is gone
		}
	}
	s.pending = kept
}

// --- controls -----------------------------------------------------------------

// Elapsed is the time on the simulated pad since its last reset.
func (s *Sim) Elapsed() time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()
	return time.Duration(s.tMs) * time.Millisecond
}

func (s *Sim) Status() Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.plant
	of := 0.0
	if p.FuelFlow > 0 {
		of = p.OxFlow / p.FuelFlow
	}
	tr := Truth{
		OxKg: p.Ox.M, LiquidLevel: p.LiquidLevel(),
		TankBar: (p.TankPressure() - atmosphere) / 1e5, TankC: p.Ox.T - kelvin,
		COPVBar: (p.COPVPressure() - atmosphere) / 1e5, BottleKg: p.Bottle.M,
		N2LineBar: (p.N2Line - atmosphere) / 1e5, N2OLineBar: (p.N2OLine - atmosphere) / 1e5,
		N2Connected: p.N2Connected, N2OConnected: p.N2OConnected,
		ThrustN: p.Thrust, Burning: p.Burning, Ignited: p.Ignited,
		AltitudeM: p.Alt, VelocityMs: p.Vz, LiftedOff: p.LiftedOff, Landed: p.Landed,
		ValveOpen: p.Pos, VentPlume: p.VentPlume,
		COPVC: p.COPV.T - kelvin, ChamberBar: (p.Chamber - p.ambientP()) / 1e5,
		MainLineBar: (p.MainLine - p.ambientP()) / 1e5,
		OxFlowKgS:   p.OxFlow, OF: of, FuelKg: p.FuelKg(),
		ReliefOpen: p.ReliefOpen > 0, BurstDisk: p.Burst, OffRailMs: p.OffRailMs,
		BurstAtBar: (p.BurstAt - atmosphere) / 1e5, RegulatorOK: !p.Faults.RegulatorWeak,
	}
	return Status{
		Scenario: s.scenario, TimeS: float64(s.tMs) / 1000, Speed: s.speed, Paused: s.paused,
		SparkyKey: s.sparkyKey, Faults: p.Faults, Firmware: FirmwareRev(), Truth: tr,
		Events: append([]Event(nil), s.events...),
	}
}

// Control is one instruction from the sim tab's control panel.
type Control struct {
	Action   string   `json:"action"` // speed, pause, resume, reset, key, fault, clear_faults, reconnect_qd, replace_disk
	Value    float64  `json:"value"`
	On       bool     `json:"on"`
	Scenario Scenario `json:"scenario"`
	Preset   string   `json:"preset"` // reset only: see applyPreset
	Fault    string   `json:"fault"`  // see SetFault
	Target   int      `json:"target"` // the valve, sensor or hydra a fault is on
}

func (s *Sim) Apply(c Control) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch c.Action {
	case "speed":
		s.speed = math.Max(0.25, math.Min(20, c.Value))
	case "pause":
		s.paused = true
	case "resume":
		s.paused = false
	case "reset":
		if err := s.reset(c.Scenario); err != nil {
			return err
		}
		return s.applyPreset(c.Preset)
	case "key":
		s.sparkyKey = c.On
		if c.On {
			s.note("key", "Sparky's arm key turned ON")
		} else {
			s.note("key", "Sparky's arm key turned OFF")
		}
	case "fault":
		return s.setFault(c.Fault, c.Target, c.On, c.Value)
	case "clear_faults":
		s.plant.Faults = Faults{}
		s.note("fault", "All faults cleared")
	case "reconnect_qd":
		s.plant.N2Connected, s.plant.N2OConnected = true, true
		s.note("qd", "Quick disconnects put back")
	case "replace_disk":
		s.plant.Burst = false
		s.note("burst", "A new burst disk fitted")
	default:
		return fmt.Errorf("unknown sim control %q", c.Action)
	}
	return nil
}

// applyPreset puts the pad part-way through a mission, physically: the tanks
// as they would be, cortex still IDLE. A lesson about arming should not open
// with ten minutes of filling.
func (s *Sim) applyPreset(name string) error {
	p := s.plant
	amb := p.ambientK()
	n2 := func() {
		// Filled to 150 bar and settled back to the air's temperature.
		m := p.COPV.massAt(150e5+atmosphere, amb)
		p.N2Bottle.M -= m - p.COPV.M
		p.COPV.M, p.COPV.T, p.COPV.Twall = m, amb, amb
		p.N2Line = p.COPVPressure()
	}
	switch name {
	case "", "empty":
		return nil
	case "n2_filled":
		n2()
	case "n2o_filled":
		n2()
		// Filled as the INVICTUS II checklist fills (band 35-38 bar): about
		// 88 % full at the band's saturation temperature, the wall chilled
		// with it, the line still holding pressure until someone purges it.
		const t = 276.0
		ox := 0.88 * p.Cfg.OxTankL / 1000 * n2oRhoL(t)
		p.Ox = newVessel(p.Cfg.OxTankL/1000, ox, t, p.Cfg.TankWallJK, p.Cfg.TankAreaM2*p.Cfg.WallHVapour)
		p.Bottle = newVessel(p.Cfg.N2OBottleL/1000, p.Bottle.M-ox*1.3, p.Bottle.T-6, 24000, 150)
		p.UllageN2 = 0
		p.N2OLine = p.TankPressure()
		for i := range p.tSeen {
			if i <= TProbe5 {
				p.tSeen[i] = t
			}
		}
	default:
		return fmt.Errorf("unknown preset %q", name)
	}
	s.note("preset", fmt.Sprintf("Pad set to %s", name))
	return nil
}

// setFault turns one fault on or off. The names are the frontend's.
func (s *Sim) setFault(name string, target int, on bool, value float64) error {
	f := &s.plant.Faults
	inRange := func(n int) error {
		if target < 0 || target >= n {
			return fmt.Errorf("fault %s: no target %d", name, target)
		}
		return nil
	}
	state := "cleared"
	if on {
		state = "injected"
	}
	switch name {
	case "stuck_valve":
		if err := inRange(int(valve.Count)); err != nil {
			return err
		}
		f.StuckValve[target] = on
		s.note("fault", fmt.Sprintf("Fault %s: %s valve stuck", state, valve.Valve(target).ToString()))
	case "leaky_valve":
		if err := inRange(int(valve.Count)); err != nil {
			return err
		}
		f.LeakyValve[target] = on
		s.note("fault", fmt.Sprintf("Fault %s: %s valve does not seal", state, valve.Valve(target).ToString()))
	case "sensor_dead":
		if err := inRange(PressureCount); err != nil {
			return err
		}
		f.SensorDead[target] = on
		s.note("fault", fmt.Sprintf("Fault %s: pressure sensor %d open wire", state, target))
	case "sensor_offset":
		if err := inRange(PressureCount); err != nil {
			return err
		}
		f.SensorOffset[target] = 0
		if on {
			f.SensorOffset[target] = value
		}
		s.note("fault", fmt.Sprintf("Fault %s: pressure sensor %d reads %+.1f bar off", state, target, value))
	case "tank_leak":
		f.TankLeakCdA = 0
		if on {
			// A weeping fitting: a fraction of the vent, slow enough to read.
			f.TankLeakCdA = 3e-7
		}
		s.note("fault", fmt.Sprintf("Fault %s: N2O tank leak", state))
	case "hydra_offline":
		if err := inRange(4); err != nil {
			return err
		}
		f.HydraOffline[target] = on
		s.note("fault", fmt.Sprintf("Fault %s: %s lost power", state, (communicatorid.FirstHydra+communicatorid.CommunicatorID(target)).String()))
	case "thermo_dead":
		if err := inRange(TempCount); err != nil {
			return err
		}
		f.ThermoDead[target] = on
		s.note("fault", fmt.Sprintf("Fault %s: thermocouple %d open", state, target))
	case "regulator_weak":
		f.RegulatorWeak = on
		s.note("fault", fmt.Sprintf("Fault %s: the regulator flows only what INVICTUS II's did", state))
	case "qd_stuck":
		f.QDStuck = on
		s.note("fault", fmt.Sprintf("Fault %s: the quick connectors stick", state))
	case "link_loss":
		f.LinkLoss = on
		s.note("fault", fmt.Sprintf("Fault %s: ground link lost", state))
	case "ematch_dud":
		f.EmatchDud = on
		s.note("fault", fmt.Sprintf("Fault %s: the e-match is a dud", state))
	default:
		return fmt.Errorf("unknown fault %q", name)
	}
	return nil
}
