package analysis

import (
	"fmt"
	"math"

	"missioncontrol/backend/models/missionstate"
)

// Metric is one number a test report leads with, and what it is computed
// from: a figure nobody can check is a figure nobody should quote.
type Metric struct {
	Label string `json:"label"`
	Value string `json:"value"`
	How   string `json:"how"`
}

const g0 = 9.80665

func seconds(ms int64) string {
	if ms >= 60000 {
		return fmt.Sprintf("%d min %d s", ms/60000, int64(math.Round(float64(ms%60000)/1000)))
	}
	return fmt.Sprintf("%.1f s", float64(ms)/1000)
}

// Burn is where thrust is above a tenth of its peak.
type Burn struct {
	T0, T1 int64
	Peak   float64
}

func burn(s *Series) *Burn {
	f := s.Channel("thrust")
	if f == nil {
		return nil
	}
	peak := 0.0
	for _, v := range f.Values {
		if !isGap(v) && float64(v) > peak {
			peak = float64(v)
		}
	}
	if peak < 20 { // kgf: noise on an idle stand, not a burn
		return nil
	}
	b := &Burn{T0: -1, T1: -1, Peak: peak}
	for i, v := range f.Values {
		if !isGap(v) && float64(v) > peak/10 {
			if b.T0 < 0 {
				b.T0 = s.T[i]
			}
			b.T1 = s.T[i]
		}
	}
	return b
}

// summarise is the few numbers a test report leads with, each over every
// frame of the recording.
func summarise(s *Series) []Metric {
	out := []Metric{}
	end := float64(s.End())
	ps := phases(s)

	for _, p := range ps {
		if missionstate.MissionState(p.State) == missionstate.Idle || p.T1 <= p.T0 {
			continue
		}
		out = append(out, Metric{
			Label: missionstate.MissionState(p.State).String(),
			Value: seconds(p.T1 - p.T0),
			How:   fmt.Sprintf("T+%.1f s to T+%.1f s", float64(p.T0)/1000, float64(p.T1)/1000),
		})
	}

	if bottle := s.Channel("bottleWeight"); bottle != nil {
		var fill []Phase
		for _, p := range ps {
			if missionstate.MissionState(p.State) == missionstate.FillN2O {
				fill = append(fill, p)
			}
		}
		if len(fill) > 0 {
			first, last := fill[0], fill[len(fill)-1]
			a := windowStats(s.T, bottle.Values, float64(first.T0-2000), float64(first.T0))
			b := windowStats(s.T, bottle.Values, float64(last.T1), float64(last.T1+2000))
			if a != nil && b != nil {
				out = append(out, Metric{
					Label: "N2O drawn from the bottle",
					Value: fmt.Sprintf("%.2f kg", a.Mean-b.Mean),
					How:   "bottle weight before Fill N2O, less after it: what went into the tank and out of the vent",
				})
			}
		}
	}

	if tank := s.Channel("tankBottom"); tank != nil {
		if w := windowStats(s.T, tank.Values, 0, end); w != nil {
			out = append(out, Metric{
				Label: "Peak tank pressure",
				Value: fmt.Sprintf("%.1f bar", w.Max),
				How:   fmt.Sprintf("PI-LF, at T+%.1f s", float64(w.TMax)/1000),
			})
		}
	}

	if b, f := burn(s), s.Channel("thrust"); b != nil && f != nil {
		impulse := 0.0
		for i := 1; i < len(s.T); i++ {
			if s.T[i] < b.T0 || s.T[i] > b.T1 {
				continue
			}
			v0, v1 := f.Values[i-1], f.Values[i]
			if isGap(v0) || isGap(v1) {
				continue
			}
			impulse += (float64(v0) + float64(v1)) / 2 * g0 * (float64(s.T[i]-s.T[i-1]) / 1000)
		}
		dur := float64(b.T1-b.T0) / 1000
		avg := 0.0
		if dur > 0 {
			avg = impulse / dur / g0
		}
		out = append(out,
			Metric{"Burn time", fmt.Sprintf("%.2f s", dur), "thrust above 10 % of its peak"},
			Metric{"Peak thrust", fmt.Sprintf("%.0f kgf · %.2f kN", b.Peak, b.Peak*g0/1000), "sum of the three cells"},
			Metric{"Average thrust", fmt.Sprintf("%.0f kgf", avg), "total impulse over burn time"},
			Metric{"Total impulse", fmt.Sprintf("%.2f kN·s", impulse/1000), "thrust integrated over the burn (trapezoid)"},
		)
		if pc := s.Channel("chamber"); pc != nil {
			if w := windowStats(s.T, pc.Values, float64(b.T0), float64(b.T1)); w != nil {
				out = append(out, Metric{
					Label: "Chamber pressure",
					Value: fmt.Sprintf("%.1f bar mean · %.1f peak", w.Mean, w.Max),
					How:   "PI-CC over the burn",
				})
			}
		}
	}

	if alt := s.Channel("altitude"); alt != nil {
		if w := windowStats(s.T, alt.Values, 0, end); w != nil && w.Max > 20 {
			out = append(out, Metric{
				Label: "Apogee",
				Value: fmt.Sprintf("%.0f m", w.Max),
				How:   fmt.Sprintf("navigator filter, at T+%.1f s", float64(w.TMax)/1000),
			})
			if vz := s.Channel("velocityZ"); vz != nil {
				if v := windowStats(s.T, vz.Values, 0, end); v != nil {
					out = append(out, Metric{
						Label: "Peak vertical velocity",
						Value: fmt.Sprintf("%.0f m/s", v.Max),
						How:   fmt.Sprintf("navigator filter, at T+%.1f s", float64(v.TMax)/1000),
					})
				}
			}
		}
	}

	return out
}
