package resonance

import (
	"fmt"
	"math"
	"math/rand"
	"sort"
	"strings"
)

const (
	ObjectiveCalmar           = "calmar"
	ObjectiveTotalReturn      = "total_return"
	ObjectiveAnnualizedReturn = "annualized_return"
	ObjectiveProfitFactor     = "profit_factor"
	ObjectiveExcessReturn     = "excess_return"
	ObjectiveWinRate          = "win_rate"
	ObjectiveWinRateTradesDD  = "win_rate_trades_dd"

	SearchMethodGA     = "ga"
	SearchMethodRandom = "random"
	SearchMethodGrid   = "grid"
	SearchMethodRefine = "refine"
)

type IntRange struct {
	Min  int `json:"min"`
	Max  int `json:"max"`
	Step int `json:"step,omitempty"`
}

type FloatRange struct {
	Min       float64 `json:"min"`
	Max       float64 `json:"max"`
	Step      float64 `json:"step,omitempty"`
	AllowZero bool    `json:"allow_zero,omitempty"`
}

type SearchRanges struct {
	FastMA             *IntRange   `json:"fast_ma,omitempty"`
	MidMA              *IntRange   `json:"mid_ma,omitempty"`
	SlowMA             *IntRange   `json:"slow_ma,omitempty"`
	LeftMinScore       *IntRange   `json:"left_min_score,omitempty"`
	RightMinScore      *IntRange   `json:"right_min_score,omitempty"`
	LeftCooldownBars   *IntRange   `json:"left_cooldown_bars,omitempty"`
	RSIPeriod          *IntRange   `json:"rsi_period,omitempty"`
	RSIOversold        *FloatRange `json:"rsi_oversold,omitempty"`
	RSIOverbought      *FloatRange `json:"rsi_overbought,omitempty"`
	MACDFast           *IntRange   `json:"macd_fast,omitempty"`
	MACDSlow           *IntRange   `json:"macd_slow,omitempty"`
	MACDSignal         *IntRange   `json:"macd_signal,omitempty"`
	KDJPeriod          *IntRange   `json:"kdj_period,omitempty"`
	KDJLow             *FloatRange `json:"kdj_low,omitempty"`
	KDJHigh            *FloatRange `json:"kdj_high,omitempty"`
	BOLLPeriod         *IntRange   `json:"boll_period,omitempty"`
	BOLLStdDev         *FloatRange `json:"boll_std_dev,omitempty"`
	BiasThresholdPct   *FloatRange `json:"bias_threshold_pct,omitempty"`
	DivergenceLookback *IntRange   `json:"divergence_lookback,omitempty"`
	StopLossPct        *FloatRange `json:"stop_loss_pct,omitempty"`
	TrailingStopPct    *FloatRange `json:"trailing_stop_pct,omitempty"`
	ATRPeriod          *IntRange   `json:"atr_period,omitempty"`
	ATRStopMult        *FloatRange `json:"atr_stop_mult,omitempty"`
	TakeProfitPct      *FloatRange `json:"take_profit_pct,omitempty"`
	SlopeLookback      *IntRange   `json:"slope_lookback,omitempty"`
	ExitConfirmBars    *IntRange   `json:"exit_confirm_bars,omitempty"`
	IBSThreshold       *FloatRange `json:"ibs_threshold,omitempty"`
	VolPeriod          *IntRange   `json:"vol_period,omitempty"`
	CalmVolCapPct      *FloatRange `json:"calm_vol_cap_pct,omitempty"`
	BearReboundRSI2    *FloatRange `json:"bear_rebound_rsi2,omitempty"`
}

type SearchSpace struct {
	Ranges              *SearchRanges `json:"ranges,omitempty"`
	TradeModes          []string      `json:"trade_modes,omitempty"`
	AllowShorts         []bool        `json:"allow_shorts,omitempty"`
	RegimeFilters       []bool        `json:"regime_filters,omitempty"`
	SlopeFilters        []string      `json:"slope_filters,omitempty"`
	LongExitRules       []string      `json:"long_exit_rules,omitempty"`
	ShortCoverRules     []string      `json:"short_cover_rules,omitempty"`
	LeftMinScores       []int         `json:"left_min_scores,omitempty"`
	RightMinScores      []int         `json:"right_min_scores,omitempty"`
	LeftCooldownBars    []int         `json:"left_cooldown_bars,omitempty"`
	FastMAs             []int         `json:"fast_mas,omitempty"`
	MidMAs              []int         `json:"mid_mas,omitempty"`
	SlowMAs             []int         `json:"slow_mas,omitempty"`
	RSIPeriods          []int         `json:"rsi_periods,omitempty"`
	RSIOversolds        []float64     `json:"rsi_oversolds,omitempty"`
	RSIOverboughts      []float64     `json:"rsi_overboughts,omitempty"`
	MACDFasts           []int         `json:"macd_fasts,omitempty"`
	MACDSlows           []int         `json:"macd_slows,omitempty"`
	MACDSignals         []int         `json:"macd_signals,omitempty"`
	KDJPeriods          []int         `json:"kdj_periods,omitempty"`
	KDJLows             []float64     `json:"kdj_lows,omitempty"`
	KDJHighs            []float64     `json:"kdj_highs,omitempty"`
	BOLLPeriods         []int         `json:"boll_periods,omitempty"`
	BOLLStdDevs         []float64     `json:"boll_std_devs,omitempty"`
	BiasThresholdPcts   []float64     `json:"bias_threshold_pcts,omitempty"`
	WeightMAs           []int         `json:"weight_mas,omitempty"`
	WeightRSIs          []int         `json:"weight_rsis,omitempty"`
	WeightMACDs         []int         `json:"weight_macds,omitempty"`
	WeightKDJs          []int         `json:"weight_kdjs,omitempty"`
	WeightBOLLs         []int         `json:"weight_bolls,omitempty"`
	WeightDivergences   []int         `json:"weight_divergences,omitempty"`
	DivergenceLookbacks []int         `json:"divergence_lookbacks,omitempty"`
	StopLossPcts        []float64     `json:"stop_loss_pcts,omitempty"`
	TrailingStopPcts    []float64     `json:"trailing_stop_pcts,omitempty"`
	ATRPeriods          []int         `json:"atr_periods,omitempty"`
	ATRStopMults        []float64     `json:"atr_stop_mults,omitempty"`
	TakeProfitPcts      []float64     `json:"take_profit_pcts,omitempty"`
	LongLeverages       []float64     `json:"long_leverages,omitempty"`
	ShortLeverages      []float64     `json:"short_leverages,omitempty"`
}

type MarketTarget struct {
	InstrumentID string `json:"instrument_id"`
	VersionID    uint   `json:"version_id"`
	SymbolLabel  string `json:"symbol_label"`
	Interval     string `json:"interval"`
}

type MarketDataset struct {
	InstrumentID string
	Label        string
	Bars         []Bar
	SplitIndex   int
}

type MarketEvalSummary struct {
	Label     string   `json:"label"`
	Score     float64  `json:"score"`
	Qualified bool     `json:"qualified"`
	Train     Summary  `json:"train"`
	Test      *Summary `json:"test,omitempty"`
	Full      Summary  `json:"full"`
}

type SearchConfig struct {
	BaseParams          Params         `json:"base_params"`
	Space               SearchSpace    `json:"space"`
	ExtraTargets        []MarketTarget `json:"extra_targets,omitempty"`
	Method              string         `json:"method"`                 // "ga" | "random" | "grid"
	MaxSamples          int            `json:"max_samples"`            // 10 .. 20000
	Seed                int64          `json:"seed"`
	TrainRatio          float64        `json:"train_ratio"`            // 0 (no split) or 0.50 .. 0.90 (default 0.70)
	TrainCutoffMs       int64          `json:"train_cutoff_ms,omitempty"` // 若 > 0，優先使用絕對截斷時間戳切分訓練與盲測
	MinTrades           int            `json:"min_trades"`             // minimum trades in train set
	MaxDrawdownLimitPct float64        `json:"max_drawdown_limit_pct"` // 0 = unlimited; e.g. 30 means |MaxDD| <= 30%
	Objective           string         `json:"objective"`              // default "calmar"
	TopK                int            `json:"top_k"`                  // default 50
	TraceMode           string         `json:"trace_mode,omitempty"`   // "off" | "summary" | "detailed" | "full"
}

type CandidateResult struct {
	Rank                int                 `json:"rank"`
	Params              Params              `json:"params"`
	Score               float64             `json:"score"`
	Qualified           bool                `json:"qualified"`
	RejectReason        string              `json:"reject_reason,omitempty"` // "" | "min_trades" | "max_drawdown" | "both_constraints" | "invalid_params"
	ConstraintViolation float64             `json:"constraint_violation,omitempty"`
	Train               Summary             `json:"train"`
	Test                *Summary            `json:"test,omitempty"`
	Full                Summary             `json:"full"`
	Markets             []MarketEvalSummary `json:"markets,omitempty"`
}

