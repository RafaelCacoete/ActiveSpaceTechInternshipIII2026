package analysis

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"missioncontrol/backend/models/missionstate"
	"missioncontrol/backend/models/valve/valvestate"
)

// ValveEffects says which channels a valve moving should show up on, after
// the two P&IDs (INV2_Firmware/docs). A draft for the propulsion team to
// correct: it decides where the detector looks, not what it finds.
var ValveEffects = map[int][]string{
	0: {"regOut", "tankBottom", "copv"},                                                          // Pressurizing: COPV into the ullage
	1: {"regOut", "tankBottom", "probe1", "probe5"},                                              // Vent
	2: {"regOut", "tankBottom", "probe5"},                                                        // Abort: dumps from the bottom
	3: {"regOut", "tankBottom", "mainPressure", "chamber", "thrust", "injectorTemp", "mainTemp"}, // Main: the cross below it sees it first
	4: {"regOut", "tankBottom", "n2oSupply", "bottleWeight", "probe5"},                           // N2O fill
	5: {"n2oSupply"},                                                                             // N2O purge
	6: {"copv", "n2Supply"},                                                                      // N2 fill
	7: {"n2Supply"},                                                                              // N2 purge
	8: {"qd"},                                                                                    // N2O quick disconnect
	9: {"qd"},                                                                                    // N2 quick disconnect
}

// minDelta is the smallest change worth calling a response, by unit.
var minDelta = map[string]float64{"bar": 0.5, "°C": 1, "kgf": 5, "kg": 0.2}

// Event is something that happened at a moment of the recording, found in
// it rather than recorded as such: a state change, a valve moving, what a
// channel did in answer to it.
type Event struct {
	ID       string   `json:"id"`
	T        int64    `json:"t"`            // ms
	T2       *int64   `json:"t2,omitempty"` // the end, for an event with a duration
	Kind     string   `json:"kind"`         // state, command, valve, response, dropout
	Title    string   `json:"title"`
	Detail   string   `json:"detail,omitempty"`
	Channel  string   `json:"channel,omitempty"` // a response's or a dropout's
	Delta    *float64 `json:"delta,omitempty"`   // a response's size
	Severity string   `json:"severity"`          // info, notable, warning
}

func settled(s uint8) bool {
	return valvestate.ValveState(s) == valvestate.Opened || valvestate.ValveState(s) == valvestate.Closed
}

// signed is a change with its sign and unit: +3.20 bar, −12.5 °C.
func signed(x float64, unit string) string {
	d := 2
	if math.Abs(x) >= 10 {
		d = 1
	}
	sign := "+"
	if x < 0 {
		sign = "−"
	}
	return fmt.Sprintf("%s%.*f %s", sign, d, math.Abs(x), unit)
}

// response is how a channel answered something at t0.
type response struct {
	delta, base, peakRate float64
	tPeak                 int64
}

// responseAt: a channel's level just before t0, against the furthest it went
// up to until. Nil when the move is inside the channel's own noise.
func responseAt(t []int64, c *Channel, t0, until int64) *response {
	var pre []float64
	for i := lowerBound(t, float64(t0-1500)); i < len(t) && t[i] < t0-50; i++ {
		if !isGap(c.Values[i]) {
			pre = append(pre, float64(c.Values[i]))
		}
	}
	if len(pre) < 3 {
		return nil
	}
	base := median(pre)
	var ss float64
	for _, v := range pre {
		ss += (v - base) * (v - base)
	}
	noise := math.Sqrt(ss / float64(len(pre)))

	r := response{base: base, tPeak: t0}
	havePrev := false
	var prevT int64
	var prevV float64
	for i := lowerBound(t, float64(t0)); i < len(t) && t[i] <= until; i++ {
		if isGap(c.Values[i]) {
			continue
		}
		v := float64(c.Values[i])
		if math.Abs(v-base) > math.Abs(r.delta) {
			r.delta, r.tPeak = v-base, t[i]
		}
		if havePrev && t[i] > prevT {
			if rt := (v - prevV) / (float64(t[i]-prevT) / 1000); math.Abs(rt) > math.Abs(r.peakRate) {
				r.peakRate = rt
			}
		}
		havePrev, prevT, prevV = true, t[i], v
	}
	if math.Abs(r.delta) < math.Max(4*noise, minDelta[c.Unit]) {
		return nil
	}
	return &r
}

// Phase is a stretch of one mission state.
type Phase struct {
	State uint8 `json:"state"`
	T0    int64 `json:"t0"`
	T1    int64 `json:"t1"`
}

// phases are the stretches of each mission state, for the bands behind the
// charts: from a state's first frame to its last.
func phases(s *Series) []Phase {
	var out []Phase
	for i, st := range s.State {
		if n := len(out); n > 0 && out[n-1].State == st {
			out[n-1].T1 = s.T[i]
		} else {
			out = append(out, Phase{st, s.T[i], s.T[i]})
		}
	}
	return out
}

