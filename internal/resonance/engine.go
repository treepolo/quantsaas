package resonance

import (
	"fmt"
	"math"
)

const (
	ModeRightOnly     = "right_only"
	ModeLeftOnly      = "left_only"
	ModeCombined      = "combined"
	ModeAdaptiveSwing   = "adaptive_swing"
	ModeDualEngine        = "dual_engine"
	ModeDualEngineOR      = "dual_engine_or"
	ModeDualEngineFast    = "dual_engine_fast"
	ModeDualEngineMaxWave = "dual_engine_max_wave"
	ModeDualEngineV2      = "dual_engine_v2"
	ModeTriCore          = "tri_core"
	ModeDualEngineShield = "dual_engine_shield"
	ModeUniversalShield  = "universal_shield"
	ModeBearSwing        = "bear_swing"
	ModeSwing2Way        = "swing_2way"
	ModeWaveHunter       = "wave_hunter"
	ModeWaveHunterV      = "wave_hunter_v"
	ModeBullAlpha        = "bull_alpha"
	ModeBearSniper       = "bear_sniper"
	ModeChopHarvester    = "chop_harvester"

	ExecNextOpen  = "next_open"
	ExecSameClose = "same_close"

	SignalLeftBuy    = "left_buy"
	SignalLeftSell   = "left_sell"
	SignalRightEntry = "right_entry"
	SignalRightExit  = "right_exit"
	SignalLongExit   = "long_exit"
	SignalShortCover = "short_cover"

	SlopeNone     = "none"
	SlopeFast     = "fast"
	SlopeMid      = "mid"
	SlopeSlow     = "slow"
	SlopeFastSlow = "fast_slow"

	ExitRuleFastMid   = "fast_mid"
	ExitRuleFastSlow  = "fast_slow"
	ExitRuleMidSlow   = "mid_slow"
	ExitRuleCloseSlow = "close_slow"
)

type Bar struct {
	TimeMs int64   `json:"time_ms"`
	Open   float64 `json:"open"`
	High   float64 `json:"high"`
	Low    float64 `json:"low"`
	Close  float64 `json:"close"`
	Volume float64 `json:"volume,omitempty"`
}

type Params struct {
	// MA (EMA fast / mid / slow)
	FastMA int `json:"fast_ma"`
	MidMA  int `json:"mid_ma"`
	SlowMA int `json:"slow_ma"`

	// RSI
	RSIPeriod     int     `json:"rsi_period"`
	RSIOversold   float64 `json:"rsi_oversold"`
	RSIOverbought float64 `json:"rsi_overbought"`

	// MACD
	MACDFast   int `json:"macd_fast"`
	MACDSlow   int `json:"macd_slow"`
	MACDSignal int `json:"macd_signal"`

	// KDJ
	KDJPeriod int     `json:"kdj_period"`
	KDJLow    float64 `json:"kdj_low"`
	KDJHigh   float64 `json:"kdj_high"`

	// BOLL
	BOLLPeriod int     `json:"boll_period"`
	BOLLStdDev float64 `json:"boll_std_dev"`

	// Resonance scoring & thresholds
	BiasThresholdPct   float64 `json:"bias_threshold_pct"`
	LeftMinScore       int     `json:"left_min_score"`
	RightMinScore      int     `json:"right_min_score"`
	LeftCooldownBars   int     `json:"left_cooldown_bars"`
	WeightMA           int     `json:"weight_ma"`
	WeightRSI          int     `json:"weight_rsi"`
	WeightMACD         int     `json:"weight_macd"`
	WeightKDJ          int     `json:"weight_kdj"`
	WeightBOLL         int     `json:"weight_boll"`
	WeightDivergence   int     `json:"weight_divergence"`
	DivergenceLookback int     `json:"divergence_lookback"`

	// Adaptive Swing (Volatility-Regime + IBS short-term swing)
	IBSThreshold    float64 `json:"ibs_threshold,omitempty"`      // IBS dip threshold (0.05..0.50, default 0.30)
	VolPeriod       int     `json:"vol_period,omitempty"`         // realized volatility lookback days (5..30, default 10)
	CalmVolCapPct   float64 `json:"calm_vol_cap_pct,omitempty"`   // annualized vol % cap for calm trend hold (10..40, default 20)
	PanicVolCapPct  float64 `json:"panic_vol_cap_pct,omitempty"`  // annualized downside vol % cap for crash circuit breaker (default 44)
	BearReboundRSI2 float64 `json:"bear_rebound_rsi2,omitempty"`  // 0=off; >0 (e.g. 5) enables bear-market panic rebound (RSI(2)<X & IBS<IBSThreshold -> Close>High[i-1])

	// Trading & risk rules (no position sizing; full +1 / 0 / -1)
	TradeMode       string  `json:"trade_mode"`
	AllowShort      bool    `json:"allow_short"`
	RegimeFilter    bool    `json:"regime_filter"`     // true = long only when Close > SlowMA; short only when Close < SlowMA
	ExitConfirmBars int     `json:"exit_confirm_bars"` // consecutive bars confirming exit/cover (1..5, default 1)
	SlopeFilter     string  `json:"slope_filter"`      // "none" | "fast" | "mid" | "slow" | "fast_slow"
	SlopeLookback   int     `json:"slope_lookback"`    // bars to measure MA slope (default 3)
	LongExitRule    string  `json:"long_exit_rule"`    // "fast_mid" | "fast_slow" | "mid_slow" | "close_slow"
	ShortCoverRule  string  `json:"short_cover_rule"`  // "fast_mid" | "fast_slow" | "mid_slow" | "close_slow"
	LongLeverage         float64 `json:"long_leverage"`                    // 1.0 = spot/underlying, e.g. 2.0 / 3.0 = synthetic daily +Lx ETF
	ShortLeverage        float64 `json:"short_leverage"`                   // 1.0 = short underlying, e.g. 2.0 / 3.0 = synthetic daily -Sx inverse ETF
	TargetVolPct         float64 `json:"target_vol_pct,omitempty"`         // 0 = fixed 100% allocation; >0 (e.g. 28, 35) = dynamic ETF+Cash weight = clamp(TargetVol/(L*HV20), 0, 1) rebalanced at next open
	RebalanceDeadbandPct float64 `json:"rebalance_deadband_pct,omitempty"` // min weight change % to trigger next-open rebalance (default 15 when TargetVolPct > 0)
	AnnualDragPct        float64 `json:"annual_drag_pct,omitempty"`        // annualized ETF expense ratio + financing drag % (deducted daily from leveraged ETF NAV; e.g. 2x≈3%, 3x≈5.5%)
	DividendYieldPct     float64 `json:"dividend_yield_pct,omitempty"`     // annualized underlying dividend yield % restored on price-only indices (e.g. ^TWII≈4.2%, ^GSPC≈2.0%, ^NDX≈0.8%; leveraged ETF receives L*div - drag)
	ExecutionMode        string  `json:"execution_mode"`
	StopLossPct     float64 `json:"stop_loss_pct"`
	TrailingStopPct float64 `json:"trailing_stop_pct"`
	ATRPeriod       int     `json:"atr_period"`
	ATRStopMult     float64 `json:"atr_stop_mult"`
	TakeProfitPct   float64 `json:"take_profit_pct"`
	FeeRate         float64 `json:"fee_rate"`
	SlippageRate    float64 `json:"slippage_rate"`
}

func DefaultParams() Params {
	return Params{
		FastMA:           10,
		MidMA:            20,
		SlowMA:           60,
		RSIPeriod:        14,
		RSIOversold:      30,
		RSIOverbought:    70,
		MACDFast:         12,
		MACDSlow:         26,
		MACDSignal:       9,
		KDJPeriod:        9,
		KDJLow:           20,
		KDJHigh:          80,
		BOLLPeriod:       20,
		BOLLStdDev:       2.0,
		BiasThresholdPct:   5.0,
		LeftMinScore:       3,
		RightMinScore:      3,
		LeftCooldownBars:   5,
		WeightMA:           1,
		WeightRSI:          1,
		WeightMACD:         1,
		WeightKDJ:          1,
		WeightBOLL:         1,
		WeightDivergence:   1,
		DivergenceLookback: 20,
		TradeMode:          ModeCombined,
		AllowShort:         false,
		RegimeFilter:       true,
		ExitConfirmBars:    2,
		SlopeFilter:        SlopeNone,
		SlopeLookback:      3,
		LongExitRule:       ExitRuleCloseSlow,
		ShortCoverRule:     ExitRuleCloseSlow,
		LongLeverage:       1.0,
		ShortLeverage:      1.0,
		ExecutionMode:      ExecNextOpen,
		StopLossPct:        0,
		TrailingStopPct:    0,
		ATRPeriod:          14,
		ATRStopMult:        0,
		TakeProfitPct:      0,
		FeeRate:            0.001,
		SlippageRate:       0.0005,
	}
}

func NormalizeAndValidate(p Params) (Params, error) {
	def := DefaultParams()
	if p.FastMA <= 0 {
		p.FastMA = def.FastMA
	}
	if p.MidMA <= 0 {
		p.MidMA = def.MidMA
	}
	if p.SlowMA <= 0 {
		p.SlowMA = def.SlowMA
	}
	if p.FastMA >= p.MidMA || p.MidMA >= p.SlowMA {
		return p, fmt.Errorf("均線週期須滿足 快線 < 中線 < 慢線")
	}
	if p.RSIPeriod <= 0 {
		p.RSIPeriod = def.RSIPeriod
	}
	if p.RSIOversold <= 0 || p.RSIOversold >= 50 {
		p.RSIOversold = def.RSIOversold
	}
	if p.RSIOverbought <= 50 || p.RSIOverbought >= 100 {
		p.RSIOverbought = def.RSIOverbought
	}
	if p.MACDFast <= 0 {
		p.MACDFast = def.MACDFast
	}
	if p.MACDSlow <= 0 {
		p.MACDSlow = def.MACDSlow
	}
	if p.MACDFast >= p.MACDSlow {
		return p, fmt.Errorf("MACD 快線週期須小於慢線週期")
	}
	if p.MACDSignal <= 0 {
		p.MACDSignal = def.MACDSignal
	}
	if p.KDJPeriod <= 0 {
		p.KDJPeriod = def.KDJPeriod
	}
	if p.KDJLow <= 0 || p.KDJLow >= 50 {
		p.KDJLow = def.KDJLow
	}
	if p.KDJHigh <= 50 || p.KDJHigh >= 100 {
		p.KDJHigh = def.KDJHigh
	}
	if p.BOLLPeriod <= 1 {
		p.BOLLPeriod = def.BOLLPeriod
	}
	if p.BOLLStdDev <= 0 {
		p.BOLLStdDev = def.BOLLStdDev
	}
	if p.BiasThresholdPct <= 0 {
		p.BiasThresholdPct = def.BiasThresholdPct
	}
	if p.WeightMA < 0 {
		p.WeightMA = 0
	}
	if p.WeightRSI < 0 {
		p.WeightRSI = 0
	}
	if p.WeightMACD < 0 {
		p.WeightMACD = 0
	}
	if p.WeightKDJ < 0 {
		p.WeightKDJ = 0
	}
	if p.WeightBOLL < 0 {
		p.WeightBOLL = 0
	}
	if p.WeightDivergence < 0 {
		p.WeightDivergence = 0
	}
	// Backward compatibility for saved models created before weights existed
	if p.WeightMA == 0 && p.WeightRSI == 0 && p.WeightMACD == 0 && p.WeightKDJ == 0 && p.WeightBOLL == 0 && p.WeightDivergence == 0 {
		p.WeightMA = def.WeightMA
		p.WeightRSI = def.WeightRSI
		p.WeightMACD = def.WeightMACD
		p.WeightKDJ = def.WeightKDJ
		p.WeightBOLL = def.WeightBOLL
		p.WeightDivergence = def.WeightDivergence
	}
	if p.DivergenceLookback <= 4 {
		p.DivergenceLookback = def.DivergenceLookback
	}
	if p.DivergenceLookback > 120 {
		p.DivergenceLookback = 120
	}
	if p.ATRPeriod <= 1 {
		p.ATRPeriod = def.ATRPeriod
	}
	if p.TrailingStopPct < 0 {
		p.TrailingStopPct = 0
	}
	if p.ATRStopMult < 0 {
		p.ATRStopMult = 0
	}
	if p.LongLeverage <= 0 || math.IsNaN(p.LongLeverage) || math.IsInf(p.LongLeverage, 0) {
		p.LongLeverage = 1.0
	}
	if p.LongLeverage > 10 {
		p.LongLeverage = 10
	}
	if p.ShortLeverage <= 0 || math.IsNaN(p.ShortLeverage) || math.IsInf(p.ShortLeverage, 0) {
		p.ShortLeverage = 1.0
	}
	if p.ShortLeverage > 10 {
		p.ShortLeverage = 10
	}
	if p.TargetVolPct < 0 || math.IsNaN(p.TargetVolPct) || math.IsInf(p.TargetVolPct, 0) {
		p.TargetVolPct = 0
	}
	if p.TargetVolPct > 120 {
		p.TargetVolPct = 120
	}
	if p.TargetVolPct > 0 {
		if p.RebalanceDeadbandPct <= 0 {
			p.RebalanceDeadbandPct = 15.0
		}
		if p.RebalanceDeadbandPct > 50 {
			p.RebalanceDeadbandPct = 50
		}
	} else if p.RebalanceDeadbandPct < 0 {
		p.RebalanceDeadbandPct = 0
	}
	if p.AnnualDragPct < 0 || math.IsNaN(p.AnnualDragPct) || math.IsInf(p.AnnualDragPct, 0) {
		p.AnnualDragPct = 0
	}
	if p.AnnualDragPct > 30 {
		p.AnnualDragPct = 30
	}
	if p.DividendYieldPct < 0 || math.IsNaN(p.DividendYieldPct) || math.IsInf(p.DividendYieldPct, 0) {
		p.DividendYieldPct = 0
	}
	if p.DividendYieldPct > 20 {
		p.DividendYieldPct = 20
	}
	if p.LeftMinScore < 1 || p.LeftMinScore > 12 {
		return p, fmt.Errorf("左側共鳴門檻須介於 1 到 12")
	}
	if p.RightMinScore < 1 || p.RightMinScore > 12 {
		return p, fmt.Errorf("右側共鳴門檻須介於 1 到 12")
	}
	if p.LeftCooldownBars < 0 {
		p.LeftCooldownBars = 0
	}
	switch p.TradeMode {
	case "":
		p.TradeMode = def.TradeMode
	case ModeRightOnly, ModeLeftOnly, ModeCombined, ModeAdaptiveSwing, ModeDualEngine, ModeDualEngineOR, ModeDualEngineFast, ModeDualEngineMaxWave, ModeDualEngineV2, ModeTriCore, ModeDualEngineShield, ModeUniversalShield, ModeBearSwing, ModeSwing2Way, ModeWaveHunter, ModeWaveHunterV, ModeBullAlpha, ModeBearSniper, ModeChopHarvester:
	default:
		return p, fmt.Errorf("不支援的交易模式: %s", p.TradeMode)
	}
	if p.TradeMode == ModeAdaptiveSwing || p.TradeMode == ModeDualEngine || p.TradeMode == ModeDualEngineOR || p.TradeMode == ModeDualEngineFast || p.TradeMode == ModeDualEngineMaxWave || p.TradeMode == ModeDualEngineV2 || p.TradeMode == ModeTriCore || p.TradeMode == ModeDualEngineShield || p.TradeMode == ModeUniversalShield || p.TradeMode == ModeBearSwing || p.TradeMode == ModeSwing2Way || p.TradeMode == ModeWaveHunter || p.TradeMode == ModeWaveHunterV || p.TradeMode == ModeBullAlpha || p.TradeMode == ModeBearSniper || p.TradeMode == ModeChopHarvester {
		if p.IBSThreshold <= 0 {
			p.IBSThreshold = 0.30
		}
		if p.IBSThreshold < 0.05 {
			p.IBSThreshold = 0.05
		}
		if p.IBSThreshold > 0.55 {
			p.IBSThreshold = 0.55
		}
		if p.VolPeriod <= 0 {
			p.VolPeriod = 10
		}
		if p.VolPeriod < 5 {
			p.VolPeriod = 5
		}
		if p.VolPeriod > 60 {
			p.VolPeriod = 60
		}
		if p.CalmVolCapPct <= 0 {
			p.CalmVolCapPct = 20.0
		}
		if p.CalmVolCapPct < 8.0 {
			p.CalmVolCapPct = 8.0
		}
		if p.CalmVolCapPct > 60.0 {
			p.CalmVolCapPct = 60.0
		}
		if p.BearReboundRSI2 < 0 {
			p.BearReboundRSI2 = 0
		}
		if p.BearReboundRSI2 > 25 {
			p.BearReboundRSI2 = 25
		}
	}
	switch p.SlopeFilter {
	case "", SlopeNone:
		p.SlopeFilter = SlopeNone
	case SlopeFast, SlopeMid, SlopeSlow, SlopeFastSlow:
	default:
		return p, fmt.Errorf("不支援的斜率濾網: %s", p.SlopeFilter)
	}
	if p.SlopeLookback <= 0 {
		p.SlopeLookback = def.SlopeLookback
	}
	if p.SlopeLookback > 30 {
		p.SlopeLookback = 30
	}
	if p.ExitConfirmBars <= 0 {
		p.ExitConfirmBars = 1
	}
	if p.ExitConfirmBars > 5 {
		p.ExitConfirmBars = 5
	}
	switch p.LongExitRule {
	case "", ExitRuleFastMid:
		p.LongExitRule = ExitRuleFastMid
	case ExitRuleFastSlow, ExitRuleMidSlow, ExitRuleCloseSlow:
	default:
		return p, fmt.Errorf("不支援的多頭出場規則: %s", p.LongExitRule)
	}
	switch p.ShortCoverRule {
	case "", ExitRuleFastMid:
		p.ShortCoverRule = ExitRuleFastMid
	case ExitRuleFastSlow, ExitRuleMidSlow, ExitRuleCloseSlow:
	default:
		return p, fmt.Errorf("不支援的空頭回補規則: %s", p.ShortCoverRule)
	}
	switch p.ExecutionMode {
	case "":
		p.ExecutionMode = def.ExecutionMode
	case ExecNextOpen, ExecSameClose:
	default:
		return p, fmt.Errorf("不支援的成交時點: %s", p.ExecutionMode)
	}
	if p.StopLossPct < 0 || p.StopLossPct >= 100 {
		return p, fmt.Errorf("停損百分比須介於 0 到 100 之間")
	}
	if p.TakeProfitPct < 0 {
		return p, fmt.Errorf("停利百分比不可為負")
	}
	if p.FeeRate < 0 || p.SlippageRate < 0 {
		return p, fmt.Errorf("手續費與滑價率不可為負")
	}
	return p, nil
}

