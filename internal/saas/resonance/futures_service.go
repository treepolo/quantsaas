package resonance

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	resengine "quantsaas/internal/resonance"
	saasstore "quantsaas/internal/saas/store"
)

type FuturesBacktestRequest struct {
	ContractType   string                        `json:"contract_type"` // "TMF" | "MTX" | "TX" | "NYF_0050"
	ExecMode       string                        `json:"exec_mode"`     // "next_day_open" | "after_hours_open"
	InitialCapital float64                       `json:"initial_capital"`
	ModelMode      string                        `json:"model_mode"`    // "single" | "tri_engine"
	ModelID        uint                          `json:"model_id"`      // when model_mode == "single"
	MRBoost        float64                       `json:"mr_boost"`      // when model_mode == "tri_engine" (default 0.35)
	UseMR3         bool                          `json:"use_mr3"`
	Sizing         resengine.FuturesSizingParams `json:"sizing"`
	StartTimeMs    int64                         `json:"start_time_ms,omitempty"`
	EndTimeMs      int64                         `json:"end_time_ms,omitempty"`
}

type FuturesBacktestAPIResponse struct {
	Spec    resengine.FuturesContractSpec    `json:"spec"`
	Summary resengine.FuturesBacktestSummary `json:"summary"`
	Bars    []resengine.FuturesBar           `json:"bars"`
	Equity  []resengine.FuturesEquityPoint   `json:"equity"`
	Trades  []resengine.FuturesTradeRecord   `json:"trades"`
	Yearly  map[int]float64                  `json:"yearly"`
}

func loadTXRollGaps() map[int64]float64 {
	out := make(map[int64]float64)
	candidates := []string{
		filepath.Join("data", "tx_roll_gaps.json"),
		`d:\量化交易\data\tx_roll_gaps.json`,
	}
	for _, p := range candidates {
		raw, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		var tmp map[string]float64
		if json.Unmarshal(raw, &tmp) == nil {
			for k, v := range tmp {
				if ms, err := strconv.ParseInt(k, 10, 64); err == nil {
					out[ms] = v
				}
			}
			return out
		}
	}
	return out
}

