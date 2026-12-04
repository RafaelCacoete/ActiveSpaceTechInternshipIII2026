package sim

import (
	"testing"

	"missioncontrol/backend/models/command"
	"missioncontrol/backend/models/missionstate"
	"missioncontrol/backend/models/packet/commandid"
	"missioncontrol/backend/models/packet/communicatorid"
	"missioncontrol/backend/models/packet/payload"
	"missioncontrol/backend/models/packet/programid"
	"missioncontrol/backend/models/valve"
	"missioncontrol/backend/models/valve/valveoverride"
)

// stopped builds a simulator without its loop, for tests that step it by hand.
func stopped(t *testing.T, sc Scenario) *Sim {
	t.Helper()
	s := &Sim{fromARX: make(chan []byte, 64), toARX: make(chan []byte, 256), speed: 1, seed: 1}
	if err := s.reset(sc); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.cortex.Close() })
	return s
}

func (s *Sim) advance(seconds float64) {
	for i := 0; i < int(seconds*100); i++ {
		s.step()
	}
}

// send is ARX sending one command through mission control; it returns the
// replies, decoded.
func (s *Sim) send(t *testing.T, cmd command.ICommand) []command.Response {
	t.Helper()
	pkt := cmd.ToPacket()
	s.fromGround(pkt.ToBytes())
	var out []command.Response
	for _, d := range s.pending {
		out = append(out, decodeOne(t, d.frame))
	}
	s.pending = nil
	return out
}

func (s *Sim) status(t *testing.T) command.ParsedStatusResponse {
	t.Helper()
	res := s.send(t, &command.StatusCommand{})
	if len(res) != 1 {
		t.Fatalf("status: %d replies", len(res))
	}
	st, ok := res[0].Data.(command.ParsedStatusResponse)
	if !ok {
		t.Fatalf("status: %T", res[0].Data)
	}
	return st
}

func bar(r *float64) float64 {
	if r == nil {
		return -1
	}
	return *r
}

func (s *Sim) state() (missionstate.MissionState, uint8) {
	st, sub, _ := s.cortex.State()
	return missionstate.MissionState(st), sub
}

func fill(p programid.ProgramID, trigP, targP, trigT, targT float64) *command.FillExecCommand {
	return &command.FillExecCommand{Program: p, TriggerP: trigP, TargetP: targP, TriggerT: trigT, TargetT: targT}
}

