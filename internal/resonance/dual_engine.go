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

// simulateDualEngine executes the <2016-verified Non-Destructive Tri-Core Dual-Engine (S3/S5):
//   - Core 1 (50%): Volatility-Adaptive Swing (EMA Fast/Mid, SMA Slow, DownsideVol < CalmVolCap, IBS/RSI2)
//   - Core 2 (50%): Scale-Free Macro-RelVol 200 (Close > SMA200 3-bar confirm, HV10/HV120 > 1.25 -> EMA(Mid) guard, IBS/RSI2)
//   - Overlay 3 (+35% non-destructive, clamped to [-1, +1]):
//     * Long: Universal IBS < 0.20 -> Close > High[i-1] (rescues choppy DIA/IWM/XLF/XLRE without reducing bull 100% exposure!)
//     * Short (when AllowShort == true): Bear Extreme Overbought Close < SMA200 && RSI(2) > 92 && IBS > 0.85 -> Close < Low[i-1]
// Combined signed target weight rawW = clamp(0.5*s1 + 0.5*s2 + w3*s3, -1, 1), capped by TargetVolPct/(L*vol),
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
	isShield := p.TradeMode == ModeDualEngineShield
	// Overlay weight: 0.35 for TV>=90 (S3) or Shield (H), 0.40 for S5 (TV<90 in ModeDualEngine)
	w3 := 0.35
	useFastVol := isShield
	if !isShield && p.TargetVolPct > 0 && p.TargetVolPct < 90.0 {
		w3 = 0.40
		useFastVol = true
	}
	entryConfirm := 1
	bearMRCap := 1.0
	maxLongW := 1.0
	if isShield {
		entryConfirm = 2
		bearMRCap = 0.50
		if p.LongLeverage >= 2.5 {
			maxLongW = 0.67
		}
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

	e1Trend, e1MR, e1Below, e1Above := false, false, 0, 0
	e2Trend, e2MR, e2Below, e2Above := false, false, 0, 0
	e3Long, e3Short := false, false
	warmup := maxInt(205, p.SlowMA+5)
	if isShield {
		warmup = maxInt(225, p.SlowMA+5)
	}
	if warmup >= n {
		warmup = maxInt(p.SlowMA+5, 25)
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
		} else if targetW < -1e-6 {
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

		if shouldRebal {
			desLongVal := 0.0
			desShortVal := 0.0
			if targetW > 0 {
				desLongVal = eqAtOpen * targetW
			} else if targetW < 0 && p.AllowShort {
				desShortVal = eqAtOpen * (-targetW)
			}
			turnoverVal := math.Abs(desLongVal-curLongVal) + math.Abs(desShortVal-curShortVal)
			fee := turnoverVal * costRate
			newEq := eqAtOpen - fee
			if newEq < 0.0001 {
				newEq = 0.0001
			}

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
					exitRsn = "三核倉位切換平倉"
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
						entryReason = "三核融合做多進場"
					} else {
						entryReason = "熊市極端超買做空"
					}
				}
			}
		}

		// 2) Mark-to-market at bar i CLOSE
		longValClose := longShares * lClose
		shortValClose := shortShares * sClose
		mtm := cash + longValClose + shortValClose
		if mtm < 0.0001 {
			mtm = 0.0001
		}
		if mtm > peakEq {
			peakEq = mtm
		}
		dd := (mtm - peakEq) / peakEq * 100.0
		if dd < maxDD {
			maxDD = dd
		}
		bhEq := bars[i].Close / firstClose
		if bhEq <= 0 {
			bhEq = 0.0001
		}
		if bhEq > bhPeak {
			bhPeak = bhEq
		}
		if bdd := (bhEq - bhPeak) / bhPeak * 100.0; bdd < bhMaxDD {
			bhMaxDD = bdd
		}
		levBhEq := bhEq
		if longBars[0].Close > 0 {
			levBhEq = lClose / longBars[0].Close
		}
		grossW := (longValClose + shortValClose) / mtm
		pos := 0
		if longValClose > shortValClose && grossW > 0.01 {
			pos = 1
		} else if shortValClose > longValClose && grossW > 0.01 {
			pos = -1
		}

		equityCurve[i] = EquityPoint{
			TimeMs:           bars[i].TimeMs,
			Equity:           round4(mtm),
			BuyHoldEquity:    round4(bhEq),
			LevBuyHoldEquity: round4(levBhEq),
			Position:         pos,
			DrawdownPct:      round2(dd),
			WeightPct:        round2(grossW * 100.0),
		}

		// 3) Compute bar i close signal for next-day OPEN (strict zero leakage!)
		if i < warmup || i >= n-1 {
			continue
		}

		c := bars[i].Close
		ibs := ibsSeries[i]
		r2 := rsi2Series[i]

		// --- Core 1 (50%): Volatility-Adaptive Swing ---
		if c < sSlow[i] {
			e1Below++
			e1Above = 0
		} else {
			e1Below = 0
			e1Above++
		}
		calm1 := dnVol[i] < p.CalmVolCapPct
		if e1Trend && (e1Below >= p.ExitConfirmBars || (ind.fastMA[i] < ind.midMA[i] && c < ind.midMA[i]) || !calm1) {
			e1Trend = false
		}
		if !e1Trend && e1Above >= entryConfirm && c > sSlow[i] && ind.fastMA[i] > ind.midMA[i] && calm1 {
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
		if e1Trend {
			s1 = 1.0
		} else if e1MR {
			if c <= sSlow[i] {
				s1 = bearMRCap
			} else {
				s1 = 1.0
			}
		}

		// --- Core 2 (50%): Scale-Free Macro-RelVol 200 ---
		macroLine := s200[i]
		if macroLine <= 0 {
			macroLine = sSlow[i]
		}
		if c < macroLine {
			e2Below++
			e2Above = 0
		} else {
			e2Below = 0
			e2Above++
		}
		relHighVol := hv120[i] > 1e-6 && (hv10[i]/hv120[i]) > 1.25
		if e2Trend && (e2Below >= p.ExitConfirmBars || (relHighVol && c < ind.midMA[i])) {
			e2Trend = false
		}
		if !e2Trend && e2Above >= entryConfirm && c > macroLine && (!relHighVol || c > ind.midMA[i]) {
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
		if e2Trend {
			s2 = 1.0
		} else if e2MR {
			if c <= macroLine {
				s2 = bearMRCap
			} else {
				s2 = 1.0
			}
		}

		// --- Overlay 3 (+35%/+40% non-destructive): Universal IBS Long + Bear Extreme Short ---
		if e3Long && c > bars[i-1].High {
			e3Long = false
		}
		if !e3Long && !e3Short && ibs < 0.20 && (!isShield || c > macroLine) {
			e3Long = true
		}
		if e3Short && (c < bars[i-1].Low || c > macroLine) {
			e3Short = false
		}
		if p.AllowShort && !e3Long && !e3Short && c < macroLine && r2 > 92.0 && ibs > 0.85 {
			e3Short = true
		}
		s3 := 0.0
		if e3Long {
			s3 = 1.0
		} else if e3Short && p.AllowShort {
			s3 = -0.85
		}

		rawW := 0.50*s1 + 0.50*s2 + w3*s3
		if rawW > 1.0 {
			rawW = 1.0
		}
		if rawW < -1.0 {
			rawW = -1.0
		}

		effTV := p.TargetVolPct
		if isShield && effTV > 0 {
			mlRising := i >= 20 && s200[i-20] > 0 && s200[i] > s200[i-20]
			if c <= macroLine || relHighVol || !mlRising {
				effTV = effTV * (30.0 / 70.0)
			}
		}

		prevTarget := targetW
		if rawW > 0 {
			nextW := rawW
			if effTV > 0 {
				v := hv20[i]
				if useFastVol && hv10[i] > v {
					v = hv10[i]
				}
				if v < 8.0 {
					v = 8.0
				}
				volCap := effTV / (p.LongLeverage * v)
				if volCap < nextW {
					nextW = volCap
				}
			}
			if nextW > maxLongW {
				nextW = maxLongW
			}
			if nextW < 0 {
				nextW = 0
			}
			targetW = nextW
		} else if rawW < 0 && p.AllowShort {
			nextW := rawW
			if effTV > 0 {
				v := hv20[i]
				if useFastVol && hv10[i] > v {
					v = hv10[i]
				}
				if v < 8.0 {
					v = 8.0
				}
				volCap := effTV / (shortLev * v)
				if -volCap > nextW {
					nextW = -volCap
				}
			}
			if nextW > 0 {
				nextW = 0
			}
			targetW = nextW
		} else {
			targetW = 0
		}

		if prevTarget <= 0 && targetW > 0 {
			if e1Trend && e2Trend {
				pendingReason = "雙核共振趨勢做多"
			} else if e1Trend || e2Trend {
				pendingReason = "單核趨勢做多"
			} else if e3Long {
				pendingReason = "普適IBS低點買進"
			} else {
				pendingReason = "恐慌超賣搶反彈"
			}
			sigType := SignalRightEntry
			if !e1Trend && !e2Trend {
				sigType = SignalLeftBuy
			}
			signals = append(signals, SignalMarker{
				Index: i, TimeMs: bars[i].TimeMs, Price: c,
				Type: sigType, Score: 1, Reasons: []string{pendingReason},
			})
		} else if prevTarget >= 0 && targetW < 0 {
			pendingReason = "熊市極端超買做空(RSI2>92)"
			signals = append(signals, SignalMarker{
				Index: i, TimeMs: bars[i].TimeMs, Price: c,
				Type: SignalRightExit, Score: 1, Reasons: []string{pendingReason},
			})
		} else if prevTarget > 0 && targetW == 0 {
			pendingReason = "三核同步平多防禦"
			signals = append(signals, SignalMarker{
				Index: i, TimeMs: bars[i].TimeMs, Price: c,
				Type: SignalLongExit, Score: 0, Reasons: []string{"三核同步出場"},
			})
		} else if prevTarget < 0 && targetW == 0 {
			pendingReason = "熊市空單獲利回補"
			signals = append(signals, SignalMarker{
				Index: i, TimeMs: bars[i].TimeMs, Price: c,
				Type: SignalShortCover, Score: 0, Reasons: []string{"空單回補"},
			})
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
		lCnt, lWins, sCnt, sWins := 0, 0, 0, 0
		lRet, sRet := 0.0, 0.0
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
					sWins++
				}
			} else {
				lCnt++
				lRet += tr.ReturnPct
				if tr.ReturnPct > 0 {
					lWins++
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
				WinRate:      round4(float64(lWins) / float64(lCnt)),
				AvgReturnPct: round2(lRet / float64(lCnt)),
				TotalContrib: round2(lRet),
			}
		}
		if sCnt > 0 {
			sum.Short = SideStats{
				Trades:       sCnt,
				WinRate:      round4(float64(sWins) / float64(sCnt)),
				AvgReturnPct: round2(sRet / float64(sCnt)),
				TotalContrib: round2(sRet),
			}
		}
	}

	return sum, equityCurve, trades, signals
}
