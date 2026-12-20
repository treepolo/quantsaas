package resonance

import (
	"context"
	"fmt"
	"math"
	"strings"

	resengine "quantsaas/internal/resonance"
	saasstore "quantsaas/internal/saas/store"
)

type EngineResearchAxis struct {
	EngineIndex int       `json:"engine_index"`
	Field       string    `json:"field"`
	Label       string    `json:"label"`
	Values      []float64 `json:"values"`
}

type EngineResearchAnalyzeRequest struct {
	InstrumentID string                    `json:"instrument_id"`
	VersionID    uint                      `json:"version_id"`
	Interval     string                    `json:"interval"`
	StartTimeMs  int64                     `json:"start_time_ms"`
	EndTimeMs    int64                     `json:"end_time_ms"`
	Spec         resengine.MultiEngineSpec `json:"spec"`
	Axis1        *EngineResearchAxis       `json:"axis1,omitempty"`
	Axis2        *EngineResearchAxis       `json:"axis2,omitempty"`
}

type EngineCompareItem struct {
	Key            string  `json:"key"`
	Label          string  `json:"label"`
	Kind           string  `json:"kind"` // "solo" | "fusion" | "buy_hold"
	AnnPct         float64 `json:"ann_pct"`
	MaxDDPct       float64 `json:"max_dd_pct"`
	AvgExposurePct float64 `json:"avg_exposure_pct"`
	TradeCount     int     `json:"trade_count"`
	WinRate        float64 `json:"win_rate"`
	CacheStatus    string  `json:"cache_status"`
	ResumedBars    int     `json:"resumed_bars"`
}

type EngineHeatmapCell struct {
	XIndex    int     `json:"x_index"`
	YIndex    int     `json:"y_index"`
	XLabel    string  `json:"x_label"`
	YLabel    string  `json:"y_label"`
	AnnPct    float64 `json:"ann_pct"`
	MaxDDPct  float64 `json:"max_dd_pct"`
	Exposure  float64 `json:"exposure_pct"`
	BeatsSolo bool    `json:"beats_solo"`
}

type EngineRelayPoint struct {
	TimeMs       int64     `json:"t"`
	FusionEquity float64   `json:"eq"`
	BuyHoldEq    float64   `json:"bh"`
	DrawdownPct  float64   `json:"dd"`
	ActiveMask   int       `json:"mask"` // bitmask of active engines
	ActiveCount  int       `json:"active_count"`
	SoloEquities []float64 `json:"solo_eqs"`
}

type EngineResearchAnalyzeResponse struct {
	InstrumentID      string              `json:"instrument_id"`
	Interval          string              `json:"interval"`
	BarCount          int                 `json:"bar_count"`
	EngineNames       []string            `json:"engine_names"`
	SelectedFusion    string              `json:"selected_fusion"`
	Comparisons       []EngineCompareItem `json:"comparisons"`
	RelayTimeline     []EngineRelayPoint  `json:"relay_timeline"`
	HeatmapXLabels    []string            `json:"heatmap_x_labels"`
	HeatmapYLabels    []string            `json:"heatmap_y_labels"`
	HeatmapCells      []EngineHeatmapCell `json:"heatmap_cells"`
	CrossItems        []FactorCrossItem   `json:"cross_items"`
	CacheHits         int                 `json:"cache_hits"`
	IncrementalResume int                 `json:"incremental_resumes"`
	FullComputes      int                 `json:"full_computes"`
}

type EngineCoverageCell struct {
	InstrumentID string  `json:"instrument_id"`
	Symbol       string  `json:"symbol"`
	PresetID     string  `json:"preset_id"`
	PresetName   string  `json:"preset_name"`
	Status       string  `json:"status"` // "up_to_date" | "needs_resume" | "not_run" | "no_data"
	TotalBars    int     `json:"total_bars"`
	PendingBars  int     `json:"pending_bars"`
	AnnPct       float64 `json:"ann_pct"`
	MaxDDPct     float64 `json:"max_dd_pct"`
	BestSoloAnn  float64 `json:"best_solo_ann_pct"`
	BestSoloMDD  float64 `json:"best_solo_mdd_pct"`
	DeltaAnnPct  float64 `json:"delta_ann_pct"`
	DeltaMDDPct  float64 `json:"delta_mdd_pct"`
}