func DefaultSearchRanges() *SearchRanges {
	return &SearchRanges{
		FastMA:             &IntRange{Min: 3, Max: 20, Step: 1},
		MidMA:              &IntRange{Min: 8, Max: 60, Step: 1},
		SlowMA:             &IntRange{Min: 15, Max: 200, Step: 1},
		LeftMinScore:       &IntRange{Min: 1, Max: 6, Step: 1},
		RightMinScore:      &IntRange{Min: 1, Max: 6, Step: 1},
		LeftCooldownBars:   &IntRange{Min: 1, Max: 15, Step: 1},
		RSIPeriod:          &IntRange{Min: 6, Max: 24, Step: 1},
		RSIOversold:        &FloatRange{Min: 20, Max: 40, Step: 1},
		RSIOverbought:      &FloatRange{Min: 60, Max: 80, Step: 1},
		MACDFast:           &IntRange{Min: 5, Max: 18, Step: 1},
		MACDSlow:           &IntRange{Min: 14, Max: 40, Step: 1},
		MACDSignal:         &IntRange{Min: 4, Max: 14, Step: 1},
		KDJPeriod:          &IntRange{Min: 5, Max: 18, Step: 1},
		KDJLow:             &FloatRange{Min: 10, Max: 35, Step: 1},
		KDJHigh:            &FloatRange{Min: 65, Max: 90, Step: 1},
		BOLLPeriod:         &IntRange{Min: 10, Max: 35, Step: 1},
		BOLLStdDev:         &FloatRange{Min: 1.5, Max: 2.6, Step: 0.1},
		BiasThresholdPct:   &FloatRange{Min: 2, Max: 10, Step: 0.5},
		DivergenceLookback: &IntRange{Min: 8, Max: 45, Step: 1},
		StopLossPct:        &FloatRange{Min: 0, Max: 0, Step: 1, AllowZero: false},
		TrailingStopPct:    &FloatRange{Min: 0, Max: 0, Step: 1, AllowZero: false},
		ATRPeriod:          &IntRange{Min: 7, Max: 28, Step: 1},
		ATRStopMult:        &FloatRange{Min: 0, Max: 0, Step: 0.5, AllowZero: false},
		TakeProfitPct:      &FloatRange{Min: 0, Max: 0, Step: 5, AllowZero: false},
		SlopeLookback:      &IntRange{Min: 1, Max: 10, Step: 1},
		ExitConfirmBars:    &IntRange{Min: 1, Max: 3, Step: 1},
	}
}

func DefaultSearchSpace() SearchSpace {
	return SearchSpace{
		Ranges:            DefaultSearchRanges(),
		TradeModes:        []string{ModeCombined, ModeRightOnly, ModeLeftOnly},
		AllowShorts:       []bool{false},
		RegimeFilters:     []bool{true, false},
		SlopeFilters:      []string{SlopeNone, SlopeFast, SlopeMid, SlopeSlow, SlopeFastSlow},
		LongExitRules:     []string{ExitRuleFastMid, ExitRuleFastSlow, ExitRuleMidSlow, ExitRuleCloseSlow},
		ShortCoverRules:   []string{ExitRuleFastMid, ExitRuleFastSlow, ExitRuleMidSlow, ExitRuleCloseSlow},
		WeightMAs:         []int{0, 1, 2},
		WeightRSIs:        []int{0, 1, 2},
		WeightMACDs:       []int{0, 1, 2},
		WeightKDJs:        []int{0, 1, 2},
		WeightBOLLs:       []int{0, 1, 2},
		WeightDivergences: []int{0, 1, 2},
	}
}

func DefaultSearchConfig() SearchConfig {
	return SearchConfig{
		BaseParams: DefaultParams(),
		Space:      DefaultSearchSpace(),
		Method:     SearchMethodGA,
		MaxSamples: 400,
		Seed:       20261130,
		TrainRatio: 0.70,
		MinTrades:  8,
		Objective:  ObjectiveCalmar,
		TopK:       50,
	}
}

func NormalizeSearchConfig(cfg SearchConfig) (SearchConfig, error) {
	base, err := NormalizeAndValidate(cfg.BaseParams)
	if err != nil {
		base = DefaultParams()
	}
	cfg.BaseParams = base

	switch strings.ToLower(strings.TrimSpace(cfg.Method)) {
	case "", SearchMethodGA:
		cfg.Method = SearchMethodGA
	case SearchMethodRandom:
		cfg.Method = SearchMethodRandom
	case SearchMethodGrid:
		cfg.Method = SearchMethodGrid
	default:
		return cfg, fmt.Errorf("不支援的搜尋方法: %s", cfg.Method)
	}

	if cfg.MaxSamples <= 0 {
		cfg.MaxSamples = 400
	}
	if cfg.MaxSamples < 10 {
		cfg.MaxSamples = 10
	}
	if cfg.MaxSamples > 20000 {
		cfg.MaxSamples = 20000
	}
	if cfg.Seed == 0 {
		cfg.Seed = 20261130
	}
	if cfg.TrainRatio < 0 {
		cfg.TrainRatio = 0
	}
	if cfg.TrainRatio > 0 && cfg.TrainRatio < 0.4 {
		cfg.TrainRatio = 0.4
	}
	if cfg.TrainRatio > 0.9 {
		cfg.TrainRatio = 0.9
	}
	if cfg.MinTrades < 0 {
		cfg.MinTrades = 0
	}
	if cfg.MaxDrawdownLimitPct < 0 {
		cfg.MaxDrawdownLimitPct = 0
	}
	switch strings.ToLower(strings.TrimSpace(cfg.Objective)) {
	case "", ObjectiveCalmar:
		cfg.Objective = ObjectiveCalmar
	case ObjectiveTotalReturn, ObjectiveAnnualizedReturn, ObjectiveProfitFactor, ObjectiveExcessReturn, ObjectiveWinRate, ObjectiveWinRateTradesDD:
		cfg.Objective = strings.ToLower(strings.TrimSpace(cfg.Objective))
	default:
		return cfg, fmt.Errorf("不支援的排序指標: %s", cfg.Objective)
	}
	if cfg.TopK <= 0 {
		cfg.TopK = 50
	}
	if cfg.TopK > 200 {
		cfg.TopK = 200
	}
	switch strings.ToLower(strings.TrimSpace(cfg.TraceMode)) {
	case "off", "summary", "detailed", "full":
		cfg.TraceMode = strings.ToLower(strings.TrimSpace(cfg.TraceMode))
	default:
		cfg.TraceMode = "summary"
	}
	return cfg, nil
}

func ScoreSummary(s Summary, objective string) float64 {
	switch objective {
	case ObjectiveTotalReturn:
		return s.TotalReturnPct
	case ObjectiveAnnualizedReturn:
		return s.AnnualizedReturnPct
	case ObjectiveProfitFactor:
		return s.ProfitFactor
	case ObjectiveExcessReturn:
		return s.ExcessReturnPct
	case ObjectiveWinRate:
		return s.WinRate * 100
	case ObjectiveWinRateTradesDD:
		if s.TradeCount <= 0 {
			return -999
		}
		ddFloor := math.Max(5.0, math.Abs(s.MaxDrawdownPct))
		score := s.WinRate * math.Log(1.0+float64(s.TradeCount)) * (100.0 / ddFloor)
		if s.TotalReturnPct <= 0 {
			return -score
		}
		return score
	case ObjectiveCalmar:
		fallthrough
	default:
		return s.CalmarRatio
	}
}

func SplitBarIndex(totalBars int, trainRatio float64) int {
	if trainRatio <= 0 || trainRatio >= 1 || totalBars < 80 {
		return 0
	}
	idx := int(math.Round(float64(totalBars) * trainRatio))
	if idx < 40 || totalBars-idx < 40 {
		return 0
	}
	return idx
}

// SplitBarIndexByCutoff 若有絕對截斷時間戳（cutoffMs > 0），優先以此決定訓練集與盲測邊界，
// 確保多市場嚴格在同一天截斷，避免較短或較長的市場年代錯位。
func SplitBarIndexByCutoff(bars []Bar, cutoffMs int64, trainRatio float64) int {
	n := len(bars)
	if cutoffMs > 0 && n >= 80 {
		idx := sort.Search(n, func(i int) bool { return bars[i].TimeMs > cutoffMs })
		if idx >= 40 && n-idx >= 40 {
			return idx
		}
		if idx == n {
			return 0 // 全數位於訓練截斷前
		}
		if idx >= 40 {
			return idx
		}
	}
	return SplitBarIndex(n, trainRatio)
}

