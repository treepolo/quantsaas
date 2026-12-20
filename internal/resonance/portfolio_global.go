package resonance

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

// runGlobalInvDnVolPortfolio implements ModelAllocGlobalInvDnVol:
// Every (leg k, model m) pair competes in ONE unified global portfolio of nLegs*mCnt slots.
// Every ModelAllocEvery trading days, each slot receives strictly-causal weight:
//   w_s ~ prior_m / (dnVol_s(t-1) + eps)^power, capped at ModelAllocMaxSlotW and normalized to 1.0.
// Idle cash inside each slot earns the strictly-causal safe-haven basket return.
func runGlobalInvDnVolPortfolio(
	legBars [][]Bar,
	safeHavenBars map[string][]Bar,
	cfg PortfolioConfig,
	pre *PortfolioPrecomp,
) (PortfolioBacktestResult, error) {
	nLegs := len(cfg.Legs)
	mCnt := len(cfg.ModelPool)
	if nLegs == 0 || len(legBars) != nLegs || mCnt < 2 {
		return PortfolioBacktestResult{}, fmt.Errorf("全域多槽調度至少需 1 檔標的與 2 個候選模型")
	}
	if cfg.RebalanceFeeRate < 0 {
		cfg.RebalanceFeeRate = 0
	}

	// Normalize display weights on legs (equal default)
	baseLegW := make([]float64, nLegs)
	wSum := 0.0
	for i, l := range cfg.Legs {
		w := l.WeightPct
		if w <= 0 {
			w = 100.0 / float64(nLegs)
		}
		baseLegW[i] = w
		wSum += w
	}
	for i := range baseLegW {
		baseLegW[i] /= wSum
		cfg.Legs[i].WeightPct = round2(baseLegW[i] * 100.0)
	}

	// Safe-haven daily signals (strictly causal)
	idleMode := strings.TrimSpace(cfg.IdleCashMode)
	cashSym := strings.TrimSpace(cfg.SafeHavenCashSymbol)
	useSafeHaven := (idleMode == IdleCashModeSafeHavenTop1 || idleMode == IdleCashModeSafeHavenEW || idleMode == IdleCashModeSafeHavenTop2InvVol) &&
		len(safeHavenBars) > 0 && (len(cfg.SafeHavenSymbols) > 0 || cashSym != "")
	var shSignals map[string]map[string]safeHavenDayState
	var cashSignals map[string]safeHavenDayState
	if useSafeHaven {
		trendMA := cfg.SafeHavenTrendMA
		if trendMA < 0 {
			trendMA = 0
		} else if trendMA == 0 {
			trendMA = 150
		}
		momDays := cfg.SafeHavenMomDays
		if momDays <= 0 {
			momDays = 63
		}
		shSignals = buildSafeHavenDailySignals(safeHavenBars, cfg.SafeHavenSymbols, trendMA, momDays)
		if cashSym != "" {
			if cm := buildSafeHavenDailySignals(safeHavenBars, []string{cashSym}, 0, momDays); cm != nil {
				cashSignals = cm[cashSym]
			}
		}
	}

	// Run / retrieve all (leg, model) backtests
	poolBT := make([][]BacktestResult, nLegs)
	legActive := make([]bool, nLegs)
	minCommonMs := int64(0)
	maxCommonMs := int64(0)
	activeLegsCount := 0
	for k := 0; k < nLegs; k++ {
		poolBT[k] = make([]BacktestResult, mCnt)
		if cfg.DynamicOnboarding && len(legBars[k]) < 220 {
			// Late-listed asset not yet available in this date window (e.g. BTCUSDT during <2016 Train)
			continue
		}
		legActive[k] = true
		activeLegsCount++
		for m := 0; m < mCnt; m++ {
			if pre != nil && k < len(pre.PoolBT) && m < len(pre.PoolBT[k]) && len(pre.PoolBT[k][m].Equity) > 0 {
				poolBT[k][m] = pre.PoolBT[k][m]
			} else {
				mp := cfg.ModelPool[m].Params
				if cfg.UseLegLeverage {
					lp := cfg.Legs[k].Params
					if lp.LongLeverage > 0 {
						mp.LongLeverage = lp.LongLeverage
					}
					if lp.ShortLeverage > 0 {
						mp.ShortLeverage = lp.ShortLeverage
					}
					mp.AnnualDragPct = lp.AnnualDragPct
					mp.DividendYieldPct = lp.DividendYieldPct
				}
				bt, err := RunBacktest(legBars[k], mp)
				if err != nil {
					return PortfolioBacktestResult{}, fmt.Errorf("標的 %s 模型 %s 回測失敗: %w", cfg.Legs[k].SymbolLabel, cfg.ModelPool[m].Label, err)
				}
				poolBT[k][m] = bt
			}
			eq := poolBT[k][m].Equity
			if len(eq) < 2 {
				return PortfolioBacktestResult{}, fmt.Errorf("標的 %s 淨值點數不足", cfg.Legs[k].SymbolLabel)
			}
			if cfg.DynamicOnboarding {
				// Start from earliest warmup completion among core legs (first 4 legs or earliest available)
				if k < 4 || activeLegsCount == 1 {
					if minCommonMs == 0 || eq[0].TimeMs > minCommonMs {
						minCommonMs = eq[0].TimeMs
					}
				}
				if maxCommonMs == 0 || eq[len(eq)-1].TimeMs > maxCommonMs {
					maxCommonMs = eq[len(eq)-1].TimeMs
				}
			} else {
				if (k == 0 && m == 0) || eq[0].TimeMs > minCommonMs {
					minCommonMs = eq[0].TimeMs
				}
				if (k == 0 && m == 0) || eq[len(eq)-1].TimeMs < maxCommonMs {
					maxCommonMs = eq[len(eq)-1].TimeMs
				}
			}
		}
	}
	if activeLegsCount == 0 || maxCommonMs <= minCommonMs {
		return PortfolioBacktestResult{}, fmt.Errorf("各標的之間沒有重疊的交易日期區間")
	}

	// Build union calendar within [minCommonMs, maxCommonMs]
	dayTime := make(map[string]int64, 4096)
	nSlots := nLegs * mCnt
	slotEqMaps := make([]map[string]float64, nSlots)
	slotWtMaps := make([]map[string]float64, nSlots)
	slotOpenWtMaps := make([]map[string]float64, nSlots)
	slotPosMaps := make([]map[string]int, nSlots)
	slotStartDay := make([]string, nSlots)
	bhMaps := make([]map[string]float64, nLegs)
	lbhMaps := make([]map[string]float64, nLegs)

	for k := 0; k < nLegs; k++ {
		if !legActive[k] {
			bhMaps[k] = map[string]float64{}
			lbhMaps[k] = map[string]float64{}
			for m := 0; m < mCnt; m++ {
				sIdx := m*nLegs + k
				slotEqMaps[sIdx] = map[string]float64{}
				slotWtMaps[sIdx] = map[string]float64{}
				slotOpenWtMaps[sIdx] = map[string]float64{}
				slotPosMaps[sIdx] = map[string]int{}
			}
			continue
		}
		bhMaps[k] = make(map[string]float64, len(poolBT[k][0].Equity))
		lbhMaps[k] = make(map[string]float64, len(poolBT[k][0].Equity))
		wBars := WarmupBars(cfg.ModelPool[0].Params)
		for m := 0; m < mCnt; m++ {
			sIdx := m*nLegs + k
			eq := poolBT[k][m].Equity
			slotEqMaps[sIdx] = make(map[string]float64, len(eq))
			slotWtMaps[sIdx] = make(map[string]float64, len(eq))
			slotOpenWtMaps[sIdx] = make(map[string]float64, len(eq))
			slotPosMaps[sIdx] = make(map[string]int, len(eq))
			startIdx := 0
			if cfg.DynamicOnboarding && wBars < len(eq)-20 {
				startIdx = wBars
			}
			for idx, pt := range eq {
				if pt.TimeMs < minCommonMs || pt.TimeMs > maxCommonMs {
					continue
				}
				d := time.UnixMilli(pt.TimeMs).UTC().Format("2006-01-02")
				if idx == startIdx || (slotStartDay[sIdx] == "" && idx >= startIdx) {
					slotStartDay[sIdx] = d
				}
				slotEqMaps[sIdx][d] = pt.Equity
				wPct := math.Abs(pt.WeightPct)
				if wPct == 0 && pt.Position != 0 {
					wPct = 100.0
				}
				slotWtMaps[sIdx][d] = math.Min(100.0, wPct)
				slotOpenWtMaps[sIdx][d] = effectiveOpenWeightPct(pt)
				slotPosMaps[sIdx][d] = pt.Position
				if m == 0 {
					bhMaps[k][d] = pt.BuyHoldEquity
					if pt.LevBuyHoldEquity > 0 {
						lbhMaps[k][d] = pt.LevBuyHoldEquity
					} else {
						lbhMaps[k][d] = pt.BuyHoldEquity
					}
					if !cfg.DynamicOnboarding || k < 4 {
						if prev, ok := dayTime[d]; !ok || pt.TimeMs > prev {
							dayTime[d] = pt.TimeMs
						}
					}
				}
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

	lookback := cfg.ModelAllocLookback
	if lookback <= 0 {
		lookback = 80
	}
	power := cfg.ModelAllocPower
	if power <= 0 {
		power = 3.0
	}
	every := cfg.ModelAllocEvery
	if every <= 0 {
		every = 5
	}
	eps := cfg.ModelAllocEps
	if eps <= 0 {
		eps = 0.02
	}
	maxSlotW := cfg.ModelAllocMaxSlotW
	if maxSlotW <= 0 {
		maxSlotW = 0.40
	}
	if minCap := 1.0/float64(nSlots) + 0.01; maxSlotW < minCap {
		maxSlotW = minCap
	}
	if maxSlotW > 0.85 {
		maxSlotW = 0.85
	}

	slotPrior := make([]float64, nSlots)
	for m := 0; m < mCnt; m++ {
		pr := cfg.ModelPool[m].PriorWeight
		if pr <= 0 {
			pr = 1.0
		}
		for k := 0; k < nLegs; k++ {
			slotPrior[m*nLegs+k] = pr
		}
	}

	capAndNorm := func(w []float64, capW float64) {
		for iter := 0; iter < 6; iter++ {
			sw := 0.0
			for s := range w {
				sw += w[s]
			}
			if sw <= 0 {
				return
			}
			over := false
			for s := range w {
				w[s] /= sw
				if w[s] > capW {
					w[s] = capW
					over = true
				}
			}
			if !over {
				break
			}
		}
		sw := 0.0
		for s := range w {
			sw += w[s]
		}
		if sw > 0 {
			for s := range w {
				w[s] /= sw
			}
		}
	}

	// Precompute aligned slot daily returns & invested weights (including safe-haven on idle cash)
	prevSlotEq := make([]float64, nSlots)
	initedSlot := make([]bool, nSlots)
	lastSlotWt := make([]float64, nSlots)
	prevBH := make([]float64, nLegs)
	prevLBH := make([]float64, nLegs)
	initedBH := make([]bool, nLegs)
	bhAlloc := make([]float64, nLegs)
	lbhAlloc := make([]float64, nLegs)
	for k := 0; k < nLegs; k++ {
		bhAlloc[k] = baseLegW[k]
		lbhAlloc[k] = baseLegW[k]
	}

	curW := make([]float64, nSlots)
	if cfg.DynamicOnboarding {
		initCnt := 0
		for s := 0; s < nSlots; s++ {
			if slotStartDay[s] != "" && slotStartDay[s] <= days[0] {
				initCnt++
			}
		}
		if initCnt == 0 {
			for s := 0; s < nSlots; s++ {
				if legActive[s%nLegs] {
					initCnt++
				}
			}
		}
		for s := 0; s < nSlots; s++ {
			if initCnt > 0 && ((slotStartDay[s] != "" && slotStartDay[s] <= days[0]) || (legActive[s%nLegs] && slotStartDay[s] == "")) {
				curW[s] = 1.0 / float64(initCnt)
			}
		}
	} else {
		for s := 0; s < nSlots; s++ {
			curW[s] = 1.0 / float64(nSlots)
		}
	}
	hist := make([][]float64, nSlots)
	for s := 0; s < nSlots; s++ {
		hist[s] = make([]float64, 0, len(days))
	}

	curve := make([]PortfolioEquityPoint, len(days))
	rebalOnDay := make([]bool, len(days))
	total := 1.0
	peak, maxDD := 1.0, 0.0
	bhPeak, bhMaxDD := 1.0, 0.0
	lbhPeak, lbhMaxDD := 1.0, 0.0
	rebalCount := 0

	// Optional strictly-causal 20d Portfolio Volatility Target scaling (with realistic 5%/yr margin financing cost when scale > 1.0)
	portTargetVol := cfg.PortfolioTargetVolPct
	portMaxLev := cfg.PortfolioMaxLev
	if portMaxLev <= 0 {
		portMaxLev = 1.35
	}
	if portMaxLev > 2.00 {
		portMaxLev = 2.00
	}
	const marginDailyCost = 0.05 / 252.0
	unscaledRets := make([]float64, len(days))
	curScale := 1.0
	lastSlotPos := make([]int, nSlots)
	collectAudit := pre == nil
	var allocTimeline []PortfolioAllocPoint
	var regimeEvents []PortfolioRegimeEvent
	var slotDayAlloc []map[string]float64
	prevRegime := ""
	prevEvtScale := 1.0
	if collectAudit {
		allocTimeline = make([]PortfolioAllocPoint, 0, len(days))
		regimeEvents = make([]PortfolioRegimeEvent, 0, 128)
		slotDayAlloc = make([]map[string]float64, nSlots)
		for s := 0; s < nSlots; s++ {
			slotDayAlloc[s] = make(map[string]float64, len(days))
		}
	}

	var prevSH safeHavenResolved
	prevUnalloc := 0.0
	for i, d := range days {
		var curSH safeHavenResolved
		if useSafeHaven && i > 0 {
			curSH = resolveSafeHavenDayDetail(d, idleMode, cfg.SafeHavenSymbols, cashSym, shSignals, cashSignals)
		}
		shRet := curSH.ret
		shActive := curSH.active

		// Recompute global slot weights strictly causally from history up to i-1
		fee := 0.0
		allocMode := strings.TrimSpace(cfg.ModelAllocMode)
		normByLeg := allocMode == ModelAllocNormGlobalInvDnVol || allocMode == ModelAllocActiveGlobalInvDnVol
		activeOnly := allocMode == ModelAllocActiveGlobalInvDnVol
		sortinoMode := allocMode == ModelAllocSortinoGlobal
		momTilt := cfg.ModelAllocMomPower
		if sortinoMode && momTilt <= 0 {
			momTilt = 1.5
		}
		if i >= 15 && ((i-1)%every == 0) && len(hist[0]) >= 10 {
			rawW := make([]float64, nSlots)
			legBaseDV := make([]float64, nLegs)
			if normByLeg {
				for k := 0; k < nLegs; k++ {
					arr := hist[k] // model 0 (primary upside model) on leg k
					if len(arr) < 10 {
						legBaseDV[k] = 0.25
						continue
					}
					stB := len(arr) - 252
					if stB < 0 {
						stB = 0
					}
					sumB := 0.0
					for j := stB; j < len(arr); j++ {
						if arr[j] < 0 {
							sumB += arr[j] * arr[j]
						}
					}
					legBaseDV[k] = math.Max(0.10, math.Sqrt((sumB/float64(len(arr)-stB))*252.0))
				}
			}
			idleScale := cfg.ModelAllocIdleScale
			if idleScale < 0 {
				idleScale = 0
			}
			if idleScale > 1.0 {
				idleScale = 1.0
			}
			activeCnt := 0
			for s := 0; s < nSlots; s++ {
				if cfg.DynamicOnboarding && (slotStartDay[s] == "" || d < slotStartDay[s] || len(hist[s]) < 20) {
					rawW[s] = 0
					continue
				}
				isIdle := lastSlotWt[s] <= 5.0
				if (activeOnly || sortinoMode) && isIdle && idleScale <= 0 {
					rawW[s] = 0
					continue
				}
				arr := hist[s]
				if len(arr) == 0 {
					rawW[s] = 0
					continue
				}
				st := len(arr) - lookback
				if st < 0 {
					st = 0
				}
				winLen := len(arr) - st
				sumNeg2 := 0.0
				cumMult := 1.0
				for j := st; j < len(arr); j++ {
					if arr[j] < 0 {
						sumNeg2 += arr[j] * arr[j]
					}
					if sortinoMode || momTilt > 0 {
						cumMult *= math.Max(0.01, 1.0+arr[j])
					}
				}
				dv := math.Sqrt((sumNeg2/float64(winLen))*252.0)
				if normByLeg {
					dv = dv / legBaseDV[s%nLegs]
				}
				dv += eps
				effPrior := slotPrior[s]
				if (activeOnly || sortinoMode) && isIdle {
					effPrior *= idleScale
				}
				if sortinoMode {
					annRet := math.Pow(cumMult, 252.0/float64(winLen)) - 1.0
					if annRet <= 0.02 {
						rawW[s] = 0
						continue
					}
					activeCnt++
					rawW[s] = effPrior * math.Pow(annRet, momTilt) / math.Pow(dv, power)
				} else {
					if !isIdle {
						activeCnt++
					}
					if momTilt > 0 {
						annRet := math.Pow(cumMult, 252.0/float64(winLen)) - 1.0
						effPrior *= 1.0 + momTilt*math.Max(0.0, annRet)
					}
					rawW[s] = effPrior / math.Pow(dv, power)
				}
			}
			if (activeOnly && idleScale <= 0) || sortinoMode {
				if activeCnt > 0 {
					capAndNorm(rawW, maxSlotW)
					if float64(activeCnt)*maxSlotW < 1.0 {
						for s := range rawW {
							if rawW[s] > maxSlotW {
								rawW[s] = maxSlotW
							}
						}
					}
				}
			} else {
				capAndNorm(rawW, maxSlotW)
			}
			turn := 0.0
			for s := 0; s < nSlots; s++ {
				turn += math.Abs(rawW[s] - curW[s])
			}
			fee = (turn * 0.5) * cfg.RebalanceFeeRate
			copy(curW, rawW)
			rebalCount++
			rebalOnDay[i] = true
		}

		// Snapshot pre-update weights & positions for consistent 100%-sum audit accounting on day i
		dayHoldW := make([]float64, nSlots)
		dayPriorWt := make([]float64, nSlots)
		dayPriorPos := make([]int, nSlots)
		if collectAudit {
			copy(dayHoldW, curW)
			copy(dayPriorWt, lastSlotWt)
			copy(dayPriorPos, lastSlotPos)
		}

		// Compute each slot's day i return (strictly causal open-rebalanced safe-haven + switching fee)
		slotDayRet := make([]float64, nSlots)
		investedPct := 0.0
		safeHavenPct := 0.0
		for s := 0; s < nSlots; s++ {
			priorWt := lastSlotWt[s]
			openWt := priorWt
			if ow, ok := slotOpenWtMaps[s][d]; ok {
				openWt = ow
			}
			sr := 0.0
			if px, ok := slotEqMaps[s][d]; ok && px > 0 {
				if !initedSlot[s] {
					prevSlotEq[s] = px
					initedSlot[s] = true
				} else if prevSlotEq[s] > 0 {
					sr = px/prevSlotEq[s] - 1.0
					prevSlotEq[s] = px
				}
			}
			priorIdle := 1.0 - math.Min(100.0, math.Max(0.0, priorWt))/100.0
			openIdle := 1.0 - math.Min(100.0, math.Max(0.0, openWt))/100.0
			totR := sr
			if useSafeHaven && (curSH.active != "" || prevSH.active != "") && (priorIdle > 0 || openIdle > 0) {
				totR += calcSafeHavenSlotReturn(d, priorIdle, openIdle, prevSH, curSH, shSignals, cashSym, cashSignals, cfg.RebalanceFeeRate)
				if curSH.active != "" && openIdle > 0 {
					safeHavenPct += curW[s] * openIdle * 100.0
				}
			}
			slotDayRet[s] = totR
			if i > 0 && (!cfg.DynamicOnboarding || (slotStartDay[s] != "" && d >= slotStartDay[s])) {
				hist[s] = append(hist[s], totR)
			}
			if wv, ok := slotWtMaps[s][d]; ok {
				lastSlotWt[s] = wv
			}
			if pv, ok := slotPosMaps[s][d]; ok {
				lastSlotPos[s] = pv
			}
			investedPct += curW[s] * lastSlotWt[s]
		}

		// Portfolio & benchmark updates
		if i > 0 {
			// Causal 10d FAST DOWNSIDE-VOL portfolio scaling using unscaled returns up to i-1
			// (Upside rallies have 0 downside vol -> stay at maxLev; sudden crash red days spike dnVol in 2-3 days -> instant deleverage!)
			const portDnLB = 10
			if portTargetVol > 0 && i >= portDnLB+2 {
				sv := 0.0
				for j := i - portDnLB; j < i; j++ {
					if unscaledRets[j] < 0 {
						sv += unscaledRets[j] * unscaledRets[j]
					}
				}
				pDnVol := math.Max(5.0, math.Sqrt((sv/float64(portDnLB))*252.0)*100.0)
				desired := portTargetVol / pDnVol
				if desired < 0.35 {
					desired = 0.35
				}
				if desired > portMaxLev {
					desired = portMaxLev
				}
				if math.Abs(desired-curScale) >= 0.08 {
					fee += math.Abs(desired-curScale) * cfg.RebalanceFeeRate
					curScale = desired
				}
			}

			pr := 0.0
			sumW := 0.0
			for s := 0; s < nSlots; s++ {
				pr += curW[s] * slotDayRet[s]
				sumW += curW[s]
			}
			unalloc := 0.0
			if sumW < 1.0-1e-9 {
				unalloc = 1.0 - sumW
			}
			unallocSHRet := shRet
			if useSafeHaven && (curSH.active != "" || prevSH.active != "") && (unalloc > 0 || prevUnalloc > 0) {
				unallocContrib := calcSafeHavenSlotReturn(d, prevUnalloc, unalloc, prevSH, curSH, shSignals, cashSym, cashSignals, cfg.RebalanceFeeRate)
				pr += unallocContrib
				if unalloc > 0 {
					unallocSHRet = unallocContrib / unalloc
					if curSH.active != "" {
						safeHavenPct += unalloc * 100.0
					}
				}
			}
			prevUnalloc = unalloc
			if useSafeHaven {
				prevSH = curSH
			}
			unscaledRets[i] = pr
			borrowCost := 0.0
			if curScale > 1.0 {
				borrowCost = (curScale - 1.0) * marginDailyCost
			}
			total *= math.Max(0.0001, 1.0+curScale*pr-borrowCost-fee)

			// Drift curW (preserving unallocated safe-haven share when sumW < 1.0)
			if sumW > 0 {
				sw := 0.0
				for s := 0; s < nSlots; s++ {
					curW[s] *= math.Max(0.0001, 1.0+slotDayRet[s])
					sw += curW[s]
				}
				unallocDrift := 0.0
				if sumW < 1.0-1e-9 {
					unallocDrift = (1.0 - sumW) * math.Max(0.0001, 1.0+unallocSHRet)
				}
				totDrift := sw + unallocDrift
				if totDrift > 0 {
					for s := 0; s < nSlots; s++ {
						curW[s] /= totDrift
					}
				}
			}
		}

		bhTotal, lbhTotal := 0.0, 0.0
		for k := 0; k < nLegs; k++ {
			if bpx, ok := bhMaps[k][d]; ok && bpx > 0 {
				lbpx := lbhMaps[k][d]
				if !initedBH[k] {
					prevBH[k] = bpx
					prevLBH[k] = lbpx
					initedBH[k] = true
				} else {
					if prevBH[k] > 0 {
						bhAlloc[k] *= bpx / prevBH[k]
					}
					if prevLBH[k] > 0 && lbpx > 0 {
						lbhAlloc[k] *= lbpx / prevLBH[k]
					}
					prevBH[k] = bpx
					prevLBH[k] = lbpx
				}
			}
			bhTotal += bhAlloc[k]
			lbhTotal += lbhAlloc[k]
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

		dayRegime := ""
		if collectAudit {
			longPct, shortPct := 0.0, 0.0
			buckets := make(map[string]float64, mCnt+1)
			sumHoldW := 0.0
			for s := 0; s < nSlots; s++ {
				sumHoldW += dayHoldW[s]
				effWt := math.Min(100.0, math.Max(0.0, dayPriorWt[s]))
				wActive := dayHoldW[s] * effWt
				if wActive <= 0 {
					continue
				}
				slotDayAlloc[s][d] = wActive * curScale
				if dayPriorPos[s] < 0 {
					shortPct += wActive
				} else {
					longPct += wActive
				}
				mIdx := s / nLegs
				lbl := cfg.ModelPool[mIdx].Label
				if lbl == "" {
					lbl = fmt.Sprintf("模型#%d", mIdx+1)
				}
				buckets[lbl] += wActive
			}
			// Recompute consistent safeHavenPct from the exact same dayHoldW & dayPriorWt so total == 100.0%
			auditSHPct := 0.0
			if useSafeHaven && shActive != "" {
				for s := 0; s < nSlots; s++ {
					idle := 1.0 - math.Min(100.0, math.Max(0.0, dayPriorWt[s]))/100.0
					if idle > 0 {
						auditSHPct += dayHoldW[s] * idle * 100.0
					}
				}
				if sumHoldW < 1.0-1e-9 {
					auditSHPct += (1.0 - sumHoldW) * 100.0
				}
			}
			if tot := longPct + shortPct + auditSHPct; tot > 100.0 {
				ratio := 100.0 / tot
				longPct *= ratio
				shortPct *= ratio
				auditSHPct *= ratio
				for bk := range buckets {
					buckets[bk] *= ratio
				}
			}
			if auditSHPct > 0.5 {
				buckets["避險資產"] = auditSHPct
			}
			cashPct := math.Max(0, 100.0-longPct-shortPct-auditSHPct)
			safeHavenPct = auditSHPct
			dayRegime = classifyPortfolioRegime(longPct, shortPct, auditSHPct)

			scaleChanged := math.Abs(curScale-prevEvtScale) >= 0.25
			regimeChanged := prevRegime != "" && dayRegime != prevRegime
			if prevRegime == "" {
				prevRegime = dayRegime
				prevEvtScale = curScale
			} else if regimeChanged || scaleChanged {
				reason := describeRegimeTransition(prevRegime, dayRegime, longPct, shortPct, auditSHPct, prevEvtScale, curScale, shActive)
				if reason != "" {
					regimeEvents = append(regimeEvents, PortfolioRegimeEvent{
						TimeMs:       dayTime[d],
						FromRegime:   prevRegime,
						ToRegime:     dayRegime,
						Scale:        round2(curScale),
						InvestedPct:  round2(longPct + shortPct),
						SafeHaven:    shActive,
						SafeHavenPct: round2(auditSHPct),
						Reason:       reason,
						TopHoldings:  formatTopBuckets(buckets, 3),
					})
				}
				prevRegime = dayRegime
				prevEvtScale = curScale
			}
			// Record EVERY trading day (daily resolution) so user can zoom to exact daily signals!
			cleanB := make(map[string]float64, len(buckets))
			for bk, bv := range buckets {
				cleanB[bk] = round2(bv)
			}
			allocTimeline = append(allocTimeline, PortfolioAllocPoint{
				TimeMs:        dayTime[d],
				Regime:        dayRegime,
				Scale:         round2(curScale),
				LongPct:       round2(longPct),
				ShortPct:      round2(shortPct),
				SafeHavenPct:  round2(auditSHPct),
				CashPct:       round2(cashPct),
				BucketWeights: cleanB,
			})
		}

		curve[i] = PortfolioEquityPoint{
			TimeMs:           dayTime[d],
			Equity:           round4(total),
			BuyHoldEquity:    round4(bhTotal),
			LevBuyHoldEquity: round4(lbhTotal),
			DrawdownPct:      round2(dd),
			InvestedPct:      round2(investedPct),
			SafeHavenPct:     round2(safeHavenPct),
			SafeHavenActive:  shActive,
			Scale:            round2(curScale),
			Regime:           dayRegime,
		}
	}

	// Slice from EvalStartMs if specified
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
				dd := (eq - peak) / peak * 100.0
				if dd < maxDD {
					maxDD = dd
				}
				if bh > bhPeak {
					bhPeak = bh
				}
				if bdd := (bh - bhPeak) / bhPeak * 100.0; bdd < bhMaxDD {
					bhMaxDD = bdd
				}
				if lbh > lbhPeak {
					lbhPeak = lbh
				}
				if lbdd := (lbh - lbhPeak) / lbhPeak * 100.0; lbdd < lbhMaxDD {
					lbhMaxDD = lbdd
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
					SafeHavenPct:     src.SafeHavenPct,
					SafeHavenActive:  src.SafeHavenActive,
					Scale:            src.Scale,
					Regime:           src.Regime,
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

	// Yearly win rate
	yrEnd := make(map[int]int, 64)
	for i, pt := range curve {
		yrEnd[time.UnixMilli(pt.TimeMs).UTC().Year()] = i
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

	pTimes := make([]int64, len(curve))
	pEqs := make([]float64, len(curve))
	shPctSum := 0.0
	shActiveDays := 0
	for i, pt := range curve {
		pTimes[i] = pt.TimeMs
		pEqs[i] = pt.Equity
		shPctSum += pt.SafeHavenPct
		if pt.SafeHavenPct > 0.1 {
			shActiveDays++
		}
	}
	shAvgPct, shDaysPct := 0.0, 0.0
	if len(curve) > 0 {
		shAvgPct = shPctSum / float64(len(curve))
		shDaysPct = float64(shActiveDays) * 100.0 / float64(len(curve))
	}
	uwBars, uwDays, uwStart, uwEnd, uwOngoing := computeMaxUnderwater(pTimes, pEqs)

	legResults := make([]PortfolioLegResult, nLegs)
	for k := 0; k < nLegs; k++ {
		bt := poolBT[k][0]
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

	var allTrades []PortfolioTradeRecord
	var symbolSeries []PortfolioSymbolSeries
	if collectAudit {
		symbolSeries = make([]PortfolioSymbolSeries, 0, nLegs)
		for k := 0; k < nLegs; k++ {
			if !legActive[k] {
				continue
			}
			sym := cfg.Legs[k].SymbolLabel
			if sym == "" {
				sym = cfg.Legs[k].InstrumentID
			}
			legLev := cfg.Legs[k].Params.LongLeverage
			if legLev <= 0 {
				legLev = cfg.ModelPool[0].Params.LongLeverage
			}
			symbolSeries = append(symbolSeries, buildPortfolioSymbolSeries(legBars[k], sym, sym, legLev, startMs, endMs))
			for m := 0; m < mCnt; m++ {
				mp := cfg.ModelPool[m].Params
				if cfg.UseLegLeverage {
					lp := cfg.Legs[k].Params
					if lp.LongLeverage > 0 {
						mp.LongLeverage = lp.LongLeverage
					}
					if lp.ShortLeverage > 0 {
						mp.ShortLeverage = lp.ShortLeverage
					}
				}
				sIdx := m*nLegs + k
				wtLookup := func(entryMs int64) float64 {
					dStr := time.UnixMilli(entryMs).UTC().Format("2006-01-02")
					if w := slotDayAlloc[sIdx][dStr]; w > 0 {
						return w
					}
					// Check next day (entry executed at close -> active next day)
					dNext := time.UnixMilli(entryMs + 86400*1000).UTC().Format("2006-01-02")
					if w := slotDayAlloc[sIdx][dNext]; w > 0 {
						return w
					}
					return 0
				}
				allTrades = appendBacktestTrades(allTrades, poolBT[k][m], sym, cfg.ModelPool[m].Label, "", mp, wtLookup)
			}
		}
		if useSafeHaven {
			symbolSeries, allTrades = appendSafeHavenSeriesAndTrades(
				symbolSeries, allTrades, curve, safeHavenBars, cfg.SafeHavenSymbols, cashSym, startMs, endMs,
			)
		}
		allTrades = finalizePortfolioTrades(allTrades, cfg.EvalStartMs)
		allocTimeline, regimeEvents = sliceAllocAndEvents(allocTimeline, regimeEvents, cfg.EvalStartMs)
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
			SafeHavenAvgPct:         round2(shAvgPct),
			SafeHavenDaysPct:        round2(shDaysPct),
			StartTimeMs:             startMs,
			EndTimeMs:               endMs,
			TradingDays:             len(curve),
		},
		Legs:          legResults,
		Equity:        curve,
		YearlyStats:   yearlyStats,
		Trades:        allTrades,
		AllocTimeline: allocTimeline,
		RegimeEvents:  regimeEvents,
		SymbolSeries:  symbolSeries,
	}, nil
}
