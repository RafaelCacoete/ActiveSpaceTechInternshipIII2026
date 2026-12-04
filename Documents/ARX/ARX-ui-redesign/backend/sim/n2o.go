package sim

import "math"

// Saturated nitrous oxide, after ESDU 91022 as Rick Newlands gives it in
// "Modelling the nitrous run tank emptying" (Aspire Space). The vapour
// pressure is the same correlation as frontend/src/utils/n2o.ts, which is
// pinned there against published values at 20, 0 and -20 C.

const (
	n2oTcK     = 309.57 // critical temperature
	n2oPcBar   = 72.51  // critical pressure
	n2oRhoC    = 452.0  // critical density, kg/m^3
	n2oR       = 188.91 // specific gas constant, J/(kg K)
	n2oGamma   = 1.3    // vapour, near enough for an orifice
	n2Gamma    = 1.4
	n2R        = 296.8
	kelvin     = 273.15
	gravity    = 9.80665
	atmosphere = 101325.0
)

// reduced temperature, kept a hair under critical so the correlations stay
// finite; a tank that hot is reported at the critical point.
func n2oTr(tK float64) float64 { return math.Min(tK/n2oTcK, 0.9999) }

// n2oPsat is the vapour pressure in Pa.
func n2oPsat(tK float64) float64 {
	tr := n2oTr(tK)
	tau := 1 - tr
	sum := -6.71893*tau + 1.35966*math.Pow(tau, 1.5) - 1.3779*math.Pow(tau, 2.5) - 4.051*math.Pow(tau, 5)
	return n2oPcBar * 1e5 * math.Exp(sum/tr)
}

// n2oRhoL is the saturated liquid density, kg/m^3.
func n2oRhoL(tK float64) float64 {
	x := 1 - n2oTr(tK)
	return n2oRhoC * math.Exp(1.72328*math.Pow(x, 1.0/3)-0.83950*math.Pow(x, 2.0/3)+
		0.51060*x-0.10412*math.Pow(x, 4.0/3))
}

// n2oRhoV is the saturated vapour density, kg/m^3.
func n2oRhoV(tK float64) float64 {
	x := 1/n2oTr(tK) - 1
	return n2oRhoC * math.Exp(-1.00900*math.Pow(x, 1.0/3)-6.28792*math.Pow(x, 2.0/3)+
		7.50332*x-7.90463*math.Pow(x, 4.0/3)+0.629427*math.Pow(x, 5.0/3))
}

// n2oHvap is the latent heat of vaporisation, J/kg.
func n2oHvap(tK float64) float64 {
	x := 1 - n2oTr(tK)
	p := func(b [5]float64) float64 {
		return b[0] + b[1]*math.Pow(x, 1.0/3) + b[2]*math.Pow(x, 2.0/3) + b[3]*x + b[4]*math.Pow(x, 4.0/3)
	}
	hl := p([5]float64{-200, 116.043, -917.225, 794.779, -589.587})
	hv := p([5]float64{-200, 440.055, -459.701, 434.081, -485.338})
	return (hv - hl) * 1000
}

// n2oCpL is the liquid's specific heat, J/(kg K).
func n2oCpL(tK float64) float64 {
	x := 1 - n2oTr(tK)
	return 2499.73 * (1 + 0.023454/x - 3.80136*x + 13.0945*x*x - 14.5180*x*x*x)
}

// liquidMass splits m kg of saturated N2O in V m^3 at T: what is liquid. Zero
// when it is all vapour.
func liquidMass(m, v, tK float64) float64 {
	rl, rv := n2oRhoL(tK), n2oRhoV(tK)
	ml := (v - m/rv) / (1/rl - 1/rv)
	return math.Max(0, math.Min(m, ml))
}

// gasFlow through an orifice, choked or not, kg/s.
func gasFlow(cda, pUp, pDn, tK, r, gamma float64) float64 {
	if pUp <= pDn || cda <= 0 || pUp <= 0 {
		return 0
	}
	ratio := pDn / pUp
	crit := math.Pow(2/(gamma+1), gamma/(gamma-1))
	if ratio < crit {
		return cda * pUp * math.Sqrt(gamma/(r*tK)) * math.Pow(2/(gamma+1), (gamma+1)/(2*(gamma-1)))
	}
	return cda * pUp * math.Sqrt(2*gamma/(r*tK*(gamma-1))*(math.Pow(ratio, 2/gamma)-math.Pow(ratio, (gamma+1)/gamma)))
}

// Saturated enthalpies, J/kg, on the same correlation's datum.
func n2oH(tK float64) (hl, hv float64) {
	x := 1 - n2oTr(tK)
	p := func(b [5]float64) float64 {
		return b[0] + b[1]*math.Pow(x, 1.0/3) + b[2]*math.Pow(x, 2.0/3) + b[3]*x + b[4]*math.Pow(x, 4.0/3)
	}
	return p([5]float64{-200, 116.043, -917.225, 794.779, -589.587}) * 1000,
		p([5]float64{-200, 440.055, -459.701, 434.081, -485.338}) * 1000
}

