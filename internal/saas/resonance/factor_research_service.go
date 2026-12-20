package resonance

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	resengine "quantsaas/internal/resonance"
	saasstore "quantsaas/internal/saas/store"
)

type FactorScanAxis struct {
	Field  string    `json:"field"` // slow_ma_period | mid_ma_period | fast_ma_period | calm_vol_cap_pct | rel_vol_ratio_cap | ibs_threshold | bear_rebound_rsi2 | exit_confirm_bars
	Label  string    `json:"label"`
	Values []float64 `json:"values"`
}

type FactorEngineScanInput struct {
	ID               string                   `json:"id"`
	Name             string                   `json:"name"`
	BaseUnit         resengine.EngineUnitSpec `json:"base_unit"`
	ScanAxes         []FactorScanAxis         `json:"scan_axes"`
	LongLeverage     float64                  `json:"long_leverage"`
	AnnualDragPct    float64                  `json:"annual_drag_pct"`
	DividendYieldPct float64                  `json:"dividend_yield_pct"`
}

type FactorScanRequest struct {
	InstrumentID         string                  `json:"instrument_id"`
	VersionID            uint                    `json:"version_id"`
	Interval             string                  `json:"interval"`
	StartTimeMs          int64                   `json:"start_time_ms"`
	EndTimeMs            int64                   `json:"end_time_ms"`
	FeeRate              float64                 `json:"fee_rate,omitempty"`
	SlippageRate         float64                 `json:"slippage_rate,omitempty"`
	Direction            string                  `json:"direction,omitempty"`
	LongLeverage         float64                 `json:"long_leverage,omitempty"`
	ShortLeverage        float64                 `json:"short_leverage,omitempty"`
	TargetVolPct         float64                 `json:"target_vol_pct,omitempty"`
	RebalanceDeadbandPct float64                 `json:"rebalance_deadband_pct,omitempty"`
	StopLossPct          float64                 `json:"stop_loss_pct,omitempty"`
	TrailingStopPct      float64                 `json:"trailing_stop_pct,omitempty"`
	ATRPeriod            int                     `json:"atr_period,omitempty"`
	ATRStopMult          float64                 `json:"atr_stop_mult,omitempty"`
	TakeProfitPct        float64                 `json:"take_profit_pct,omitempty"`
	Engines              []FactorEngineScanInput `json:"engines"`
}

type FactorScanPoint struct {
	ParamLabel          string             `json:"param_label"`
	ParamValues         map[string]float64 `json:"param_values"`
	AnnualizedReturnPct float64            `json:"annualized_return_pct"`
	MaxDrawdownPct      float64            `json:"max_drawdown_pct"`
	CalmarRatio         float64            `json:"calmar_ratio"`
	TradeCount          int                `json:"trade_count"`
	WinRate             float64            `json:"win_rate"`
	AvgExposurePct      float64            `json:"avg_exposure_pct"`
	CacheStatus         string             `json:"cache_status"`
	ResumedBars         int                `json:"resumed_bars"`
	Spec                resengine.MultiEngineSpec `json:"spec"`
}

type FactorCurvePoint struct {
	TimeMs        int64   `json:"t"`
	Equity        float64 `json:"eq"`
	BuyHoldEquity float64 `json:"bh"`
	DrawdownPct   float64 `json:"dd"`
}

type FactorEngineScanResult struct {
	ID         string             `json:"id"`
	Name       string             `json:"name"`
	AxisCount  int                `json:"axis_count"`
	AxisLabels []string           `json:"axis_labels"`
	Points     []FactorScanPoint  `json:"points"`
	BestIndex  int                `json:"best_index"`
	BestCurve  []FactorCurvePoint `json:"best_curve"`
}