func classifyRejectReason(ddViolation, tradeViolation float64) string {
	switch {
	case ddViolation > 0 && tradeViolation > 0:
		return "both_constraints"
	case ddViolation > 0:
		return "max_drawdown"
	case tradeViolation > 0:
		return "min_trades"
	default:
		return ""
	}
}

// EvaluateCandidateTrainOnly 嚴格只取 bars[:splitIdx]（若 splitIdx==0 則全樣本）進行計算，
// 物理上不讀取、也不計算 splitIdx 之後任何 K 棒，確保搜尋過程零未來洩漏。
func EvaluateCandidateTrainOnly(bars []Bar, splitIdx int, rawParams Params, objective string, minTrades int, maxDDLimitPct float64) (CandidateResult, error) {
	params, err := NormalizeAndValidate(rawParams)
	if err != nil {
		return CandidateResult{}, err
	}
	trainBars := bars
	if splitIdx > 0 && splitIdx < len(bars) {
		trainBars = bars[:splitIdx]
	}
	n := len(trainBars)
	minNeeded := maxInt(params.SlowMA, maxInt(params.MACDSlow+params.MACDSignal, maxInt(params.BOLLPeriod, params.RSIPeriod+1)))
	if n < minNeeded+2 {
		return CandidateResult{}, fmt.Errorf("訓練區間 K 線筆數不足（目前 %d 根，此參數至少需要 %d 根）", n, minNeeded+2)
	}

	ind := computeIndicators(trainBars, params)
	_, barSignals := detectResonanceSignals(trainBars, ind, params)
	trainSummary, _, _ := simulateTrades(trainBars, barSignals, ind.atr, params)

	ddAbs := math.Abs(trainSummary.MaxDrawdownPct)
	ddViolation := 0.0
	if maxDDLimitPct > 0 && ddAbs > maxDDLimitPct {
		ddViolation = ddAbs - maxDDLimitPct
	}
	tradeViolation := 0.0
	if minTrades > 0 && trainSummary.TradeCount < minTrades {
		tradeViolation = float64(minTrades-trainSummary.TradeCount) * 5.0
	}
	return CandidateResult{
		Params:              params,
		Score:               round4(ScoreSummary(trainSummary, objective)),
		Qualified:           ddViolation == 0 && tradeViolation == 0,
		RejectReason:        classifyRejectReason(ddViolation, tradeViolation),
		ConstraintViolation: round4(ddViolation + tradeViolation),
		Train:               trainSummary,
		Full:                trainSummary,
	}, nil
}

func EvaluateCandidate(bars []Bar, splitIdx int, rawParams Params, objective string, minTrades int, maxDDLimitPct float64) (CandidateResult, error) {
	params, err := NormalizeAndValidate(rawParams)
	if err != nil {
		return CandidateResult{}, err
	}
	n := len(bars)
	minNeeded := maxInt(params.SlowMA, maxInt(params.MACDSlow+params.MACDSignal, maxInt(params.BOLLPeriod, params.RSIPeriod+1)))
	if n < minNeeded+2 {
		return CandidateResult{}, fmt.Errorf("K 線筆數不足（目前 %d 根，此參數至少需要 %d 根）", n, minNeeded+2)
	}

	// Single-pass strictly causal indicator + signal calculation (zero lookahead),
	// reused across full / train / OOS simulation so OOS starts warmed-up and search runs ~2.5x faster.
	ind := computeIndicators(bars, params)
	_, barSignals := detectResonanceSignals(bars, ind, params)

	fullSummary, _, _ := simulateTrades(bars, barSignals, ind.atr, params)
	cand := CandidateResult{
		Params: params,
		Full:   fullSummary,
		Train:  fullSummary,
	}

	if splitIdx > 0 && splitIdx < n {
		trainSummary, _, _ := simulateTrades(bars[:splitIdx], barSignals[:splitIdx], ind.atr[:splitIdx], params)
		cand.Train = trainSummary
		testSummary, _, _ := simulateTrades(bars[splitIdx:], barSignals[splitIdx:], ind.atr[splitIdx:], params)
		cand.Test = &testSummary
	}

	ddAbs := math.Abs(cand.Train.MaxDrawdownPct)
	ddViolation := 0.0
	if maxDDLimitPct > 0 && ddAbs > maxDDLimitPct {
		ddViolation = ddAbs - maxDDLimitPct
	}
	tradeViolation := 0.0
	if minTrades > 0 && cand.Train.TradeCount < minTrades {
		// Weight trade shortfall heavily enough so 0-trade trivial flat models don't beat near-feasible active models
		tradeViolation = float64(minTrades-cand.Train.TradeCount) * 5.0
	}
	cand.ConstraintViolation = round4(ddViolation + tradeViolation)
	cand.Qualified = ddViolation == 0 && tradeViolation == 0
	cand.RejectReason = classifyRejectReason(ddViolation, tradeViolation)
	cand.Score = round4(ScoreSummary(cand.Train, objective))
	return cand, nil
}

