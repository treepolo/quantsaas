package resonance

import (
	"context"
	"fmt"
	"math"
	"strings"

	resengine "quantsaas/internal/resonance"
	saasstore "quantsaas/internal/saas/store"
)

type BehaviorScanPoint struct {
	ValueLabel          string                   `json:"value_label"`
	Value               float64                  `json:"value"`
	AnnualizedReturnPct float64                  `json:"annualized_return_pct"`
	MaxDrawdownPct      float64                  `json:"max_drawdown_pct"`
	CalmarRatio         float64                  `json:"calmar_ratio"`
	WinRatePct          float64                  `json:"win_rate_pct"`
	TradeCount          int                      `json:"trade_count"`
	AvgExposurePct      float64                  `json:"avg_exposure_pct"`
	CacheMode           string                   `json:"cache_mode"`
	Curve               []FactorCurvePoint       `json:"curve,omitempty"`
}

type BehaviorAxisResult struct {
	Field   string              `json:"field"`
	Label   string              `json:"label"`
	Points  []BehaviorScanPoint `json:"points"`
	BestVal string              `json:"best_val"`
	BestAnn float64             `json:"best_ann"`
}

type BehaviorAnalyzeRequest struct {
	InstrumentID string                    `json:"instrument_id"`
	VersionID    uint                      `json:"version_id,omitempty"`
	Interval     string                    `json:"interval,omitempty"`
	StartTimeMs  int64                     `json:"start_time_ms,omitempty"`
	EndTimeMs    int64                     `json:"end_time_ms,omitempty"`
	BaseLogic    resengine.MultiEngineSpec `json:"base_logic"`
	BehaviorKey  string                    `json:"behavior_key,omitempty"` // empty = scan all default behaviors
	SweepValues  []float64                 `json:"sweep_values,omitempty"`
	IncludeCurve bool                      `json:"include_curve,omitempty"`
}

type BehaviorAnalyzeResponse struct {
	InstrumentID string               `json:"instrument_id"`
	Symbol       string               `json:"symbol"`
	BarCount     int                  `json:"bar_count"`
	BuyHoldAnn   float64              `json:"buy_hold_ann_pct"`
	BuyHoldMDD   float64              `json:"buy_hold_max_dd_pct"`
	Axes         []BehaviorAxisResult `json:"axes"`
}

type BehaviorCoverageCell struct {
	InstrumentID string  `json:"instrument_id"`
	Symbol       string  `json:"symbol"`
	BehaviorKey  string  `json:"behavior_key"`
	BehaviorName string  `json:"behavior_name"`
	Status       string  `json:"status"` // "up_to_date" | "needs_resume" | "not_run" | "no_data"
	BestVal      string  `json:"best_val"`
	BestAnnPct   float64 `json:"best_ann_pct"`
	BestMDDPct   float64 `json:"best_max_dd_pct"`
	TotalBars    int     `json:"total_bars"`
}

type BehaviorCoverageResponse struct {
	GroupID          uint                   `json:"group_id"`
	GroupName        string                 `json:"group_name"`
	Items            []ResearchGroupItemDTO `json:"items"`
	BehaviorKeys     []string               `json:"behavior_keys"`
	BehaviorNames    []string               `json:"behavior_names"`
	Cells            []BehaviorCoverageCell `json:"cells"`
	TotalCells       int                    `json:"total_cells"`
	CompletedCells   int                    `json:"completed_cells"`
	NeedsResumeCells int                    `json:"needs_resume_cells"`
	CoveragePct      float64                `json:"coverage_pct"`
}

func defaultBaselineLogicSpec() resengine.MultiEngineSpec {
	return resengine.MultiEngineSpec{
		FusionMode:       resengine.FusionOR,
		LongLeverage:     1.0,
		FeeRate:          0,
		SlippageRate:     0,
		DividendYieldPct: 0,
		Engines: []resengine.EngineUnitSpec{
			{
				ID:           "base_sma80",
				Name:         "慢線 SMA(80) 基準邏輯",
				Enabled:      true,
				SlowMAPeriod: resengine.TriStateParam{Mode: resengine.TriStateFixed, FixedValue: 80},
			},
		},
	}
}

