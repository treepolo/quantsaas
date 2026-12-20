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
	ModelMode      string                          `json:"model_mode"`    // "single" | "tri_engine" | "quad_futures" | "quad_futures_v2" | "tri_regime_v1"
	ModelID        uint                            `json:"model_id"`      // when model_mode == "single"
	MRBoost        float64                         `json:"mr_boost"`      // when model_mode == "tri_engine" (default 0.35)
	UseMR3         bool                            `json:"use_mr3"`
	TriRegime      *resengine.TriRegimeBlendParams `json:"tri_regime,omitempty"`
	Sizing         resengine.FuturesSizingParams   `json:"sizing"`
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

func isTXContract(ct string) bool {
	switch strings.ToUpper(strings.TrimSpace(ct)) {
	case "TMF", "MTX", "TX":
		return true
	default:
		return false
	}
}

func nightSymbolForContract(ct string) string {
	switch strings.ToUpper(strings.TrimSpace(ct)) {
	case "TMF", "MTX", "TX":
		return "TX_NIGHT"
	case "NYF_0050":
		return "NYF_NIGHT"
	case "SRF_0050":
		return "SRF_NIGHT"
	default:
		return ""
	}
}

func normalizeFuturesContractType(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "TMF"
	}
	if len(trimmed) > 4 && strings.EqualFold(trimmed[:4], "SYM:") {
		sym := strings.TrimSpace(trimmed[4:])
		if sym == "" {
			return "TMF"
		}
		return "SYM:" + sym
	}
	return strings.ToUpper(trimmed)
}

func resolveFuturesContract(contractType string, initialCapital float64, execMode string) (resengine.FuturesContractSpec, string, bool, bool, error) {
	ct := normalizeFuturesContractType(contractType)
	if execMode == "" {
		execMode = resengine.FuturesExecNextDayOpen
	}
	switch ct {
	case "TMF":
		return resengine.SpecMicroTX(initialCapital, execMode), "TX_DAY", true, false, nil
	case "MTX":
		spec := resengine.SpecMicroTX(initialCapital, execMode)
		spec.Symbol = "MTX"
		spec.Multiplier = 50.0
		return spec, "TX_DAY", true, false, nil
	case "TX":
		spec := resengine.SpecMicroTX(initialCapital, execMode)
		spec.Symbol = "TX"
		spec.Multiplier = 200.0
		return spec, "TX_DAY", true, false, nil
	case "NYF_0050":
		spec := resengine.Spec0050Futures(initialCapital)
		if execMode != "" {
			spec.ExecMode = execMode
		}
		return spec, "0050.TW", false, false, nil
	case "SRF_0050":
		spec := resengine.SpecSmall0050Futures(initialCapital)
		if execMode != "" {
			spec.ExecMode = execMode
		}
		return spec, "0050.TW", false, false, nil
	case "1OZ_GOLD":
		return resengine.SpecGold1OZ(initialCapital), "GC=F", false, false, nil
	case "MGC_GOLD":
		return resengine.SpecMicroGold(initialCapital), "GC=F", false, false, nil
	case "GC_GOLD":
		return resengine.SpecGold100OZ(initialCapital), "GC=F", false, false, nil
	case "SIL_SILVER":
		return resengine.SpecMicroSilver(initialCapital), "SI=F", false, false, nil
	case "MNQ_NDX":
		return resengine.SpecMicroNQ(initialCapital), "^NDX", false, false, nil
	case "MES_SPX":
		return resengine.SpecMicroES(initialCapital), "^GSPC", false, false, nil
	}
	if strings.HasPrefix(ct, "SYM:") {
		sym := strings.TrimSpace(strings.TrimPrefix(ct, "SYM:"))
		if sym == "" {
			return resengine.FuturesContractSpec{}, "", false, false, fmt.Errorf("未指定目標代碼: %s", ct)
		}
		return resengine.SpecGenericSymbolFutures(sym, 0, initialCapital, ""), sym, false, true, nil
	}
	return resengine.FuturesContractSpec{}, "", false, false, fmt.Errorf("不支援的期貨契約類型: %s", ct)
}