type FactorScanResponse struct {
	InstrumentID         string                   `json:"instrument_id"`
	Interval             string                   `json:"interval"`
	BarCount             int                      `json:"bar_count"`
	BuyHoldAnnualizedPct float64                  `json:"buy_hold_annualized_pct"`
	BuyHoldMaxDDPct      float64                  `json:"buy_hold_max_dd_pct"`
	CacheHits            int                      `json:"cache_hits"`
	IncrementalResumes   int                      `json:"incremental_resumes"`
	FullComputes         int                      `json:"full_computes"`
	TotalResumedBars     int                      `json:"total_resumed_bars"`
	Engines              []FactorEngineScanResult `json:"engines"`
}

type FactorCrossCheckRequest struct {
	InstrumentID string                    `json:"instrument_id"`
	VersionID    uint                      `json:"version_id"`
	Interval     string                    `json:"interval"`
	Spec         resengine.MultiEngineSpec `json:"spec"`
}

type FactorCrossItem struct {
	Label               string  `json:"label"`
	Category            string  `json:"category"` // "market" | "regime"
	BarCount            int     `json:"bar_count"`
	AnnualizedReturnPct float64 `json:"annualized_return_pct"`
	MaxDrawdownPct      float64 `json:"max_drawdown_pct"`
	BuyHoldAnnPct       float64 `json:"buy_hold_ann_pct"`
	BuyHoldMaxDDPct     float64 `json:"buy_hold_max_dd_pct"`
	CacheStatus         string  `json:"cache_status"`
	ResumedBars         int     `json:"resumed_bars"`
}

type FactorCrossCheckResponse struct {
	Items []FactorCrossItem `json:"items"`
}

func setEngineFieldValue(u *resengine.EngineUnitSpec, field string, val float64) {
	p := resengine.TriStateParam{Mode: resengine.TriStateFixed, FixedValue: val}
	switch field {
	case "fast_ma_period":
		u.FastMAPeriod = p
	case "mid_ma_period":
		u.MidMAPeriod = p
	case "slow_ma_period":
		u.SlowMAPeriod = p
	case "exit_confirm_bars":
		u.ExitConfirmBars = p
	case "downside_vol_period":
		u.DownsideVolPeriod = p
	case "calm_vol_cap_pct":
		u.CalmVolCapPct = p
	case "rel_vol_short_period":
		u.RelVolShortPeriod = p
	case "rel_vol_long_period":
		u.RelVolLongPeriod = p
	case "rel_vol_ratio_cap":
		u.RelVolRatioCap = p
	case "rel_vol_guard_ma_period":
		u.RelVolGuardMAPer = p
	case "ibs_threshold":
		u.IBSThreshold = p
	case "bear_rebound_rsi2":
		u.BearReboundRSI2 = p
	case "rsi_period":
		u.RSIPeriod = p
	case "rsi_oversold":
		u.RSIOversold = p
		if !u.RSIPeriod.IsActive() {
			u.RSIPeriod = resengine.TriStateParam{Mode: resengine.TriStateFixed, FixedValue: 14}
		}
	case "rsi_overbought":
		u.RSIOverbought = p
		if !u.RSIPeriod.IsActive() {
			u.RSIPeriod = resengine.TriStateParam{Mode: resengine.TriStateFixed, FixedValue: 14}
		}
	case "macd_fast":
		u.MACDFast = p
	case "macd_slow":
		u.MACDSlow = p
	case "macd_signal":
		u.MACDSignal = p
		if !u.MACDFast.IsActive() {
			u.MACDFast = resengine.TriStateParam{Mode: resengine.TriStateFixed, FixedValue: 12}
		}
		if !u.MACDSlow.IsActive() {
			u.MACDSlow = resengine.TriStateParam{Mode: resengine.TriStateFixed, FixedValue: 26}
		}
	case "kdj_period":
		u.KDJPeriod = p
	case "kdj_low":
		u.KDJLow = p
		if !u.KDJPeriod.IsActive() {
			u.KDJPeriod = resengine.TriStateParam{Mode: resengine.TriStateFixed, FixedValue: 9}
		}
	case "kdj_high":
		u.KDJHigh = p
		if !u.KDJPeriod.IsActive() {
			u.KDJPeriod = resengine.TriStateParam{Mode: resengine.TriStateFixed, FixedValue: 9}
		}
	case "boll_period":
		u.BOLLPeriod = p
	case "boll_std_dev":
		u.BOLLStdDev = p
		if !u.BOLLPeriod.IsActive() {
			u.BOLLPeriod = resengine.TriStateParam{Mode: resengine.TriStateFixed, FixedValue: 20}
		}
	case "bias_threshold_pct":
		u.BiasThresholdPct = p
	case "divergence_lookback":
		u.DivergenceLookback = p
	case "slope_lookback":
		u.SlopeLookback = p
		if u.SlopeFilter == "" || u.SlopeFilter == resengine.SlopeNone {
			u.SlopeFilter = resengine.SlopeSlow
		}
	}
}