// vessel is N2O in a rigid tank, liquid and vapour in equilibrium, tracked by
// mass and internal energy. Temperature is what makes the two agree; that is
// what makes a fill flash and chill an empty tank, a vent boil the liquid
// cold, and a blowdown cool as it empties -- the behaviour an operator reads
// off the probes and has to manage.
//
// The wall is a body of its own, coupled to the N2O through HA: it warms the
// contents slowly rather than being one with them. With the wall folded into
// the contents (before 2026-10-13) its 4.5 kJ/K damped every flash and every
// vent: a fill pressurised the tank far too fast and a vent-fill raised the
// pressure where on the pad it falls.
type vessel struct {
	V     float64 // m^3
	M     float64 // kg of N2O
	U     float64 // J, the contents alone
	T     float64 // K, solved from M and U
	Cwall float64 // J/K
	Twall float64 // K
	HA    float64 // W/K, wall to contents
	// The dew point of the contents' density: above it there is no liquid
	// and the vapour is superheated. Depends on M only; set by solve.
	Tdew float64
}

// n2oCvVap is N2O vapour's specific heat at constant volume, near enough.
const n2oCvVap = 700.0

// n2oTdew is the temperature at which saturated vapour has density rho: the
// dew point of a vessel holding rho kg/m^3. Dense contents (past the critical
// density) always hold liquid in the model's range.
func n2oTdew(rho float64) float64 {
	hi := n2oTcK - 0.05
	if rho >= n2oRhoV(hi) {
		return hi
	}
	lo := 183.0
	if rho <= n2oRhoV(lo) {
		return lo
	}
	for i := 0; i < 50; i++ {
		mid := (lo + hi) / 2
		if n2oRhoV(mid) > rho {
			hi = mid
		} else {
			lo = mid
		}
	}
	return (lo + hi) / 2
}

// vapourOnly: at tK the contents are all superheated vapour.
func (v *vessel) vapourOnly(tK float64) bool { return tK >= v.Tdew && v.Tdew < n2oTcK-0.05 }

// exchange moves dt of heat: wall to contents, and the air to the wall.
func (v *vessel) exchange(ambK, hAmb, dt float64) {
	q := v.HA * (v.Twall - v.T) * dt
	v.U += q
	v.Twall += (hAmb*(ambK-v.Twall)*dt - q) / v.Cwall
}

// energyAt is the vessel's internal energy were its contents at T. Below
// the dew point, liquid and vapour on the saturation line; above it,
// superheated vapour: the saturated vapour's energy at the dew point plus cv
// for the rest. (Before 2026-10-14 the vapour took the saturated enthalpy at
// T, which falls towards the critical point: the energy stopped rising with
// T, and a tank that ran out of liquid mid-burn solved to 36 C and 68 bar.)
func (v *vessel) energyAt(tK float64) float64 {
	if v.M < 1e-6 {
		return 0
	}
	if v.vapourOnly(tK) {
		_, hv := n2oH(v.Tdew)
		uv := hv - n2oPsat(v.Tdew)/(v.M/v.V) + n2oCvVap*(tK-v.Tdew)
		return v.M * uv
	}
	ml := liquidMass(v.M, v.V, tK)
	mv := v.M - ml
	hl, hv := n2oH(tK)
	p := n2oPsat(tK)
	ul := hl - p/n2oRhoL(tK)
	uv := hv - p/n2oRhoV(tK)
	return ml*ul + mv*uv
}

func newVessel(vM3, mKg, tK, cWall, hA float64) *vessel {
	v := &vessel{V: vM3, M: mKg, T: tK, Cwall: cWall, Twall: tK, HA: hA}
	v.Tdew = n2oTdew(mKg / vM3)
	v.U = v.energyAt(tK)
	return v
}

// solve finds T from M and U. Energy rises with temperature, so bisection.
func (v *vessel) solve() {
	v.Tdew = n2oTdew(v.M / v.V)
	// A breath of vapour has no energy to speak of: it is at the wall's
	// temperature, and solving for it would only chase rounding.
	if v.M < 0.05 {
		v.T = v.Twall
		v.U = v.energyAt(v.T)
		return
	}
	lo, hi := 183.0, n2oTcK-0.05
	if v.Tdew < hi {
		hi = 420 // a vapour can be warmer than the critical point
	}
	for i := 0; i < 40; i++ {
		mid := (lo + hi) / 2
		if v.energyAt(mid) > v.U {
			hi = mid
		} else {
			lo = mid
		}
	}
	v.T = (lo + hi) / 2
}

func (v *vessel) liquid() float64 {
	if v.vapourOnly(v.T) {
		return 0
	}
	return liquidMass(v.M, v.V, v.T)
}

// pressure: the vapour pressure while there is liquid; a superheated vapour
// at its own density rises from its dew point like a gas.
func (v *vessel) pressure() float64 {
	if v.vapourOnly(v.T) {
		if v.Tdew <= 183.001 {
			// Too dilute for the correlations' range: an ideal gas.
			return v.M / v.V * n2oR * v.T
		}
		return n2oPsat(v.Tdew) * v.T / v.Tdew
	}
	return n2oPsat(v.T)
}

// add takes dm kg in (or out, negative) carrying h J/kg, and heat q J.
func (v *vessel) add(dm, h, q float64) {
	if v.M+dm < 0 {
		dm = -v.M
	}
	v.M += dm
	v.U += dm*h + q
}
