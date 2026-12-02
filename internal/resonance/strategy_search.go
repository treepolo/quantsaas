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
	Legs         []PortfolioLegSpec       // 組合成分（參數欄位忽略，由模型池決定）
	Upside       []PortfolioModelPoolItem // 候選「上漲波段」模型（來自模型庫）
	Bear         []PortfolioModelPoolItem // 候選「熊市能賺」模型（來自模型庫）
	HavenSymbols []string                 // 候選避險資產池
	HavenCash    string                   // 短債保底代號（可空）
	RebalFeeRate float64                  // 再平衡單邊費率
	Trials       int                      // 總試驗數
	Seed         int64
	TopN         int
}

// StrategySearchResult 單一候選策略（訓練期績效）。
type StrategySearchResult struct {
	Rank          int                  `json:"rank"`
	UpsideLabel   string               `json:"upside_label"`
	BearLabel     string               `json:"bear_label"`
	Config        PortfolioConfig      `json:"config"`
	Train         PortfolioPeriodStats `json:"train"`
	BaselineTrain PortfolioPeriodStats `json:"baseline_train"` // 只跑上漲模型本身（同避險／再平衡設定）
	CalmarHalfA   float64              `json:"calmar_half_a"`  // 訓練期前半 (~2007)
	CalmarHalfB   float64              `json:"calmar_half_b"`  // 訓練期後半 (2008~2015)
	Score         float64              `json:"score"`
	Qualified     bool                 `json:"qualified"`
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

func ssRandom(r *rand.Rand, nUp, nBear, nHaven int, hasCash bool) ssGenome {
	g := ssGenome{
		up:        r.Intn(nUp),
		bear:      r.Intn(nBear),
		allocMode: ssAllocChoices[r.Intn(len(ssAllocChoices))],
		lookback:  10 + r.Intn(141),
		power:     0.8 + r.Float64()*3.7,
		every:     ssEveryChoices[r.Intn(len(ssEveryChoices))],
		eps:       math.Exp(math.Log(0.005) + r.Float64()*(math.Log(0.35)-math.Log(0.005))),
		logRatio:  math.Log(0.5) + r.Float64()*(math.Log(120)-math.Log(0.5)),
		maxSlotW:  0.25 + r.Float64()*0.40,
		rebal:     ssRebalChoices[r.Intn(len(ssRebalChoices))],
		idle:      ssIdleChoices[r.Intn(len(ssIdleChoices))],
		mask:      1 + r.Intn((1<<uint(nHaven))-1),
		trendMA:   ssTrendChoices[r.Intn(len(ssTrendChoices))],
		momDays:   ssMomChoices[r.Intn(len(ssMomChoices))],
		cashFloor: hasCash && r.Intn(4) != 0,
	}
	return ssNormalize(g, nHaven, hasCash)
}

func ssMutate(r *rand.Rand, g ssGenome, nUp, nBear, nHaven int, hasCash bool) ssGenome {
	m := g
	if r.Float64() < 0.15 {
		m.up = r.Intn(nUp)
	}
	if r.Float64() < 0.15 {
		m.bear = r.Intn(nBear)
	}
	if r.Float64() < 0.2 {
		m.allocMode = ssAllocChoices[r.Intn(len(ssAllocChoices))]
	}
	if r.Float64() < 0.4 {
		m.lookback = int(math.Max(10, math.Min(150, float64(m.lookback)*(0.7+r.Float64()*0.7))))
	}
	if r.Float64() < 0.4 {
		m.power = math.Max(0.5, math.Min(4.0, m.power+(r.Float64()-0.5)*0.8))
	}
	if r.Float64() < 0.25 {
		m.every = ssEveryChoices[r.Intn(len(ssEveryChoices))]
	}
	if r.Float64() < 0.4 {
		m.eps = math.Max(0.005, math.Min(0.40, m.eps*(0.7+r.Float64()*0.7)))
	}
	if r.Float64() < 0.5 {
		m.logRatio = math.Max(math.Log(0.5), math.Min(math.Log(150), m.logRatio+(r.Float64()-0.5)*1.2))
	}
	if r.Float64() < 0.3 {
		m.maxSlotW = math.Max(0.25, math.Min(0.65, m.maxSlotW+(r.Float64()-0.5)*0.15))
	}
	if r.Float64() < 0.2 {
		m.rebal = ssRebalChoices[r.Intn(len(ssRebalChoices))]
	}
	if r.Float64() < 0.2 {
		m.idle = ssIdleChoices[r.Intn(len(ssIdleChoices))]
	}
	if r.Float64() < 0.25 {
		m.mask = 1 + r.Intn((1<<uint(nHaven))-1)
	}
	if r.Float64() < 0.2 {
		m.trendMA = ssTrendChoices[r.Intn(len(ssTrendChoices))]
	}
	if r.Float64() < 0.2 {
		m.momDays = ssMomChoices[r.Intn(len(ssMomChoices))]
	}
	if hasCash && r.Float64() < 0.1 {
		m.cashFloor = !m.cashFloor
	}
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

// RunStrategySearch 以隨機初搜 + 兩輪局部精煉，在訓練期搜尋「上漲模型 × 熊市模型」的最佳切換參數。
func RunStrategySearch(
	ctx context.Context,
	legBars [][]Bar,
	haven map[string][]Bar,
	spec StrategySearchSpec,
	progress func(done, total int),
) ([]StrategySearchResult, error) {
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
	nHaven := len(spec.HavenSymbols)
	if nHaven == 0 {
		return nil, fmt.Errorf("策略搜尋：避險資產池不可為空")
	}
	if nHaven > 8 {
		spec.HavenSymbols = spec.HavenSymbols[:8]
		nHaven = 8
	}
	hasCash := strings.TrimSpace(spec.HavenCash) != ""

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

	var baseMu sync.Mutex
	baseCache := map[string]PortfolioPeriodStats{}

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

		_, _, calA, okA := windowCalmar(res.Equity, 0, strategyHalfSplitMs)
		_, _, calB, okB := windowCalmar(res.Equity, strategyHalfSplitMs, 0)
		score := 0.5 * train.CalmarRatio
		if okA && okB {
			score = 0.5*train.CalmarRatio + 0.5*math.Min(calA, calB)
		}
		qualified := base.AnnualizedReturnPct > 0 &&
			train.AnnualizedReturnPct >= 0.9*base.AnnualizedReturnPct &&
			train.CalmarRatio > base.CalmarRatio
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
		}, true
	}

	r := rand.New(rand.NewSource(spec.Seed + 20260202))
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
	runBatch := func(genomes []ssGenome) {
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
					if ok {
						all = append(all, scored{g, out})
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
	for _, rd := range rounds {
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
				g = ssRandom(r, len(spec.Upside), len(spec.Bear), nHaven, hasCash)
			} else {
				g = ssMutate(r, elites[r.Intn(len(elites))].g, len(spec.Upside), len(spec.Bear), nHaven, hasCash)
			}
			k := g.key()
			if seen[k] {
				continue
			}
			seen[k] = true
			batch = append(batch, g)
		}
		runBatch(batch)
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}

	// 取前 N 名（同一「模型對 + 切換參數」已去重）
	top := topOf(spec.TopN)
	out := make([]StrategySearchResult, 0, len(top))
	for i, s := range top {
		s.r.Rank = i + 1
		out = append(out, s.r)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("策略搜尋：沒有任何候選成功完成回測")
	}
	return out, nil
}