// A static fire from an empty rocket to burnout, every command through the
// firmware cortex, every reading through its routing and decoding.
func TestAStaticFireFromEmptyToBurnout(t *testing.T) {
	s := stopped(t, StaticFire)
	s.advance(1)

	st := s.status(t)
	if st.HydraUF.RegOutPressure == nil || bar(st.HydraUF.RegOutPressure) > 1 {
		t.Fatalf("an empty tank reads %v bar", bar(st.HydraUF.RegOutPressure))
	}

	// N2 into the COPV, to 150 bar.
	s.send(t, fill(programid.FillN2, 0, 150, 0, 0))
	s.advance(0.1)
	if st, sub := s.state(); st != missionstate.FillN2 || sub != subFillCOPV {
		t.Fatalf("after FILL_N2: state %d substate %d", st, sub)
	}
	s.advance(120)
	if _, sub := s.state(); sub != subIdle {
		t.Fatalf("COPV never reached 150 bar: %.1f", bar(s.status(t).HydraUF.COPVPressure))
	}
	if p := bar(s.status(t).HydraUF.COPVPressure); p < 148 || p > 160 {
		t.Fatalf("COPV at %.1f bar after the fill", p)
	}

	// The INVICTUS II checklist: pre-pressurise 7/5, then N2O venting above
	// 38 bar, back to filling at 35, with the supply between 2 and 7 C.
	s.send(t, fill(programid.PrePressurize, 7, 5, 0, 0))
	s.advance(30)
	s.send(t, fill(programid.FillN2O, 38, 35, 2, 7))
	if st, _ := s.state(); st != missionstate.FillN2O {
		t.Fatalf("after FILL_N2O: state %d", st)
	}
	// The program vents between 35 and 38 bar until the vent blows white.
	for i := 0; i < 1500 && s.plant.VentPlume != PlumeWhite; i++ {
		s.advance(1)
	}
	if s.plant.VentPlume != PlumeWhite {
		t.Fatalf("no white plume after 25 minutes: %.1f kg, level %.2f", s.plant.Ox.M, s.plant.LiquidLevel())
	}
	if s.plant.Ox.M < 5.5 {
		t.Fatalf("full with only %.1f kg of N2O", s.plant.Ox.M)
	}
	if lvl := s.plant.LiquidLevel(); lvl < 0.5 {
		t.Fatalf("liquid level %.2f", lvl)
	}

	// Topped up with N2, armed, keyed, fired.
	s.send(t, fill(programid.PostPressurize, 52, 50, 0, 0))
	s.advance(15)
	if p := bar(s.status(t).HydraLF.TankBottomPressure); p < 49 || p > 52 {
		t.Fatalf("post-pressurized to only %.1f bar", p)
	}
	s.send(t, &command.ArmCommand{})
	if st, _ := s.state(); st != missionstate.Armed {
		t.Fatalf("after ARM: state %d", st)
	}
	// Main shut: the cross below it vents through the injector (2026-12-01).
	if p := bar(s.status(t).HydraLF.MainPressure); p > 1 {
		t.Fatalf("Pressure Main %.1f bar with main shut", p)
	}

	// The key is off: Sparky refuses, and cortex never hears the FIRE.
	res := s.send(t, &command.FireCommand{})
	if len(res) != 1 {
		t.Fatalf("a keyless FIRE got %d answers", len(res))
	}
	if _, ok := res[0].Data.(command.ParsedNackResponse); !ok {
		t.Fatalf("a keyless FIRE was answered %T", res[0].Data)
	}

	s.Apply(Control{Action: "key", On: true})
	res = s.send(t, &command.FireCommand{})
	if len(res) != 2 {
		t.Fatalf("FIRE got %d answers, want Sparky's and cortex's", len(res))
	}
	for _, r := range res {
		if _, ok := r.Data.(command.ParsedNackResponse); ok {
			t.Fatalf("FIRE refused: %+v", r.Data)
		}
	}

	s.advance(2.5) // ignition -> launch on the injector's heat or the timer
	if st, _ := s.state(); st != missionstate.Launch {
		t.Fatalf("2.5 s after FIRE: state %d", st)
	}
	s.advance(1)
	if !s.plant.Burning || s.plant.Thrust < 1200 {
		t.Fatalf("1 s into the burn: burning %v, %.0f N", s.plant.Burning, s.plant.Thrust)
	}
	if w := s.status(t).LiftR.Loadcell1; w < 50 {
		t.Fatalf("thrust cell 1 reads %v kgf", w)
	}
	// Pressure Main, through cortex's routing and its 0-5 V decode: the cross
	// sits between the tank and the chamber while the oxidiser flows.
	burn := s.status(t).HydraLF
	if pm, pc, pt := bar(burn.MainPressure), bar(burn.ChamberPressure), bar(burn.TankBottomPressure); pm <= pc || pm >= pt {
		t.Fatalf("Pressure Main %.1f bar, want between chamber %.1f and tank %.1f", pm, pc, pt)
	}
	// T-Main is unrouted by default: null, whatever the line is doing.
	if burn.MainTemperature != nil {
		t.Fatalf("T-Main reads %v unrouted", *burn.MainTemperature)
	}
	s.advance(20)
	if s.plant.Burning {
		t.Fatal("still burning 20 s later")
	}
}

// A valve opened by hand reaches the plant through cortex's overrides, its
// routing and the hydra, and its state comes back the same way.
func TestAManualValveGoesRoundTheWholeLoop(t *testing.T) {
	s := stopped(t, StaticFire)
	s.advance(1)
	s.send(t, &command.UpdateValveCommand{Valve: valve.Vent, Override: valveoverride.Open})
	s.advance(0.5)
	if s.plant.Pos[valve.Vent] < 1 {
		t.Fatalf("vent at %.2f", s.plant.Pos[valve.Vent])
	}
	if st := s.status(t); st.HydraUF.VentValve != 1 { // valvestate.Opened
		t.Fatalf("vent reads %v", st.HydraUF.VentValve)
	}
}

