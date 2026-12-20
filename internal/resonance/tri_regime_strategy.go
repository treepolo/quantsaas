package resonance

import "math"

// TriRegimeBlendParams defines a strictly causal zero-interruption A-core dispatcher
// between BullAlpha (#34), BearSniper (#35), and ChopHarvester (#36).
type TriRegimeBlendParams struct {
	Mode             string  `json:"mode"`               // "a_core_dispatch"
	TrendMA          int     `json:"trend_ma"`           // Macro bear line SMA(TrendMA) (100..200)
	MidMA            int     `json:"mid_ma"`             // Medium trend line SMA(MidMA) (30..65)
	ERPeriod         int     `json:"er_period"`          // Kaufman ER window (20..50)
	ERChopMax        float64 `json:"er_chop_max"`        // Max ER for ChopHarvester box-top shorts (0.18..0.38)
	BearVolRatio     float64 `json:"bear_vol_ratio"`     // Fast crash vol trigger dnVol14/hv120 (1.05..1.60)
	BearOverrideMode int     `json:"bear_override_mode"` // 0=never override cA>0; 1=override to WBearB*cB; 2=override to 0
	WBearB           float64 `json:"w_bear_b"`           // Weight of BearSniper (#35) when active (0.50..1.00)
	WChopLong        float64 `json:"w_chop_long"`        // Weight of ChopHarvester (#36) cC>0 during cA==0 calm (0..1)
	WChopShort       float64 `json:"w_chop_short"`       // Weight of ChopHarvester (#36) cC<0 during cA==0 chop (0..1)
	Deadzone         float64 `json:"deadzone"`           // Signal deadzone (default 0.04)
}

// TriRegimeDiagnostics exposes the strictly causal active regime indicator {0,1} at each bar close.
type TriRegimeDiagnostics struct {
	PBull []float64 `json:"p_bull"`
	PBear []float64 `json:"p_bear"`
	PChop []float64 `json:"p_chop"`
}

// DefaultTriRegimeBlendParams returns the <2005 multi-market trained tri-regime dispatcher configuration.
func DefaultTriRegimeBlendParams() TriRegimeBlendParams {
	return TriRegimeBlendParams{
		Mode:             "a_core_dispatch",
		TrendMA:          120,
		MidMA:            30,
		ERPeriod:         20,
		ERChopMax:        0.32613549946777,
		BearVolRatio:     1.1507060176518147,
		BearOverrideMode: 2,
		WBearB:           0.5851085688958091,
		WChopLong:        1.0,
		WChopShort:       0.6020072584482647,
		Deadzone:         0.04,
	}
}

func clampTri01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func clampTriRange(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func computeEfficiencyRatio(bars []Bar, period int) []float64 {
	n := len(bars)
	out := make([]float64, n)
	if n == 0 || period < 2 {
		return out
	}
	absDiff := make([]float64, n)
	for i := 1; i < n; i++ {
		absDiff[i] = math.Abs(bars[i].Close - bars[i-1].Close)
	}
	sumDiff := 0.0
	for i := 1; i < n; i++ {
		sumDiff += absDiff[i]
		if i > period {
			sumDiff -= absDiff[i-period]
		}
		if i >= period && sumDiff > 1e-12 {
			netChg := math.Abs(bars[i].Close - bars[i-period].Close)
			out[i] = clampTri01(netChg / sumDiff)
		}
	}
	return out
}

// BlendTriRegimeCausal keeps BullAlpha (#34) un-interrupted during healthy uptrends
// and dispatches BearSniper (#35) or ChopHarvester (#36) during causal cash/crash/bear windows.
// Every quantity at index i depends strictly on bars[0..i] and convictions[0..i].
func BlendTriRegimeCausal(
	bars []Bar,
	convA, convB, convC []float64,
	_, _, _ []float64,
	bp TriRegimeBlendParams,
) ([]float64, TriRegimeDiagnostics) {
	n := len(bars)
	diag := TriRegimeDiagnostics{
		PBull: make([]float64, n),
		PBear: make([]float64, n),
		PChop: make([]float64, n),
	}
	conv := make([]float64, n)
	if n == 0 || len(convA) != n || len(convB) != n || len(convC) != n {
		return conv, diag
	}

	trendMA := maxInt(20, bp.TrendMA)
	midMA := maxInt(10, bp.MidMA)
	erPeriod := maxInt(10, bp.ERPeriod)
	bearVolR := math.Max(0.95, bp.BearVolRatio)
	erChopMax := math.Max(0.08, bp.ERChopMax)

	smaTrend := computeSMA(bars, trendMA)
	smaMid := computeSMA(bars, midMA)
	dnVol := computeDownsideVol(bars, 14)
	hv120 := computeRealizedVol(bars, 120)
	er := computeEfficiencyRatio(bars, erPeriod)

	warmup := maxInt(trendMA, 125)

	for i := 0; i < n; i++ {
		if i < warmup || smaTrend[i] <= 0 || smaMid[i] <= 0 || bars[i].Close <= 0 {
			diag.PBull[i] = 1.0
			continue
		}

		c := bars[i].Close
		volRatio := dnVol[i] / math.Max(5.0, hv120[i])
		distSlow := (c - smaTrend[i]) / smaTrend[i]

		structBear := c < smaTrend[i] && smaMid[i] < smaTrend[i]
		bearEnv := c < smaTrend[i] || (c < smaMid[i] && volRatio >= bearVolR)

		cA := convA[i]
		cB := convB[i]
		cC := convC[i]
		raw := 0.0

		if cA > 0 {
			if bp.BearOverrideMode == 1 && structBear && cB < 0 {
				raw = bp.WBearB * cB
				diag.PBear[i] = 1.0
			} else if bp.BearOverrideMode == 2 && structBear && cB < 0 {
				raw = 0.0
				diag.PBear[i] = 1.0
			} else {
				raw = cA
				diag.PBull[i] = 1.0
			}
		} else {
			if bearEnv && cB != 0 {
				raw = bp.WBearB * cB
				diag.PBear[i] = 1.0
			} else if cC > 0 && volRatio < 1.35 && bp.WChopLong > 0 {
				raw = bp.WChopLong * cC
				diag.PChop[i] = 1.0
			} else if cC < 0 && er[i] <= erChopMax && (c < smaMid[i] || math.Abs(distSlow) <= 0.06) && bp.WChopShort > 0 {
				raw = bp.WChopShort * cC
				diag.PChop[i] = 1.0
			} else {
				raw = 0.0
				if bearEnv {
					diag.PBear[i] = 1.0
				} else {
					diag.PChop[i] = 1.0
				}
			}
		}

		if bp.Deadzone > 0 && math.Abs(raw) < bp.Deadzone {
			raw = 0.0
		}
		conv[i] = clampTriRange(raw, -1.0, 1.0)
	}

	return conv, diag
}
