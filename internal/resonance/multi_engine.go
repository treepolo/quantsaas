package resonance

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"math"
)

// TriStateMode defines whether a parameter is disabled, fixed to a constant, or open to search.
type TriStateMode string

const (
	TriStateOff    TriStateMode = "off"
	TriStateFixed  TriStateMode = "fixed"
	TriStateSearch TriStateMode = "search"
)

// TriStateParam represents a single parameter with off / fixed / search modes.
type TriStateParam struct {
	Mode         TriStateMode `json:"mode"`
	FixedValue   float64      `json:"fixed_value"`
	SearchValues []float64    `json:"search_values,omitempty"`
}

func (p TriStateParam) IsActive() bool {
	return p.Mode == TriStateFixed || p.Mode == TriStateSearch
}

func (p TriStateParam) IntVal(fallback int) int {
	if !p.IsActive() {
		return 0
	}
	v := int(math.Round(p.FixedValue))
	if v <= 0 {
		return fallback
	}
	return v
}

func (p TriStateParam) FloatVal(fallback float64) float64 {
	if !p.IsActive() {
		return 0
	}
	if p.FixedValue <= 0 {
		return fallback
	}
	return p.FixedValue
}

// FusionMode controls how N independent engines combine into target weight.
type FusionMode string

const (
	FusionOR          FusionMode = "or"
	FusionEqualWeight FusionMode = "equal_weight"
	FusionMajority    FusionMode = "majority"
	FusionAND         FusionMode = "and"
)

// EngineUnitSpec defines one transparent, self-contained signal engine with zero hardcoded constants.
type EngineUnitSpec struct {
	ID                string        `json:"id"`
	Name              string        `json:"name"`
	Enabled           bool          `json:"enabled"`
	FastMAPeriod      TriStateParam `json:"fast_ma_period"`
	MidMAPeriod       TriStateParam `json:"mid_ma_period"`
	SlowMAPeriod      TriStateParam `json:"slow_ma_period"`
	ExitConfirmBars   TriStateParam `json:"exit_confirm_bars"`
	DownsideVolPeriod TriStateParam `json:"downside_vol_period"`
	CalmVolCapPct     TriStateParam `json:"calm_vol_cap_pct"`
	RelVolShortPeriod TriStateParam `json:"rel_vol_short_period"`
	RelVolLongPeriod  TriStateParam `json:"rel_vol_long_period"`
	RelVolRatioCap    TriStateParam `json:"rel_vol_ratio_cap"`
	RelVolGuardMAPer  TriStateParam `json:"rel_vol_guard_ma_period"`
	IBSThreshold      TriStateParam `json:"ibs_threshold"`
	BearReboundRSI2   TriStateParam `json:"bear_rebound_rsi2"`
	FastEntryEnabled  bool          `json:"fast_entry_enabled"`

	// Extended oscillator, band, bias, slope & divergence factors (omitzero preserves legacy SpecHash)
	RSIPeriod          TriStateParam `json:"rsi_period,omitzero"`
	RSIOversold        TriStateParam `json:"rsi_oversold,omitzero"`
	RSIOverbought      TriStateParam `json:"rsi_overbought,omitzero"`
	MACDFast           TriStateParam `json:"macd_fast,omitzero"`
	MACDSlow           TriStateParam `json:"macd_slow,omitzero"`
	MACDSignal         TriStateParam `json:"macd_signal,omitzero"`
	KDJPeriod          TriStateParam `json:"kdj_period,omitzero"`
	KDJLow             TriStateParam `json:"kdj_low,omitzero"`
	KDJHigh            TriStateParam `json:"kdj_high,omitzero"`
	BOLLPeriod         TriStateParam `json:"boll_period,omitzero"`
	BOLLStdDev         TriStateParam `json:"boll_std_dev,omitzero"`
	BiasThresholdPct   TriStateParam `json:"bias_threshold_pct,omitzero"`
	DivergenceLookback TriStateParam `json:"divergence_lookback,omitzero"`
	SlopeLookback      TriStateParam `json:"slope_lookback,omitzero"`
	SlopeFilter        string        `json:"slope_filter,omitempty"`
}

// MultiEngineSpec defines an arbitrary N-engine strategy specification (Logic + Behavior + Environment).
type MultiEngineSpec struct {
	// Logic layer
	FusionMode FusionMode       `json:"fusion_mode"`
	Engines    []EngineUnitSpec `json:"engines"`

	// Behavior layer (direction, leverage, sizing, risk/exits)
	Direction            string  `json:"direction,omitempty"` // "long_only" (default) | "short_only" | "both"
	LongLeverage         float64 `json:"long_leverage"`
	ShortLeverage        float64 `json:"short_leverage,omitempty"`
	TargetVolPct         float64 `json:"target_vol_pct"`
	RebalanceDeadbandPct float64 `json:"rebalance_deadband_pct"`
	StopLossPct          float64 `json:"stop_loss_pct,omitempty"`
	TrailingStopPct      float64 `json:"trailing_stop_pct,omitempty"`
	ATRPeriod            int     `json:"atr_period,omitempty"`
	ATRStopMult          float64 `json:"atr_stop_mult,omitempty"`
	TakeProfitPct        float64 `json:"take_profit_pct,omitempty"`

	// Environment layer (market friction & instrument carry)
	AnnualDragPct    float64 `json:"annual_drag_pct"`
	DividendYieldPct float64 `json:"dividend_yield_pct"`
	FeeRate          float64 `json:"fee_rate"`
	SlippageRate     float64 `json:"slippage_rate"`
}