func GenerateCandidates(cfg SearchConfig) ([]Params, error) {
	cfg, err := NormalizeSearchConfig(cfg)
	if err != nil {
		return nil, err
	}
	b := cfg.BaseParams
	sp := cfg.Space
	r := sp.Ranges

	tradeModes := nonEmptyStrings(sp.TradeModes, b.TradeMode)
	allowShorts := nonEmptyBools(sp.AllowShorts, b.AllowShort)
	regimeFilters := nonEmptyBools(sp.RegimeFilters, b.RegimeFilter)
	slopeFilters := nonEmptyStrings(sp.SlopeFilters, b.SlopeFilter)
	longExitRules := nonEmptyStrings(sp.LongExitRules, b.LongExitRule)
	shortCoverRules := nonEmptyStrings(sp.ShortCoverRules, b.ShortCoverRule)
	leftMinScores := nonEmptyInts(sp.LeftMinScores, b.LeftMinScore)
	rightMinScores := nonEmptyInts(sp.RightMinScores, b.RightMinScore)
	leftCooldowns := nonEmptyInts(sp.LeftCooldownBars, b.LeftCooldownBars)
	fastMAs := nonEmptyInts(sp.FastMAs, b.FastMA)
	midMAs := nonEmptyInts(sp.MidMAs, b.MidMA)
	slowMAs := nonEmptyInts(sp.SlowMAs, b.SlowMA)
	rsiPeriods := nonEmptyInts(sp.RSIPeriods, b.RSIPeriod)
	rsiOversolds := nonEmptyFloats(sp.RSIOversolds, b.RSIOversold)
	rsiOverboughts := nonEmptyFloats(sp.RSIOverboughts, b.RSIOverbought)
	macdFasts := nonEmptyInts(sp.MACDFasts, b.MACDFast)
	macdSlows := nonEmptyInts(sp.MACDSlows, b.MACDSlow)
	macdSignals := nonEmptyInts(sp.MACDSignals, b.MACDSignal)
	kdjPeriods := nonEmptyInts(sp.KDJPeriods, b.KDJPeriod)
	kdjLows := nonEmptyFloats(sp.KDJLows, b.KDJLow)
	kdjHighs := nonEmptyFloats(sp.KDJHighs, b.KDJHigh)
	bollPeriods := nonEmptyInts(sp.BOLLPeriods, b.BOLLPeriod)
	bollStdDevs := nonEmptyFloats(sp.BOLLStdDevs, b.BOLLStdDev)
	biasPcts := nonEmptyFloats(sp.BiasThresholdPcts, b.BiasThresholdPct)
	weightMAs := nonEmptyInts(sp.WeightMAs, b.WeightMA)
	weightRSIs := nonEmptyInts(sp.WeightRSIs, b.WeightRSI)
	weightMACDs := nonEmptyInts(sp.WeightMACDs, b.WeightMACD)
	weightKDJs := nonEmptyInts(sp.WeightKDJs, b.WeightKDJ)
	weightBOLLs := nonEmptyInts(sp.WeightBOLLs, b.WeightBOLL)
	weightDivs := nonEmptyInts(sp.WeightDivergences, b.WeightDivergence)
	divLookbacks := nonEmptyInts(sp.DivergenceLookbacks, b.DivergenceLookback)
	stopLosses := nonEmptyFloats(sp.StopLossPcts, b.StopLossPct)
	trailingStops := nonEmptyFloats(sp.TrailingStopPcts, b.TrailingStopPct)
	atrPeriods := nonEmptyInts(sp.ATRPeriods, b.ATRPeriod)
	atrMults := nonEmptyFloats(sp.ATRStopMults, b.ATRStopMult)
	takeProfits := nonEmptyFloats(sp.TakeProfitPcts, b.TakeProfitPct)
	longLevs := nonEmptyFloats(sp.LongLeverages, b.LongLeverage)
	shortLevs := nonEmptyFloats(sp.ShortLeverages, b.ShortLeverage)

	seen := make(map[string]struct{}, cfg.MaxSamples)
	out := make([]Params, 0, cfg.MaxSamples)

	tryAdd := func(p Params) bool {
		norm, err := NormalizeAndValidate(p)
		if err != nil {
			return false
		}
		key := paramKey(norm)
		if _, dup := seen[key]; dup {
			return false
		}
		seen[key] = struct{}{}
		out = append(out, norm)
		return true
	}

	// Always include constrained base params as baseline #0 so disabled weights/stops never leak in.
	constrainedBase := enforceSpaceConstraints(b, sp)
	if constrainedBase.WeightMA+constrainedBase.WeightRSI+constrainedBase.WeightMACD+constrainedBase.WeightKDJ+constrainedBase.WeightBOLL+constrainedBase.WeightDivergence > 0 {
		tryAdd(constrainedBase)
	}

	// Grid mode only makes sense for small discrete spaces (without continuous Ranges).
	if cfg.Method == SearchMethodGrid && r == nil {
		// Estimate cartesian size; if larger than MaxSamples*2, fall through to uniform random sampling
		// so outer dimensions aren't starved by the innermost loops.
		estSize := float64(len(tradeModes)) * float64(len(allowShorts)) *
			float64(len(leftMinScores)) * float64(len(rightMinScores)) *
			float64(len(fastMAs)) * float64(len(midMAs)) * float64(len(slowMAs)) *
			float64(len(rsiPeriods)) * float64(len(stopLosses)) * float64(len(trailingStops)) *
			float64(len(atrMults)) * float64(len(takeProfits))
		if estSize <= float64(cfg.MaxSamples)*2 {
			for _, tm := range tradeModes {
				for _, as := range allowShorts {
					for _, ls := range leftMinScores {
						for _, rs := range rightMinScores {
							for _, lc := range leftCooldowns {
								for _, fm := range fastMAs {
									for _, mm := range midMAs {
										if fm >= mm {
											continue
										}
										for _, sm := range slowMAs {
											if mm >= sm {
												continue
											}
											for _, rp := range rsiPeriods {
												for _, ro := range rsiOversolds {
													for _, rob := range rsiOverboughts {
														for _, mf := range macdFasts {
															for _, ms := range macdSlows {
																if mf >= ms {
																	continue
																}
																for _, msig := range macdSignals {
																	for _, kp := range kdjPeriods {
																		for _, kl := range kdjLows {
																			for _, kh := range kdjHighs {
																				for _, bp := range bollPeriods {
																					for _, bs := range bollStdDevs {
																						for _, bias := range biasPcts {
																							for _, sl := range stopLosses {
																								for _, tsl := range trailingStops {
																									for _, ap := range atrPeriods {
																										for _, am := range atrMults {
																											for _, tp := range takeProfits {
																												p := b
																												p.TradeMode = tm
																												p.AllowShort = as
																												p.LeftMinScore = ls
																												p.RightMinScore = rs
																												p.LeftCooldownBars = lc
																												p.FastMA = fm
																												p.MidMA = mm
																												p.SlowMA = sm
																												p.RSIPeriod = rp
																												p.RSIOversold = ro
																												p.RSIOverbought = rob
																												p.MACDFast = mf
																												p.MACDSlow = ms
																												p.MACDSignal = msig
																												p.KDJPeriod = kp
																												p.KDJLow = kl
																												p.KDJHigh = kh
																												p.BOLLPeriod = bp
																												p.BOLLStdDev = bs
																												p.BiasThresholdPct = bias
																												p.WeightMA = weightMAs[0]
																												p.WeightRSI = weightRSIs[0]
																												p.WeightMACD = weightMACDs[0]
																												p.WeightKDJ = weightKDJs[0]
																												p.WeightBOLL = weightBOLLs[0]
																												p.WeightDivergence = weightDivs[0]
																												p.DivergenceLookback = divLookbacks[0]
																												p.StopLossPct = sl
																												p.TrailingStopPct = tsl
																												p.ATRPeriod = ap
																												p.ATRStopMult = am
																												p.TakeProfitPct = tp
																												p.LongLeverage = longLevs[0]
																												p.ShortLeverage = shortLevs[0]
																												tryAdd(p)
																												if len(out) >= cfg.MaxSamples {
																													return out, nil
																												}
																											}
																										}
																									}
																								}
																							}
																						}
																					}
																				}
																			}
																		}
																	}
																}
															}
														}
													}
												}
											}
										}
									}
								}
							}
						}
					}
				}
			}
			return out, nil
		}
	}

	// Deterministic uniform random sampling across the full range/discrete space
	rng := rand.New(rand.NewSource(cfg.Seed))
	maxAttempts := cfg.MaxSamples * 16
	if maxAttempts < 3000 {
		maxAttempts = 3000
	}
	for attempt := 0; attempt < maxAttempts && len(out) < cfg.MaxSamples; attempt++ {
		p := b
		p.TradeMode = tradeModes[rng.Intn(len(tradeModes))]
		p.AllowShort = allowShorts[rng.Intn(len(allowShorts))]
		p.RegimeFilter = regimeFilters[rng.Intn(len(regimeFilters))]
		p.ExitConfirmBars = sampleIntOpt(rng, getIntRange(r, func(sr *SearchRanges) *IntRange { return sr.ExitConfirmBars }), []int{b.ExitConfirmBars})
		p.SlopeFilter = slopeFilters[rng.Intn(len(slopeFilters))]
		p.SlopeLookback = sampleIntOpt(rng, getIntRange(r, func(sr *SearchRanges) *IntRange { return sr.SlopeLookback }), []int{b.SlopeLookback})
		p.LongExitRule = longExitRules[rng.Intn(len(longExitRules))]
		p.ShortCoverRule = shortCoverRules[rng.Intn(len(shortCoverRules))]
		p.LeftMinScore = sampleIntOpt(rng, getIntRange(r, func(sr *SearchRanges) *IntRange { return sr.LeftMinScore }), leftMinScores)
		p.RightMinScore = sampleIntOpt(rng, getIntRange(r, func(sr *SearchRanges) *IntRange { return sr.RightMinScore }), rightMinScores)
		p.LeftCooldownBars = sampleIntOpt(rng, getIntRange(r, func(sr *SearchRanges) *IntRange { return sr.LeftCooldownBars }), leftCooldowns)
		p.FastMA = sampleIntOpt(rng, getIntRange(r, func(sr *SearchRanges) *IntRange { return sr.FastMA }), fastMAs)
		p.MidMA = sampleIntOpt(rng, getIntRange(r, func(sr *SearchRanges) *IntRange { return sr.MidMA }), midMAs)
		p.SlowMA = sampleIntOpt(rng, getIntRange(r, func(sr *SearchRanges) *IntRange { return sr.SlowMA }), slowMAs)
		if p.FastMA >= p.MidMA || p.MidMA >= p.SlowMA {
			continue
		}
		p.RSIPeriod = sampleIntOpt(rng, getIntRange(r, func(sr *SearchRanges) *IntRange { return sr.RSIPeriod }), rsiPeriods)
		p.RSIOversold = sampleFloatOpt(rng, getFloatRange(r, func(sr *SearchRanges) *FloatRange { return sr.RSIOversold }), rsiOversolds)
		p.RSIOverbought = sampleFloatOpt(rng, getFloatRange(r, func(sr *SearchRanges) *FloatRange { return sr.RSIOverbought }), rsiOverboughts)
		if p.RSIOversold >= p.RSIOverbought {
			continue
		}
		p.MACDFast = sampleIntOpt(rng, getIntRange(r, func(sr *SearchRanges) *IntRange { return sr.MACDFast }), macdFasts)
		p.MACDSlow = sampleIntOpt(rng, getIntRange(r, func(sr *SearchRanges) *IntRange { return sr.MACDSlow }), macdSlows)
		if p.MACDFast >= p.MACDSlow {
			continue
		}
		p.MACDSignal = sampleIntOpt(rng, getIntRange(r, func(sr *SearchRanges) *IntRange { return sr.MACDSignal }), macdSignals)
		p.KDJPeriod = sampleIntOpt(rng, getIntRange(r, func(sr *SearchRanges) *IntRange { return sr.KDJPeriod }), kdjPeriods)
		p.KDJLow = sampleFloatOpt(rng, getFloatRange(r, func(sr *SearchRanges) *FloatRange { return sr.KDJLow }), kdjLows)
		p.KDJHigh = sampleFloatOpt(rng, getFloatRange(r, func(sr *SearchRanges) *FloatRange { return sr.KDJHigh }), kdjHighs)
		if p.KDJLow >= p.KDJHigh {
			continue
		}
		p.BOLLPeriod = sampleIntOpt(rng, getIntRange(r, func(sr *SearchRanges) *IntRange { return sr.BOLLPeriod }), bollPeriods)
		p.BOLLStdDev = sampleFloatOpt(rng, getFloatRange(r, func(sr *SearchRanges) *FloatRange { return sr.BOLLStdDev }), bollStdDevs)
		p.BiasThresholdPct = sampleFloatOpt(rng, getFloatRange(r, func(sr *SearchRanges) *FloatRange { return sr.BiasThresholdPct }), biasPcts)
		p.WeightMA = weightMAs[rng.Intn(len(weightMAs))]
		p.WeightRSI = weightRSIs[rng.Intn(len(weightRSIs))]
		p.WeightMACD = weightMACDs[rng.Intn(len(weightMACDs))]
		p.WeightKDJ = weightKDJs[rng.Intn(len(weightKDJs))]
		p.WeightBOLL = weightBOLLs[rng.Intn(len(weightBOLLs))]
		p.WeightDivergence = weightDivs[rng.Intn(len(weightDivs))]
		if p.WeightMA+p.WeightRSI+p.WeightMACD+p.WeightKDJ+p.WeightBOLL+p.WeightDivergence == 0 {
			continue
		}
		p.DivergenceLookback = sampleIntOpt(rng, getIntRange(r, func(sr *SearchRanges) *IntRange { return sr.DivergenceLookback }), divLookbacks)
		p.StopLossPct = sampleFloatOpt(rng, getFloatRange(r, func(sr *SearchRanges) *FloatRange { return sr.StopLossPct }), stopLosses)
		p.TrailingStopPct = sampleFloatOpt(rng, getFloatRange(r, func(sr *SearchRanges) *FloatRange { return sr.TrailingStopPct }), trailingStops)
		p.ATRPeriod = sampleIntOpt(rng, getIntRange(r, func(sr *SearchRanges) *IntRange { return sr.ATRPeriod }), atrPeriods)
		p.ATRStopMult = sampleFloatOpt(rng, getFloatRange(r, func(sr *SearchRanges) *FloatRange { return sr.ATRStopMult }), atrMults)
		p.TakeProfitPct = sampleFloatOpt(rng, getFloatRange(r, func(sr *SearchRanges) *FloatRange { return sr.TakeProfitPct }), takeProfits)
		p.LongLeverage = longLevs[rng.Intn(len(longLevs))]
		p.ShortLeverage = shortLevs[rng.Intn(len(shortLevs))]
		p = enforceSpaceConstraints(p, sp)
		tryAdd(p)
	}
	return out, nil
}