func formatFactorValue(v float64) string {
	if math.Abs(v-math.Round(v)) < 1e-6 {
		return fmt.Sprintf("%.0f", v)
	}
	return fmt.Sprintf("%.2f", v)
}

func computeBuyHoldSummary(bars []resengine.Bar) (annPct float64, maxDDPct float64) {
	if len(bars) < 2 || bars[0].Close <= 0 {
		return 0, 0
	}
	peak := bars[0].Close
	for _, b := range bars {
		if b.Close > peak {
			peak = b.Close
		}
		if peak > 0 {
			dd := (b.Close - peak) / peak * 100.0
			if dd < maxDDPct {
				maxDDPct = dd
			}
		}
	}
	years := float64(bars[len(bars)-1].TimeMs-bars[0].TimeMs) / (365.25 * 24 * 3600 * 1000)
	finalRatio := bars[len(bars)-1].Close / bars[0].Close
	if years > 0.05 && finalRatio > 0 {
		annPct = (math.Pow(finalRatio, 1.0/years) - 1.0) * 100.0
	}
	return math.Round(annPct*100) / 100, math.Round(maxDDPct*100) / 100
}

func downsampleCurve(curve []resengine.EquityPoint, maxPts int) []FactorCurvePoint {
	n := len(curve)
	if n == 0 {
		return nil
	}
	if maxPts <= 0 || n <= maxPts {
		out := make([]FactorCurvePoint, n)
		for i, pt := range curve {
			out[i] = FactorCurvePoint{TimeMs: pt.TimeMs, Equity: pt.Equity, BuyHoldEquity: pt.BuyHoldEquity, DrawdownPct: pt.DrawdownPct}
		}
		return out
	}
	out := make([]FactorCurvePoint, 0, maxPts)
	for k := 0; k < maxPts; k++ {
		idx := int(float64(k) * float64(n-1) / float64(maxPts-1))
		pt := curve[idx]
		out = append(out, FactorCurvePoint{TimeMs: pt.TimeMs, Equity: pt.Equity, BuyHoldEquity: pt.BuyHoldEquity, DrawdownPct: pt.DrawdownPct})
	}
	return out
}

