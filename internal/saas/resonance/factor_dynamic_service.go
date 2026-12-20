package resonance

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	resengine "quantsaas/internal/resonance"
	saasstore "quantsaas/internal/saas/store"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type FactorDynamicRequest struct {
	InstrumentID string                   `json:"instrument_id"`
	VersionID    uint                     `json:"version_id"`
	Interval     string                   `json:"interval"`
	EngineID     string                   `json:"engine_id"`
	EngineName   string                   `json:"engine_name"`
	BaseUnit     resengine.EngineUnitSpec `json:"base_unit"`
	ScanAxis     FactorScanAxis           `json:"scan_axis"`
	StateMode    string                   `json:"state_mode"` // "sma200_pos" | "sma200_slope" | "vol_regime"
	WindowYears          int                      `json:"window_years"`
	Direction            string                   `json:"direction,omitempty"`
	LongLeverage         float64                  `json:"long_leverage"`
	ShortLeverage        float64                  `json:"short_leverage,omitempty"`
	TargetVolPct         float64                  `json:"target_vol_pct,omitempty"`
	RebalanceDeadbandPct float64                  `json:"rebalance_deadband_pct,omitempty"`
	StopLossPct          float64                  `json:"stop_loss_pct,omitempty"`
	TrailingStopPct      float64                  `json:"trailing_stop_pct,omitempty"`
	ATRPeriod            int                      `json:"atr_period,omitempty"`
	ATRStopMult          float64                  `json:"atr_stop_mult,omitempty"`
	TakeProfitPct        float64                  `json:"take_profit_pct,omitempty"`
	FeeRate              float64                  `json:"fee_rate,omitempty"`
	SlippageRate         float64                  `json:"slippage_rate,omitempty"`
	AnnualDragPct        float64                  `json:"annual_drag_pct,omitempty"`
	DividendYieldPct     float64                  `json:"dividend_yield_pct,omitempty"`
}

type DynamicStateStat struct {
	ParamLabel    string  `json:"param_label"`
	Days          int     `json:"days"`
	CAGR          float64 `json:"cagr_pct"`
	MaxDD         float64 `json:"max_dd_pct"`
	BuyHoldCAGR   float64 `json:"bh_cagr_pct"`
	AvgExposure   float64 `json:"avg_exposure_pct"`
}

type DynamicStateGroup struct {
	StateKey   string             `json:"state_key"`
	StateLabel string             `json:"state_label"`
	BestIndex  int                `json:"best_index"`
	Points     []DynamicStateStat `json:"points"`
}

type RollingSlicePoint struct {
	TimeMs     int64     `json:"t"`
	DateLabel  string    `json:"date"`
	BestIndex  int       `json:"best_idx"`
	BestLabel  string    `json:"best_label"`
	CAGRs      []float64 `json:"cagrs"`
	MDDs       []float64 `json:"mdds"`
}

type FactorDynamicResponse struct {
	InstrumentID   string              `json:"instrument_id"`
	Interval       string              `json:"interval"`
	BarCount       int                 `json:"bar_count"`
	EngineID       string              `json:"engine_id"`
	EngineName     string              `json:"engine_name"`
	StateMode      string              `json:"state_mode"`
	WindowYears    int                 `json:"window_years"`
	ParamLabels    []string            `json:"param_labels"`
	CacheStatus    string              `json:"cache_status"`
	StateGroups    []DynamicStateGroup `json:"state_groups"`
	RollingSlices  []RollingSlicePoint `json:"rolling_slices"`
	HasStateSplit  bool                `json:"has_state_split"`
	SplitSummary   string              `json:"split_summary"`
}

type DynamicModeStatus struct {
	StateMode     string `json:"state_mode"`
	ModeLabel     string `json:"mode_label"`
	Status        string `json:"status"` // "up_to_date" | "needs_update" | "not_run" | "no_data"
	HasStateSplit bool   `json:"has_state_split"`
	SplitSummary  string `json:"split_summary,omitempty"`
}

type DynamicCoverageCell struct {
	InstrumentID  string              `json:"instrument_id"`
	Symbol        string              `json:"symbol"`
	EngineID      string              `json:"engine_id"`
	EngineName    string              `json:"engine_name"`
	StateMode     string              `json:"state_mode"`
	Status        string              `json:"status"` // "up_to_date" | "needs_update" | "not_run" | "no_data"
	HasStateSplit bool                `json:"has_state_split"`
	SplitSummary  string              `json:"split_summary,omitempty"`
	TotalBars     int                 `json:"total_bars"`
	Modes         []DynamicModeStatus `json:"modes"`
}

