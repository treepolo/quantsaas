package resonance

import (
	"fmt"
	"math"
	"sort"
	"time"
)

const (
	RebalanceNone      = "none"
	RebalanceMonthly   = "monthly"
	RebalanceQuarterly = "quarterly"
	RebalanceYearly    = "yearly"
	RebalanceMomentum  = "momentum" // monthly risk-adjusted momentum tilt (63d/126d Sharpe rank)
	RebalanceInvVol    = "inv_vol"  // monthly 60d inverse-volatility risk parity
)

type PortfolioLegSpec struct {
	InstrumentID string  `json:"instrument_id"`
	VersionID    uint    `json:"version_id"`
	SymbolLabel  string  `json:"symbol_label"`
	Interval     string  `json:"interval"`
	WeightPct    float64 `json:"weight_pct"` // e.g. 25, 33.33; normalized automatically
	Params       Params  `json:"params"`
}

type PortfolioConfig struct {
	Legs             []PortfolioLegSpec `json:"legs"`
	RebalanceMode    string             `json:"rebalance_mode"`     // "none" | "monthly" | "quarterly" | "yearly" | "momentum" | "inv_vol"
	RebalanceFeeRate float64            `json:"rebalance_fee_rate"` // e.g. 0.0007 (US) or 0.0014 (TW)
	EvalStartMs      int64              `json:"eval_start_ms,omitempty"`
}

type PortfolioEquityPoint struct {
	TimeMs           int64   `json:"time_ms"`
	Equity           float64 `json:"equity"`
	BuyHoldEquity    float64 `json:"buy_hold_equity"`
	LevBuyHoldEquity float64 `json:"lev_buy_hold_equity,omitempty"`
	DrawdownPct      float64 `json:"drawdown_pct"`
	InvestedPct      float64 `json:"invested_pct"`
}

type PortfolioLegResult struct {
	SymbolLabel         string  `json:"symbol_label"`
	WeightPct           float64 `json:"weight_pct"`
	LongLeverage        float64 `json:"long_leverage"`
	TargetVolPct        float64 `json:"target_vol_pct"`
	TotalReturnPct      float64 `json:"total_return_pct"`
	AnnualizedReturnPct float64 `json:"annualized_return_pct"`
	MaxDrawdownPct      float64 `json:"max_drawdown_pct"`
	MaxUnderwaterBars   int     `json:"max_underwater_bars"`
	MaxUnderwaterDays   int     `json:"max_underwater_days"`
	CalmarRatio         float64 `json:"calmar_ratio"`
	WinRate             float64 `json:"win_rate"`
	TradeCount          int     `json:"trade_count"`
	BuyHoldReturnPct    float64 `json:"buy_hold_return_pct"`
	BuyHoldMaxDDPct     float64 `json:"buy_hold_max_drawdown_pct"`
}

type PortfolioSummary struct {
	TotalReturnPct        float64 `json:"total_return_pct"`
	AnnualizedReturnPct   float64 `json:"annualized_return_pct"`
	MaxDrawdownPct          float64 `json:"max_drawdown_pct"`
	MaxUnderwaterBars       int     `json:"max_underwater_bars"`
	MaxUnderwaterDays       int     `json:"max_underwater_days"`
	MaxUnderwaterStartMs    int64   `json:"max_underwater_start_ms,omitempty"`
	MaxUnderwaterEndMs      int64   `json:"max_underwater_end_ms,omitempty"`
	MaxUnderwaterOngoing    bool    `json:"max_underwater_ongoing,omitempty"`
	CalmarRatio             float64 `json:"calmar_ratio"`
	BuyHoldReturnPct        float64 `json:"buy_hold_return_pct"`
	BuyHoldAnnualizedPct    float64 `json:"buy_hold_annualized_pct"`
	BuyHoldMaxDDPct         float64 `json:"buy_hold_max_drawdown_pct"`
	LevBuyHoldReturnPct     float64 `json:"lev_buy_hold_return_pct,omitempty"`
	LevBuyHoldAnnualizedPct float64 `json:"lev_buy_hold_annualized_pct,omitempty"`
	LevBuyHoldMaxDDPct      float64 `json:"lev_buy_hold_max_drawdown_pct,omitempty"`
	ExcessReturnPct         float64 `json:"excess_return_pct"`
	RebalanceCount        int     `json:"rebalance_count"`
	WinYears              int     `json:"win_years"`
	TotalYears            int     `json:"total_years"`
	YearlyWinRatePct      float64 `json:"yearly_win_rate_pct"`
	WorstYearAlphaPct     float64 `json:"worst_year_alpha_pct"`
	StartTimeMs           int64   `json:"start_time_ms"`
	EndTimeMs             int64   `json:"end_time_ms"`
	TradingDays           int     `json:"trading_days"`
}