func (s *Service) FactorResearchScan(ctx context.Context, userID uint, req FactorScanRequest) (*FactorScanResponse, error) {
	iv := strings.TrimSpace(req.Interval)
	if iv == "" {
		iv = "1d"
	}
	bars, err := s.loadMultiEngineBars(ctx, userID, req.InstrumentID, req.VersionID, iv, req.StartTimeMs, req.EndTimeMs)
	if err != nil {
		return nil, err
	}
	bhAnn, bhDD := computeBuyHoldSummary(bars)

	resp := &FactorScanResponse{
		InstrumentID:         req.InstrumentID,
		Interval:             iv,
		BarCount:             len(bars),
		BuyHoldAnnualizedPct: bhAnn,
		BuyHoldMaxDDPct:      bhDD,
		Engines:              make([]FactorEngineScanResult, 0, len(req.Engines)),
	}

	for _, engIn := range req.Engines {
		lev := engIn.LongLeverage
		if lev <= 0 {
			lev = 1.0
		}
		type gridCombo struct {
			label string
			vals  map[string]float64
			unit  resengine.EngineUnitSpec
		}
		combos := []gridCombo{{label: "預設", vals: map[string]float64{}, unit: engIn.BaseUnit}}
		axisLabels := make([]string, 0, len(engIn.ScanAxes))

		for _, ax := range engIn.ScanAxes {
			if len(ax.Values) == 0 {
				continue
			}
			axisLabels = append(axisLabels, ax.Label)
			next := make([]gridCombo, 0, len(combos)*len(ax.Values))
			for _, cb := range combos {
				for _, v := range ax.Values {
					cpUnit := cb.unit
					setEngineFieldValue(&cpUnit, ax.Field, v)
					cpVals := make(map[string]float64, len(cb.vals)+1)
					for k, val := range cb.vals {
						cpVals[k] = val
					}
					cpVals[ax.Field] = v
					lbl := formatFactorValue(v)
					if cb.label != "預設" {
						lbl = cb.label + " × " + lbl
					}
					next = append(next, gridCombo{label: lbl, vals: cpVals, unit: cpUnit})
					if len(next) >= 64 {
						break
					}
				}
				if len(next) >= 64 {
					break
				}
			}
			combos = next
		}

		engRes := FactorEngineScanResult{
			ID:         engIn.ID,
			Name:       engIn.Name,
			AxisCount:  len(axisLabels),
			AxisLabels: axisLabels,
			Points:     make([]FactorScanPoint, 0, len(combos)),
			BestIndex:  0,
		}

		bestAnn := -999999.0
		var bestCurve []resengine.EquityPoint

		for idx, cb := range combos {
			cb.unit.Enabled = true
			feeRate := req.FeeRate
			if feeRate < 0 {
				feeRate = 0
			}
			slippageRate := req.SlippageRate
			if slippageRate < 0 {
				slippageRate = 0
			}
			effLev := lev
			if req.LongLeverage > 0 {
				effLev = req.LongLeverage
			}
			deadband := req.RebalanceDeadbandPct
			if deadband <= 0 {
				deadband = 15
			}
			spec := resengine.MultiEngineSpec{
				FusionMode:           resengine.FusionOR,
				Engines:              []resengine.EngineUnitSpec{cb.unit},
				Direction:            req.Direction,
				LongLeverage:         effLev,
				ShortLeverage:        req.ShortLeverage,
				TargetVolPct:         req.TargetVolPct,
				RebalanceDeadbandPct: deadband,
				StopLossPct:          req.StopLossPct,
				TrailingStopPct:      req.TrailingStopPct,
				ATRPeriod:            req.ATRPeriod,
				ATRStopMult:          req.ATRStopMult,
				TakeProfitPct:        req.TakeProfitPct,
				AnnualDragPct:        engIn.AnnualDragPct,
				DividendYieldPct:     engIn.DividendYieldPct,
				FeeRate:              feeRate,
				SlippageRate:         slippageRate,
			}
			_, st, rBars, _, mRes, rErr := s.runOrResumeMultiEngine(
				ctx, userID, req.InstrumentID, req.VersionID, iv, req.StartTimeMs, req.EndTimeMs,
				fmt.Sprintf("%s (%s)", engIn.Name, cb.label), bars, spec, nil,
			)
			if rErr != nil {
				continue
			}
			switch st {
			case "cache_hit":
				resp.CacheHits++
			case "incremental_resume":
				resp.IncrementalResumes++
				resp.TotalResumedBars += rBars
			default:
				resp.FullComputes++
			}

			pt := FactorScanPoint{
				ParamLabel:          cb.label,
				ParamValues:         cb.vals,
				AnnualizedReturnPct: mRes.Summary.AnnualizedReturnPct,
				MaxDrawdownPct:      mRes.Summary.MaxDrawdownPct,
				CalmarRatio:         mRes.Summary.CalmarRatio,
				TradeCount:          mRes.Summary.TradeCount,
				WinRate:             mRes.Summary.WinRate,
				AvgExposurePct:      mRes.AvgExposurePct,
				CacheStatus:         st,
				ResumedBars:         rBars,
				Spec:                spec,
			}
			if pt.AnnualizedReturnPct > bestAnn {
				bestAnn = pt.AnnualizedReturnPct
				engRes.BestIndex = idx
				bestCurve = mRes.EquityCurve
			}
			engRes.Points = append(engRes.Points, pt)
		}
		engRes.BestCurve = downsampleCurve(bestCurve, 220)
		resp.Engines = append(resp.Engines, engRes)
	}

	return resp, nil
}

