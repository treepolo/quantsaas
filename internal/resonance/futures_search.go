package resonance

import (
	"context"
	"fmt"
	"math"
	"math/rand"
	"runtime"
	"sort"
	"sync"

	"quantsaas/internal/parameterresearch"
)

// FuturesTrainDataset 代表一個經過物理時間截斷的期貨訓練市場資料。
// 注意：所有序列皆必須嚴格只包含 <= TrainCutoffMs 的訓練期 K 線。
type FuturesTrainDataset struct {
	InstrumentID string
	Label        string
	Spec         FuturesContractSpec
	Bars         []FuturesBar
	Warmup       int
	BaseConv     []float64
	ConvA        []float64
	ConvB        []float64
	ConvC        []float64
	StdBars      []Bar
	Lead         []USLeadSignal
}

// FuturesSearchSpec 期貨專區公開透明參數搜尋設定（全部參數軸上下界與固定／停用狀態可由前端指定）。
type FuturesSearchSpec struct {
	ContractType       string             `json:"contract_type"`
	ExecMode           string             `json:"exec_mode"`
	InitialCapital     float64            `json:"initial_capital"`
	ModelMode          string             `json:"model_mode"` // "single" | "tri_regime_v1" | "quad_futures_v2" | "quad_futures" | "tri_engine"
	ModelID            uint               `json:"model_id,omitempty"`
	TriRegimeModelIDs  [3]uint            `json:"tri_regime_model_ids,omitempty"`
	MRBoost            float64            `json:"mr_boost,omitempty"`
	UseMR3             bool               `json:"use_mr3,omitempty"`
	TrainCutoffMs      int64              `json:"train_cutoff_ms"`
	Trials             int                `json:"trials"`
	Seed               int64              `json:"seed"`
	TopN               int                `json:"top_n"`
	TraceMode          string             `json:"trace_mode"`
	Objective          string             `json:"objective"` // "calmar" | "total_return" | "annualized_return"
	MaxDDLimitPct      float64            `json:"max_dd_limit_pct"`
	RequireOptionB     bool               `json:"require_option_b"`
	MinTrades          int                `json:"min_trades"`
	UseUSLead          bool               `json:"use_us_lead"`
	TargetVolRange     *FloatRange        `json:"target_vol_range,omitempty"`
	MaxLongLevRange    *FloatRange        `json:"max_long_lev_range,omitempty"`
	MaxShortLevRange   *FloatRange        `json:"max_short_lev_range,omitempty"`
	DDGovFloorRange    *FloatRange        `json:"dd_gov_floor_range,omitempty"`
	PyramidMultRange   *FloatRange        `json:"pyramid_mult_range,omitempty"`
	RebalDeadbandRange *FloatRange        `json:"rebal_deadband_range,omitempty"`
	DnVolBrakeRange    *FloatRange        `json:"dn_vol_brake_range,omitempty"`
	IntradayATRRange   *FloatRange        `json:"intraday_atr_range,omitempty"`
	BearOverrideModes  []int              `json:"bear_override_modes,omitempty"`
	WBearBRange        *FloatRange        `json:"w_bear_b_range,omitempty"`
	WChopShortRange    *FloatRange        `json:"w_chop_short_range,omitempty"`
	ERChopMaxRange     *FloatRange        `json:"er_chop_max_range,omitempty"`
	BearVolRatioRange  *FloatRange        `json:"bear_vol_ratio_range,omitempty"`
	FixedAxes          map[string]float64 `json:"fixed_axes,omitempty"`
	DisabledAxes       map[string]bool    `json:"disabled_axes,omitempty"`
}

// FuturesSearchCandidate 單一候選期貨參數配置及其訓練期／事後揭露成績。
type FuturesSearchCandidate struct {
	Rank         int                    `json:"rank"`
	Score        float64                `json:"score"`
	Qualified    bool                   `json:"qualified"`
	RejectReason string                 `json:"reject_reason,omitempty"`
	ModelMode    string                 `json:"model_mode"`
	Sizing       FuturesSizingParams    `json:"sizing"`
	TriRegime    *TriRegimeBlendParams  `json:"tri_regime,omitempty"`
	Train        FuturesBacktestSummary `json:"train"`
	Splits       *FuturesSplitSummaries `json:"splits,omitempty"`
}

