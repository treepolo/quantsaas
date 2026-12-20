package resonance

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	resengine "quantsaas/internal/resonance"
	saasstore "quantsaas/internal/saas/store"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type RunAblationRequest struct {
	InstrumentID    string                    `json:"instrument_id"`
	VersionID       uint                      `json:"version_id"`
	SymbolLabel     string                    `json:"symbol_label"`
	Interval        string                    `json:"interval"`
	StartTimeMs     int64                     `json:"start_time_ms"`
	EndTimeMs       int64                     `json:"end_time_ms"`
	Label           string                    `json:"label"`
	Spec            resengine.MultiEngineSpec `json:"spec"`
	IncludeAblation bool                      `json:"include_ablation"`
}

type AblationVariantRow struct {
	Key            string              `json:"key"`
	Category       string              `json:"category"` // "baseline" | "solo_engine" | "loo_engine" | "loo_item"
	Label          string              `json:"label"`
	CacheStatus    string              `json:"cache_status"` // "cache_hit" | "incremental_resume" | "full_compute"
	ResumedBars    int                 `json:"resumed_bars"`
	Summary        resengine.Summary   `json:"summary"`
	AvgExposurePct float64             `json:"avg_exposure_pct"`
	DeltaCAGR      float64             `json:"delta_cagr_pct"`
	DeltaMDD       float64             `json:"delta_mdd_pct"`
	DeltaCalmar    float64             `json:"delta_calmar"`
	SpecHash       string              `json:"spec_hash"`
}

type RunAblationResponse struct {
	RunID           uint                        `json:"run_id"`
	CacheStatus     string                      `json:"cache_status"`
	ResumedBars     int                         `json:"resumed_bars"`
	BarCount        int                         `json:"bar_count"`
	Symbol          string                      `json:"symbol"`
	Interval        string                      `json:"interval"`
	SpecHash        string                      `json:"spec_hash"`
	Baseline        resengine.MultiEngineResult `json:"baseline"`
	AblationRows    []AblationVariantRow        `json:"ablation_rows,omitempty"`
}

type AblationRunDTO struct {
	ID                  uint                        `json:"id"`
	UpdatedAt           string                      `json:"updated_at"`
	SpecHash            string                      `json:"spec_hash"`
	Label               string                      `json:"label"`
	Symbol              string                      `json:"symbol"`
	Interval            string                      `json:"interval"`
	StartTimeMs         int64                       `json:"start_time_ms"`
	EndTimeMs           int64                       `json:"end_time_ms"`
	BarCount            int                         `json:"bar_count"`
	FirstBarTimeMs      int64                       `json:"first_bar_time_ms"`
	LastBarTimeMs       int64                       `json:"last_bar_time_ms"`
	Spec                resengine.MultiEngineSpec   `json:"spec"`
	Summary             resengine.Summary           `json:"summary"`
	AblationRows        []AblationVariantRow        `json:"ablation_rows,omitempty"`
	AnnualizedReturnPct float64                     `json:"annualized_return_pct"`
	MaxDrawdownPct      float64                     `json:"max_drawdown_pct"`
	CalmarRatio         float64                     `json:"calmar_ratio"`
	TradeCount          int                         `json:"trade_count"`
}

type MultiEngineSearchRequest struct {
	InstrumentID  string                              `json:"instrument_id"`
	VersionID     uint                                `json:"version_id"`
	SymbolLabel   string                              `json:"symbol_label"`
	Interval      string                              `json:"interval"`
	StartTimeMs   int64                               `json:"start_time_ms"`
	EndTimeMs     int64                               `json:"end_time_ms"`
	TrainCutoffMs int64                               `json:"train_cutoff_ms"`
	TrainRatio    float64                             `json:"train_ratio"`
	MaxCandidates int                                 `json:"max_candidates"`
	Objective     string                              `json:"objective,omitempty"` // "calmar" | "annualized_return" | "total_return" | "sharpe"
	MinTrades     int                                 `json:"min_trades,omitempty"`
	MaxDDLimitPct float64                             `json:"max_dd_limit_pct,omitempty"`
	Spec          resengine.MultiEngineSpec           `json:"spec"`
	FusionModes   []resengine.FusionMode              `json:"fusion_modes,omitempty"`
	Directions    []string                            `json:"directions,omitempty"`
	BehaviorSpace map[string]resengine.TriStateParam  `json:"behavior_space,omitempty"`
}

