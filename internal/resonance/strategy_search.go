package resonance

import (
	"context"
	"fmt"
	"math"
	"math/rand"
	"runtime"
	"sort"
	"strings"
	"sync"
)

// StrategySearchSpec 策略層參數搜尋設定。
// 嚴格紀律：呼叫端只能傳入「訓練集（<2016）」截斷後的 K 線；本引擎只用訓練期績效排序，
// 測驗集數字一律在搜尋結束後才由服務層另行計算，絕不參與挑選。
type StrategySearchSpec struct {
	Legs            []PortfolioLegSpec       // 組合成分（參數欄位忽略，由模型池決定）
	Upside          []PortfolioModelPoolItem // 候選「上漲波段」模型（來自模型庫）
	Bear            []PortfolioModelPoolItem // 候選「熊市能賺」模型（來自模型庫）
	HavenSymbols    []string                 // 候選避險資產池
	HavenCash       string                   // 短債保底代號（可空）
	RebalFeeRate    float64                  // 再平衡單邊費率
	Trials          int                      // 總試驗數
	Seed            int64
	TopN            int
	TrainCutoffMs   int64              `json:"train_cutoff_ms,omitempty"`
	AllocModes      []string           `json:"alloc_modes,omitempty"`
	LookbackRange   *IntRange          `json:"lookback_range,omitempty"`
	PowerRange      *FloatRange        `json:"power_range,omitempty"`
	EveryChoices    []int              `json:"every_choices,omitempty"`
	EpsRange        *FloatRange        `json:"eps_range,omitempty"`
	PriorRatioRange *FloatRange        `json:"prior_ratio_range,omitempty"`
	MaxSlotWRange   *FloatRange        `json:"max_slot_w_range,omitempty"`
	RebalModes      []string           `json:"rebal_modes,omitempty"`
	IdleModes       []string           `json:"idle_modes,omitempty"`
	TrendMAChoices  []int              `json:"trend_ma_choices,omitempty"`
	MomDaysChoices  []int              `json:"mom_days_choices,omitempty"`
	MaxDDLimitPct   float64            `json:"max_dd_limit_pct,omitempty"`
	FixedAxes       map[string]float64 `json:"fixed_axes,omitempty"`
	DisabledAxes    map[string]bool    `json:"disabled_axes,omitempty"`
	TraceMode       string             `json:"trace_mode,omitempty"`
}

// StrategySearchOutput 包含排序後的 Top 策略與完整白箱稽核／覆蓋／追蹤產出。
type StrategySearchOutput struct {
	Results      []StrategySearchResult `json:"results"`
	Audit        SearchAuditSummary     `json:"audit"`
	GridCoverage []SearchGridAxis       `json:"grid_coverage"`
	Observations []SearchObservation    `json:"observations"`
	Trace        []SearchTraceEvent     `json:"trace"`
}

// StrategySearchResult 單一候選策略（訓練期績效）。
type StrategySearchResult struct {
	Rank          int                  `json:"rank"`
	UpsideLabel   string               `json:"upside_label"`
	BearLabel     string               `json:"bear_label"`
	Config        PortfolioConfig      `json:"config"`
	Train         PortfolioPeriodStats `json:"train"`
	BaselineTrain PortfolioPeriodStats `json:"baseline_train"` // 只跑上漲模型本身（同避險／再平衡設定）
	CalmarHalfA   float64              `json:"calmar_half_a"`  // 訓練期前半
	CalmarHalfB   float64              `json:"calmar_half_b"`  // 訓練期後半
	Score         float64              `json:"score"`
	Qualified     bool                 `json:"qualified"`
	RejectReason  string               `json:"reject_reason,omitempty"`
}

type ssGenome struct {
	up, bear  int
	allocMode string
	lookback  int
	power     float64
	every     int
	eps       float64
	logRatio  float64
	maxSlotW  float64
	rebal     string
	idle      string
	mask      int
	trendMA   int
	momDays   int
	cashFloor bool
}

