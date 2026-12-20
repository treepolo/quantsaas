package resonance

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

// runMultiSleevePortfolio executes ModelAllocMultiSleeve ("multi_sleeve"):
// Combines multiple independent sub-portfolios (Config) and/or single-asset trend legs (SingleLeg)
// under explicit asset-class risk budgets with:
//   - Strict causal dynamic onboarding (late-listed sleeves such as GLD/BTC join seamlessly after warmup)
//   - Core-weekday calendar anchoring (weekend crypto moves roll cleanly into Monday's bar)
//   - Periodic rebalancing (monthly / quarterly / yearly) with real transaction fees
//   - Optional top-level strictly-causal 10d Fast Downside-Vol scaling (5%/yr margin cost above 1.0x)
func runMultiSleevePortfolio(
	legBars [][]Bar,
	safeHavenBars map[string][]Bar,
	cfg PortfolioConfig,
) (PortfolioBacktestResult, error) {
	nSleeves := len(cfg.Sleeves)
	if nSleeves < 2 {
		return PortfolioBacktestResult{}, fmt.Errorf("跨資產分層子組合至少需 2 個子策略")
	}
	if len(cfg.Legs) != len(legBars) {
		return PortfolioBacktestResult{}, fmt.Errorf("標的規格與 K 線數量不一致")
	}
	if cfg.RebalanceFeeRate < 0 {
		cfg.RebalanceFeeRate = 0
	}

	// Map InstrumentID (case-insensitive) -> []Bar from caller's legBars
	barsByID := make(map[string][]Bar, len(cfg.Legs))
	for i, l := range cfg.Legs {
		key := strings.ToUpper(strings.TrimSpace(l.InstrumentID))
		if key != "" {
			barsByID[key] = legBars[i]
		}
		if lbl := strings.ToUpper(strings.TrimSpace(l.SymbolLabel)); lbl != "" && barsByID[lbl] == nil {
			barsByID[lbl] = legBars[i]
		}
	}

	type sleeveSeries struct {
		label      string
		targetW    float64
		eqMap      map[string]float64
		invMap     map[string]float64
		openInvMap map[string]float64
		longMap    map[string]float64
		shortMap map[string]float64
		shMap    map[string]float64
		startDay string
		active   bool
		// Core benchmark (from sleeve 0)
		bhMap  map[string]float64
		lbhMap map[string]float64
		dayMs  map[string]int64
		// Standalone summary for LegResults display
		totRetPct float64
		annPct    float64
		ddPct     float64
		uwBars    int
		uwDays    int
		calmar    float64
		winRate   float64
		trades    int
		bhRetPct  float64
		bhDDPct   float64
		lev       float64
	}

	var allTrades []PortfolioTradeRecord
	seenSeries := make(map[string]bool)
	var symbolSeries []PortfolioSymbolSeries
	addSeries := func(s PortfolioSymbolSeries) {
		if s.Symbol == "" || len(s.Bars) == 0 || seenSeries[s.Symbol] {
			return
		}
		seenSeries[s.Symbol] = true
		symbolSeries = append(symbolSeries, s)
	}
	sleeves := make([]sleeveSeries, nSleeves)
	for sIdx, sp := range cfg.Sleeves {
		ss := sleeveSeries{
			label:    sp.Label,
			targetW:  math.Max(0, sp.WeightPct),
			eqMap:      make(map[string]float64, 4096),
			invMap:     make(map[string]float64, 4096),
			openInvMap: make(map[string]float64, 4096),
			longMap:    make(map[string]float64, 4096),
			shortMap: make(map[string]float64, 4096),
			shMap:    make(map[string]float64, 4096),
			bhMap:    make(map[string]float64, 4096),
			lbhMap:   make(map[string]float64, 4096),
			dayMs:    make(map[string]int64, 4096),
			lev:     1.0,
		}

		if sp.Config != nil {
			subCfg := *sp.Config
			// Avoid double leverage: sub-sleeves run at 1.0x unscaled; top-level scales the combined portfolio
			subCfg.PortfolioTargetVolPct = 0
			subCfg.PortfolioMaxLev = 0
			subCfg.EvalStartMs = 0
			subBars := make([][]Bar, len(subCfg.Legs))
			okAll := true
			for k, l := range subCfg.Legs {
				b := barsByID[strings.ToUpper(strings.TrimSpace(l.InstrumentID))]
				if len(b) < 220 {
					okAll = false
					break
				}
				subBars[k] = b
			}
			if !okAll {
				if sIdx == 0 {
					return PortfolioBacktestResult{}, fmt.Errorf("核心子組合 %s 行情資料不足", sp.Label)
				}
				sleeves[sIdx] = ss
				continue
			}
			res, err := RunPortfolioBacktestWithSafeHavens(subBars, safeHavenBars, subCfg)
			if err != nil {
				return PortfolioBacktestResult{}, fmt.Errorf("子組合 %s 回測失敗: %w", sp.Label, err)
			}
			// Map sub-portfolio alloc timeline long/short breakdown by date
			subLongByDay := make(map[string]float64, len(res.AllocTimeline))
			subShortByDay := make(map[string]float64, len(res.AllocTimeline))
			for _, ap := range res.AllocTimeline {
				ad := time.UnixMilli(ap.TimeMs).UTC().Format("2006-01-02")
				subLongByDay[ad] = ap.LongPct
				subShortByDay[ad] = ap.ShortPct
			}
			lastSubL, lastSubS := 0.0, 0.0
			for i, pt := range res.Equity {
				d := time.UnixMilli(pt.TimeMs).UTC().Format("2006-01-02")
				if i == 0 {
					ss.startDay = d
				}
				ss.eqMap[d] = pt.Equity
				ss.invMap[d] = pt.InvestedPct
				if v, ok := subLongByDay[d]; ok {
					lastSubL = v
					lastSubS = subShortByDay[d]
				} else if pt.InvestedPct <= 1.0 {
					lastSubL, lastSubS = 0, 0
				}
				ss.longMap[d] = lastSubL
				ss.shortMap[d] = lastSubS
				ss.shMap[d] = pt.SafeHavenPct
				ss.bhMap[d] = pt.BuyHoldEquity
				if pt.LevBuyHoldEquity > 0 {
					ss.lbhMap[d] = pt.LevBuyHoldEquity
				} else {
					ss.lbhMap[d] = pt.BuyHoldEquity
				}
				ss.dayMs[d] = pt.TimeMs
			}
			for _, tr := range res.Trades {
				tr.SleeveLabel = sp.Label
				allTrades = append(allTrades, tr)
			}
			for _, ssItem := range res.SymbolSeries {
				addSeries(ssItem)
			}
			ss.active = len(res.Equity) >= 2
			ss.totRetPct = res.Summary.TotalReturnPct
			ss.annPct = res.Summary.AnnualizedReturnPct
			ss.ddPct = res.Summary.MaxDrawdownPct
			ss.uwBars = res.Summary.MaxUnderwaterBars
			ss.uwDays = res.Summary.MaxUnderwaterDays
			ss.calmar = res.Summary.CalmarRatio
			ss.trades = len(res.Trades)
			if len(res.Trades) > 0 {
				wCnt := 0
				for _, tr := range res.Trades {
					if tr.ReturnPct > 0 {
						wCnt++
					}
				}
				ss.winRate = round4(float64(wCnt) / float64(len(res.Trades)))
			}
			ss.bhRetPct = res.Summary.BuyHoldReturnPct
			ss.bhDDPct = res.Summary.BuyHoldMaxDDPct
			if len(subCfg.Legs) > 0 && subCfg.Legs[0].Params.LongLeverage > 0 {
				ss.lev = subCfg.Legs[0].Params.LongLeverage
			}
		} else if sp.SingleLeg != nil {
			sl := sp.SingleLeg
			b := barsByID[strings.ToUpper(strings.TrimSpace(sl.InstrumentID))]
			if len(b) < 220 {
				// Late-listed asset (e.g. BTCUSDT during <2016 Train): smoothly skip!
				sleeves[sIdx] = ss
				continue
			}
			bt, err := RunBacktest(b, sl.Params)
			if err != nil {
				return PortfolioBacktestResult{}, fmt.Errorf("獨立趨勢腿 %s 回測失敗: %w", sp.Label, err)
			}
			wBars := WarmupBars(sl.Params)
			if wBars >= len(bt.Equity)-10 {
				wBars = 0
			}
			for i, pt := range bt.Equity {
				if i < wBars {
					continue
				}
				d := time.UnixMilli(pt.TimeMs).UTC().Format("2006-01-02")
				if ss.startDay == "" {
					ss.startDay = d
				}
				ss.eqMap[d] = pt.Equity
				wPct := math.Abs(pt.WeightPct)
				if wPct == 0 && pt.Position != 0 {
					wPct = 100.0
				}
				ss.invMap[d] = math.Min(100.0, wPct)
				ss.openInvMap[d] = effectiveOpenWeightPct(pt)
				if pt.Position < 0 {
					ss.shortMap[d] = math.Min(100.0, wPct)
				} else if pt.Position > 0 {
					ss.longMap[d] = math.Min(100.0, wPct)
				}
				ss.shMap[d] = 0
				ss.dayMs[d] = pt.TimeMs
			}
			sym := sl.SymbolLabel
			if sym == "" {
				sym = sl.InstrumentID
			}
			addSeries(buildPortfolioSymbolSeries(b, sym, sym, sl.Params.LongLeverage, 0, 0))
			allTrades = appendBacktestTrades(allTrades, bt, sym, sp.Label, sp.Label, sl.Params)
			ss.active = len(ss.eqMap) >= 2
			ss.totRetPct = bt.Summary.TotalReturnPct
			ss.annPct = bt.Summary.AnnualizedReturnPct
			ss.ddPct = bt.Summary.MaxDrawdownPct
			ss.uwBars = bt.Summary.MaxUnderwaterBars
			ss.uwDays = bt.Summary.MaxUnderwaterDays
			ss.calmar = bt.Summary.CalmarRatio
			ss.winRate = bt.Summary.WinRate
			ss.trades = bt.Summary.TradeCount
			ss.bhRetPct = bt.Summary.BuyHoldReturnPct
			ss.bhDDPct = bt.Summary.BuyHoldMaxDDPct
			ss.lev = sl.Params.LongLeverage
		}
		sleeves[sIdx] = ss
	}

	if !sleeves[0].active {
		return PortfolioBacktestResult{}, fmt.Errorf("核心主子組合無有效淨值資料")
	}

	// Anchor calendar strictly to core Sleeve 0 trading days (weekdays; crypto weekends roll cleanly into Monday)
	days := make([]string, 0, len(sleeves[0].dayMs))
	for d := range sleeves[0].dayMs {
		days = append(days, d)
	}
	sort.Strings(days)
	if len(days) < 2 {
		return PortfolioBacktestResult{}, fmt.Errorf("有效交易日不足")
	}

	// Optional safe-haven basket for SingleLeg idle cash
	idleMode := strings.TrimSpace(cfg.IdleCashMode)
	cashSym := strings.TrimSpace(cfg.SafeHavenCashSymbol)
	useSafeHaven := (idleMode == IdleCashModeSafeHavenTop1 || idleMode == IdleCashModeSafeHavenEW || idleMode == IdleCashModeSafeHavenTop2InvVol) &&
		len(safeHavenBars) > 0 && (len(cfg.SafeHavenSymbols) > 0 || cashSym != "")
	var shSignals map[string]map[string]safeHavenDayState
	var cashSignals map[string]safeHavenDayState
	if useSafeHaven {
		trendMA := cfg.SafeHavenTrendMA
		if trendMA == 0 {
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

	// Target weight normalization helper across currently live sleeves
	computeTargetW := func(live []bool) []float64 {
		w := make([]float64, nSleeves)
		sw := 0.0
		for s := 0; s < nSleeves; s++ {
			if live[s] && sleeves[s].targetW > 0 {
				w[s] = sleeves[s].targetW
				sw += w[s]
			}
		}
		if sw > 0 {
			for s := range w {
				w[s] /= sw
			}
		}
		return w
	}

	rebalMode := strings.TrimSpace(cfg.RebalanceMode)
	if rebalMode == "" {
		rebalMode = RebalanceQuarterly
	}
	shouldRebalDate := func(prevD, curD string) bool {
		if len(prevD) < 10 || len(curD) < 10 {
			return false
		}
		switch rebalMode {
		case RebalanceMonthly:
			return prevD[:7] != curD[:7]
		case RebalanceYearly:
			return prevD[:4] != curD[:4]
		case RebalanceNone:
			return false
		default: // quarterly
			pm := prevD[5:7]
			cm := curD[5:7]
			if pm == cm && prevD[:4] == curD[:4] {
				return false
			}
			pq := (int(pm[0]-'0')*10 + int(pm[1]-'0') - 1) / 3
			cq := (int(cm[0]-'0')*10 + int(cm[1]-'0') - 1) / 3
			return pq != cq || prevD[:4] != curD[:4]
		}
	}

	prevEq := make([]float64, nSleeves)
	inited := make([]bool, nSleeves)
	live := make([]bool, nSleeves)
	lastInv := make([]float64, nSleeves)
	for s := 0; s < nSleeves; s++ {
		if sleeves[s].active && sleeves[s].startDay <= days[0] {
			if px, ok := sleeves[s].eqMap[days[0]]; ok && px > 0 {
				prevEq[s] = px
				inited[s] = true
				live[s] = true
				lastInv[s] = sleeves[s].invMap[days[0]]
			}
		}
	}
	curW := computeTargetW(live)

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
	allocTimeline := make([]PortfolioAllocPoint, 0, len(days)/5+8)
	regimeEvents := make([]PortfolioRegimeEvent, 0, 128)
	prevRegime := ""
	prevEvtScale := 1.0

	// Dynamic sleeve allocation state (enabled when ModelAllocLookback > 0)
	dynLB := cfg.ModelAllocLookback
	dynEvery := cfg.ModelAllocEvery
	if dynEvery <= 0 {
		dynEvery = 5
	}
	dynPower := cfg.ModelAllocPower
	if dynPower <= 0 {
		dynPower = 2.0
	}
	dynMom := cfg.ModelAllocMomPower
	if dynMom < 0 {
		dynMom = 0
	}
	dynEps := cfg.ModelAllocEps
	if dynEps <= 0 {
		dynEps = 0.03
	}
	dynCap := cfg.ModelAllocMaxSlotW
	if dynCap <= 0 {
		dynCap = 0.65
	}
	sleeveHist := make([][]float64, nSleeves)
	for s := 0; s < nSleeves; s++ {
		sleeveHist[s] = make([]float64, 0, len(days))
	}
	shEqCurve := make([]float64, len(days))
	shEqCurve[0] = 1.0
	shPeak, shMaxDD := 1.0, 0.0

	curve := make([]PortfolioEquityPoint, len(days))
	total := 1.0
	peak, maxDD := 1.0, 0.0
	bhPeak, bhMaxDD := 1.0, 0.0
	lbhPeak, lbhMaxDD := 1.0, 0.0
	rebalCount := 0
	bhBase := sleeves[0].bhMap[days[0]]
	if bhBase <= 0 {
		bhBase = 1.0
	}
	lbhBase := sleeves[0].lbhMap[days[0]]
	if lbhBase <= 0 {
		lbhBase = 1.0
	}

	var prevSH safeHavenResolved
	for i, d := range days {
		var curSH safeHavenResolved
		if useSafeHaven && i > 0 {
			curSH = resolveSafeHavenDayDetail(d, idleMode, cfg.SafeHavenSymbols, cashSym, shSignals, cashSignals)
		}
		shRet := curSH.ret
		shActive := curSH.active

		// Detect newly onboarded sleeve (strictly causal: enters at close of its first live bar, earns return from next bar)
		newOnboard := false
		var onboardedLabels []string
		sRet := make([]float64, nSleeves)
		invPct := 0.0
		shPct := 0.0
		for s := 0; s < nSleeves; s++ {
			if !sleeves[s].active {
				continue
			}
			px, ok := sleeves[s].eqMap[d]
			if ok && px > 0 {
				if !inited[s] {
					prevEq[s] = px
					inited[s] = true
					live[s] = true
					newOnboard = true
					onboardedLabels = append(onboardedLabels, sleeves[s].label)
				} else if prevEq[s] > 0 {
					r := px/prevEq[s] - 1.0
					// For SingleLeg sleeves, idle cash earns open-rebalanced safe-haven return minus switching fee
					if cfg.Sleeves[s].SingleLeg != nil && useSafeHaven && (curSH.active != "" || prevSH.active != "") {
						priorIdle := 1.0 - math.Min(100.0, math.Max(0.0, lastInv[s]))/100.0
						openInv := lastInv[s]
						if ov, ok2 := sleeves[s].openInvMap[d]; ok2 {
							openInv = ov
						}
						openIdle := 1.0 - math.Min(100.0, math.Max(0.0, openInv))/100.0
						if priorIdle > 0 || openIdle > 0 {
							r += calcSafeHavenSlotReturn(d, priorIdle, openIdle, prevSH, curSH, shSignals, cashSym, cashSignals, cfg.RebalanceFeeRate)
							if curSH.active != "" && openIdle > 0 {
								shPct += curW[s] * openIdle * 100.0
							}
						}
					} else {
						shPct += curW[s] * sleeves[s].shMap[d]
					}
					sRet[s] = r
					prevEq[s] = px
				}
				lastInv[s] = sleeves[s].invMap[d]
			}
			invPct += curW[s] * lastInv[s]
		}
		if useSafeHaven && i > 0 {
			prevSH = curSH
		}

		fee := 0.0
		if i > 0 {
			shEqCurve[i] = shEqCurve[i-1] * math.Max(0.0001, 1.0+shRet)
			if shEqCurve[i] > shPeak {
				shPeak = shEqCurve[i]
			}
			if sd := (shEqCurve[i] - shPeak) / shPeak * 100.0; sd < shMaxDD {
				shMaxDD = sd
			}
			for s := 0; s < nSleeves; s++ {
				if live[s] {
					sleeveHist[s] = append(sleeveHist[s], sRet[s])
				}
			}

			// Causal 10d Fast Downside-Vol portfolio scaling
			const portDnLB = 10
			if portTargetVol > 0 && i >= portDnLB+2 {
				sv := 0.0
				for j := i - portDnLB; j < i; j++ {
					if unscaledRets[j] < 0 {
						sv += unscaledRets[j] * unscaledRets[j]
					}
				}
				pDnVol := math.Max(5.0, math.Sqrt((sv/float64(portDnLB))*252.0)*100.0)
				desired := math.Min(portMaxLev, math.Max(0.35, portTargetVol/pDnVol))
				if math.Abs(desired-curScale) >= 0.08 {
					fee += math.Abs(desired-curScale) * cfg.RebalanceFeeRate
					curScale = desired
				}
			}

			pr := 0.0
			for s := 0; s < nSleeves; s++ {
				pr += curW[s] * sRet[s]
			}
			unscaledRets[i] = pr
			borrowCost := 0.0
			if curScale > 1.0 {
				borrowCost = (curScale - 1.0) * marginDailyCost
			}
			total *= math.Max(0.0001, 1.0+curScale*pr-borrowCost-fee)

			// Drift curW
			sw := 0.0
			for s := 0; s < nSleeves; s++ {
				curW[s] *= math.Max(0.0001, 1.0+sRet[s])
				sw += curW[s]
			}
			if sw > 0 {
				for s := 0; s < nSleeves; s++ {
					curW[s] /= sw
				}
			}

			// Rebalance: dynamic sleeve allocation (if dynLB > 0) or scheduled target-weight rebalance
			if dynLB > 0 && (newOnboard || (i >= 20 && (i-1)%dynEvery == 0)) {
				tw := make([]float64, nSleeves)
				sumTW := 0.0
				for s := 0; s < nSleeves; s++ {
					if !live[s] || sleeves[s].targetW <= 0 {
						continue
					}
					arr := sleeveHist[s]
					if len(arr) < 15 {
						tw[s] = sleeves[s].targetW
						sumTW += tw[s]
						continue
					}
					st := len(arr) - dynLB
					if st < 0 {
						st = 0
					}
					winLen := len(arr) - st
					sumNeg2 := 0.0
					cumM := 1.0
					for j := st; j < len(arr); j++ {
						if arr[j] < 0 {
							sumNeg2 += arr[j] * arr[j]
						}
						cumM *= math.Max(0.01, 1.0+arr[j])
					}
					dv := math.Sqrt((sumNeg2/float64(winLen))*252.0) + dynEps
					annR := math.Pow(cumM, 252.0/float64(winLen)) - 1.0
					momBoost := 1.0 + dynMom*math.Max(0.0, annR)
					if annR < -0.15 {
						momBoost *= 0.5
					}
					tw[s] = sleeves[s].targetW * momBoost / math.Pow(dv, dynPower)
					sumTW += tw[s]
				}
				if sumTW > 0 {
					for iter := 0; iter < 6; iter++ {
						sw := 0.0
						for s := range tw {
							sw += tw[s]
						}
						if sw <= 0 {
							break
						}
						over := false
						for s := range tw {
							tw[s] /= sw
							if tw[s] > dynCap {
								tw[s] = dynCap
								over = true
							}
						}
						if !over {
							break
						}
					}
					sw := 0.0
					for s := range tw {
						sw += tw[s]
					}
					if sw > 0 {
						for s := range tw {
							tw[s] /= sw
						}
					}
					turn := 0.0
					for s := 0; s < nSleeves; s++ {
						turn += math.Abs(tw[s] - curW[s])
					}
					if turn > 0.01 {
						total *= math.Max(0.0001, 1.0-(turn*0.5)*cfg.RebalanceFeeRate)
						copy(curW, tw)
						rebalCount++
					}
				}
			} else if newOnboard || shouldRebalDate(days[i-1], d) {
				tw := computeTargetW(live)
				turn := 0.0
				for s := 0; s < nSleeves; s++ {
					turn += math.Abs(tw[s] - curW[s])
				}
				if turn > 0.005 {
					total *= math.Max(0.0001, 1.0-(turn*0.5)*cfg.RebalanceFeeRate)
					copy(curW, tw)
					rebalCount++
				}
			}
		}

		if total > peak {
			peak = total
		}
		dd := (total - peak) / peak * 100.0
		if dd < maxDD {
			maxDD = dd
		}
		bh := sleeves[0].bhMap[d] / bhBase
		if bh <= 0 {
			bh = 1.0
		}
		if bh > bhPeak {
			bhPeak = bh
		}
		if bd := (bh - bhPeak) / bhPeak * 100.0; bd < bhMaxDD {
			bhMaxDD = bd
		}
		lbh := sleeves[0].lbhMap[d] / lbhBase
		if lbh <= 0 {
			lbh = bh
		}
		if lbh > lbhPeak {
			lbhPeak = lbh
		}
		if lbd := (lbh - lbhPeak) / lbhPeak * 100.0; lbd < lbhMaxDD {
			lbhMaxDD = lbd
		}

		longPct, shortPct := 0.0, 0.0
		buckets := make(map[string]float64, nSleeves+1)
		for s := 0; s < nSleeves; s++ {
			if !live[s] || curW[s] <= 0 {
				continue
			}
			slL := sleeves[s].longMap[d]
			slS := sleeves[s].shortMap[d]
			longPct += curW[s] * slL
			shortPct += curW[s] * slS
			activePart := curW[s] * math.Min(100.0, slL+slS)
			if activePart > 0.1 {
				buckets[sleeves[s].label] = activePart
			}
		}
		if shPct > 0.5 {
			buckets["避險資產"] = math.Min(100.0, shPct)
		}
		if tot := longPct + shortPct + shPct; tot > 100.0 {
			ratio := 100.0 / tot
			longPct *= ratio
			shortPct *= ratio
			shPct *= ratio
			for bk := range buckets {
				buckets[bk] *= ratio
			}
		}
		cashPct := math.Max(0, 100.0-longPct-shortPct-shPct)
		dayRegime := classifyPortfolioRegime(longPct, shortPct, shPct)
		scaleChanged := math.Abs(curScale-prevEvtScale) >= 0.25
		regimeChanged := prevRegime != "" && dayRegime != prevRegime

		if newOnboard && len(onboardedLabels) > 0 {
			regimeEvents = append(regimeEvents, PortfolioRegimeEvent{
				TimeMs:       sleeves[0].dayMs[d],
				FromRegime:   prevRegime,
				ToRegime:     dayRegime,
				Scale:        round2(curScale),
				InvestedPct:  round2(longPct + shortPct),
				SafeHaven:    shActive,
				SafeHavenPct: round2(math.Min(100.0, shPct)),
				Reason:       fmt.Sprintf("跨資產子組合暖機完成動態進場：%s", strings.Join(onboardedLabels, "、")),
				TopHoldings:  formatTopBuckets(buckets, 3),
			})
		}
		if prevRegime == "" {
			prevRegime = dayRegime
			prevEvtScale = curScale
		} else if regimeChanged || scaleChanged {
			reason := describeRegimeTransition(prevRegime, dayRegime, longPct, shortPct, shPct, prevEvtScale, curScale, shActive)
			if reason != "" {
				regimeEvents = append(regimeEvents, PortfolioRegimeEvent{
					TimeMs:       sleeves[0].dayMs[d],
					FromRegime:   prevRegime,
					ToRegime:     dayRegime,
					Scale:        round2(curScale),
					InvestedPct:  round2(longPct + shortPct),
					SafeHaven:    shActive,
					SafeHavenPct: round2(math.Min(100.0, shPct)),
					Reason:       reason,
					TopHoldings:  formatTopBuckets(buckets, 3),
				})
			}
			prevRegime = dayRegime
			prevEvtScale = curScale
		}
		// Record EVERY trading day for exact daily zoom & signal alignment
		cleanB := make(map[string]float64, len(buckets))
		for bk, bv := range buckets {
			cleanB[bk] = round2(bv)
		}
		allocTimeline = append(allocTimeline, PortfolioAllocPoint{
			TimeMs:        sleeves[0].dayMs[d],
			Regime:        dayRegime,
			Scale:         round2(curScale),
			LongPct:       round2(longPct),
			ShortPct:      round2(shortPct),
			SafeHavenPct:  round2(math.Min(100.0, shPct)),
			CashPct:       round2(cashPct),
			BucketWeights: cleanB,
		})

		curve[i] = PortfolioEquityPoint{
			TimeMs:           sleeves[0].dayMs[d],
			Equity:           round4(total),
			BuyHoldEquity:    round4(bh),
			LevBuyHoldEquity: round4(lbh),
			DrawdownPct:      round2(dd),
			InvestedPct:      round2(math.Min(160.0, invPct*curScale)),
			SafeHavenPct:     round2(math.Min(100.0, shPct)),
			SafeHavenActive:  shActive,
			Scale:            round2(curScale),
			Regime:           dayRegime,
		}
	}

	// Slice to EvalStartMs if requested (e.g. 2016~now Blind Test)
	if cfg.EvalStartMs > 0 && len(curve) > 2 {
		cut := -1
		for i, pt := range curve {
			if pt.TimeMs >= cfg.EvalStartMs {
				cut = i
				break
			}
		}
		if cut > 0 && cut < len(curve)-1 {
			baseEq := curve[cut].Equity
			baseBH := curve[cut].BuyHoldEquity
			baseLBH := curve[cut].LevBuyHoldEquity
			if baseEq <= 0 {
				baseEq = 1
			}
			if baseBH <= 0 {
				baseBH = 1
			}
			if baseLBH <= 0 {
				baseLBH = 1
			}
			sliced := make([]PortfolioEquityPoint, len(curve)-cut)
			peak, maxDD = 1.0, 0.0
			bhPeak, bhMaxDD = 1.0, 0.0
			lbhPeak, lbhMaxDD = 1.0, 0.0
			for j := range sliced {
				pt := curve[cut+j]
				e := pt.Equity / baseEq
				b := pt.BuyHoldEquity / baseBH
				lb := pt.LevBuyHoldEquity / baseLBH
				if e > peak {
					peak = e
				}
				dd := (e - peak) / peak * 100.0
				if dd < maxDD {
					maxDD = dd
				}
				if b > bhPeak {
					bhPeak = b
				}
				if bd := (b - bhPeak) / bhPeak * 100.0; bd < bhMaxDD {
					bhMaxDD = bd
				}
				if lb > lbhPeak {
					lbhPeak = lb
				}
				if lbd := (lb - lbhPeak) / lbhPeak * 100.0; lbd < lbhMaxDD {
					lbhMaxDD = lbd
				}
				pt.Equity = round4(e)
				pt.BuyHoldEquity = round4(b)
				pt.LevBuyHoldEquity = round4(lb)
				pt.DrawdownPct = round2(dd)
				sliced[j] = pt
			}
			curve = sliced
		}
	}

	// Build PortfolioSummary + Yearly + LegResults
	nC := len(curve)
	finalEq := curve[nC-1].Equity
	finalBH := curve[nC-1].BuyHoldEquity
	finalLBH := curve[nC-1].LevBuyHoldEquity
	years := math.Max(0.05, float64(curve[nC-1].TimeMs-curve[0].TimeMs)/(365.25*24*3600*1000))
	annPct := (math.Pow(math.Max(1e-9, finalEq), 1.0/years) - 1.0) * 100.0
	bhAnnPct := (math.Pow(math.Max(1e-9, finalBH), 1.0/years) - 1.0) * 100.0
	lbhAnnPct := (math.Pow(math.Max(1e-9, finalLBH), 1.0/years) - 1.0) * 100.0
	calmar := 0.0
	if absDD := math.Abs(maxDD); absDD >= 0.01 {
		calmar = annPct / absDD
	}

	// Yearly stats & underwater
	yrEnd := make(map[int]int, 64)
	for i, pt := range curve {
		yrEnd[time.UnixMilli(pt.TimeMs).UTC().Year()] = i
	}
	yrList := make([]int, 0, len(yrEnd))
	for y := range yrEnd {
		yrList = append(yrList, y)
	}
	sort.Ints(yrList)
	winY, totY := 0, 0
	worstAlpha := 0.0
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
		totY++
		if sr > 0 {
			winY++
		}
		if totY == 1 || alpha < worstAlpha {
			worstAlpha = alpha
		}
		yearlyStats = append(yearlyStats, PortfolioYearlyStat{
			Year:                yrList[idx],
			StrategyReturnPct:   round2(sr),
			BuyHoldReturnPct:    round2(br),
			LevBuyHoldReturnPct: round2(lbr),
			ExcessReturnPct:     round2(alpha),
		})
	}
	winRate := 0.0
	if totY > 0 {
		winRate = round2(float64(winY) / float64(totY) * 100.0)
	}

	pTimes := make([]int64, nC)
	pEqs := make([]float64, nC)
	shSum, shDays := 0.0, 0
	for i, pt := range curve {
		pTimes[i] = pt.TimeMs
		pEqs[i] = pt.Equity
		shSum += pt.SafeHavenPct
		if pt.SafeHavenPct > 0.1 {
			shDays++
		}
	}
	uwBars, uwDays, uwStart, uwEnd, uwOngoing := computeMaxUnderwater(pTimes, pEqs)

	legResults := make([]PortfolioLegResult, 0, nSleeves+1)
	for _, ss := range sleeves {
		legResults = append(legResults, PortfolioLegResult{
			SymbolLabel:         ss.label,
			WeightPct:           round2(ss.targetW),
			LongLeverage:        ss.lev,
			TotalReturnPct:      ss.totRetPct,
			AnnualizedReturnPct: ss.annPct,
			MaxDrawdownPct:      ss.ddPct,
			MaxUnderwaterBars:   ss.uwBars,
			MaxUnderwaterDays:   ss.uwDays,
			CalmarRatio:         ss.calmar,
			WinRate:             ss.winRate,
			TradeCount:          ss.trades,
			BuyHoldReturnPct:    ss.bhRetPct,
			BuyHoldMaxDDPct:     ss.bhDDPct,
		})
	}
	if useSafeHaven && len(shEqCurve) == len(days) && shSum/float64(nC) > 0.5 {
		shFinal := shEqCurve[len(shEqCurve)-1]
		shYrs := math.Max(0.05, float64(sleeves[0].dayMs[days[len(days)-1]]-sleeves[0].dayMs[days[0]])/(365.25*24*3600*1000))
		shAnn := (math.Pow(math.Max(1e-9, shFinal), 1.0/shYrs) - 1.0) * 100.0
		shCal := 0.0
		if math.Abs(shMaxDD) >= 0.01 {
			shCal = shAnn / math.Abs(shMaxDD)
		}
		shTimes := make([]int64, len(days))
		for i, d := range days {
			shTimes[i] = sleeves[0].dayMs[d]
		}
		shUWB, shUWD, _, _, _ := computeMaxUnderwater(shTimes, shEqCurve)
		shLabel := fmt.Sprintf("避險資產（閒置停泊：%s）", strings.Join(cfg.SafeHavenSymbols, "/"))
		legResults = append(legResults, PortfolioLegResult{
			SymbolLabel:         shLabel,
			WeightPct:           round2(shSum / float64(nC)),
			LongLeverage:        1.0,
			TotalReturnPct:      round2((shFinal - 1.0) * 100.0),
			AnnualizedReturnPct: round2(shAnn),
			MaxDrawdownPct:      round2(shMaxDD),
			MaxUnderwaterBars:   shUWB,
			MaxUnderwaterDays:   shUWD,
			CalmarRatio:         round2(shCal),
		})
	}

	if useSafeHaven && len(curve) > 0 {
		symbolSeries, allTrades = appendSafeHavenSeriesAndTrades(
			symbolSeries, allTrades, curve, safeHavenBars, cfg.SafeHavenSymbols, cashSym, curve[0].TimeMs, curve[len(curve)-1].TimeMs,
		)
	}
	allTrades = finalizePortfolioTrades(allTrades, cfg.EvalStartMs)
	allocTimeline, regimeEvents = sliceAllocAndEvents(allocTimeline, regimeEvents, cfg.EvalStartMs)

	return PortfolioBacktestResult{
		Config: cfg,
		Summary: PortfolioSummary{
			TotalReturnPct:          round2((finalEq - 1.0) * 100.0),
			AnnualizedReturnPct:     round2(annPct),
			MaxDrawdownPct:          round2(maxDD),
			MaxUnderwaterBars:       uwBars,
			MaxUnderwaterDays:       uwDays,
			MaxUnderwaterStartMs:    uwStart,
			MaxUnderwaterEndMs:      uwEnd,
			MaxUnderwaterOngoing:    uwOngoing,
			CalmarRatio:             round2(calmar),
			BuyHoldReturnPct:        round2((finalBH - 1.0) * 100.0),
			BuyHoldAnnualizedPct:    round2(bhAnnPct),
			BuyHoldMaxDDPct:         round2(bhMaxDD),
			LevBuyHoldReturnPct:     round2((finalLBH - 1.0) * 100.0),
			LevBuyHoldAnnualizedPct: round2(lbhAnnPct),
			LevBuyHoldMaxDDPct:      round2(lbhMaxDD),
			ExcessReturnPct:         round2((finalEq - finalBH) * 100.0),
			RebalanceCount:          rebalCount,
			WinYears:                winY,
			TotalYears:              totY,
			YearlyWinRatePct:        winRate,
			WorstYearAlphaPct:       round2(worstAlpha),
			SafeHavenAvgPct:         round2(shSum / float64(nC)),
			SafeHavenDaysPct:        round2(float64(shDays) / float64(nC) * 100.0),
			StartTimeMs:             curve[0].TimeMs,
			EndTimeMs:               curve[nC-1].TimeMs,
			TradingDays:             nC,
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