type MultiEngineSearchCandidate struct {
	Rank       int                       `json:"rank"`
	SpecHash   string                    `json:"spec_hash"`
	Spec       resengine.MultiEngineSpec `json:"spec"`
	Train      resengine.Summary         `json:"train"`
	Test       resengine.Summary         `json:"test"`
	Full       resengine.Summary         `json:"full"`
	Score      float64                   `json:"score"`
}

type MultiEngineSearchResponse struct {
	TotalEvaluated int                          `json:"total_evaluated"`
	SplitTimeMs    int64                        `json:"split_time_ms"`
	Candidates     []MultiEngineSearchCandidate `json:"candidates"`
}

func (s *Service) loadMultiEngineBars(
	ctx context.Context,
	userID uint,
	instID string,
	versionID uint,
	interval string,
	startMs int64,
	endMs int64,
) ([]resengine.Bar, error) {
	iv := strings.TrimSpace(interval)
	if iv == "" {
		iv = "1d"
	}
	if startMs <= 0 {
		startMs = 1
	}
	if endMs <= 0 {
		endMs = time.Now().Add(24 * time.Hour).UnixMilli()
	}
	rawBars, err := s.marketData.MarketChartBars(ctx, userID, strings.TrimSpace(instID), versionID, iv, startMs, endMs, 50000)
	if err != nil {
		return nil, err
	}
	if len(rawBars) < 30 {
		return nil, fmt.Errorf("標的 %s K 線筆數不足（目前 %d 根，至少需 30 根）", instID, len(rawBars))
	}
	bars := make([]resengine.Bar, len(rawBars))
	for i, b := range rawBars {
		bars[i] = resengine.Bar{
			TimeMs: b.OpenTime,
			Open:   b.Open,
			High:   b.High,
			Low:    b.Low,
			Close:  b.Close,
			Volume: b.Volume,
		}
	}
	return bars, nil
}

