// Package hydrotest measures how fast a closed-off section of the N2 system loses
// pressure. It reports a rate in bar/s and how far that rate can be trusted. It
// never says whether a leak is acceptable: the team decides that.
package hydrotest

import "math"

// Point is one reading of a section, seconds since its hold began.
type Point struct {
	T, P float64
}

// Fit is p(t) = C + A*exp(-t/Tau) + Rate*t over a hold.
//
// Sensor noise does not limit this measurement, temperature does: gas that has
// just been moved cools back to ambient, which looks exactly like a leak until
// it stops. The exponential takes that settling out of Rate. A is 0 and Tau 0
// when the data shows no settling.
type Fit struct {
	C     float64 `json:"c"`
	A     float64 `json:"a"`
	Tau   float64 `json:"tauS"`
	Rate  float64 `json:"rateBarS"`
	Sigma float64 `json:"sigmaBarS"`
	// Where Rate's stretch starts. Rate is the slope of a recent stretch only,
	// with the settling taken out: what the section is losing now, not an
	// average of its history, so it follows a leak that changes.
	FromS float64 `json:"fromS"`
	// The second derivative of pressure over the last 30 s (or the 60 s
	// window, when only that one shows settling), bar/s^2, and its uncertainty. A steady leak is a straight line, so curvature means
	// the rate itself is still changing.
	Curv      float64 `json:"curvBarS2"`
	CurvSigma float64 `json:"curvSigmaBarS2"`
	// The curvature says the section is still settling: the pressure is
	// levelling off towards a value close to where it is.
	Settling bool `json:"settling"`
}

// The windows the second derivative is read over, shortest first.
var curvWindows = [...]float64{30, 60}

const (
	minTauS = 5.0
	tauGrid = 24
	// How much better than a straight line the settling term must fit, as an F
	// statistic on its two extra parameters, before it is believed.
	settlingF = 12.0
	// Cooling is a small change: 15 % of the pressure is 45 K at room temperature.
	// Anything larger is not settling. A choked leak through a fixed hole also
	// decays exponentially, towards zero, and without this limit the settling
	// term would explain the leak away.
	maxSettlingFrac = 0.15
	// When the settling model's residual is this many times a recent straight
	// line's, it has not described the hold (the leak changed, say) and its
	// settling is not believed.
	poorFit = 2.5
	// The stretch a straight line is compared with to judge the model.
	recentS = 60.0
	// The rate is the slope of a straight line over this rolling window, ending
	// at the newest point. Over the whole hold it took minutes to show a leak
	// that had changed (Alex, 2026-11-10). An adaptive window (20 s doubling
	// while longer stretches agreed) was replaced by a fixed 30 s one at Alex's
	// request on 2026-11-26.
	rateWindowS = 30.0
	// The second derivative is read over the last 30 s and the last 60 s
	// (curvWindows). It is settling if either shows it. One window ending now,
	// not a long one: a 60 s window alone kept the steep start of a hold in view
	// and said settling for a minute after the curve had visibly flattened
	// (Alex, 2026-11-26). The 60 s one catches the gentle curvature of a slow
	// cooldown, which 30 s alone cannot see over the noise.
	// Wire resolution is 0.01 bar: the residual is never taken as better than
	// that rectangular quantisation error.
	minResidualBar = 0.01 / 3.46
)

// fitHold fits a hold. ok is false with too few points to fit at all.
func fitHold(pts []Point) (Fit, bool) {
	n := len(pts)
	if n < 8 {
		return Fit{}, false
	}
	span := pts[n-1].T - pts[0].T
	if span <= 0 {
		return Fit{}, false
	}

	best, bestSSE, ok := fitLinear(pts)
	if !ok {
		return Fit{}, false
	}
	lineSSE := bestSSE

	if span > minTauS && n >= 12 {
		// A settling time beyond the hold itself cannot be told from a line.
		ratio := math.Pow(span/minTauS, 1.0/float64(tauGrid-1))
		tau := minTauS
		var expBest Fit
		expSSE := math.Inf(1)
		for i := 0; i < tauGrid; i++ {
			f, sse, ok := fitWithTau(pts, tau)
			if ok && sse < expSSE && math.Abs(f.A) <= maxSettlingFrac*math.Abs(f.C+f.A) {
				expBest, expSSE = f, sse
			}
			tau *= ratio
		}
		if !math.IsInf(expSSE, 1) {
			floor := minResidualBar * minResidualBar * float64(n-4)
			f := ((lineSSE - expSSE) / 2) / (math.Max(expSSE, floor) / float64(n-4))
			if f > settlingF {
				best, bestSSE = expBest, expSSE
			}
		}
	}

	if best.Tau > 0 {
		if recent, ok := recentLine(pts); ok && rms(bestSSE, n) > poorFit*math.Max(recent, minResidualBar) {
			best = Fit{}
		}
	}
	f := rateNow(pts, best)
	for k, w := range curvWindows {
		c, sg, st := curvature(pts, w)
		if k == 0 || (st && !f.Settling) {
			f.Curv, f.CurvSigma, f.Settling = c, sg, st
		}
	}
	// Settling only matters while the pressure still moves faster than the
	// line's exit: slower, and what is left of it cannot carry a word. The raw
	// slope, not Rate: Rate has the fitted settling taken out, so a good fit
	// would end settling early on a sealed tank and hold it on a leaking one.
	raw := rateNow(pts, Fit{})
	f.Settling = f.Settling && math.Abs(raw.Rate) > exitFrac*reportBarS
	return f, true
}

