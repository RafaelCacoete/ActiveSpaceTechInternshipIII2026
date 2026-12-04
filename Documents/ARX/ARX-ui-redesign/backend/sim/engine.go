package sim

import "math"

// The motor: a paraffin grain burning in the oxidiser flow, and a nozzle.
//
// Fuel: the regression law the propulsion team fitted for its paraffin grains,
// rdot = a * Gox^n (a = 0.132 mm/s, n = 0.555, Gox in kg/(m^2 s); "Hybrid
// Rocket Motor Analysis", May 2025), on a circular port that opens as it
// burns. The real INVICTUS II port is a six-point star; a round port of the
// same length and mass is the stand-in, sized so that it gives the rework's
// design point (1.39 kg/s of N2O, 0.213 kg/s of fuel, O/F 6.5) with the
// 2.18 kg grain in a 115 mm liner. O/F therefore drifts through the burn, as a
// hybrid's does.
//
// Nozzle: isentropic, frozen gamma. Thrust is the momentum term plus the
// pressure term at the exit; an overexpanded nozzle at a low chamber pressure
// loses thrust to the atmosphere (the INVICTUS II hot fire, 9-10 bar in a
// nozzle designed for 37). Below the Summerfield criterion (exit pressure
// under ~0.4 atmosphere) the flow separates and the deficit stops growing.

type nozzle struct {
	At, Ae   float64 // m^2
	gamma    float64
	peOverPc float64 // exit to chamber pressure, from the area ratio
	cfMom    float64 // momentum thrust coefficient
}

func newNozzle(throatM2, eps, gamma float64) nozzle {
	g := gamma
	// Supersonic exit Mach for the area ratio, by bisection on A/A*(M).
	ar := func(m float64) float64 {
		return 1 / m * math.Pow(2/(g+1)*(1+(g-1)/2*m*m), (g+1)/(2*(g-1)))
	}
	lo, hi := 1.0001, 10.0
	for i := 0; i < 80; i++ {
		mid := (lo + hi) / 2
		if ar(mid) < eps {
			lo = mid
		} else {
			hi = mid
		}
	}
	me := (lo + hi) / 2
	pr := math.Pow(1+(g-1)/2*me*me, -g/(g-1))
	cf := math.Sqrt(2 * g * g / (g - 1) * math.Pow(2/(g+1), (g+1)/(g-1)) * (1 - math.Pow(pr, (g-1)/g)))
	return nozzle{At: throatM2, Ae: throatM2 * eps, gamma: g, peOverPc: pr, cfMom: cf}
}

// thrust for a chamber pressure pc into ambient pa, both absolute, N.
func (n nozzle) thrust(pc, pa float64) float64 {
	if pc <= pa {
		return 0
	}
	pe := math.Max(pc*n.peOverPc, 0.4*pa)
	return math.Max(0, 0.985*n.cfMom*pc*n.At+(pe-pa)*n.Ae)
}

type grain struct {
	L, R0, R, Rout float64 // m: length, port radius now and at start, outer radius
	Rho            float64 // kg/m^3
	A, N           float64 // regression: mm/s per (kg/m^2 s)^n
}

func (g *grain) mass() float64 { return g.Rho * math.Pi * (g.Rout*g.Rout - g.R*g.R) * g.L }

// burn regresses the port for dt under an oxidiser flow, and returns the
// fuel flow, kg/s.
func (g *grain) burn(mOx, dt float64) float64 {
	if g.R >= g.Rout || mOx <= 0 {
		return 0
	}
	gox := mOx / (math.Pi * g.R * g.R)
	rdot := g.A * 1e-3 * math.Pow(gox, g.N)
	mf := g.Rho * 2 * math.Pi * g.R * g.L * rdot
	g.R = math.Min(g.Rout, g.R+rdot*dt)
	return mf
}