type DynamicCoverageResponse struct {
	GroupID        uint                   `json:"group_id"`
	GroupName      string                 `json:"group_name"`
	StateMode      string                 `json:"state_mode"`
	TotalCells     int                    `json:"total_cells"`
	CompletedCells int                    `json:"completed_cells"`
	CoveragePct    float64                `json:"coverage_pct"`
	Benchmarks     []string               `json:"benchmarks"`
	Items          []ResearchGroupItemDTO `json:"items"`
	EngineNames    []string               `json:"engine_names"`
	Cells          []DynamicCoverageCell  `json:"cells"`
}

func computeSimpleSMASeries(bars []resengine.Bar, period int) []float64 {
	n := len(bars)
	out := make([]float64, n)
	if n == 0 || period <= 0 {
		return out
	}
	sum := 0.0
	for i := 0; i < n; i++ {
		sum += bars[i].Close
		if i >= period {
			sum -= bars[i-period].Close
		}
		if i >= period-1 {
			out[i] = sum / float64(period)
		}
	}
	return out
}

func computeSimpleVolSeries(bars []resengine.Bar, period int) []float64 {
	n := len(bars)
	out := make([]float64, n)
	if n == 0 || period <= 1 {
		return out
	}
	rets := make([]float64, n)
	for i := 1; i < n; i++ {
		if bars[i-1].Close > 0 && bars[i].Close > 0 {
			rets[i] = math.Log(bars[i].Close / bars[i-1].Close)
		}
	}
	sum, sumSq := 0.0, 0.0
	scale := math.Sqrt(252.0) * 100.0
	for i := 1; i < n; i++ {
		r := rets[i]
		sum += r
		sumSq += r * r
		if i > period {
			old := rets[i-period]
			sum -= old
			sumSq -= old * old
		}
		if i >= period {
			mean := sum / float64(period)
			v := sumSq/float64(period) - mean*mean
			if v < 0 {
				v = 0
			}
			out[i] = math.Sqrt(v) * scale
		}
	}
	return out
}

func computeBucketStats(rets []float64, bhRets []float64, weights []float64) (days int, cagr float64, maxDD float64, bhCagr float64, avgExp float64) {
	days = len(rets)
	if days < 10 {
		return days, 0, 0, 0, 0
	}
	eq, peak := 1.0, 1.0
	bhEq := 1.0
	wSum := 0.0
	for i := 0; i < days; i++ {
		eq *= 1.0 + rets[i]
		if eq > peak {
			peak = eq
		}
		dd := (eq - peak) / peak * 100.0
		if dd < maxDD {
			maxDD = dd
		}
		bhEq *= 1.0 + bhRets[i]
		wSum += weights[i]
	}
	years := float64(days) / 252.0
	if years > 0.05 && eq > 0 {
		cagr = (math.Pow(eq, 1.0/years) - 1.0) * 100.0
	}
	if years > 0.05 && bhEq > 0 {
		bhCagr = (math.Pow(bhEq, 1.0/years) - 1.0) * 100.0
	}
	avgExp = wSum / float64(days)
	return days, math.Round(cagr*100) / 100, math.Round(maxDD*100) / 100, math.Round(bhCagr*100) / 100, math.Round(avgExp*10) / 10
}

