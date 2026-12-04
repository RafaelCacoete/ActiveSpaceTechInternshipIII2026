package sim

import "math"

// Nitrogen in a rigid bottle: mass, temperature and a wall. Tracked by energy,
// so a fast fill heats the gas it compresses (the COPV reads high, then sags
// as it cools to the wall -- and Fill N2 opens again) and a blowdown cools
// what is left (the COPV falls faster than an isothermal tank would while it
// feeds the burn). Before 2026-10-14 every N2 vessel sat at ambient.

const n2Cv = 743.0 // J/(kg K), ideal-gas cv; cp = cv + R

// n2Z is the compressibility of nitrogen at bar and tK: Z - 1 as a cubic in
// pressure whose coefficients are cubics in 100/T, fitted to CoolProp over
// 170-340 K and 1-320 bar (within 1.4 % above 200 K, 3.2 % down to 170 K).
// Before 2026-10-31 it was a room-temperature quadratic in pressure, which
// took a COPV chilled to -40 C by its own blowdown as 5-10 % lighter than
// it is. Real-gas properties, never the ideal gas law, for N2 and N2O.
func n2Z(bar, tK float64) float64 {
	x := 100 / math.Max(150, tK)
	b1 := -0.005395426242227642 + x*(0.038289149517968135+x*(-0.07061675182732759+x*0.007914876755028192))
	b2 := 4.232228459200761e-05 + x*(-0.00023942391288990617+x*(0.00033905060160489305+x*6.529041358997529e-05))
	b3 := -9.104144771522478e-08 + x*(5.098606939756928e-07+x*-7.219193225821978e-07)
	return 1 + bar*(b1+bar*(b2+bar*b3))
}

type gasTank struct {
	V     float64 // m^3
	M     float64 // kg
	T     float64 // K
	Cwall float64 // J/K
	Twall float64 // K
	HA    float64 // W/K gas to wall
	HAir  float64 // W/K wall to air
}

func newGasTank(vM3, pPa, tK, cWall, hA, hAir float64) *gasTank {
	g := &gasTank{V: vM3, T: tK, Twall: tK, Cwall: cWall, HA: hA, HAir: hAir}
	g.M = g.massAt(pPa, tK)
	return g
}

// massAt is the gas this tank holds at p and T.
func (g *gasTank) massAt(p, tK float64) float64 {
	return p * g.V / (n2Z(p/1e5, tK) * n2R * tK)
}

// pressure solves p = Z(p) rho R T by fixed point: Z is close to 1, six
// passes are plenty.
func (g *gasTank) pressure() float64 {
	if g.M <= 0 {
		return 0
	}
	ideal := g.M * n2R * g.T / g.V
	p := ideal
	for i := 0; i < 6; i++ {
		p = ideal * n2Z(p/1e5, g.T)
	}
	return p
}

// add takes dm kg in (negative: out) at temperature tIn. Gas that leaves
// takes its own enthalpy, which is what cools a blowdown.
func (g *gasTank) add(dm, tIn float64) {
	if dm == 0 {
		return
	}
	if g.M+dm < 1e-9 {
		dm = -g.M + 1e-9
	}
	u := g.M * n2Cv * g.T
	if dm > 0 {
		u += dm * (n2Cv + n2R) * tIn
	} else {
		u += dm * (n2Cv + n2R) * g.T
	}
	g.M += dm
	g.T = math.Max(60, u/(g.M*n2Cv))
}

// exchange moves dt of heat: gas to wall, and air to wall.
func (g *gasTank) exchange(ambK, dt float64) {
	q := g.HA * (g.Twall - g.T) * dt
	if g.M > 1e-6 {
		g.T += q / (g.M * n2Cv)
	}
	g.Twall += (g.HAir*(ambK-g.Twall)*dt - q) / g.Cwall
}