type SignalMarker struct {
	Index   int      `json:"index"`
	TimeMs  int64    `json:"time_ms"`
	Type    string   `json:"type"`
	Price   float64  `json:"price"`
	Score   int      `json:"score"`
	Reasons []string `json:"reasons"`
}

type ChartBar struct {
	TimeMs    int64    `json:"time_ms"`
	Open      float64  `json:"open"`
	High      float64  `json:"high"`
	Low       float64  `json:"low"`
	Close     float64  `json:"close"`
	FastMA    *float64 `json:"fast_ma,omitempty"`
	MidMA     *float64 `json:"mid_ma,omitempty"`
	SlowMA    *float64 `json:"slow_ma,omitempty"`
	BollUpper *float64 `json:"boll_upper,omitempty"`
	BollLower *float64 `json:"boll_lower,omitempty"`
}

type EquityPoint struct {
	TimeMs           int64   `json:"time_ms"`
	Equity           float64 `json:"equity"`
	BuyHoldEquity    float64 `json:"buy_hold_equity"`
	LevBuyHoldEquity float64 `json:"lev_buy_hold_equity,omitempty"`
	Position         int     `json:"position"`
	DrawdownPct      float64 `json:"drawdown_pct"`
	WeightPct        float64 `json:"weight_pct,omitempty"`
	OpenWeightPct    float64 `json:"-"`
	NextTargetPos    int     `json:"-"`
	NextTargetWeight float64 `json:"-"`
}

func setCausalNextTarget(pt *EquityPoint, signedW float64) {
	if signedW > 1e-6 {
		pt.NextTargetPos = 1
		pt.NextTargetWeight = math.Min(1.0, signedW)
	} else if signedW < -1e-6 {
		pt.NextTargetPos = -1
		pt.NextTargetWeight = math.Min(1.0, -signedW)
	} else {
		pt.NextTargetPos = 0
		pt.NextTargetWeight = 0
	}
}

type TradeRecord struct {
	TradeID     int     `json:"trade_id"`
	Side        string  `json:"side"` // "long" | "short"
	EntryIndex  int     `json:"entry_index"`
	EntryTimeMs int64   `json:"entry_time_ms"`
	EntryPrice  float64 `json:"entry_price"`
	EntryReason string  `json:"entry_reason"`
	ExitIndex   int     `json:"exit_index"`
	ExitTimeMs  int64   `json:"exit_time_ms"`
	ExitPrice   float64 `json:"exit_price"`
	ExitReason  string  `json:"exit_reason"`
	HoldBars    int     `json:"hold_bars"`
	ReturnPct   float64 `json:"return_pct"`
}

type SideStats struct {
	Trades       int     `json:"trades"`
	WinRate      float64 `json:"win_rate"`
	AvgReturnPct float64 `json:"avg_return_pct"`
	TotalContrib float64 `json:"total_contrib_pct"`
}

type Summary struct {
	TotalReturnPct      float64   `json:"total_return_pct"`
	AnnualizedReturnPct float64   `json:"annualized_return_pct"`
	BuyHoldReturnPct    float64   `json:"buy_hold_return_pct"`
	LevBuyHoldReturnPct float64   `json:"lev_buy_hold_return_pct,omitempty"`
	ExcessReturnPct     float64   `json:"excess_return_pct"`
	MaxDrawdownPct       float64   `json:"max_drawdown_pct"`
	MaxUnderwaterBars    int       `json:"max_underwater_bars"`
	MaxUnderwaterDays    int       `json:"max_underwater_days"`
	MaxUnderwaterStartMs int64     `json:"max_underwater_start_ms,omitempty"`
	MaxUnderwaterEndMs   int64     `json:"max_underwater_end_ms,omitempty"`
	MaxUnderwaterOngoing bool      `json:"max_underwater_ongoing,omitempty"`
	CalmarRatio          float64   `json:"calmar_ratio"`
	BuyHoldMaxDDPct     float64   `json:"buy_hold_max_drawdown_pct"`
	LevBuyHoldMaxDDPct  float64   `json:"lev_buy_hold_max_drawdown_pct,omitempty"`
	TradeCount          int       `json:"trade_count"`
	WinRate             float64   `json:"win_rate"`
	ProfitFactor        float64   `json:"profit_factor"`
	AvgReturnPct        float64   `json:"avg_return_pct"`
	AvgHoldBars         float64   `json:"avg_hold_bars"`
	StopLossCount       int       `json:"stop_loss_count"`
	TakeProfitCount     int       `json:"take_profit_count"`
	SignalCounts        map[string]int `json:"signal_counts"`
	Long                SideStats `json:"long"`
	Short               SideStats `json:"short"`
}

type BacktestResult struct {
	Params  Params         `json:"params"`
	Summary Summary        `json:"summary"`
	Bars    []ChartBar     `json:"bars"`
	Signals []SignalMarker `json:"signals"`
	Equity  []EquityPoint  `json:"equity"`
	Trades  []TradeRecord  `json:"trades"`
}

type indicatorSeries struct {
	fastMA    []float64
	midMA     []float64
	slowMA    []float64
	rsi       []float64
	macdDif   []float64
	macdDea   []float64
	macdHist  []float64
	kdjK      []float64
	kdjD      []float64
	kdjJ      []float64
	bollMid   []float64
	bollUpper []float64
	bollLower   []float64
	atr         []float64
	ibs         []float64
	realizedVol []float64
	rsi2        []float64
	readyAt     int
}

// RunBacktest computes all five indicators in single-pass O(N), detects
// left/right resonance signals, and simulates full-position (+1 / 0 / -1)
// long/short trading with optional fixed SL/TP.
func RunBacktest(bars []Bar, rawParams Params) (BacktestResult, error) {
	params, err := NormalizeAndValidate(rawParams)
	if err != nil {
		return BacktestResult{}, err
	}
	n := len(bars)
	minNeeded := maxInt(params.SlowMA, maxInt(params.MACDSlow+params.MACDSignal, maxInt(params.BOLLPeriod, params.RSIPeriod+1)))
	if n < minNeeded+2 {
		return BacktestResult{}, fmt.Errorf("K 線筆數不足（目前 %d 根，此參數至少需要 %d 根）", n, minNeeded+2)
	}

	ind := computeIndicators(bars, params)
	var (
		signals []SignalMarker
		summary Summary
		equity  []EquityPoint
		trades  []TradeRecord
	)
	if params.TradeMode == ModeDualEngine {
		summary, equity, trades, signals = simulateDualEngine(bars, ind, params)
	} else if params.TradeMode == ModeDualEngineOR || params.TradeMode == ModeDualEngineFast || params.TradeMode == ModeDualEngineMaxWave {
		summary, equity, trades, signals = simulateDualEngineOR(bars, ind, params)
	} else if params.TradeMode == ModeDualEngineV2 {
		summary, equity, trades, signals = simulateDualEngineV2(bars, ind, params)
	} else if params.TradeMode == ModeTriCore || params.TradeMode == ModeDualEngineShield {
		summary, equity, trades, signals = simulateTriCore(bars, ind, params)
	} else if params.TradeMode == ModeUniversalShield {
		summary, equity, trades, signals = simulateUniversalShield(bars, params)
	} else if params.TradeMode == ModeBearSwing {
		summary, equity, trades, signals = simulateBearSwing(bars, ind, params)
	} else if params.TradeMode == ModeSwing2Way {
		summary, equity, trades, signals = simulateSwing2Way(bars, ind, params)
	} else if params.TradeMode == ModeWaveHunter || params.TradeMode == ModeWaveHunterV {
		summary, equity, trades, signals = simulateWaveHunter(bars, ind, params)
	} else if params.TradeMode == ModeBullAlpha {
		summary, equity, trades, signals = simulateBullAlpha(bars, ind, params)
	} else if params.TradeMode == ModeBearSniper {
		summary, equity, trades, signals = simulateBearSniper(bars, ind, params)
	} else if params.TradeMode == ModeChopHarvester {
		summary, equity, trades, signals = simulateChopHarvester(bars, ind, params)
	} else {
		var barSignals []barSignalFlags
		signals, barSignals = detectResonanceSignals(bars, ind, params)
		summary, equity, trades = simulateTrades(bars, barSignals, ind.atr, params)
	}

	sigCounts := map[string]int{
		SignalLeftBuy:    0,
		SignalLeftSell:   0,
		SignalRightEntry: 0,
		SignalRightExit:  0,
		SignalLongExit:   0,
		SignalShortCover: 0,
	}
	for _, s := range signals {
		sigCounts[s.Type]++
	}
	summary.SignalCounts = sigCounts
	populateSummaryUnderwater(&summary, equity)

	chartBars := make([]ChartBar, n)
	for i := 0; i < n; i++ {
		cb := ChartBar{
			TimeMs: bars[i].TimeMs,
			Open:   bars[i].Open,
			High:   bars[i].High,
			Low:    bars[i].Low,
			Close:  bars[i].Close,
		}
		if i >= params.FastMA-1 {
			v := round4(ind.fastMA[i])
			cb.FastMA = &v
		}
		if i >= params.MidMA-1 {
			v := round4(ind.midMA[i])
			cb.MidMA = &v
		}
		if i >= params.SlowMA-1 {
			v := round4(ind.slowMA[i])
			cb.SlowMA = &v
		}
		if i >= params.BOLLPeriod-1 {
			u := round4(ind.bollUpper[i])
			l := round4(ind.bollLower[i])
			cb.BollUpper = &u
			cb.BollLower = &l
		}
		chartBars[i] = cb
	}

	return BacktestResult{
		Params:  params,
		Summary: summary,
		Bars:    chartBars,
		Signals: signals,
		Equity:  equity,
		Trades:  trades,
	}, nil
}