// findEvents is everything the page can say happened, oldest first.
func findEvents(s *Series) []Event {
	var out []Event
	t := s.T
	end := s.End()
	i64 := func(x int64) *int64 { return &x }

	// Mission state, each change with the phase it began.
	for i := 1; i < len(s.State); i++ {
		prev, cur := missionstate.MissionState(s.State[i-1]), missionstate.MissionState(s.State[i])
		if cur != prev {
			sev := "info"
			if cur == missionstate.Abort {
				sev = "warning"
			}
			out = append(out, Event{ID: fmt.Sprintf("state-%d", i), T: t[i], Kind: "state",
				Title: fmt.Sprintf("%s → %s", prev, cur), Severity: sev})
		} else if s.Substate[i] != s.Substate[i-1] {
			out = append(out, Event{ID: fmt.Sprintf("sub-%d", i), T: t[i], Kind: "state",
				Title: fmt.Sprintf("%s: %s", cur, missionstate.Substate(s.Substate[i])), Severity: "info"})
		}
	}

	// What the operator sent, and what came back.
	for k, c := range s.Commands {
		answer, sev := "no answer", "warning"
		if c.Answer != "" {
			answer = fmt.Sprintf("%s from %s in %d ms", strings.ToUpper(c.Answer), c.From, c.AnswerT-c.T)
			if c.Answer == "ack" {
				sev = "info"
			}
		}
		out = append(out, Event{ID: fmt.Sprintf("cmd-%d", k), T: c.T, Kind: "command",
			Title: c.Text, Detail: answer, Severity: sev})
	}

	// Valves, as their feedback says they moved, and what each one did to
	// the channels it should touch.
	for _, v := range s.Valves {
		type move struct {
			i    int
			open bool
		}
		var moves []move
		if len(v.States) > 0 {
			last := v.States[0]
			for i := 1; i < len(v.States); i++ {
				st := v.States[i]
				if settled(st) && settled(last) && st != last {
					moves = append(moves, move{i, valvestate.ValveState(st) == valvestate.Opened})
				}
				if settled(st) {
					last = st
				}
			}
		}
		for m, mv := range moves {
			t0 := t[mv.i]
			next := end
			if m+1 < len(moves) {
				next = t[moves[m+1].i]
			}
			until := min(t0+6000, next)

			by := "by the fill program or ox safety"
			for j := len(s.Commands) - 1; j >= 0; j-- {
				c := s.Commands[j]
				if c.Kind == "valve" && c.Valve != nil && *c.Valve == v.ID && c.T <= t0 && t0-c.T < 3000 {
					by = fmt.Sprintf("commanded %d ms before", t0-c.T)
					break
				}
			}
			how := "closed"
			if mv.open {
				how = "opened"
			}
			out = append(out, Event{ID: fmt.Sprintf("valve-%d-%d", v.ID, mv.i), T: t0, Kind: "valve",
				Title: fmt.Sprintf("%s %s", v.Name, how), Detail: by, Severity: "info"})

			for _, id := range ValveEffects[v.ID] {
				c := s.Channel(id)
				if c == nil {
					continue
				}
				r := responseAt(t, c, t0, until)
				if r == nil {
					continue
				}
				shape := "drop"
				if r.delta > 0 {
					shape = "rise"
				}
				d := r.delta
				out = append(out, Event{
					ID: fmt.Sprintf("resp-%d-%d-%s", v.ID, mv.i, id), T: t0, T2: i64(r.tPeak),
					Kind: "response", Channel: id, Delta: &d,
					Title: fmt.Sprintf("%s %s → %s %s %s", v.Name, how, c.Label, signed(r.delta, c.Unit), shape),
					Detail: fmt.Sprintf("from %.2f %s, extreme %.1f s later, fastest %s",
						r.base, c.Unit, float64(r.tPeak-t0)/1000, signed(r.peakRate, c.Unit+"/s")),
					Severity: "notable",
				})
			}
		}
	}

	// A reading that stops: a board gone quiet, a wire come loose.
	for _, c := range s.Channels {
		if c.Derived {
			continue
		}
		gone, goneAt, seen := false, int64(0), false
		for i, v := range c.Values {
			if !isGap(v) {
				if gone && t[i]-goneAt > 1000 {
					out = append(out, Event{ID: fmt.Sprintf("drop-%s-%d", c.ID, i), T: goneAt, T2: i64(t[i]),
						Kind: "dropout", Channel: c.ID, Severity: "warning",
						Title: fmt.Sprintf("%s: no reading for %.1f s", c.Label, float64(t[i]-goneAt)/1000)})
				}
				gone, seen = false, true
			} else if seen && !gone {
				gone, goneAt = true, t[i]
			}
		}
		if gone && end-goneAt > 1000 {
			out = append(out, Event{ID: fmt.Sprintf("drop-%s-end", c.ID), T: goneAt, T2: i64(end),
				Kind: "dropout", Channel: c.ID, Severity: "warning",
				Title: fmt.Sprintf("%s: no reading from here to the end", c.Label)})
		}
	}

	sort.SliceStable(out, func(a, b int) bool { return out[a].T < out[b].T })
	return out
}
