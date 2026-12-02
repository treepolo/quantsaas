package resonance

import "math"

// 訓練 / 測驗分界（與模型部門「訓練集 <2016」「測驗集 2016~今」完全一致）
var (
	StrategyTrainEndMs  int64 = 1451606399999 // 2015-12-31 23:59:59.999 UTC
	StrategyTestStartMs int64 = 1451606400000 // 2016-01-01 00:00:00 UTC
	strategyHalfSplitMs int64 = 1199145600000 // 2008-01-01 UTC：訓練期穩健性對半切點（搜尋用）
)

// PortfolioPeriodStats 單一區間（全區間／訓練集／測驗集）的組合績效，由引擎實算，不得手填。
type PortfolioPeriodStats struct {
	StartTimeMs          int64   `json:"start_time_ms"`
	EndTimeMs            int64   `json:"end_time_ms"`
	TradingDays          int     `json:"trading_days"`
	TotalReturnPct       float64 `json:"total_return_pct"`
	AnnualizedReturnPct  float64 `json:"annualized_return_pct"`
	MaxDrawdownPct       float64 `json:"max_drawdown_pct"`
	CalmarRatio          float64 `json:"calmar_ratio"`
	MaxUnderwaterBars    int     `json:"max_underwater_bars"`
	MaxUnderwaterDays    int     `json:"max_underwater_days"`
	MaxUnderwaterOngoing bool    `json:"max_underwater_ongoing,omitempty"`
	YearlyWinRatePct     float64 `json:"yearly_win_rate_pct"`
	UpWaveCapturePct     float64 `json:"up_wave_capture_pct"`
	DownWaveRetPct       float64 `json:"down_wave_ret_pct"`
	InvestedPct          float64 `json:"invested_pct"`
	InMarketCagrPct      float64 `json:"in_market_cagr_pct"`
	BuyHoldAnnualizedPct float64 `json:"buy_hold_annualized_pct"`
	LevBuyHoldAnnPct     float64 `json:"lev_buy_hold_annualized_pct"`
}

// PortfolioSplitStats 同一策略的三段績效。
type PortfolioSplitStats struct {
	Full  PortfolioPeriodStats `json:"full"`
	Train PortfolioPeriodStats `json:"train"`
	Test  PortfolioPeriodStats `json:"test"`
}

// PeriodStatsFromResult 由一次組合回測結果萃取統一規格的區間績效（含 ZigZag 上漲波捕捉）。
func PeriodStatsFromResult(res PortfolioBacktestResult) PortfolioPeriodStats {
	s := res.Summary
	lev := 1.0
	if len(res.Config.Legs) > 0 {
		lev = res.Config.Legs[0].Params.LongLeverage
	}
	if len(res.Config.ModelPool) > 0 && res.Config.ModelPool[0].Params.LongLeverage > lev {
		lev = res.Config.ModelPool[0].Params.LongLeverage
	}
	up, down, invested, inMkt := portfolioWaveStats(res.Equity, lev)
	return PortfolioPeriodStats{
		StartTimeMs:          s.StartTimeMs,
		EndTimeMs:            s.EndTimeMs,
		TradingDays:          s.TradingDays,
		TotalReturnPct:       s.TotalReturnPct,
		AnnualizedReturnPct:  s.AnnualizedReturnPct,
		MaxDrawdownPct:       s.MaxDrawdownPct,
		CalmarRatio:          s.CalmarRatio,
		MaxUnderwaterBars:    s.MaxUnderwaterBars,
		MaxUnderwaterDays:    s.MaxUnderwaterDays,
		MaxUnderwaterOngoing: s.MaxUnderwaterOngoing,
		YearlyWinRatePct:     s.YearlyWinRatePct,
		UpWaveCapturePct:     round2(up),
		DownWaveRetPct:       round2(down),
		InvestedPct:          round2(invested),
		InMarketCagrPct:      round2(inMkt),
		BuyHoldAnnualizedPct: s.BuyHoldAnnualizedPct,
		LevBuyHoldAnnPct:     s.LevBuyHoldAnnualizedPct,
	}
}

