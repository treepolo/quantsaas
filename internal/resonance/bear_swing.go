package resonance

import "math"

// simulateBearSwing executes the <2016-verified Specialist Bear/Chop Swing Model (B2):
//   - Bear-trend short (Close < SMA200): short on dead-cat bounce (IBS > 0.75 && RSI(2) > 75)
//     or breakdown continuation (Close < EMA(Mid) && EMA(Fast) < EMA(Mid) && IBS > 0.30 && RSI(2) > 20).
//   - Immediate short-squeeze guard + panic rebound long: cover short and flip long when
//     RSI(2) < BearReboundRSI2 (default 6) && IBS < 0.20, exiting when Close > High[i-1].
//   - Cover short immediately on panic (RSI(2) < 10 && IBS < 0.20), Close > SMA200, or 20-day high breakout.
//   - Position size capped by min(0.70, TargetVolPct/(L*max(10, HV20))) (default TV65%).
// Executed strictly at next-day OPEN with real fees, slippage, dividends, and ETF drag.
func simulateBearSwing(bars []Bar, ind indicatorSeries, p Params) (Summary, []EquityPoint, []TradeRecord, []SignalMarker) {
	n := len(bars)
	equityCurve := make([]EquityPoint, n)
	trades := make([]TradeRecord, 0, 128)
	signals := make([]SignalMarker, 0, 256)
	if n == 0 {
		return Summary{}, equityCurve, trades, signals
	}

	s200 := computeSMA(bars, 200)
	hv20 := computeRealizedVol(bars, 20)
	ibsSeries := computeIBS(bars)
	rsi2Series := computeRSI(bars, 2)
	hh20 := make([]float64, n)
	for i := 0; i < n; i++ {
		s := i - 19
		if s < 0 {
			s = 0
		}
		mx := bars[s].High
		for j := s + 1; j <= i; j++ {
			if bars[j].High > mx {
				mx = bars[j].High
			}
		}
		hh20[i] = mx
	}

	longBars := bars
	if math.Abs(p.LongLeverage-1.0) > 1e-6 || p.AnnualDragPct > 0 || p.DividendYieldPct > 0 {
		longBars = synthesizeDailyLeveragedBars(bars, p.LongLeverage, p.AnnualDragPct, p.DividendYieldPct)
	}
	shortLev := p.ShortLeverage
	if shortLev <= 0 {
		shortLev = p.LongLeverage
	}
	shortBars := synthesizeDailyLeveragedBars(bars, -shortLev, p.AnnualDragPct+0.5, p.DividendYieldPct)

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
	longShares := 0.0
	shortShares := 0.0
	peakEq := 1.0
	maxDD := 0.0
	bhPeak := 1.0
	bhMaxDD := 0.0

	targetW := 0.0
	pendingReason := ""
	curSide := 0
	entryIdx := 0
	entryTime := int64(0)
	entryPrice := 0.0
	entryEq := 1.0
	entryReason := ""

	posState := 0
	warmup := maxInt(205, p.SlowMA+5)
	if warmup >= n {
		warmup = maxInt(p.SlowMA+5, 25)
	}
	bearR2 := p.BearReboundRSI2
	if bearR2 <= 0 {
		bearR2 = 6.0
	}
	tv := p.TargetVolPct
	if tv <= 0 {
		tv = 65.0
	}

	for i := 0; i < n; i++ {
		lb := longBars[i]
		lOpen := lb.Open
		if lOpen <= 0 {
			lOpen = lb.Close
		}
		lClose := lb.Close
		if lClose <= 0 {
			lClose = lOpen
		}
		sb := shortBars[i]
		sOpen := sb.Open
		if sOpen <= 0 {
			sOpen = sb.Close
		}
		sClose := sb.Close
		if sClose <= 0 {
			sClose = sOpen
		}

		curLongVal := longShares * lOpen
		curShortVal := shortShares * sOpen
		eqAtOpen := cash + curLongVal + curShortVal
		if eqAtOpen < 0.0001 {
			eqAtOpen = 0.0001
		}
		curSignedW := (curLongVal - curShortVal) / eqAtOpen
		targetSide := 0
		if targetW > 1e-6 {
			targetSide = 1
		} else if targetW < -1e-6 {
			targetSide = -1
		}
		curActiveSide := 0
		if longShares > 0 {
			curActiveSide = 1
		} else if shortShares > 0 {
			curActiveSide = -1
		}

		if i > 0 && (targetSide != curActiveSide || (targetSide != 0 && math.Abs(targetW-curSignedW) >= deadband)) {
			desLongVal, desShortVal := 0.0, 0.0
			if targetW > 0 {
				desLongVal = eqAtOpen * targetW
			} else if targetW < 0 {
				desShortVal = eqAtOpen * (-targetW)
			}
			fee := (math.Abs(desLongVal-curLongVal) + math.Abs(desShortVal-curShortVal)) * costRate
			newEq := math.Max(0.0001, eqAtOpen-fee)
			if targetW > 0 && lOpen > 0 {
				longShares = (newEq * targetW) / lOpen
				shortShares = 0
				cash = newEq * (1.0 - targetW)
			} else if targetW < 0 && sOpen > 0 {
				shortShares = (newEq * (-targetW)) / sOpen
				longShares = 0
				cash = newEq * (1.0 + targetW)
			} else {
				longShares, shortShares, cash = 0, 0, newEq
			}

			if curSide != 0 && curSide != targetSide {
				exitPx := bars[i].Open
				if exitPx <= 0 {
					exitPx = bars[i].Close
				}
				sideStr := "long"
				if curSide < 0 {
					sideStr = "short"
				}
				trades = append(trades, TradeRecord{
					TradeID:     len(trades) + 1,
					Side:        sideStr,
					EntryIndex:  entryIdx,
					EntryTimeMs: entryTime,
					EntryPrice:  round4(entryPrice),
					EntryReason: entryReason,
					ExitIndex:   i,
					ExitTimeMs:  bars[i].TimeMs,
					ExitPrice:   round4(exitPx),
					ExitReason:  pendingReason,
					HoldBars:    i - entryIdx,
					ReturnPct:   round2((newEq/entryEq - 1.0) * 100.0),
				})
				curSide = 0
			}
			if targetSide != 0 && curSide == 0 {
				curSide = targetSide
				entryIdx = i
				entryTime = bars[i].TimeMs
				entryPrice = bars[i].Open
				if entryPrice <= 0 {
					entryPrice = bars[i].Close
				}
				entryEq = newEq
				entryReason = pendingReason
			}
		}
		openW := 0.0
		if openTot := cash + longShares*lOpen + shortShares*sOpen; openTot > 0 {
			openW = math.Min(100.0, (longShares*lOpen+shortShares*sOpen)/openTot*100.0)
		}

		longPosVal := longShares * lClose
		shortPosVal := shortShares * sClose
		mtm := math.Max(0.0001, cash+longPosVal+shortPosVal)
		pos, wPct := 0, 0.0
		if longPosVal > 0 {
			pos = 1
			wPct = round2(longPosVal / mtm * 100.0)
		} else if shortPosVal > 0 {
			pos = -1
			wPct = round2(shortPosVal / mtm * 100.0)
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

		ci, ibs, r2 := bars[i].Close, ibsSeries[i], rsi2Series[i]
		ml := s200[i]
		prevPos := posState

		if posState == 1 && ci > bars[i-1].High {
			posState = 0
		} else if posState == -1 && ((r2 < 10.0 && ibs < 0.20) || ci > ml || ci >= hh20[i-1]) {
			posState = 0
		}

		if posState == 0 {
			if r2 < bearR2 && ibs < 0.20 {
				posState = 1
			} else if ci < ml && ((ibs > 0.75 && r2 > 75.0) || (ci < ind.midMA[i] && ind.fastMA[i] < ind.midMA[i] && ibs > 0.30 && r2 > 20.0)) {
				posState = -1
			}
		}

		if posState == 0 {
			targetW = 0
		} else {
			lev := p.LongLeverage
			if posState < 0 {
				lev = shortLev
			}
			if lev <= 0 {
				lev = 1.0
			}
			v := math.Max(10.0, hv20[i])
			capW := math.Min(0.70, tv/(lev*v))
			if posState > 0 {
				targetW = capW
			} else {
				targetW = -capW
			}
		}
		setCausalNextTarget(&equityCurve[i], targetW)

		if i < n-1 && prevPos != posState {
			if posState == 1 {
				pendingReason = "熊市極端恐慌防軋空反手多"
				signals = append(signals, SignalMarker{Index: i, TimeMs: bars[i].TimeMs, Price: ci, Type: SignalLeftBuy, Score: 5, Reasons: []string{pendingReason}})
			} else if posState == -1 {
				pendingReason = "年線下順熊波段做空"
				signals = append(signals, SignalMarker{Index: i, TimeMs: bars[i].TimeMs, Price: ci, Type: SignalLeftSell, Score: 5, Reasons: []string{pendingReason}})
			} else if prevPos == 1 {
				pendingReason = "反彈破前高止盈"
				signals = append(signals, SignalMarker{Index: i, TimeMs: bars[i].TimeMs, Price: ci, Type: SignalLongExit, Score: 0, Reasons: []string{pendingReason}})
			} else if prevPos == -1 {
				pendingReason = "空單恐慌/突破回補"
				signals = append(signals, SignalMarker{Index: i, TimeMs: bars[i].TimeMs, Price: ci, Type: SignalShortCover, Score: 0, Reasons: []string{pendingReason}})
			}
		}
	}

	if curSide != 0 && n > 0 {
		sideStr := "long"
		if curSide < 0 {
			sideStr = "short"
		}
		trades = append(trades, TradeRecord{
			TradeID:     len(trades) + 1,
			Side:        sideStr,
			EntryIndex:  entryIdx,
			EntryTimeMs: entryTime,
			EntryPrice:  round4(entryPrice),
			EntryReason: entryReason,
			ExitIndex:   n - 1,
			ExitTimeMs:  bars[n-1].TimeMs,
			ExitPrice:   round4(bars[n-1].Close),
			ExitReason:  "期末結算",
			HoldBars:    (n - 1) - entryIdx,
			ReturnPct:   round2((equityCurve[n-1].Equity/entryEq - 1.0) * 100.0),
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
		lCnt, lWin, lRet, sCnt, sWin, sRet := 0, 0, 0.0, 0, 0, 0.0
		for _, tr := range trades {
			sumRet += tr.ReturnPct
			sumHold += tr.HoldBars
			if tr.ReturnPct > 0 {
				wins++
				grossWin += tr.ReturnPct
			} else {
				grossLoss += -tr.ReturnPct
			}
			if tr.Side == "short" {
				sCnt++
				sRet += tr.ReturnPct
				if tr.ReturnPct > 0 {
					sWin++
				}
			} else {
				lCnt++
				lRet += tr.ReturnPct
				if tr.ReturnPct > 0 {
					lWin++
				}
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
		if lCnt > 0 {
			sum.Long = SideStats{Trades: lCnt, WinRate: round4(float64(lWin) / float64(lCnt)), AvgReturnPct: round2(lRet / float64(lCnt)), TotalContrib: round2(lRet)}
		}
		if sCnt > 0 {
			sum.Short = SideStats{Trades: sCnt, WinRate: round4(float64(sWin) / float64(sCnt)), AvgReturnPct: round2(sRet / float64(sCnt)), TotalContrib: round2(sRet)}
		}
	}
	return sum, equityCurve, trades, signals
}