func computeSpecKeyHash(instID string, versionID uint, interval string, startMs int64, endMs int64, spec resengine.MultiEngineSpec) string {
	payload := struct {
		InstrumentID string                    `json:"instrument_id"`
		VersionID    uint                      `json:"version_id"`
		Interval     string                    `json:"interval"`
		StartTimeMs  int64                     `json:"start_time_ms"`
		EndTimeMs    int64                     `json:"end_time_ms"`
		Spec         resengine.MultiEngineSpec `json:"spec"`
	}{
		InstrumentID: strings.TrimSpace(instID),
		VersionID:    versionID,
		Interval:     strings.TrimSpace(interval),
		StartTimeMs:  startMs,
		EndTimeMs:    endMs,
		Spec:         spec,
	}
	b, _ := json.Marshal(payload)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func computeBarsFingerprint(bars []resengine.Bar) string {
	h := sha256.New()
	var buf [40]byte
	for _, b := range bars {
		binary.LittleEndian.PutUint64(buf[0:8], uint64(b.TimeMs))
		binary.LittleEndian.PutUint64(buf[8:16], math.Float64bits(b.Open))
		binary.LittleEndian.PutUint64(buf[16:24], math.Float64bits(b.High))
		binary.LittleEndian.PutUint64(buf[24:32], math.Float64bits(b.Low))
		binary.LittleEndian.PutUint64(buf[32:40], math.Float64bits(b.Close))
		_, _ = h.Write(buf[:])
	}
	return hex.EncodeToString(h.Sum(nil))
}

func (s *Service) runOrResumeMultiEngine(
	ctx context.Context,
	userID uint,
	instID string,
	versionID uint,
	interval string,
	startMs int64,
	endMs int64,
	label string,
	bars []resengine.Bar,
	spec resengine.MultiEngineSpec,
	ablationRows []AblationVariantRow,
) (uint, string, int, string, resengine.MultiEngineResult, error) {
	specHash := computeSpecKeyHash(instID, versionID, interval, startMs, endMs, spec)
	fullFP := computeBarsFingerprint(bars)

	var existing saasstore.ResearchAblationRun
	err := s.db.WithContext(ctx).
		Where("owner_user_id = ? AND spec_hash = ?", userID, specHash).
		First(&existing).Error

	cacheStatus := "full_compute"
	resumedBars := len(bars)
	var result resengine.MultiEngineResult

	if err == nil && existing.ID > 0 {
		if existing.BarCount == len(bars) && existing.DataFingerprint == fullFP {
			var cached resengine.MultiEngineResult
			if uErr := json.Unmarshal([]byte(existing.ResultJSON), &cached); uErr == nil {
				cacheStatus = "cache_hit"
				resumedBars = 0
				result = cached
				if len(ablationRows) > 0 {
					abJSON, _ := json.Marshal(ablationRows)
					_ = s.db.WithContext(ctx).Model(&saasstore.ResearchAblationRun{}).
						Where("id = ?", existing.ID).
						Update("ablation_json", string(abJSON)).Error
				}
				return existing.ID, cacheStatus, resumedBars, specHash, result, nil
			}
		} else if existing.BarCount > 0 && existing.BarCount < len(bars) {
			prefixFP := computeBarsFingerprint(bars[:existing.BarCount])
			if existing.DataFingerprint == prefixFP {
				var prev resengine.MultiEngineResult
				if uErr := json.Unmarshal([]byte(existing.ResultJSON), &prev); uErr == nil {
					cacheStatus = "incremental_resume"
					resumedBars = len(bars) - existing.BarCount
					result = resengine.ResumeMultiEngine(prev, bars, spec)
				}
			}
		}
	} else if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return 0, "", 0, "", resengine.MultiEngineResult{}, err
	}

	if cacheStatus == "full_compute" {
		result = resengine.SimulateMultiEngine(bars, spec)
	}

	specBytes, _ := json.Marshal(spec)
	sumBytes, _ := json.Marshal(result.Summary)
	resBytes, _ := json.Marshal(result)
	var abStr string
	if len(ablationRows) > 0 {
		abBytes, _ := json.Marshal(ablationRows)
		abStr = string(abBytes)
	} else if existing.AblationJSON != "" {
		abStr = existing.AblationJSON
	}

	if strings.TrimSpace(label) == "" {
		label = fmt.Sprintf("%s (%s)", instID, spec.FusionMode)
	}

	record := saasstore.ResearchAblationRun{
		OwnerUserID:         userID,
		SpecHash:            specHash,
		Label:               label,
		Symbol:              strings.TrimSpace(instID),
		Interval:            strings.TrimSpace(interval),
		StartTimeMs:         startMs,
		EndTimeMs:           endMs,
		DataFingerprint:     fullFP,
		BarCount:            len(bars),
		FirstBarTimeMs:      bars[0].TimeMs,
		LastBarTimeMs:       bars[len(bars)-1].TimeMs,
		SpecJSON:            string(specBytes),
		SummaryJSON:         string(sumBytes),
		ResultJSON:          string(resBytes),
		AblationJSON:        abStr,
		AnnualizedReturnPct: result.Summary.AnnualizedReturnPct,
		MaxDrawdownPct:      result.Summary.MaxDrawdownPct,
		CalmarRatio:         result.Summary.CalmarRatio,
		TradeCount:          result.Summary.TradeCount,
	}

	if err := s.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "owner_user_id"}, {Name: "spec_hash"}},
		DoUpdates: clause.AssignmentColumns([]string{"updated_at", "label", "data_fingerprint", "bar_count", "first_bar_time_ms", "last_bar_time_ms", "spec_json", "summary_json", "result_json", "ablation_json", "annualized_return_pct", "max_drawdown_pct", "calmar_ratio", "trade_count"}),
	}).Create(&record).Error; err != nil {
		return 0, "", 0, "", resengine.MultiEngineResult{}, err
	}

	var savedID uint
	_ = s.db.WithContext(ctx).Model(&saasstore.ResearchAblationRun{}).
		Select("id").
		Where("owner_user_id = ? AND spec_hash = ?", userID, specHash).
		Scan(&savedID).Error

	return savedID, cacheStatus, resumedBars, specHash, result, nil
}

func cloneMultiEngineSpec(spec resengine.MultiEngineSpec) resengine.MultiEngineSpec {
	out := spec
	out.Engines = make([]resengine.EngineUnitSpec, len(spec.Engines))
	copy(out.Engines, spec.Engines)
	return out
}