// SpecHash returns a deterministic SHA-256 hash of the MultiEngineSpec.
func (s MultiEngineSpec) SpecHash() string {
	b, _ := json.Marshal(s)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// PresetDualEngineORSpec builds the exact transparent 2-engine equivalent of #17 / #18 (no hidden constants).
func PresetDualEngineORSpec(fastEntry bool, leverage float64) MultiEngineSpec {
	if leverage <= 0 {
		leverage = 3.0
	}
	return MultiEngineSpec{
		FusionMode:           FusionOR,
		LongLeverage:         leverage,
		AnnualDragPct:        5.5,
		DividendYieldPct:     0.8,
		FeeRate:              0.0002,
		SlippageRate:         0.0005,
		TargetVolPct:         0,
		RebalanceDeadbandPct: 15,
		Engines: []EngineUnitSpec{
			{
				ID:                "engine_1",
				Name:              "引擎 1：短波段控波",
				Enabled:           true,
				FastMAPeriod:      TriStateParam{Mode: TriStateFixed, FixedValue: 5},
				MidMAPeriod:       TriStateParam{Mode: TriStateFixed, FixedValue: 20},
				SlowMAPeriod:      TriStateParam{Mode: TriStateFixed, FixedValue: 80},
				ExitConfirmBars:   TriStateParam{Mode: TriStateFixed, FixedValue: 3},
				DownsideVolPeriod: TriStateParam{Mode: TriStateFixed, FixedValue: 20},
				CalmVolCapPct:     TriStateParam{Mode: TriStateFixed, FixedValue: 28},
				RelVolShortPeriod: TriStateParam{Mode: TriStateOff},
				RelVolLongPeriod:  TriStateParam{Mode: TriStateOff},
				RelVolRatioCap:    TriStateParam{Mode: TriStateOff},
				RelVolGuardMAPer:  TriStateParam{Mode: TriStateOff},
				IBSThreshold:      TriStateParam{Mode: TriStateFixed, FixedValue: 0.15},
				BearReboundRSI2:   TriStateParam{Mode: TriStateFixed, FixedValue: 6},
				FastEntryEnabled:  fastEntry,
			},
			{
				ID:                "engine_2",
				Name:              "引擎 2：宏觀 200MA + 相對波動防護",
				Enabled:           true,
				FastMAPeriod:      TriStateParam{Mode: TriStateOff},
				MidMAPeriod:       TriStateParam{Mode: TriStateOff},
				SlowMAPeriod:      TriStateParam{Mode: TriStateFixed, FixedValue: 200},
				ExitConfirmBars:   TriStateParam{Mode: TriStateFixed, FixedValue: 3},
				DownsideVolPeriod: TriStateParam{Mode: TriStateOff},
				CalmVolCapPct:     TriStateParam{Mode: TriStateOff},
				RelVolShortPeriod: TriStateParam{Mode: TriStateFixed, FixedValue: 10},
				RelVolLongPeriod:  TriStateParam{Mode: TriStateFixed, FixedValue: 120},
				RelVolRatioCap:    TriStateParam{Mode: TriStateFixed, FixedValue: 1.25},
				RelVolGuardMAPer:  TriStateParam{Mode: TriStateFixed, FixedValue: 20},
				IBSThreshold:      TriStateParam{Mode: TriStateFixed, FixedValue: 0.15},
				BearReboundRSI2:   TriStateParam{Mode: TriStateFixed, FixedValue: 6},
				FastEntryEnabled:  false,
			},
		},
	}
}

type rollingMeanState struct {
	Period int       `json:"period"`
	Buf    []float64 `json:"buf"`
	Sum    float64   `json:"sum"`
}

func newRollingMeanState(period int) rollingMeanState {
	if period <= 0 {
		return rollingMeanState{}
	}
	return rollingMeanState{Period: period, Buf: make([]float64, 0, period)}
}

func (r *rollingMeanState) push(v float64) (float64, bool) {
	if r.Period <= 0 {
		return 0, false
	}
	r.Buf = append(r.Buf, v)
	r.Sum += v
	if len(r.Buf) > r.Period {
		r.Sum -= r.Buf[0]
		r.Buf = r.Buf[1:]
	}
	if len(r.Buf) < r.Period {
		return 0, false
	}
	return r.Sum / float64(r.Period), true
}

type rollingVolState struct {
	Period int       `json:"period"`
	Buf    []float64 `json:"buf"`
	Sum    float64   `json:"sum"`
	SumSq  float64   `json:"sum_sq"`
}

func newRollingVolState(period int) rollingVolState {
	if period <= 1 {
		return rollingVolState{}
	}
	return rollingVolState{Period: period, Buf: make([]float64, 0, period)}
}

func (r *rollingVolState) pushReturn(ret float64) float64 {
	if r.Period <= 1 {
		return 0
	}
	r.Buf = append(r.Buf, ret)
	r.Sum += ret
	r.SumSq += ret * ret
	if len(r.Buf) > r.Period {
		old := r.Buf[0]
		r.Buf = r.Buf[1:]
		r.Sum -= old
		r.SumSq -= old * old
	}
	if len(r.Buf) < r.Period {
		return 0
	}
	mean := r.Sum / float64(r.Period)
	variance := r.SumSq/float64(r.Period) - mean*mean
	if variance < 0 {
		variance = 0
	}
	return math.Sqrt(variance) * math.Sqrt(252.0) * 100.0
}

type rollingDownVolState struct {
	Period int       `json:"period"`
	Buf    []float64 `json:"buf"`
	SumSq  float64   `json:"sum_sq"`
}

func newRollingDownVolState(period int) rollingDownVolState {
	if period <= 1 {
		return rollingDownVolState{}
	}
	return rollingDownVolState{Period: period, Buf: make([]float64, 0, period)}
}

func (r *rollingDownVolState) pushReturn(ret float64) float64 {
	if r.Period <= 1 {
		return 0
	}
	nsq := 0.0
	if ret < 0 {
		nsq = ret * ret
	}
	r.Buf = append(r.Buf, nsq)
	r.SumSq += nsq
	if len(r.Buf) > r.Period {
		r.SumSq -= r.Buf[0]
		r.Buf = r.Buf[1:]
	}
	if len(r.Buf) < r.Period {
		return 0
	}
	return math.Sqrt(r.SumSq/float64(r.Period)) * math.Sqrt(2.0*252.0) * 100.0
}

// EngineUnitSnapshot stores the exact runtime state of a single engine after the latest bar.
type EngineUnitSnapshot struct {
	ID         string              `json:"id"`
	FastEMA    float64             `json:"fast_ema"`
	MidEMA     float64             `json:"mid_ema"`
	GuardEMA   float64             `json:"guard_ema"`
	SlowSMA    rollingMeanState    `json:"slow_sma"`
	DnVol      rollingDownVolState `json:"dn_vol"`
	RelShort   rollingVolState     `json:"rel_short"`
	RelLong    rollingVolState     `json:"rel_long"`
	Trend      bool                `json:"trend"`
	TrendShort bool                `json:"trend_short,omitempty"`
	MR         bool                `json:"mr"`
	BelowCount int                 `json:"below_count"`
	AboveCount int                 `json:"above_count,omitempty"`

	// Extended indicator states
	RSIGain      float64          `json:"rsi_gain,omitempty"`
	RSILoss      float64          `json:"rsi_loss,omitempty"`
	RSIVal       float64          `json:"rsi_val,omitempty"`
	RSILong      bool             `json:"rsi_long,omitempty"`
	RSIShort     bool             `json:"rsi_short,omitempty"`
	MACDFastEMA  float64          `json:"macd_fast_ema,omitempty"`
	MACDSlowEMA  float64          `json:"macd_slow_ema,omitempty"`
	MACDSigEMA   float64          `json:"macd_sig_ema,omitempty"`
	KDJHighBuf   []float64        `json:"kdj_high_buf,omitempty"`
	KDJLowBuf    []float64        `json:"kdj_low_buf,omitempty"`
	KDJK         float64          `json:"kdj_k,omitempty"`
	KDJD         float64          `json:"kdj_d,omitempty"`
	BollSMA      rollingMeanState `json:"boll_sma,omitzero"`
	BollBuf      []float64        `json:"boll_buf,omitempty"`
	BollSumSq    float64          `json:"boll_sum_sq,omitempty"`
	BollLong     bool             `json:"boll_long,omitempty"`
	BollShort    bool             `json:"boll_short,omitempty"`
	BiasLong     bool             `json:"bias_long,omitempty"`
	BiasShort    bool             `json:"bias_short,omitempty"`
	DivCloseBuf  []float64        `json:"div_close_buf,omitempty"`
	DivRSIBuf    []float64        `json:"div_rsi_buf,omitempty"`
	DivLong      bool             `json:"div_long,omitempty"`
	DivShort     bool             `json:"div_short,omitempty"`
	SlopeFastBuf []float64        `json:"slope_fast_buf,omitempty"`
	SlopeMidBuf  []float64        `json:"slope_mid_buf,omitempty"`
	SlopeSlowBuf []float64        `json:"slope_slow_buf,omitempty"`
}

// MultiEngineSnapshot captures the complete simulation state for 0-drift incremental resume.
type MultiEngineSnapshot struct {
	BarCount        int                  `json:"bar_count"`
	LastBarTimeMs   int64                `json:"last_bar_time_ms"`
	Warmup          int                  `json:"warmup"`
	FirstClose      float64              `json:"first_close"`
	LevFirstClose   float64              `json:"lev_first_close"`
	PrevSrcClose    float64              `json:"prev_src_close"`
	PrevSrcHigh     float64              `json:"prev_src_high"`
	PrevChildClose  float64              `json:"prev_child_close"`
	Liquidated      bool                 `json:"liquidated"`
	Cash            float64              `json:"cash"`
	Shares          float64              `json:"shares"`
	ShortNotional   float64              `json:"short_notional,omitempty"`
	PosSide         int                  `json:"pos_side,omitempty"` // 1=long, -1=short, 0=flat
	PeakEq          float64              `json:"peak_eq"`
	MaxDD           float64              `json:"max_dd"`
	BHPeak          float64              `json:"bh_peak"`
	BHMaxDD         float64              `json:"bh_max_dd"`
	TargetW         float64              `json:"target_w"` // [-1, 1]; negative = short
	PendingReason   string               `json:"pending_reason"`
	InTrade         bool                 `json:"in_trade"`
	EntryIdx        int                  `json:"entry_idx"`
	EntryTimeMs     int64                `json:"entry_time_ms"`
	EntryPrice      float64              `json:"entry_price"`
	EntryEq         float64              `json:"entry_eq"`
	EntryReason     string               `json:"entry_reason"`
	TradePeakPx     float64              `json:"trade_peak_px,omitempty"`
	TradeTroughPx   float64              `json:"trade_trough_px,omitempty"`
	TradePeakEq     float64              `json:"trade_peak_eq,omitempty"`
	ATR             float64              `json:"atr,omitempty"`
	RSIAvgGain      float64              `json:"rsi_avg_gain"`
	RSIAvgLoss      float64              `json:"rsi_avg_loss"`
	HV20            rollingVolState      `json:"hv20"`
	EngineStates    []EngineUnitSnapshot `json:"engine_states"`
	EngineLitCounts map[string]int       `json:"engine_lit_counts"`
}

// MultiEngineResult holds full simulation output plus snapshot for incremental resume.
type MultiEngineResult struct {
	Summary         Summary             `json:"summary"`
	AvgExposurePct  float64             `json:"avg_exposure_pct"`
	EquityCurve     []EquityPoint       `json:"equity_curve"`
	Trades          []TradeRecord       `json:"trades"`
	Signals         []SignalMarker      `json:"signals"`
	Snapshot        MultiEngineSnapshot `json:"snapshot"`
	EngineLitCounts map[string]int      `json:"engine_lit_counts"`
}

func computeMultiEngineWarmup(spec MultiEngineSpec) int {
	warmup := 25
	for _, eng := range spec.Engines {
		if !eng.Enabled {
			continue
		}
		for _, v := range []int{
			eng.SlowMAPeriod.IntVal(0),
			eng.RelVolLongPeriod.IntVal(0),
			eng.DownsideVolPeriod.IntVal(0),
			eng.RSIPeriod.IntVal(0),
			eng.MACDSlow.IntVal(0) + eng.MACDSignal.IntVal(0),
			eng.KDJPeriod.IntVal(0),
			eng.BOLLPeriod.IntVal(0),
			eng.DivergenceLookback.IntVal(0),
		} {
			if v+5 > warmup {
				warmup = v + 5
			}
		}
	}
	return warmup
}

// SimulateMultiEngine executes an N-engine simulation from scratch and returns a resumable snapshot.
func SimulateMultiEngine(bars []Bar, spec MultiEngineSpec) MultiEngineResult {
	if len(bars) == 0 {
		return MultiEngineResult{}
	}
	st := initMultiEngineSnapshot(bars[0], len(bars), spec)
	return runMultiEngineSteps(bars, 0, st, nil, nil, nil, spec)
}

// ResumeMultiEngine resumes a previously saved simulation over newly appended bars with 0 drift.
func ResumeMultiEngine(prev MultiEngineResult, allBars []Bar, spec MultiEngineSpec) MultiEngineResult {
	prevN := prev.Snapshot.BarCount
	if prevN <= 0 || len(allBars) <= prevN {
		return prev
	}
	newBars := allBars[prevN:]
	// Remove synthetic end-of-period trade if it was open before new bars arrived.
	trades := make([]TradeRecord, len(prev.Trades))
	copy(trades, prev.Trades)
	if prev.Snapshot.InTrade && len(trades) > 0 && trades[len(trades)-1].ExitReason == "期末結算" {
		trades = trades[:len(trades)-1]
	}
	curve := make([]EquityPoint, len(prev.EquityCurve))
	copy(curve, prev.EquityCurve)
	sigs := make([]SignalMarker, len(prev.Signals))
	copy(sigs, prev.Signals)
	return runMultiEngineSteps(newBars, prevN, prev.Snapshot, curve, trades, sigs, spec)
}

func initMultiEngineSnapshot(firstBar Bar, totalHint int, spec MultiEngineSpec) MultiEngineSnapshot {
	firstClose := firstBar.Close
	if firstClose <= 0 {
		firstClose = 1
	}
	warmup := computeMultiEngineWarmup(spec)
	if totalHint > 0 && warmup >= totalHint {
		warmup = maxInt(25, totalHint/4)
	}
	engStates := make([]EngineUnitSnapshot, len(spec.Engines))
	litCounts := make(map[string]int, len(spec.Engines))
	for i, eng := range spec.Engines {
		engStates[i] = EngineUnitSnapshot{
			ID:       eng.ID,
			SlowSMA:  newRollingMeanState(eng.SlowMAPeriod.IntVal(0)),
			DnVol:    newRollingDownVolState(eng.DownsideVolPeriod.IntVal(0)),
			RelShort: newRollingVolState(eng.RelVolShortPeriod.IntVal(0)),
			RelLong:  newRollingVolState(eng.RelVolLongPeriod.IntVal(0)),
		}
		litCounts[eng.ID] = 0
	}
	return MultiEngineSnapshot{
		Warmup:          warmup,
		FirstClose:      firstClose,
		PrevChildClose:  10000.0,
		Cash:            1.0,
		PeakEq:          1.0,
		BHPeak:          1.0,
		HV20:            newRollingVolState(20),
		EngineStates:    engStates,
		EngineLitCounts: litCounts,
	}
}

func synthesizeNextLeveragedBar(row Bar, i int, spec MultiEngineSpec, st *MultiEngineSnapshot) Bar {
	if math.Abs(spec.LongLeverage-1.0) <= 1e-6 && spec.AnnualDragPct <= 0 && spec.DividendYieldPct <= 0 {
		return row
	}
	const floorPrice = 0.0001
	dailyDrag := 0.0
	if spec.AnnualDragPct > 0 {
		dailyDrag = (spec.AnnualDragPct / 100.0) / 252.0
	}
	dailyDiv := 0.0
	if spec.DividendYieldPct > 0 {
		dailyDiv = (spec.DividendYieldPct / 100.0) / 252.0
	}
	netDailyCarry := spec.LongLeverage*dailyDiv - dailyDrag
	clamp := func(v float64) float64 {
		if math.IsNaN(v) || math.IsInf(v, 0) || v < floorPrice {
			return floorPrice
		}
		return v
	}

	var cOpen, cClose, cHigh, cLow float64
	if st.Liquidated {
		cOpen, cHigh, cLow, cClose = floorPrice, floorPrice, floorPrice, floorPrice
	} else if i == 0 || st.PrevSrcClose <= 0 {
		base := row.Open
		if base <= 0 {
			base = row.Close
		}
		cOpen = st.PrevChildClose
		if base > 0 {
			cClose = clamp(st.PrevChildClose * (1 + spec.LongLeverage*(row.Close/base-1) + netDailyCarry))
			pH := clamp(st.PrevChildClose * (1 + spec.LongLeverage*(row.High/base-1) + netDailyCarry))
			pL := clamp(st.PrevChildClose * (1 + spec.LongLeverage*(row.Low/base-1) + netDailyCarry))
			cHigh = math.Max(math.Max(cOpen, cClose), math.Max(pH, pL))
			cLow = math.Min(math.Min(cOpen, cClose), math.Min(pH, pL))
		} else {
			cHigh, cLow, cClose = cOpen, cOpen, cOpen
		}
	} else {
		cOpen = clamp(st.PrevChildClose * (1 + spec.LongLeverage*(row.Open/st.PrevSrcClose-1)))
		cClose = clamp(st.PrevChildClose * (1 + spec.LongLeverage*(row.Close/st.PrevSrcClose-1) + netDailyCarry))
		pH := clamp(st.PrevChildClose * (1 + spec.LongLeverage*(row.High/st.PrevSrcClose-1) + netDailyCarry))
		pL := clamp(st.PrevChildClose * (1 + spec.LongLeverage*(row.Low/st.PrevSrcClose-1) + netDailyCarry))
		cHigh = math.Max(math.Max(cOpen, cClose), math.Max(pH, pL))
		cLow = math.Min(math.Min(cOpen, cClose), math.Min(pH, pL))
	}
	if cClose <= floorPrice*1.01 {
		st.Liquidated = true
	}
	st.PrevChildClose = cClose
	if st.LevFirstClose <= 0 {
		st.LevFirstClose = cClose
	}
	return Bar{TimeMs: row.TimeMs, Open: cOpen, High: cHigh, Low: cLow, Close: cClose, Volume: row.Volume}
}

func runMultiEngineSteps(
	stepBars []Bar,
	startIdx int,
	st MultiEngineSnapshot,
	equityCurve []EquityPoint,
	trades []TradeRecord,
	signals []SignalMarker,
	spec MultiEngineSpec,
) MultiEngineResult {
	if equityCurve == nil {
		equityCurve = make([]EquityPoint, 0, len(stepBars))
	}
	if trades == nil {
		trades = make([]TradeRecord, 0, 128)
	}
	if signals == nil {
		signals = make([]SignalMarker, 0, 256)
	}
	if st.EngineLitCounts == nil {
		st.EngineLitCounts = make(map[string]int, len(spec.Engines))
	}

	costRate := spec.FeeRate + spec.SlippageRate
	deadband := spec.RebalanceDeadbandPct / 100.0
	if deadband <= 0 {
		deadband = 0.15
	}
	if spec.FusionMode == "" {
		spec.FusionMode = FusionOR
	}

	for localIdx, rawBar := range stepBars {
		i := startIdx + localIdx
		eb := synthesizeNextLeveragedBar(rawBar, i, spec, &st)
		if st.LevFirstClose <= 0 {
			st.LevFirstClose = eb.Close
		}
		openPx := eb.Open
		if openPx <= 0 {
			openPx = eb.Close
		}
		closePx := eb.Close
		if closePx <= 0 {
			closePx = openPx
		}

		// Execute pending target weight at open (for i > 0)
		if i > 0 {
			shortLev := spec.ShortLeverage
			if shortLev <= 0 {
				shortLev = 1.0
			}
			// Mark-to-market open equity (long shares or short notional)
			var eqAtOpen float64
			var curW float64
			if st.PosSide == -1 && st.ShortNotional > 0 && st.PrevSrcClose > 0 {
				rawOpenRet := rawBar.Open/st.PrevSrcClose - 1.0
				shortEq := st.ShortNotional * math.Max(0.0, 1.0-shortLev*rawOpenRet)
				eqAtOpen = math.Max(0, st.Cash+shortEq)
				if eqAtOpen > 0 {
					curW = -shortEq / eqAtOpen
				}
			} else {
				eqAtOpen = math.Max(0, st.Cash+st.Shares*openPx)
				if eqAtOpen > 0 && st.Shares > 0 {
					curW = (st.Shares * openPx) / eqAtOpen
				}
			}
			dw := math.Abs(st.TargetW - curW)
			shouldRebal := (st.TargetW == 0 && (st.Shares > 0 || st.PosSide == -1)) ||
				(st.TargetW > 0 && st.PosSide != 1) ||
				(st.TargetW < 0 && st.PosSide != -1) ||
				dw >= deadband
			if shouldRebal && eqAtOpen > 0 {
				targetPosVal := eqAtOpen * math.Abs(st.TargetW)
				var curPosVal float64
				if st.PosSide == -1 && st.TargetW < 0 {
					curPosVal = math.Abs(curW) * eqAtOpen
				} else if st.PosSide == 1 && st.TargetW > 0 {
					curPosVal = st.Shares * openPx
				} else if st.PosSide != 0 {
					curPosVal = math.Abs(curW) * eqAtOpen
				}
				var tradeCost float64
				if (st.TargetW > 0 && st.PosSide == -1) || (st.TargetW < 0 && st.PosSide == 1) {
					tradeCost = (curPosVal + targetPosVal) * costRate
				} else {
					tradeCost = math.Abs(targetPosVal-curPosVal) * costRate
				}
				netEq := math.Max(1e-9, eqAtOpen-tradeCost)

				closingPrev := st.InTrade && (st.TargetW == 0 || (st.PosSide == 1 && st.TargetW < 0) || (st.PosSide == -1 && st.TargetW > 0))
				if closingPrev {
					retPct := (netEq/st.EntryEq - 1.0) * 100.0
					sideStr := "long"
					if st.PosSide == -1 {
						sideStr = "short"
					}
					trades = append(trades, TradeRecord{
						TradeID:     len(trades) + 1,
						Side:        sideStr,
						EntryIndex:  st.EntryIdx,
						EntryTimeMs: st.EntryTimeMs,
						EntryPrice:  round4(st.EntryPrice),
						EntryReason: st.EntryReason,
						ExitIndex:   i,
						ExitTimeMs:  rawBar.TimeMs,
						ExitPrice:   round4(rawBar.Open),
						ExitReason:  st.PendingReason,
						HoldBars:    i - st.EntryIdx,
						ReturnPct:   round2(retPct),
					})
					st.InTrade = false
					st.PosSide = 0
					st.Shares = 0
					st.ShortNotional = 0
				}

				if st.TargetW > 0 {
					if !st.InTrade {
						st.InTrade = true
						st.PosSide = 1
						st.EntryIdx = i
						st.EntryTimeMs = rawBar.TimeMs
						st.EntryPrice = rawBar.Open
						st.EntryEq = netEq
						st.EntryReason = st.PendingReason
						st.TradePeakPx = rawBar.Open
						st.TradeTroughPx = rawBar.Open
						st.TradePeakEq = netEq
					}
					st.Shares = (netEq * st.TargetW) / openPx
					st.Cash = netEq * (1.0 - st.TargetW)
					st.ShortNotional = 0
				} else if st.TargetW < 0 {
					if !st.InTrade {
						st.InTrade = true
						st.PosSide = -1
						st.EntryIdx = i
						st.EntryTimeMs = rawBar.TimeMs
						st.EntryPrice = rawBar.Open
						st.EntryEq = netEq
						st.EntryReason = st.PendingReason
						st.TradePeakPx = rawBar.Open
						st.TradeTroughPx = rawBar.Open
						st.TradePeakEq = netEq
					}
					absW := math.Abs(st.TargetW)
					st.ShortNotional = netEq * absW
					st.Cash = netEq * (1.0 - absW)
					st.Shares = 0
				} else {
					st.Shares = 0
					st.ShortNotional = 0
					st.Cash = netEq
					st.PosSide = 0
				}
			}
		}

		openW := 0.0
		var posVal float64
		if st.PosSide == -1 && st.ShortNotional > 0 && rawBar.Open > 0 {
			shortLev := spec.ShortLeverage
			if shortLev <= 0 {
				shortLev = 1.0
			}
			// Update short notional from open to close
			rawOpenCloseRet := rawBar.Close/rawBar.Open - 1.0
			if st.PrevSrcClose > 0 {
				rawFullRet := rawBar.Close/st.PrevSrcClose - 1.0
				_ = rawOpenCloseRet
				posVal = st.ShortNotional * math.Max(0.0, 1.0-shortLev*rawFullRet)
			} else {
				posVal = st.ShortNotional
			}
			st.ShortNotional = posVal
			mtmTot := math.Max(1e-9, st.Cash+posVal)
			openW = -math.Min(100.0, posVal/mtmTot*100.0)
		} else {
			if openTot := st.Cash + st.Shares*openPx; openTot > 0 && st.Shares > 0 {
				openW = math.Min(100.0, (st.Shares*openPx)/openTot*100.0)
			}
			posVal = st.Shares * closePx
		}

		mtm := math.Max(1e-9, st.Cash+posVal)
		wPct, pos := 0.0, 0
		if st.PosSide == -1 && posVal > 0 {
			wPct = -round2(posVal / mtm * 100.0)
			pos = -1
		} else if posVal > 0 {
			wPct = round2(posVal / mtm * 100.0)
			pos = 1
		}
		if st.InTrade {
			if rawBar.High > st.TradePeakPx {
				st.TradePeakPx = rawBar.High
			}
			if st.TradeTroughPx <= 0 || rawBar.Low < st.TradeTroughPx {
				st.TradeTroughPx = rawBar.Low
			}
			if mtm > st.TradePeakEq {
				st.TradePeakEq = mtm
			}
		}
		if mtm > st.PeakEq {
			st.PeakEq = mtm
		}
		dd := (mtm - st.PeakEq) / st.PeakEq * 100.0
		if dd < st.MaxDD {
			st.MaxDD = dd
		}
		bhEq := (rawBar.Close / st.FirstClose) * math.Pow(1.0+(spec.DividendYieldPct/100.0)/252.0, float64(i))
		if bhEq > st.BHPeak {
			st.BHPeak = bhEq
		}
		if bdd := (bhEq - st.BHPeak) / st.BHPeak * 100.0; bdd < st.BHMaxDD {
			st.BHMaxDD = bdd
		}
		levBhEq := bhEq
		if st.LevFirstClose > 0 {
			levBhEq = eb.Close / st.LevFirstClose
		}

		pt := EquityPoint{
			TimeMs:           rawBar.TimeMs,
			Equity:           round4(mtm),
			BuyHoldEquity:    round4(bhEq),
			LevBuyHoldEquity: round4(levBhEq),
			Position:         pos,
			DrawdownPct:      round2(dd),
			WeightPct:        wPct,
			OpenWeightPct:    openW,
		}

		// Update stateful indicators
		c := rawBar.Close
		logRet := 0.0
		if i > 0 && st.PrevSrcClose > 0 && c > 0 {
			logRet = math.Log(c / st.PrevSrcClose)
		}
		// RSI(2) Wilder recurrence
		r2 := 50.0
		if i == 1 {
			diff := c - st.PrevSrcClose
			if diff > 0 {
				st.RSIAvgGain = diff / 2.0
				st.RSIAvgLoss = 0
			} else {
				st.RSIAvgGain = 0
				st.RSIAvgLoss = -diff / 2.0
			}
		} else if i == 2 {
			diff := c - st.PrevSrcClose
			if diff > 0 {
				st.RSIAvgGain += diff / 2.0
			} else {
				st.RSIAvgLoss += -diff / 2.0
			}
			r2 = rsiFromAvg(st.RSIAvgGain, st.RSIAvgLoss)
		} else if i > 2 {
			diff := c - st.PrevSrcClose
			gain, loss := 0.0, 0.0
			if diff > 0 {
				gain = diff
			} else {
				loss = -diff
			}
			st.RSIAvgGain = (st.RSIAvgGain + gain) / 2.0
			st.RSIAvgLoss = (st.RSIAvgLoss + loss) / 2.0
			r2 = rsiFromAvg(st.RSIAvgGain, st.RSIAvgLoss)
		}

		ibs := 0.5
		if rng := rawBar.High - rawBar.Low; rng > 0 {
			ibs = (c - rawBar.Low) / rng
		}
		hv20Now := 0.0
		if i > 0 {
			hv20Now = st.HV20.pushReturn(logRet)
		}

		// Update ATR for Behavior ATRStopMult if enabled
		if spec.ATRStopMult > 0 {
			atrPer := spec.ATRPeriod
			if atrPer <= 0 {
				atrPer = 14
			}
			tr := rawBar.High - rawBar.Low
			if i > 0 && st.PrevSrcClose > 0 {
				tr = math.Max(tr, math.Max(math.Abs(rawBar.High-st.PrevSrcClose), math.Abs(rawBar.Low-st.PrevSrcClose)))
			}
			if i == 0 || st.ATR <= 0 {
				st.ATR = tr
			} else {
				st.ATR = (st.ATR*float64(atrPer-1) + tr) / float64(atrPer)
			}
		}

		// Evaluate every enabled engine transparently
		enabledCount := 0
		litCount := 0
		litShortCount := 0
		litNames := make([]string, 0, len(spec.Engines))
		litShortNames := make([]string, 0, len(spec.Engines))

		for j, eng := range spec.Engines {
			es := &st.EngineStates[j]
			fPer := eng.FastMAPeriod.IntVal(0)
			mPer := eng.MidMAPeriod.IntVal(0)
			gPer := eng.RelVolGuardMAPer.IntVal(0)

			if i == 0 {
				es.FastEMA = c
				es.MidEMA = c
				es.GuardEMA = c
			} else {
				if fPer > 0 {
					alpha := 2.0 / float64(fPer+1)
					es.FastEMA = alpha*c + (1-alpha)*es.FastEMA
				}
				if mPer > 0 {
					alpha := 2.0 / float64(mPer+1)
					es.MidEMA = alpha*c + (1-alpha)*es.MidEMA
				}
				if gPer > 0 {
					alpha := 2.0 / float64(gPer+1)
					es.GuardEMA = alpha*c + (1-alpha)*es.GuardEMA
				}
			}

			slowVal, slowReady := es.SlowSMA.push(c)
			dnVolNow := 0.0
			relShortNow := 0.0
			relLongNow := 0.0
			if i > 0 {
				dnVolNow = es.DnVol.pushReturn(logRet)
				relShortNow = es.RelShort.pushReturn(logRet)
				relLongNow = es.RelLong.pushReturn(logRet)
			}
			hasExt, extLongOK, extShortOK := updateAndEvalExtendedFactors(i, rawBar, st.PrevSrcClose, slowVal, slowReady, eng, es)

			if !eng.Enabled || i < st.Warmup {
				continue
			}
			enabledCount++

			// 1. Slow line check
			hasSlow := eng.SlowMAPeriod.IsActive() && slowReady && slowVal > 0
			aboveSlow := !hasSlow || c > slowVal
			belowSlow := !hasSlow || c < slowVal
			if hasSlow && c < slowVal {
				es.BelowCount++
			} else {
				es.BelowCount = 0
			}
			if hasSlow && c > slowVal {
				es.AboveCount++
			} else {
				es.AboveCount = 0
			}
			exitBars := eng.ExitConfirmBars.IntVal(3)

			// 2. MA cross check
			hasMACross := eng.FastMAPeriod.IsActive() && eng.MidMAPeriod.IsActive()
			maUp := !hasMACross || es.FastEMA > es.MidEMA
			maDown := hasMACross && es.FastEMA < es.MidEMA && c < es.MidEMA
			maShortUp := !hasMACross || es.FastEMA < es.MidEMA
			maShortDown := hasMACross && es.FastEMA > es.MidEMA && c > es.MidEMA

			// 3. Downside vol check
			hasDnVol := eng.DownsideVolPeriod.IsActive() && eng.CalmVolCapPct.IsActive()
			calmOK := !hasDnVol || dnVolNow < eng.CalmVolCapPct.FloatVal(28.0)

			// 4. Relative vol check
			hasRelVol := eng.RelVolShortPeriod.IsActive() && eng.RelVolLongPeriod.IsActive() && eng.RelVolRatioCap.IsActive()
			highRelVol := hasRelVol && relLongNow > 1.0 && relShortNow/relLongNow > eng.RelVolRatioCap.FloatVal(1.25)
			guardMA := es.GuardEMA
			if !eng.RelVolGuardMAPer.IsActive() {
				guardMA = es.MidEMA
			}
			guardOK := !highRelVol || (guardMA > 0 && c > guardMA)
			guardBroken := highRelVol && (guardMA <= 0 || c < guardMA)

			hasTrendOrVolFactor := hasSlow || hasMACross || hasDnVol || hasRelVol
			if !hasTrendOrVolFactor {
				es.Trend = false
				es.TrendShort = false
			} else {
				if es.Trend && ((hasSlow && es.BelowCount >= exitBars) || maDown || !calmOK || guardBroken) {
					es.Trend = false
				}
				if !es.Trend && aboveSlow && maUp && calmOK && guardOK {
					es.Trend = true
				}
				if es.TrendShort && ((hasSlow && es.AboveCount >= exitBars) || maShortDown || !calmOK) {
					es.TrendShort = false
				}
				if !es.TrendShort && belowSlow && maShortUp && calmOK {
					es.TrendShort = true
				}
			}

			// 5. Mean reversion check
			if es.MR && i > 0 && c > st.PrevSrcHigh {
				es.MR = false
			}
			if !es.Trend && !es.MR && (eng.IBSThreshold.IsActive() || eng.BearReboundRSI2.IsActive()) {
				ibsCap := eng.IBSThreshold.FloatVal(0.15)
				rsiCap := eng.BearReboundRSI2.FloatVal(6.0)
				if eng.IBSThreshold.IsActive() && eng.BearReboundRSI2.IsActive() {
					if (aboveSlow && ibs < ibsCap) || (!aboveSlow && r2 < rsiCap && ibs < ibsCap) {
						es.MR = true
					}
				} else if eng.IBSThreshold.IsActive() {
					if aboveSlow && ibs < ibsCap {
						es.MR = true
					}
				} else if r2 < rsiCap {
					es.MR = true
				}
			}

			// 6. Fast entry check (W1)
			fastUp := eng.FastEntryEnabled && hasMACross && c > es.MidEMA && es.FastEMA > es.MidEMA

			coreLong := es.Trend || es.MR || fastUp
			litLong := false
			if hasTrendOrVolFactor || eng.IBSThreshold.IsActive() || eng.BearReboundRSI2.IsActive() {
				litLong = coreLong && (!hasExt || extLongOK)
			} else if hasExt {
				litLong = extLongOK
			}
			if litLong {
				litCount++
				st.EngineLitCounts[eng.ID]++
				litNames = append(litNames, eng.Name)
			}

			litShort := false
			if spec.Direction == "short_only" || spec.Direction == "both" {
				if hasTrendOrVolFactor {
					litShort = es.TrendShort && (!hasExt || extShortOK)
				} else if hasExt {
					litShort = extShortOK
				}
				if litShort {
					litShortCount++
					litShortNames = append(litShortNames, eng.Name)
				}
			}
		}

		if i >= st.Warmup && enabledCount > 0 {
			prevTarget := st.TargetW
			fusionWeight := func(cnt int) float64 {
				switch spec.FusionMode {
				case FusionEqualWeight:
					return float64(cnt) / float64(enabledCount)
				case FusionMajority:
					if cnt*2 > enabledCount {
						return 1.0
					}
					return 0.0
				case FusionAND:
					if cnt == enabledCount {
						return 1.0
					}
					return 0.0
				default: // FusionOR
					if cnt > 0 {
						return 1.0
					}
					return 0.0
				}
			}

			rawW := 0.0
			dir := spec.Direction
			if dir == "" {
				dir = "long_only"
			}
			if dir != "short_only" {
				rawW = fusionWeight(litCount)
			}
			if rawW == 0 && (dir == "short_only" || dir == "both") {
				sw := fusionWeight(litShortCount)
				if sw > 0 {
					rawW = -sw
				}
			}

			if spec.TargetVolPct > 0 && rawW != 0 && hv20Now > 1.0 {
				lev := spec.LongLeverage
				if rawW < 0 && spec.ShortLeverage > 0 {
					lev = spec.ShortLeverage
				}
				if lev <= 0 {
					lev = 1.0
				}
				capW := spec.TargetVolPct / (lev * hv20Now)
				if capW < 0.05 {
					capW = 0.05
				}
				if capW < math.Abs(rawW) {
					if rawW < 0 {
						rawW = -capW
					} else {
						rawW = capW
					}
				}
			}

			// Behavior risk/exit overrides (StopLoss / TrailingStop / ATRStop / TakeProfit)
			riskReason := ""
			if st.InTrade && st.EntryEq > 0 {
				curRetPct := (mtm/st.EntryEq - 1.0) * 100.0
				if spec.StopLossPct > 0 && curRetPct <= -spec.StopLossPct {
					rawW = 0
					riskReason = "行為風控：固定停損"
				} else if spec.TakeProfitPct > 0 && curRetPct >= spec.TakeProfitPct {
					rawW = 0
					riskReason = "行為風控：固定停利"
				} else if spec.TrailingStopPct > 0 && st.TradePeakEq > 0 {
					ddFromPeak := (st.TradePeakEq - mtm) / st.TradePeakEq * 100.0
					if ddFromPeak >= spec.TrailingStopPct {
						rawW = 0
						riskReason = "行為風控：移動停利"
					}
				} else if spec.ATRStopMult > 0 && st.ATR > 0 {
					if st.PosSide == 1 && c <= st.TradePeakPx-spec.ATRStopMult*st.ATR {
						rawW = 0
						riskReason = "行為風控：ATR 停損"
					} else if st.PosSide == -1 && c >= st.TradeTroughPx+spec.ATRStopMult*st.ATR {
						rawW = 0
						riskReason = "行為風控：ATR 停損"
					}
				}
			}

			st.TargetW = rawW
			setCausalNextTarget(&pt, st.TargetW)

			if prevTarget == 0 && st.TargetW > 0 {
				reason := "多引擎進場：" + joinStrings(litNames, " + ")
				st.PendingReason = reason
				signals = append(signals, SignalMarker{
					Index:   i,
					TimeMs:  rawBar.TimeMs,
					Price:   rawBar.Close,
					Type:    SignalRightEntry,
					Score:   10,
					Reasons: []string{reason},
				})
			} else if prevTarget == 0 && st.TargetW < 0 {
				reason := "多引擎做空：" + joinStrings(litShortNames, " + ")
				st.PendingReason = reason
				signals = append(signals, SignalMarker{
					Index:   i,
					TimeMs:  rawBar.TimeMs,
					Price:   rawBar.Close,
					Type:    SignalRightExit,
					Score:   10,
					Reasons: []string{reason},
				})
			} else if prevTarget != 0 && st.TargetW == 0 {
				if riskReason != "" {
					st.PendingReason = riskReason
				} else {
					st.PendingReason = "多引擎同步撤防"
				}
				sigType := SignalLongExit
				if prevTarget < 0 {
					sigType = SignalShortCover
				}
				signals = append(signals, SignalMarker{
					Index:   i,
					TimeMs:  rawBar.TimeMs,
					Price:   rawBar.Close,
					Type:    sigType,
					Score:   0,
					Reasons: []string{st.PendingReason},
				})
			}
		}

		equityCurve = append(equityCurve, pt)
		st.PrevSrcClose = c
		st.PrevSrcHigh = rawBar.High
		st.BarCount = i + 1
		st.LastBarTimeMs = rawBar.TimeMs
	}

	// Build copy of trades with synthetic end-of-period close if still inTrade
	outTrades := make([]TradeRecord, len(trades))
	copy(outTrades, trades)
	nTotal := len(equityCurve)
	if st.InTrade && nTotal > 0 {
		lastPt := equityCurve[nTotal-1]
		retPct := (lastPt.Equity/st.EntryEq - 1.0) * 100.0
		outTrades = append(outTrades, TradeRecord{
			TradeID:     len(outTrades) + 1,
			Side:        "long",
			EntryIndex:  st.EntryIdx,
			EntryTimeMs: st.EntryTimeMs,
			EntryPrice:  round4(st.EntryPrice),
			EntryReason: st.EntryReason,
			ExitIndex:   nTotal - 1,
			ExitTimeMs:  st.LastBarTimeMs,
			ExitPrice:   round4(st.PrevSrcClose),
			ExitReason:  "期末結算",
			HoldBars:    (nTotal - 1) - st.EntryIdx,
			ReturnPct:   round2(retPct),
		})
	}

	finalEq := 1.0
	bhRetPct := 0.0
	if nTotal > 0 {
		finalEq = equityCurve[nTotal-1].Equity
		bhRetPct = (equityCurve[nTotal-1].BuyHoldEquity - 1.0) * 100.0
	}
	totalRetPct := (finalEq - 1.0) * 100.0
	levBhRetPct, levBhMaxDD := computeLevBHStats(equityCurve)
	years := 0.0
	if nTotal > 1 {
		years = float64(equityCurve[nTotal-1].TimeMs-equityCurve[0].TimeMs) / (365.25 * 24 * 3600 * 1000)
	}
	annPct := 0.0
	if years > 0.05 && finalEq > 0 {
		annPct = (math.Pow(finalEq, 1.0/years) - 1.0) * 100.0
	}
	calmar := 0.0
	if st.MaxDD < -0.01 {
		calmar = annPct / (-st.MaxDD)
	}

	winCount := 0
	var holdSum, retSum, posRetSum, negRetSum float64
	var activeExposureSum float64
	for _, pt := range equityCurve {
		activeExposureSum += pt.WeightPct
	}
	for _, tr := range outTrades {
		holdSum += float64(tr.HoldBars)
		retSum += tr.ReturnPct
		if tr.ReturnPct > 0 {
			winCount++
			posRetSum += tr.ReturnPct
		} else if tr.ReturnPct < 0 {
			negRetSum += -tr.ReturnPct
		}
	}
	winRate := 0.0
	avgHold := 0.0
	avgRet := 0.0
	if len(outTrades) > 0 {
		winRate = float64(winCount) / float64(len(outTrades)) * 100.0
		avgHold = holdSum / float64(len(outTrades))
		avgRet = retSum / float64(len(outTrades))
	}
	pf := 0.0
	if negRetSum > 0 {
		pf = posRetSum / negRetSum
	} else if posRetSum > 0 {
		pf = 99.0
	}
	avgExp := 0.0
	if nTotal > 0 {
		avgExp = activeExposureSum / float64(nTotal)
	}
	uwBars, uwDays, uwStart, uwEnd, uwOngoing := computeCurveUnderwater(equityCurve)

	litCopy := make(map[string]int, len(st.EngineLitCounts))
	for k, v := range st.EngineLitCounts {
		litCopy[k] = v
	}

	return MultiEngineResult{
		Summary: Summary{
			TotalReturnPct:       round2(totalRetPct),
			AnnualizedReturnPct:  round2(annPct),
			BuyHoldReturnPct:     round2(bhRetPct),
			LevBuyHoldReturnPct:  round2(levBhRetPct),
			ExcessReturnPct:      round2(totalRetPct - bhRetPct),
			MaxDrawdownPct:       round2(st.MaxDD),
			BuyHoldMaxDDPct:      round2(st.BHMaxDD),
			LevBuyHoldMaxDDPct:   round2(levBhMaxDD),
			CalmarRatio:          round2(calmar),
			TradeCount:           len(outTrades),
			WinRate:              round2(winRate),
			ProfitFactor:         round2(pf),
			AvgReturnPct:         round2(avgRet),
			AvgHoldBars:          round2(avgHold),
			MaxUnderwaterBars:    uwBars,
			MaxUnderwaterDays:    uwDays,
			MaxUnderwaterStartMs: uwStart,
			MaxUnderwaterEndMs:   uwEnd,
			MaxUnderwaterOngoing: uwOngoing,
			SignalCounts:         litCopy,
			Long: SideStats{
				Trades:       len(outTrades),
				WinRate:      round2(winRate),
				AvgReturnPct: round2(avgRet),
				TotalContrib: round2(totalRetPct),
			},
		},
		AvgExposurePct:  round2(avgExp),
		EquityCurve:     equityCurve,
		Trades:          outTrades,
		Signals:         signals,
		Snapshot:        st,
		EngineLitCounts: litCopy,
	}
}

func computeCurveUnderwater(curve []EquityPoint) (int, int, int64, int64, bool) {
	if len(curve) == 0 {
		return 0, 0, 0, 0, false
	}
	times := make([]int64, len(curve))
	eqs := make([]float64, len(curve))
	for i, pt := range curve {
		times[i] = pt.TimeMs
		eqs[i] = pt.Equity
	}
	return computeMaxUnderwater(times, eqs)
}

func joinStrings(items []string, sep string) string {
	if len(items) == 0 {
		return ""
	}
	out := items[0]
	for i := 1; i < len(items); i++ {
		out += sep + items[i]
	}
	return out
}