func (s *Service) FactorCrossCheck(ctx context.Context, userID uint, req FactorCrossCheckRequest) (*FactorCrossCheckResponse, error) {
	iv := strings.TrimSpace(req.Interval)
	if iv == "" {
		iv = "1d"
	}
	items := make([]FactorCrossItem, 0, 8)

	// 1. Cross markets
	for _, sym := range []string{"QQQ", "SPY", "0050.TW", "TX_DAY"} {
		bars, err := s.loadMultiEngineBars(ctx, userID, sym, 0, iv, 0, 0)
		if err != nil {
			continue
		}
		bhAnn, bhDD := computeBuyHoldSummary(bars)
		_, st, rBars, _, res, rErr := s.runOrResumeMultiEngine(ctx, userID, sym, 0, iv, 0, 0, "跨商品驗證", bars, req.Spec, nil)
		if rErr != nil {
			continue
		}
		items = append(items, FactorCrossItem{
			Label:               sym,
			Category:            "market",
			BarCount:            len(bars),
			AnnualizedReturnPct: res.Summary.AnnualizedReturnPct,
			MaxDrawdownPct:      res.Summary.MaxDrawdownPct,
			BuyHoldAnnPct:       bhAnn,
			BuyHoldMaxDDPct:     bhDD,
			CacheStatus:         st,
			ResumedBars:         rBars,
		})
	}

	// 2. Cross regimes on primary instrument
	regimes := []struct {
		label string
		start int64
		end   int64
	}{
		{"2000 網泡", time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC).UnixMilli(), time.Date(2002, 12, 31, 23, 59, 59, 0, time.UTC).UnixMilli()},
		{"2008 海嘯", time.Date(2007, 10, 1, 0, 0, 0, 0, time.UTC).UnixMilli(), time.Date(2009, 6, 30, 23, 59, 59, 0, time.UTC).UnixMilli()},
		{"2016+ 盲測", time.Date(2016, 1, 1, 0, 0, 0, 0, time.UTC).UnixMilli(), 0},
		{"2022 熊市", time.Date(2022, 1, 1, 0, 0, 0, 0, time.UTC).UnixMilli(), time.Date(2023, 6, 30, 23, 59, 59, 0, time.UTC).UnixMilli()},
	}
	for _, rg := range regimes {
		bars, err := s.loadMultiEngineBars(ctx, userID, req.InstrumentID, req.VersionID, iv, rg.start, rg.end)
		if err != nil {
			continue
		}
		bhAnn, bhDD := computeBuyHoldSummary(bars)
		_, st, rBars, _, res, rErr := s.runOrResumeMultiEngine(ctx, userID, req.InstrumentID, req.VersionID, iv, rg.start, rg.end, "時期驗證："+rg.label, bars, req.Spec, nil)
		if rErr != nil {
			continue
		}
		items = append(items, FactorCrossItem{
			Label:               rg.label,
			Category:            "regime",
			BarCount:            len(bars),
			AnnualizedReturnPct: res.Summary.AnnualizedReturnPct,
			MaxDrawdownPct:      res.Summary.MaxDrawdownPct,
			BuyHoldAnnPct:       bhAnn,
			BuyHoldMaxDDPct:     bhDD,
			CacheStatus:         st,
			ResumedBars:         rBars,
		})
	}

	return &FactorCrossCheckResponse{Items: items}, nil
}