func computeIndicators(bars []Bar, p Params) indicatorSeries {
	n := len(bars)
	ind := indicatorSeries{
		fastMA:    computeEMA(bars, p.FastMA),
		midMA:     computeEMA(bars, p.MidMA),
		slowMA:    computeEMA(bars, p.SlowMA),
		rsi:       computeRSI(bars, p.RSIPeriod),
		bollMid:   make([]float64, n),
		bollUpper: make([]float64, n),
		bollLower: make([]float64, n),
		kdjK:      make([]float64, n),
		kdjD:      make([]float64, n),
		kdjJ:      make([]float64, n),
		atr:       computeATR(bars, p.ATRPeriod),
	}

	// MACD (O(N))
	emaFast := computeEMA(bars, p.MACDFast)
	emaSlow := computeEMA(bars, p.MACDSlow)
	ind.macdDif = make([]float64, n)
	ind.macdDea = make([]float64, n)
	ind.macdHist = make([]float64, n)
	alphaSig := 2.0 / float64(p.MACDSignal+1)
	for i := 0; i < n; i++ {
		ind.macdDif[i] = emaFast[i] - emaSlow[i]
		if i == 0 {
			ind.macdDea[i] = ind.macdDif[i]
		} else {
			ind.macdDea[i] = alphaSig*ind.macdDif[i] + (1-alphaSig)*ind.macdDea[i-1]
		}
		ind.macdHist[i] = ind.macdDif[i] - ind.macdDea[i]
	}

	// BOLL via rolling sum & sum-of-squares (O(N))
	sum := 0.0
	sumSq := 0.0
	bp := p.BOLLPeriod
	for i := 0; i < n; i++ {
		c := bars[i].Close
		sum += c
		sumSq += c * c
		if i >= bp {
			old := bars[i-bp].Close
			sum -= old
			sumSq -= old * old
		}
		if i >= bp-1 {
			mean := sum / float64(bp)
			variance := sumSq/float64(bp) - mean*mean
			if variance < 0 {
				variance = 0
			}
			std := math.Sqrt(variance)
			ind.bollMid[i] = mean
			ind.bollUpper[i] = mean + p.BOLLStdDev*std
			ind.bollLower[i] = mean - p.BOLLStdDev*std
		}
	}

	// KDJ with monotonic deques for rolling high/low (O(N))
	maxQ := make([]int, 0, p.KDJPeriod+2)
	minQ := make([]int, 0, p.KDJPeriod+2)
	maxH, minH := 0, 0
	kVal, dVal := 50.0, 50.0
	for i := 0; i < n; i++ {
		for len(maxQ) > maxH && bars[maxQ[len(maxQ)-1]].High <= bars[i].High {
			maxQ = maxQ[:len(maxQ)-1]
		}
		maxQ = append(maxQ, i)
		for maxH < len(maxQ) && maxQ[maxH] <= i-p.KDJPeriod {
			maxH++
		}

		for len(minQ) > minH && bars[minQ[len(minQ)-1]].Low >= bars[i].Low {
			minQ = minQ[:len(minQ)-1]
		}
		minQ = append(minQ, i)
		for minH < len(minQ) && minQ[minH] <= i-p.KDJPeriod {
			minH++
		}

		if maxH > 512 && maxH*2 > len(maxQ) {
			maxQ = append(maxQ[:0], maxQ[maxH:]...)
			maxH = 0
		}
		if minH > 512 && minH*2 > len(minQ) {
			minQ = append(minQ[:0], minQ[minH:]...)
			minH = 0
		}

		hi := bars[maxQ[maxH]].High
		lo := bars[minQ[minH]].Low
		rsv := 50.0
		if hi > lo {
			rsv = (bars[i].Close - lo) / (hi - lo) * 100.0
		}
		kVal = (2.0/3.0)*kVal + (1.0/3.0)*rsv
		dVal = (2.0/3.0)*dVal + (1.0/3.0)*kVal
		ind.kdjK[i] = kVal
		ind.kdjD[i] = dVal
		ind.kdjJ[i] = 3.0*kVal - 2.0*dVal
	}

	ind.readyAt = maxInt(p.SlowMA, maxInt(p.BOLLPeriod, maxInt(p.MACDSlow+p.MACDSignal, maxInt(p.RSIPeriod+1, p.KDJPeriod))))
	if p.TradeMode == ModeAdaptiveSwing {
		ind.ibs = computeIBS(bars)
		// Use downside semi-volatility for calmTrend gating so upside rocket rallies
		// (like strong semiconductor breakouts) are never falsely blocked as "high volatility".
		ind.realizedVol = computeDownsideVol(bars, p.VolPeriod)
		ind.rsi2 = computeRSI(bars, 2)
		ind.readyAt = maxInt(p.SlowMA, p.VolPeriod+2)
	}
	return ind
}

func computeIBS(bars []Bar) []float64 {
	n := len(bars)
	out := make([]float64, n)
	for i := 0; i < n; i++ {
		rng := bars[i].High - bars[i].Low
		if rng > 0 {
			out[i] = (bars[i].Close - bars[i].Low) / rng
		} else {
			out[i] = 0.5
		}
	}
	return out
}

// computeDownsideVol computes annualized downside semi-volatility (only negative daily returns r < 0),
// scaled by sqrt(2) so a symmetric normal return series has DownsideVol == TotalVol.
// Upside surges do not inflate DownsideVol, preventing missed bull breakouts.
func computeDownsideVol(bars []Bar, period int) []float64 {
	n := len(bars)
	out := make([]float64, n)
	if n == 0 || period <= 1 {
		return out
	}
	negSq := make([]float64, n)
	for i := 1; i < n; i++ {
		if bars[i-1].Close > 0 && bars[i].Close > 0 {
			r := math.Log(bars[i].Close / bars[i-1].Close)
			if r < 0 {
				negSq[i] = r * r
			}
		}
	}
	sumSq := 0.0
	scale := math.Sqrt(2.0*252.0) * 100.0
	for i := 1; i < n; i++ {
		sumSq += negSq[i]
		if i > period {
			sumSq -= negSq[i-period]
		}
		if i >= period {
			out[i] = math.Sqrt(sumSq/float64(period)) * scale
		}
	}
	return out
}

func computeRealizedVol(bars []Bar, period int) []float64 {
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
	sum := 0.0
	sumSq := 0.0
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
			variance := sumSq/float64(period) - mean*mean
			if variance < 0 {
				variance = 0
			}
			out[i] = math.Sqrt(variance) * scale
		}
	}
	return out
}

func computeATR(bars []Bar, period int) []float64 {
	n := len(bars)
	out := make([]float64, n)
	if n == 0 || period <= 0 {
		return out
	}
	trSum := 0.0
	for i := 0; i < n; i++ {
		tr := bars[i].High - bars[i].Low
		if i > 0 {
			prevClose := bars[i-1].Close
			hDiff := math.Abs(bars[i].High - prevClose)
			lDiff := math.Abs(bars[i].Low - prevClose)
			if hDiff > tr {
				tr = hDiff
			}
			if lDiff > tr {
				tr = lDiff
			}
		}
		if i < period {
			trSum += tr
			out[i] = trSum / float64(i+1)
		} else {
			out[i] = (out[i-1]*float64(period-1) + tr) / float64(period)
		}
	}
	return out
}

func computeEMA(bars []Bar, period int) []float64 {
	n := len(bars)
	out := make([]float64, n)
	if n == 0 {
		return out
	}
	alpha := 2.0 / float64(period+1)
	out[0] = bars[0].Close
	for i := 1; i < n; i++ {
		out[i] = alpha*bars[i].Close + (1-alpha)*out[i-1]
	}
	return out
}

func computeRSI(bars []Bar, period int) []float64 {
	n := len(bars)
	out := make([]float64, n)
	for i := range out {
		out[i] = 50
	}
	if n <= period {
		return out
	}
	gainSum, lossSum := 0.0, 0.0
	for i := 1; i <= period; i++ {
		diff := bars[i].Close - bars[i-1].Close
		if diff > 0 {
			gainSum += diff
		} else {
			lossSum -= diff
		}
	}
	avgGain := gainSum / float64(period)
	avgLoss := lossSum / float64(period)
	out[period] = rsiFromAvg(avgGain, avgLoss)
	for i := period + 1; i < n; i++ {
		diff := bars[i].Close - bars[i-1].Close
		gain, loss := 0.0, 0.0
		if diff > 0 {
			gain = diff
		} else {
			loss = -diff
		}
		avgGain = (avgGain*float64(period-1) + gain) / float64(period)
		avgLoss = (avgLoss*float64(period-1) + loss) / float64(period)
		out[i] = rsiFromAvg(avgGain, avgLoss)
	}
	return out
}

func rsiFromAvg(avgGain, avgLoss float64) float64 {
	if avgLoss == 0 {
		if avgGain == 0 {
			return 50
		}
		return 100
	}
	rs := avgGain / avgLoss
	return 100 - 100/(1+rs)
}

type barSignalFlags struct {
	leftBuy    bool
	leftSell   bool
	rightEntry bool
	rightExit  bool
	longExit   bool
	shortCover bool
}