// curvature fits p = c + b*u + a*u^2/2 over the last win seconds, with u the
// time from the window's middle, so b is the slope there and a the second
// derivative. The middle, not the newest point: a parabola laid over a fast
// exponential bottoms out inside the window, and its slope at the end read
// flat or rising while the pressure was still plainly levelling off
// (2026-11-26, a sim N2 line after a fill). It is settling when all hold:
//   - a is significant, beyond significance sigma;
//   - the change is slowing (a and b of opposite sign): a leak that speeds up
//     is a leak, never settling;
//   - the level it is heading for, b^2/|a| from the middle if it decays like an
//     exponential, is within maxSettlingFrac of the pressure. A hole emptying
//     the tank also slows, but towards zero.
func curvature(pts []Point, win float64) (curv, sigma float64, settling bool) {
	end := pts[len(pts)-1].T
	i := 0
	for i < len(pts) && pts[i].T < end-win {
		i++
	}
	w := pts[i:]
	if len(w) < 8 {
		return 0, 0, false
	}
	mid := (w[0].T + end) / 2
	basis := func(t float64) []float64 {
		u := t - mid
		return []float64{1, u, u * u / 2}
	}
	xtx := [][]float64{make([]float64, 3), make([]float64, 3), make([]float64, 3)}
	xty := make([]float64, 3)
	for _, p := range w {
		row := basis(p.T)
		for r := 0; r < 3; r++ {
			xty[r] += row[r] * p.P
			for c := 0; c < 3; c++ {
				xtx[r][c] += row[r] * row[c]
			}
		}
	}
	inv, ok := invert(xtx)
	if !ok {
		return 0, 0, false
	}
	var coef [3]float64
	for r := 0; r < 3; r++ {
		for c := 0; c < 3; c++ {
			coef[r] += inv[r][c] * xty[c]
		}
	}
	c, b, a := coef[0], coef[1], coef[2]
	curv = a
	sigma = noiseOf(w) * math.Sqrt(math.Max(inv[2][2], 0))
	settling = math.Abs(a) > significance*sigma &&
		a*b < 0 &&
		b*b/math.Abs(a) <= maxSettlingFrac*math.Abs(c)
	return curv, sigma, settling
}

// noiseOf is the readings' own scatter, from their second differences: a
// smooth trend, curved or not, hardly moves them, so the curvature is judged
// against the measurement and not against how badly a parabola fits an
// exponential. The residual of the fit counted that misfit as noise, which
// hid a plain settling curve at 3.7 sigma (2026-11-26). Each second difference
// of white noise has variance 6 sigma^2. Never better than the wire's 0.01 bar
// quantisation.
func noiseOf(pts []Point) float64 {
	n := 0
	ss := 0.0
	for i := 2; i < len(pts); i++ {
		d := pts[i].P - 2*pts[i-1].P + pts[i-2].P
		ss += d * d
		n++
	}
	if n == 0 {
		return minResidualBar
	}
	return math.Max(math.Sqrt(ss/float64(n)/6), minResidualBar)
}

// rateNow is the model's settling with a line over the last rateWindowS
// seconds (at least 8 points). C is that line's, so the drawn fit runs through
// the data.
func rateNow(pts []Point, settling Fit) Fit {
	left := make([]Point, len(pts))
	for i, p := range pts {
		if settling.Tau > 0 {
			p.P -= settling.A * math.Exp(-p.T/settling.Tau)
		}
		left[i] = p
	}
	end := left[len(left)-1].T

	i := 0
	for i < len(left) && left[i].T < end-rateWindowS {
		i++
	}
	if len(left)-i < 8 {
		i = max(len(left)-8, 0)
	}
	f, _, ok := fitLinear(left[i:])
	if !ok {
		return settling
	}
	if i > 0 {
		f.FromS = left[i].T
	}
	f.A, f.Tau = settling.A, settling.Tau
	return f
}