func RankCandidates(candidates []CandidateResult, topK int) []CandidateResult {
	copied := make([]CandidateResult, len(candidates))
	copy(copied, candidates)
	sort.SliceStable(copied, func(i, j int) bool {
		// Deb's Feasibility Rules for Constrained Optimization:
		// 1) Feasible (Qualified) ALWAYS beats Infeasible.
		if copied[i].Qualified != copied[j].Qualified {
			return copied[i].Qualified
		}
		// 2) Among Infeasible candidates, smaller constraint violation (closer to MaxDDLimit & MinTrades)
		//    ALWAYS beats larger violation — pulls GA away from high-drawdown regions!
		if !copied[i].Qualified && copied[i].ConstraintViolation != copied[j].ConstraintViolation {
			return copied[i].ConstraintViolation < copied[j].ConstraintViolation
		}
		// 3) Among Feasible (or equal violation), higher objective Score wins.
		if copied[i].Score != copied[j].Score {
			return copied[i].Score > copied[j].Score
		}
		return copied[i].Train.TotalReturnPct > copied[j].Train.TotalReturnPct
	})
	if topK > 0 && len(copied) > topK {
		copied = copied[:topK]
	}
	for i := range copied {
		copied[i].Rank = i + 1
	}
	return copied
}

func ParamKey(p Params) string {
	return paramKey(p)
}

// GenerateRefinedCandidates generates deterministic neighborhood mutations around elite seed params,
// skipping any paramKey already present in excludeKeys.
func GenerateRefinedCandidates(elites []Params, cfg SearchConfig, count int, seed int64, excludeKeys map[string]struct{}) []Params {
	if len(elites) == 0 || count <= 0 {
		return nil
	}
	if seed == 0 {
		seed = 20261130
	}
	rng := rand.New(rand.NewSource(seed))
	seen := make(map[string]struct{}, len(excludeKeys)+count)
	for k := range excludeKeys {
		seen[k] = struct{}{}
	}
	out := make([]Params, 0, count)

	jitterInt := func(val, step, minV, maxV int) int {
		delta := (rng.Intn(3) - 1) * step // -step, 0, +step
		nv := val + delta
		if nv < minV {
			nv = minV
		}
		if nv > maxV {
			nv = maxV
		}
		return nv
	}
	jitterFloat := func(val, step, minV, maxV float64) float64 {
		delta := float64(rng.Intn(3)-1) * step
		nv := math.Round((val+delta)*100) / 100
		if nv < minV {
			nv = minV
		}
		if nv > maxV {
			nv = maxV
		}
		return nv
	}

	maxAttempts := count * 20
	if maxAttempts < 2000 {
		maxAttempts = 2000
	}
	for attempt := 0; attempt < maxAttempts && len(out) < count; attempt++ {
		base := elites[rng.Intn(len(elites))]
		p := base

		// Mutate 2 to 5 randomly chosen dimensions around the elite seed (covers ALL indicator & risk params)
		mutations := 2 + rng.Intn(4)
		for m := 0; m < mutations; m++ {
			switch rng.Intn(20) {
			case 0:
				p.FastMA = jitterInt(p.FastMA, 1, 2, 30)
			case 1:
				p.MidMA = jitterInt(p.MidMA, 2, p.FastMA+2, 80)
			case 2:
				p.SlowMA = jitterInt(p.SlowMA, 5, p.MidMA+3, 250)
			case 3:
				p.LeftMinScore = jitterInt(p.LeftMinScore, 1, 1, 10)
			case 4:
				p.RightMinScore = jitterInt(p.RightMinScore, 1, 1, 10)
			case 5:
				p.LeftCooldownBars = jitterInt(p.LeftCooldownBars, 2, 1, 20)
			case 6:
				p.RSIPeriod = jitterInt(p.RSIPeriod, 2, 4, 30)
				p.RSIOversold = jitterFloat(p.RSIOversold, 2, 15, 45)
				p.RSIOverbought = jitterFloat(p.RSIOverbought, 2, 55, 85)
			case 7:
				p.MACDFast = jitterInt(p.MACDFast, 2, 4, 24)
				p.MACDSlow = jitterInt(p.MACDSlow, 3, p.MACDFast+4, 50)
				p.MACDSignal = jitterInt(p.MACDSignal, 1, 3, 18)
			case 8:
				p.KDJPeriod = jitterInt(p.KDJPeriod, 2, 4, 24)
				p.KDJLow = jitterFloat(p.KDJLow, 3, 5, 40)
				p.KDJHigh = jitterFloat(p.KDJHigh, 3, 60, 95)
			case 9:
				p.BOLLPeriod = jitterInt(p.BOLLPeriod, 2, 8, 45)
				p.BOLLStdDev = jitterFloat(p.BOLLStdDev, 0.1, 1.2, 3.0)
			case 10:
				p.BiasThresholdPct = jitterFloat(p.BiasThresholdPct, 0.5, 1.0, 15.0)
			case 11:
				if len(cfg.Space.WeightMAs) > 1 {
					p.WeightMA = cfg.Space.WeightMAs[rng.Intn(len(cfg.Space.WeightMAs))]
				}
				if len(cfg.Space.WeightRSIs) > 1 {
					p.WeightRSI = cfg.Space.WeightRSIs[rng.Intn(len(cfg.Space.WeightRSIs))]
				}
			case 12:
				if len(cfg.Space.WeightMACDs) > 1 {
					p.WeightMACD = cfg.Space.WeightMACDs[rng.Intn(len(cfg.Space.WeightMACDs))]
				}
				if len(cfg.Space.WeightKDJs) > 1 {
					p.WeightKDJ = cfg.Space.WeightKDJs[rng.Intn(len(cfg.Space.WeightKDJs))]
				}
			case 13:
				if len(cfg.Space.WeightBOLLs) > 1 {
					p.WeightBOLL = cfg.Space.WeightBOLLs[rng.Intn(len(cfg.Space.WeightBOLLs))]
				}
				if len(cfg.Space.WeightDivergences) > 1 {
					p.WeightDivergence = cfg.Space.WeightDivergences[rng.Intn(len(cfg.Space.WeightDivergences))]
				}
			case 14:
				p.DivergenceLookback = jitterInt(p.DivergenceLookback, 3, 6, 60)
			case 15:
				sr := getFloatRange(cfg.Space.Ranges, func(x *SearchRanges) *FloatRange { return x.StopLossPct })
				if sr == nil || sr.Max > 0 {
					if p.StopLossPct > 0 || (sr != nil && sr.Max > 0) {
						p.StopLossPct = jitterFloat(p.StopLossPct, 2.0, 0, 30)
					}
				} else {
					p.StopLossPct = 0
				}
			case 16:
				sr := getFloatRange(cfg.Space.Ranges, func(x *SearchRanges) *FloatRange { return x.TrailingStopPct })
				if sr == nil || sr.Max > 0 {
					if p.TrailingStopPct > 0 || (sr != nil && sr.Max > 0) {
						p.TrailingStopPct = jitterFloat(p.TrailingStopPct, 2.0, 0, 30)
					}
				} else {
					p.TrailingStopPct = 0
				}
			case 17:
				p.ATRPeriod = jitterInt(p.ATRPeriod, 2, 5, 35)
				asr := getFloatRange(cfg.Space.Ranges, func(x *SearchRanges) *FloatRange { return x.ATRStopMult })
				if asr == nil || asr.Max > 0 {
					if p.ATRStopMult > 0 || (asr != nil && asr.Max > 0) {
						p.ATRStopMult = jitterFloat(p.ATRStopMult, 0.5, 0, 8)
					}
				} else {
					p.ATRStopMult = 0
				}
				tsr := getFloatRange(cfg.Space.Ranges, func(x *SearchRanges) *FloatRange { return x.TakeProfitPct })
				if tsr == nil || tsr.Max > 0 {
					if p.TakeProfitPct > 0 || (tsr != nil && tsr.Max > 0) {
						p.TakeProfitPct = jitterFloat(p.TakeProfitPct, 5.0, 0, 80)
					}
				} else {
					p.TakeProfitPct = 0
				}
			case 18:
				allSlopes := []string{SlopeNone, SlopeFast, SlopeMid, SlopeSlow, SlopeFastSlow}
				p.SlopeFilter = allSlopes[rng.Intn(len(allSlopes))]
				p.SlopeLookback = jitterInt(p.SlopeLookback, 1, 1, 12)
			case 19:
				allExits := []string{ExitRuleFastMid, ExitRuleFastSlow, ExitRuleMidSlow, ExitRuleCloseSlow}
				p.LongExitRule = allExits[rng.Intn(len(allExits))]
				p.ShortCoverRule = allExits[rng.Intn(len(allExits))]
				p.ExitConfirmBars = jitterInt(p.ExitConfirmBars, 1, 1, 4)
			}
		}

		p = enforceSpaceConstraints(p, cfg.Space)
		if p.FastMA >= p.MidMA || p.MidMA >= p.SlowMA || p.MACDFast >= p.MACDSlow {
			continue
		}
		if p.WeightMA+p.WeightRSI+p.WeightMACD+p.WeightKDJ+p.WeightBOLL+p.WeightDivergence == 0 {
			continue
		}
		norm, err := NormalizeAndValidate(p)
		if err != nil {
			continue
		}
		key := paramKey(norm)
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, norm)
	}
	return out
}