func (s *Service) inferSymbolCurrency(ctx context.Context, dbSymbol string) string {
	var mkt string
	_ = s.db.WithContext(ctx).Raw("SELECT market FROM research_instruments WHERE symbol = ? OR id = ? LIMIT 1", dbSymbol, dbSymbol).Scan(&mkt).Error
	if strings.EqualFold(strings.TrimSpace(mkt), "tw") || strings.HasSuffix(strings.ToUpper(dbSymbol), ".TW") || strings.HasSuffix(strings.ToUpper(dbSymbol), ".TWO") {
		return "TWD"
	}
	return "USD"
}

func (s *Service) RunFuturesBacktest(ctx context.Context, _ uint, req FuturesBacktestRequest) (*FuturesBacktestAPIResponse, error) {
	ct := normalizeFuturesContractType(req.ContractType)
	execMode := strings.TrimSpace(req.ExecMode)
	if execMode == "" {
		execMode = resengine.FuturesExecNextDayOpen
	}

	spec, dbSymbol, _, isGeneric, err := resolveFuturesContract(ct, req.InitialCapital, execMode)
	if err != nil {
		return nil, err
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
	if isGeneric {
		cur := s.inferSymbolCurrency(ctx, dbSymbol)
		spec = resengine.SpecGenericSymbolFutures(dbSymbol, rows[len(rows)-1].Close, req.InitialCapital, cur)
	}

	// Load separate night-session bars when TAIFEX after-hours execution is selected
	ahByDay := make(map[string]klineRow)
	nightSym := nightSymbolForContract(ct)
	if nightSym != "" && spec.ExecMode == resengine.FuturesExecAfterHoursOpen {
		var ahRows []klineRow
		if err := s.db.WithContext(ctx).
			Raw("SELECT open_time, open, high, low, close FROM k_lines WHERE symbol = ? AND interval = '1d' ORDER BY open_time ASC", nightSym).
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

	blendFourModels := func(ids [4]uint, priors []float64, pow float64, label string) ([]float64, int, error) {
		convs := make([][]float64, 4)
		rets := make([][]float64, 4)
		maxW := warmup
		for k, id := range ids {
			p, err := loadSavedParams(id)
			if err != nil {
				return nil, maxW, fmt.Errorf("載入%s失敗 (需模型 #%d/#%d/#%d/#%d)", label, ids[0], ids[1], ids[2], ids[3])
			}
			c, rt, w := resengine.ExtractFuturesConviction(allBars, p)
			convs[k], rets[k] = c, rt
			if w > maxW {
				maxW = w
			}
		}
		base := resengine.BlendFuturesConvictionsCausal(convs, rets, priors, 30, pow, 0.01)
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
		out := make([]float64, len(base))
		for i := range base {
			v := base[i] + mrb*mr[i]
			if v > 1.0 {
				v = 1.0
			} else if v < -1.0 {
				v = -1.0
			}
			out[i] = v
		}
		return out, maxW, nil
	}

	var conv []float64
	switch strings.TrimSpace(req.ModelMode) {
	case "tri_regime_v1":
		pA, err := loadSavedParams(34)
		if err != nil {
			return nil, fmt.Errorf("載入三盤勢因果合成原料 A (#34) 失敗: %w", err)
		}
		pB, err := loadSavedParams(35)
		if err != nil {
			return nil, fmt.Errorf("載入三盤勢因果合成原料 B (#35) 失敗: %w", err)
		}
		pC, err := loadSavedParams(36)
		if err != nil {
			return nil, fmt.Errorf("載入三盤勢因果合成原料 C (#36) 失敗: %w", err)
		}
		cA, rA, wA := resengine.ExtractFuturesConviction(allBars, pA)
		cB, rB, wB := resengine.ExtractFuturesConviction(allBars, pB)
		cC, rC, wC := resengine.ExtractFuturesConviction(allBars, pC)
		stdBars := resengine.FuturesBarsToStdBars(allBars)
		bp := resengine.DefaultTriRegimeBlendParams()
		if req.TriRegime != nil {
			bp = *req.TriRegime
		}
		c, _ := resengine.BlendTriRegimeCausal(stdBars, cA, cB, cC, rA, rB, rC, bp)
		conv = c
		for _, w := range []int{wA, wB, wC, bp.TrendMA + 5, 130} {
			if w > warmup {
				warmup = w
			}
		}
	case "quad_futures_v2":
		c, w, err := blendFourModels([4]uint{27, 28, 29, 30}, []float64{1.2, 1.2, 1.0, 1.0}, 2.5, "四引擎期貨零洩漏V2模型")
		if err != nil {
			return nil, err
		}
		conv = c
		warmup = w
	case "quad_futures":
		c, w, err := blendFourModels([4]uint{23, 24, 25, 26}, []float64{1.2, 1.0, 0.8, 0.7}, 2.5, "四引擎期貨專用模型")
		if err != nil {
			return nil, err
		}
		conv = c
		warmup = w
	case "tri_engine":
		c, w, err := blendFourModels([4]uint{17, 21, 19, 16}, []float64{3.0, 5.0, 1.0, 1.0}, 3.5, "三引擎基礎模型")
		if err != nil {
			return nil, err
		}
		conv = c
		warmup = w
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

	var usLead []resengine.USLeadSignal
	if sz.UseUSLead && spec.ExecMode == resengine.FuturesExecNextDayOpen {
		loadStdUS := func(sym string) []resengine.Bar {
			var urows []klineRow
			q := s.db.WithContext(ctx).Raw("SELECT open_time, open, high, low, close FROM k_lines WHERE symbol = ? AND interval = '1d' ORDER BY open_time ASC", sym)
			_ = q.Scan(&urows).Error
			out := make([]resengine.Bar, 0, len(urows))
			for _, ur := range urows {
				if req.EndTimeMs > 0 && ur.OpenTime > req.EndTimeMs {
					continue
				}
				out = append(out, resengine.Bar{TimeMs: ur.OpenTime, Open: ur.Open, High: ur.High, Low: ur.Low, Close: ur.Close})
			}
			return out
		}
		usLead = resengine.BuildUSLeadSeries(allBars, loadStdUS("^SOX"), loadStdUS("^NDX"), loadStdUS("^GSPC"))
	}

	bt, err := resengine.RunFuturesFromConvictionWithLead(allBars, spec, conv, usLead, sz, warmup, true)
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
	trainEndMs := time.Date(2004, 12, 31, 23, 59, 59, 0, time.UTC).UnixMilli()
	return s.ComputeFuturesSplitsAtCutoff(ctx, userID, cfg, trainEndMs)
}

func (s *Service) ComputeFuturesSplitsAtCutoff(ctx context.Context, userID uint, cfg FuturesBacktestRequest, cutoffMs int64) (*FuturesBacktestAPIResponse, *resengine.FuturesSplitSummaries, error) {
	if cutoffMs <= 0 {
		cutoffMs = time.Date(2004, 12, 31, 23, 59, 59, 0, time.UTC).UnixMilli()
	}
	primaryRes, err := s.RunFuturesBacktest(ctx, userID, cfg)
	if err != nil {
		return nil, nil, err
	}
	nightSym := nightSymbolForContract(cfg.ContractType)
	isNight := strings.TrimSpace(cfg.ExecMode) == resengine.FuturesExecAfterHoursOpen && nightSym != ""
	nightStartMs := time.Date(2017, 5, 16, 0, 0, 0, 0, time.UTC).UnixMilli()
	if isNight && nightSym != "TX_NIGHT" {
		var minOpen int64
		if err := s.db.WithContext(ctx).
			Raw("SELECT COALESCE(MIN(open_time), 0) FROM k_lines WHERE symbol = ? AND interval = '1d'", nightSym).
			Scan(&minOpen).Error; err == nil && minOpen > 0 {
			nightStartMs = minOpen
		} else {
			nightStartMs = time.Date(2024, 1, 2, 0, 0, 0, 0, time.UTC).UnixMilli()
		}
	}
	trainEndMs := cutoffMs
	testStartMs := cutoffMs + 1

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
		// 台指期夜盤於 2017/05 上線，訓練期依同日盤台指期契約實算
		trainCfg.ExecMode = resengine.FuturesExecNextDayOpen
	}
	if trRes, err := s.RunFuturesBacktest(ctx, userID, trainCfg); err == nil {
		splits.Train = toFuturesSplitWindow(trRes)
	}

	testCfg := cfg
	testCfg.StartTimeMs = testStartMs
	testCfg.EndTimeMs = 0
	if isNight && testStartMs < nightStartMs {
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