type FactorCoverageCell struct {
	InstrumentID    string  `json:"instrument_id"`
	Symbol          string  `json:"symbol"`
	EngineID        string  `json:"engine_id"`
	EngineName      string  `json:"engine_name"`
	Status          string  `json:"status"` // "up_to_date" | "needs_resume" | "not_run" | "no_data"
	PointCount      int     `json:"point_count"`
	CompletedPoints int     `json:"completed_points"`
	TotalBars       int     `json:"total_bars"`
	PendingBars     int     `json:"pending_bars"`
	BestParamLabel  string  `json:"best_param_label,omitempty"`
	BestCAGR        float64 `json:"best_cagr_pct,omitempty"`
	BestMDD         float64 `json:"best_mdd_pct,omitempty"`
}

type FactorCoverageResponse struct {
	GroupID          uint                   `json:"group_id"`
	GroupName        string                 `json:"group_name"`
	TotalCells       int                    `json:"total_cells"`
	CompletedCells   int                    `json:"completed_cells"`
	NeedsResumeCells int                    `json:"needs_resume_cells"`
	CoveragePct      float64                `json:"coverage_pct"`
	Benchmarks       []string               `json:"benchmarks"`
	Items            []ResearchGroupItemDTO `json:"items"`
	EngineNames      []string               `json:"engine_names"`
	Cells            []FactorCoverageCell   `json:"cells"`
}

func defaultCoreFactorSpecs() []FactorEngineScanInput {
	off := resengine.TriStateParam{Mode: resengine.TriStateOff}
	blank := func(id, name string) resengine.EngineUnitSpec {
		return resengine.EngineUnitSpec{
			ID: id, Name: name, Enabled: true,
			FastMAPeriod: off, MidMAPeriod: off, SlowMAPeriod: off,
			ExitConfirmBars:   resengine.TriStateParam{Mode: resengine.TriStateFixed, FixedValue: 3},
			DownsideVolPeriod: off, CalmVolCapPct: off,
			RelVolShortPeriod: off, RelVolLongPeriod: off, RelVolRatioCap: off, RelVolGuardMAPer: off,
			IBSThreshold: off, BearReboundRSI2: off,
		}
	}
	catalog := resengine.FactorCatalog()
	out := make([]FactorEngineScanInput, 0, len(catalog))
	for _, f := range catalog {
		if !f.CoreDefault {
			continue
		}
		u := blank("cat_"+f.Key, f.Label)
		setEngineFieldValue(&u, f.Key, f.DefaultValue)
		if f.Key == "calm_vol_cap_pct" {
			u.DownsideVolPeriod = resengine.TriStateParam{Mode: resengine.TriStateFixed, FixedValue: 20}
		} else if f.Key == "rel_vol_ratio_cap" {
			u.RelVolShortPeriod = resengine.TriStateParam{Mode: resengine.TriStateFixed, FixedValue: 10}
			u.RelVolLongPeriod = resengine.TriStateParam{Mode: resengine.TriStateFixed, FixedValue: 120}
		} else if f.Key == "mid_ma_period" {
			u.FastMAPeriod = resengine.TriStateParam{Mode: resengine.TriStateFixed, FixedValue: 5}
		} else if f.Key == "exit_confirm_bars" {
			u.SlowMAPeriod = resengine.TriStateParam{Mode: resengine.TriStateFixed, FixedValue: 80}
			u.DownsideVolPeriod = resengine.TriStateParam{Mode: resengine.TriStateFixed, FixedValue: 20}
			u.CalmVolCapPct = resengine.TriStateParam{Mode: resengine.TriStateFixed, FixedValue: 28}
		}
		vals := f.DefaultSweep
		if len(vals) == 0 {
			vals = []float64{f.DefaultValue}
		}
		out = append(out, FactorEngineScanInput{
			ID:           "cat_" + f.Key,
			Name:         f.Label,
			BaseUnit:     u,
			ScanAxes:     []FactorScanAxis{{Field: f.Key, Label: f.Label, Values: vals}},
			LongLeverage: 1.0,
		})
	}
	return out
}

