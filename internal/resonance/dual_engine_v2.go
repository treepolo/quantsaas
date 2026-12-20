package resonance

import "math"

// simulateDualEngineV2 executes the <2016-selected V9 Dual-Engine + Bull-Only Dip Boost + Bear Overheat Short:
//   - Core 1 (50%): Volatility-Adaptive Swing (EMA Fast/Mid, SMA Slow, DownsideVol < CalmVolCap, IBS/RSI2)
//   - Core 2 (50%): Scale-Free Macro-RelVol 200 (Close > SMA200 3-bar confirm, HV10/HV120 > 1.25 -> EMA(Mid) guard, IBS/RSI2)
//   - Overlay 3 (strictly regime-filtered, NO bear knife-catching):
//     * Bull Dip Boost (+0.35): Close > SMA200 && IBS < 0.20 -> exit when Close > High[i-1]
//     * Bear Overheat Short (-0.30, when AllowShort): Close < SMA200 && RSI(2) > 92 && IBS > 0.85 -> exit when Close < Low[i-1] or Close > SMA200
// Combined signed target weight rawW = clamp(0.5*s1 + 0.5*s2 + s3, -1, 1), capped by TargetVolPct/(L*HV20),
// executed strictly at next-day OPEN with real fees, slippage, dividends, and ETF drag.
func simulateDualEngineV2(bars []Bar, ind indicatorSeries, p Params) (Summary, []EquityPoint, []TradeRecord, []SignalMarker) {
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
	shortLev := p.ShortLeverage
	if shortLev <= 0 {
		shortLev = p.LongLeverage
	}
	var shortBars []Bar
	if p.AllowShort {
		shortBars = synthesizeDailyLeveragedBars(bars, -shortLev, p.AnnualDragPct+0.5, p.DividendYieldPct)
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

	e1Trend, e1MR, e1Below := false, false, 0
	e2Trend, e2MR, e2Below := false, false, 0
	e3Long, e3Short := false, false
	warmup := maxInt(205, p.SlowMA+5)
	if warmup >= n {
		warmup = maxInt(p.SlowMA+5, 25)
	}

	ibsTh := p.IBSThreshold
	if ibsTh <= 0 {
		ibsTh = 0.15
	}
	calmCap := p.CalmVolCapPct
	if calmCap <= 0 {
		calmCap = 28.0
	}
	exitConf := p.ExitConfirmBars
	if exitConf < 1 {
		exitConf = 3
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
		sOpen, sClose := 1.0, 1.0
		if p.AllowShort {
			sb := shortBars[i]
			sOpen = sb.Open
			if sOpen <= 0 {
				sOpen = sb.Close
			}
			sClose = sb.Close
			if sClose <= 0 {
				sClose = sOpen
			}
		}

		// 1) Execute prior bar's signed targetW strictly at bar i OPEN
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
		} else if targetW < -1e-6 && p.AllowShort {
			targetSide = -1
		}
		curActiveSide := 0
		if longShares > 0 {
			curActiveSide = 1
		} else if shortShares > 0 {
			curActiveSide = -1
		}

		shouldRebal := false
		if targetSide != curActiveSide {
			shouldRebal = true
		} else if targetSide != 0 && math.Abs(targetW-curSignedW) >= deadband {
			shouldRebal = true
		}

		if i > 0 && shouldRebal {
			desLongVal := 0.0
			desShortVal := 0.0
			if targetW > 0 {
				desLongVal = eqAtOpen * targetW
			} else if targetW < 0 && p.AllowShort {
				desShortVal = eqAtOpen * (-targetW)
			}
			turnoverVal := math.Abs(desLongVal-curLongVal) + math.Abs(desShortVal-curShortVal)
			fee := turnoverVal * costRate
			newEq := math.Max(0.0001, eqAtOpen-fee)

			if targetW > 0 && lOpen > 0 {
				newLongVal := newEq * targetW
				longShares = newLongVal / lOpen
				shortShares = 0
				cash = newEq - newLongVal
			} else if targetW < 0 && p.AllowShort && sOpen > 0 {
				newShortVal := newEq * (-targetW)
				shortShares = newShortVal / sOpen
				longShares = 0
				cash = newEq - newShortVal
			} else {
				longShares = 0
				shortShares = 0
				cash = newEq
			}

			if curSide != 0 && curSide != targetSide {
				exitPx := bars[i].Open
				if exitPx <= 0 {
					exitPx = bars[i].Close
				}
				retPct := (newEq/entryEq - 1.0) * 100.0
				sideStr := "long"
				if curSide < 0 {
					sideStr = "short"
				}
				exitRsn := pendingReason
				if exitRsn == "" {
					exitRsn = "雙引擎V2倉位切換平倉"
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
					ExitReason:  exitRsn,
					HoldBars:    i - entryIdx,
					ReturnPct:   round2(retPct),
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
				if entryReason == "" {
					if targetSide > 0 {
						entryReason = "雙引擎V2做多進場"
					} else {
						entryReason = "雙引擎V2熊市過熱短空進場"
					}
				}
			}
		}
		openW := 0.0
		if openTot := cash + longShares*lOpen + shortShares*sOpen; openTot > 0 {
			openW = math.Min(100.0, (longShares*lOpen+shortShares*sOpen)/openTot*100.0)
		}

		// 2) Mark-to-market at bar i close
		longPosVal := longShares * lClose
		shortPosVal := shortShares * sClose
		mtm := cash + longPosVal + shortPosVal
		if mtm < 0.0001 {
			mtm = 0.0001
		}
		pos := 0
		wPct := 0.0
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

		if i < warmup {
			continue
		}

		// 3) Compute next-day target weight strictly from bar i CLOSE
		ci := bars[i].Close
		ibs := ibsSeries[i]
		r2 := rsi2Series[i]
		ml := s200[i]
		if ml <= 0 {
			ml = sSlow[i]
		}
		rhv := hv120[i] > 1e-6 && (hv10[i]/hv120[i]) > 1.25

		// Core 1 (50%): Volatility-Adaptive Swing
		if ci < sSlow[i] {
			e1Below++
		} else {
			e1Below = 0
		}
		calm1 := dnVol[i] < calmCap
		if e1Trend && (e1Below >= exitConf || (ind.fastMA[i] < ind.midMA[i] && ci < ind.midMA[i]) || !calm1) {
			e1Trend = false
		}
		if !e1Trend && ci > sSlow[i] && ind.fastMA[i] > ind.midMA[i] && calm1 {
			e1Trend = true
		}
		if e1MR && ci > bars[i-1].High {
			e1MR = false
		}
		if !e1Trend && !e1MR {
			if (ci > sSlow[i] && ibs < ibsTh) || (p.BearReboundRSI2 > 0 && ci <= sSlow[i] && r2 < p.BearReboundRSI2 && ibs < ibsTh) {
				e1MR = true
			}
		}
		s1 := 0.0
		if e1Trend || e1MR {
			s1 = 1.0
		}

		// Core 2 (50%): Scale-Free Macro-RelVol 200
		if ci < ml {
			e2Below++
		} else {
			e2Below = 0
		}
		if e2Trend && (e2Below >= exitConf || (rhv && ci < ind.midMA[i])) {
			e2Trend = false
		}
		if !e2Trend && ci > ml && (!rhv || ci > ind.midMA[i]) {
			e2Trend = true
		}
		if e2MR && ci > bars[i-1].High {
			e2MR = false
		}
		if !e2Trend && !e2MR {
			if (ci > ml && ibs < ibsTh) || (p.BearReboundRSI2 > 0 && ci <= ml && r2 < p.BearReboundRSI2 && ibs < ibsTh) {
				e2MR = true
			}
		}
		s2 := 0.0
		if e2Trend || e2MR {
			s2 = 1.0
		}

		// Overlay 3: Bull-Only Dip Boost (+0.35) & Bear-Only Overheat Short (-0.30)
		s3 := 0.0
		if e3Long && ci > bars[i-1].High {
			e3Long = false
		}
		if !e3Long && !e3Short && ci > ml && ibs < 0.20 {
			e3Long = true
		}
		if e3Long {
			s3 = 0.35
		}
		if p.AllowShort {
			if e3Short && (ci < bars[i-1].Low || ci > ml) {
				e3Short = false
			}
			if !e3Long && !e3Short && ci < ml && r2 > 92.0 && ibs > 0.85 {
				e3Short = true
			}
			if e3Short {
				s3 = -0.30
			}
		}

		rawW := 0.5*s1 + 0.5*s2 + s3
		if rawW > 1.0 {
			rawW = 1.0
		} else if rawW < -1.0 {
			rawW = -1.0
		}
		if !p.AllowShort && rawW < 0 {
			rawW = 0
		}

		prevTarget := targetW
		if rawW == 0 {
			targetW = 0
		} else if p.TargetVolPct > 0 {
			v := hv20[i]
			if v < 8.0 {
				v = 8.0
			}
			lev := p.LongLeverage
			if rawW < 0 {
				lev = shortLev
			}
			if lev <= 0 {
				lev = 1.0
			}
			capW := p.TargetVolPct / (lev * v)
			if rawW > 0 {
				targetW = math.Min(rawW, capW)
			} else {
				targetW = -math.Min(-rawW, capW)
			}
		} else {
			targetW = rawW
		}
		setCausalNextTarget(&equityCurve[i], targetW)

		if i < n-1 {
			if prevTarget <= 0 && targetW > 0 {
				reason := "雙引擎V2做多進場"
				if e3Long {
					reason = "雙引擎V2牛市超賣加碼進場"
				} else if s1 > 0 && s2 == 0 {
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
			} else if prevTarget >= 0 && targetW < 0 {
				pendingReason = "熊市極端過熱短空(RSI2>92 & IBS>0.85)"
				signals = append(signals, SignalMarker{
					Index:   i,
					TimeMs:  bars[i].TimeMs,
					Price:   bars[i].Close,
					Type:    SignalLeftSell,
					Score:   int(math.Round(-targetW * 10)),
					Reasons: []string{pendingReason},
				})
			} else if prevTarget > 0 && targetW == 0 {
				pendingReason = "雙引擎V2多頭全撤"
				signals = append(signals, SignalMarker{
					Index:   i,
					TimeMs:  bars[i].TimeMs,
					Price:   bars[i].Close,
					Type:    SignalLongExit,
					Score:   0,
					Reasons: []string{pendingReason},
				})
			} else if prevTarget < 0 && targetW == 0 {
				pendingReason = "熊市短空獲利回補"
				signals = append(signals, SignalMarker{
					Index:   i,
					TimeMs:  bars[i].TimeMs,
					Price:   bars[i].Close,
					Type:    SignalShortCover,
					Score:   0,
					Reasons: []string{pendingReason},
				})
			}
		}
	}

	if curSide != 0 && n > 0 {
		finalEq := equityCurve[n-1].Equity
		retPct := (finalEq/entryEq - 1.0) * 100.0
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
		lCnt, lWin, lRet := 0, 0, 0.0
		sCnt, sWin, sRet := 0, 0, 0.0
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
			sum.Long = SideStats{
				Trades:       lCnt,
				WinRate:      round4(float64(lWin) / float64(lCnt)),
				AvgReturnPct: round2(lRet / float64(lCnt)),
				TotalContrib: round2(lRet),
			}
		}
		if sCnt > 0 {
			sum.Short = SideStats{
				Trades:       sCnt,
				WinRate:      round4(float64(sWin) / float64(sCnt)),
				AvgReturnPct: round2(sRet / float64(sCnt)),
				TotalContrib: round2(sRet),
			}
		}
	}

	return sum, equityCurve, trades, signals
}