func detectResonanceSignals(bars []Bar, ind indicatorSeries, p Params) ([]SignalMarker, []barSignalFlags) {
	if p.TradeMode == ModeAdaptiveSwing {
		return detectAdaptiveSwingSignals(bars, ind, p)
	}
	n := len(bars)
	markers := make([]SignalMarker, 0, 64)
	flags := make([]barSignalFlags, n)

	lastLeftBuy := -1_000_000
	lastLeftSell := -1_000_000
	rightState := 0 // 1 = bullish, -1 = bearish, 0 = neutral
	inLongLeg := false
	inShortLeg := false
	prevHadBullDiv := false
	prevHadBearDiv := false
	prevBullSlopeOK := false
	prevBearSlopeOK := false
	leftBuyConsumedRSI := false
	leftSellConsumedRSI := false
	leftBuyConsumedBOLL := false
	leftSellConsumedBOLL := false
	leftBuyConsumedBias := false
	leftSellConsumedBias := false

	wantLeft := p.TradeMode == ModeLeftOnly || p.TradeMode == ModeCombined
	wantRight := p.TradeMode == ModeRightOnly || p.TradeMode == ModeCombined

	for i := ind.readyAt; i < n; i++ {
		if i < 2 {
			continue
		}
		b := bars[i]
		prev := bars[i-1]
		if b.Close <= 0 || prev.Close <= 0 || ind.slowMA[i] <= 0 || ind.slowMA[i-1] <= 0 {
			continue
		}
		prevBiasPct := (prev.Close - ind.slowMA[i-1]) / ind.slowMA[i-1] * 100.0
		currBiasPct := (b.Close - ind.slowMA[i]) / ind.slowMA[i] * 100.0

		// Reset each oscillator/band/bias extreme latch ONLY when it genuinely returns to neutral
		// (RSI crosses 50, price returns to BOLL midline, bias returns to 0% at slow MA),
		// preventing slow bull/bear staircases from spamming consecutive same-side signals.
		if ind.rsi[i] >= 50 {
			leftBuyConsumedRSI = false
		}
		if ind.rsi[i] <= 50 {
			leftSellConsumedRSI = false
		}
		if b.Close >= ind.bollMid[i] {
			leftBuyConsumedBOLL = false
		}
		if b.Close <= ind.bollMid[i] {
			leftSellConsumedBOLL = false
		}
		if currBiasPct >= 0 {
			leftBuyConsumedBias = false
		}
		if currBiasPct <= 0 {
			leftSellConsumedBias = false
		}

		// 1) Left-side Buy: each enabled extreme factor fires at most once until returning to neutral.
		recentRSIOversold := ind.rsi[i] <= p.RSIOversold || ind.rsi[i-1] <= p.RSIOversold || ind.rsi[i-2] <= p.RSIOversold
		recentTouchedLower := false
		for k := 0; k < 5 && i-k >= 0; k++ {
			if bars[i-k].Low <= ind.bollLower[i-k] {
				recentTouchedLower = true
			}
		}
		divBullReason, hasBullDiv := "", false
		if wantLeft && p.WeightDivergence > 0 && i >= p.DivergenceLookback+2 {
			divBullReason, hasBullDiv = detectBullishDivergence(bars, ind, i, p.DivergenceLookback)
		}
		firstBullDiv := hasBullDiv && !prevHadBullDiv
		prevHadBullDiv = hasBullDiv

		rsiOversoldReady := recentRSIOversold && !leftBuyConsumedRSI && ind.rsi[i] > ind.rsi[i-1]
		leftBuyExtremeOK := p.WeightRSI == 0 || rsiOversoldReady || firstBullDiv
		lbScore := 0
		lbReasons := make([]string, 0, 6)
		lbTurningUp := b.Close > prev.Close || b.Close > b.Open
		if wantLeft && lbTurningUp && leftBuyExtremeOK {
			if p.WeightBOLL > 0 && !leftBuyConsumedBOLL {
				reclaimed := recentTouchedLower && b.Close > ind.bollLower[i]
				if reclaimed {
					lbScore += p.WeightBOLL
					lbReasons = append(lbReasons, "觸及BOLL下軌後站回")
				}
			}
			if p.WeightRSI > 0 {
				if rsiOversoldReady {
					lbScore += p.WeightRSI
					lbReasons = append(lbReasons, fmt.Sprintf("RSI超賣拐頭向上(%.1f)", ind.rsi[i]))
				}
			}
			if p.WeightKDJ > 0 {
				lowZone := ind.kdjK[i-1] <= p.KDJLow+10 || ind.kdjJ[i-1] <= 10
				goldenCross := ind.kdjK[i-1] <= ind.kdjD[i-1] && ind.kdjK[i] > ind.kdjD[i]
				if lowZone && goldenCross {
					lbScore += p.WeightKDJ
					lbReasons = append(lbReasons, fmt.Sprintf("KDJ低檔金叉(K=%.0f)", ind.kdjK[i]))
				}
			}
			if p.WeightMACD > 0 {
				histTurn := ind.macdHist[i-1] < 0 && ind.macdHist[i-1] <= ind.macdHist[i-2] && ind.macdHist[i] > ind.macdHist[i-1]
				difCross := ind.macdDif[i-1] <= ind.macdDea[i-1] && ind.macdDif[i] > ind.macdDea[i] && ind.macdDif[i] < 0
				if histTurn || difCross {
					lbScore += p.WeightMACD
					lbReasons = append(lbReasons, "MACD綠柱首根縮腳/低檔金叉")
				}
			}
			if p.WeightMA > 0 && !leftBuyConsumedBias {
				if (prevBiasPct <= -p.BiasThresholdPct || currBiasPct <= -p.BiasThresholdPct) && b.Close > prev.Close {
					lbScore += p.WeightMA
					lbReasons = append(lbReasons, fmt.Sprintf("負乖離止跌反彈(%.1f%%)", currBiasPct))
				}
			}
			if firstBullDiv {
				lbScore += p.WeightDivergence
				lbReasons = append(lbReasons, divBullReason)
			}
		}

		// 2) Left-side Sell: each enabled extreme factor fires at most once until returning to neutral.
		recentRSIOverbought := ind.rsi[i] >= p.RSIOverbought || ind.rsi[i-1] >= p.RSIOverbought || ind.rsi[i-2] >= p.RSIOverbought
		recentTouchedUpper := false
		for k := 0; k < 5 && i-k >= 0; k++ {
			if bars[i-k].High >= ind.bollUpper[i-k] {
				recentTouchedUpper = true
			}
		}
		divBearReason, hasBearDiv := "", false
		if wantLeft && p.WeightDivergence > 0 && i >= p.DivergenceLookback+2 {
			divBearReason, hasBearDiv = detectBearishDivergence(bars, ind, i, p.DivergenceLookback)
		}
		firstBearDiv := hasBearDiv && !prevHadBearDiv
		prevHadBearDiv = hasBearDiv

		rsiOverboughtReady := recentRSIOverbought && !leftSellConsumedRSI && ind.rsi[i] < ind.rsi[i-1]
		leftSellExtremeOK := p.WeightRSI == 0 || rsiOverboughtReady || firstBearDiv
		lsScore := 0
		lsReasons := make([]string, 0, 6)
		lsTurningDown := b.Close < prev.Close || b.Close < b.Open
		if wantLeft && lsTurningDown && leftSellExtremeOK {
			if p.WeightBOLL > 0 && !leftSellConsumedBOLL {
				fellBack := recentTouchedUpper && b.Close < ind.bollUpper[i]
				if fellBack {
					lsScore += p.WeightBOLL
					lsReasons = append(lsReasons, "觸及BOLL上軌後回落")
				}
			}
			if p.WeightRSI > 0 {
				if rsiOverboughtReady {
					lsScore += p.WeightRSI
					lsReasons = append(lsReasons, fmt.Sprintf("RSI超買拐頭向下(%.1f)", ind.rsi[i]))
				}
			}
			if p.WeightKDJ > 0 {
				highZone := ind.kdjK[i-1] >= p.KDJHigh-10 || ind.kdjJ[i-1] >= 90
				deathCross := ind.kdjK[i-1] >= ind.kdjD[i-1] && ind.kdjK[i] < ind.kdjD[i]
				if highZone && deathCross {
					lsScore += p.WeightKDJ
					lsReasons = append(lsReasons, fmt.Sprintf("KDJ高檔死叉(K=%.0f)", ind.kdjK[i]))
				}
			}
			if p.WeightMACD > 0 {
				histTurn := ind.macdHist[i-1] > 0 && ind.macdHist[i-1] >= ind.macdHist[i-2] && ind.macdHist[i] < ind.macdHist[i-1]
				difCross := ind.macdDif[i-1] >= ind.macdDea[i-1] && ind.macdDif[i] < ind.macdDea[i] && ind.macdDif[i] > 0
				if histTurn || difCross {
					lsScore += p.WeightMACD
					lsReasons = append(lsReasons, "MACD紅柱首根縮短/高檔死叉")
				}
			}
			if p.WeightMA > 0 && !leftSellConsumedBias {
				if (prevBiasPct >= p.BiasThresholdPct || currBiasPct >= p.BiasThresholdPct) && b.Close < prev.Close {
					lsScore += p.WeightMA
					lsReasons = append(lsReasons, fmt.Sprintf("正乖離見頂回落(+%.1f%%)", currBiasPct))
				}
			}
			if firstBearDiv {
				lsScore += p.WeightDivergence
				lsReasons = append(lsReasons, divBearReason)
			}
		}

		// Macro regime filter (strictly causal): long entries require Close > SlowMA; short entries require Close < SlowMA.
		bullRegimeOK := !p.RegimeFilter || b.Close > ind.slowMA[i]
		bearRegimeOK := !p.RegimeFilter || b.Close < ind.slowMA[i]

		if wantLeft && bullRegimeOK && lbScore >= p.LeftMinScore && lbScore > lsScore && i-lastLeftBuy > p.LeftCooldownBars {
			flags[i].leftBuy = true
			lastLeftBuy = i
			leftBuyConsumedRSI = true
			leftBuyConsumedBOLL = true
			leftBuyConsumedBias = true
			inLongLeg = true
			inShortLeg = false
			if rightState == -1 {
				rightState = 0
			}
			markers = append(markers, SignalMarker{
				Index:   i,
				TimeMs:  b.TimeMs,
				Type:    SignalLeftBuy,
				Price:   b.Low,
				Score:   lbScore,
				Reasons: lbReasons,
			})
		} else if wantLeft && lsScore >= p.LeftMinScore && lsScore > lbScore && i-lastLeftSell > p.LeftCooldownBars {
			// In long-only mode (or combined mode where left_sell only takes profit on longs),
			// do not emit meaningless left_sell dots when already flat.
			canEmitLeftSell := inLongLeg || (p.TradeMode == ModeLeftOnly && p.AllowShort)
			if canEmitLeftSell {
				flags[i].leftSell = true
				lastLeftSell = i
				leftSellConsumedRSI = true
				leftSellConsumedBOLL = true
				leftSellConsumedBias = true
				inLongLeg = false
				if rightState == 1 {
					rightState = 0
				}
				if p.TradeMode == ModeLeftOnly && p.AllowShort {
					inShortLeg = true
				}
				markers = append(markers, SignalMarker{
					Index:   i,
					TimeMs:  b.TimeMs,
					Type:    SignalLeftSell,
					Price:   b.High,
					Score:   lsScore,
					Reasons: lsReasons,
				})
			}
		}

		// 3) Right-side Entry (swing trend confirmation: require MA fast>mid alignment to filter choppy noise)
		reScore := 0
		reReasons := make([]string, 0, 5)
		reTrendConfirmed := p.WeightMA == 0 || (ind.fastMA[i] > ind.midMA[i] && b.Close > ind.midMA[i])
		reFreshFlip := false
		if p.WeightMA > 0 && ind.fastMA[i] > ind.midMA[i] {
			reScore += p.WeightMA
			reReasons = append(reReasons, "快線站上中線")
			if ind.fastMA[i-1] <= ind.midMA[i-1] {
				reFreshFlip = true
			}
		}
		if p.WeightBOLL > 0 && b.Close > ind.midMA[i] && b.Close >= ind.bollMid[i] {
			reScore += p.WeightBOLL
			reReasons = append(reReasons, "價格站上均線/BOLL中軌")
			if prev.Close <= ind.midMA[i-1] || prev.Close < ind.bollMid[i-1] {
				reFreshFlip = true
			}
		}
		if p.WeightMACD > 0 && ind.macdDif[i] > ind.macdDea[i] && ind.macdHist[i] > 0 {
			reScore += p.WeightMACD
			reReasons = append(reReasons, "MACD多頭動能")
			if ind.macdHist[i-1] <= 0 && ind.macdHist[i] > 0 {
				reFreshFlip = true
			}
		}
		if p.WeightRSI > 0 && ind.rsi[i] > 52 {
			reScore += p.WeightRSI
			reReasons = append(reReasons, fmt.Sprintf("RSI強勢(%.1f)", ind.rsi[i]))
			if ind.rsi[i-1] <= 52 {
				reFreshFlip = true
			}
		}
		if p.WeightKDJ > 0 && ind.kdjK[i] > ind.kdjD[i] && ind.kdjK[i] > 50 {
			reScore += p.WeightKDJ
			reReasons = append(reReasons, "KDJ多頭排列")
		}

		// 4) Right-side Exit (swing bear confirmation: require MA fast<mid alignment to filter choppy noise)
		rxScore := 0
		rxReasons := make([]string, 0, 5)
		rxTrendConfirmed := p.WeightMA == 0 || (ind.fastMA[i] < ind.midMA[i] && b.Close < ind.midMA[i])
		rxFreshFlip := false
		if p.WeightMA > 0 && ind.fastMA[i] < ind.midMA[i] {
			rxScore += p.WeightMA
			rxReasons = append(rxReasons, "快線跌破中線")
			if ind.fastMA[i-1] >= ind.midMA[i-1] {
				rxFreshFlip = true
			}
		}
		if p.WeightBOLL > 0 && b.Close < ind.midMA[i] && b.Close <= ind.bollMid[i] {
			rxScore += p.WeightBOLL
			rxReasons = append(rxReasons, "價格跌破均線/BOLL中軌")
			if prev.Close >= ind.midMA[i-1] || prev.Close > ind.bollMid[i-1] {
				rxFreshFlip = true
			}
		}
		if p.WeightMACD > 0 && ind.macdDif[i] < ind.macdDea[i] && ind.macdHist[i] < 0 {
			rxScore += p.WeightMACD
			rxReasons = append(rxReasons, "MACD空頭動能")
			if ind.macdHist[i-1] >= 0 && ind.macdHist[i] < 0 {
				rxFreshFlip = true
			}
		}
		if p.WeightRSI > 0 && ind.rsi[i] < 48 {
			rxScore += p.WeightRSI
			rxReasons = append(rxReasons, fmt.Sprintf("RSI轉弱(%.1f)", ind.rsi[i]))
			if ind.rsi[i-1] >= 48 {
				rxFreshFlip = true
			}
		}
		if p.WeightKDJ > 0 && ind.kdjK[i] < ind.kdjD[i] && ind.kdjK[i] < 50 {
			rxScore += p.WeightKDJ
			rxReasons = append(rxReasons, "KDJ空頭排列")
		}

		// 5) MA Slope filter (strictly causal: compares MA[i] vs MA[i-slopeLookback])
		slopeK := p.SlopeLookback
		if slopeK < 1 {
			slopeK = 1
		}
		bullSlopeOK := true
		bearSlopeOK := true
		if p.SlopeFilter != SlopeNone && i >= slopeK {
			fastUp := ind.fastMA[i] > ind.fastMA[i-slopeK]
			fastDn := ind.fastMA[i] < ind.fastMA[i-slopeK]
			midUp := ind.midMA[i] > ind.midMA[i-slopeK]
			midDn := ind.midMA[i] < ind.midMA[i-slopeK]
			slowUp := ind.slowMA[i] > ind.slowMA[i-slopeK]
			slowDn := ind.slowMA[i] < ind.slowMA[i-slopeK]
			switch p.SlopeFilter {
			case SlopeFast:
				bullSlopeOK = fastUp
				bearSlopeOK = fastDn
			case SlopeMid:
				bullSlopeOK = midUp
				bearSlopeOK = midDn
			case SlopeSlow:
				bullSlopeOK = slowUp
				bearSlopeOK = slowDn
			case SlopeFastSlow:
				bullSlopeOK = fastUp && slowUp
				bearSlopeOK = fastDn && slowDn
			}
		}
		if p.SlopeFilter != SlopeNone {
			if bullSlopeOK && !prevBullSlopeOK {
				reFreshFlip = true
			}
			if bearSlopeOK && !prevBearSlopeOK {
				rxFreshFlip = true
			}
		}
		prevBullSlopeOK = bullSlopeOK
		prevBearSlopeOK = bearSlopeOK

		// 5) Independent Long-Exit (做多賣出 → 平多轉空手) & Short-Cover (做空回補 → 平空轉空手)
		//    Supports ExitConfirmBars (1..5 consecutive bars) to filter 1-day fakeout whipsaws.
		confirmN := p.ExitConfirmBars
		if confirmN < 1 {
			confirmN = 1
		}
		justClosedLong := false
		justClosedShort := false
		if wantRight && inLongLeg && i >= confirmN {
			longExitHit := true
			longExitReason := ""
			for k := 0; k < confirmN; k++ {
				idx := i - k
				switch p.LongExitRule {
				case ExitRuleFastSlow:
					if ind.fastMA[idx] >= ind.slowMA[idx] {
						longExitHit = false
					}
					longExitReason = "快線跌破慢線(多單賣出)"
				case ExitRuleMidSlow:
					if ind.midMA[idx] >= ind.slowMA[idx] {
						longExitHit = false
					}
					longExitReason = "中線下穿慢線(多單賣出)"
				case ExitRuleCloseSlow:
					if bars[idx].Close >= ind.slowMA[idx] {
						longExitHit = false
					}
					longExitReason = "收盤跌破慢線(多單賣出)"
				default: // ExitRuleFastMid
					if ind.fastMA[idx] >= ind.midMA[idx] {
						longExitHit = false
					}
					longExitReason = "快線下穿中線(多單賣出)"
				}
				if !longExitHit {
					break
				}
			}
			if longExitHit {
				flags[i].longExit = true
				inLongLeg = false
				justClosedLong = true
				if rightState == 1 {
					rightState = 0
				}
				markers = append(markers, SignalMarker{
					Index:   i,
					TimeMs:  b.TimeMs,
					Type:    SignalLongExit,
					Price:   b.High,
					Score:   rxScore,
					Reasons: []string{longExitReason},
				})
			}
		}

		if wantRight && p.AllowShort && inShortLeg && i >= confirmN {
			shortCoverHit := true
			shortCoverReason := ""
			for k := 0; k < confirmN; k++ {
				idx := i - k
				switch p.ShortCoverRule {
				case ExitRuleFastSlow:
					if ind.fastMA[idx] <= ind.slowMA[idx] {
						shortCoverHit = false
					}
					shortCoverReason = "快線站上慢線(空單回補)"
				case ExitRuleMidSlow:
					if ind.midMA[idx] <= ind.slowMA[idx] {
						shortCoverHit = false
					}
					shortCoverReason = "中線上穿慢線(空單回補)"
				case ExitRuleCloseSlow:
					if bars[idx].Close <= ind.slowMA[idx] {
						shortCoverHit = false
					}
					shortCoverReason = "收盤站上慢線(空單回補)"
				default: // ExitRuleFastMid
					if ind.fastMA[idx] <= ind.midMA[idx] {
						shortCoverHit = false
					}
					shortCoverReason = "快線上穿中線(空單回補)"
				}
				if !shortCoverHit {
					break
				}
			}
			if shortCoverHit {
				flags[i].shortCover = true
				inShortLeg = false
				justClosedShort = true
				if rightState == -1 {
					rightState = 0
				}
				markers = append(markers, SignalMarker{
					Index:   i,
					TimeMs:  b.TimeMs,
					Type:    SignalShortCover,
					Price:   b.Low,
					Score:   reScore,
					Reasons: []string{shortCoverReason},
				})
			}
		}

		// 6) Right-side Entry / Short Entry (with Macro Regime & MA Slope filter)
		if wantRight && !justClosedLong && !justClosedShort && !inLongLeg && !inShortLeg {
			if bullRegimeOK && bullSlopeOK && reTrendConfirmed && reScore >= p.RightMinScore && reScore > rxScore && rightState != 1 && (reFreshFlip || rightState == 0) {
				flags[i].rightEntry = true
				rightState = 1
				inLongLeg = true
				if p.RegimeFilter {
					reReasons = append(reReasons, "站上慢線牛市格局")
				}
				if p.SlopeFilter != SlopeNone {
					reReasons = append(reReasons, "均線斜率轉正")
				}
				markers = append(markers, SignalMarker{
					Index:   i,
					TimeMs:  b.TimeMs,
					Type:    SignalRightEntry,
					Price:   b.Low,
					Score:   reScore,
					Reasons: reReasons,
				})
			} else if bearRegimeOK && bearSlopeOK && rxTrendConfirmed && rxScore >= p.RightMinScore && rxScore > reScore && rightState != -1 && (rxFreshFlip || rightState == 0) {
				flags[i].rightExit = true
				rightState = -1
				if p.AllowShort {
					inShortLeg = true
					if p.RegimeFilter {
						rxReasons = append(rxReasons, "跌破慢線空頭格局")
					}
					if p.SlopeFilter != SlopeNone {
						rxReasons = append(rxReasons, "均線斜率轉負")
					}
					markers = append(markers, SignalMarker{
						Index:   i,
						TimeMs:  b.TimeMs,
						Type:    SignalRightExit,
						Price:   b.High,
						Score:   rxScore,
						Reasons: rxReasons,
					})
				}
			}
		}
	}

	return markers, flags
}