func (s *Service) RunFuturesBacktest(ctx context.Context, _ uint, req FuturesBacktestRequest) (*FuturesBacktestAPIResponse, error) {
	ct := strings.ToUpper(strings.TrimSpace(req.ContractType))
	if ct == "" {
		ct = "TMF"
	}
	execMode := strings.TrimSpace(req.ExecMode)
	if execMode == "" {
		execMode = resengine.FuturesExecNextDayOpen
	}

	var spec resengine.FuturesContractSpec
	var dbSymbol string
	switch ct {
	case "TMF":
		spec = resengine.SpecMicroTX(req.InitialCapital, execMode)
		dbSymbol = "TX_DAY"
	case "MTX":
		spec = resengine.SpecMicroTX(req.InitialCapital, execMode)
		spec.Symbol = "MTX"
		spec.Multiplier = 50.0
		dbSymbol = "TX_DAY"
	case "TX":
		spec = resengine.SpecMicroTX(req.InitialCapital, execMode)
		spec.Symbol = "TX"
		spec.Multiplier = 200.0
		dbSymbol = "TX_DAY"
	case "NYF_0050":
		spec = resengine.Spec0050Futures(req.InitialCapital)
		spec.ExecMode = resengine.FuturesExecNextDayOpen
		dbSymbol = "0050.TW"
	default:
		return nil, fmt.Errorf("不支援的期貨契約類型: %s", ct)
	}

	type klineRow struct {
		OpenTime int64
		Open     float64
		High     float64
		Low      float64
		Close    float64
	}
	var rows []klineRow
	if err := s.db.WithContext(ctx).
		Raw("SELECT open_time, open, high, low, close FROM k_lines WHERE symbol = ? AND interval = '1d' ORDER BY open_time ASC", dbSymbol).
		Scan(&rows).Error; err != nil {
		return nil, fmt.Errorf("讀取 %s 日線資料失敗: %w", dbSymbol, err)
	}
	if len(rows) < 220 {
		return nil, fmt.Errorf("%s 日線筆數不足 (%d)", dbSymbol, len(rows))
	}

	// Load separate TX_NIGHT bars when TX after-hours execution is selected
	ahByDay := make(map[string]klineRow)
	if dbSymbol == "TX_DAY" && spec.ExecMode == resengine.FuturesExecAfterHoursOpen {
		var ahRows []klineRow
		if err := s.db.WithContext(ctx).
			Raw("SELECT open_time, open, high, low, close FROM k_lines WHERE symbol = 'TX_NIGHT' AND interval = '1d' ORDER BY open_time ASC").
			Scan(&ahRows).Error; err == nil {
			for _, r := range ahRows {
				d := time.UnixMilli(r.OpenTime).UTC().Format("2006-01-02")
				ahByDay[d] = r
			}
		}
	}

	rollGaps := map[int64]float64{}
	if dbSymbol == "TX_DAY" {
		rollGaps = loadTXRollGaps()
	}

	allBars := make([]resengine.FuturesBar, 0, len(rows))
	for _, r := range rows {
		if req.EndTimeMs > 0 && r.OpenTime > req.EndTimeMs {
			continue
		}
		fb := resengine.FuturesBar{
			TimeMs: r.OpenTime,
			Open:   r.Open,
			High:   r.High,
			Low:    r.Low,
			Close:  r.Close,
		}
		if rg, ok := rollGaps[r.OpenTime]; ok {
			fb.Rolled = true
			fb.RollGap = rg
		}
		if len(ahByDay) > 0 {
			d := time.UnixMilli(r.OpenTime).UTC().Format("2006-01-02")
			if ah, ok := ahByDay[d]; ok {
				fb.AHOpen = ah.Open
				fb.AHHigh = ah.High
				fb.AHLow = ah.Low
				fb.AHClose = ah.Close
			}
		}
		allBars = append(allBars, fb)
	}

	// Apply start_time_ms with 220-bar pre-warmup so indicators are fully warmed up
	warmup := 160
	if req.StartTimeMs > 0 {
		cut := 0
		for i, b := range allBars {
			if b.TimeMs >= req.StartTimeMs {
				cut = i
				break
			}
		}
		st := cut - 220
		if st < 0 {
			st = 0
		}
		allBars = allBars[st:]
		if w := cut - st; w > warmup {
			warmup = w
		}
	}
	if len(allBars) < warmup+20 {
		return nil, fmt.Errorf("所選區間內有效 K 棒不足")
	}

	loadSavedParams := func(id uint) (resengine.Params, error) {
		var pStr string
		if err := s.db.WithContext(ctx).Raw("SELECT params_json FROM resonance_saved_models WHERE id = ?", id).Scan(&pStr).Error; err != nil || pStr == "" {
			return resengine.Params{}, fmt.Errorf("找不到模型 #%d", id)
		}
		var p resengine.Params
		if err := json.Unmarshal([]byte(pStr), &p); err != nil {
			return resengine.Params{}, err
		}
		return p, nil
	}

	var conv []float64
	switch strings.TrimSpace(req.ModelMode) {
	case "quad_futures":
		pF1, err1 := loadSavedParams(23)
		pF2, err2 := loadSavedParams(24)
		pF3, err3 := loadSavedParams(25)
		pF4, err4 := loadSavedParams(26)
		if err1 != nil || err2 != nil || err3 != nil || err4 != nil {
			return nil, fmt.Errorf("載入四引擎期貨專用模型失敗 (需模型 #23/#24/#25/#26)")
		}
		c1, r1, w1 := resengine.ExtractFuturesConviction(allBars, pF1)
		c2, r2, w2 := resengine.ExtractFuturesConviction(allBars, pF2)
		c3, r3, w3 := resengine.ExtractFuturesConviction(allBars, pF3)
		c4, r4, w4 := resengine.ExtractFuturesConviction(allBars, pF4)
		for _, w := range []int{w1, w2, w3, w4} {
			if w > warmup {
				warmup = w
			}
		}
		base := resengine.BlendFuturesConvictionsCausal(
			[][]float64{c1, c2, c3, c4},
			[][]float64{r1, r2, r3, r4},
			[]float64{1.2, 1.0, 0.8, 0.7},
			30, 2.5, 0.01,
		)
		var mr []float64
		if req.UseMR3 {
			mr = resengine.ExtractRSI2MRConviction(allBars, 3, 20, 65, 100, 10)
		} else {
			mr = resengine.ExtractRSI2MRConviction(allBars, 2, 12, 68, 150, 8)
		}
		mrb := req.MRBoost
		if mrb < 0 {
			mrb = 0
		}
		conv = make([]float64, len(base))
		for i := range base {
			v := base[i] + mrb*mr[i]
			if v > 1.0 {
				v = 1.0
			}
			if v < -1.0 {
				v = -1.0
			}
			conv[i] = v
		}
	case "tri_engine":
		pU1, err1 := loadSavedParams(17)
		pH6, err2 := loadSavedParams(21)
		pW6, err3 := loadSavedParams(19)
		pB2, err4 := loadSavedParams(16)
		if err1 != nil || err2 != nil || err3 != nil || err4 != nil {
			return nil, fmt.Errorf("載入三引擎基礎模型失敗 (需模型 #16/#17/#19/#21)")
		}
		cU1, rU1, _ := resengine.ExtractFuturesConviction(allBars, pU1)
		cH6, rH6, _ := resengine.ExtractFuturesConviction(allBars, pH6)
		cW6, rW6, _ := resengine.ExtractFuturesConviction(allBars, pW6)
		cB2, rB2, _ := resengine.ExtractFuturesConviction(allBars, pB2)
		base := resengine.BlendFuturesConvictionsCausal(
			[][]float64{cU1, cH6, cW6, cB2},
			[][]float64{rU1, rH6, rW6, rB2},
			[]float64{3.0, 5.0, 1.0, 1.0},
			30, 3.5, 0.01,
		)
		var mr []float64
		if req.UseMR3 {
			mr = resengine.ExtractRSI2MRConviction(allBars, 3, 20, 65, 100, 10)
		} else {
			mr = resengine.ExtractRSI2MRConviction(allBars, 2, 12, 68, 150, 8)
		}
		mrb := req.MRBoost
		if mrb < 0 {
			mrb = 0
		}
		conv = make([]float64, len(base))
		for i := range base {
			v := base[i] + mrb*mr[i]
			if v > 1.0 {
				v = 1.0
			}
			if v < -1.0 {
				v = -1.0
			}
			conv[i] = v
		}
	default:
		mid := req.ModelID
		if mid == 0 {
			mid = 21 // Default H6-Pro
		}
		p, err := loadSavedParams(mid)
		if err != nil {
			return nil, err
		}
		c, _, w := resengine.ExtractFuturesConviction(allBars, p)
		conv = c
		if w > warmup {
			warmup = w
		}
	}

	sz := req.Sizing
	if sz.VolLookback <= 0 {
		sz.VolLookback = 20
	}
	if sz.TargetVolPct <= 0 {
		sz.TargetVolPct = 35
	}
	if sz.MaxLongLev <= 0 {
		sz.MaxLongLev = 2.5
	}
	if sz.MaxShortLev <= 0 {
		sz.MaxShortLev = 2.0
	}
	if sz.ShortLevScale <= 0 {
		sz.ShortLevScale = 0.75
	}
	if sz.RebalDeadband <= 0 {
		sz.RebalDeadband = 0.20
	}
	if sz.MinConviction <= 0 {
		sz.MinConviction = 0.05
	}

	bt, err := resengine.RunFuturesFromConviction(allBars, spec, conv, sz, warmup, true)
	if err != nil {
		return nil, err
	}

	return &FuturesBacktestAPIResponse{
		Spec:    bt.Spec,
		Summary: bt.Summary,
		Bars:    allBars[warmup:],
		Equity:  bt.Equity,
		Trades:  bt.Trades,
		Yearly:  bt.Yearly,
	}, nil
}