type PortfolioYearlyStat struct {
	Year                int     `json:"year"`
	StrategyReturnPct   float64 `json:"strategy_return_pct"`
	BuyHoldReturnPct    float64 `json:"buy_hold_return_pct"`
	LevBuyHoldReturnPct float64 `json:"lev_buy_hold_return_pct,omitempty"`
	ExcessReturnPct     float64 `json:"excess_return_pct"`
}

type PortfolioBacktestResult struct {
	Config      PortfolioConfig        `json:"config"`
	Summary     PortfolioSummary       `json:"summary"`
	Legs        []PortfolioLegResult   `json:"legs"`
	Equity      []PortfolioEquityPoint `json:"equity"`
	YearlyStats []PortfolioYearlyStat  `json:"yearly_stats,omitempty"`
}

// RunPortfolioBacktest runs each leg independently using RunBacktest, aligns all legs
// on their common overlapping date range (forward-filling regional market holidays),
// and simulates an equal- or custom-weighted multi-asset portfolio with optional periodic rebalancing.
func RunPortfolioBacktest(legBars [][]Bar, cfg PortfolioConfig) (PortfolioBacktestResult, error) {
	nLegs := len(cfg.Legs)
	if nLegs == 0 || len(legBars) != nLegs {
		return PortfolioBacktestResult{}, fmt.Errorf("組合標的數量與行情資料不符")
	}
	mode := cfg.RebalanceMode
	switch mode {
	case "", RebalanceNone, RebalanceMonthly, RebalanceQuarterly, RebalanceYearly, RebalanceMomentum, RebalanceInvVol:
		if mode == "" {
			mode = RebalanceQuarterly
		}
	default:
		return PortfolioBacktestResult{}, fmt.Errorf("不支援的再平衡週期: %s", mode)
	}
	cfg.RebalanceMode = mode
	if cfg.RebalanceFeeRate < 0 {
		cfg.RebalanceFeeRate = 0
	}

	// Normalize leg weights
	weights := make([]float64, nLegs)
	wSum := 0.0
	for i, l := range cfg.Legs {
		w := l.WeightPct
		if w <= 0 {
			w = 100.0 / float64(nLegs)
		}
		weights[i] = w
		wSum += w
	}
	for i := range weights {
		weights[i] /= wSum
		cfg.Legs[i].WeightPct = round2(weights[i] * 100.0)
	}

	// Run individual leg backtests
	legBT := make([]BacktestResult, nLegs)
	minCommonMs := int64(0)
	maxCommonMs := int64(0)
	for i := 0; i < nLegs; i++ {
		bt, err := RunBacktest(legBars[i], cfg.Legs[i].Params)
		if err != nil {
			return PortfolioBacktestResult{}, fmt.Errorf("標的 %s 回測失敗: %w", cfg.Legs[i].SymbolLabel, err)
		}
		if len(bt.Equity) < 2 {
			return PortfolioBacktestResult{}, fmt.Errorf("標的 %s 淨值點數不足", cfg.Legs[i].SymbolLabel)
		}
		legBT[i] = bt
		sMs := bt.Equity[0].TimeMs
		eMs := bt.Equity[len(bt.Equity)-1].TimeMs
		if i == 0 || sMs > minCommonMs {
			minCommonMs = sMs
		}
		if i == 0 || eMs < maxCommonMs {
			maxCommonMs = eMs
		}
	}
	if maxCommonMs <= minCommonMs {
		return PortfolioBacktestResult{}, fmt.Errorf("各標的之間沒有重疊的交易日期區間")
	}

	// Build union calendar of dates within [minCommonMs, maxCommonMs]
	dayTime := make(map[string]int64, 4096)
	eqMaps := make([]map[string]float64, nLegs)
	bhMaps := make([]map[string]float64, nLegs)
	lbhMaps := make([]map[string]float64, nLegs)
	wtMaps := make([]map[string]float64, nLegs)
	for k := 0; k < nLegs; k++ {
		eqMaps[k] = make(map[string]float64, len(legBT[k].Equity))
		bhMaps[k] = make(map[string]float64, len(legBT[k].Equity))
		lbhMaps[k] = make(map[string]float64, len(legBT[k].Equity))
		wtMaps[k] = make(map[string]float64, len(legBT[k].Equity))
		for _, pt := range legBT[k].Equity {
			if pt.TimeMs < minCommonMs || pt.TimeMs > maxCommonMs {
				continue
			}
			d := time.UnixMilli(pt.TimeMs).UTC().Format("2006-01-02")
			eqMaps[k][d] = pt.Equity
			bhMaps[k][d] = pt.BuyHoldEquity
			if pt.LevBuyHoldEquity > 0 {
				lbhMaps[k][d] = pt.LevBuyHoldEquity
			} else {
				lbhMaps[k][d] = pt.BuyHoldEquity
			}
			wPct := pt.WeightPct
			if wPct == 0 && pt.Position != 0 {
				wPct = 100.0
			}
			wtMaps[k][d] = wPct
			if prev, ok := dayTime[d]; !ok || pt.TimeMs > prev {
				dayTime[d] = pt.TimeMs
			}
		}
	}
	days := make([]string, 0, len(dayTime))
	for d := range dayTime {
		days = append(days, d)
	}
	sort.Strings(days)
	if len(days) < 2 {
		return PortfolioBacktestResult{}, fmt.Errorf("重疊交易日不足（僅 %d 日）", len(days))
	}

	periodKey := func(d string) string {
		switch mode {
		case RebalanceMonthly, RebalanceMomentum, RebalanceInvVol:
			return d[:7]
		case RebalanceQuarterly:
			m := d[5:7]
			q := "Q1"
			if m >= "04" && m <= "06" {
				q = "Q2"
			} else if m >= "07" && m <= "09" {
				q = "Q3"
			} else if m >= "10" {
				q = "Q4"
			}
			return d[:4] + q
		case RebalanceYearly:
			return d[:4]
		default:
			return ""
		}
	}

	// Precompute aligned forward-filled underlying B&H series for dynamic momentum / inv-vol weighting
	bhHistory := make([][]float64, nLegs)
	for k := 0; k < nLegs; k++ {
		bhHistory[k] = make([]float64, len(days))
		lastB := 1.0
		for i, d := range days {
			if v, ok := bhMaps[k][d]; ok && v > 0 {
				lastB = v
			}
			bhHistory[k][i] = lastB
		}
	}

	computeDynamicWeights := func(i int) []float64 {
		w := make([]float64, nLegs)
		copy(w, weights)
		if nLegs < 2 || i < 126 {
			return w
		}
		vols := make([]float64, nLegs)
		moms := make([]float64, nLegs)
		for k := 0; k < nLegs; k++ {
			sv := 0.0
			for j := i - 59; j <= i; j++ {
				if bhHistory[k][j-1] > 0 {
					dr := bhHistory[k][j]/bhHistory[k][j-1] - 1.0
					sv += dr * dr
				}
			}
			vols[k] = math.Sqrt(sv/60.0) + 1e-4
			if bhHistory[k][i-63] > 0 && bhHistory[k][i-126] > 0 {
				r63 := bhHistory[k][i]/bhHistory[k][i-63] - 1.0
				r126 := bhHistory[k][i]/bhHistory[k][i-126] - 1.0
				moms[k] = 0.5*r63 + 0.5*r126
			}
		}
		if mode == RebalanceInvVol {
			sum := 0.0
			for k := 0; k < nLegs; k++ {
				w[k] = 1.0 / vols[k]
				sum += w[k]
			}
			for k := range w {
				w[k] /= sum
			}
			return w
		}
		if mode == RebalanceMomentum {
			type ranked struct {
				idx int
				val float64
			}
			arr := make([]ranked, nLegs)
			for k := 0; k < nLegs; k++ {
				arr[k] = ranked{idx: k, val: moms[k] / vols[k]}
			}
			sort.Slice(arr, func(a, b int) bool { return arr[a].val > arr[b].val })
			// Linear rank tilt: strongest gets highest share, weakest still keeps a small diversification floor
			sum := 0.0
			for rank, item := range arr {
				score := float64(nLegs-rank) + 0.25
				w[item.idx] = score
				sum += score
			}
			if nLegs == 3 {
				w[arr[0].idx], w[arr[1].idx], w[arr[2].idx] = 0.50, 0.35, 0.15
				return w
			}
			if nLegs == 4 {
				w[arr[0].idx], w[arr[1].idx], w[arr[2].idx], w[arr[3].idx] = 0.40, 0.35, 0.15, 0.10
				return w
			}
			for k := range w {
				w[k] /= sum
			}
			return w
		}
		return w
	}

	alloc := make([]float64, nLegs)
	bhAlloc := make([]float64, nLegs)
	lbhAlloc := make([]float64, nLegs)
	prevEq := make([]float64, nLegs)
	prevBH := make([]float64, nLegs)
	prevLBH := make([]float64, nLegs)
	lastWt := make([]float64, nLegs)
	inited := make([]bool, nLegs)
	for k := 0; k < nLegs; k++ {
		alloc[k] = weights[k]
		bhAlloc[k] = weights[k]
		lbhAlloc[k] = weights[k]
	}

	curve := make([]PortfolioEquityPoint, len(days))
	rebalOnDay := make([]bool, len(days))
	peak, maxDD := 1.0, 0.0
	bhPeak, bhMaxDD := 1.0, 0.0
	lbhPeak, lbhMaxDD := 1.0, 0.0
	rebalCount := 0
	lastPeriod := ""

	for i, d := range days {
		total := 0.0
		bhTotal := 0.0
		lbhTotal := 0.0
		for k := 0; k < nLegs; k++ {
			if wv, ok := wtMaps[k][d]; ok {
				lastWt[k] = wv
			}
			if px, ok := eqMaps[k][d]; ok && px > 0 {
				bhPx := bhMaps[k][d]
				lbhPx := lbhMaps[k][d]
				if !inited[k] {
					prevEq[k] = px
					prevBH[k] = bhPx
					prevLBH[k] = lbhPx
					inited[k] = true
				} else {
					if prevEq[k] > 0 {
						alloc[k] *= px / prevEq[k]
					}
					if prevBH[k] > 0 && bhPx > 0 {
						bhAlloc[k] *= bhPx / prevBH[k]
					}
					if prevLBH[k] > 0 && lbhPx > 0 {
						lbhAlloc[k] *= lbhPx / prevLBH[k]
					}
					prevEq[k] = px
					prevBH[k] = bhPx
					prevLBH[k] = lbhPx
				}
			}
			total += alloc[k]
			bhTotal += bhAlloc[k]
			lbhTotal += lbhAlloc[k]
		}

		if mode != RebalanceNone {
			pk := periodKey(d)
			if i > 0 && lastPeriod != "" && pk != lastPeriod {
				targetW := weights
				if mode == RebalanceMomentum || mode == RebalanceInvVol {
					targetW = computeDynamicWeights(i)
				}
				turnover := 0.0
				for k := 0; k < nLegs; k++ {
					turnover += math.Abs(alloc[k] - total*targetW[k])
				}
				cost := (turnover / 2.0) * cfg.RebalanceFeeRate
				total = math.Max(1e-9, total-cost)
				for k := 0; k < nLegs; k++ {
					alloc[k] = total * targetW[k]
					bhAlloc[k] = bhTotal * weights[k]
					lbhAlloc[k] = lbhTotal * weights[k]
				}
				rebalCount++
				rebalOnDay[i] = true
			}
			lastPeriod = pk
		}

		if total > peak {
			peak = total
		}
		dd := 0.0
		if peak > 0 {
			dd = (total - peak) / peak * 100.0
		}
		if dd < maxDD {
			maxDD = dd
		}
		if bhTotal > bhPeak {
			bhPeak = bhTotal
		}
		if bhPeak > 0 {
			if bdd := (bhTotal - bhPeak) / bhPeak * 100.0; bdd < bhMaxDD {
				bhMaxDD = bdd
			}
		}
		if lbhTotal > lbhPeak {
			lbhPeak = lbhTotal
		}
		if lbhPeak > 0 {
			if lbdd := (lbhTotal - lbhPeak) / lbhPeak * 100.0; lbdd < lbhMaxDD {
				lbhMaxDD = lbdd
			}
		}

		invested := 0.0
		if total > 0 {
			for k := 0; k < nLegs; k++ {
				invested += (alloc[k] / total) * lastWt[k]
			}
		}

		curve[i] = PortfolioEquityPoint{
			TimeMs:           dayTime[d],
			Equity:           round4(total),
			BuyHoldEquity:    round4(bhTotal),
			LevBuyHoldEquity: round4(lbhTotal),
			DrawdownPct:      round2(dd),
			InvestedPct:      round2(invested),
		}
	}

	// If EvalStartMs is specified (pre-loaded warmup bars before user's start date),
	// slice and re-base equity curves to 1.0 at the exact evaluation start date.
	if cfg.EvalStartMs > 0 {
		cutIdx := -1
		for i, pt := range curve {
			if pt.TimeMs >= cfg.EvalStartMs {
				cutIdx = i
				break
			}
		}
		if cutIdx > 0 && cutIdx < len(curve)-1 {
			baseEq := curve[cutIdx].Equity
			baseBH := curve[cutIdx].BuyHoldEquity
			baseLBH := curve[cutIdx].LevBuyHoldEquity
			if baseEq <= 0 {
				baseEq = 1.0
			}
			if baseBH <= 0 {
				baseBH = 1.0
			}
			if baseLBH <= 0 {
				baseLBH = baseBH
			}
			sliced := make([]PortfolioEquityPoint, len(curve)-cutIdx)
			peak, maxDD = 1.0, 0.0
			bhPeak, bhMaxDD = 1.0, 0.0
			lbhPeak, lbhMaxDD = 1.0, 0.0
			rebalCount = 0
			for j := range sliced {
				src := curve[cutIdx+j]
				eq := src.Equity / baseEq
				bh := src.BuyHoldEquity / baseBH
				lbh := src.LevBuyHoldEquity / baseLBH
				if eq > peak {
					peak = eq
				}
				dd := 0.0
				if peak > 0 {
					dd = (eq - peak) / peak * 100.0
				}
				if dd < maxDD {
					maxDD = dd
				}
				if bh > bhPeak {
					bhPeak = bh
				}
				if bhPeak > 0 {
					if bdd := (bh - bhPeak) / bhPeak * 100.0; bdd < bhMaxDD {
						bhMaxDD = bdd
					}
				}
				if lbh > lbhPeak {
					lbhPeak = lbh
				}
				if lbhPeak > 0 {
					if lbdd := (lbh - lbhPeak) / lbhPeak * 100.0; lbdd < lbhMaxDD {
						lbhMaxDD = lbdd
					}
				}
				if j > 0 && rebalOnDay[cutIdx+j] {
					rebalCount++
				}
				sliced[j] = PortfolioEquityPoint{
					TimeMs:           src.TimeMs,
					Equity:           round4(eq),
					BuyHoldEquity:    round4(bh),
					LevBuyHoldEquity: round4(lbh),
					DrawdownPct:      round2(dd),
					InvestedPct:      src.InvestedPct,
				}
			}
			curve = sliced
		}
	}

	finalEq := curve[len(curve)-1].Equity
	finalBH := curve[len(curve)-1].BuyHoldEquity
	finalLBH := curve[len(curve)-1].LevBuyHoldEquity
	startMs := curve[0].TimeMs
	endMs := curve[len(curve)-1].TimeMs
	years := float64(endMs-startMs) / (365.25 * 24 * 3600 * 1000)

	annPct, bhAnnPct, lbhAnnPct := 0.0, 0.0, 0.0
	if years > 0.05 {
		if finalEq > 0 {
			annPct = (math.Pow(finalEq, 1/years) - 1) * 100.0
		}
		if finalBH > 0 {
			bhAnnPct = (math.Pow(finalBH, 1/years) - 1) * 100.0
		}
		if finalLBH > 0 {
			lbhAnnPct = (math.Pow(finalLBH, 1/years) - 1) * 100.0
		}
	}
	calmar := 0.0
	if absDD := math.Abs(maxDD); absDD >= 0.01 {
		calmar = annPct / absDD
	}

	// Yearly win rate vs Buy-and-Hold benchmark
	yrEnd := make(map[int]int, 64)
	for i, pt := range curve {
		y := time.UnixMilli(pt.TimeMs).UTC().Year()
		yrEnd[y] = i
	}
	yrList := make([]int, 0, len(yrEnd))
	for y := range yrEnd {
		yrList = append(yrList, y)
	}
	sort.Ints(yrList)
	winYears, totalYears := 0, 0
	worstYearAlpha := 0.0
	yearlyStats := make([]PortfolioYearlyStat, 0, len(yrList))
	for idx := 1; idx < len(yrList); idx++ {
		sIdx, eIdx := yrEnd[yrList[idx-1]], yrEnd[yrList[idx]]
		if curve[sIdx].Equity <= 0 || curve[sIdx].BuyHoldEquity <= 0 {
			continue
		}
		sr := (curve[eIdx].Equity/curve[sIdx].Equity - 1.0) * 100.0
		br := (curve[eIdx].BuyHoldEquity/curve[sIdx].BuyHoldEquity - 1.0) * 100.0
		lbr := br
		if curve[sIdx].LevBuyHoldEquity > 0 && curve[eIdx].LevBuyHoldEquity > 0 {
			lbr = (curve[eIdx].LevBuyHoldEquity/curve[sIdx].LevBuyHoldEquity - 1.0) * 100.0
		}
		alpha := sr - br
		totalYears++
		if alpha > 0 {
			winYears++
		}
		if totalYears == 1 || alpha < worstYearAlpha {
			worstYearAlpha = alpha
		}
		yearlyStats = append(yearlyStats, PortfolioYearlyStat{
			Year:                yrList[idx],
			StrategyReturnPct:   round2(sr),
			BuyHoldReturnPct:    round2(br),
			LevBuyHoldReturnPct: round2(lbr),
			ExcessReturnPct:     round2(alpha),
		})
	}
	yearlyWinRatePct := 0.0
	if totalYears > 0 {
		yearlyWinRatePct = float64(winYears) * 100.0 / float64(totalYears)
	}

	// Compute portfolio Max Underwater Duration
	pTimes := make([]int64, len(curve))
	pEqs := make([]float64, len(curve))
	for i, pt := range curve {
		pTimes[i] = pt.TimeMs
		pEqs[i] = pt.Equity
	}
	uwBars, uwDays, uwStart, uwEnd, uwOngoing := computeMaxUnderwater(pTimes, pEqs)

	legResults := make([]PortfolioLegResult, nLegs)
	for k := 0; k < nLegs; k++ {
		bt := legBT[k]
		if cfg.EvalStartMs > 0 {
			bt = SliceBacktestResult(bt, cfg.EvalStartMs)
		}
		s := bt.Summary
		legResults[k] = PortfolioLegResult{
			SymbolLabel:         cfg.Legs[k].SymbolLabel,
			WeightPct:           cfg.Legs[k].WeightPct,
			LongLeverage:        cfg.Legs[k].Params.LongLeverage,
			TargetVolPct:        cfg.Legs[k].Params.TargetVolPct,
			TotalReturnPct:      s.TotalReturnPct,
			AnnualizedReturnPct: s.AnnualizedReturnPct,
			MaxDrawdownPct:      s.MaxDrawdownPct,
			MaxUnderwaterBars:   s.MaxUnderwaterBars,
			MaxUnderwaterDays:   s.MaxUnderwaterDays,
			CalmarRatio:         s.CalmarRatio,
			WinRate:             s.WinRate,
			TradeCount:          s.TradeCount,
			BuyHoldReturnPct:    s.BuyHoldReturnPct,
			BuyHoldMaxDDPct:     s.BuyHoldMaxDDPct,
		}
	}

	return PortfolioBacktestResult{
		Config: cfg,
		Summary: PortfolioSummary{
			TotalReturnPct:          round2((finalEq - 1) * 100.0),
			AnnualizedReturnPct:     round2(annPct),
			MaxDrawdownPct:          round2(maxDD),
			MaxUnderwaterBars:       uwBars,
			MaxUnderwaterDays:       uwDays,
			MaxUnderwaterStartMs:    uwStart,
			MaxUnderwaterEndMs:      uwEnd,
			MaxUnderwaterOngoing:    uwOngoing,
			CalmarRatio:             round2(calmar),
			BuyHoldReturnPct:        round2((finalBH - 1) * 100.0),
			BuyHoldAnnualizedPct:    round2(bhAnnPct),
			BuyHoldMaxDDPct:         round2(bhMaxDD),
			LevBuyHoldReturnPct:     round2((finalLBH - 1) * 100.0),
			LevBuyHoldAnnualizedPct: round2(lbhAnnPct),
			LevBuyHoldMaxDDPct:      round2(lbhMaxDD),
			ExcessReturnPct:         round2((finalEq - finalBH) * 100.0),
			RebalanceCount:          rebalCount,
			WinYears:                winYears,
			TotalYears:              totalYears,
			YearlyWinRatePct:        round2(yearlyWinRatePct),
			WorstYearAlphaPct:       round2(worstYearAlpha),
			StartTimeMs:             startMs,
			EndTimeMs:               endMs,
			TradingDays:             len(curve),
		},
		Legs:        legResults,
		Equity:      curve,
		YearlyStats: yearlyStats,
	}, nil
}