// detectBullishDivergence checks strictly past bars [i-lookback, i-3] for a prior low:
// current low makes a new low below the prior low, while RSI or MACD DIF stays higher.
func detectBullishDivergence(bars []Bar, ind indicatorSeries, i int, lookback int) (string, bool) {
	start := i - lookback
	if start < 1 {
		start = 1
	}
	end := i - 3
	if end <= start {
		return "", false
	}
	prevLowIdx := start
	for j := start + 1; j <= end; j++ {
		if bars[j].Low < bars[prevLowIdx].Low {
			prevLowIdx = j
		}
	}
	if bars[i].Low >= bars[prevLowIdx].Low {
		return "", false
	}
	rsiDiv := ind.rsi[i] > ind.rsi[prevLowIdx]+2.0
	macdDiv := ind.macdDif[i] > ind.macdDif[prevLowIdx]
	if rsiDiv && macdDiv {
		return "RSI+MACD雙底背離", true
	}
	if rsiDiv {
		return "RSI底背離", true
	}
	if macdDiv {
		return "MACD底背離", true
	}
	return "", false
}

// detectBearishDivergence checks strictly past bars [i-lookback, i-3] for a prior high:
// current high makes a new high above the prior high, while RSI or MACD DIF stays lower.
func detectBearishDivergence(bars []Bar, ind indicatorSeries, i int, lookback int) (string, bool) {
	start := i - lookback
	if start < 1 {
		start = 1
	}
	end := i - 3
	if end <= start {
		return "", false
	}
	prevHighIdx := start
	for j := start + 1; j <= end; j++ {
		if bars[j].High > bars[prevHighIdx].High {
			prevHighIdx = j
		}
	}
	if bars[i].High <= bars[prevHighIdx].High {
		return "", false
	}
	rsiDiv := ind.rsi[i] < ind.rsi[prevHighIdx]-2.0
	macdDiv := ind.macdDif[i] < ind.macdDif[prevHighIdx]
	if rsiDiv && macdDiv {
		return "RSI+MACD雙頂背離", true
	}
	if rsiDiv {
		return "RSI頂背離", true
	}
	if macdDiv {
		return "MACD頂背離", true
	}
	return "", false
}

func detectAdaptiveSwingSignals(bars []Bar, ind indicatorSeries, p Params) ([]SignalMarker, []barSignalFlags) {
	n := len(bars)
	markers := make([]SignalMarker, 0, 128)
	flags := make([]barSignalFlags, n)

	confirmN := p.ExitConfirmBars
	if confirmN < 1 {
		confirmN = 1
	}
	belowStreak := 0
	inLongLeg := false
	inBearRebound := false

	for i := ind.readyAt; i < n; i++ {
		if i < 2 {
			continue
		}
		b := bars[i]
		prev := bars[i-1]
		if b.Close <= 0 || prev.Close <= 0 || ind.slowMA[i] <= 0 {
			continue
		}
		aboveSlow := !p.RegimeFilter || b.Close > ind.slowMA[i]
		if p.RegimeFilter && b.Close <= ind.slowMA[i] {
			belowStreak++
		} else {
			belowStreak = 0
		}
		calmTrend := aboveSlow && ind.fastMA[i] > ind.midMA[i] && ind.realizedVol[i] < p.CalmVolCapPct
		ibsDip := aboveSlow && ind.ibs[i] < p.IBSThreshold
		bearPanicDip := p.RegimeFilter && p.BearReboundRSI2 > 0 && !aboveSlow && ind.rsi2[i] < p.BearReboundRSI2 && ind.ibs[i] < p.IBSThreshold

		if !inLongLeg {
			inBearRebound = false
			if calmTrend {
				inLongLeg = true
				flags[i].rightEntry = true
				markers = append(markers, SignalMarker{
					Index:   i,
					TimeMs:  b.TimeMs,
					Type:    SignalRightEntry,
					Price:   b.Low,
					Score:   2,
					Reasons: []string{fmt.Sprintf("低波趨勢進場 (快線>中線 & HV%d=%.1f%%<%.0f%%)", p.VolPeriod, ind.realizedVol[i], p.CalmVolCapPct)},
				})
			} else if ibsDip {
				inLongLeg = true
				flags[i].leftBuy = true
				markers = append(markers, SignalMarker{
					Index:   i,
					TimeMs:  b.TimeMs,
					Type:    SignalLeftBuy,
					Price:   b.Low,
					Score:   2,
					Reasons: []string{fmt.Sprintf("短波段低點買進 (IBS=%.2f<%.2f)", ind.ibs[i], p.IBSThreshold)},
				})
			} else if bearPanicDip {
				inLongLeg = true
				inBearRebound = true
				flags[i].leftBuy = true
				markers = append(markers, SignalMarker{
					Index:   i,
					TimeMs:  b.TimeMs,
					Type:    SignalLeftBuy,
					Price:   b.Low,
					Score:   2,
					Reasons: []string{fmt.Sprintf("熊市極端超賣搶反彈 (RSI2=%.1f<%.0f & IBS=%.2f)", ind.rsi2[i], p.BearReboundRSI2, ind.ibs[i])},
				})
			}
		} else {
			if inBearRebound {
				if b.Close > prev.High {
					inLongLeg = false
					inBearRebound = false
					flags[i].leftSell = true
					markers = append(markers, SignalMarker{
						Index:   i,
						TimeMs:  b.TimeMs,
						Type:    SignalLeftSell,
						Price:   b.High,
						Score:   2,
						Reasons: []string{"熊市反彈高點止盈 (收盤突破前日高點)"},
					})
				} else if aboveSlow {
					// Transitioned back into bull regime while holding rebound
					inBearRebound = false
				}
			} else if p.RegimeFilter && belowStreak >= confirmN {
				inLongLeg = false
				flags[i].longExit = true
				markers = append(markers, SignalMarker{
					Index:   i,
					TimeMs:  b.TimeMs,
					Type:    SignalLongExit,
					Price:   b.High,
					Score:   2,
					Reasons: []string{fmt.Sprintf("收盤連續%d日跌破慢線平倉", confirmN)},
				})
			} else if !calmTrend && b.Close > prev.High {
				inLongLeg = false
				flags[i].leftSell = true
				markers = append(markers, SignalMarker{
					Index:   i,
					TimeMs:  b.TimeMs,
					Type:    SignalLeftSell,
					Price:   b.High,
					Score:   2,
					Reasons: []string{"短波段高點止盈 (收盤突破前日高點)"},
				})
			}
		}
	}
	return markers, flags
}

// nextPositionFromFlags implements the 4-action position state machine:
// Open Long (0 -> +1), Close Long (+1 -> 0), Open Short (0 -> -1), Cover Short (-1 -> 0).
// Long exit and short cover transition cleanly to flat (0) without forcing a reversal.
func nextPositionFromFlags(pos int, f barSignalFlags, p Params) (hasAction bool, targetPos int, reason string) {
	mode := p.TradeMode
	allowShort := p.AllowShort

	switch mode {
	case ModeLeftOnly:
		if pos == 0 {
			if f.leftBuy && !f.leftSell {
				return true, 1, "左側博弈(多進)"
			}
			if f.leftSell && !f.leftBuy && allowShort {
				return true, -1, "左側見頂(空進)"
			}
			return false, 0, ""
		}
		if pos == 1 {
			if f.leftSell {
				if allowShort {
					return true, -1, "左側見頂"
				}
				return true, 0, "左側見頂止盈"
			}
			return false, 1, ""
		}
		// pos == -1
		if f.leftBuy {
			return true, 1, "左側博弈回補"
		}
		return false, -1, ""

	case ModeRightOnly:
		if pos == 0 {
			if f.rightEntry && !f.rightExit {
				return true, 1, "右側多進"
			}
			if f.rightExit && !f.rightEntry && allowShort {
				return true, -1, "右側空進"
			}
			return false, 0, ""
		}
		if pos == 1 {
			if f.longExit {
				return true, 0, "做多賣出"
			}
			// If using fast_mid exit rule and rightExit fires directly, exit to flat (or short if allowed & confirmed)
			if p.LongExitRule == ExitRuleFastMid && f.rightExit {
				if allowShort {
					return true, -1, "右側空進"
				}
				return true, 0, "右側多出"
			}
			return false, 1, ""
		}
		// pos == -1
		if f.shortCover {
			return true, 0, "做空回補"
		}
		if p.ShortCoverRule == ExitRuleFastMid && f.rightEntry {
			return true, 1, "右側多進"
		}
		return false, -1, ""

	case ModeAdaptiveSwing:
		if pos == 0 {
			if f.rightEntry {
				return true, 1, "低波趨勢進場"
			}
			if f.leftBuy {
				return true, 1, "短波段低點買進"
			}
			return false, 0, ""
		}
		if pos == 1 {
			if f.longExit {
				return true, 0, "跌破慢線平倉"
			}
			if f.leftSell {
				return true, 0, "短波段高點止盈"
			}
			return false, 1, ""
		}
		return false, 0, ""

	default: // ModeCombined
		if pos == 0 {
			if f.rightEntry && !f.rightExit {
				return true, 1, "右側多進"
			}
			if f.leftBuy && !f.leftSell && !f.rightExit {
				return true, 1, "左側博弈(多進)"
			}
			if f.rightExit && !f.rightEntry && allowShort {
				return true, -1, "右側空進"
			}
			return false, 0, ""
		}
		if pos == 1 {
			if f.leftSell {
				return true, 0, "左側見頂止盈"
			}
			if f.longExit {
				return true, 0, "做多賣出"
			}
			if p.LongExitRule == ExitRuleFastMid && f.rightExit {
				if allowShort {
					return true, -1, "右側空進"
				}
				return true, 0, "右側多出"
			}
			return false, 1, ""
		}
		// pos == -1
		if f.leftBuy {
			return true, 0, "左側止跌回補"
		}
		if f.shortCover {
			return true, 0, "做空回補"
		}
		if p.ShortCoverRule == ExitRuleFastMid && f.rightEntry {
			return true, 1, "右側多進"
		}
		return false, -1, ""
	}
}