func computeDynamicSpecHash(req FactorDynamicRequest) string {
	b, _ := json.Marshal(req)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func (s *Service) FactorDynamicAnalyze(ctx context.Context, userID uint, req FactorDynamicRequest) (*FactorDynamicResponse, error) {
	iv := strings.TrimSpace(req.Interval)
	if iv == "" {
		iv = "1d"
	}
	if req.StateMode == "" {
		req.StateMode = "sma200_pos"
	}
	if req.WindowYears <= 0 || req.WindowYears > 10 {
		req.WindowYears = 3
	}
	if req.LongLeverage <= 0 {
		req.LongLeverage = 1.0
	}
	req.Interval = iv

	bars, err := s.loadMultiEngineBars(ctx, userID, req.InstrumentID, req.VersionID, iv, 0, 0)
	if err != nil {
		return nil, err
	}
	if len(bars) < 260 {
		return nil, fmt.Errorf("標的 %s 資料不足（目前 %d 根，動態研究至少需 260 根）", req.InstrumentID, len(bars))
	}

	specHash := computeDynamicSpecHash(req)
	fullFP := computeBarsFingerprint(bars)

	var existing saasstore.ResearchDynamicRun
	if err := s.db.WithContext(ctx).
		Where("owner_user_id = ? AND spec_hash = ?", userID, specHash).
		First(&existing).Error; err == nil && existing.ID > 0 {
		if existing.BarCount == len(bars) && existing.DataFingerprint == fullFP {
			var cached FactorDynamicResponse
			if uErr := json.Unmarshal([]byte(existing.ResultJSON), &cached); uErr == nil {
				cached.CacheStatus = "cache_hit"
				return &cached, nil
			}
		}
	} else if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}

	// Precompute causal market state indicators
	sma200 := computeSimpleSMASeries(bars, 200)
	hv20 := computeSimpleVolSeries(bars, 20)
	hv120 := computeSimpleVolSeries(bars, 120)

	n := len(bars)
	stateLabels := map[string][2]string{
		"sma200_pos":   {"年線(200MA)上方", "年線(200MA)下方"},
		"sma200_slope": {"年線斜率 > 0 (上彎)", "年線斜率 ≤ 0 (下彎)"},
		"vol_regime":   {"低波平靜期", "高波警戒期 (HV20/120>1.25)"},
	}
	labels, ok := stateLabels[req.StateMode]
	if !ok {
		labels = stateLabels["sma200_pos"]
		req.StateMode = "sma200_pos"
	}

	// Build causal state mask per bar t using ONLY t-1 information!
	isStateA := make([]bool, n)
	validState := make([]bool, n)
	for t := 222; t < n; t++ {
		switch req.StateMode {
		case "sma200_slope":
			if sma200[t-1] > 0 && sma200[t-21] > 0 {
				validState[t] = true
				isStateA[t] = sma200[t-1] > sma200[t-21]
			}
		case "vol_regime":
			if hv120[t-1] > 1.0 {
				validState[t] = true
				isStateA[t] = !(hv20[t-1]/hv120[t-1] > 1.25)
			}
		default: // sma200_pos
			if sma200[t-1] > 0 {
				validState[t] = true
				isStateA[t] = bars[t-1].Close > sma200[t-1]
			}
		}
	}

	vals := req.ScanAxis.Values
	if len(vals) == 0 {
		vals = []float64{80}
	}
	paramLabels := make([]string, len(vals))
	allDailyRets := make([][]float64, len(vals))
	allBH := make([]float64, n)

	groupA := DynamicStateGroup{StateKey: "state_a", StateLabel: labels[0], Points: make([]DynamicStateStat, len(vals))}
	groupB := DynamicStateGroup{StateKey: "state_b", StateLabel: labels[1], Points: make([]DynamicStateStat, len(vals))}
	bestA, bestB := -999999.0, -999999.0

	for pIdx, v := range vals {
		paramLabels[pIdx] = formatFactorValue(v)
		u := req.BaseUnit
		u.Enabled = true
		setEngineFieldValue(&u, req.ScanAxis.Field, v)
		feeRate := req.FeeRate
		if feeRate < 0 {
			feeRate = 0
		}
		slippageRate := req.SlippageRate
		if slippageRate < 0 {
			slippageRate = 0
		}
		divYield := req.DividendYieldPct
		if divYield < 0 {
			divYield = 0
		}
		drag := req.AnnualDragPct
		if drag < 0 {
			drag = 0
		}
		effLev := req.LongLeverage
		if effLev <= 0 {
			effLev = 1.0
		}
		deadband := req.RebalanceDeadbandPct
		if deadband <= 0 {
			deadband = 15
		}
		spec := resengine.MultiEngineSpec{
			FusionMode:           resengine.FusionOR,
			Engines:              []resengine.EngineUnitSpec{u},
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
			AnnualDragPct:        drag,
			DividendYieldPct:     divYield,
			FeeRate:              feeRate,
			SlippageRate:         slippageRate,
		}
		sim := resengine.SimulateMultiEngine(bars, spec)
		curve := sim.EquityCurve
		rets := make([]float64, n)
		for t := 1; t < n; t++ {
			if curve[t-1].Equity > 0 {
				rets[t] = curve[t].Equity/curve[t-1].Equity - 1.0
			}
			if pIdx == 0 && curve[t-1].BuyHoldEquity > 0 {
				allBH[t] = curve[t].BuyHoldEquity/curve[t-1].BuyHoldEquity - 1.0
			}
		}
		allDailyRets[pIdx] = rets

		var rA, bhA, wA, rB, bhB, wB []float64
		for t := 222; t < n; t++ {
			if !validState[t] {
				continue
			}
			if isStateA[t] {
				rA = append(rA, rets[t])
				bhA = append(bhA, allBH[t])
				wA = append(wA, curve[t].WeightPct)
			} else {
				rB = append(rB, rets[t])
				bhB = append(bhB, allBH[t])
				wB = append(wB, curve[t].WeightPct)
			}
		}
		dA, cA, mA, bcA, eA := computeBucketStats(rA, bhA, wA)
		groupA.Points[pIdx] = DynamicStateStat{ParamLabel: paramLabels[pIdx], Days: dA, CAGR: cA, MaxDD: mA, BuyHoldCAGR: bcA, AvgExposure: eA}
		if cA > bestA {
			bestA = cA
			groupA.BestIndex = pIdx
		}

		dB, cB, mB, bcB, eB := computeBucketStats(rB, bhB, wB)
		groupB.Points[pIdx] = DynamicStateStat{ParamLabel: paramLabels[pIdx], Days: dB, CAGR: cB, MaxDD: mB, BuyHoldCAGR: bcB, AvgExposure: eB}
		if cB > bestB {
			bestB = cB
			groupB.BestIndex = pIdx
		}
	}

	// Rolling Time x Parameter Landscape (no artificial fixed year cuts!)
	winBars := req.WindowYears * 252
	stepBars := 63 // quarterly step
	startBar := 210 + winBars
	rolling := make([]RollingSlicePoint, 0, 64)
	if startBar < n {
		for t := startBar; t < n; t += stepBars {
			cagrs := make([]float64, len(vals))
			mdds := make([]float64, len(vals))
			bestIdx := 0
			bestC := -999999.0
			for pIdx := range vals {
				slice := allDailyRets[pIdx][t-winBars+1 : t+1]
				zeroW := make([]float64, len(slice))
				_, cg, md, _, _ := computeBucketStats(slice, slice, zeroW)
				cagrs[pIdx] = cg
				mdds[pIdx] = md
				if cg > bestC {
					bestC = cg
					bestIdx = pIdx
				}
			}
			rolling = append(rolling, RollingSlicePoint{
				TimeMs:    bars[t].TimeMs,
				DateLabel: resengineTimeStr(bars[t].TimeMs),
				BestIndex: bestIdx,
				BestLabel: paramLabels[bestIdx],
				CAGRs:     cagrs,
				MDDs:      mdds,
			})
		}
	}

	hasSplit := groupA.BestIndex != groupB.BestIndex
	splitSum := fmt.Sprintf("%s最佳=%s (+%.1f%%) ｜ %s最佳=%s (+%.1f%%)",
		labels[0], paramLabels[groupA.BestIndex], groupA.Points[groupA.BestIndex].CAGR,
		labels[1], paramLabels[groupB.BestIndex], groupB.Points[groupB.BestIndex].CAGR)

	resp := &FactorDynamicResponse{
		InstrumentID:  req.InstrumentID,
		Interval:      iv,
		BarCount:      n,
		EngineID:      req.EngineID,
		EngineName:    req.EngineName,
		StateMode:     req.StateMode,
		WindowYears:   req.WindowYears,
		ParamLabels:   paramLabels,
		CacheStatus:   "full_compute",
		StateGroups:   []DynamicStateGroup{groupA, groupB},
		RollingSlices: rolling,
		HasStateSplit: hasSplit,
		SplitSummary:  splitSum,
	}

	resBytes, _ := json.Marshal(resp)
	rec := saasstore.ResearchDynamicRun{
		OwnerUserID:     userID,
		SpecHash:        specHash,
		EngineID:        req.EngineID,
		EngineName:      req.EngineName,
		Symbol:          req.InstrumentID,
		Interval:        iv,
		StateMode:       req.StateMode,
		WindowYears:     req.WindowYears,
		DataFingerprint: fullFP,
		BarCount:        n,
		LastBarTimeMs:   bars[n-1].TimeMs,
		ResultJSON:      string(resBytes),
	}
	_ = s.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "owner_user_id"}, {Name: "spec_hash"}},
		DoUpdates: clause.AssignmentColumns([]string{"updated_at", "data_fingerprint", "bar_count", "last_bar_time_ms", "result_json"}),
	}).Create(&rec).Error

	return resp, nil
}