func (s *Service) FactorResearchCoverage(ctx context.Context, userID uint, groupID uint) (*FactorCoverageResponse, error) {
	group, err := s.resolveGroupForCoverage(ctx, userID, groupID)
	if err != nil {
		return nil, err
	}
	coreEngines := defaultCoreFactorSpecs()
	resp := &FactorCoverageResponse{
		GroupID:     group.ID,
		GroupName:   group.Name,
		Benchmarks:  make([]string, 0, len(group.Items)),
		Items:       group.Items,
		EngineNames: make([]string, 0, len(coreEngines)),
		Cells:       make([]FactorCoverageCell, 0, len(group.Items)*len(coreEngines)),
	}
	for _, b := range group.Items {
		resp.Benchmarks = append(resp.Benchmarks, b.InstrumentID)
	}
	for _, e := range coreEngines {
		resp.EngineNames = append(resp.EngineNames, e.Name)
	}

	for _, b := range group.Items {
		barCount := b.BarCount

		for _, eng := range coreEngines {
			vals := eng.ScanAxes[0].Values
			hashes := make([]string, 0, len(vals))
			hashToLabel := make(map[string]string, len(vals))
			for _, v := range vals {
				u := eng.BaseUnit
				setEngineFieldValue(&u, eng.ScanAxes[0].Field, v)
				spec := resengine.MultiEngineSpec{
					FusionMode:           resengine.FusionOR,
					Engines:              []resengine.EngineUnitSpec{u},
					LongLeverage:         1.0,
					DividendYieldPct:     0,
					FeeRate:              0,
					SlippageRate:         0,
					RebalanceDeadbandPct: 15,
				}
				h := computeSpecKeyHash(b.InstrumentID, 0, "1d", 0, 0, spec)
				hashes = append(hashes, h)
				hashToLabel[h] = formatFactorValue(v)
			}

			cell := FactorCoverageCell{
				InstrumentID: b.InstrumentID,
				Symbol:       b.Symbol,
				EngineID:     eng.ID,
				EngineName:   eng.Name,
				PointCount:   len(vals),
				TotalBars:    barCount,
			}
			if barCount < 30 {
				cell.Status = "no_data"
				resp.Cells = append(resp.Cells, cell)
				continue
			}

			resp.TotalCells++
			var rows []saasstore.ResearchAblationRun
			_ = s.db.WithContext(ctx).
				Select("spec_hash, bar_count, annualized_return_pct, max_drawdown_pct").
				Where("owner_user_id = ? AND spec_hash IN ?", userID, hashes).
				Find(&rows).Error

			cell.CompletedPoints = len(rows)
			if len(rows) < len(vals) {
				cell.Status = "not_run"
			} else {
				minBars := rows[0].BarCount
				bestCagr := -999999.0
				for _, r := range rows {
					if r.BarCount < minBars {
						minBars = r.BarCount
					}
					if r.AnnualizedReturnPct > bestCagr {
						bestCagr = r.AnnualizedReturnPct
						cell.BestCAGR = r.AnnualizedReturnPct
						cell.BestMDD = r.MaxDrawdownPct
						cell.BestParamLabel = hashToLabel[r.SpecHash]
					}
				}
				if minBars >= barCount {
					cell.Status = "up_to_date"
					resp.CompletedCells++
				} else {
					cell.Status = "needs_resume"
					cell.PendingBars = barCount - minBars
					resp.NeedsResumeCells++
				}
			}
			resp.Cells = append(resp.Cells, cell)
		}
	}

	if resp.TotalCells > 0 {
		resp.CoveragePct = math.Round((float64(resp.CompletedCells)/float64(resp.TotalCells))*1000) / 10
	}
	return resp, nil
}