// synthesizeDailyLeveragedBars generates a synthetic daily-reset leveraged ETF bar series
// from underlying bars using the exact same daily return compounding rule as marketdata.buildDailyLeveragedRows,
// with optional daily dividend restoration (multiplier * dividendYieldPct / 252) and daily NAV deduction
// for ETF expense ratio + swap financing drag (annualDragPct / 252).
// Positive multiplier (e.g. +3.0) produces a daily leveraged long ETF; negative multiplier (e.g. -3.0) produces a daily inverse ETF.
func synthesizeDailyLeveragedBars(src []Bar, multiplier float64, annualDragPct float64, dividendYieldPct float64) []Bar {
	n := len(src)
	out := make([]Bar, n)
	if n == 0 {
		return out
	}
	const floorPrice = 0.0001
	dailyDrag := 0.0
	if annualDragPct > 0 {
		dailyDrag = (annualDragPct / 100.0) / 252.0
	}
	dailyDiv := 0.0
	if dividendYieldPct > 0 {
		dailyDiv = (dividendYieldPct / 100.0) / 252.0
	}
	netDailyCarry := multiplier*dailyDiv - dailyDrag
	clamp := func(v float64) float64 {
		if math.IsNaN(v) || math.IsInf(v, 0) || v < floorPrice {
			return floorPrice
		}
		return v
	}

	prevChildClose := 10000.0
	prevSrcClose := 0.0
	liquidated := false
	for i, row := range src {
		var cOpen, cClose, cHigh, cLow float64
		if liquidated {
			cOpen, cHigh, cLow, cClose = floorPrice, floorPrice, floorPrice, floorPrice
		} else if i == 0 || prevSrcClose <= 0 {
			base := row.Open
			if base <= 0 {
				base = row.Close
			}
			cOpen = prevChildClose
			if base > 0 {
				cClose = clamp(prevChildClose * (1 + multiplier*(row.Close/base-1) + netDailyCarry))
				pH := clamp(prevChildClose * (1 + multiplier*(row.High/base-1) + netDailyCarry))
				pL := clamp(prevChildClose * (1 + multiplier*(row.Low/base-1) + netDailyCarry))
				cHigh = math.Max(math.Max(cOpen, cClose), math.Max(pH, pL))
				cLow = math.Min(math.Min(cOpen, cClose), math.Min(pH, pL))
			} else {
				cClose, cHigh, cLow = cOpen, cOpen, cOpen
			}
		} else {
			cOpen = clamp(prevChildClose * (1 + multiplier*(row.Open/prevSrcClose-1)))
			cClose = clamp(prevChildClose * (1 + multiplier*(row.Close/prevSrcClose-1) + netDailyCarry))
			pH := clamp(prevChildClose * (1 + multiplier*(row.High/prevSrcClose-1) + netDailyCarry))
			pL := clamp(prevChildClose * (1 + multiplier*(row.Low/prevSrcClose-1) + netDailyCarry))
			cHigh = math.Max(math.Max(cOpen, cClose), math.Max(pH, pL))
			cLow = math.Min(math.Min(cOpen, cClose), math.Min(pH, pL))
		}
		if cOpen <= floorPrice || cClose <= floorPrice {
			liquidated = true
			cClose = floorPrice
		}
		out[i] = Bar{
			TimeMs: row.TimeMs,
			Open:   cOpen,
			High:   cHigh,
			Low:    cLow,
			Close:  cClose,
			Volume: row.Volume,
		}
		prevSrcClose = row.Close
		prevChildClose = cClose
	}
	return out
}

// simulateTradesDynamicSizing simulates realistic leveraged ETF + Cash allocation (w in [0%, 100%]).
// Target weight is computed strictly from bar i close (using causal HV20) and executed at bar i+1 OPEN,
// charging real transaction costs (FeeRate + SlippageRate) on every dollar rebalanced,
// with a RebalanceDeadbandPct buffer to prevent needless daily micro-rebalancing.
func simulateTradesDynamicSizing(bars []Bar, flags []barSignalFlags, p Params) (Summary, []EquityPoint, []TradeRecord) {
	n := len(bars)
	equityCurve := make([]EquityPoint, n)
	trades := make([]TradeRecord, 0, 64)
	if n == 0 {
		return Summary{}, equityCurve, trades
	}

	hv20 := computeRealizedVol(bars, 20)
	longBars := bars
	if math.Abs(p.LongLeverage-1.0) > 1e-6 || p.AnnualDragPct > 0 || p.DividendYieldPct > 0 {
		longBars = synthesizeDailyLeveragedBars(bars, p.LongLeverage, p.AnnualDragPct, p.DividendYieldPct)
	}
	shortBars := bars
	if p.AllowShort && (math.Abs(p.ShortLeverage-1.0) > 1e-6 || p.AnnualDragPct > 0 || p.DividendYieldPct > 0) {
		shortBars = synthesizeDailyLeveragedBars(bars, -p.ShortLeverage, p.AnnualDragPct, p.DividendYieldPct)
	}
	etfBarFor := func(i, side int) Bar {
		if side == 1 {
			return longBars[i]
		}
		if side == -1 {
			return shortBars[i]
		}
		return bars[i]
	}

	costRate := p.FeeRate + p.SlippageRate
	deadband := p.RebalanceDeadbandPct / 100.0
	if deadband < 0 {
		deadband = 0
	}

	cash := 1.0
	shares := 0.0
	pos := 0
	entryEq := 1.0
	entryPrice := 0.0
	entryIdx := 0
	entryTimeMs := int64(0)
	entryReason := ""
	tradeID := 0

	pendingPos := 0
	pendingW := 0.0
	pendingReason := ""
	hasPending := false

	firstClose := bars[0].Close
	if firstClose <= 0 {
		firstClose = 1
	}
	peakEq := 1.0
	maxDD := 0.0
	bhPeak := 1.0
	bhMaxDD := 0.0

	for i := 0; i < n; i++ {
		// 1) Execute pending open/close/rebalance at bar i OPEN
		if i > 0 && hasPending {
			curExec := etfBarFor(i, pos)
			curVal := 0.0
			if pos != 0 {
				curVal = shares * curExec.Open
			}
			totalOpen := math.Max(1e-9, cash+curVal)
			curW := curVal / totalOpen

			if pendingPos != pos {
				// Close existing position if any
				if pos != 0 {
					closeCost := curVal * costRate
					cash = math.Max(1e-9, cash+curVal-closeCost)
					shares = 0
					retPct := (cash/entryEq - 1) * 100
					sideLabel := "long"
					if pos == -1 {
						sideLabel = "short"
					}
					tradeID++
					trades = append(trades, TradeRecord{
						TradeID:     tradeID,
						Side:        sideLabel,
						EntryIndex:  entryIdx,
						EntryTimeMs: entryTimeMs,
						EntryPrice:  round4(entryPrice),
						EntryReason: entryReason,
						ExitIndex:   i,
						ExitTimeMs:  bars[i].TimeMs,
						ExitPrice:   round4(curExec.Open),
						ExitReason:  pendingReason,
						HoldBars:    i - entryIdx,
						ReturnPct:   round2(retPct),
					})
					pos = 0
				}
				// Open new position if pendingPos != 0
				if pendingPos != 0 && pendingW > 0 {
					newExec := etfBarFor(i, pendingPos)
					if newExec.Open > 0 {
						entryEq = cash
						desiredVal := cash * pendingW
						openCost := desiredVal * costRate
						totalAfter := math.Max(1e-9, cash-openCost)
						desiredVal = totalAfter * pendingW
						shares = desiredVal / newExec.Open
						cash = totalAfter - desiredVal
						pos = pendingPos
						entryPrice = newExec.Open
						entryIdx = i
						entryTimeMs = bars[i].TimeMs
						entryReason = pendingReason
					}
				}
			} else if pos != 0 && math.Abs(pendingW-curW) >= deadband {
				// Same-side dynamic weight rebalance at bar i OPEN
				if curExec.Open > 0 {
					desiredVal := totalOpen * pendingW
					rebalCost := math.Abs(desiredVal-curVal) * costRate
					totalAfter := math.Max(1e-9, totalOpen-rebalCost)
					desiredVal = totalAfter * pendingW
					shares = desiredVal / curExec.Open
					cash = totalAfter - desiredVal
				}
			}
			hasPending = false
		}

		openW := 0.0
		if pos != 0 {
			openExec := etfBarFor(i, pos)
			openPosVal := shares * openExec.Open
			openTotal := cash + openPosVal
			if openTotal > 0 && openPosVal > 0 {
				openW = math.Min(100.0, openPosVal/openTotal*100.0)
			}
		}

		// 2) Mark-to-market at bar i CLOSE
		mtm := cash
		weightPct := 0.0
		if pos != 0 {
			closeExec := etfBarFor(i, pos)
			posVal := shares * closeExec.Close
			mtm = math.Max(1e-9, cash+posVal)
			weightPct = round2(posVal / mtm * 100.0)
		}
		if mtm > peakEq {
			peakEq = mtm
		}
		dd := 0.0
		if peakEq > 0 {
			dd = (mtm - peakEq) / peakEq * 100
		}
		if dd < maxDD {
			maxDD = dd
		}
		bhEq := (bars[i].Close / firstClose) * math.Pow(1.0+(p.DividendYieldPct/100.0)/252.0, float64(i))
		if bhEq > bhPeak {
			bhPeak = bhEq
		}
		if bhPeak > 0 {
			if bdd := (bhEq - bhPeak) / bhPeak * 100; bdd < bhMaxDD {
				bhMaxDD = bdd
			}
		}
		levBhEq := bhEq
		if longBars[0].Close > 0 {
			levBhEq = longBars[i].Close / longBars[0].Close
		}
		equityCurve[i] = EquityPoint{
			TimeMs:           bars[i].TimeMs,
			Equity:           round4(mtm),
			BuyHoldEquity:    round4(bhEq),
			LevBuyHoldEquity: round4(levBhEq),
			Position:         pos,
			DrawdownPct:      round2(dd),
			WeightPct:        weightPct,
			OpenWeightPct:    openW,
		}

		// 3) Compute bar i close signal & next-day target weight
		{
			nextPos := pos
			nextReason := ""
			hasAct, tgtPos, reason := nextPositionFromFlags(pos, flags[i], p)
			if hasAct {
				nextPos = tgtPos
				nextReason = reason
			}
			tgtW := 0.0
			if nextPos != 0 {
				v := hv20[i]
				if v < 8.0 {
					v = 8.0
				}
				lev := p.LongLeverage
				if nextPos == -1 {
					lev = p.ShortLeverage
				}
				if lev <= 0 {
					lev = 1.0
				}
				tgtW = p.TargetVolPct / (lev * v)
				if tgtW > 1.0 {
					tgtW = 1.0
				}
				if tgtW < 0.05 {
					tgtW = 0.05
				}
			}
			setCausalNextTarget(&equityCurve[i], float64(nextPos)*tgtW)
			if i < n-1 {
				pendingPos = nextPos
				pendingW = tgtW
				pendingReason = nextReason
				hasPending = true
			}
		}
	}

	// Close remaining open position at final close
	if pos != 0 && n > 0 {
		lastExec := etfBarFor(n-1, pos)
		posVal := shares * lastExec.Close
		cash = math.Max(1e-9, cash+posVal-posVal*costRate)
		retPct := (cash/entryEq - 1) * 100
		sideLabel := "long"
		if pos == -1 {
			sideLabel = "short"
		}
		tradeID++
		trades = append(trades, TradeRecord{
			TradeID:     tradeID,
			Side:        sideLabel,
			EntryIndex:  entryIdx,
			EntryTimeMs: entryTimeMs,
			EntryPrice:  round4(entryPrice),
			EntryReason: entryReason,
			ExitIndex:   n - 1,
			ExitTimeMs:  bars[n-1].TimeMs,
			ExitPrice:   round4(lastExec.Close),
			ExitReason:  "期末平倉",
			HoldBars:    (n - 1) - entryIdx,
			ReturnPct:   round2(retPct),
		})
		equityCurve[n-1].Equity = round4(cash)
		equityCurve[n-1].Position = 0
		equityCurve[n-1].WeightPct = 0
	}

	finalEquity := equityCurve[n-1].Equity
	totalReturnPct := (finalEquity - 1) * 100
	bhReturnPct := (equityCurve[n-1].BuyHoldEquity - 1) * 100
	levBhRetPct, levBhMaxDD := computeLevBHStats(equityCurve)
	annReturnPct := 0.0
	years := float64(bars[n-1].TimeMs-bars[0].TimeMs) / (365.25 * 24 * 3600 * 1000)
	if years > 0.05 && finalEquity > 0 {
		annReturnPct = (math.Pow(finalEquity, 1/years) - 1) * 100
	}
	calmarRatio := 0.0
	if absDD := math.Abs(maxDD); absDD >= 0.01 {
		calmarRatio = annReturnPct / absDD
	} else if annReturnPct > 0 {
		calmarRatio = 99.99
	}

	summary := Summary{
		TotalReturnPct:      round2(totalReturnPct),
		AnnualizedReturnPct: round2(annReturnPct),
		BuyHoldReturnPct:    round2(bhReturnPct),
		LevBuyHoldReturnPct: round2(levBhRetPct),
		ExcessReturnPct:     round2(totalReturnPct - bhReturnPct),
		MaxDrawdownPct:      round2(maxDD),
		CalmarRatio:         round2(calmarRatio),
		BuyHoldMaxDDPct:     round2(bhMaxDD),
		LevBuyHoldMaxDDPct:  round2(levBhMaxDD),
		TradeCount:          len(trades),
	}
	if len(trades) > 0 {
		wins, longWins, shortWins, longCnt, shortCnt, sumHold := 0, 0, 0, 0, 0, 0
		grossWin, grossLoss, sumRet, longSum, shortSum := 0.0, 0.0, 0.0, 0.0, 0.0
		for _, tr := range trades {
			sumRet += tr.ReturnPct
			sumHold += tr.HoldBars
			if tr.ReturnPct > 0 {
				wins++
				grossWin += tr.ReturnPct
			} else if tr.ReturnPct < 0 {
				grossLoss -= tr.ReturnPct
			}
			if tr.Side == "long" {
				longCnt++
				longSum += tr.ReturnPct
				if tr.ReturnPct > 0 {
					longWins++
				}
			} else {
				shortCnt++
				shortSum += tr.ReturnPct
				if tr.ReturnPct > 0 {
					shortWins++
				}
			}
		}
		summary.WinRate = round4(float64(wins) / float64(len(trades)))
		summary.AvgReturnPct = round2(sumRet / float64(len(trades)))
		summary.AvgHoldBars = round2(float64(sumHold) / float64(len(trades)))
		if grossLoss > 0 {
			summary.ProfitFactor = round2(grossWin / grossLoss)
		} else if grossWin > 0 {
			summary.ProfitFactor = 99.99
		}
		if longCnt > 0 {
			summary.Long = SideStats{
				Trades:       longCnt,
				WinRate:      round4(float64(longWins) / float64(longCnt)),
				AvgReturnPct: round2(longSum / float64(longCnt)),
				TotalContrib: round2(longSum),
			}
		}
		if shortCnt > 0 {
			summary.Short = SideStats{
				Trades:       shortCnt,
				WinRate:      round4(float64(shortWins) / float64(shortCnt)),
				AvgReturnPct: round2(shortSum / float64(shortCnt)),
				TotalContrib: round2(shortSum),
			}
		}
	}
	return summary, equityCurve, trades
}