type EngineCoverageResponse struct {
	GroupID          uint                   `json:"group_id"`
	GroupName        string                 `json:"group_name"`
	TotalCells       int                    `json:"total_cells"`
	CompletedCells   int                    `json:"completed_cells"`
	NeedsResumeCells int                    `json:"needs_resume_cells"`
	CoveragePct      float64                `json:"coverage_pct"`
	Items            []ResearchGroupItemDTO `json:"items"`
	PresetNames      []string               `json:"preset_names"`
	Cells            []EngineCoverageCell   `json:"cells"`
}

type EngineResearchPreset struct {
	ID   string                    `json:"id"`
	Name string                    `json:"name"`
	Spec resengine.MultiEngineSpec `json:"spec"`
}

func defaultCoreMultiEnginePresets() []EngineResearchPreset {
	catPresets := resengine.PresetEngineConfigs()
	out := make([]EngineResearchPreset, 0, len(catPresets))
	for _, p := range catPresets {
		sp := cloneMultiSpec(p.Spec)
		sp.FeeRate = 0
		sp.SlippageRate = 0
		sp.LongLeverage = 1.0
		sp.AnnualDragPct = 0
		if sp.RebalanceDeadbandPct <= 0 {
			sp.RebalanceDeadbandPct = 15
		}
		out = append(out, EngineResearchPreset{
			ID:   p.ID,
			Name: p.Name,
			Spec: sp,
		})
	}
	return out
}

func cloneMultiSpec(spec resengine.MultiEngineSpec) resengine.MultiEngineSpec {
	cp := spec
	cp.Engines = make([]resengine.EngineUnitSpec, len(spec.Engines))
	copy(cp.Engines, spec.Engines)
	return cp
}

func fusionModeLabel(mode resengine.FusionMode) string {
	switch mode {
	case resengine.FusionOR:
		return "OR 聯集"
	case resengine.FusionEqualWeight:
		return "等權分倉"
	case resengine.FusionMajority:
		return "多數決"
	case resengine.FusionAND:
		return "AND 交集"
	default:
		return string(mode)
	}
}