func (s *Service) RunAblationStudy(ctx context.Context, userID uint, req RunAblationRequest) (*RunAblationResponse, error) {
	iv := strings.TrimSpace(req.Interval)
	if iv == "" {
		iv = "1d"
	}
	bars, err := s.loadMultiEngineBars(ctx, userID, req.InstrumentID, req.VersionID, iv, req.StartTimeMs, req.EndTimeMs)
	if err != nil {
		return nil, err
	}

	// 1. Run baseline
	baseID, baseStatus, baseResumed, baseHash, baseRes, err := s.runOrResumeMultiEngine(
		ctx, userID, req.InstrumentID, req.VersionID, iv, req.StartTimeMs, req.EndTimeMs,
		req.Label, bars, req.Spec, nil,
	)
	if err != nil {
		return nil, err
	}

	resp := &RunAblationResponse{
		RunID:       baseID,
		CacheStatus: baseStatus,
		ResumedBars: baseResumed,
		BarCount:    len(bars),
		Symbol:      req.InstrumentID,
		Interval:    iv,
		SpecHash:    baseHash,
		Baseline:    baseRes,
	}

	if !req.IncludeAblation {
		return resp, nil
	}

	rows := []AblationVariantRow{{
		Key:            "baseline",
		Category:       "baseline",
		Label:          "完整組合（基準）",
		CacheStatus:    baseStatus,
		ResumedBars:    baseResumed,
		Summary:        baseRes.Summary,
		AvgExposurePct: baseRes.AvgExposurePct,
		SpecHash:       baseHash,
	}}

	addVariant := func(key, cat, label string, varSpec resengine.MultiEngineSpec) {
		_, st, rBars, vHash, vRes, vErr := s.runOrResumeMultiEngine(
			ctx, userID, req.InstrumentID, req.VersionID, iv, req.StartTimeMs, req.EndTimeMs,
			fmt.Sprintf("%s · %s", req.Label, label), bars, varSpec, nil,
		)
		if vErr != nil {
			return
		}
		rows = append(rows, AblationVariantRow{
			Key:            key,
			Category:       cat,
			Label:          label,
			CacheStatus:    st,
			ResumedBars:    rBars,
			Summary:        vRes.Summary,
			AvgExposurePct: vRes.AvgExposurePct,
			DeltaCAGR:      math.Round((vRes.Summary.AnnualizedReturnPct-baseRes.Summary.AnnualizedReturnPct)*100) / 100,
			DeltaMDD:       math.Round((vRes.Summary.MaxDrawdownPct-baseRes.Summary.MaxDrawdownPct)*100) / 100,
			DeltaCalmar:    math.Round((vRes.Summary.CalmarRatio-baseRes.Summary.CalmarRatio)*100) / 100,
			SpecHash:       vHash,
		})
	}

	// Count enabled engines
	enabledIdx := make([]int, 0, len(req.Spec.Engines))
	for i, e := range req.Spec.Engines {
		if e.Enabled {
			enabledIdx = append(enabledIdx, i)
		}
	}

	// 2. Solo engines + Leave-One-Out engines
	for _, idx := range enabledIdx {
		eng := req.Spec.Engines[idx]
		if len(enabledIdx) > 1 {
			solo := cloneMultiEngineSpec(req.Spec)
			for j := range solo.Engines {
				solo.Engines[j].Enabled = j == idx
			}
			addVariant("solo_"+eng.ID, "solo_engine", "單獨存在："+eng.Name, solo)

			loo := cloneMultiEngineSpec(req.Spec)
			loo.Engines[idx].Enabled = false
			addVariant("loo_"+eng.ID, "loo_engine", "移除此引擎："+eng.Name, loo)
		}

		// 3. Leave-One-Out items inside this engine
		if eng.DownsideVolPeriod.IsActive() && eng.CalmVolCapPct.IsActive() {
			sp := cloneMultiEngineSpec(req.Spec)
			sp.Engines[idx].CalmVolCapPct.Mode = resengine.TriStateOff
			addVariant("loo_dnvol_"+eng.ID, "loo_item", eng.Name+"：關閉下行波動門檻", sp)
		}
		if eng.RelVolShortPeriod.IsActive() && eng.RelVolLongPeriod.IsActive() && eng.RelVolRatioCap.IsActive() {
			sp := cloneMultiEngineSpec(req.Spec)
			sp.Engines[idx].RelVolRatioCap.Mode = resengine.TriStateOff
			addVariant("loo_relvol_"+eng.ID, "loo_item", eng.Name+"：關閉相對波動防護", sp)
		}
		if eng.IBSThreshold.IsActive() {
			sp := cloneMultiEngineSpec(req.Spec)
			sp.Engines[idx].IBSThreshold.Mode = resengine.TriStateOff
			addVariant("loo_ibs_"+eng.ID, "loo_item", eng.Name+"：關閉 IBS 抄底", sp)
		}
		if eng.BearReboundRSI2.IsActive() {
			sp := cloneMultiEngineSpec(req.Spec)
			sp.Engines[idx].BearReboundRSI2.Mode = resengine.TriStateOff
			addVariant("loo_rsi2_"+eng.ID, "loo_item", eng.Name+"：關閉 RSI(2) 抄底", sp)
		}
		if eng.FastEntryEnabled {
			sp := cloneMultiEngineSpec(req.Spec)
			sp.Engines[idx].FastEntryEnabled = false
			addVariant("loo_fast_"+eng.ID, "loo_item", eng.Name+"：關閉快進點火", sp)
		}
	}

	// Save ablation rows onto baseline record
	abJSON, _ := json.Marshal(rows)
	_ = s.db.WithContext(ctx).Model(&saasstore.ResearchAblationRun{}).
		Where("id = ?", baseID).
		Update("ablation_json", string(abJSON)).Error

	resp.AblationRows = rows
	return resp, nil
}