func simulateTrades(bars []Bar, flags []barSignalFlags, atr []float64, p Params) (Summary, []EquityPoint, []TradeRecord) {
	if p.TargetVolPct > 0 {
		return simulateTradesDynamicSizing(bars, flags, p)
	}
	n := len(bars)
	equityCurve := make([]EquityPoint, n)
	trades := make([]TradeRecord, 0, 64)

	useLongETF := math.Abs(p.LongLeverage-1.0) > 1e-6 || p.AnnualDragPct > 0 || p.DividendYieldPct > 0
	useShortETF := math.Abs(p.ShortLeverage-1.0) > 1e-6 || p.AnnualDragPct > 0 || p.DividendYieldPct > 0
	longBars := bars
	longATR := atr
	if useLongETF {
		longBars = synthesizeDailyLeveragedBars(bars, p.LongLeverage, p.AnnualDragPct, p.DividendYieldPct)
		longATR = computeATR(longBars, p.ATRPeriod)
	}
	shortBars := bars
	shortATR := atr
	if useShortETF {
		shortBars = synthesizeDailyLeveragedBars(bars, -p.ShortLeverage, p.AnnualDragPct, p.DividendYieldPct)
		shortATR = computeATR(shortBars, p.ATRPeriod)
	}

	execBarFor := func(i int, side int) Bar {
		if side == 1 {
			return longBars[i]
		}
		if side == -1 {
			return shortBars[i]
		}
		return bars[i]
	}
	execATRFor := func(i int, side int) float64 {
		idx := i - 1
		if idx < 0 {
			idx = i
		}
		if side == 1 && idx < len(longATR) {
			return longATR[idx]
		}
		if side == -1 && idx < len(shortATR) {
			return shortATR[idx]
		}
		if idx < len(atr) {
			return atr[idx]
		}
		return 0
	}

	cashEquity := 1.0
	pos := 0 // +1 long, -1 short, 0 flat
	entryPrice := 0.0
	entryIdx := 0
	entryTimeMs := int64(0)
	entryReason := ""
	peakHigh := 0.0
	troughLow := 0.0

	pendingAction := false
	pendingTarget := 0
	pendingReason := ""

	stopLossCount := 0
	takeProfitCount := 0

	firstClose := bars[0].Close
	if firstClose <= 0 {
		firstClose = 1
	}

	peakEquity := 1.0
	maxDD := 0.0
	bhPeak := 1.0
	bhMaxDD := 0.0
	tradeID := 1

	closePosition := func(exitIdx int, exitTimeMs int64, rawExitPrice float64, reason string) float64 {
		if pos == 0 || entryPrice <= 0 || rawExitPrice <= 0 {
			pos = 0
			return 0
		}
		var effectiveExit float64
		var grossRet float64
		side := "long"
		if pos == 1 {
			effectiveExit = rawExitPrice * (1 - p.SlippageRate)
			grossRet = (effectiveExit - entryPrice) / entryPrice
		} else {
			side = "short"
			if useShortETF {
				// Long an inverse leveraged ETF: profit when synthetic inverse ETF rises
				effectiveExit = rawExitPrice * (1 - p.SlippageRate)
				grossRet = (effectiveExit - entryPrice) / entryPrice
			} else {
				effectiveExit = rawExitPrice * (1 + p.SlippageRate)
				grossRet = (entryPrice - effectiveExit) / entryPrice
			}
		}
		netFactor := (1 + grossRet) * (1 - p.FeeRate)
		if netFactor < 0 {
			netFactor = 0
		}
		prevEquity := cashEquity
		cashEquity *= netFactor
		// Net trade return including entry fee already charged when opening
		tradeNetPct := (cashEquity/prevEquity/(1-p.FeeRate) - 1) * 100
		// Exact round-trip return from entry
		roundTrip := ((1 - p.FeeRate) * netFactor - 1) * 100
		_ = tradeNetPct

		finalReason := reason
		if roundTrip > 0 {
			if finalReason == "移動停損" {
				finalReason = "移動停利"
			} else if finalReason == "ATR停損" {
				finalReason = "ATR停利"
			}
		}

		trades = append(trades, TradeRecord{
			TradeID:     tradeID,
			Side:        side,
			EntryIndex:  entryIdx,
			EntryTimeMs: entryTimeMs,
			EntryPrice:  round4(entryPrice),
			EntryReason: entryReason,
			ExitIndex:   exitIdx,
			ExitTimeMs:  exitTimeMs,
			ExitPrice:   round4(effectiveExit),
			ExitReason:  finalReason,
			HoldBars:    exitIdx - entryIdx,
			ReturnPct:   round2(roundTrip),
		})
		tradeID++
		pos = 0
		entryPrice = 0
		return roundTrip
	}

	openPosition := func(idx int, timeMs int64, rawEntryPrice float64, target int, reason string) {
		if target == 0 || rawEntryPrice <= 0 || cashEquity <= 0 {
			return
		}
		cashEquity *= (1 - p.FeeRate)
		if target == 1 || (target == -1 && useShortETF) {
			entryPrice = rawEntryPrice * (1 + p.SlippageRate)
		} else {
			entryPrice = rawEntryPrice * (1 - p.SlippageRate)
		}
		pos = target
		entryIdx = idx
		entryTimeMs = timeMs
		entryReason = reason
		peakHigh = rawEntryPrice
		troughLow = rawEntryPrice
	}

	checkIntradayStops := func(i int) bool {
		if pos == 0 || entryPrice <= 0 {
			return false
		}
		eb := execBarFor(i, pos)
		prevATR := execATRFor(i, pos)
		// When pos == 1 (long) or pos == -1 with inverse ETF (long inverse ETF),
		// profit increases as eb rises, so stops trigger on eb.Low <= stop.
		isLongVehicle := pos == 1 || (pos == -1 && useShortETF)

		if isLongVehicle {
			bestSL := -1.0
			bestSLReason := ""
			if p.StopLossPct > 0 {
				sl := entryPrice * (1 - p.StopLossPct/100)
				if sl > bestSL {
					bestSL = sl
					bestSLReason = "固定停損"
				}
			}
			if p.TrailingStopPct > 0 && peakHigh > 0 {
				tsl := peakHigh * (1 - p.TrailingStopPct/100)
				if tsl > bestSL {
					bestSL = tsl
					bestSLReason = "移動停損"
				}
			}
			if p.ATRStopMult > 0 && peakHigh > 0 && prevATR > 0 {
				asl := peakHigh - p.ATRStopMult*prevATR
				if asl > bestSL {
					bestSL = asl
					bestSLReason = "ATR停損"
				}
			}
			if bestSL > 0 && eb.Low <= bestSL {
				fill := bestSL
				if eb.Open < fill {
					fill = eb.Open
				}
				ret := closePosition(i, eb.TimeMs, fill, bestSLReason)
				if ret > 0 && (bestSLReason == "移動停損" || bestSLReason == "ATR停損") {
					takeProfitCount++
				} else {
					stopLossCount++
				}
				return true
			}
			if p.TakeProfitPct > 0 {
				tp := entryPrice * (1 + p.TakeProfitPct/100)
				if eb.High >= tp {
					fill := tp
					if eb.Open > fill {
						fill = eb.Open
					}
					closePosition(i, eb.TimeMs, fill, "固定停利")
					takeProfitCount++
					return true
				}
			}
		} else {
			bestSL := math.MaxFloat64
			bestSLReason := ""
			if p.StopLossPct > 0 {
				sl := entryPrice * (1 + p.StopLossPct/100)
				if sl < bestSL {
					bestSL = sl
					bestSLReason = "固定停損"
				}
			}
			if p.TrailingStopPct > 0 && troughLow > 0 {
				tsl := troughLow * (1 + p.TrailingStopPct/100)
				if tsl < bestSL {
					bestSL = tsl
					bestSLReason = "移動停損"
				}
			}
			if p.ATRStopMult > 0 && troughLow > 0 && prevATR > 0 {
				asl := troughLow + p.ATRStopMult*prevATR
				if asl < bestSL {
					bestSL = asl
					bestSLReason = "ATR停損"
				}
			}
			if bestSL < math.MaxFloat64 && eb.High >= bestSL {
				fill := bestSL
				if eb.Open > fill {
					fill = eb.Open
				}
				ret := closePosition(i, eb.TimeMs, fill, bestSLReason)
				if ret > 0 && (bestSLReason == "移動停損" || bestSLReason == "ATR停損") {
					takeProfitCount++
				} else {
					stopLossCount++
				}
				return true
			}
			if p.TakeProfitPct > 0 {
				tp := entryPrice * (1 - p.TakeProfitPct/100)
				if eb.Low <= tp {
					fill := tp
					if eb.Open < fill {
						fill = eb.Open
					}
					closePosition(i, eb.TimeMs, fill, "固定停利")
					takeProfitCount++
					return true
				}
			}
		}
		return false
	}

	for i := 0; i < n; i++ {
		b := bars[i]

		// Execute pending next-open signal at bar i open
		if p.ExecutionMode == ExecNextOpen && pendingAction {
			if pendingTarget != pos {
				if pos != 0 {
					ebClose := execBarFor(i, pos)
					closePosition(i, b.TimeMs, ebClose.Open, pendingReason)
				}
				if pendingTarget != 0 {
					ebOpen := execBarFor(i, pendingTarget)
					openPosition(i, b.TimeMs, ebOpen.Open, pendingTarget, pendingReason)
				}
			}
			pendingAction = false
		}

		openW := 0.0
		if pos != 0 {
			openW = 100.0
		}

		// Intraday SL/TP check during bar i (for already-open position)
		if pos != 0 && (p.ExecutionMode == ExecNextOpen || i > entryIdx) {
			checkIntradayStops(i)
		}
		// Update trailing extremes after bar i closes (no lookahead)
		if pos != 0 {
			eb := execBarFor(i, pos)
			if pos == 1 || (pos == -1 && useShortETF) {
				if eb.High > peakHigh {
					peakHigh = eb.High
				}
			} else if eb.Low > 0 && (troughLow == 0 || eb.Low < troughLow) {
				troughLow = eb.Low
			}
		}

		// Evaluate end-of-bar 4-action signal (open long / close long / open short / cover short)
		hasAct, targetPos, reason := nextPositionFromFlags(pos, flags[i], p)
		if hasAct && targetPos != pos {
			if p.ExecutionMode == ExecSameClose {
				if pos != 0 {
					ebClose := execBarFor(i, pos)
					closePosition(i, b.TimeMs, ebClose.Close, reason)
				}
				if targetPos != 0 {
					ebOpen := execBarFor(i, targetPos)
					openPosition(i, b.TimeMs, ebOpen.Close, targetPos, reason)
				}
			} else if i < n-1 {
				pendingAction = true
				pendingTarget = targetPos
				pendingReason = reason
			}
		}

		// Mark-to-market equity at bar i close (using execution vehicle price)
		mtm := cashEquity
		if pos != 0 && entryPrice > 0 {
			eb := execBarFor(i, pos)
			if pos == 1 || (pos == -1 && useShortETF) {
				mtm = cashEquity * (1 + (eb.Close-entryPrice)/entryPrice)
			} else {
				mtm = cashEquity * (1 + (entryPrice-eb.Close)/entryPrice)
			}
		}
		if mtm < 0 {
			mtm = 0
		}
		if mtm > peakEquity {
			peakEquity = mtm
		}
		dd := 0.0
		if peakEquity > 0 {
			dd = (mtm - peakEquity) / peakEquity * 100
		}
		if dd < maxDD {
			maxDD = dd
		}

		bh := (b.Close / firstClose) * math.Pow(1.0+(p.DividendYieldPct/100.0)/252.0, float64(i))
		if bh > bhPeak {
			bhPeak = bh
		}
		if bhPeak > 0 {
			bhDD := (bh - bhPeak) / bhPeak * 100
			if bhDD < bhMaxDD {
				bhMaxDD = bhDD
			}
		}
		levBh := bh
		if longBars[0].Close > 0 {
			levBh = longBars[i].Close / longBars[0].Close
		}

		equityCurve[i] = EquityPoint{
			TimeMs:           b.TimeMs,
			Equity:           round4(mtm),
			BuyHoldEquity:    round4(bh),
			LevBuyHoldEquity: round4(levBh),
			Position:         pos,
			DrawdownPct:      round2(dd),
			OpenWeightPct:    openW,
		}
		nextCausalPos := pos
		if p.ExecutionMode == ExecNextOpen && hasAct && targetPos != pos {
			nextCausalPos = targetPos
		}
		setCausalNextTarget(&equityCurve[i], float64(nextCausalPos))
	}

	// Close remaining open position at final close for complete trade stats
	if pos != 0 && n > 0 {
		lastExec := execBarFor(n-1, pos)
		closePosition(n-1, bars[n-1].TimeMs, lastExec.Close, "期末平倉")
		equityCurve[n-1].Equity = round4(cashEquity)
		equityCurve[n-1].Position = 0
	}

	finalEquity := 1.0
	if n > 0 {
		finalEquity = equityCurve[n-1].Equity
	}
	totalReturnPct := (finalEquity - 1) * 100
	bhReturnPct := (equityCurve[n-1].BuyHoldEquity - 1) * 100
	levBhRetPct, levBhMaxDD := computeLevBHStats(equityCurve)

	annReturnPct := 0.0
	years := float64(bars[n-1].TimeMs-bars[0].TimeMs) / (365.25 * 24 * 3600 * 1000)
	if years > 0.05 && finalEquity > 0 {
		annReturnPct = (math.Pow(finalEquity, 1/years) - 1) * 100
	}

	calmarRatio := 0.0
	absDD := math.Abs(maxDD)
	if absDD >= 0.01 {
		calmarRatio = annReturnPct / absDD
	} else if annReturnPct > 0 {
		calmarRatio = 99.99
	}

	summary := Summary{
		TotalReturnPct:      round2(totalReturnPct),
		AnnualizedReturnPct: round2(annReturnPct),
		BuyHoldReturnPct:    round2(bhReturnPct),
		LevBuyHoldReturnPct: round2(levBhRetPct),
		ExcessReturnPct:     round2(totalReturnPct - bhReturnPct),
		MaxDrawdownPct:      round2(maxDD),
		CalmarRatio:         round2(calmarRatio),
		BuyHoldMaxDDPct:     round2(bhMaxDD),
		LevBuyHoldMaxDDPct:  round2(levBhMaxDD),
		TradeCount:          len(trades),
		StopLossCount:       stopLossCount,
		TakeProfitCount:     takeProfitCount,
	}

	if len(trades) > 0 {
		wins, longWins, shortWins := 0, 0, 0
		longCnt, shortCnt := 0, 0
		grossWin, grossLoss := 0.0, 0.0
		sumRet, longSum, shortSum := 0.0, 0.0, 0.0
		sumHold := 0
		for _, tr := range trades {
			sumRet += tr.ReturnPct
			sumHold += tr.HoldBars
			if tr.ReturnPct > 0 {
				wins++
				grossWin += tr.ReturnPct
			} else if tr.ReturnPct < 0 {
				grossLoss -= tr.ReturnPct
			}
			if tr.Side == "long" {
				longCnt++
				longSum += tr.ReturnPct
				if tr.ReturnPct > 0 {
					longWins++
				}
			} else {
				shortCnt++
				shortSum += tr.ReturnPct
				if tr.ReturnPct > 0 {
					shortWins++
				}
			}
		}
		summary.WinRate = round4(float64(wins) / float64(len(trades)))
		summary.AvgReturnPct = round2(sumRet / float64(len(trades)))
		summary.AvgHoldBars = round2(float64(sumHold) / float64(len(trades)))
		if grossLoss > 0 {
			summary.ProfitFactor = round2(grossWin / grossLoss)
		} else if grossWin > 0 {
			summary.ProfitFactor = 99.99
		}
		if longCnt > 0 {
			summary.Long = SideStats{
				Trades:       longCnt,
				WinRate:      round4(float64(longWins) / float64(longCnt)),
				AvgReturnPct: round2(longSum / float64(longCnt)),
				TotalContrib: round2(longSum),
			}
		}
		if shortCnt > 0 {
			summary.Short = SideStats{
				Trades:       shortCnt,
				WinRate:      round4(float64(shortWins) / float64(shortCnt)),
				AvgReturnPct: round2(shortSum / float64(shortCnt)),
				TotalContrib: round2(shortSum),
			}
		}
	}

	return summary, equityCurve, trades
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}