type FuturesStrategyDTO struct {
	ID                  uint                             `json:"id"`
	CreatedAt           time.Time                        `json:"created_at"`
	UpdatedAt           time.Time                        `json:"updated_at"`
	Name                string                           `json:"name"`
	Notes               string                           `json:"notes"`
	Tags                string                           `json:"tags"`
	AssetTarget         string                           `json:"asset_target"`
	ContractType        string                           `json:"contract_type"`
	ExecMode            string                           `json:"exec_mode"`
	ModelMode           string                           `json:"model_mode"`
	Config              FuturesBacktestRequest           `json:"config"`
	Summary             resengine.FuturesBacktestSummary `json:"summary"`
	AnnualizedReturnPct float64                          `json:"annualized_return_pct"`
	MaxDrawdownPct      float64                          `json:"max_drawdown_pct"`
	CalmarRatio         float64                          `json:"calmar_ratio"`
	MinMaintRatio       float64                          `json:"min_maint_ratio"`
	MarginCallDays      int                              `json:"margin_call_days"`
}

type CreateFuturesStrategyRequest struct {
	Name        string                 `json:"name"`
	Notes       string                 `json:"notes"`
	Tags        string                 `json:"tags"`
	AssetTarget string                 `json:"asset_target,omitempty"`
	Config      FuturesBacktestRequest `json:"config"`
}