func (g ssGenome) key() string {
	return fmt.Sprintf("%d|%d|%s|%d|%.2f|%d|%.3f|%.2f|%.2f|%s|%s|%d|%d|%d|%v",
		g.up, g.bear, g.allocMode, g.lookback, g.power, g.every, g.eps, g.logRatio, g.maxSlotW, g.rebal, g.idle, g.mask, g.trendMA, g.momDays, g.cashFloor)
}

var (
	ssAllocChoices = []string{ModelAllocActiveGlobalInvDnVol, ModelAllocNormGlobalInvDnVol, ModelAllocGlobalInvDnVol, ModelAllocInvDnVol, ModelAllocActiveDnVol}
	ssEveryChoices = []int{1, 2, 3, 5, 10, 21}
	ssRebalChoices = []string{RebalanceQuarterly, RebalanceMonthly, RebalanceYearly}
	ssIdleChoices  = []string{IdleCashModeCash, IdleCashModeSafeHavenTop1, IdleCashModeSafeHavenEW, IdleCashModeSafeHavenTop2InvVol}
	ssTrendChoices = []int{0, 50, 100, 150, 200}
	ssMomChoices   = []int{21, 42, 63, 126}
)

func ssNormalize(g ssGenome, nHaven int, hasCash bool) ssGenome {
	if g.idle == IdleCashModeCash {
		g.mask, g.trendMA, g.momDays, g.cashFloor = 0, 0, 0, false
	} else {
		full := (1 << uint(nHaven)) - 1
		if g.mask <= 0 || g.mask > full {
			g.mask = full
		}
		if !hasCash {
			g.cashFloor = false
		}
	}
	return g
}

func ssBoundsFromSpec(spec StrategySearchSpec) (allocChoices []string, lbMin, lbMax int, powMin, powMax float64, everyChoices []int, epsMin, epsMax, prMin, prMax, swMin, swMax float64, rebalChoices, idleChoices []string, trendChoices, momChoices []int) {
	allocChoices = ssAllocChoices
	if len(spec.AllocModes) > 0 {
		allocChoices = spec.AllocModes
	}
	lbMin, lbMax = 10, 150
	if spec.LookbackRange != nil {
		lbMin, lbMax = spec.LookbackRange.Min, spec.LookbackRange.Max
	}
	if lbMax < lbMin {
		lbMin, lbMax = lbMax, lbMin
	}
	if lbMin < 5 {
		lbMin = 5
	}
	powMin, powMax = 0.8, 4.5
	if spec.PowerRange != nil {
		powMin, powMax = spec.PowerRange.Min, spec.PowerRange.Max
	}
	if powMax < powMin {
		powMin, powMax = powMax, powMin
	}
	everyChoices = ssEveryChoices
	if len(spec.EveryChoices) > 0 {
		everyChoices = spec.EveryChoices
	}
	epsMin, epsMax = 0.005, 0.35
	if spec.EpsRange != nil {
		epsMin, epsMax = spec.EpsRange.Min, spec.EpsRange.Max
	}
	if epsMax < epsMin {
		epsMin, epsMax = epsMax, epsMin
	}
	if epsMin <= 0 {
		epsMin = 0.001
	}
	prMin, prMax = 0.5, 120.0
	if spec.PriorRatioRange != nil {
		prMin, prMax = spec.PriorRatioRange.Min, spec.PriorRatioRange.Max
	}
	if prMax < prMin {
		prMin, prMax = prMax, prMin
	}
	if prMin <= 0 {
		prMin = 0.5
	}
	swMin, swMax = 0.25, 0.65
	if spec.MaxSlotWRange != nil {
		swMin, swMax = spec.MaxSlotWRange.Min, spec.MaxSlotWRange.Max
	}
	if swMax < swMin {
		swMin, swMax = swMax, swMin
	}
	rebalChoices = ssRebalChoices
	if len(spec.RebalModes) > 0 {
		rebalChoices = spec.RebalModes
	}
	idleChoices = ssIdleChoices
	if len(spec.IdleModes) > 0 {
		idleChoices = spec.IdleModes
	}
	trendChoices = ssTrendChoices
	if len(spec.TrendMAChoices) > 0 {
		trendChoices = spec.TrendMAChoices
	}
	momChoices = ssMomChoices
	if len(spec.MomDaysChoices) > 0 {
		momChoices = spec.MomDaysChoices
	}
	return
}