func round4(v float64) float64 {
	return math.Round(v*10000) / 10000
}

func computeLevBHStats(curve []EquityPoint) (retPct, maxDD float64) {
	if len(curve) == 0 {
		return 0, 0
	}
	peak := 1.0
	for _, pt := range curve {
		v := pt.LevBuyHoldEquity
		if v <= 0 {
			v = pt.BuyHoldEquity
		}
		if v > peak {
			peak = v
		}
		if peak > 0 {
			if dd := (v - peak) / peak * 100.0; dd < maxDD {
				maxDD = dd
			}
		}
	}
	last := curve[len(curve)-1].LevBuyHoldEquity
	if last <= 0 {
		last = curve[len(curve)-1].BuyHoldEquity
	}
	return (last - 1.0) * 100.0, maxDD
}

// WarmupBars returns the exact number of leading bars required to warm up
// all indicators for the given trade mode before the first tradable bar.
func WarmupBars(p Params) int {
	switch p.TradeMode {
	case ModeDualEngineShield:
		return maxInt(225, p.SlowMA+5)
	case ModeDualEngine, ModeDualEngineOR, ModeDualEngineFast, ModeDualEngineMaxWave, ModeDualEngineV2, ModeTriCore, ModeUniversalShield, ModeBearSwing, ModeSwing2Way, ModeWaveHunter, ModeWaveHunterV:
		return maxInt(205, p.SlowMA+5)
	case ModeBullAlpha, ModeBearSniper, ModeChopHarvester:
		return maxInt(p.SlowMA+maxInt(5, p.SlopeLookback), maxInt(p.VolPeriod+5, 65))
	default:
		return maxInt(p.SlowMA+5, 35)
	}
}

// SliceBacktestResult slices a backtest result that was run with pre-loaded warmup bars
// strictly to TimeMs >= evalStartMs, re-bases Equity and BuyHoldEquity to 1.0 at the
// evaluation start bar, adjusts bar/signal/trade indices, and recomputes Summary KPIs.
func SliceBacktestResult(res BacktestResult, evalStartMs int64) BacktestResult {
	if evalStartMs <= 0 || len(res.Equity) < 2 {
		return res
	}
	cutIdx := -1
	for i, pt := range res.Equity {
		if pt.TimeMs >= evalStartMs {
			cutIdx = i
			break
		}
	}
	if cutIdx <= 0 || cutIdx >= len(res.Equity)-1 {
		return res
	}

	baseEq := res.Equity[cutIdx].Equity
	baseBH := res.Equity[cutIdx].BuyHoldEquity
	baseLevBH := res.Equity[cutIdx].LevBuyHoldEquity
	if baseEq <= 0 {
		baseEq = 1.0
	}
	if baseBH <= 0 {
		baseBH = 1.0
	}
	if baseLevBH <= 0 {
		baseLevBH = baseBH
	}

	n := len(res.Equity) - cutIdx
	slicedEq := make([]EquityPoint, n)
	peak, maxDD := 1.0, 0.0
	bhPeak, bhMaxDD := 1.0, 0.0
	levBhPeak, levBhMaxDD := 1.0, 0.0
	for j := 0; j < n; j++ {
		src := res.Equity[cutIdx+j]
		eq := src.Equity / baseEq
		bh := src.BuyHoldEquity / baseBH
		lbh := bh
		if src.LevBuyHoldEquity > 0 {
			lbh = src.LevBuyHoldEquity / baseLevBH
		}
		if eq > peak {
			peak = eq
		}
		dd := 0.0
		if peak > 0 {
			dd = (eq - peak) / peak * 100.0
		}
		if dd < maxDD {
			maxDD = dd
		}
		if bh > bhPeak {
			bhPeak = bh
		}
		if bhPeak > 0 {
			if bdd := (bh - bhPeak) / bhPeak * 100.0; bdd < bhMaxDD {
				bhMaxDD = bdd
			}
		}
		if lbh > levBhPeak {
			levBhPeak = lbh
		}
		if levBhPeak > 0 {
			if lbdd := (lbh - levBhPeak) / levBhPeak * 100.0; lbdd < levBhMaxDD {
				levBhMaxDD = lbdd
			}
		}
		src.Equity = round4(eq)
		src.BuyHoldEquity = round4(bh)
		src.LevBuyHoldEquity = round4(lbh)
		src.DrawdownPct = round2(dd)
		slicedEq[j] = src
	}

	var slicedBars []ChartBar
	if len(res.Bars) == len(res.Equity) {
		slicedBars = res.Bars[cutIdx:]
	} else {
		slicedBars = res.Bars
	}

	sigCounts := map[string]int{
		SignalLeftBuy:    0,
		SignalLeftSell:   0,
		SignalRightEntry: 0,
		SignalRightExit:  0,
		SignalLongExit:   0,
		SignalShortCover: 0,
	}
	slicedSignals := make([]SignalMarker, 0, len(res.Signals))
	for _, s := range res.Signals {
		if s.Index >= cutIdx {
			s.Index -= cutIdx
			slicedSignals = append(slicedSignals, s)
			sigCounts[s.Type]++
		}
	}

	slicedTrades := make([]TradeRecord, 0, len(res.Trades))
	wins, longCnt, longWins, shortCnt, shortWins := 0, 0, 0, 0, 0
	sumRet, sumHold, grossWin, grossLoss, longSum, shortSum := 0.0, 0.0, 0.0, 0.0, 0.0, 0.0
	stopCnt, tpCnt := 0, 0
	for _, tr := range res.Trades {
		if tr.ExitTimeMs < evalStartMs {
			continue
		}
		tr.TradeID = len(slicedTrades) + 1
		if tr.EntryIndex >= cutIdx {
			tr.EntryIndex -= cutIdx
		} else {
			tr.EntryIndex = 0
		}
		if tr.ExitIndex >= cutIdx {
			tr.ExitIndex -= cutIdx
		} else {
			tr.ExitIndex = 0
		}
		slicedTrades = append(slicedTrades, tr)
		sumRet += tr.ReturnPct
		sumHold += float64(tr.HoldBars)
		if tr.ReturnPct > 0 {
			wins++
			grossWin += tr.ReturnPct
		} else {
			grossLoss += -tr.ReturnPct
		}
		if tr.Side == "long" {
			longCnt++
			longSum += tr.ReturnPct
			if tr.ReturnPct > 0 {
				longWins++
			}
		} else {
			shortCnt++
			shortSum += tr.ReturnPct
			if tr.ReturnPct > 0 {
				shortWins++
			}
		}
		if tr.ExitReason == "止盈" {
			tpCnt++
		} else if tr.ExitReason == "固定止損" || tr.ExitReason == "移動止損" || tr.ExitReason == "ATR止損" {
			stopCnt++
		}
	}

	finalEq := slicedEq[n-1].Equity
	finalBH := slicedEq[n-1].BuyHoldEquity
	finalLevBH := slicedEq[n-1].LevBuyHoldEquity
	totalRetPct := (finalEq - 1.0) * 100.0
	bhRetPct := (finalBH - 1.0) * 100.0
	levBhRetPct := (finalLevBH - 1.0) * 100.0
	years := float64(slicedEq[n-1].TimeMs-slicedEq[0].TimeMs) / (365.25 * 24 * 3600 * 1000)
	annPct := 0.0
	if years > 0.05 && finalEq > 0 {
		annPct = (math.Pow(finalEq, 1.0/years) - 1.0) * 100.0
	}
	calmar := 0.0
	if absDD := math.Abs(maxDD); absDD >= 0.01 {
		calmar = annPct / absDD
	}

	sum := Summary{
		TotalReturnPct:      round2(totalRetPct),
		AnnualizedReturnPct: round2(annPct),
		BuyHoldReturnPct:    round2(bhRetPct),
		LevBuyHoldReturnPct: round2(levBhRetPct),
		ExcessReturnPct:     round2(totalRetPct - bhRetPct),
		MaxDrawdownPct:      round2(maxDD),
		CalmarRatio:         round2(calmar),
		BuyHoldMaxDDPct:     round2(bhMaxDD),
		LevBuyHoldMaxDDPct:  round2(levBhMaxDD),
		TradeCount:          len(slicedTrades),
		StopLossCount:       stopCnt,
		TakeProfitCount:     tpCnt,
		SignalCounts:        sigCounts,
	}
	if len(slicedTrades) > 0 {
		sum.WinRate = round4(float64(wins) / float64(len(slicedTrades)))
		sum.AvgReturnPct = round2(sumRet / float64(len(slicedTrades)))
		sum.AvgHoldBars = round2(sumHold / float64(len(slicedTrades)))
		if grossLoss > 0 {
			sum.ProfitFactor = round2(grossWin / grossLoss)
		} else if grossWin > 0 {
			sum.ProfitFactor = 99.99
		}
		if longCnt > 0 {
			sum.Long = SideStats{
				Trades:       longCnt,
				WinRate:      round4(float64(longWins) / float64(longCnt)),
				AvgReturnPct: round2(longSum / float64(longCnt)),
				TotalContrib: round2(longSum),
			}
		}
		if shortCnt > 0 {
			sum.Short = SideStats{
				Trades:       shortCnt,
				WinRate:      round4(float64(shortWins) / float64(shortCnt)),
				AvgReturnPct: round2(shortSum / float64(shortCnt)),
				TotalContrib: round2(shortSum),
			}
		}
	}

	populateSummaryUnderwater(&sum, slicedEq)
	res.Summary = sum
	res.Bars = slicedBars
	res.Signals = slicedSignals
	res.Equity = slicedEq
	res.Trades = slicedTrades
	return res
}

// computeMaxUnderwater computes the longest peak-to-recovery underwater duration
// from an equity series. If the equity never recovers by the final point, ongoing=true.
func computeMaxUnderwater(times []int64, equities []float64) (bars int, days int, startMs int64, endMs int64, ongoing bool) {
	n := len(equities)
	if n < 2 || len(times) != n {
		return 0, 0, 0, 0, false
	}
	peak := equities[0]
	peakIdx := 0
	peakTime := times[0]
	for i := 1; i < n; i++ {
		if equities[i] >= peak {
			if i-peakIdx > 1 {
				dBars := i - peakIdx
				if dBars > bars {
					bars = dBars
					days = int(math.Round(float64(times[i]-peakTime) / (24.0 * 3600.0 * 1000.0)))
					if days < 0 {
						days = 0
					}
					startMs = peakTime
					endMs = times[i]
					ongoing = false
				}
			}
			peak = equities[i]
			peakIdx = i
			peakTime = times[i]
		}
	}
	// Check trailing unrecovered underwater period at end of series
	if n-1-peakIdx > bars && equities[n-1] < peak {
		bars = n - 1 - peakIdx
		days = int(math.Round(float64(times[n-1]-peakTime) / (24.0 * 3600.0 * 1000.0)))
		if days < 0 {
			days = 0
		}
		startMs = peakTime
		endMs = times[n-1]
		ongoing = true
	}
	return bars, days, startMs, endMs, ongoing
}

func populateSummaryUnderwater(sum *Summary, eq []EquityPoint) {
	if sum == nil || len(eq) < 2 {
		return
	}
	times := make([]int64, len(eq))
	vals := make([]float64, len(eq))
	for i, pt := range eq {
		times[i] = pt.TimeMs
		vals[i] = pt.Equity
	}
	sum.MaxUnderwaterBars, sum.MaxUnderwaterDays, sum.MaxUnderwaterStartMs, sum.MaxUnderwaterEndMs, sum.MaxUnderwaterOngoing =
		computeMaxUnderwater(times, vals)
}
