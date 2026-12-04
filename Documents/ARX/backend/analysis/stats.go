package analysis

import (
	"math"
	"sort"
)

// Numbers over a stretch of a recording: what the window statistics, the
// event detector and the correlation all stand on. Always over every frame.

// lowerBound is the index of the first frame at or after x.
func lowerBound(t []int64, x float64) int {
	return sort.Search(len(t), func(i int) bool { return float64(t[i]) >= x })
}

// upperBound is the index of the first frame after x.
func upperBound(t []int64, x float64) int {
	return sort.Search(len(t), func(i int) bool { return float64(t[i]) > x })
}

// WindowStats are a channel's numbers over [t0, t1].
type WindowStats struct {
	N     int     `json:"n"`
	Min   float64 `json:"min"`
	Max   float64 `json:"max"`
	Mean  float64 `json:"mean"`
	SD    float64 `json:"sd"`
	First float64 `json:"first"`
	Last  float64 `json:"last"`
	Delta float64 `json:"delta"`
	Slope float64 `json:"slope"` // least squares, per second
	TMin  int64   `json:"tMin"`
	TMax  int64   `json:"tMax"`
}

// windowStats of v over [t0, t1] (ms), gaps skipped; nil if nothing there.
func windowStats(t []int64, v []float32, t0, t1 float64) *WindowStats {
	a, b := lowerBound(t, t0), upperBound(t, t1)
	var n int
	var sum, sum2, st, stt, stv float64
	min, max := math.Inf(1), math.Inf(-1)
	var tMin, tMax int64
	var first, last float64
	for i := a; i < b; i++ {
		if isGap(v[i]) {
			continue
		}
		x := float64(v[i])
		ts := (float64(t[i]) - t0) / 1000
		if n == 0 {
			first = x
		}
		n++
		sum += x
		sum2 += x * x
		st += ts
		stt += ts * ts
		stv += ts * x
		if x < min {
			min, tMin = x, t[i]
		}
		if x > max {
			max, tMax = x, t[i]
		}
		last = x
	}
	if n == 0 {
		return nil
	}
	nf := float64(n)
	mean := sum / nf
	slope := 0.0
	if den := nf*stt - st*st; den > 0 {
		slope = (nf*stv - st*sum) / den
	}
	// The readings themselves back to the wire's three decimals: a float32
	// column holds 31.52 as 31.520000457763672.
	r3 := func(x float64) float64 { return math.Round(x*1000) / 1000 }
	return &WindowStats{
		N: n, Min: r3(min), Max: r3(max), Mean: mean,
		SD:    math.Sqrt(math.Max(0, sum2/nf-mean*mean)),
		First: r3(first), Last: r3(last), Delta: r3(last - first),
		Slope: slope, TMin: tMin, TMax: tMax,
	}
}

// resample is v on a uniform grid from t0 to t1 every step ms, linearly
// interpolated; NaN where the recording has no reading either side.
func resample(t []int64, v []float32, t0, t1, step float64) []float64 {
	var out []float64
	j := max(0, lowerBound(t, t0)-1)
	for x := t0; x <= t1; x += step {
		for j+1 < len(t) && float64(t[j+1]) <= x {
			j++
		}
		if len(t) == 0 || isGap(v[j]) || float64(t[j]) > x {
			out = append(out, math.NaN())
			continue
		}
		a := float64(v[j])
		if j+1 >= len(t) || isGap(v[j+1]) || t[j+1] == t[j] {
			if x-float64(t[j]) <= step*2 {
				out = append(out, a)
			} else {
				out = append(out, math.NaN())
			}
			continue
		}
		b := float64(v[j+1])
		out = append(out, a+(b-a)*(x-float64(t[j]))/float64(t[j+1]-t[j]))
	}
	return out
}

// pearson's r over the pairs where both are present; NaN with fewer than 3.
func pearson(a, b []float64) float64 {
	var n, sa, sb, saa, sbb, sab float64
	for i := 0; i < min(len(a), len(b)); i++ {
		x, y := a[i], b[i]
		if math.IsNaN(x) || math.IsNaN(y) {
			continue
		}
		n++
		sa += x
		sb += y
		saa += x * x
		sbb += y * y
		sab += x * y
	}
	if n < 3 {
		return math.NaN()
	}
	cov := sab/n - (sa/n)*(sb/n)
	va := saa/n - (sa/n)*(sa/n)
	vb := sbb/n - (sb/n)*(sb/n)
	if va <= 0 || vb <= 0 {
		return math.NaN()
	}
	return cov / math.Sqrt(va*vb)
}

// LagR is r at one lag.
type LagR struct {
	Lag float64 `json:"lag"`
	R   Num     `json:"r"`
}

// CrossCorrelation of two channels over a window.
type CrossCorrelation struct {
	Lag   float64 `json:"lag"` // ms b lags behind a at the best match (positive: b follows)
	R     float64 `json:"r"`
	Curve []LagR  `json:"curve"`
	Step  float64 `json:"step"`
}

// crossCorrelate a and b over [t0, t1]: both resampled to a common grid, then
// b slid against a up to maxLag each way. The best |r| says how alike they
// move, and its lag which one leads -- a valve's command and the pressure
// that answers it, say.
func crossCorrelate(t []int64, a, b []float32, t0, t1, maxLag float64) *CrossCorrelation {
	span := t1 - t0
	if span <= 0 {
		return nil
	}
	// Fine enough to see a valve's latency, coarse enough to stay quick.
	step := math.Max(50, math.Round(span/2000/50)*50)
	lagSteps := int(math.Min(math.Round(maxLag/step), 400))
	pad := float64(lagSteps) * step
	ra := resample(t, a, t0-pad, t1+pad, step)
	rb := resample(t, b, t0-pad, t1+pad, step)
	n := int(math.Round(span / step))

	slice := func(s []float64, from, to int) []float64 {
		from, to = min(max(from, 0), len(s)), min(max(to, 0), len(s))
		return s[from:to]
	}
	out := &CrossCorrelation{Step: step, R: math.NaN()}
	for k := -lagSteps; k <= lagSteps; k++ {
		r := pearson(slice(ra, lagSteps, lagSteps+n), slice(rb, lagSteps+k, lagSteps+k+n))
		lag := float64(k) * step
		out.Curve = append(out.Curve, LagR{lag, Num(r)})
		if !math.IsNaN(r) && (math.IsNaN(out.R) || math.Abs(r) > math.Abs(out.R)) {
			out.Lag, out.R = lag, r
		}
	}
	if math.IsNaN(out.R) {
		return nil
	}
	return out
}

func median(xs []float64) float64 {
	if len(xs) == 0 {
		return math.NaN()
	}
	s := append([]float64(nil), xs...)
	sort.Float64s(s)
	m := len(s) / 2
	if len(s)%2 == 1 {
		return s[m]
	}
	return (s[m-1] + s[m]) / 2
}