func resengineTimeStr(ms int64) string {
	return time.UnixMilli(ms).UTC().Format("2006-01")
}

var dynamicStateModeSpecs = []struct {
	Mode  string
	Label string
}{
	{Mode: "sma200_pos", Label: "年線位階"},
	{Mode: "sma200_slope", Label: "年線斜率"},
	{Mode: "vol_regime", Label: "高低波動"},
}

func (s *Service) FactorDynamicCoverage(ctx context.Context, userID uint, groupID uint, stateMode string) (*DynamicCoverageResponse, error) {
	group, err := s.resolveGroupForCoverage(ctx, userID, groupID)
	if err != nil {
		return nil, err
	}
	if stateMode == "" {
		stateMode = "all"
	}
	targetModes := dynamicStateModeSpecs
	if stateMode != "all" {
		targetModes = nil
		for _, m := range dynamicStateModeSpecs {
			if m.Mode == stateMode {
				targetModes = append(targetModes, m)
			}
		}
		if len(targetModes) == 0 {
			stateMode = "all"
			targetModes = dynamicStateModeSpecs
		}
	}

	coreEngines := defaultCoreFactorSpecs()
	if len(coreEngines) > 5 {
		coreEngines = coreEngines[:5]
	}

	resp := &DynamicCoverageResponse{
		GroupID:     group.ID,
		GroupName:   group.Name,
		StateMode:   stateMode,
		Benchmarks:  make([]string, 0, len(group.Items)),
		Items:       group.Items,
		EngineNames: make([]string, 0, len(coreEngines)),
		Cells:       make([]DynamicCoverageCell, 0, len(group.Items)*len(coreEngines)),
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
			cell := DynamicCoverageCell{
				InstrumentID: b.InstrumentID,
				Symbol:       b.Symbol,
				EngineID:     eng.ID,
				EngineName:   eng.Name,
				StateMode:    stateMode,
				TotalBars:    barCount,
				Modes:        make([]DynamicModeStatus, 0, len(targetModes)),
			}
			if barCount < 260 {
				cell.Status = "no_data"
				resp.Cells = append(resp.Cells, cell)
				continue
			}

			completedInCell := 0
			anySplit := false
			summaries := make([]string, 0, len(targetModes))
			for _, m := range targetModes {
				resp.TotalCells++
				ms := DynamicModeStatus{
					StateMode: m.Mode,
					ModeLabel: m.Label,
				}
				var row saasstore.ResearchDynamicRun
				err := s.db.WithContext(ctx).
					Where("owner_user_id = ? AND symbol = ? AND engine_id = ? AND state_mode = ?", userID, b.InstrumentID, eng.ID, m.Mode).
					Order("updated_at DESC").
					First(&row).Error
				if err != nil {
					ms.Status = "not_run"
				} else {
					var parsed FactorDynamicResponse
					_ = json.Unmarshal([]byte(row.ResultJSON), &parsed)
					ms.HasStateSplit = parsed.HasStateSplit
					ms.SplitSummary = parsed.SplitSummary
					if row.BarCount >= barCount {
						ms.Status = "up_to_date"
						resp.CompletedCells++
						completedInCell++
					} else {
						ms.Status = "needs_update"
					}
					if parsed.HasStateSplit {
						anySplit = true
					}
					if parsed.SplitSummary != "" {
						summaries = append(summaries, m.Label+": "+parsed.SplitSummary)
					}
				}
				cell.Modes = append(cell.Modes, ms)
			}

			cell.HasStateSplit = anySplit
			cell.SplitSummary = strings.Join(summaries, " | ")
			if completedInCell == len(targetModes) {
				cell.Status = "up_to_date"
			} else if completedInCell > 0 {
				cell.Status = "partial"
			} else {
				cell.Status = "not_run"
			}
			resp.Cells = append(resp.Cells, cell)
		}
	}
	if resp.TotalCells > 0 {
		resp.CoveragePct = math.Round((float64(resp.CompletedCells)/float64(resp.TotalCells))*1000) / 10
	}
	return resp, nil
}
