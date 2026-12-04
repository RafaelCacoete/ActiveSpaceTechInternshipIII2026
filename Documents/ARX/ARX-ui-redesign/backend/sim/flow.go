package sim

import (
	"math"
	"sync"
)

// Liquid N2O through an orifice: Dyer's non-homogeneous non-equilibrium
// (NHNE) model, as the propulsion team used for INVICTUS II ("Hybrid Rocket
// Motor Analysis", May 2025) -- with the two weights the right way round
// (the published code had them swapped, a known INVICTUS II finding).
//
//	mdot = CdA * [ k/(1+k) * G_SPI + 1/(1+k) * G_HEM ],  k = sqrt((p1-p2)/(pv-p2))
//
// G_SPI is the single-phase incompressible flux, G_HEM the homogeneous
// equilibrium one (isentropic flash, choked at its maximum). A strongly
// subcooled feed (a pressurised tank, p1 >> pv) is nearly all SPI; a
// saturated one (self-pressurised, p1 = pv) gives half the weight to HEM and
// flows far less. That is the difference the propulsion reports turn on
// (INV-PROP-NC-001: "self-pressurised is the safest choice").

// n2oTsat inverts n2oPsat: the saturation temperature at p Pa.
func n2oTsat(p float64) float64 {
	lo, hi := 183.0, n2oTcK-0.01
	if p <= n2oPsat(lo) {
		return lo
	}
	if p >= n2oPsat(hi) {
		return hi
	}
	for i := 0; i < 50; i++ {
		mid := (lo + hi) / 2
		if n2oPsat(mid) > p {
			hi = mid
		} else {
			lo = mid
		}
	}
	return (lo + hi) / 2
}

// hemFluxAt is the HEM flux, kg/(m^2 s), of saturated liquid at t1 flashing
// isentropically down to p2. The entropy drop of the liquid is cp*ln(T1/T2)
// (the liquid's own entropy along the saturation line); the quality that
// leaves is what the vapour has to carry.
func hemFluxAt(t1, p2 float64) float64 {
	t2 := n2oTsat(p2)
	if t2 >= t1 {
		return 0
	}
	// Simpson over cp/T from t2 to t1.
	n := 8
	h := (t1 - t2) / float64(n)
	sum := n2oCpL(t2)/t2 + n2oCpL(t1)/t1
	for i := 1; i < n; i++ {
		t := t2 + float64(i)*h
		w := 2.0
		if i%2 == 1 {
			w = 4
		}
		sum += w * n2oCpL(t) / t
	}
	ds := sum * h / 3

	hl1, _ := n2oH(t1)
	hl2, hv2 := n2oH(t2)
	x := math.Max(0, math.Min(1, ds*t2/(hv2-hl2)))
	h2 := hl2 + x*(hv2-hl2)
	rho2 := 1 / ((1-x)/n2oRhoL(t2) + x/n2oRhoV(t2))
	if hl1 <= h2 {
		return 0
	}
	return rho2 * math.Sqrt(2*(hl1-h2))
}

// The choked HEM flux: the maximum over the outlet pressures between p2 and
// the vapour pressure. Tabulated once on (T1, p2), it is called on every step
// for the main valve, the abort, the fill and a liquid vent.
const (
	hemTMin, hemTMax, hemTStep = 230.0, 309.0, 0.5
	hemPMin, hemPMax, hemPStep = 0.5e5, 72e5, 0.5e5
)

var (
	hemOnce  sync.Once
	hemTable [][]float64 // [t][p]
)

func buildHEM() {
	nt := int((hemTMax-hemTMin)/hemTStep) + 1
	np := int((hemPMax-hemPMin)/hemPStep) + 1
	hemTable = make([][]float64, nt)
	for i := 0; i < nt; i++ {
		t1 := hemTMin + float64(i)*hemTStep
		pv := n2oPsat(t1)
		row := make([]float64, np)
		best := 0.0
		// Walk p2 up from the bottom; the choked flux is the best outlet
		// pressure at or above p2, so a running max from the top is it.
		fl := make([]float64, np)
		for j := 0; j < np; j++ {
			p2 := hemPMin + float64(j)*hemPStep
			if p2 >= pv {
				fl[j] = 0
				continue
			}
			fl[j] = hemFluxAt(t1, p2)
		}
		for j := np - 1; j >= 0; j-- {
			best = math.Max(best, fl[j])
			row[j] = best
		}
		hemTable[i] = row
	}
}

// hemFlux is the choked HEM flux for saturated liquid at t1 into p2, from
// the table, bilinear.
func hemFlux(t1, p2 float64) float64 {
	hemOnce.Do(buildHEM)
	ft := (math.Max(hemTMin, math.Min(hemTMax, t1)) - hemTMin) / hemTStep
	fp := (math.Max(hemPMin, math.Min(hemPMax, p2)) - hemPMin) / hemPStep
	i, j := int(ft), int(fp)
	if i >= len(hemTable)-1 {
		i = len(hemTable) - 2
	}
	if j >= len(hemTable[0])-1 {
		j = len(hemTable[0]) - 2
	}
	a, b := ft-float64(i), fp-float64(j)
	return (1-a)*(1-b)*hemTable[i][j] + a*(1-b)*hemTable[i+1][j] +
		(1-a)*b*hemTable[i][j+1] + a*b*hemTable[i+1][j+1]
}

// n2oLiquidFlow is liquid N2O at tK, pushed at p1 Pa, through cda (Cd*A, m^2)
// into p2, kg/s: Dyer NHNE.
func n2oLiquidFlow(cda, p1, p2, tK float64) float64 {
	if cda <= 0 || p1 <= p2 {
		return 0
	}
	spi := math.Sqrt(2 * n2oRhoL(tK) * (p1 - p2))
	pv := n2oPsat(tK)
	if pv <= p2 {
		// It cannot flash before the outlet: single phase.
		return cda * spi
	}
	k := math.Sqrt((p1 - p2) / (pv - p2))
	return cda * (k/(1+k)*spi + 1/(1+k)*hemFlux(tK, p2))
}

// series is the discharge area of orifices in a row: 1/a^2 adds.
func series(cdas ...float64) float64 {
	inv := 0.0
	for _, a := range cdas {
		if a <= 0 {
			return 0
		}
		inv += 1 / (a * a)
	}
	return 1 / math.Sqrt(inv)
}

// kvToCdA converts a valve's Kv (m^3/h of water at 1 bar) to Cd*A, m^2.
func kvToCdA(kv float64) float64 { return kv / 3600 / math.Sqrt(2*1e5/1000) }

// cvToCdA converts a US Cv to Cd*A, m^2 (Kv = 0.865 Cv).
func cvToCdA(cv float64) float64 { return kvToCdA(0.865 * cv) }
