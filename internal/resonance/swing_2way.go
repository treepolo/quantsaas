package resonance

import "math"

// simulateSwing2Way executes the <2016 4-market-searched High-Sensitivity Two-Way Swing Model (S5-Pro):
//   - Layer 1 (High-sensitivity 2-way MR swing):
//       * Long MR: IBS < IBSThreshold (default 0.15) && (Close > SMA(SlowMA) || RSI(2) < BearReboundRSI2) -> +100% Long;
//         exits when Close > High[i-1] && IBS > 0.50.
//       * Short MR (when AllowShort): IBS > 0.92 && RSI(2) > RSIOverbought (default 83) -> short MR weight;
//         exits when Close < Low[i-1] && IBS < 0.50.
//   - Layer 2 (Fast trend base when MR is flat):
//       * Bull trend base: EMA(Fast) > EMA(Mid) && Close > EMA(Mid) && DnVol(20) < CalmVolCapPct -> 60% Long (or TargetVol-capped).
//       * Bear breakdown base (when AllowShort): Close < SMA(SlowMA) && Close < EMA(Mid) && EMA(Fast) < EMA(Mid) -> small bear short.
// Executed strictly at next-day OPEN with real fees, slippage, dividends, and ETF drag.
func simulateSwing2Way(bars []Bar, ind indicatorSeries, p Params) (Summary, []EquityPoint, []TradeRecord, []SignalMarker) {
	n := len(bars)
	equityCurve := make([]EquityPoint, n)
	trades := make([]TradeRecord, 0, 256)
	signals := make([]SignalMarker, 0, 512)
	if n == 0 {
		return Summary{}, equityCurve, trades, signals
	}

	slowP := p.SlowMA
	if slowP <= 0 {
		slowP = 50
	}
	sSlow := computeSMA(bars, slowP)
	dn20 := computeDownsideVol(bars, maxInt(10, p.VolPeriod))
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
	shortBars := synthesizeDailyLeveragedBars(bars, -shortLev, p.AnnualDragPct+0.45, p.DividendYieldPct)

	costRate := p.FeeRate + p.SlippageRate
	deadband := p.RebalanceDeadbandPct / 100.0
	if deadband <= 0 {
		deadband = 0.15
	}
	firstClose := bars[0].Close
	if firstClose <= 0 {
		firstClose = 1
	}

	ibsLo := p.IBSThreshold
	if ibsLo <= 0 {
		ibsLo = 0.15
	}
	ibsHi := 0.92
	rsiLo := p.BearReboundRSI2
	if rsiLo <= 0 {
		rsiLo = 6.0
	}
	rsiHi := p.RSIOverbought
	if rsiHi <= 0 {
		rsiHi = 83.0
	}
	volCap := p.CalmVolCapPct
	if volCap <= 0 {
		volCap = 44.0
	}
	trendW := 0.60
	shortMRW := 0.28
	shortTrW := 0.10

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

	mrPos := 0
	warmup := maxInt(205, slowP+5)
	if warmup >= n {
		warmup = maxInt(slowP+5, 25)
	}

	for i := 0; i < n; i++ {
		if i == warmup {
			cash, longShares, shortShares = 1.0, 0, 0
			peakEq, maxDD = 1.0, 0.0
		}
		clv := longShares * longBars[i].Open
		csv := shortShares * shortBars[i].Open
		eqOpen := math.Max(0.0001, cash+clv+csv)
		curSignedW := (clv - csv) / eqOpen

		tSide := 0
		if targetW > 0.01 {
			tSide = 1
		} else if targetW < -0.01 {
			tSide = -1
		}
		cSide := 0
		if longShares > 0 {
			cSide = 1
		} else if shortShares > 0 {
			cSide = -1
		}

		needTrade := i >= warmup && (tSide != cSide || (tSide != 0 && math.Abs(targetW-curSignedW) >= deadband))
		if needTrade {
			prevSide := curSide
			dlv, dsv := 0.0, 0.0
			if targetW > 0 {
				dlv = eqOpen * targetW
			} else if targetW < 0 {
				dsv = eqOpen * (-targetW)
			}
			turn := math.Abs(dlv-clv) + math.Abs(dsv-csv)
			newEq := math.Max(0.0001, eqOpen-turn*costRate)
			if targetW > 0 {
				longShares = (newEq * targetW) / math.Max(0.0001, longBars[i].Open)
				shortShares = 0
				cash = newEq * (1.0 - targetW)
			} else if targetW < 0 {
				longShares = 0
				shortShares = (newEq * (-targetW)) / math.Max(0.0001, shortBars[i].Open)
				cash = newEq * (1.0 + targetW)
			} else {
				longShares, shortShares, cash = 0, 0, newEq
			}

			if prevSide != 0 && tSide != prevSide {
				sideStr := "long"
				if prevSide < 0 {
					sideStr = "short"
				}
				retPct := (newEq/math.Max(1e-9, entryEq) - 1.0) * 100.0
				trades = append(trades, TradeRecord{
					TradeID:     len(trades) + 1,
					Side:        sideStr,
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
				exitSig := SignalLongExit
				if prevSide < 0 {
					exitSig = SignalShortCover
				}
				signals = append(signals, SignalMarker{
					Index: i, TimeMs: bars[i].TimeMs, Price: round4(bars[i].Open),
					Type: exitSig, Score: 0, Reasons: []string{pendingReason},
				})
				curSide = 0
			}
			if tSide != 0 && tSide != prevSide {
				curSide = tSide
				entryIdx = i
				entryTime = bars[i].TimeMs
				entryPrice = bars[i].Open
				entryEq = newEq
				entryReason = pendingReason
				sigType := SignalLeftBuy
				if tSide < 0 {
					sigType = SignalLeftSell
				}
				signals = append(signals, SignalMarker{
					Index: i, TimeMs: bars[i].TimeMs, Price: round4(bars[i].Open),
					Type: sigType, Score: 5, Reasons: []string{pendingReason},
				})
			}
		}
		openW := 0.0
		if openTot := cash + longShares*longBars[i].Open + shortShares*shortBars[i].Open; openTot > 0 && i >= warmup {
			openW = math.Min(100.0, (longShares*longBars[i].Open+shortShares*shortBars[i].Open)/openTot*100.0)
		}

		mtm := math.Max(0.0001, cash+longShares*longBars[i].Close+shortShares*shortBars[i].Close)
		if i < warmup {
			mtm = 1.0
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
		bhEq := bars[i].Close / firstClose
		if bhEq > bhPeak {
			bhPeak = bhEq
		}
		if bhPeak > 0 {
			if bdd := (bhEq - bhPeak) / bhPeak * 100.0; bdd < bhMaxDD {
				bhMaxDD = bdd
			}
		}
		levBH := longBars[i].Close / math.Max(1e-9, longBars[0].Close)

		effWt := 0.0
		if mtm > 0 {
			effWt = (longShares*longBars[i].Close + shortShares*shortBars[i].Close) / mtm * 100.0
		}
		equityCurve[i] = EquityPoint{
			TimeMs:           bars[i].TimeMs,
			Equity:           round4(mtm),
			BuyHoldEquity:    round4(bhEq),
			LevBuyHoldEquity: round4(levBH),
			Position:         curSide,
			DrawdownPct:      round2(dd),
			WeightPct:        round2(effWt),
			OpenWeightPct:    openW,
		}

		if i < warmup {
			continue
		}

		ci, ibs, r2 := bars[i].Close, ibsSeries[i], rsi2Series[i]
		ef, em, sl := ind.fastMA[i], ind.midMA[i], sSlow[i]

		// Layer 1: High-sensitivity 2-way MR swing
		if mrPos == 1 {
			if ci > bars[i-1].High && ibs > 0.50 {
				mrPos = 0
			}
		} else if mrPos == -1 {
			if ci < bars[i-1].Low && ibs < 0.50 {
				mrPos = 0
			}
		}
		if mrPos == 0 {
			if ibs < ibsLo && (ci > sl || r2 < rsiLo) {
				mrPos = 1
			} else if p.AllowShort && ibs > ibsHi && r2 > rsiHi {
				mrPos = -1
			}
		}

		nextW := 0.0
		reason := "空倉等待"
		if mrPos == 1 {
			nextW = 1.0
			reason = "極端超賣反彈多 (IBS/RSI2)"
		} else if mrPos == -1 {
			nextW = -shortMRW
			reason = "極端超買回吐空 (IBS/RSI2)"
		} else if ef > em && ci > em && dn20[i] < volCap {
			nextW = trendW
			reason = "短中趨勢多頭底倉"
		} else if p.AllowShort && ci < sl && ci < em && ef < em {
			nextW = -shortTrW
			reason = "空頭趨勢波段空"
		}

		// Optional TargetVol scaling if user explicitly configures TargetVolPct > 0
		if p.TargetVolPct > 0 && math.Abs(nextW) > 0.01 {
			hv := math.Max(10.0, dn20[i]*1.414)
			cap := p.TargetVolPct / (math.Max(1.0, p.LongLeverage) * hv)
			if cap < math.Abs(nextW) {
				if nextW > 0 {
					nextW = cap
				} else {
					nextW = -cap
				}
			}
		}
		targetW = nextW
		pendingReason = reason
		setCausalNextTarget(&equityCurve[i], targetW)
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
			ReturnPct:   round2((equityCurve[n-1].Equity/math.Max(1e-9, entryEq) - 1.0) * 100.0),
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
	populateSummaryUnderwater(&sum, equityCurve)
	return sum, equityCurve, trades, signals
}