func (s *Service) ListFuturesStrategies(ctx context.Context, userID uint) ([]FuturesStrategyDTO, error) {
	var rows []saasstore.ResonanceFuturesStrategy
	if err := s.db.WithContext(ctx).
		Where("owner_user_id = ?", userID).
		Order("id DESC").
		Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]FuturesStrategyDTO, 0, len(rows))
	for _, r := range rows {
		out = append(out, toFuturesStrategyDTO(r))
	}
	return out, nil
}

func toFuturesSplitWindow(res *FuturesBacktestAPIResponse) *resengine.FuturesSplitWindow {
	if res == nil || len(res.Bars) == 0 {
		return nil
	}
	return &resengine.FuturesSplitWindow{
		StartDate:           time.UnixMilli(res.Bars[0].TimeMs).UTC().Format("2006-01-02"),
		EndDate:             time.UnixMilli(res.Bars[len(res.Bars)-1].TimeMs).UTC().Format("2006-01-02"),
		AnnualizedReturnPct: res.Summary.AnnualizedReturnPct,
		MaxDrawdownPct:      res.Summary.MaxDrawdownPct,
		CalmarRatio:         res.Summary.CalmarRatio,
		MaxUnderwaterMonths: res.Summary.MaxUnderwaterMonths,
		YearlyWinRatePct:    res.Summary.YearlyWinRatePct,
		WinRatePct:          res.Summary.WinRatePct,
		TradeCount:          res.Summary.TradeCount,
		AvgFloatLev:         res.Summary.AvgFloatLev,
		PeakFloatLev:        res.Summary.PeakFloatLev,
		MinMaintRatio:       res.Summary.MinMaintRatio,
		MarginCallDays:      res.Summary.MarginCallDays,
	}
}

func (s *Service) ComputeFuturesSplits(ctx context.Context, userID uint, cfg FuturesBacktestRequest) (*FuturesBacktestAPIResponse, *resengine.FuturesSplitSummaries, error) {
	primaryRes, err := s.RunFuturesBacktest(ctx, userID, cfg)
	if err != nil {
		return nil, nil, err
	}
	isNight := strings.TrimSpace(cfg.ExecMode) == resengine.FuturesExecAfterHoursOpen &&
		strings.ToUpper(strings.TrimSpace(cfg.ContractType)) != "NYF_0050"
	nightStartMs := time.Date(2017, 5, 16, 0, 0, 0, 0, time.UTC).UnixMilli()
	trainEndMs := time.Date(2004, 12, 31, 23, 59, 59, 0, time.UTC).UnixMilli()
	testStartMs := time.Date(2005, 1, 1, 0, 0, 0, 0, time.UTC).UnixMilli()

	splits := &resengine.FuturesSplitSummaries{}

	fullCfg := cfg
	fullCfg.StartTimeMs = 0
	fullCfg.EndTimeMs = 0
	if isNight {
		fullCfg.StartTimeMs = nightStartMs
	}
	if fullRes, err := s.RunFuturesBacktest(ctx, userID, fullCfg); err == nil {
		splits.Full = toFuturesSplitWindow(fullRes)
	}

	trainCfg := cfg
	trainCfg.StartTimeMs = 0
	trainCfg.EndTimeMs = trainEndMs
	if isNight {
		// 台指期夜盤於 2017/05 上線，2005 以前訓練期一律以同一日盤台指期契約實算
		trainCfg.ExecMode = resengine.FuturesExecNextDayOpen
	}
	if trRes, err := s.RunFuturesBacktest(ctx, userID, trainCfg); err == nil {
		splits.Train = toFuturesSplitWindow(trRes)
	}

	testCfg := cfg
	testCfg.StartTimeMs = testStartMs
	testCfg.EndTimeMs = 0
	if isNight {
		testCfg.StartTimeMs = nightStartMs
	}
	if teRes, err := s.RunFuturesBacktest(ctx, userID, testCfg); err == nil {
		splits.Test = toFuturesSplitWindow(teRes)
	}

	primaryRes.Summary.Splits = splits
	return primaryRes, splits, nil
}