func ssApplyFixedAndDisabled(g ssGenome, spec StrategySearchSpec) ssGenome {
	if v, ok := spec.FixedAxes["lookback"]; ok && v >= 5 {
		g.lookback = int(math.Round(v))
	}
	if v, ok := spec.FixedAxes["power"]; ok && v > 0 {
		g.power = v
	}
	if v, ok := spec.FixedAxes["every"]; ok && v >= 1 {
		g.every = int(math.Round(v))
	}
	if v, ok := spec.FixedAxes["eps"]; ok && v >= 0 {
		g.eps = v
	}
	if spec.DisabledAxes["eps"] {
		g.eps = 0
	}
	if v, ok := spec.FixedAxes["prior_ratio"]; ok && v > 0 {
		g.logRatio = math.Log(v)
	}
	if v, ok := spec.FixedAxes["max_slot_w"]; ok && v > 0 {
		g.maxSlotW = v
	}
	return g
}

func ssRandom(r *rand.Rand, spec StrategySearchSpec, nUp, nBear, nHaven int, hasCash bool) ssGenome {
	allocChoices, lbMin, lbMax, powMin, powMax, everyChoices, epsMin, epsMax, prMin, prMax, swMin, swMax, rebalChoices, idleChoices, trendChoices, momChoices := ssBoundsFromSpec(spec)
	g := ssGenome{
		up:        r.Intn(nUp),
		bear:      r.Intn(nBear),
		allocMode: allocChoices[r.Intn(len(allocChoices))],
		lookback:  lbMin + r.Intn(maxInt(1, lbMax-lbMin+1)),
		power:     powMin + r.Float64()*(powMax-powMin),
		every:     everyChoices[r.Intn(len(everyChoices))],
		eps:       math.Exp(math.Log(epsMin) + r.Float64()*(math.Log(epsMax)-math.Log(epsMin))),
		logRatio:  math.Log(prMin) + r.Float64()*(math.Log(prMax)-math.Log(prMin)),
		maxSlotW:  swMin + r.Float64()*(swMax-swMin),
		rebal:     rebalChoices[r.Intn(len(rebalChoices))],
		idle:      idleChoices[r.Intn(len(idleChoices))],
		mask:      1 + r.Intn(maxInt(1, (1<<uint(nHaven))-1)),
		trendMA:   trendChoices[r.Intn(len(trendChoices))],
		momDays:   momChoices[r.Intn(len(momChoices))],
		cashFloor: hasCash && r.Intn(4) != 0,
	}
	g = ssApplyFixedAndDisabled(g, spec)
	return ssNormalize(g, nHaven, hasCash)
}

func ssMutate(r *rand.Rand, g ssGenome, spec StrategySearchSpec, nUp, nBear, nHaven int, hasCash bool) ssGenome {
	allocChoices, lbMin, lbMax, powMin, powMax, everyChoices, epsMin, epsMax, prMin, prMax, swMin, swMax, rebalChoices, idleChoices, trendChoices, momChoices := ssBoundsFromSpec(spec)
	m := g
	if r.Float64() < 0.15 {
		m.up = r.Intn(nUp)
	}
	if r.Float64() < 0.15 {
		m.bear = r.Intn(nBear)
	}
	if r.Float64() < 0.2 {
		m.allocMode = allocChoices[r.Intn(len(allocChoices))]
	}
	if r.Float64() < 0.4 {
		m.lookback = int(math.Max(float64(lbMin), math.Min(float64(lbMax), float64(m.lookback)*(0.7+r.Float64()*0.7))))
	}
	if r.Float64() < 0.4 {
		m.power = math.Max(powMin, math.Min(powMax, m.power+(r.Float64()-0.5)*0.8))
	}
	if r.Float64() < 0.25 {
		m.every = everyChoices[r.Intn(len(everyChoices))]
	}
	if r.Float64() < 0.4 {
		m.eps = math.Max(epsMin, math.Min(epsMax, m.eps*(0.7+r.Float64()*0.7)))
	}
	if r.Float64() < 0.5 {
		m.logRatio = math.Max(math.Log(prMin), math.Min(math.Log(prMax), m.logRatio+(r.Float64()-0.5)*1.2))
	}
	if r.Float64() < 0.3 {
		m.maxSlotW = math.Max(swMin, math.Min(swMax, m.maxSlotW+(r.Float64()-0.5)*0.15))
	}
	if r.Float64() < 0.2 {
		m.rebal = rebalChoices[r.Intn(len(rebalChoices))]
	}
	if r.Float64() < 0.2 {
		m.idle = idleChoices[r.Intn(len(idleChoices))]
	}
	if r.Float64() < 0.25 {
		m.mask = 1 + r.Intn(maxInt(1, (1<<uint(nHaven))-1))
	}
	if r.Float64() < 0.2 {
		m.trendMA = trendChoices[r.Intn(len(trendChoices))]
	}
	if r.Float64() < 0.2 {
		m.momDays = momChoices[r.Intn(len(momChoices))]
	}
	if hasCash && r.Float64() < 0.1 {
		m.cashFloor = !m.cashFloor
	}
	m = ssApplyFixedAndDisabled(m, spec)
	return ssNormalize(m, nHaven, hasCash)
}