func setBehaviorFieldValue(spec *resengine.MultiEngineSpec, key string, val float64) {
	switch key {
	case "long_leverage":
		spec.LongLeverage = val
		if val > 1 && spec.AnnualDragPct <= 0 {
			spec.AnnualDragPct = 5.5
		}
	case "short_leverage":
		spec.ShortLeverage = val
	case "target_vol_pct":
		spec.TargetVolPct = val
	case "stop_loss_pct":
		spec.StopLossPct = val
	case "trailing_stop_pct":
		spec.TrailingStopPct = val
	case "atr_period":
		spec.ATRPeriod = int(math.Round(val))
	case "atr_stop_mult":
		spec.ATRStopMult = val
		if spec.ATRPeriod <= 0 {
			spec.ATRPeriod = 14
		}
	case "take_profit_pct":
		spec.TakeProfitPct = val
	case "rebalance_deadband_pct":
		spec.RebalanceDeadbandPct = val
	}
}

func (s *Service) BehaviorResearchAnalyze(ctx context.Context, userID uint, req BehaviorAnalyzeRequest) (*BehaviorAnalyzeResponse, error) {
	instID := strings.TrimSpace(req.InstrumentID)
	if instID == "" {
		return nil, fmt.Errorf("請指定 instrument_id")
	}
	interval := strings.TrimSpace(req.Interval)
	if interval == "" {
		interval = "1d"
	}
	if len(req.BaseLogic.Engines) == 0 {
		req.BaseLogic = defaultBaselineLogicSpec()
	}
	if req.BaseLogic.LongLeverage <= 0 {
		req.BaseLogic.LongLeverage = 1.0
	}

	bars, err := s.loadMultiEngineBars(ctx, userID, instID, req.VersionID, interval, req.StartTimeMs, req.EndTimeMs)
	if err != nil {
		return nil, err
	}
	symbol := instID
	if len(bars) < 30 {
		return nil, fmt.Errorf("K 線數量不足（僅 %d 根，至少需要 30 根）", len(bars))
	}

	bhAnn, bhMDD := computeBuyHoldSummary(bars)
	catalog := resengine.BehaviorCatalog()

	var targetDefs []resengine.BehaviorDefinition
	if strings.TrimSpace(req.BehaviorKey) != "" {
		for _, d := range catalog {
			if d.Key == req.BehaviorKey {
				if len(req.SweepValues) > 0 {
					d.DefaultSweep = req.SweepValues
				}
				targetDefs = append(targetDefs, d)
				break
			}
		}
		if len(targetDefs) == 0 {
			return nil, fmt.Errorf("不支援的行為參數: %s", req.BehaviorKey)
		}
	} else {
		for _, d := range catalog {
			if d.Key != "short_leverage" {
				targetDefs = append(targetDefs, d)
			}
		}
	}

	axes := make([]BehaviorAxisResult, 0, len(targetDefs))
	for _, def := range targetDefs {
		axRes := BehaviorAxisResult{
			Field:   def.Key,
			Label:   def.Label,
			BestAnn: -999999.0,
		}
		for _, val := range def.DefaultSweep {
			spec := cloneMultiSpec(req.BaseLogic)
			setBehaviorFieldValue(&spec, def.Key, val)
			_, cacheMode, _, _, out, runErr := s.runOrResumeMultiEngine(
				ctx, userID, instID, req.VersionID, interval, req.StartTimeMs, req.EndTimeMs,
				def.Label, bars, spec, nil,
			)
			if runErr != nil {
				return nil, runErr
			}
			pt := BehaviorScanPoint{
				ValueLabel:          formatFactorValue(val),
				Value:               val,
				AnnualizedReturnPct: out.Summary.AnnualizedReturnPct,
				MaxDrawdownPct:      out.Summary.MaxDrawdownPct,
				CalmarRatio:         out.Summary.CalmarRatio,
				WinRatePct:          out.Summary.WinRate,
				TradeCount:          out.Summary.TradeCount,
				AvgExposurePct:      out.AvgExposurePct,
				CacheMode:           cacheMode,
			}
			if req.IncludeCurve && len(out.EquityCurve) > 0 {
				pt.Curve = downsampleCurve(out.EquityCurve, 120)
			}
			if pt.AnnualizedReturnPct > axRes.BestAnn {
				axRes.BestAnn = pt.AnnualizedReturnPct
				axRes.BestVal = pt.ValueLabel
			}
			axRes.Points = append(axRes.Points, pt)
		}
		axes = append(axes, axRes)
	}

	return &BehaviorAnalyzeResponse{
		InstrumentID: instID,
		Symbol:       symbol,
		BarCount:     len(bars),
		BuyHoldAnn:   bhAnn,
		BuyHoldMDD:   bhMDD,
		Axes:         axes,
	}, nil
}