// FuturesSearchOutput 期貨搜尋完整結果、白箱稽核、格點覆蓋、探索樣本與追蹤日誌。
type FuturesSearchOutput struct {
	Results      []FuturesSearchCandidate `json:"results"`
	Audit        SearchAuditSummary       `json:"audit"`
	GridCoverage []SearchGridAxis         `json:"grid_coverage"`
	Observations []SearchObservation      `json:"observations"`
	Trace        []SearchTraceEvent       `json:"trace"`
}

func fsRangeOrDefault(r *FloatRange, defMin, defMax, defStep float64) FloatRange {
	if r == nil {
		return FloatRange{Min: defMin, Max: defMax, Step: defStep}
	}
	lo, hi, st := r.Min, r.Max, r.Step
	if hi < lo {
		lo, hi = hi, lo
	}
	if st <= 0 {
		st = defStep
	}
	return FloatRange{Min: lo, Max: hi, Step: st, AllowZero: r.AllowZero}
}

func fsQuantize(u float64, r FloatRange) float64 {
	if r.Max <= 0 && r.Min <= 0 {
		return 0
	}
	if r.AllowZero && u < 0.20 {
		return 0
	}
	adj := u
	if r.AllowZero {
		adj = (u - 0.20) / 0.80
	}
	if adj < 0 {
		adj = 0
	}
	if adj > 1 {
		adj = 1
	}
	steps := int(math.Floor((r.Max-r.Min)/math.Max(1e-6, r.Step)+1e-9)) + 1
	if steps <= 1 {
		return math.Round(r.Min*1000) / 1000
	}
	idx := int(math.Floor(adj * float64(steps)))
	if idx >= steps {
		idx = steps - 1
	}
	return math.Round((r.Min+float64(idx)*r.Step)*1000) / 1000
}

type fsGenome struct {
	sizing    FuturesSizingParams
	triRegime *TriRegimeBlendParams
}

func fsAxisState(spec FuturesSearchSpec, key string, r FloatRange) string {
	if spec.DisabledAxes[key] {
		return "disabled"
	}
	if _, fixed := spec.FixedAxes[key]; fixed {
		return "fixed"
	}
	if r.Max <= 0 && r.Min <= 0 {
		return "disabled"
	}
	if math.Abs(r.Max-r.Min) < 1e-9 && !r.AllowZero {
		return "fixed"
	}
	return "evolving"
}