func ssBuildConfig(spec StrategySearchSpec, g ssGenome) PortfolioConfig {
	up := spec.Upside[g.up]
	bear := spec.Bear[g.bear]
	legs := make([]PortfolioLegSpec, len(spec.Legs))
	copy(legs, spec.Legs)
	for i := range legs {
		legs[i].Params = up.Params
	}
	cfg := PortfolioConfig{
		Legs:               legs,
		RebalanceMode:      g.rebal,
		RebalanceFeeRate:   spec.RebalFeeRate,
		IdleCashMode:       g.idle,
		ModelAllocMode:     g.allocMode,
		ModelPool:          []PortfolioModelPoolItem{{Label: up.Label, PriorWeight: math.Round(math.Exp(g.logRatio)*100) / 100, Params: up.Params}, {Label: bear.Label, PriorWeight: 1.0, Params: bear.Params}},
		ModelAllocLookback: g.lookback,
		ModelAllocPower:    math.Round(g.power*100) / 100,
		ModelAllocEvery:    g.every,
		ModelAllocEps:      math.Round(g.eps*1000) / 1000,
		ModelAllocMaxSlotW: math.Round(g.maxSlotW*100) / 100,
	}
	if g.idle != IdleCashModeCash {
		syms := make([]string, 0, len(spec.HavenSymbols))
		for i, s := range spec.HavenSymbols {
			if g.mask&(1<<uint(i)) != 0 {
				syms = append(syms, s)
			}
		}
		cfg.SafeHavenSymbols = syms
		if g.cashFloor {
			cfg.SafeHavenCashSymbol = spec.HavenCash
		}
		cfg.SafeHavenTrendMA = g.trendMA
		if g.trendMA == 0 {
			cfg.SafeHavenTrendMA = -1 // 引擎語意：<0 = 不套趨勢濾網
		}
		cfg.SafeHavenMomDays = g.momDays
	}
	return cfg
}

// RunStrategySearch 向下相容舊介面，回傳 TopN 排序結果。
func RunStrategySearch(
	ctx context.Context,
	legBars [][]Bar,
	haven map[string][]Bar,
	spec StrategySearchSpec,
	progress func(done, total int),
) ([]StrategySearchResult, error) {
	out, err := RunStrategySearchWithAudit(ctx, legBars, haven, spec, progress)
	if err != nil {
		return nil, err
	}
	return out.Results, nil
}