func (s *Service) EngineResearchAnalyze(ctx context.Context, userID uint, req EngineResearchAnalyzeRequest) (*EngineResearchAnalyzeResponse, error) {
	if len(req.Spec.Engines) < 2 {
		return nil, fmt.Errorf("引擎研究至少需要 2 顆獨立引擎")
	}
	iv := strings.TrimSpace(req.Interval)
	if iv == "" {
		iv = "1d"
	}
	req.Interval = iv
	if req.Spec.LongLeverage <= 0 {
		req.Spec.LongLeverage = 1.0
	}
	if req.Spec.RebalanceDeadbandPct <= 0 {
		req.Spec.RebalanceDeadbandPct = 15
	}
	if req.Spec.FeeRate < 0 {
		req.Spec.FeeRate = 0
	}
	if req.Spec.SlippageRate < 0 {
		req.Spec.SlippageRate = 0
	}

	bars, err := s.loadMultiEngineBars(ctx, userID, req.InstrumentID, req.VersionID, iv, req.StartTimeMs, req.EndTimeMs)
	if err != nil {
		return nil, err
	}
	if len(bars) < 30 {
		return nil, fmt.Errorf("資料筆數不足（%d 根），無法執行引擎研究", len(bars))
	}

	resp := &EngineResearchAnalyzeResponse{
		InstrumentID:   req.InstrumentID,
		Interval:       iv,
		BarCount:       len(bars),
		EngineNames:    make([]string, 0, len(req.Spec.Engines)),
		SelectedFusion: string(req.Spec.FusionMode),
	}

	trackCache := func(status string) {
		switch status {
		case "cache_hit":
			resp.CacheHits++
		case "incremental_resume":
			resp.IncrementalResume++
		default:
			resp.FullComputes++
		}
	}

	// 1. Solo engine runs
	soloOutputs := make([]resengine.MultiEngineResult, len(req.Spec.Engines))
	bestSoloAnn := -999999.0
	for i, eng := range req.Spec.Engines {
		resp.EngineNames = append(resp.EngineNames, eng.Name)
		soloSpec := cloneMultiSpec(req.Spec)
		soloSpec.FusionMode = resengine.FusionOR
		soloSpec.Engines = []resengine.EngineUnitSpec{eng}
		_, status, resumed, _, out, rErr := s.runOrResumeMultiEngine(
			ctx, userID, req.InstrumentID, req.VersionID, iv, req.StartTimeMs, req.EndTimeMs,
			fmt.Sprintf("Solo: %s", eng.Name), bars, soloSpec, nil,
		)
		if rErr != nil {
			return nil, rErr
		}
		trackCache(status)
		soloOutputs[i] = out
		if out.Summary.AnnualizedReturnPct > bestSoloAnn {
			bestSoloAnn = out.Summary.AnnualizedReturnPct
		}
		resp.Comparisons = append(resp.Comparisons, EngineCompareItem{
			Key:            fmt.Sprintf("solo_%d", i),
			Label:          fmt.Sprintf("單引擎 %d · %s", i+1, eng.Name),
			Kind:           "solo",
			AnnPct:         out.Summary.AnnualizedReturnPct,
			MaxDDPct:       out.Summary.MaxDrawdownPct,
			AvgExposurePct: out.AvgExposurePct,
			TradeCount:     out.Summary.TradeCount,
			WinRate:        out.Summary.WinRate,
			CacheStatus:    status,
			ResumedBars:    resumed,
		})
	}

	// 2. All 4 fusion modes
	fusionModes := []resengine.FusionMode{
		resengine.FusionOR,
		resengine.FusionEqualWeight,
		resengine.FusionMajority,
		resengine.FusionAND,
	}
	var selectedOut resengine.MultiEngineResult
	for _, fm := range fusionModes {
		fSpec := cloneMultiSpec(req.Spec)
		fSpec.FusionMode = fm
		_, status, resumed, _, out, rErr := s.runOrResumeMultiEngine(
			ctx, userID, req.InstrumentID, req.VersionID, iv, req.StartTimeMs, req.EndTimeMs,
			fmt.Sprintf("Fusion: %s", fusionModeLabel(fm)), bars, fSpec, nil,
		)
		if rErr != nil {
			return nil, rErr
		}
		trackCache(status)
		if fm == req.Spec.FusionMode {
			selectedOut = out
		}
		resp.Comparisons = append(resp.Comparisons, EngineCompareItem{
			Key:            "fusion_" + string(fm),
			Label:          fusionModeLabel(fm),
			Kind:           "fusion",
			AnnPct:         out.Summary.AnnualizedReturnPct,
			MaxDDPct:       out.Summary.MaxDrawdownPct,
			AvgExposurePct: out.AvgExposurePct,
			TradeCount:     out.Summary.TradeCount,
			WinRate:        out.Summary.WinRate,
			CacheStatus:    status,
			ResumedBars:    resumed,
		})
	}

	bhAnn, bhDD := computeBuyHoldSummary(bars)
	resp.Comparisons = append(resp.Comparisons, EngineCompareItem{
		Key:            "buy_hold",
		Label:          "買進持有基準",
		Kind:           "buy_hold",
		AnnPct:         bhAnn,
		MaxDDPct:       bhDD,
		AvgExposurePct: 100.0,
	})

	// 3. Relay timeline (downsampled <= 320 points, includes solo equity comparison + engine active bitmask)
	nPts := len(selectedOut.EquityCurve)
	if nPts > 0 {
		step := 1
		if nPts > 320 {
			step = (nPts + 319) / 320
		}
		for i := 0; i < nPts; i += step {
			pt := selectedOut.EquityCurve[i]
			mask := 0
			activeCnt := 0
			solos := make([]float64, len(soloOutputs))
			for j, so := range soloOutputs {
				if i < len(so.EquityCurve) {
					sp := so.EquityCurve[i]
					solos[j] = math.Round(sp.Equity*10000) / 10000
					if sp.WeightPct > 0 || sp.Position != 0 {
						mask |= (1 << uint(j))
						activeCnt++
					}
				}
			}
			resp.RelayTimeline = append(resp.RelayTimeline, EngineRelayPoint{
				TimeMs:       pt.TimeMs,
				FusionEquity: math.Round(pt.Equity*10000) / 10000,
				BuyHoldEq:    math.Round(pt.BuyHoldEquity*10000) / 10000,
				DrawdownPct:  math.Round(pt.DrawdownPct*100) / 100,
				ActiveMask:   mask,
				ActiveCount:  activeCnt,
				SoloEquities: solos,
			})
		}
	}

	// 4. Optional 2D Engine-Pair Parameter Heatmap (bounded <= 64 cells)
	if req.Axis1 != nil && req.Axis2 != nil && len(req.Axis1.Values) > 0 && len(req.Axis2.Values) > 0 {
		xVals := req.Axis1.Values
		yVals := req.Axis2.Values
		if len(xVals) > 8 {
			xVals = xVals[:8]
		}
		if len(yVals) > 8 {
			yVals = yVals[:8]
		}
		for _, xv := range xVals {
			resp.HeatmapXLabels = append(resp.HeatmapXLabels, formatFactorValue(xv))
		}
		for _, yv := range yVals {
			resp.HeatmapYLabels = append(resp.HeatmapYLabels, formatFactorValue(yv))
		}
		for yi, yv := range yVals {
			for xi, xv := range xVals {
				gridSpec := cloneMultiSpec(req.Spec)
				if req.Axis1.EngineIndex >= 0 && req.Axis1.EngineIndex < len(gridSpec.Engines) {
					setEngineFieldValue(&gridSpec.Engines[req.Axis1.EngineIndex], req.Axis1.Field, xv)
				}
				if req.Axis2.EngineIndex >= 0 && req.Axis2.EngineIndex < len(gridSpec.Engines) {
					setEngineFieldValue(&gridSpec.Engines[req.Axis2.EngineIndex], req.Axis2.Field, yv)
				}
				_, status, _, _, out, rErr := s.runOrResumeMultiEngine(
					ctx, userID, req.InstrumentID, req.VersionID, iv, req.StartTimeMs, req.EndTimeMs,
					fmt.Sprintf("Grid %s×%s", formatFactorValue(xv), formatFactorValue(yv)), bars, gridSpec, nil,
				)
				if rErr != nil {
					return nil, rErr
				}
				trackCache(status)
				resp.HeatmapCells = append(resp.HeatmapCells, EngineHeatmapCell{
					XIndex:    xi,
					YIndex:    yi,
					XLabel:    formatFactorValue(xv),
					YLabel:    formatFactorValue(yv),
					AnnPct:    out.Summary.AnnualizedReturnPct,
					MaxDDPct:  out.Summary.MaxDrawdownPct,
					Exposure:  out.AvgExposurePct,
					BeatsSolo: out.Summary.AnnualizedReturnPct > bestSoloAnn,
				})
			}
		}
	}

	// 5. Cross-market & cross-period check
	if cross, cErr := s.FactorCrossCheck(ctx, userID, FactorCrossCheckRequest{
		InstrumentID: req.InstrumentID,
		VersionID:    req.VersionID,
		Interval:     iv,
		Spec:         req.Spec,
	}); cErr == nil && cross != nil {
		resp.CrossItems = cross.Items
	}

	return resp, nil
}

