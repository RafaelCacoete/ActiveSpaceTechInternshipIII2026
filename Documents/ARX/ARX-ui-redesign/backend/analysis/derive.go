package analysis

// rate is a channel's rate of change, per second, over a centred window so
// the sensor's noise does not swamp it. A gap wherever either end is one.
func rate(t []int64, v []float32, windowMs int64) []float32 {
	out := make([]float32, len(v))
	lo, hi := 0, 0
	for i := range v {
		for t[lo]*2 < t[i]*2-windowMs {
			lo++
		}
		for hi+1 < len(v) && t[hi+1]*2 <= t[i]*2+windowMs {
			hi++
		}
		a, b := v[lo], v[hi]
		dt := float64(t[hi]-t[lo]) / 1000
		if isGap(a) || isGap(b) || dt <= 0 {
			out[i] = gap
			continue
		}
		out[i] = float32((float64(b) - float64(a)) / dt)
	}
	return out
}

// smooth is a centred moving average, gaps skipped.
func smooth(t []int64, v []float32, windowMs int64) []float32 {
	out := make([]float32, len(v))
	lo, hi := 0, -1
	sum, n := 0.0, 0
	for i := range v {
		for hi+1 < len(v) && t[hi+1]*2 <= t[i]*2+windowMs {
			hi++
			if x := v[hi]; !isGap(x) {
				sum += float64(x)
				n++
			}
		}
		for t[lo]*2 < t[i]*2-windowMs {
			if x := v[lo]; !isGap(x) {
				sum -= float64(x)
				n--
			}
			lo++
		}
		if isGap(v[i]) || n == 0 {
			out[i] = gap
		} else {
			out[i] = float32(sum / float64(n))
		}
	}
	return out
}

// withDerived adds the channels worth computing from the recorded ones: how
// fast the tank pressure moves, how fast N2O leaves the bottle (its weight
// falling), and thrust per bar of chamber. Computed on every frame, so a
// thinned view of them is a view of the real thing.
func withDerived(s *Series) {
	derived := func(id, label, unit string, v []float32) {
		s.Channels = append(s.Channels, &Channel{ID: id, Label: label, Unit: unit, Group: "Derived", Derived: true, Values: v})
	}

	// PI-LF, the tank's one transducer (PI-UF is the regulator outlet).
	if tank := s.Channel("tankBottom"); tank != nil {
		derived("tankRate", "Tank pressure, rate", "bar/s", rate(s.T, tank.Values, 1000))
	}
	if weight := s.Channel("bottleWeight"); weight != nil {
		flow := rate(s.T, smooth(s.T, weight.Values, 2000), 4000)
		for i, x := range flow {
			flow[i] = -x // NaN stays NaN
		}
		derived("n2oFlow", "N2O flow out of the bottle", "kg/s", flow)
	}
	chamber, thrust := s.Channel("chamber"), s.Channel("thrust")
	if chamber != nil && thrust != nil {
		// The thrust coefficient's stand-in: thrust per bar of chamber. Flat
		// through a good burn; it sags when the nozzle or a cell misbehaves.
		v := make([]float32, len(s.T))
		for i := range v {
			f, p := thrust.Values[i], chamber.Values[i]
			if isGap(f) || isGap(p) || p < 2 {
				v[i] = gap
			} else {
				v[i] = f / p
			}
		}
		derived("thrustPerBar", "Thrust per chamber bar", "kgf/bar", v)
	}
}

// hasData: whether a channel says anything at all in this recording.
func hasData(c *Channel) bool {
	first, seen := float32(0), false
	for _, v := range c.Values {
		if isGap(v) {
			continue
		}
		if !seen {
			first, seen = v, true
		} else if v != first {
			return true
		}
	}
	return false
}