// RunFuturesSearch 在嚴格物理截斷後的訓練期貨資料集上執行 Sobol 初搜＋精英微調演化，並完整記錄稽核與淘汰原因。
func RunFuturesSearch(
	ctx context.Context,
	datasets []FuturesTrainDataset,
	spec FuturesSearchSpec,
	progress func(done, total int),
) (*FuturesSearchOutput, error) {
	if len(datasets) == 0 {
		return nil, fmt.Errorf("期貨參數搜尋：未提供訓練市場資料")
	}
	if spec.Trials <= 0 {
		spec.Trials = 1000
	}
	if spec.Trials > 20000 {
		spec.Trials = 20000
	}
	if spec.TopN <= 0 {
		spec.TopN = 15
	}
	if spec.Seed == 0 {
		spec.Seed = 20260401
	}
	if spec.MinTrades <= 0 {
		spec.MinTrades = 8
	}

	tvR := fsRangeOrDefault(spec.TargetVolRange, 18, 55, 2.5)
	maxLR := fsRangeOrDefault(spec.MaxLongLevRange, 1.5, 4.5, 0.25)
	maxSR := fsRangeOrDefault(spec.MaxShortLevRange, 1.0, 3.0, 0.25)
	ddGovR := fsRangeOrDefault(spec.DDGovFloorRange, 0, 70, 5)
	pyrR := fsRangeOrDefault(spec.PyramidMultRange, 0, 6, 1)
	dbR := fsRangeOrDefault(spec.RebalDeadbandRange, 0.15, 0.15, 0.05)
	dnvR := fsRangeOrDefault(spec.DnVolBrakeRange, 45, 45, 5)
	atrR := fsRangeOrDefault(spec.IntradayATRRange, 0, 0, 0.5)

	wBearR := fsRangeOrDefault(spec.WBearBRange, 0.50, 1.00, 0.05)
	wChopR := fsRangeOrDefault(spec.WChopShortRange, 0.40, 1.00, 0.05)
	erChopR := fsRangeOrDefault(spec.ERChopMaxRange, 0.20, 0.38, 0.02)
	bvrR := fsRangeOrDefault(spec.BearVolRatioRange, 1.05, 1.45, 0.05)

	bearModes := spec.BearOverrideModes
	if len(bearModes) == 0 {
		bearModes = []int{0, 1, 2}
	}
	isTriRegime := spec.ModelMode == "tri_regime_v1"

	applyAxes := func(sz FuturesSizingParams, tr *TriRegimeBlendParams) (FuturesSizingParams, *TriRegimeBlendParams) {
		if v, ok := spec.FixedAxes["target_vol_pct"]; ok {
			sz.TargetVolPct = v
		}
		if spec.DisabledAxes["target_vol_pct"] {
			sz.TargetVolPct = 20
		}
		if v, ok := spec.FixedAxes["max_long_lev"]; ok {
			sz.MaxLongLev = v
		}
		if v, ok := spec.FixedAxes["max_short_lev"]; ok {
			sz.MaxShortLev = v
		}
		if spec.DisabledAxes["max_short_lev"] {
			sz.MaxShortLev = 0
		}
		if v, ok := spec.FixedAxes["dd_gov_floor_pct"]; ok {
			sz.DDGovFloorPct = v
		}
		if spec.DisabledAxes["dd_gov_floor_pct"] {
			sz.DDGovFloorPct = 0
		}
		if v, ok := spec.FixedAxes["pyramid_mult"]; ok {
			sz.PyramidMult = v
		}
		if spec.DisabledAxes["pyramid_mult"] {
			sz.PyramidMult = 0
		}
		if v, ok := spec.FixedAxes["rebal_deadband"]; ok {
			sz.RebalDeadband = v
		}
		if v, ok := spec.FixedAxes["dn_vol_brake_pct"]; ok {
			sz.DnVolBrakePct = v
		}
		if spec.DisabledAxes["dn_vol_brake_pct"] {
			sz.DnVolBrakePct = 0
			sz.DnVolBrakeLB = 0
		}
		if v, ok := spec.FixedAxes["intraday_trail_atr_mult"]; ok {
			sz.IntradayTrailATRMult = v
		}
		if spec.DisabledAxes["intraday_trail_atr_mult"] {
			sz.IntradayTrailATRMult = 0
		}
		if tr != nil {
			if v, ok := spec.FixedAxes["w_bear_b"]; ok {
				tr.WBearB = v
			}
			if v, ok := spec.FixedAxes["w_chop_short"]; ok {
				tr.WChopShort = v
			}
			if v, ok := spec.FixedAxes["er_chop_max"]; ok {
				tr.ERChopMax = v
			}
			if v, ok := spec.FixedAxes["bear_vol_ratio"]; ok {
				tr.BearVolRatio = v
			}
		}
		return sz, tr
	}

	// 準備 Sobol + 隨機候補
	const sobolDims = 13
	rng := rand.New(rand.NewSource(spec.Seed))
	shifts := make([]float64, sobolDims)
	for d := 0; d < sobolDims; d++ {
		shifts[d] = rng.Float64()
	}

	sampleAt := func(idx int, isSobol bool) fsGenome {
		u := make([]float64, sobolDims)
		if isSobol {
			pt, err := parameterresearch.SobolPoint(uint64(idx+1), sobolDims)
			if err == nil && len(pt) == sobolDims {
				for d := 0; d < sobolDims; d++ {
					val := pt[d] + shifts[d]
					u[d] = val - math.Floor(val)
				}
			} else {
				for d := 0; d < sobolDims; d++ {
					u[d] = rng.Float64()
				}
			}
		} else {
			for d := 0; d < sobolDims; d++ {
				u[d] = rng.Float64()
			}
		}
		sz := FuturesSizingParams{
			VolLookback:          20,
			TargetVolPct:         fsQuantize(u[0], tvR),
			MaxLongLev:           fsQuantize(u[1], maxLR),
			MaxShortLev:          fsQuantize(u[2], maxSR),
			ShortLevScale:        0.75,
			PyramidMult:          fsQuantize(u[3], pyrR),
			RebalDeadband:        fsQuantize(u[4], dbR),
			DnVolBrakeLB:         10,
			DnVolBrakePct:        fsQuantize(u[5], dnvR),
			MinConviction:        0.10,
			DDGovFloorPct:        fsQuantize(u[6], ddGovR),
			DDGovPower:           1.5,
			IntradayTrailATRMult: fsQuantize(u[7], atrR),
			UseUSLead:            spec.UseUSLead,
			USLeadBoost:          0.25,
			USCrashCutPct:        2.5,
		}
		if sz.TargetVolPct <= 0 {
			sz.TargetVolPct = 20
		}
		if sz.MaxLongLev <= 0 {
			sz.MaxLongLev = 2.0
		}
		var tr *TriRegimeBlendParams
		if isTriRegime {
			def := DefaultTriRegimeBlendParams()
			bmIdx := int(math.Floor(u[8] * float64(len(bearModes))))
			if bmIdx >= len(bearModes) {
				bmIdx = len(bearModes) - 1
			}
			def.BearOverrideMode = bearModes[bmIdx]
			def.WBearB = fsQuantize(u[9], wBearR)
			def.WChopShort = fsQuantize(u[10], wChopR)
			def.ERChopMax = fsQuantize(u[11], erChopR)
			def.BearVolRatio = fsQuantize(u[12], bvrR)
			tr = &def
		}
		sz, tr = applyAxes(sz, tr)
		return fsGenome{sizing: sz, triRegime: tr}
	}

	scoreSummary := func(s FuturesBacktestSummary) float64 {
		switch spec.Objective {
		case ObjectiveTotalReturn:
			return s.TotalReturnPct
		case ObjectiveAnnualizedReturn:
			return s.AnnualizedReturnPct
		default:
			return s.CalmarRatio
		}
	}

	collectors := []*GridAxisCollector{
		NewGridAxisCollector("target_vol_pct", "目標波動率 %", fsAxisState(spec, "target_vol_pct", tvR), tvR.Min, tvR.Max, tvR.Step, spec.FixedAxes["target_vol_pct"], 12),
		NewGridAxisCollector("max_long_lev", "做多槓桿上限", fsAxisState(spec, "max_long_lev", maxLR), maxLR.Min, maxLR.Max, maxLR.Step, spec.FixedAxes["max_long_lev"], 12),
		NewGridAxisCollector("max_short_lev", "做空槓桿上限", fsAxisState(spec, "max_short_lev", maxSR), maxSR.Min, maxSR.Max, maxSR.Step, spec.FixedAxes["max_short_lev"], 12),
		NewGridAxisCollector("dd_gov_floor_pct", "回撤降載底線 %", fsAxisState(spec, "dd_gov_floor_pct", ddGovR), ddGovR.Min, ddGovR.Max, ddGovR.Step, spec.FixedAxes["dd_gov_floor_pct"], 12),
		NewGridAxisCollector("pyramid_mult", "浮盈加碼係數", fsAxisState(spec, "pyramid_mult", pyrR), pyrR.Min, pyrR.Max, pyrR.Step, spec.FixedAxes["pyramid_mult"], 10),
		NewGridAxisCollector("intraday_trail_atr_mult", "盤中ATR停損倍數", fsAxisState(spec, "intraday_trail_atr_mult", atrR), atrR.Min, atrR.Max, atrR.Step, spec.FixedAxes["intraday_trail_atr_mult"], 10),
	}

	rejectCounts := map[string]int{
		"qualified":   0,
		"option_b":    0,
		"max_dd":      0,
		"min_trades":  0,
		"eval_failed": 0,
	}

	var firstBarTs int64
	var totalTrainBars int64
	markets := make([]SearchMarketAudit, 0, len(datasets))
	for _, ds := range datasets {
		totalTrainBars += int64(len(ds.Bars))
		var trStart, trEnd int64
		if len(ds.Bars) > 0 {
			trStart = ds.Bars[0].TimeMs
			trEnd = ds.Bars[len(ds.Bars)-1].TimeMs
			if trEnd > firstBarTs {
				firstBarTs = trEnd
			}
		}
		markets = append(markets, SearchMarketAudit{
			Label:               ds.Label,
			InstrumentID:        ds.InstrumentID,
			TrainStartMs:        trStart,
			TrainEndMs:          trEnd,
			TrainBars:           len(ds.Bars),
			BlindLoadedInSearch: false,
		})
	}

	traceList := []SearchTraceEvent{
		{
			ID: 1, Level: "summary", TimeMs: firstBarTs, Source: "futures_guard", Scope: "truncate",
			Message: fmt.Sprintf("期貨引擎已載入 %d 個訓練市場並嚴格物理截斷於訓練邊界前", len(datasets)),
			Fields: map[string]any{
				"contract": spec.ContractType, "exec": spec.ExecMode, "model_mode": spec.ModelMode,
				"train_cutoff_ms": spec.TrainCutoffMs, "seed": spec.Seed, "blind_loaded_in_search": false,
			},
		},
	}

	evalOne := func(g fsGenome) (FuturesSearchCandidate, bool) {
		var sumScore, minScore float64
		minScore = math.Inf(1)
		var avgTrain FuturesBacktestSummary
		allPassOptionB := true
		allPassDD := true
		allPassTrades := true
		n := float64(len(datasets))

		for i, ds := range datasets {
			conv := ds.BaseConv
			if isTriRegime && g.triRegime != nil {
				conv, _ = BlendTriRegimeCausal(ds.StdBars, ds.ConvA, ds.ConvB, ds.ConvC, nil, nil, nil, *g.triRegime)
			}
			bt, err := RunFuturesFromConvictionWithLead(ds.Bars, ds.Spec, conv, ds.Lead, g.sizing, ds.Warmup, false)
			if err != nil {
				return FuturesSearchCandidate{}, false
			}
			s := bt.Summary
			if i == 0 {
				avgTrain = s
			} else {
				avgTrain.TotalReturnPct += s.TotalReturnPct
				avgTrain.AnnualizedReturnPct += s.AnnualizedReturnPct
				avgTrain.MaxDrawdownPct += s.MaxDrawdownPct
				avgTrain.CalmarRatio += s.CalmarRatio
				avgTrain.TradeCount += s.TradeCount
				avgTrain.WinRatePct += s.WinRatePct
				avgTrain.AvgFloatLev += s.AvgFloatLev
				if s.PeakFloatLev > avgTrain.PeakFloatLev {
					avgTrain.PeakFloatLev = s.PeakFloatLev
				}
				if s.MinMaintRatio < avgTrain.MinMaintRatio {
					avgTrain.MinMaintRatio = s.MinMaintRatio
				}
				avgTrain.MarginCallDays += s.MarginCallDays
			}
			if s.MarginCallDays > 0 || s.MinMaintRatio < 1.0 || s.BlownUp {
				allPassOptionB = false
			}
			if spec.MaxDDLimitPct > 0 && math.Abs(s.MaxDrawdownPct) > spec.MaxDDLimitPct {
				allPassDD = false
			}
			if s.TradeCount < spec.MinTrades {
				allPassTrades = false
			}
			sc := scoreSummary(s)
			sumScore += sc
			if sc < minScore {
				minScore = sc
			}
		}

		if n > 1 {
			avgTrain.TotalReturnPct = round2(avgTrain.TotalReturnPct / n)
			avgTrain.AnnualizedReturnPct = round2(avgTrain.AnnualizedReturnPct / n)
			avgTrain.MaxDrawdownPct = round2(avgTrain.MaxDrawdownPct / n)
			avgTrain.CalmarRatio = math.Round((avgTrain.CalmarRatio/n)*1000) / 1000
			avgTrain.TradeCount = int(math.Round(float64(avgTrain.TradeCount) / n))
			avgTrain.WinRatePct = round2(avgTrain.WinRatePct / n)
			avgTrain.AvgFloatLev = round2(avgTrain.AvgFloatLev / n)
		}

		meanScore := sumScore / n
		finalScore := meanScore
		if n > 1 {
			finalScore = 0.60*meanScore + 0.40*minScore
		}
		finalScore = math.Round(finalScore*10000) / 10000

		passB := !spec.RequireOptionB || allPassOptionB
		qualified := passB && allPassDD && allPassTrades
		rej := ""
		if !passB {
			rej = "option_b"
		} else if !allPassDD {
			rej = "max_dd"
		} else if !allPassTrades {
			rej = "min_trades"
		}

		return FuturesSearchCandidate{
			Score:        finalScore,
			Qualified:    qualified,
			RejectReason: rej,
			ModelMode:    spec.ModelMode,
			Sizing:       g.sizing,
			TriRegime:    g.triRegime,
			Train:        avgTrain,
		}, true
	}

	sobolCount := spec.Trials * 70 / 100
	if sobolCount < 10 {
		sobolCount = spec.Trials
	}
	genomes := make([]fsGenome, 0, spec.Trials)
	for i := 0; i < sobolCount; i++ {
		genomes = append(genomes, sampleAt(i, true))
	}

	var mu sync.Mutex
	var all []FuturesSearchCandidate
	var obsList []SearchObservation
	done := 0

	workers := runtime.NumCPU()
	if workers > 8 {
		workers = 8
	}
	if workers < 1 {
		workers = 1
	}

	runBatch := func(batch []fsGenome, genIdx int) {
		jobs := make(chan fsGenome)
		var wg sync.WaitGroup
		for w := 0; w < workers; w++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for g := range jobs {
					if ctx.Err() != nil {
						continue
					}
					cand, ok := evalOne(g)
					mu.Lock()
					done++
					idNum := done
					collectors[0].Add(g.sizing.TargetVolPct)
					collectors[1].Add(g.sizing.MaxLongLev)
					collectors[2].Add(g.sizing.MaxShortLev)
					collectors[3].Add(g.sizing.DDGovFloorPct)
					collectors[4].Add(g.sizing.PyramidMult)
					collectors[5].Add(g.sizing.IntradayTrailATRMult)

					if !ok {
						rejectCounts["eval_failed"]++
					} else {
						all = append(all, cand)
						if cand.Qualified {
							rejectCounts["qualified"]++
						} else if cand.RejectReason != "" {
							rejectCounts[cand.RejectReason]++
						}
						obsList = append(obsList, SearchObservation{
							ID: idNum, Generation: genIdx, Qualified: cand.Qualified, RejectReason: cand.RejectReason,
							Score: cand.Score, TrainReturnPct: cand.Train.AnnualizedReturnPct, TrainMaxDDPct: cand.Train.MaxDrawdownPct,
							Params: map[string]float64{
								"target_vol_pct":          g.sizing.TargetVolPct,
								"max_long_lev":            g.sizing.MaxLongLev,
								"max_short_lev":           g.sizing.MaxShortLev,
								"dd_gov_floor_pct":        g.sizing.DDGovFloorPct,
								"pyramid_mult":            g.sizing.PyramidMult,
								"intraday_trail_atr_mult": g.sizing.IntradayTrailATRMult,
							},
						})
						if (spec.TraceMode == "detailed" || spec.TraceMode == "full") && !cand.Qualified && len(traceList) < 350 && idNum%10 == 1 {
							traceList = append(traceList, SearchTraceEvent{
								ID: len(traceList) + 1, Level: "detailed", TimeMs: firstBarTs, Source: cand.RejectReason, Scope: fmt.Sprintf("cand_%04d", idNum),
								Message: fmt.Sprintf("淘汰：%s", futuresRejectLabelCN(cand.RejectReason)),
								Fields: map[string]any{
									"tv": g.sizing.TargetVolPct, "maxL": g.sizing.MaxLongLev, "ddGov": g.sizing.DDGovFloorPct,
									"train_dd": cand.Train.MaxDrawdownPct, "min_mr": cand.Train.MinMaintRatio, "mc_days": cand.Train.MarginCallDays,
								},
							})
						} else if spec.TraceMode == "full" && len(traceList) < 500 && idNum%6 == 1 {
							traceList = append(traceList, SearchTraceEvent{
								ID: len(traceList) + 1, Level: "full", TimeMs: firstBarTs, Source: "futures_eval", Scope: fmt.Sprintf("cand_%04d", idNum),
								Message: fmt.Sprintf("訓練年化 %.2f%% / 回撤 %.2f%% / Cal %.2f / 最低維持 %.2fx", cand.Train.AnnualizedReturnPct, cand.Train.MaxDrawdownPct, cand.Train.CalmarRatio, cand.Train.MinMaintRatio),
								Fields:  map[string]any{"qualified": cand.Qualified, "tv": g.sizing.TargetVolPct, "maxL": g.sizing.MaxLongLev},
							})
						}
					}
					d := done
					mu.Unlock()
					if progress != nil {
						progress(d, spec.Trials)
					}
				}
			}()
		}
		for _, g := range batch {
			jobs <- g
		}
		close(jobs)
		wg.Wait()
	}

	runBatch(genomes, 1)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}

	sortBetter := func(cands []FuturesSearchCandidate) {
		sort.SliceStable(cands, func(i, j int) bool {
			if cands[i].Qualified != cands[j].Qualified {
				return cands[i].Qualified
			}
			return cands[i].Score > cands[j].Score
		})
	}

	// 第二階段：針對前 15 名做局部微調演化（佔 30%）
	refineCount := spec.Trials - len(genomes)
	if refineCount > 0 && len(all) > 0 {
		sortBetter(all)
		elites := all
		if len(elites) > 15 {
			elites = elites[:15]
		}
		jitter := func(v, step, lo, hi float64) float64 {
			if hi <= lo {
				return lo
			}
			delta := (rng.Float64()*2 - 1) * step * 2
			nv := v + delta
			if nv < lo {
				nv = lo
			}
			if nv > hi {
				nv = hi
			}
			return math.Round(nv*1000) / 1000
		}
		refBatch := make([]fsGenome, 0, refineCount)
		for i := 0; i < refineCount; i++ {
			base := elites[rng.Intn(len(elites))]
			sz := base.Sizing
			sz.TargetVolPct = jitter(sz.TargetVolPct, tvR.Step, tvR.Min, tvR.Max)
			sz.MaxLongLev = jitter(sz.MaxLongLev, maxLR.Step, maxLR.Min, maxLR.Max)
			sz.MaxShortLev = jitter(sz.MaxShortLev, maxSR.Step, maxSR.Min, maxSR.Max)
			if ddGovR.Max > 0 {
				sz.DDGovFloorPct = jitter(sz.DDGovFloorPct, ddGovR.Step, ddGovR.Min, ddGovR.Max)
			}
			if pyrR.Max > 0 {
				sz.PyramidMult = jitter(sz.PyramidMult, pyrR.Step, pyrR.Min, pyrR.Max)
			}
			var tr *TriRegimeBlendParams
			if base.TriRegime != nil {
				cp := *base.TriRegime
				cp.WBearB = jitter(cp.WBearB, wBearR.Step, wBearR.Min, wBearR.Max)
				cp.WChopShort = jitter(cp.WChopShort, wChopR.Step, wChopR.Min, wChopR.Max)
				cp.ERChopMax = jitter(cp.ERChopMax, erChopR.Step, erChopR.Min, erChopR.Max)
				cp.BearVolRatio = jitter(cp.BearVolRatio, bvrR.Step, bvrR.Min, bvrR.Max)
				tr = &cp
			}
			sz, tr = applyAxes(sz, tr)
			refBatch = append(refBatch, fsGenome{sizing: sz, triRegime: tr})
		}
		runBatch(refBatch, 2)
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
	}

	sortBetter(all)
	if len(all) == 0 {
		return nil, fmt.Errorf("期貨參數搜尋：沒有任何候選完成回測")
	}
	if len(all) > spec.TopN {
		all = all[:spec.TopN]
	}
	for i := range all {
		all[i].Rank = i + 1
	}

	grid := make([]SearchGridAxis, len(collectors))
	for i, c := range collectors {
		grid[i] = c.Snapshot()
	}

	constraints := []string{
		fmt.Sprintf("訓練區間最低交易筆數 ≥ %d 筆", spec.MinTrades),
		"離散整數口數＋結算日真實換月價差＋期交稅與滑價",
	}
	if spec.RequireOptionB {
		constraints = append(constraints, "Option B 硬鎖：盤中最低維持率 ≥ 1.00 且追繳天數 == 0")
	}
	if spec.MaxDDLimitPct > 0 {
		constraints = append(constraints, fmt.Sprintf("訓練區間最大回撤 ≤ %.1f%%", spec.MaxDDLimitPct))
	}

	traceList = append(traceList, SearchTraceEvent{
		ID: len(traceList) + 1, Level: "summary", TimeMs: firstBarTs, Source: "search_done", Scope: "train_freeze",
		Message: fmt.Sprintf("期貨訓練搜尋凍結：達標 %d / 實測 %d 組", rejectCounts["qualified"], done),
		Fields:  map[string]any{"top_n": len(all), "best_score": all[0].Score, "option_b_rejects": rejectCounts["option_b"]},
	})

	execLabel := "日盤收盤計算訊號 → 隔日日盤 08:45 開盤成交 (next_day_open)"
	if spec.ExecMode == FuturesExecAfterHoursOpen {
		execLabel = "日盤收盤計算訊號 → 當日下午夜盤 15:00 開盤成交 (after_hours_open)"
	}
	formulaText := "Score = 0.60 * Mean(Train_Calmar_i) + 0.40 * Min(Train_Calmar_i)"
	if len(datasets) == 1 {
		formulaText = fmt.Sprintf("SingleMarket_Train_%s (嚴格僅讀取 <= TrainCutoff K線)", spec.Objective)
	}

	audit := SearchAuditSummary{
		AuditHash:           ComputeAuditHash(map[string]any{"seed": spec.Seed, "cutoff": spec.TrainCutoffMs, "trials": spec.Trials, "contract": spec.ContractType, "model": spec.ModelMode}),
		SplitMode:           "cutoff_date",
		TrainCutoffMs:       spec.TrainCutoffMs,
		ExecutionAssumption: execLabel,
		FeeSummary:          "期交稅 0.002% + 手續費與滑價 0.018%~0.028% + 真實換月價差",
		FormulaText:         formulaText,
		HardConstraints:     constraints,
		Seed:                spec.Seed,
		UnitsPerCandidate:   totalTrainBars,
		TotalUnitsPlanned:   int64(spec.Trials) * totalTrainBars,
		ComputedUnits:       int64(done) * totalTrainBars,
		Markets:             markets,
		RejectBreakdown: []RejectReasonStat{
			{Key: "qualified", Label: "達標進入候選池（零追繳且回撤合規）", Count: rejectCounts["qualified"], Tone: "success"},
			{Key: "option_b", Label: "淘汰：盤中觸發保證金追繳 (Option B 違規)", Count: rejectCounts["option_b"], Tone: "error"},
			{Key: "max_dd", Label: "淘汰：訓練期最大回撤超過上限", Count: rejectCounts["max_dd"], Tone: "error"},
			{Key: "min_trades", Label: "淘汰：交易筆數不足", Count: rejectCounts["min_trades"], Tone: "warning"},
			{Key: "eval_failed", Label: "淘汰：資料不足或參數無效", Count: rejectCounts["eval_failed"], Tone: "muted"},
		},
	}

	return &FuturesSearchOutput{
		Results:      all,
		Audit:        audit,
		GridCoverage: grid,
		Observations: DownsampleObservations(obsList, 1200),
		Trace:        TrimTraceEvents(traceList, 500),
	}, nil
}

func futuresRejectLabelCN(r string) string {
	switch r {
	case "option_b":
		return "盤中維持率跌破 1.00 或觸發追繳 (Option B)"
	case "max_dd":
		return "訓練區間最大回撤超標"
	case "min_trades":
		return "交易筆數低於最低門檻"
	default:
		return "資料或參數異常"
	}
}