// FIRE outside Armed is NACKed by cortex itself, after Sparky's ACK.
func TestFireWhenNotArmedIsRefusedByCortex(t *testing.T) {
	s := stopped(t, StaticFire)
	s.Apply(Control{Action: "key", On: true})
	s.advance(0.5)
	res := s.send(t, &command.FireCommand{})
	if len(res) != 2 {
		t.Fatalf("%d answers", len(res))
	}
	nack, ok := res[1].Data.(command.ParsedNackResponse)
	if !ok || nack.Cmd != commandid.Fire {
		t.Fatalf("cortex answered %+v", res[1].Data)
	}
	if s.plant.Ignited {
		t.Fatal("the e-match lit on a refused FIRE")
	}
}

// A dead regulator-outlet transducer reads null, not zero, through cortex's decode.
func TestAnOpenWireReadsNoReading(t *testing.T) {
	s := stopped(t, StaticFire)
	s.Apply(Control{Action: "fault", Fault: "sensor_dead", Target: PRegOut, On: true})
	s.advance(0.5)
	if r := s.status(t).HydraUF.RegOutPressure; r != nil {
		t.Fatalf("an open wire reads %v bar", *r)
	}
}

// PI-UF is the regulator outlet, not the tank: with the pressurizing valve
// shut it reads the lock-up while the tank sits far below it. Reading it as
// the tank is what kept the N2O fill venting on the 2026-10-21 test.
func TestTheTopTapReadsTheRegulatorNotTheTank(t *testing.T) {
	s := stopped(t, StaticFire)
	s.plant.COPV = newGasTank(s.plant.COPV.V, 200e5+atmosphere, s.plant.ambientK(), 2000, 10, 2)
	s.advance(0.5)
	st := s.status(t)
	top, bottom := st.HydraUF.RegOutPressure, st.HydraLF.TankBottomPressure
	if top == nil || bottom == nil {
		t.Fatal("no reading")
	}
	set := s.plant.Cfg.RegulatorSetBar
	if *top < set-2 || *top > set+2 {
		t.Fatalf("PI-UF reads %.1f bar, want the regulator's %.0f", *top, set)
	}
	if *bottom > set-10 {
		t.Fatalf("tank at %.1f bar: the case needs it well under the lock-up", *bottom)
	}
}

// Ox safety: a full tank warming past 52 bar is vented by cortex on its own,
// in IDLE, with nobody asking.
func TestOxSafetyVentsAWarmFullTank(t *testing.T) {
	s := stopped(t, StaticFire)
	s.plant.Ox = newVessel(s.plant.Ox.V, 5.6, 292.8, s.plant.Cfg.TankWallJK, 50) // ~53 bar
	for i := 0; i < 100 && !s.plant.Command[valve.Vent]; i++ {
		s.advance(0.1)
	}
	if !s.plant.Command[valve.Vent] {
		t.Fatalf("no vent at %.1f bar", (s.plant.TankPressure()-atmosphere)/1e5)
	}
	if _, _, ox := s.cortex.State(); ox != 1 {
		t.Fatalf("ox safety region %d, want venting", ox)
	}
	if p := (s.plant.TankPressure() - atmosphere) / 1e5; p < 51 {
		t.Fatalf("vented early, at %.1f bar", p)
	}
	// And it lets go once the tank is back under 50.
	for i := 0; i < 1200 && s.plant.Command[valve.Vent]; i++ {
		s.advance(0.1)
	}
	if s.plant.Command[valve.Vent] {
		t.Fatalf("still venting at %.1f bar", (s.plant.TankPressure()-atmosphere)/1e5)
	}
}

const (
	subIdle     = 1 // SUB_IDLE
	subFillCOPV = 3 // SUB_FILL_COPV
)