func (s *Service) EngineResearchCoverage(ctx context.Context, userID uint, groupID uint) (*EngineCoverageResponse, error) {
	group, err := s.resolveGroupForCoverage(ctx, userID, groupID)
	if err != nil {
		return nil, err
	}
	presets := defaultCoreMultiEnginePresets()
	resp := &EngineCoverageResponse{
		GroupID:     group.ID,
		GroupName:   group.Name,
		Items:       group.Items,
		PresetNames: make([]string, 0, len(presets)),
		Cells:       make([]EngineCoverageCell, 0, len(group.Items)*len(presets)),
	}
	for _, p := range presets {
		resp.PresetNames = append(resp.PresetNames, p.Name)
	}

	// Batch-collect all spec hashes (fusion + solo engines) for a single DB lookup
	allHashes := make([]string, 0, len(group.Items)*len(presets)*3)
	hashSet := make(map[string]struct{}, len(group.Items)*len(presets)*3)
	addHash := func(h string) {
		if _, ok := hashSet[h]; !ok {
			hashSet[h] = struct{}{}
			allHashes = append(allHashes, h)
		}
	}
	for _, b := range group.Items {
		if b.BarCount < 30 {
			continue
		}
		for _, preset := range presets {
			addHash(computeSpecKeyHash(b.InstrumentID, 0, "1d", 0, 0, preset.Spec))
			for _, eng := range preset.Spec.Engines {
				soloSpec := cloneMultiSpec(preset.Spec)
				soloSpec.FusionMode = resengine.FusionOR
				soloSpec.Engines = []resengine.EngineUnitSpec{eng}
				addHash(computeSpecKeyHash(b.InstrumentID, 0, "1d", 0, 0, soloSpec))
			}
		}
	}
	runByHash := make(map[string]saasstore.ResearchAblationRun, len(allHashes))
	if len(allHashes) > 0 {
		var rows []saasstore.ResearchAblationRun
		_ = s.db.WithContext(ctx).
			Select("spec_hash, bar_count, annualized_return_pct, max_drawdown_pct").
			Where("owner_user_id = ? AND spec_hash IN ?", userID, allHashes).
			Find(&rows).Error
		for _, r := range rows {
			runByHash[r.SpecHash] = r
		}
	}

	for _, b := range group.Items {
		barCount := b.BarCount
		for _, preset := range presets {
			cell := EngineCoverageCell{
				InstrumentID: b.InstrumentID,
				Symbol:       b.Symbol,
				PresetID:     preset.ID,
				PresetName:   preset.Name,
				TotalBars:    barCount,
			}
			if barCount < 30 {
				cell.Status = "no_data"
				resp.Cells = append(resp.Cells, cell)
				continue
			}
			resp.TotalCells++

			fusionHash := computeSpecKeyHash(b.InstrumentID, 0, "1d", 0, 0, preset.Spec)
			fusionRow, ok := runByHash[fusionHash]
			if !ok || fusionRow.BarCount == 0 {
				cell.Status = "not_run"
				resp.Cells = append(resp.Cells, cell)
				continue
			}

			cell.AnnPct = fusionRow.AnnualizedReturnPct
			cell.MaxDDPct = fusionRow.MaxDrawdownPct

			// Check solo engines' cached performance for Δ comparison
			bestSoloAnn := -999999.0
			bestSoloMDD := 0.0
			for _, eng := range preset.Spec.Engines {
				soloSpec := cloneMultiSpec(preset.Spec)
				soloSpec.FusionMode = resengine.FusionOR
				soloSpec.Engines = []resengine.EngineUnitSpec{eng}
				sHash := computeSpecKeyHash(b.InstrumentID, 0, "1d", 0, 0, soloSpec)
				if sRow, sOK := runByHash[sHash]; sOK {
					if sRow.AnnualizedReturnPct > bestSoloAnn {
						bestSoloAnn = sRow.AnnualizedReturnPct
						bestSoloMDD = sRow.MaxDrawdownPct
					}
				}
			}
			if bestSoloAnn > -999000 {
				cell.BestSoloAnn = bestSoloAnn
				cell.BestSoloMDD = bestSoloMDD
				cell.DeltaAnnPct = math.Round((cell.AnnPct-bestSoloAnn)*100) / 100
				cell.DeltaMDDPct = math.Round((cell.MaxDDPct-bestSoloMDD)*100) / 100
			}

			if fusionRow.BarCount >= barCount {
				cell.Status = "up_to_date"
				resp.CompletedCells++
			} else {
				cell.Status = "needs_resume"
				cell.PendingBars = barCount - fusionRow.BarCount
				resp.NeedsResumeCells++
			}
			resp.Cells = append(resp.Cells, cell)
		}
	}

	if resp.TotalCells > 0 {
		resp.CoveragePct = math.Round((float64(resp.CompletedCells)/float64(resp.TotalCells))*1000) / 10
	}
	return resp, nil
}