// RunStrategySearchWithAudit 以白箱參數空間在訓練期搜尋最佳策略切換參數，並產出完整稽核／覆蓋／追蹤產出。
func RunStrategySearchWithAudit(
	ctx context.Context,
	legBars [][]Bar,
	haven map[string][]Bar,
	spec StrategySearchSpec,
	progress func(done, total int),
) (*StrategySearchOutput, error) {
	if len(spec.Legs) == 0 || len(legBars) != len(spec.Legs) {
		return nil, fmt.Errorf("策略搜尋：成分標的與行情數量不符")
	}
	if len(spec.Upside) == 0 || len(spec.Bear) == 0 {
		return nil, fmt.Errorf("策略搜尋：請至少各選一個上漲波段模型與一個熊市模型")
	}
	if spec.Trials < 30 {
		spec.Trials = 30
	}
	if spec.TopN <= 0 {
		spec.TopN = 10
	}
	if spec.Seed == 0 {
		spec.Seed = 20260202
	}
	nHaven := len(spec.HavenSymbols)
	if nHaven == 0 {
		return nil, fmt.Errorf("策略搜尋：避險資產池不可為空")
	}
	if nHaven > 8 {
		spec.HavenSymbols = spec.HavenSymbols[:8]
		nHaven = 8
	}
	hasCash := strings.TrimSpace(spec.HavenCash) != ""

	halfSplitMs := strategyHalfSplitMs
	if len(legBars[0]) > 20 {
		t0 := legBars[0][0].TimeMs
		t1 := legBars[0][len(legBars[0])-1].TimeMs
		if halfSplitMs <= t0 || halfSplitMs >= t1 {
			halfSplitMs = t0 + (t1-t0)/2
		}
	}

	// 預算每個候選模型在每個標的上的單模型回測（因果引擎，結果與搜尋參數無關）
	nLegs := len(spec.Legs)
	precompute := func(items []PortfolioModelPoolItem) ([][]BacktestResult, error) {
		out := make([][]BacktestResult, len(items))
		for mi, it := range items {
			out[mi] = make([]BacktestResult, nLegs)
			for li := 0; li < nLegs; li++ {
				bt, err := RunBacktest(legBars[li], it.Params)
				if err != nil {
					return nil, fmt.Errorf("模型 %s 於 %s 回測失敗: %w", it.Label, spec.Legs[li].SymbolLabel, err)
				}
				out[mi][li] = bt
			}
		}
		return out, nil
	}
	upBT, err := precompute(spec.Upside)
	if err != nil {
		return nil, err
	}
	bearBT, err := precompute(spec.Bear)
	if err != nil {
		return nil, err
	}

	_, lbMin, lbMax, powMin, powMax, _, epsMin, epsMax, prMin, prMax, swMin, swMax, _, _, _, _ := ssBoundsFromSpec(spec)
	axisState := func(key string) string {
		if spec.DisabledAxes[key] {
			return "disabled"
		}
		if _, fixed := spec.FixedAxes[key]; fixed {
			return "fixed"
		}
		return "evolving"
	}
	collectors := []*GridAxisCollector{
		NewGridAxisCollector("lookback", "反下行回看天數", axisState("lookback"), float64(lbMin), float64(lbMax), 5, spec.FixedAxes["lookback"], 12),
		NewGridAxisCollector("power", "反下行次方", axisState("power"), powMin, powMax, 0.25, spec.FixedAxes["power"], 12),
		NewGridAxisCollector("eps", "權重平滑下限", axisState("eps"), epsMin, epsMax, 0.02, spec.FixedAxes["eps"], 12),
		NewGridAxisCollector("prior_ratio", "多頭先驗權重比", axisState("prior_ratio"), prMin, prMax, 5, spec.FixedAxes["prior_ratio"], 12),
		NewGridAxisCollector("max_slot_w", "單模型上限權重", axisState("max_slot_w"), swMin, swMax, 0.05, spec.FixedAxes["max_slot_w"], 10),
	}

	var baseMu sync.Mutex
	baseCache := map[string]PortfolioPeriodStats{}
	rejectCounts := map[string]int{
		"qualified":         0,
		"not_beat_baseline": 0,
		"max_drawdown":      0,
		"eval_failed":       0,
	}
	var obsList []SearchObservation
	var traceList []SearchTraceEvent
	firstBarTs := int64(0)
	if len(legBars[0]) > 0 {
		firstBarTs = legBars[0][len(legBars[0])-1].TimeMs
	}
	cutoffDisp := StrategyTrainEndMs
	if spec.TrainCutoffMs > 0 {
		cutoffDisp = spec.TrainCutoffMs
	}
	traceList = append(traceList, SearchTraceEvent{
		ID: 1, Level: "summary", TimeMs: firstBarTs, Source: "data_guard", Scope: "truncate",
		Message: fmt.Sprintf("策略搜尋僅載入訓練截斷前 K 線（%d 標的 × %d 上漲 × %d 熊市）", nLegs, len(spec.Upside), len(spec.Bear)),
		Fields:  map[string]any{"train_cutoff_ms": cutoffDisp, "seed": spec.Seed, "trials": spec.Trials, "blind_loaded_in_search": false},
	})

	evaluate := func(g ssGenome) (StrategySearchResult, bool) {
		cfg := ssBuildConfig(spec, g)
		pool := make([][]BacktestResult, nLegs)
		for li := 0; li < nLegs; li++ {
			pool[li] = []BacktestResult{upBT[g.up][li], bearBT[g.bear][li]}
		}
		res, err := RunPortfolioBacktestPre(legBars, haven, cfg, &PortfolioPrecomp{PoolBT: pool})
		if err != nil {
			return StrategySearchResult{}, false
		}
		train := PeriodStatsFromResult(res)

		// 基準：只用上漲模型本身（同再平衡／避險設定）
		bkey := fmt.Sprintf("%d|%s|%s|%d|%d|%d|%v", g.up, g.rebal, g.idle, g.mask, g.trendMA, g.momDays, g.cashFloor)
		baseMu.Lock()
		base, ok := baseCache[bkey]
		baseMu.Unlock()
		if !ok {
			bcfg := cfg
			bcfg.ModelAllocMode = ModelAllocSingle
			bcfg.ModelPool = nil
			legsBT := make([]BacktestResult, nLegs)
			for li := 0; li < nLegs; li++ {
				legsBT[li] = upBT[g.up][li]
			}
			bres, berr := RunPortfolioBacktestPre(legBars, haven, bcfg, &PortfolioPrecomp{LegBT: legsBT})
			if berr == nil {
				base = PeriodStatsFromResult(bres)
			}
			baseMu.Lock()
			baseCache[bkey] = base
			baseMu.Unlock()
		}

		_, _, calA, okA := windowCalmar(res.Equity, 0, halfSplitMs)
		_, _, calB, okB := windowCalmar(res.Equity, halfSplitMs, 0)
		score := 0.5 * train.CalmarRatio
		if okA && okB {
			score = 0.5*train.CalmarRatio + 0.5*math.Min(calA, calB)
		}
		beatBase := base.AnnualizedReturnPct > 0 &&
			train.AnnualizedReturnPct >= 0.9*base.AnnualizedReturnPct &&
			train.CalmarRatio > base.CalmarRatio
		ddOK := spec.MaxDDLimitPct <= 0 || math.Abs(train.MaxDrawdownPct) <= spec.MaxDDLimitPct
		qualified := beatBase && ddOK
		rej := ""
		if !ddOK {
			rej = "max_drawdown"
		} else if !beatBase {
			rej = "not_beat_baseline"
		}
		return StrategySearchResult{
			UpsideLabel:   spec.Upside[g.up].Label,
			BearLabel:     spec.Bear[g.bear].Label,
			Config:        cfg,
			Train:         train,
			BaselineTrain: base,
			CalmarHalfA:   round2(calA),
			CalmarHalfB:   round2(calB),
			Score:         round2(score),
			Qualified:     qualified,
			RejectReason:  rej,
		}, true
	}

	r := rand.New(rand.NewSource(spec.Seed))
	seen := map[string]bool{}
	type scored struct {
		g ssGenome
		r StrategySearchResult
	}
	var all []scored
	var allMu sync.Mutex
	done := 0

	workers := runtime.NumCPU()
	if workers > 8 {
		workers = 8
	}
	if workers < 1 {
		workers = 1
	}
	runBatch := func(genomes []ssGenome, genIdx int) {
		jobs := make(chan ssGenome)
		var wg sync.WaitGroup
		for w := 0; w < workers; w++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for g := range jobs {
					if ctx.Err() != nil {
						continue
					}
					out, ok := evaluate(g)
					allMu.Lock()
					done++
					idNum := done
					collectors[0].Add(float64(g.lookback))
					collectors[1].Add(g.power)
					collectors[2].Add(g.eps)
					priorR := math.Exp(g.logRatio)
					collectors[3].Add(priorR)
					collectors[4].Add(g.maxSlotW)

					if ok {
						all = append(all, scored{g, out})
						if out.Qualified {
							rejectCounts["qualified"]++
						} else if out.RejectReason != "" {
							rejectCounts[out.RejectReason]++
						} else {
							rejectCounts["not_beat_baseline"]++
						}
						obsList = append(obsList, SearchObservation{
							ID: idNum, Generation: genIdx, Qualified: out.Qualified, RejectReason: out.RejectReason,
							Score: out.Score, TrainReturnPct: out.Train.AnnualizedReturnPct, TrainMaxDDPct: out.Train.MaxDrawdownPct,
							Params: map[string]float64{
								"lookback":    float64(g.lookback),
								"power":       math.Round(g.power*100) / 100,
								"every":       float64(g.every),
								"eps":         math.Round(g.eps*1000) / 1000,
								"prior_ratio": math.Round(priorR*100) / 100,
								"max_slot_w":  math.Round(g.maxSlotW*100) / 100,
							},
						})
						if (spec.TraceMode == "detailed" || spec.TraceMode == "full") && !out.Qualified && len(traceList) < 350 && idNum%8 == 1 {
							traceList = append(traceList, SearchTraceEvent{
								ID: len(traceList) + 1, Level: "detailed", TimeMs: firstBarTs, Source: "ss_eval", Scope: fmt.Sprintf("trial_%04d", idNum),
								Message: fmt.Sprintf("淘汰：%s", out.RejectReason),
								Fields:  map[string]any{"mode": g.allocMode, "lb": g.lookback, "p": round2(g.power), "train_cal": out.Train.CalmarRatio, "base_cal": out.BaselineTrain.CalmarRatio},
							})
						} else if spec.TraceMode == "full" && len(traceList) < 500 && idNum%5 == 1 {
							traceList = append(traceList, SearchTraceEvent{
								ID: len(traceList) + 1, Level: "full", TimeMs: firstBarTs, Source: "ss_step", Scope: fmt.Sprintf("trial_%04d", idNum),
								Message: fmt.Sprintf("Score=%.2f (前半=%.2f / 後半=%.2f / DD=%.1f%%)", out.Score, out.CalmarHalfA, out.CalmarHalfB, out.Train.MaxDrawdownPct),
								Fields:  map[string]any{"qualified": out.Qualified, "idle": g.idle, "rebal": g.rebal},
							})
						}
					} else {
						rejectCounts["eval_failed"]++
					}
					d := done
					allMu.Unlock()
					if progress != nil {
						progress(d, spec.Trials)
					}
				}
			}()
		}
		for _, g := range genomes {
			jobs <- g
		}
		close(jobs)
		wg.Wait()
	}
	better := func(a, b scored) bool {
		if a.r.Qualified != b.r.Qualified {
			return a.r.Qualified
		}
		return a.r.Score > b.r.Score
	}
	topOf := func(k int) []scored {
		cp := make([]scored, len(all))
		copy(cp, all)
		sort.Slice(cp, func(i, j int) bool { return better(cp[i], cp[j]) })
		if len(cp) > k {
			cp = cp[:k]
		}
		return cp
	}

	rounds := []struct {
		share float64
		elite int
	}{{0.5, 0}, {0.3, 10}, {0.2, 5}}
	for rIdx, rd := range rounds {
		if ctx.Err() != nil {
			break
		}
		n := int(float64(spec.Trials) * rd.share)
		batch := make([]ssGenome, 0, n)
		elites := topOf(rd.elite)
		guard := 0
		for len(batch) < n && guard < n*20 {
			guard++
			var g ssGenome
			if rd.elite == 0 || len(elites) == 0 {
				g = ssRandom(r, spec, len(spec.Upside), len(spec.Bear), nHaven, hasCash)
			} else {
				g = ssMutate(r, elites[r.Intn(len(elites))].g, spec, len(spec.Upside), len(spec.Bear), nHaven, hasCash)
			}
			k := g.key()
			if seen[k] {
				continue
			}
			seen[k] = true
			batch = append(batch, g)
		}
		runBatch(batch, rIdx+1)
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}

	top := topOf(spec.TopN)
	out := make([]StrategySearchResult, 0, len(top))
	for i, s := range top {
		s.r.Rank = i + 1
		out = append(out, s.r)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("策略搜尋：沒有任何候選成功完成回測")
	}

	grid := make([]SearchGridAxis, len(collectors))
	for i, c := range collectors {
		grid[i] = c.Snapshot()
	}

	var totalTrainBars int64
	markets := make([]SearchMarketAudit, 0, nLegs)
	for li, leg := range spec.Legs {
		bars := legBars[li]
		trN := len(bars)
		var trStart, trEnd int64
		if trN > 0 {
			trStart = bars[0].TimeMs
			trEnd = bars[trN-1].TimeMs
		}
		totalTrainBars += int64(trN)
		markets = append(markets, SearchMarketAudit{
			Label:               leg.SymbolLabel,
			InstrumentID:        leg.InstrumentID,
			TrainStartMs:        trStart,
			TrainEndMs:          trEnd,
			TrainBars:           trN,
			BlindLoadedInSearch: false,
		})
	}

	constraints := []string{
		"訓練期年化 ≥ 0.9 × 單用上漲基準且 Calmar > 基準",
		fmt.Sprintf("再平衡單邊費率 %.3f%% 計入淨值", spec.RebalFeeRate*100),
		"避險池訊號一律採 T-1 日收盤、T 日開盤換倉",
	}
	if spec.MaxDDLimitPct > 0 {
		constraints = append(constraints, fmt.Sprintf("訓練期最大回撤 ≤ %.1f%%", spec.MaxDDLimitPct))
	}

	traceList = append(traceList, SearchTraceEvent{
		ID: len(traceList) + 1, Level: "summary", TimeMs: firstBarTs, Source: "search_done", Scope: "train_freeze",
		Message: fmt.Sprintf("訓練搜尋凍結：達標 %d / 實測 %d 組，等待服務層補算盲測揭露", rejectCounts["qualified"], done),
		Fields:  map[string]any{"top_n": len(out), "best_score": out[0].Score},
	})

	audit := SearchAuditSummary{
		AuditHash:           ComputeAuditHash(map[string]any{"seed": spec.Seed, "cutoff": cutoffDisp, "trials": spec.Trials, "markets": markets}),
		SplitMode:           "cutoff_date",
		TrainCutoffMs:       cutoffDisp,
		ExecutionAssumption: "模型每日收盤產生權重與切換訊號 → 次日開盤價調倉執行",
		FeeSummary:          fmt.Sprintf("再平衡單邊費率 %.3f%%", spec.RebalFeeRate*100),
		FormulaText:         "Score = 0.50 * Train_Calmar + 0.50 * min(Calmar_HalfA, Calmar_HalfB)",
		HardConstraints:     constraints,
		Seed:                spec.Seed,
		UnitsPerCandidate:   totalTrainBars,
		TotalUnitsPlanned:   int64(spec.Trials) * totalTrainBars,
		ComputedUnits:       int64(done) * totalTrainBars,
		Markets:             markets,
		RejectBreakdown: []RejectReasonStat{
			{Key: "qualified", Label: "達標進入候選池", Count: rejectCounts["qualified"], Tone: "success"},
			{Key: "not_beat_baseline", Label: "淘汰：未勝過單上漲基準或前半/後半弱於基準", Count: rejectCounts["not_beat_baseline"], Tone: "warning"},
			{Key: "max_drawdown", Label: "淘汰：訓練期最大回撤超標", Count: rejectCounts["max_drawdown"], Tone: "error"},
			{Key: "eval_failed", Label: "淘汰：回測失敗或資料異常", Count: rejectCounts["eval_failed"], Tone: "muted"},
		},
	}

	return &StrategySearchOutput{
		Results:      out,
		Audit:        audit,
		GridCoverage: grid,
		Observations: DownsampleObservations(obsList, 1200),
		Trace:        TrimTraceEvents(traceList, 500),
	}, nil
}
