package resonance

import "math"

func computeSMA(bars []Bar, p int) []float64 {
	n := len(bars)
	out := make([]float64, n)
	if p <= 0 || n == 0 {
		return out
	}
	sum := 0.0
	for i := 0; i < n; i++ {
		sum += bars[i].Close
		if i >= p {
			sum -= bars[i-p].Close
		}
		if i >= p-1 {
			out[i] = sum / float64(p)
		}
	}
	return out
}

// simulateDualEngine executes the OOS-verified 50/50 Orthogonal Dual-Engine Universal Model:
//   - Engine 1 (50%): Volatility-Adaptive Swing (EMA Fast/Mid, SMA Slow, DownsideVol < CalmVolCap, IBS/RSI2)
//   - Engine 2 (50%): Scale-Free Macro-RelVol 200 (Close > SMA200 with 3-bar confirm, HV10/HV120 > 1.25 -> EMA(Mid) guard, IBS/RSI2)
// Combined target weight rawW = 0.5*s1 + 0.5*s2 (0%, 50%, or 100%), capped by TargetVolPct/(L*HV20),
// executed strictly at next-day OPEN with real fees, slippage, dividends, and ETF drag.
func simulateDualEngine(bars []Bar, ind indicatorSeries, p Params) (Summary, []EquityPoint, []TradeRecord, []SignalMarker) {
	n := len(bars)
	equityCurve := make([]EquityPoint, n)
	trades := make([]TradeRecord, 0, 128)
	signals := make([]SignalMarker, 0, 256)
	if n == 0 {
		return Summary{}, equityCurve, trades, signals
	}

	sSlow := computeSMA(bars, p.SlowMA)
	s200 := computeSMA(bars, 200)
	hv10 := computeRealizedVol(bars, 10)
	hv20 := computeRealizedVol(bars, 20)
	hv120 := computeRealizedVol(bars, 120)
	dnVol := computeDownsideVol(bars, p.VolPeriod)
	ibsSeries := computeIBS(bars)
	rsi2Series := computeRSI(bars, 2)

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

	// Trade tracking (tracks flat -> invested -> flat cycles)
	inTrade := false
	entryIdx := 0
	entryTime := int64(0)
	entryPrice := 0.0
	entryEq := 1.0
	entryReason := ""

	// Engine 1 & Engine 2 state
	e1Trend, e1MR, e1Below := false, false, 0
	e2Trend, e2MR, e2Below := false, false, 0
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

		// 1) Execute next-open rebalance from previous close signal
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
				tradeNotional := math.Abs(targetPosVal - curPosVal)
				cost := tradeNotional * costRate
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

		// 2) Mark-to-market at bar i close
		posVal := shares * closePx
		mtm := cash + posVal
		if mtm < 1e-9 {
			mtm = 1e-9
		}
		wPct := 0.0
		pos := 0
		if mtm > 0 && posVal > 0 {
			wPct = round2(posVal / mtm * 100.0)
			pos = 1
		}
		if mtm > peakEq {
			peakEq = mtm
		}
		dd := 0.0
		if peakEq > 0 {
			dd = (mtm - peakEq) / peakEq * 100.0
		}
		if dd < maxDD {
			maxDD = dd
		}

		bhEq := (bars[i].Close / firstClose) * math.Pow(1.0+(p.DividendYieldPct/100.0)/252.0, float64(i))
		if bhEq > bhPeak {
			bhPeak = bhEq
		}
		if bhPeak > 0 {
			if bdd := (bhEq - bhPeak) / bhPeak * 100.0; bdd < bhMaxDD {
				bhMaxDD = bdd
			}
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

		// 3) Compute bar i close signal for next-day OPEN
		if i < warmup {
			continue
		}
		c := bars[i].Close
		ibs := ibsSeries[i]
		r2 := rsi2Series[i]

		// --- Engine 1: Volatility-Adaptive Swing ---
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
		s1 := 0.0
		if e1Trend || e1MR {
			s1 = 1.0
		}

		// --- Engine 2: Scale-Free Macro-RelVol 200 ---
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
		s2 := 0.0
		if e2Trend || e2MR {
			s2 = 1.0
		}

		prevTarget := targetW
		rawW := 0.5*s1 + 0.5*s2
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
			reason := "雙引擎共振進場"
			if s1 > 0 && s2 == 0 {
				reason = "短波段引擎進場(50%)"
			} else if s2 > 0 && s1 == 0 {
				reason = "宏觀長趨勢引擎進場(50%)"
			}
			pendingReason = reason
			signals = append(signals, SignalMarker{
				Index:   i,
				TimeMs:  bars[i].TimeMs,
				Price:   bars[i].Close,
				Type:    SignalRightEntry,
				Score:   int(math.Round(targetW * 10)),
				Reasons: []string{reason},
			})
		} else if i < n-1 && prevTarget > 0 && targetW == 0 {
			pendingReason = "雙引擎全撤防禦"
			signals = append(signals, SignalMarker{
				Index:   i,
				TimeMs:  bars[i].TimeMs,
				Price:   bars[i].Close,
				Type:    SignalLongExit,
				Score:   0,
				Reasons: []string{"雙引擎同步出場"},
			})
		}
	}

	// Close remaining open trade at final close
	if inTrade && n > 0 {
		finalEq := equityCurve[n-1].Equity
		retPct := (finalEq/entryEq - 1.0) * 100.0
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
		sum.Long = SideStats{
			Trades:       len(trades),
			WinRate:      sum.WinRate,
			AvgReturnPct: sum.AvgReturnPct,
			TotalContrib: round2(sumRet),
		}
	}

	return sum, equityCurve, trades, signals
}
