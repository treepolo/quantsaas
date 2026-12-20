package resonance

import "math"

// simulateSignedWeightNextOpen executes any strictly-causal targetW ∈ [-1.0, +1.0]
// evaluated at bar[i] CLOSE and executed at bar[i+1] OPEN with real fees/slippage.
func simulateSignedWeightNextOpen(
	bars []Bar,
	p Params,
	warmup int,
	evalFn func(i int) (targetW float64, reason string),
) (Summary, []EquityPoint, []TradeRecord, []SignalMarker) {
	n := len(bars)
	equityCurve := make([]EquityPoint, n)
	trades := make([]TradeRecord, 0, 256)
	signals := make([]SignalMarker, 0, 512)
	if n == 0 {
		return Summary{}, equityCurve, trades, signals
	}
	if warmup >= n {
		warmup = maxInt(20, p.SlowMA+2)
		if warmup >= n {
			warmup = n - 2
		}
	}
	if warmup < 1 {
		warmup = 1
	}

	longBars := bars
	if math.Abs(p.LongLeverage-1.0) > 1e-6 || p.AnnualDragPct > 0 || p.DividendYieldPct > 0 {
		longBars = synthesizeDailyLeveragedBars(bars, p.LongLeverage, p.AnnualDragPct, p.DividendYieldPct)
	}
	shortLev := p.ShortLeverage
	if shortLev <= 0 {
		shortLev = p.LongLeverage
	}
	var shortBars []Bar
	if p.AllowShort || p.TradeMode == ModeBearSniper {
		shortBars = synthesizeDailyLeveragedBars(bars, -shortLev, p.AnnualDragPct+0.5, p.DividendYieldPct)
	}

	costRate := p.FeeRate + p.SlippageRate
	deadband := p.RebalanceDeadbandPct / 100.0
	if deadband <= 0 {
		deadband = 0.15
	}
	firstClose := bars[0].Close
	if firstClose <= 0 {
		firstClose = 1.0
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
		sOpen, sClose := lOpen, lClose
		if len(shortBars) == n {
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

		if i > 0 {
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

			if targetSide != curActiveSide || (targetSide != 0 && math.Abs(targetW-curSignedW) >= deadband) {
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

		prevTarget := targetW
		nextW, reason := evalFn(i)
		if nextW > 1.0 {
			nextW = 1.0
		} else if nextW < -1.0 {
			nextW = -1.0
		}
		targetW = nextW
		pendingReason = reason
		setCausalNextTarget(&equityCurve[i], targetW)

		if i < n-1 {
			if prevTarget <= 0 && targetW > 0 {
				signals = append(signals, SignalMarker{
					Index: i, TimeMs: bars[i].TimeMs, Price: round4(bars[i].Close),
					Type: SignalRightEntry, Score: 5, Reasons: []string{reason},
				})
			} else if prevTarget >= 0 && targetW < 0 {
				signals = append(signals, SignalMarker{
					Index: i, TimeMs: bars[i].TimeMs, Price: round4(bars[i].Close),
					Type: SignalLeftSell, Score: 5, Reasons: []string{reason},
				})
			} else if prevTarget > 0 && targetW == 0 {
				signals = append(signals, SignalMarker{
					Index: i, TimeMs: bars[i].TimeMs, Price: round4(bars[i].Close),
					Type: SignalLongExit, Score: 0, Reasons: []string{reason},
				})
			} else if prevTarget < 0 && targetW == 0 {
				signals = append(signals, SignalMarker{
					Index: i, TimeMs: bars[i].TimeMs, Price: round4(bars[i].Close),
					Type: SignalShortCover, Score: 0, Reasons: []string{reason},
				})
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

// simulateBullAlpha (原料 A): 報酬優先雙核順勢 (SlowMA + SMA200 相對波動比) ＋ V 轉快攻 ＋ 恐慌低接三引擎 OR 融合（純多模型）。
// 設計宗旨：以全市場超額報酬（擊敗 Buy & Hold）與多頭區間高捕獲報酬為優先目標（不管回撤），
// 結合 SlowMA 相對下行波動核 (s1)、SMA200 長牛相對波動核 (s2) 與 V 轉起漲快攻核 (fastOn)，不於長牛正常拉回誤殺主升段。
func simulateBullAlpha(bars []Bar, ind indicatorSeries, p Params) (Summary, []EquityPoint, []TradeRecord, []SignalMarker) {
	sSlow := computeSMA(bars, p.SlowMA)
	s200 := computeSMA(bars, 200)
	dnVol := computeDownsideVol(bars, p.VolPeriod)
	hv10 := computeRealizedVol(bars, 10)
	hv120 := computeRealizedVol(bars, 120)
	ibsSeries := computeIBS(bars)
	rsi2Series := computeRSI(bars, 2)

	calmRatio := 0.90
	if p.CalmVolCapPct > 0 {
		calmRatio = 0.50 + (p.CalmVolCapPct/50.0)*0.80
		if calmRatio < 0.65 {
			calmRatio = 0.65
		}
		if calmRatio > 1.45 {
			calmRatio = 1.45
		}
	}
	panicRatio := 1.45
	if p.PanicVolCapPct >= 80 && p.PanicVolCapPct <= 250 {
		panicRatio = p.PanicVolCapPct / 100.0
	}
	hvMult := 1.20
	if p.BiasThresholdPct >= 1.0 && p.BiasThresholdPct <= 2.5 {
		hvMult = p.BiasThresholdPct
	} else if p.BiasThresholdPct >= 10.0 && p.BiasThresholdPct <= 25.0 {
		hvMult = p.BiasThresholdPct / 10.0
	}
	buyIBS := p.IBSThreshold
	if buyIBS <= 0 || buyIBS > 0.45 {
		buyIBS = 0.22
	}
	bearR2 := p.BearReboundRSI2
	if bearR2 <= 0 {
		bearR2 = 12.0
	}
	exitConf := maxInt(1, p.ExitConfirmBars)

	e1Trend, e1MR, e1Below := false, false, 0
	e2Trend, e2MR, e2Below := false, false, 0
	fastOn := false
	warmup := maxInt(205, maxInt(p.SlowMA+5, p.VolPeriod+5))
	if warmup >= len(bars) {
		warmup = maxInt(p.SlowMA+5, 25)
	}

	return simulateSignedWeightNextOpen(bars, p, warmup, func(i int) (float64, string) {
		c := bars[i].Close
		baseV := math.Max(5.0, hv120[i])
		ratio := dnVol[i] / baseV
		ibs := ibsSeries[i]
		r2 := rsi2Series[i]

		// Core 1: SlowMA trend + relative downside-vol brake + oversold rebound
		calm1 := ratio < calmRatio
		if c < sSlow[i] {
			e1Below++
		} else {
			e1Below = 0
		}
		if e1Trend && (e1Below >= exitConf || (ind.fastMA[i] < ind.midMA[i] && c < ind.midMA[i]) || !calm1) {
			e1Trend = false
		}
		if !e1Trend && c > sSlow[i] && ind.fastMA[i] > ind.midMA[i] && calm1 {
			e1Trend = true
		}
		if e1MR && c > bars[i-1].High {
			e1MR = false
		}
		if !e1Trend && !e1MR {
			if (c > sSlow[i] && ibs < buyIBS) || (bearR2 > 0 && c <= sSlow[i] && r2 < bearR2 && ibs < buyIBS) {
				e1MR = true
			}
		}
		s1 := e1Trend || e1MR

		// Core 2: SMA(200) secular bull core + hv10/hv120 volatility brake + oversold rebound
		macroLine := s200[i]
		if macroLine <= 0 {
			macroLine = sSlow[i]
		}
		if c < macroLine {
			e2Below++
		} else {
			e2Below = 0
		}
		highVol2 := hv120[i] > 1.0 && hv10[i]/hv120[i] > hvMult
		if e2Trend && (e2Below >= exitConf || (highVol2 && c < ind.midMA[i])) {
			e2Trend = false
		}
		if !e2Trend && c > macroLine && (!highVol2 || c > ind.midMA[i]) {
			e2Trend = true
		}
		if e2MR && c > bars[i-1].High {
			e2MR = false
		}
		if !e2Trend && !e2MR {
			if (c > macroLine && ibs < buyIBS) || (bearR2 > 0 && c <= macroLine && r2 < bearR2 && ibs < buyIBS) {
				e2MR = true
			}
		}
		s2 := e2Trend || e2MR

		// Core 3: High-frequency V-rebound fast breakout
		if !fastOn && c > ind.fastMA[i] && c > bars[i-1].High && ratio < panicRatio {
			fastOn = true
		} else if fastOn && (c < ind.fastMA[i] || ratio > panicRatio) {
			fastOn = false
		}

		on := s1 || s2 || fastOn
		if c < sSlow[i] && ratio > panicRatio && !e1MR && !e2MR {
			on = false
		}
		if on {
			if fastOn && !s1 && !s2 {
				return 1.0, "V轉起漲快攻突破"
			}
			if (e1MR || e2MR) && !e1Trend && !e2Trend {
				return 1.0, "恐慌超賣低接搶彈"
			}
			return 1.0, "雙核順勢＋相對波動受控做多"
		}
		return 0.0, "崩盤波動放大避險"
	})
}

// simulateBearSniper (原料 B): 純熊市賺錢機器（完全不設牛市/盤整休眠門檻）。
// 兩種無延遲快速引擎由參數自由競爭：
// - RegimeFilter=false（純空軌 {-1, 0}）：跌破 MidMA 且 FastMA < MidMA 果斷放空，僅在站回均線或極端恐慌防軋點暫補；
// - RegimeFilter=true（熊市雙向反殺軌 {-1, 0, +1}）：空頭下跌段滿倉放空，遇到極端恐慌急殺立刻翻多吃軋空反彈，彈完再無縫翻空續賺主跌段！
func simulateBearSniper(bars []Bar, ind indicatorSeries, p Params) (Summary, []EquityPoint, []TradeRecord, []SignalMarker) {
	ibsSeries := computeIBS(bars)
	rsi2Series := computeRSI(bars, 2)

	coverIBS := p.IBSThreshold
	if coverIBS <= 0 || coverIBS > 0.45 {
		coverIBS = 0.20
	}
	exitIBS := math.Max(0.55, 1.0-coverIBS)
	coverR2 := p.BearReboundRSI2
	if coverR2 <= 0 {
		coverR2 = 10.0
	}
	shortR2 := p.RSIOverbought
	if shortR2 < 50 {
		shortR2 = 62.0
	}
	confBars := maxInt(1, p.ExitConfirmBars)

	shortOn := false
	longBounce := false
	aboveFastCnt := 0
	warmup := maxInt(p.MidMA+5, maxInt(p.SlowMA+5, 35))

	return simulateSignedWeightNextOpen(bars, p, warmup, func(i int) (float64, string) {
		c := bars[i].Close
		ibs := ibsSeries[i]
		r2 := rsi2Series[i]

		if c > ind.fastMA[i] {
			aboveFastCnt++
		} else {
			aboveFastCnt = 0
		}

		if p.RegimeFilter {
			// Two-way bear hunter: flip +1 on panic flush, resume -1 on downtrend/dead-cat bounce
			if longBounce {
				if c > ind.fastMA[i] || ibs > exitIBS {
					longBounce = false
				} else {
					return 1.0, "熊市極端恐慌翻多吃反彈"
				}
			}
			if c < ind.midMA[i] && ibs < coverIBS && r2 < coverR2 {
				longBounce = true
				shortOn = false
				return 1.0, "急殺超賣反手翻多狙擊"
			}
			if (c < ind.midMA[i] && ind.fastMA[i] < ind.midMA[i]) || (c < ind.midMA[i] && ibs > exitIBS && r2 > shortR2) {
				shortOn = true
				return -1.0, "熊市空頭主跌段／反彈高空"
			}
			shortOn = false
			return 0.0, "短線站回均線等待空點"
		}

		// Pure short track {-1, 0}: zero bull/chop macro lag
		if shortOn {
			if c > ind.midMA[i] || aboveFastCnt >= confBars || (ibs < coverIBS && r2 < coverR2) {
				shortOn = false
				return 0.0, "站回均線／極端恐慌防軋回補"
			}
			return -1.0, "空頭主跌段續空"
		}
		if c < ind.midMA[i] && ind.fastMA[i] < ind.midMA[i] && ibs > coverIBS {
			shortOn = true
			aboveFastCnt = 0
			return -1.0, "破線空頭結構進場放空"
		}
		return 0.0, "均線多頭空手等待"
	})
}

// simulateChopHarvester (原料 C): 純震盪箱型雙向均值回歸引擎（完全不設牛熊休眠與多餘趨勢限制）。
// 單純依賴短期 Donchian 箱型位置 %B ＋ IBS ＋ RSI2 進行高勝率箱底買、箱頂空／止盈收割（RegimeFilter 僅控制是否啟用純 ER 過濾）。
func simulateChopHarvester(bars []Bar, ind indicatorSeries, p Params) (Summary, []EquityPoint, []TradeRecord, []SignalMarker) {
	n := len(bars)
	erLen := maxInt(10, p.VolPeriod)
	er := make([]float64, n)
	absDiff := make([]float64, n)
	for i := 1; i < n; i++ {
		absDiff[i] = math.Abs(bars[i].Close - bars[i-1].Close)
	}
	for i := erLen; i < n; i++ {
		netChg := math.Abs(bars[i].Close - bars[i-erLen].Close)
		sumChg := 0.0
		for j := i - erLen + 1; j <= i; j++ {
			sumChg += absDiff[j]
		}
		if sumChg > 1e-9 {
			er[i] = netChg / sumChg
		}
	}

	boxLen := maxInt(10, p.BOLLPeriod)
	boxHi := make([]float64, n)
	boxLo := make([]float64, n)
	for i := 0; i < n; i++ {
		st := i - boxLen + 1
		if st < 0 {
			st = 0
		}
		hi, lo := bars[st].High, bars[st].Low
		for j := st + 1; j <= i; j++ {
			if bars[j].High > hi {
				hi = bars[j].High
			}
			if bars[j].Low < lo {
				lo = bars[j].Low
			}
		}
		boxHi[i], boxLo[i] = hi, lo
	}

	ibsSeries := computeIBS(bars)
	rsi2Series := computeRSI(bars, 2)

	erCap := math.Min(0.55, math.Max(0.18, p.CalmVolCapPct/100.0))
	loBox := 0.30
	if p.BiasThresholdPct >= 15.0 && p.BiasThresholdPct <= 40.0 {
		loBox = p.BiasThresholdPct / 100.0
	}
	hiBox := 1.0 - loBox
	ibsLo := p.IBSThreshold
	if ibsLo <= 0 || ibsLo > 0.45 {
		ibsLo = 0.30
	}
	ibsHi := 1.0 - ibsLo
	rsiLo := p.RSIOversold
	if rsiLo <= 0 || rsiLo >= 50 {
		rsiLo = 32.0
	}
	rsiHi := p.RSIOverbought
	if rsiHi <= 50 || rsiHi >= 100 {
		rsiHi = 68.0
	}
	maxHold := maxInt(3, p.ExitConfirmBars*2+2)

	posState := 0
	hold := 0
	warmup := maxInt(erLen+5, maxInt(boxLen+5, 35))

	return simulateSignedWeightNextOpen(bars, p, warmup, func(i int) (float64, string) {
		c := bars[i].Close
		ibs := ibsSeries[i]
		r2 := rsi2Series[i]

		span := boxHi[i] - boxLo[i]
		posInBox := 0.5
		if span > 1e-9 {
			posInBox = (c - boxLo[i]) / span
		}

		if posState != 0 {
			hold++
			if posState == 1 {
				if posInBox >= hiBox || hold >= maxHold || (ibs > 0.80 && r2 > 82.0) {
					posState, hold = 0, 0
					return 0.0, "震盪箱頂多單止盈"
				}
				return 1.0, "震盪下緣低接續抱"
			}
			if posInBox <= loBox || hold >= maxHold || (ibs < 0.20 && r2 < 18.0) {
				posState, hold = 0, 0
				return 0.0, "震盪箱底空單回補"
			}
			return -1.0, "震盪上緣高空續抱"
		}

		if !p.RegimeFilter || er[i] <= erCap {
			if posInBox <= loBox && ibs < ibsLo && r2 < rsiLo {
				posState, hold = 1, 0
				return 1.0, "震盪箱底超賣做多"
			}
			if p.AllowShort && posInBox >= hiBox && ibs > ibsHi && r2 > rsiHi {
				posState, hold = -1, 0
				return -1.0, "震盪箱頂超買做空"
			}
		}
		return 0.0, "等待箱型上下緣區間極值"
	})
}