// EvaluateCandidateMultiMarket evaluates a parameter candidate across 1 or more independent markets.
// When multiple markets are provided, Score uses a maximin robust blend (0.55*Mean + 0.45*Min)
// so a candidate must perform well on EVERY selected market (preventing single-market overfitting).
func EvaluateCandidateMultiMarket(
	datasets []MarketDataset,
	rawParams Params,
	objective string,
	minTrades int,
	maxDDLimitPct float64,
) (CandidateResult, error) {
	if len(datasets) == 0 {
		return CandidateResult{}, fmt.Errorf("未提供任何市場資料集")
	}
	if len(datasets) == 1 {
		return EvaluateCandidate(datasets[0].Bars, datasets[0].SplitIndex, rawParams, objective, minTrades, maxDDLimitPct)
	}

	evals := make([]CandidateResult, 0, len(datasets))
	markets := make([]MarketEvalSummary, 0, len(datasets))
	allQualified := true
	totalViolation := 0.0
	sumScore := 0.0
	minScore := math.Inf(1)
	hasTest := true

	for _, ds := range datasets {
		ev, err := EvaluateCandidate(ds.Bars, ds.SplitIndex, rawParams, objective, minTrades, maxDDLimitPct)
		if err != nil {
			return CandidateResult{}, err
		}
		evals = append(evals, ev)
		markets = append(markets, MarketEvalSummary{
			Label:     ds.Label,
			Score:     ev.Score,
			Qualified: ev.Qualified,
			Train:     ev.Train,
			Test:      ev.Test,
			Full:      ev.Full,
		})
		if !ev.Qualified {
			allQualified = false
		}
		totalViolation += ev.ConstraintViolation
		sumScore += ev.Score
		if ev.Score < minScore {
			minScore = ev.Score
		}
		if ev.Test == nil {
			hasTest = false
		}
	}

	n := float64(len(evals))
	round3 := func(v float64) float64 { return math.Round(v*1000) / 1000 }
	round4 := func(v float64) float64 { return math.Round(v*10000) / 10000 }
	avgSummary := func(getter func(CandidateResult) Summary) Summary {
		var out Summary
		for _, ev := range evals {
			s := getter(ev)
			out.TotalReturnPct += s.TotalReturnPct
			out.AnnualizedReturnPct += s.AnnualizedReturnPct
			out.BuyHoldReturnPct += s.BuyHoldReturnPct
			out.ExcessReturnPct += s.ExcessReturnPct
			out.MaxDrawdownPct += s.MaxDrawdownPct
			out.CalmarRatio += s.CalmarRatio
			out.BuyHoldMaxDDPct += s.BuyHoldMaxDDPct
			out.TradeCount += s.TradeCount
			out.WinRate += s.WinRate
			out.ProfitFactor += s.ProfitFactor
			out.AvgReturnPct += s.AvgReturnPct
			out.AvgHoldBars += s.AvgHoldBars
		}
		out.TotalReturnPct = round2(out.TotalReturnPct / n)
		out.AnnualizedReturnPct = round2(out.AnnualizedReturnPct / n)
		out.BuyHoldReturnPct = round2(out.BuyHoldReturnPct / n)
		out.ExcessReturnPct = round2(out.ExcessReturnPct / n)
		out.MaxDrawdownPct = round2(out.MaxDrawdownPct / n)
		out.CalmarRatio = round3(out.CalmarRatio / n)
		out.BuyHoldMaxDDPct = round2(out.BuyHoldMaxDDPct / n)
		out.TradeCount = int(math.Round(float64(out.TradeCount) / n))
		out.WinRate = round2(out.WinRate / n)
		out.ProfitFactor = round3(out.ProfitFactor / n)
		out.AvgReturnPct = round2(out.AvgReturnPct / n)
		out.AvgHoldBars = round2(out.AvgHoldBars / n)
		return out
	}

	meanScore := sumScore / n
	robustScore := round4(0.55*meanScore + 0.45*minScore)

	res := CandidateResult{
		Params:              evals[0].Params,
		Score:               robustScore,
		Qualified:           allQualified,
		RejectReason:        aggregateMultiMarketRejectReason(evals),
		ConstraintViolation: round4(totalViolation),
		Train:               avgSummary(func(c CandidateResult) Summary { return c.Train }),
		Full:                avgSummary(func(c CandidateResult) Summary { return c.Full }),
		Markets:             markets,
	}
	if hasTest {
		tAvg := avgSummary(func(c CandidateResult) Summary { return *c.Test })
		res.Test = &tAvg
	}
	return res, nil
}

func aggregateMultiMarketRejectReason(evals []CandidateResult) string {
	hasDD := false
	hasTrades := false
	for _, ev := range evals {
		switch ev.RejectReason {
		case "both_constraints":
			hasDD = true
			hasTrades = true
		case "max_drawdown":
			hasDD = true
		case "min_trades":
			hasTrades = true
		}
	}
	if hasDD && hasTrades {
		return "both_constraints"
	}
	if hasDD {
		return "max_drawdown"
	}
	if hasTrades {
		return "min_trades"
	}
	return ""
}