func (s *Service) CreateFuturesStrategy(ctx context.Context, userID uint, req CreateFuturesStrategyRequest) (*FuturesStrategyDTO, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = fmt.Sprintf("%s 期貨策略", strings.ToUpper(strings.TrimSpace(req.Config.ContractType)))
	}
	res, _, err := s.ComputeFuturesSplits(ctx, userID, req.Config)
	if err != nil {
		return nil, fmt.Errorf("期貨策略實算失敗: %w", err)
	}
	cfgBytes, _ := json.Marshal(req.Config)
	sumBytes, _ := json.Marshal(res.Summary)
	at := strings.ToLower(strings.TrimSpace(req.AssetTarget))
	if at != "stock" && at != "futures" {
		at = "futures"
	}
	row := saasstore.ResonanceFuturesStrategy{
		OwnerUserID:         userID,
		Name:                name,
		Notes:               strings.TrimSpace(req.Notes),
		Tags:                strings.TrimSpace(req.Tags),
		AssetTarget:         at,
		ContractType:        res.Spec.Symbol,
		ExecMode:            res.Spec.ExecMode,
		ModelMode:           strings.TrimSpace(req.Config.ModelMode),
		ConfigJSON:          string(cfgBytes),
		SummaryJSON:         string(sumBytes),
		AnnualizedReturnPct: res.Summary.AnnualizedReturnPct,
		MaxDrawdownPct:      res.Summary.MaxDrawdownPct,
		CalmarRatio:         res.Summary.CalmarRatio,
		MinMaintRatio:       res.Summary.MinMaintRatio,
		MarginCallDays:      res.Summary.MarginCallDays,
	}
	if err := s.db.WithContext(ctx).Create(&row).Error; err != nil {
		return nil, err
	}
	dto := toFuturesStrategyDTO(row)
	return &dto, nil
}

func (s *Service) RefreshAllFuturesStrategies(ctx context.Context, userID uint) (int, error) {
	var rows []saasstore.ResonanceFuturesStrategy
	q := s.db.WithContext(ctx)
	if userID > 0 {
		q = q.Where("owner_user_id = ?", userID)
	}
	if err := q.Order("id ASC").Find(&rows).Error; err != nil {
		return 0, err
	}
	updated := 0
	for _, r := range rows {
		var cfg FuturesBacktestRequest
		if err := json.Unmarshal([]byte(r.ConfigJSON), &cfg); err != nil {
			continue
		}
		res, _, err := s.ComputeFuturesSplits(ctx, r.OwnerUserID, cfg)
		if err != nil {
			continue
		}
		sumBytes, _ := json.Marshal(res.Summary)
		if err := s.db.WithContext(ctx).
			Model(&saasstore.ResonanceFuturesStrategy{}).
			Where("id = ?", r.ID).
			Updates(map[string]any{
				"summary_json":          string(sumBytes),
				"annualized_return_pct": res.Summary.AnnualizedReturnPct,
				"max_drawdown_pct":      res.Summary.MaxDrawdownPct,
				"calmar_ratio":          res.Summary.CalmarRatio,
				"min_maint_ratio":       res.Summary.MinMaintRatio,
				"margin_call_days":      res.Summary.MarginCallDays,
			}).Error; err == nil {
			updated++
		}
	}
	return updated, nil
}

func (s *Service) DeleteFuturesStrategy(ctx context.Context, userID uint, id uint) error {
	res := s.db.WithContext(ctx).Where("id = ? AND owner_user_id = ?", id, userID).Delete(&saasstore.ResonanceFuturesStrategy{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return fmt.Errorf("找不到指定的期貨策略")
	}
	return nil
}

func toFuturesStrategyDTO(r saasstore.ResonanceFuturesStrategy) FuturesStrategyDTO {
	var cfg FuturesBacktestRequest
	_ = json.Unmarshal([]byte(r.ConfigJSON), &cfg)
	var sum resengine.FuturesBacktestSummary
	_ = json.Unmarshal([]byte(r.SummaryJSON), &sum)
	at := r.AssetTarget
	if at == "" {
		at = "futures"
	}
	return FuturesStrategyDTO{
		ID:                  r.ID,
		CreatedAt:           r.CreatedAt,
		UpdatedAt:           r.UpdatedAt,
		Name:                r.Name,
		Notes:               r.Notes,
		Tags:                r.Tags,
		AssetTarget:         at,
		ContractType:        r.ContractType,
		ExecMode:            r.ExecMode,
		ModelMode:           r.ModelMode,
		Config:              cfg,
		Summary:             sum,
		AnnualizedReturnPct: r.AnnualizedReturnPct,
		MaxDrawdownPct:      r.MaxDrawdownPct,
		CalmarRatio:         r.CalmarRatio,
		MinMaintRatio:       r.MinMaintRatio,
		MarginCallDays:      r.MarginCallDays,
	}
}