func (s *Service) BehaviorResearchCoverage(ctx context.Context, userID uint, groupID uint) (*BehaviorCoverageResponse, error) {
	group, err := s.resolveGroupForCoverage(ctx, userID, groupID)
	if err != nil {
		return nil, err
	}
	baseLogic := defaultBaselineLogicSpec()
	catalog := resengine.BehaviorCatalog()
	var defs []resengine.BehaviorDefinition
	for _, d := range catalog {
		if d.Key != "short_leverage" {
			defs = append(defs, d)
		}
	}

	resp := &BehaviorCoverageResponse{
		GroupID:       group.ID,
		GroupName:     group.Name,
		Items:         group.Items,
		BehaviorKeys:  make([]string, 0, len(defs)),
		BehaviorNames: make([]string, 0, len(defs)),
		Cells:         make([]BehaviorCoverageCell, 0, len(group.Items)*len(defs)),
	}
	for _, d := range defs {
		resp.BehaviorKeys = append(resp.BehaviorKeys, d.Key)
		resp.BehaviorNames = append(resp.BehaviorNames, d.Label)
	}

	allHashes := make([]string, 0, len(group.Items)*len(defs)*6)
	for _, b := range group.Items {
		if b.BarCount < 30 {
			continue
		}
		for _, d := range defs {
			for _, v := range d.DefaultSweep {
				spec := cloneMultiSpec(baseLogic)
				setBehaviorFieldValue(&spec, d.Key, v)
				allHashes = append(allHashes, computeSpecKeyHash(b.InstrumentID, 0, "1d", 0, 0, spec))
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
		for _, d := range defs {
			cell := BehaviorCoverageCell{
				InstrumentID: b.InstrumentID,
				Symbol:       b.Symbol,
				BehaviorKey:  d.Key,
				BehaviorName: d.Label,
				TotalBars:    b.BarCount,
			}
			if b.BarCount < 30 {
				cell.Status = "no_data"
				resp.Cells = append(resp.Cells, cell)
				continue
			}
			resp.TotalCells++

			doneCnt := 0
			upToDateCnt := 0
			bestAnn := -999999.0
			bestMDD := 0.0
			bestVal := ""
			for _, v := range d.DefaultSweep {
				spec := cloneMultiSpec(baseLogic)
				setBehaviorFieldValue(&spec, d.Key, v)
				h := computeSpecKeyHash(b.InstrumentID, 0, "1d", 0, 0, spec)
				if r, ok := runByHash[h]; ok && r.BarCount > 0 {
					doneCnt++
					if r.BarCount >= b.BarCount {
						upToDateCnt++
					}
					if r.AnnualizedReturnPct > bestAnn {
						bestAnn = r.AnnualizedReturnPct
						bestMDD = r.MaxDrawdownPct
						bestVal = formatFactorValue(v)
					}
				}
			}
			if doneCnt == 0 {
				cell.Status = "not_run"
			} else if upToDateCnt == len(d.DefaultSweep) {
				cell.Status = "up_to_date"
				resp.CompletedCells++
			} else {
				cell.Status = "needs_resume"
				resp.NeedsResumeCells++
			}
			if bestVal != "" {
				cell.BestVal = bestVal
				cell.BestAnnPct = bestAnn
				cell.BestMDDPct = bestMDD
			}
			resp.Cells = append(resp.Cells, cell)
		}
	}
	if resp.TotalCells > 0 {
		resp.CoveragePct = math.Round(float64(resp.CompletedCells)/float64(resp.TotalCells)*1000) / 10
	}
	return resp, nil
}