// EvaluateCandidateMultiMarketTrainOnly 在多市場搜尋期間僅物理讀取各市場的訓練區間（bars[:splitIdx]），
// 完全不觸碰盲測 K 棒，用於搜尋主迴圈。
func EvaluateCandidateMultiMarketTrainOnly(
	datasets []MarketDataset,
	rawParams Params,
	objective string,
	minTrades int,
	maxDDLimitPct float64,
) (CandidateResult, error) {
	if len(datasets) == 0 {
		return CandidateResult{}, fmt.Errorf("未提供任何市場資料集")
	}
	if len(datasets) == 1 {
		return EvaluateCandidateTrainOnly(datasets[0].Bars, datasets[0].SplitIndex, rawParams, objective, minTrades, maxDDLimitPct)
	}

	evals := make([]CandidateResult, 0, len(datasets))
	markets := make([]MarketEvalSummary, 0, len(datasets))
	allQualified := true
	totalViolation := 0.0
	sumScore := 0.0
	minScore := math.Inf(1)

	for _, ds := range datasets {
		ev, err := EvaluateCandidateTrainOnly(ds.Bars, ds.SplitIndex, rawParams, objective, minTrades, maxDDLimitPct)
		if err != nil {
			return CandidateResult{}, err
		}
		evals = append(evals, ev)
		markets = append(markets, MarketEvalSummary{
			Label:     ds.Label,
			Score:     ev.Score,
			Qualified: ev.Qualified,
			Train:     ev.Train,
			Full:      ev.Full,
		})
		if !ev.Qualified {
			allQualified = false
		}
		totalViolation += ev.ConstraintViolation
		sumScore += ev.Score
		if ev.Score < minScore {
			minScore = ev.Score
		}
	}

	n := float64(len(evals))
	round3 := func(v float64) float64 { return math.Round(v*1000) / 1000 }
	round4 := func(v float64) float64 { return math.Round(v*10000) / 10000 }
	avgTrain := func() Summary {
		var out Summary
		for _, ev := range evals {
			s := ev.Train
			out.TotalReturnPct += s.TotalReturnPct
			out.AnnualizedReturnPct += s.AnnualizedReturnPct
			out.BuyHoldReturnPct += s.BuyHoldReturnPct
			out.ExcessReturnPct += s.ExcessReturnPct
			out.MaxDrawdownPct += s.MaxDrawdownPct
			out.CalmarRatio += s.CalmarRatio
			out.BuyHoldMaxDDPct += s.BuyHoldMaxDDPct
			out.TradeCount += s.TradeCount
			out.WinRate += s.WinRate
			out.ProfitFactor += s.ProfitFactor
			out.AvgReturnPct += s.AvgReturnPct
			out.AvgHoldBars += s.AvgHoldBars
		}
		out.TotalReturnPct = round2(out.TotalReturnPct / n)
		out.AnnualizedReturnPct = round2(out.AnnualizedReturnPct / n)
		out.BuyHoldReturnPct = round2(out.BuyHoldReturnPct / n)
		out.ExcessReturnPct = round2(out.ExcessReturnPct / n)
		out.MaxDrawdownPct = round2(out.MaxDrawdownPct / n)
		out.CalmarRatio = round3(out.CalmarRatio / n)
		out.BuyHoldMaxDDPct = round2(out.BuyHoldMaxDDPct / n)
		out.TradeCount = int(math.Round(float64(out.TradeCount) / n))
		out.WinRate = round2(out.WinRate / n)
		out.ProfitFactor = round3(out.ProfitFactor / n)
		out.AvgReturnPct = round2(out.AvgReturnPct / n)
		out.AvgHoldBars = round2(out.AvgHoldBars / n)
		return out
	}()

	meanScore := sumScore / n
	robustScore := round4(0.55*meanScore + 0.45*minScore)

	return CandidateResult{
		Params:              evals[0].Params,
		Score:               robustScore,
		Qualified:           allQualified,
		RejectReason:        aggregateMultiMarketRejectReason(evals),
		ConstraintViolation: round4(totalViolation),
		Train:               avgTrain,
		Full:                avgTrain,
		Markets:             markets,
	}, nil
}

// RevealCandidateBlindTest 於搜尋排名完全凍結之後呼叫，補算盲測（Test）與全區間（Full）摘要，
// 並維持原本訓練評分、Rank 與 Qualified 狀態完全不變（絕不重新排序）。
func RevealCandidateBlindTest(
	datasets []MarketDataset,
	cand CandidateResult,
	objective string,
	minTrades int,
	maxDDLimitPct float64,
) CandidateResult {
	fullCand, err := EvaluateCandidateMultiMarket(datasets, cand.Params, objective, minTrades, maxDDLimitPct)
	if err != nil {
		return cand
	}
	fullCand.Rank = cand.Rank
	fullCand.Score = cand.Score
	fullCand.Qualified = cand.Qualified
	fullCand.RejectReason = cand.RejectReason
	fullCand.ConstraintViolation = cand.ConstraintViolation
	return fullCand
}

// MergeAndRankCandidates merges previous top candidates with newly evaluated candidates,
// deduplicating by paramKey and keeping the topK highest scoring models.
func MergeAndRankCandidates(prev []CandidateResult, next []CandidateResult, topK int) []CandidateResult {
	byKey := make(map[string]CandidateResult, len(prev)+len(next))
	for _, c := range prev {
		byKey[paramKey(c.Params)] = c
	}
	for _, c := range next {
		byKey[paramKey(c.Params)] = c
	}
	merged := make([]CandidateResult, 0, len(byKey))
	for _, c := range byKey {
		merged = append(merged, c)
	}
	return RankCandidates(merged, topK)
}

func paramKey(p Params) string {
	return fmt.Sprintf("%s|%v|%v|%d|%s|%d|%s|%s|%.2f|%.2f|%.1f|%.1f|%.2f|%d|%d|%d|%d|%d|%d|%d|%.2f|%.2f|%d|%d|%d|%d|%.2f|%.2f|%d|%.2f|%.2f|%d|%d|%d|%d|%d|%d|%d|%.2f|%.2f|%d|%.2f|%.2f|%.2f|%d|%.1f|%.1f|%s|%.5f|%.5f",
		p.TradeMode, p.AllowShort, p.RegimeFilter, p.ExitConfirmBars, p.SlopeFilter, p.SlopeLookback, p.LongExitRule, p.ShortCoverRule,
		p.LongLeverage, p.ShortLeverage, p.TargetVolPct, p.RebalanceDeadbandPct, p.AnnualDragPct, p.LeftMinScore, p.RightMinScore, p.LeftCooldownBars,
		p.FastMA, p.MidMA, p.SlowMA, p.RSIPeriod, p.RSIOversold, p.RSIOverbought,
		p.MACDFast, p.MACDSlow, p.MACDSignal, p.KDJPeriod, p.KDJLow, p.KDJHigh,
		p.BOLLPeriod, p.BOLLStdDev, p.BiasThresholdPct,
		p.WeightMA, p.WeightRSI, p.WeightMACD, p.WeightKDJ, p.WeightBOLL, p.WeightDivergence, p.DivergenceLookback,
		p.StopLossPct, p.TrailingStopPct, p.ATRPeriod, p.ATRStopMult, p.TakeProfitPct,
		p.IBSThreshold, p.VolPeriod, p.CalmVolCapPct, p.BearReboundRSI2,
		p.ExecutionMode, p.FeeRate, p.SlippageRate,
	)
}

func getIntRange(sr *SearchRanges, getter func(*SearchRanges) *IntRange) *IntRange {
	if sr == nil {
		return nil
	}
	return getter(sr)
}

func getFloatRange(sr *SearchRanges, getter func(*SearchRanges) *FloatRange) *FloatRange {
	if sr == nil {
		return nil
	}
	return getter(sr)
}

func sampleIntOpt(rng *rand.Rand, ir *IntRange, fallback []int) int {
	if ir == nil {
		return fallback[rng.Intn(len(fallback))]
	}
	lo, hi := ir.Min, ir.Max
	if lo > hi {
		lo, hi = hi, lo
	}
	step := ir.Step
	if step <= 0 {
		step = 1
	}
	steps := (hi-lo)/step + 1
	if steps <= 1 {
		return lo
	}
	return lo + rng.Intn(steps)*step
}

func sampleFloatOpt(rng *rand.Rand, fr *FloatRange, fallback []float64) float64 {
	if fr == nil {
		return fallback[rng.Intn(len(fallback))]
	}
	if fr.AllowZero && rng.Float64() < 0.30 {
		return 0
	}
	lo, hi := fr.Min, fr.Max
	if lo > hi {
		lo, hi = hi, lo
	}
	step := fr.Step
	if step <= 0 {
		step = 1
	}
	steps := int(math.Floor((hi-lo)/step+1e-9)) + 1
	if steps <= 1 {
		return math.Round(lo*100) / 100
	}
	v := lo + float64(rng.Intn(steps))*step
	return math.Round(v*100) / 100
}

func nonEmptyStrings(in []string, fallback string) []string {
	if len(in) == 0 {
		return []string{fallback}
	}
	return in
}