func (s *Service) ListAblationRuns(ctx context.Context, userID uint, limit int) ([]AblationRunDTO, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	var rows []saasstore.ResearchAblationRun
	if err := s.db.WithContext(ctx).
		Where("owner_user_id = ?", userID).
		Order("updated_at DESC").
		Limit(limit).
		Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]AblationRunDTO, 0, len(rows))
	for _, r := range rows {
		var spec resengine.MultiEngineSpec
		var sum resengine.Summary
		var ab []AblationVariantRow
		_ = json.Unmarshal([]byte(r.SpecJSON), &spec)
		_ = json.Unmarshal([]byte(r.SummaryJSON), &sum)
		if r.AblationJSON != "" {
			_ = json.Unmarshal([]byte(r.AblationJSON), &ab)
		}
		out = append(out, AblationRunDTO{
			ID:                  r.ID,
			UpdatedAt:           r.UpdatedAt.Format("2006-01-02 15:04:05"),
			SpecHash:            r.SpecHash,
			Label:               r.Label,
			Symbol:              r.Symbol,
			Interval:            r.Interval,
			StartTimeMs:         r.StartTimeMs,
			EndTimeMs:           r.EndTimeMs,
			BarCount:            r.BarCount,
			FirstBarTimeMs:      r.FirstBarTimeMs,
			LastBarTimeMs:       r.LastBarTimeMs,
			Spec:                spec,
			Summary:             sum,
			AblationRows:        ab,
			AnnualizedReturnPct: r.AnnualizedReturnPct,
			MaxDrawdownPct:      r.MaxDrawdownPct,
			CalmarRatio:         r.CalmarRatio,
			TradeCount:          r.TradeCount,
		})
	}
	return out, nil
}

func (s *Service) DeleteAblationRun(ctx context.Context, userID uint, id uint) error {
	return s.db.WithContext(ctx).
		Where("owner_user_id = ? AND id = ?", userID, id).
		Delete(&saasstore.ResearchAblationRun{}).Error
}

func expandTriStateValues(p resengine.TriStateParam) []float64 {
	if p.Mode != resengine.TriStateSearch {
		return []float64{p.FixedValue}
	}
	if len(p.SearchValues) > 0 {
		return p.SearchValues
	}
	return []float64{p.FixedValue}
}