// recentLine is the residual of a straight line over the last stretch.
func recentLine(pts []Point) (float64, bool) {
	from := pts[len(pts)-1].T - recentS
	i := 0
	for i < len(pts) && pts[i].T < from {
		i++
	}
	tail := pts[i:]
	if i == 0 || len(tail) < 8 {
		return 0, false
	}
	_, sse, ok := fitLinear(tail)
	if !ok {
		return 0, false
	}
	return rms(sse, len(tail)), true
}

func rms(sse float64, n int) float64 {
	return math.Sqrt(sse / float64(n))
}

func fitLinear(pts []Point) (Fit, float64, bool) {
	f, sse, ok := solve(pts, func(t float64) []float64 { return []float64{1, t} })
	if !ok {
		return Fit{}, 0, false
	}
	return Fit{C: f.coef[0], Rate: f.coef[1], Sigma: f.sigma[1]}, sse, true
}

func fitWithTau(pts []Point, tau float64) (Fit, float64, bool) {
	f, sse, ok := solve(pts, func(t float64) []float64 { return []float64{1, math.Exp(-t / tau), t} })
	if !ok {
		return Fit{}, 0, false
	}
	return Fit{C: f.coef[0], A: f.coef[1], Tau: tau, Rate: f.coef[2], Sigma: f.sigma[2]}, sse, true
}

type solved struct {
	coef, sigma []float64
}

// solve is least squares by the normal equations. The uncertainty is inflated
// by the lag-1 autocorrelation of the residuals: a slow wander is not N
// independent readings, and treating it as such would make a drift look like a
// precise measurement.
func solve(pts []Point, basis func(t float64) []float64) (solved, float64, bool) {
	k := len(basis(0))
	n := len(pts)
	if n <= k {
		return solved{}, 0, false
	}

	xtx := make([][]float64, k)
	for i := range xtx {
		xtx[i] = make([]float64, k)
	}
	xty := make([]float64, k)
	for _, p := range pts {
		row := basis(p.T)
		for i := 0; i < k; i++ {
			xty[i] += row[i] * p.P
			for j := 0; j < k; j++ {
				xtx[i][j] += row[i] * row[j]
			}
		}
	}

	inv, ok := invert(xtx)
	if !ok {
		return solved{}, 0, false
	}
	coef := make([]float64, k)
	for i := 0; i < k; i++ {
		for j := 0; j < k; j++ {
			coef[i] += inv[i][j] * xty[j]
		}
	}

	res := make([]float64, n)
	sse := 0.0
	for i, p := range pts {
		row := basis(p.T)
		fit := 0.0
		for j := 0; j < k; j++ {
			fit += row[j] * coef[j]
		}
		res[i] = p.P - fit
		sse += res[i] * res[i]
	}

	num, den := 0.0, 0.0
	for i, r := range res {
		den += r * r
		if i > 0 {
			num += r * res[i-1]
		}
	}
	rho := 0.0
	if den > 0 {
		rho = math.Min(math.Max(num/den, 0), 0.95)
	}

	variance := math.Max(sse/float64(n-k), minResidualBar*minResidualBar) * (1 + rho) / (1 - rho)
	sigma := make([]float64, k)
	for i := 0; i < k; i++ {
		sigma[i] = math.Sqrt(math.Max(variance*inv[i][i], 0))
	}
	return solved{coef, sigma}, sse, true
}

// invert is Gauss-Jordan with partial pivoting.
func invert(m [][]float64) ([][]float64, bool) {
	n := len(m)
	a := make([][]float64, n)
	for i := range a {
		a[i] = make([]float64, 2*n)
		copy(a[i], m[i])
		a[i][n+i] = 1
	}
	for c := 0; c < n; c++ {
		p := c
		for r := c + 1; r < n; r++ {
			if math.Abs(a[r][c]) > math.Abs(a[p][c]) {
				p = r
			}
		}
		if math.Abs(a[p][c]) < 1e-12 {
			return nil, false
		}
		a[c], a[p] = a[p], a[c]
		d := a[c][c]
		for j := range a[c] {
			a[c][j] /= d
		}
		for r := 0; r < n; r++ {
			if r == c {
				continue
			}
			f := a[r][c]
			for j := range a[r] {
				a[r][j] -= f * a[c][j]
			}
		}
	}
	out := make([][]float64, n)
	for i := range out {
		out[i] = a[i][n:]
	}
	return out, true
}