func nonEmptyBools(in []bool, fallback bool) []bool {
	if len(in) == 0 {
		return []bool{fallback}
	}
	return in
}

func nonEmptyInts(in []int, fallback int) []int {
	if len(in) == 0 {
		return []int{fallback}
	}
	return in
}

func nonEmptyFloats(in []float64, fallback float64) []float64 {
	if len(in) == 0 {
		return []float64{fallback}
	}
	return in
}

func containsInt(list []int, v int) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func containsString(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func containsBool(list []bool, v bool) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

// enforceSpaceConstraints guarantees that disabled indicators (e.g. WeightRSI=[0]),
// disabled stops (Max<=0), and restricted modes/filters can NEVER leak into any candidate
// via baseline injection, crossover, or mutation.
func enforceSpaceConstraints(p Params, sp SearchSpace) Params {
	if len(sp.TradeModes) > 0 && !containsString(sp.TradeModes, p.TradeMode) {
		p.TradeMode = sp.TradeModes[0]
	}
	if len(sp.AllowShorts) > 0 && !containsBool(sp.AllowShorts, p.AllowShort) {
		p.AllowShort = sp.AllowShorts[0]
	}
	if len(sp.RegimeFilters) > 0 && !containsBool(sp.RegimeFilters, p.RegimeFilter) {
		p.RegimeFilter = sp.RegimeFilters[0]
	}
	if len(sp.SlopeFilters) > 0 && !containsString(sp.SlopeFilters, p.SlopeFilter) {
		p.SlopeFilter = sp.SlopeFilters[0]
	}
	if len(sp.LongExitRules) > 0 && !containsString(sp.LongExitRules, p.LongExitRule) {
		p.LongExitRule = sp.LongExitRules[0]
	}
	if len(sp.ShortCoverRules) > 0 && !containsString(sp.ShortCoverRules, p.ShortCoverRule) {
		p.ShortCoverRule = sp.ShortCoverRules[0]
	}
	if len(sp.WeightMAs) > 0 && !containsInt(sp.WeightMAs, p.WeightMA) {
		p.WeightMA = sp.WeightMAs[0]
	}
	if len(sp.WeightRSIs) > 0 && !containsInt(sp.WeightRSIs, p.WeightRSI) {
		p.WeightRSI = sp.WeightRSIs[0]
	}
	if len(sp.WeightMACDs) > 0 && !containsInt(sp.WeightMACDs, p.WeightMACD) {
		p.WeightMACD = sp.WeightMACDs[0]
	}
	if len(sp.WeightKDJs) > 0 && !containsInt(sp.WeightKDJs, p.WeightKDJ) {
		p.WeightKDJ = sp.WeightKDJs[0]
	}
	if len(sp.WeightBOLLs) > 0 && !containsInt(sp.WeightBOLLs, p.WeightBOLL) {
		p.WeightBOLL = sp.WeightBOLLs[0]
	}
	if len(sp.WeightDivergences) > 0 && !containsInt(sp.WeightDivergences, p.WeightDivergence) {
		p.WeightDivergence = sp.WeightDivergences[0]
	}
	if sp.Ranges != nil {
		if sp.Ranges.StopLossPct != nil && sp.Ranges.StopLossPct.Max <= 0 && sp.Ranges.StopLossPct.Min <= 0 {
			p.StopLossPct = 0
		}
		if sp.Ranges.TrailingStopPct != nil && sp.Ranges.TrailingStopPct.Max <= 0 && sp.Ranges.TrailingStopPct.Min <= 0 {
			p.TrailingStopPct = 0
		}
		if sp.Ranges.ATRStopMult != nil && sp.Ranges.ATRStopMult.Max <= 0 && sp.Ranges.ATRStopMult.Min <= 0 {
			p.ATRStopMult = 0
		}
		if sp.Ranges.TakeProfitPct != nil && sp.Ranges.TakeProfitPct.Max <= 0 && sp.Ranges.TakeProfitPct.Min <= 0 {
			p.TakeProfitPct = 0
		}
	}

	// Freeze unused indicator / rule dimensions to canonical defaults so disabled indicators
	// never participate in search, never waste budget, and never create duplicate candidates.
	def := DefaultParams()
	if p.WeightMA == 0 {
		p.FastMA = def.FastMA
		p.MidMA = def.MidMA
		p.SlowMA = def.SlowMA
		p.BiasThresholdPct = def.BiasThresholdPct
		p.SlopeFilter = SlopeNone
		p.SlopeLookback = def.SlopeLookback
	}
	if p.WeightRSI == 0 {
		p.RSIPeriod = def.RSIPeriod
		p.RSIOversold = def.RSIOversold
		p.RSIOverbought = def.RSIOverbought
	}
	if p.WeightMACD == 0 {
		p.MACDFast = def.MACDFast
		p.MACDSlow = def.MACDSlow
		p.MACDSignal = def.MACDSignal
	}
	if p.WeightKDJ == 0 {
		p.KDJPeriod = def.KDJPeriod
		p.KDJLow = def.KDJLow
		p.KDJHigh = def.KDJHigh
	}
	if p.WeightBOLL == 0 {
		p.BOLLPeriod = def.BOLLPeriod
		p.BOLLStdDev = def.BOLLStdDev
	}
	if p.WeightDivergence == 0 {
		p.DivergenceLookback = def.DivergenceLookback
	}
	if p.ATRStopMult == 0 {
		p.ATRPeriod = def.ATRPeriod
	}
	if p.SlopeFilter == SlopeNone {
		p.SlopeLookback = def.SlopeLookback
	}
	if p.TradeMode == ModeRightOnly {
		p.LeftMinScore = def.LeftMinScore
		p.LeftCooldownBars = def.LeftCooldownBars
	}
	if p.TradeMode == ModeAdaptiveSwing ||
		p.TradeMode == ModeDualEngine ||
		p.TradeMode == ModeDualEngineOR ||
		p.TradeMode == ModeDualEngineFast ||
		p.TradeMode == ModeDualEngineMaxWave {
		// Adaptive swing & OR/Fast dual-engine modes only use FastMA/MidMA/SlowMA + IBSThreshold + VolPeriod + CalmVolCapPct + BearReboundRSI2 + ExitConfirmBars + RegimeFilter + stops.
		// Freeze unrelated oscillator/weight dimensions so search converges cleanly without duplicate candidates.
		p.AllowShort = false
		p.WeightMA = 1
		p.WeightRSI = 0
		p.WeightMACD = 0
		p.WeightKDJ = 0
		p.WeightBOLL = 0
		p.WeightDivergence = 0
		p.RSIPeriod = def.RSIPeriod
		p.RSIOversold = def.RSIOversold
		p.RSIOverbought = def.RSIOverbought
		p.MACDFast = def.MACDFast
		p.MACDSlow = def.MACDSlow
		p.MACDSignal = def.MACDSignal
		p.KDJPeriod = def.KDJPeriod
		p.KDJLow = def.KDJLow
		p.KDJHigh = def.KDJHigh
		p.BOLLPeriod = def.BOLLPeriod
		p.BOLLStdDev = def.BOLLStdDev
		p.BiasThresholdPct = def.BiasThresholdPct
		p.DivergenceLookback = def.DivergenceLookback
		p.SlopeFilter = SlopeNone
		p.SlopeLookback = def.SlopeLookback
		p.LongExitRule = ExitRuleCloseSlow
		p.ShortCoverRule = ExitRuleCloseSlow
		p.LeftMinScore = 1
		p.RightMinScore = 1
		p.LeftCooldownBars = 0
		return p
	}
	if p.TradeMode == ModeLeftOnly {
		p.RightMinScore = def.RightMinScore
		p.LongExitRule = def.LongExitRule
		p.ShortCoverRule = def.ShortCoverRule
		p.SlopeFilter = SlopeNone
		p.SlopeLookback = def.SlopeLookback
	}
	if !p.AllowShort {
		p.ShortCoverRule = def.ShortCoverRule
		p.ShortLeverage = 1.0
	}

	// Cap LeftMinScore / RightMinScore to the maximum reachable score of enabled indicators
	// so single-indicator searches never waste evaluations on impossible thresholds.
	maxLeftWeight := p.WeightMA + p.WeightRSI + p.WeightMACD + p.WeightKDJ + p.WeightBOLL + p.WeightDivergence
	if maxLeftWeight > 0 && p.LeftMinScore > maxLeftWeight {
		p.LeftMinScore = maxLeftWeight
	}
	maxRightWeight := p.WeightMA + p.WeightRSI + p.WeightMACD + p.WeightKDJ + p.WeightBOLL
	if maxRightWeight > 0 && p.RightMinScore > maxRightWeight {
		p.RightMinScore = maxRightWeight
	}
	return p
}