// A lesson can start part-way through a mission: the tanks as they would be,
// cortex still idle and reading them through its own routing.
func TestAPresetFillsThePadAndCortexSeesIt(t *testing.T) {
	s := stopped(t, StaticFire)
	if err := s.Apply(Control{Action: "reset", Scenario: StaticFire, Preset: "n2o_filled"}); err != nil {
		t.Fatal(err)
	}
	s.advance(1)
	if st, _ := s.state(); st != missionstate.Idle {
		t.Fatalf("state %d", st)
	}
	st := s.status(t)
	if p := bar(st.HydraUF.COPVPressure); p < 145 || p > 155 {
		t.Fatalf("COPV %.1f bar", p)
	}
	if p := bar(st.HydraLF.TankBottomPressure); p < 30 || p > 40 {
		t.Fatalf("tank %.1f bar, want a cold full tank", p)
	}
	if l := s.plant.LiquidLevel(); l < 0.8 || l > 0.9 {
		t.Fatalf("level %.2f", l)
	}
	if err := s.Apply(Control{Action: "reset", Preset: "nonsense"}); err == nil {
		t.Fatal("an unknown preset was taken")
	}
}

// The servos are pressurizing and N2O fill (firmware 27e2b85); each moves
// because cortex sends its angles with the SET_OUTPUTS, and the solenoids
// move as before. A valve routed onto a servo channel with no angles of its
// own gets no pulse on that pin and stays where it was, as on the hardware.
func TestAServoValveMovesOnlyWithItsAngles(t *testing.T) {
	s := stopped(t, StaticFire)
	s.advance(1)
	for _, v := range []valve.Valve{valve.Pressurizing, valve.N2OFill, valve.N2QuickDc} {
		s.send(t, &command.UpdateValveCommand{Valve: v, Override: valveoverride.Open})
	}
	s.advance(2)
	for _, v := range []valve.Valve{valve.Pressurizing, valve.N2OFill, valve.N2QuickDc} {
		if s.plant.Pos[v] < 1 {
			t.Fatalf("%v at %.2f", v, s.plant.Pos[v])
		}
	}

	// Back to a fresh pad, with the N2 disconnect moved onto HYDRA_N2's free
	// servo channel: a valid table, and a valve with no angles there.
	s = stopped(t, StaticFire)
	s.advance(1)
	w := s.cortex.Routing()
	w.Valves[valve.N2QuickDc] = payload.Route{Board: communicatorid.HydraN2, Channel: 4} // HYDRA_SERVO_VALVE_2
	routing := command.RoutingFromWire(&w)
	s.send(t, &command.SetRoutingCommand{Routing: routing})
	if got := s.cortex.Routing().Valves[valve.N2QuickDc]; got.Channel != 4 {
		t.Fatalf("cortex did not take the routing: %+v", got)
	}
	s.send(t, &command.UpdateValveCommand{Valve: valve.N2QuickDc, Override: valveoverride.Open})
	s.advance(2)
	if s.plant.Pos[valve.N2QuickDc] != 0 {
		t.Fatalf("N2 disconnect moved to %.2f on a servo with no angles", s.plant.Pos[valve.N2QuickDc])
	}
}

// Hydra 1 and Hydra 3 swap roles: cortex now reaches the UF role at Hydra 3's
// address, and everything on that role still works, the valves and the sensors.
func TestHydrasCanSwapRoles(t *testing.T) {
	s := stopped(t, StaticFire)
	s.advance(1)

	w := s.cortex.Routing()
	w.HydraRoles[0], w.HydraRoles[2] = communicatorid.HydraN2, communicatorid.HydraUF
	routing := command.RoutingFromWire(&w)
	s.send(t, &command.SetRoutingCommand{Routing: routing})
	if got := s.cortex.Routing().HydraRoles; got != w.HydraRoles {
		t.Fatalf("cortex did not take the roles: %v", got)
	}

	// Pressurizing is on the UF role's servo, N2 fill on the N2 role's valve.
	for _, v := range []valve.Valve{valve.Pressurizing, valve.N2Fill} {
		s.send(t, &command.UpdateValveCommand{Valve: v, Override: valveoverride.Open})
	}
	s.advance(2)
	for _, v := range []valve.Valve{valve.Pressurizing, valve.N2Fill} {
		if s.plant.Pos[v] < 1 {
			t.Errorf("%v at %.2f after the swap", v, s.plant.Pos[v])
		}
	}
}