// portfolioWaveStats 與前端模型卡 calcWaveAndEfficiency 同口徑：
// 以槓桿買持曲線的 ZigZag 低點→高點定義上漲波段，量測策略在該波段的對數報酬／買持對數報酬。
func portfolioWaveStats(curve []PortfolioEquityPoint, leverage float64) (upCapture, downRet, investedPct, inMarketCagr float64) {
	n := len(curve)
	if n < 10 {
		return 0, 0, 0, 0
	}
	wtSum := 0.0
	for i := 0; i < n; i++ {
		wtSum += math.Min(100.0, math.Max(0.0, curve[i].InvestedPct))
	}
	investedPct = wtSum / float64(n)
	years := math.Max(0.05, float64(curve[n-1].TimeMs-curve[0].TimeMs)/(365.25*24*3600*1000))
	finalMult := curve[n-1].Equity / math.Max(1e-6, curve[0].Equity)
	invYears := math.Max(0.1, years*math.Max(0.05, investedPct/100.0))
	if finalMult > 0 {
		inMarketCagr = (math.Pow(finalMult, 1.0/invYears) - 1.0) * 100.0
	} else {
		inMarketCagr = -100.0
	}

	revPct := 0.15
	if leverage >= 2 {
		revPct = 0.35
	}
	px := make([]float64, n)
	for i := range curve {
		if curve[i].LevBuyHoldEquity > 0 {
			px[i] = curve[i].LevBuyHoldEquity
		} else {
			px[i] = curve[i].BuyHoldEquity
		}
	}
	type pivot struct {
		idx   int
		isLow bool
		price float64
	}
	pivots := make([]pivot, 0, 64)
	mode := 0
	hiI, hiP := 0, px[0]
	loI, loP := 0, px[0]
	for i := 1; i < n; i++ {
		p := px[i]
		switch mode {
		case 0:
			if p >= loP*(1+revPct) {
				pivots = append(pivots, pivot{loI, true, loP})
				mode, hiI, hiP = 1, i, p
			} else if p <= hiP*(1-revPct) {
				pivots = append(pivots, pivot{hiI, false, hiP})
				mode, loI, loP = -1, i, p
			} else {
				if p > hiP {
					hiI, hiP = i, p
				}
				if p < loP {
					loI, loP = i, p
				}
			}
		case 1:
			if p > hiP {
				hiI, hiP = i, p
			} else if p <= hiP*(1-revPct) {
				pivots = append(pivots, pivot{hiI, false, hiP})
				mode, loI, loP = -1, i, p
			}
		default:
			if p < loP {
				loI, loP = i, p
			} else if p >= loP*(1+revPct) {
				pivots = append(pivots, pivot{loI, true, loP})
				mode, hiI, hiP = 1, i, p
			}
		}
	}
	if mode == 1 && (len(pivots) == 0 || pivots[len(pivots)-1].idx != hiI) {
		pivots = append(pivots, pivot{hiI, false, hiP})
	} else if mode == -1 && (len(pivots) == 0 || pivots[len(pivots)-1].idx != loI) {
		pivots = append(pivots, pivot{loI, true, loP})
	}
	upSum, dnSum := 0.0, 0.0
	upCnt, dnCnt := 0, 0
	for k := 0; k < len(pivots)-1; k++ {
		a, b := pivots[k], pivots[k+1]
		bh := b.price / math.Max(1e-9, a.price)
		st := curve[b.idx].Equity / math.Max(1e-9, curve[a.idx].Equity)
		if a.isLow && !b.isLow && bh > 1+revPct {
			upSum += math.Log(math.Max(0.01, st)) / math.Log(bh) * 100.0
			upCnt++
		} else if !a.isLow && b.isLow && bh < 1-revPct {
			dnSum += (st - 1.0) * 100.0
			dnCnt++
		}
	}
	if upCnt > 0 {
		upCapture = upSum / float64(upCnt)
	}
	if dnCnt > 0 {
		downRet = dnSum / float64(dnCnt)
	}
	return
}

// windowCalmar 取組合淨值曲線的 [fromMs, toMs) 子區間，重新以 1.0 起算後計算年化／最大回撤／Calmar。
func windowCalmar(curve []PortfolioEquityPoint, fromMs, toMs int64) (ann, dd, calmar float64, ok bool) {
	first, last := -1, -1
	for i, pt := range curve {
		if pt.TimeMs < fromMs {
			continue
		}
		if toMs > 0 && pt.TimeMs >= toMs {
			break
		}
		if first < 0 {
			first = i
		}
		last = i
	}
	if first < 0 || last-first < 60 || curve[first].Equity <= 0 {
		return 0, 0, 0, false
	}
	base := curve[first].Equity
	peak, maxDD := 1.0, 0.0
	for i := first; i <= last; i++ {
		e := curve[i].Equity / base
		if e > peak {
			peak = e
		}
		if d := (e - peak) / peak * 100.0; d < maxDD {
			maxDD = d
		}
	}
	years := float64(curve[last].TimeMs-curve[first].TimeMs) / (365.25 * 24 * 3600 * 1000)
	final := curve[last].Equity / base
	if years < 0.5 || final <= 0 {
		return 0, maxDD, 0, false
	}
	ann = (math.Pow(final, 1.0/years) - 1.0) * 100.0
	if a := math.Abs(maxDD); a >= 0.01 {
		calmar = ann / a
	}
	return ann, maxDD, calmar, true
}