func (s *Service) SearchMultiEngine(ctx context.Context, userID uint, req MultiEngineSearchRequest) (*MultiEngineSearchResponse, error) {
	iv := strings.TrimSpace(req.Interval)
	if iv == "" {
		iv = "1d"
	}
	bars, err := s.loadMultiEngineBars(ctx, userID, req.InstrumentID, req.VersionID, iv, req.StartTimeMs, req.EndTimeMs)
	if err != nil {
		return nil, err
	}
	splitIdx := resengine.SplitBarIndexByCutoff(bars, req.TrainCutoffMs, req.TrainRatio)
	if splitIdx < 40 || splitIdx >= len(bars)-10 {
		splitIdx = len(bars) * 2 / 3
	}
	trainBars := bars[:splitIdx]
	testBars := bars[splitIdx:]

	// Collect search axes across all enabled engines
	type axisSetter struct {
		vals []float64
		set  func(sp *resengine.MultiEngineSpec, v float64)
	}
	axes := make([]axisSetter, 0, 16)
	for idx, eng := range req.Spec.Engines {
		if !eng.Enabled {
			continue
		}
		eIdx := idx
		addAxis := func(tp resengine.TriStateParam, fn func(e *resengine.EngineUnitSpec, v float64)) {
			if tp.Mode == resengine.TriStateSearch && len(tp.SearchValues) > 1 {
				vals := tp.SearchValues
				axes = append(axes, axisSetter{
					vals: vals,
					set:  func(sp *resengine.MultiEngineSpec, v float64) { fn(&sp.Engines[eIdx], v) },
				})
			}
		}
		addAxis(eng.FastMAPeriod, func(e *resengine.EngineUnitSpec, v float64) { e.FastMAPeriod.FixedValue = v })
		addAxis(eng.MidMAPeriod, func(e *resengine.EngineUnitSpec, v float64) { e.MidMAPeriod.FixedValue = v })
		addAxis(eng.SlowMAPeriod, func(e *resengine.EngineUnitSpec, v float64) { e.SlowMAPeriod.FixedValue = v })
		addAxis(eng.ExitConfirmBars, func(e *resengine.EngineUnitSpec, v float64) { e.ExitConfirmBars.FixedValue = v })
		addAxis(eng.DownsideVolPeriod, func(e *resengine.EngineUnitSpec, v float64) { e.DownsideVolPeriod.FixedValue = v })
		addAxis(eng.CalmVolCapPct, func(e *resengine.EngineUnitSpec, v float64) { e.CalmVolCapPct.FixedValue = v })
		addAxis(eng.RelVolShortPeriod, func(e *resengine.EngineUnitSpec, v float64) { e.RelVolShortPeriod.FixedValue = v })
		addAxis(eng.RelVolLongPeriod, func(e *resengine.EngineUnitSpec, v float64) { e.RelVolLongPeriod.FixedValue = v })
		addAxis(eng.RelVolRatioCap, func(e *resengine.EngineUnitSpec, v float64) { e.RelVolRatioCap.FixedValue = v })
		addAxis(eng.RelVolGuardMAPer, func(e *resengine.EngineUnitSpec, v float64) { e.RelVolGuardMAPer.FixedValue = v })
		addAxis(eng.IBSThreshold, func(e *resengine.EngineUnitSpec, v float64) { e.IBSThreshold.FixedValue = v })
		addAxis(eng.BearReboundRSI2, func(e *resengine.EngineUnitSpec, v float64) { e.BearReboundRSI2.FixedValue = v })
		addAxis(eng.RSIPeriod, func(e *resengine.EngineUnitSpec, v float64) { e.RSIPeriod.FixedValue = v })
		addAxis(eng.RSIOversold, func(e *resengine.EngineUnitSpec, v float64) { e.RSIOversold.FixedValue = v })
		addAxis(eng.RSIOverbought, func(e *resengine.EngineUnitSpec, v float64) { e.RSIOverbought.FixedValue = v })
		addAxis(eng.MACDFast, func(e *resengine.EngineUnitSpec, v float64) { e.MACDFast.FixedValue = v })
		addAxis(eng.MACDSlow, func(e *resengine.EngineUnitSpec, v float64) { e.MACDSlow.FixedValue = v })
		addAxis(eng.MACDSignal, func(e *resengine.EngineUnitSpec, v float64) { e.MACDSignal.FixedValue = v })
		addAxis(eng.KDJPeriod, func(e *resengine.EngineUnitSpec, v float64) { e.KDJPeriod.FixedValue = v })
		addAxis(eng.KDJLow, func(e *resengine.EngineUnitSpec, v float64) { e.KDJLow.FixedValue = v })
		addAxis(eng.KDJHigh, func(e *resengine.EngineUnitSpec, v float64) { e.KDJHigh.FixedValue = v })
		addAxis(eng.BOLLPeriod, func(e *resengine.EngineUnitSpec, v float64) { e.BOLLPeriod.FixedValue = v })
		addAxis(eng.BOLLStdDev, func(e *resengine.EngineUnitSpec, v float64) { e.BOLLStdDev.FixedValue = v })
		addAxis(eng.BiasThresholdPct, func(e *resengine.EngineUnitSpec, v float64) { e.BiasThresholdPct.FixedValue = v })
		addAxis(eng.DivergenceLookback, func(e *resengine.EngineUnitSpec, v float64) { e.DivergenceLookback.FixedValue = v })
		addAxis(eng.SlopeLookback, func(e *resengine.EngineUnitSpec, v float64) { e.SlopeLookback.FixedValue = v })
	}

	// Behavior layer axes (default participating in search when mode == "search")
	for key, tp := range req.BehaviorSpace {
		if tp.Mode == resengine.TriStateSearch && len(tp.SearchValues) > 0 {
			bKey := key
			axes = append(axes, axisSetter{
				vals: tp.SearchValues,
				set:  func(sp *resengine.MultiEngineSpec, v float64) { setBehaviorFieldValue(sp, bKey, v) },
			})
		} else if tp.Mode == resengine.TriStateFixed {
			setBehaviorFieldValue(&req.Spec, key, tp.FixedValue)
		} else if tp.Mode == resengine.TriStateOff {
			if key == "long_leverage" {
				req.Spec.LongLeverage = 1.0
			} else {
				setBehaviorFieldValue(&req.Spec, key, 0)
			}
		}
	}

	maxCand := req.MaxCandidates
	if maxCand <= 0 || maxCand > 500 {
		maxCand = 120
	}

	baseSpec := cloneMultiEngineSpec(req.Spec)
	specs := []resengine.MultiEngineSpec{baseSpec}
	if len(req.FusionModes) > 1 {
		expanded := make([]resengine.MultiEngineSpec, 0, len(req.FusionModes))
		for _, fm := range req.FusionModes {
			cp := cloneMultiEngineSpec(baseSpec)
			cp.FusionMode = fm
			expanded = append(expanded, cp)
		}
		specs = expanded
	}
	if len(req.Directions) > 1 {
		expanded := make([]resengine.MultiEngineSpec, 0, len(specs)*len(req.Directions))
		for _, sp := range specs {
			for _, d := range req.Directions {
				cp := cloneMultiEngineSpec(sp)
				cp.Direction = d
				expanded = append(expanded, cp)
			}
		}
		specs = expanded
	} else if len(req.Directions) == 1 {
		for k := range specs {
			specs[k].Direction = req.Directions[0]
		}
	}
	for _, ax := range axes {
		next := make([]resengine.MultiEngineSpec, 0, len(specs)*len(ax.vals))
		for _, sp := range specs {
			for _, v := range ax.vals {
				cp := cloneMultiEngineSpec(sp)
				ax.set(&cp, v)
				next = append(next, cp)
				if len(next) >= maxCand*3 {
					break
				}
			}
			if len(next) >= maxCand*3 {
				break
			}
		}
		specs = next
	}
	if len(specs) > maxCand {
		step := float64(len(specs)) / float64(maxCand)
		sampled := make([]resengine.MultiEngineSpec, 0, maxCand)
		for k := 0; k < maxCand; k++ {
			sampled = append(sampled, specs[int(float64(k)*step)])
		}
		specs = sampled
	}

	cands := make([]MultiEngineSearchCandidate, 0, len(specs))
	for _, sp := range specs {
		trRes := resengine.SimulateMultiEngine(trainBars, sp)
		if req.MinTrades > 0 && trRes.Summary.TradeCount < req.MinTrades {
			continue
		}
		if req.MaxDDLimitPct > 0 && math.Abs(trRes.Summary.MaxDrawdownPct) > req.MaxDDLimitPct {
			continue
		}
		teRes := resengine.SimulateMultiEngine(testBars, sp)
		fuRes := resengine.SimulateMultiEngine(bars, sp)
		var score float64
		switch strings.ToLower(strings.TrimSpace(req.Objective)) {
		case "annualized_return", "cagr":
			score = trRes.Summary.AnnualizedReturnPct
		case "total_return", "return":
			score = trRes.Summary.TotalReturnPct
		default: // "calmar"
			score = trRes.Summary.CalmarRatio
		}
		cands = append(cands, MultiEngineSearchCandidate{
			SpecHash: sp.SpecHash(),
			Spec:     sp,
			Train:    trRes.Summary,
			Test:     teRes.Summary,
			Full:     fuRes.Summary,
			Score:    math.Round(score*100) / 100,
		})
	}
	sort.Slice(cands, func(i, j int) bool { return cands[i].Score > cands[j].Score })
	if len(cands) > 30 {
		cands = cands[:30]
	}
	for i := range cands {
		cands[i].Rank = i + 1
	}

	return &MultiEngineSearchResponse{
		TotalEvaluated: len(specs),
		SplitTimeMs:    bars[splitIdx].TimeMs,
		Candidates:     cands,
	}, nil
}
