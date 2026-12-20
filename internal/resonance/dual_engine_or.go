package resonance

import "math"

// simulateDualEngineOR executes the <2016-verified OR-Fusion Full-Throttle Dual-Engine (U1):
//   - Core 1: Volatility-Adaptive Swing (EMA Fast/Mid, SMA Slow, DownsideVol < CalmVolCap, IBS/RSI2)
//   - Core 2: Scale-Free Macro-RelVol 200 (Close > SMA200 3-bar confirm, HV10/HV120 > 1.25 -> EMA(Mid) guard, IBS/RSI2)
//   - OR Fusion (zero extra parameters): rawW = 1.0 if (s1 > 0 || s2 > 0) else 0.0
//     Eliminates accidental 50% half-position throttling during parabolic bull waves when Engine 1 flickers on vol.
// Optional TargetVolPct (0 = full 100% uncapped). Executed strictly at next-day OPEN with real fees/slippage/drag.
func simulateDualEngineOR(bars []Bar, ind indicatorSeries, p Params) (Summary, []EquityPoint, []TradeRecord, []SignalMarker) {
	n := len(bars)
	equityCurve := make([]EquityPoint, n)
	trades := make([]TradeRecord, 0, 128)
	signals := make([]SignalMarker, 0, 256)
	if n == 0 {
		return Summary{}, equityCurve, trades, signals
	}

	sSlow := computeSMA(bars, p.SlowMA)
	s200 := computeSMA(bars, 200)
	e10 := computeEMA(bars, 10)
	hv10 := computeRealizedVol(bars, 10)
	hv20 := computeRealizedVol(bars, 20)
	hv120 := computeRealizedVol(bars, 120)
	dnVol := computeDownsideVol(bars, p.VolPeriod)
	ibsSeries := computeIBS(bars)
	rsi2Series := computeRSI(bars, 2)
	isFastV := p.TradeMode == ModeDualEngineFast
	isMaxWave := p.TradeMode == ModeDualEngineMaxWave

	longBars := bars
	if math.Abs(p.LongLeverage-1.0) > 1e-6 || p.AnnualDragPct > 0 || p.DividendYieldPct > 0 {
		longBars = synthesizeDailyLeveragedBars(bars, p.LongLeverage, p.AnnualDragPct, p.DividendYieldPct)
	}

	costRate := p.FeeRate + p.SlippageRate
	deadband := p.RebalanceDeadbandPct / 100.0
	if deadband <= 0 {
		deadband = 0.15
	}
	firstClose := bars[0].Close
	if firstClose <= 0 {
		firstClose = 1
	}

	cash := 1.0
	shares := 0.0
	peakEq := 1.0
	maxDD := 0.0
	bhPeak := 1.0
	bhMaxDD := 0.0

	targetW := 0.0
	pendingReason := ""
	inTrade := false
	entryIdx := 0
	entryTime := int64(0)
	entryPrice := 0.0
	entryEq := 1.0
	entryReason := ""

	e1Trend, e1MR, e1Below := false, false, 0
	e2Trend, e2MR, e2Below := false, false, 0
	e3UniversalMR := false
	warmup := maxInt(205, p.SlowMA+5)
	if warmup >= n {
		warmup = maxInt(p.SlowMA+5, 25)
	}

	for i := 0; i < n; i++ {
		eb := longBars[i]
		openPx := eb.Open
		if openPx <= 0 {
			openPx = eb.Close
		}
		closePx := eb.Close
		if closePx <= 0 {
			closePx = openPx
		}

		if i > 0 {
			eqAtOpen := cash + shares*openPx
			if eqAtOpen < 0 {
				eqAtOpen = 0
			}
			curW := 0.0
			if eqAtOpen > 0 && shares > 0 {
				curW = (shares * openPx) / eqAtOpen
			}
			dw := math.Abs(targetW - curW)
			shouldRebal := (targetW == 0 && shares > 0) || (targetW > 0 && shares == 0) || dw >= deadband
			if shouldRebal && eqAtOpen > 0 {
				targetPosVal := eqAtOpen * targetW
				curPosVal := shares * openPx
				cost := math.Abs(targetPosVal-curPosVal) * costRate
				netEq := math.Max(1e-9, eqAtOpen-cost)

				if targetW == 0 && inTrade {
					retPct := (netEq/entryEq - 1.0) * 100.0
					trades = append(trades, TradeRecord{
						TradeID:     len(trades) + 1,
						Side:        "long",
						EntryIndex:  entryIdx,
						EntryTimeMs: entryTime,
						EntryPrice:  round4(entryPrice),
						EntryReason: entryReason,
						ExitIndex:   i,
						ExitTimeMs:  bars[i].TimeMs,
						ExitPrice:   round4(bars[i].Open),
						ExitReason:  pendingReason,
						HoldBars:    i - entryIdx,
						ReturnPct:   round2(retPct),
					})
					inTrade = false
				} else if targetW > 0 && !inTrade {
					inTrade = true
					entryIdx = i
					entryTime = bars[i].TimeMs
					entryPrice = bars[i].Open
					entryEq = netEq
					entryReason = pendingReason
				}

				if targetW <= 0 {
					shares = 0
					cash = netEq
				} else {
					shares = (netEq * targetW) / openPx
					cash = netEq * (1.0 - targetW)
				}
			}
		}
		openW := 0.0
		if openTot := cash + shares*openPx; openTot > 0 && shares > 0 {
			openW = math.Min(100.0, (shares*openPx)/openTot*100.0)
		}

		posVal := shares * closePx
		mtm := math.Max(1e-9, cash+posVal)
		wPct, pos := 0.0, 0
		if posVal > 0 {
			wPct = round2(posVal / mtm * 100.0)
			pos = 1
		}
		if mtm > peakEq {
			peakEq = mtm
		}
		dd := (mtm - peakEq) / peakEq * 100.0
		if dd < maxDD {
			maxDD = dd
		}
		bhEq := (bars[i].Close / firstClose) * math.Pow(1.0+(p.DividendYieldPct/100.0)/252.0, float64(i))
		if bhEq > bhPeak {
			bhPeak = bhEq
		}
		if bdd := (bhEq - bhPeak) / bhPeak * 100.0; bdd < bhMaxDD {
			bhMaxDD = bdd
		}
		levBhEq := bhEq
		if longBars[0].Close > 0 {
			levBhEq = longBars[i].Close / longBars[0].Close
		}
		equityCurve[i] = EquityPoint{
			TimeMs:           bars[i].TimeMs,
			Equity:           round4(mtm),
			BuyHoldEquity:    round4(bhEq),
			LevBuyHoldEquity: round4(levBhEq),
			Position:         pos,
			DrawdownPct:      round2(dd),
			WeightPct:        wPct,
			OpenWeightPct:    openW,
		}

		if i < warmup {
			continue
		}
		c := bars[i].Close
		ibs := ibsSeries[i]
		r2 := rsi2Series[i]

		// Engine 1
		if c < sSlow[i] {
			e1Below++
		} else {
			e1Below = 0
		}
		calm1 := dnVol[i] < p.CalmVolCapPct
		if e1Trend && (e1Below >= p.ExitConfirmBars || (ind.fastMA[i] < ind.midMA[i] && c < ind.midMA[i]) || !calm1) {
			e1Trend = false
		}
		if !e1Trend && c > sSlow[i] && ind.fastMA[i] > ind.midMA[i] && calm1 {
			e1Trend = true
		}
		if e1MR && c > bars[i-1].High {
			e1MR = false
		}
		if !e1Trend && !e1MR {
			if (c > sSlow[i] && ibs < p.IBSThreshold) ||
				(p.BearReboundRSI2 > 0 && c <= sSlow[i] && r2 < p.BearReboundRSI2 && ibs < p.IBSThreshold) {
				e1MR = true
			}
		}
		s1 := e1Trend || e1MR

		// Engine 2
		macroLine := s200[i]
		if macroLine <= 0 {
			macroLine = sSlow[i]
		}
		if c < macroLine {
			e2Below++
		} else {
			e2Below = 0
		}
		highVol2 := hv120[i] > 1.0 && hv10[i]/hv120[i] > 1.25
		if e2Trend && (e2Below >= p.ExitConfirmBars || (highVol2 && c < ind.midMA[i])) {
			e2Trend = false
		}
		if !e2Trend && c > macroLine && (!highVol2 || c > ind.midMA[i]) {
			e2Trend = true
		}
		if e2MR && c > bars[i-1].High {
			e2MR = false
		}
		if !e2Trend && !e2MR {
			if (c > macroLine && ibs < p.IBSThreshold) ||
				(p.BearReboundRSI2 > 0 && c <= macroLine && r2 < p.BearReboundRSI2 && ibs < p.IBSThreshold) {
				e2MR = true
			}
		}
		s2 := e2Trend || e2MR

		prevTarget := targetW
		fastUp := false
		if isFastV {
			// W1: Close > EMA(Mid) && EMA(Fast) > EMA(Mid) (zero extra params, catches V-bottoms without vol block)
			fastUp = c > ind.midMA[i] && ind.fastMA[i] > ind.midMA[i]
		} else if isMaxWave {
			// W6: Close > EMA(10) && EMA(Fast) > EMA(10) + Universal IBS < 0.20 rebound
			fastUp = c > e10[i] && ind.fastMA[i] > e10[i]
			if e3UniversalMR && c > bars[i-1].High {
				e3UniversalMR = false
			}
			if !e3UniversalMR && ibs < 0.20 {
				e3UniversalMR = true
			}
		}

		rawW := 0.0
		if s1 || s2 || fastUp || e3UniversalMR {
			rawW = 1.0
		}
		if p.TargetVolPct > 0 && rawW > 0 && hv20[i] > 1.0 {
			capW := p.TargetVolPct / (p.LongLeverage * hv20[i])
			if capW < 0.05 {
				capW = 0.05
			}
			if capW < rawW {
				rawW = capW
			}
		}
		targetW = rawW
		setCausalNextTarget(&equityCurve[i], targetW)

		if i < n-1 && prevTarget == 0 && targetW > 0 {
			reason := "OR融合雙引擎滿載進場"
			if s1 && !s2 {
				reason = "短波段引擎滿載進場(100%)"
			} else if s2 && !s1 {
				reason = "宏觀200MA引擎滿載進場(100%)"
			}
			pendingReason = reason
			signals = append(signals, SignalMarker{
				Index:   i,
				TimeMs:  bars[i].TimeMs,
				Price:   bars[i].Close,
				Type:    SignalRightEntry,
				Score:   10,
				Reasons: []string{reason},
			})
		} else if i < n-1 && prevTarget > 0 && targetW == 0 {
			pendingReason = "OR雙引擎同步撤防"
			signals = append(signals, SignalMarker{
				Index:   i,
				TimeMs:  bars[i].TimeMs,
				Price:   bars[i].Close,
				Type:    SignalLongExit,
				Score:   0,
				Reasons: []string{pendingReason},
			})
		}
	}

	if inTrade && n > 0 {
		retPct := (equityCurve[n-1].Equity/entryEq - 1.0) * 100.0
		trades = append(trades, TradeRecord{
			TradeID:     len(trades) + 1,
			Side:        "long",
			EntryIndex:  entryIdx,
			EntryTimeMs: entryTime,
			EntryPrice:  round4(entryPrice),
			EntryReason: entryReason,
			ExitIndex:   n - 1,
			ExitTimeMs:  bars[n-1].TimeMs,
			ExitPrice:   round4(bars[n-1].Close),
			ExitReason:  "期末結算",
			HoldBars:    (n - 1) - entryIdx,
			ReturnPct:   round2(retPct),
		})
	}

	finalEq := equityCurve[n-1].Equity
	totalRetPct := (finalEq - 1.0) * 100.0
	bhRetPct := (equityCurve[n-1].BuyHoldEquity - 1.0) * 100.0
	levBhRetPct, levBhMaxDD := computeLevBHStats(equityCurve)
	years := float64(bars[n-1].TimeMs-bars[0].TimeMs) / (365.25 * 24 * 3600 * 1000)
	annPct := 0.0
	if years > 0.05 && finalEq > 0 {
		annPct = (math.Pow(finalEq, 1.0/years) - 1.0) * 100.0
	}
	calmar := 0.0
	if absDD := math.Abs(maxDD); absDD >= 0.01 {
		calmar = annPct / absDD
	}

	sum := Summary{
		TotalReturnPct:      round2(totalRetPct),
		AnnualizedReturnPct: round2(annPct),
		BuyHoldReturnPct:    round2(bhRetPct),
		LevBuyHoldReturnPct: round2(levBhRetPct),
		ExcessReturnPct:     round2(totalRetPct - bhRetPct),
		MaxDrawdownPct:      round2(maxDD),
		CalmarRatio:         round2(calmar),
		BuyHoldMaxDDPct:     round2(bhMaxDD),
		LevBuyHoldMaxDDPct:  round2(levBhMaxDD),
		TradeCount:          len(trades),
	}
	if len(trades) > 0 {
		wins, sumHold := 0, 0
		grossWin, grossLoss, sumRet := 0.0, 0.0, 0.0
		for _, tr := range trades {
			sumRet += tr.ReturnPct
			sumHold += tr.HoldBars
			if tr.ReturnPct > 0 {
				wins++
				grossWin += tr.ReturnPct
			} else {
				grossLoss += -tr.ReturnPct
			}
		}
		sum.WinRate = round4(float64(wins) / float64(len(trades)))
		sum.AvgReturnPct = round2(sumRet / float64(len(trades)))
		sum.AvgHoldBars = round2(float64(sumHold) / float64(len(trades)))
		if grossLoss > 0 {
			sum.ProfitFactor = round2(grossWin / grossLoss)
		} else if grossWin > 0 {
			sum.ProfitFactor = 99.99
		}
		sum.Long = SideStats{Trades: len(trades), WinRate: sum.WinRate, AvgReturnPct: sum.AvgReturnPct, TotalContrib: round2(sumRet)}
	}
	return sum, equityCurve, trades, signals
}
