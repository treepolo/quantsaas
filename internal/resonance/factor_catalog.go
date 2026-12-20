package resonance

// FactorCategory groups factors by market logic role.
type FactorCategory string

const (
	FactorCatTrend         FactorCategory = "trend"
	FactorCatVolatility    FactorCategory = "volatility"
	FactorCatMeanReversion FactorCategory = "mean_reversion"
	FactorCatOscillator    FactorCategory = "oscillator"
	FactorCatStructure     FactorCategory = "structure"
)

// FactorDefinition describes one factor in the unified FactorRegistry.
// All research tools (Factor, Engine, Dynamic, Behavior, Model Search) read from this registry.
type FactorDefinition struct {
	Key          string         `json:"key"`
	Label        string         `json:"label"`
	Category     FactorCategory `json:"category"`
	GroupKey     string         `json:"group_key"`
	ValueType    string         `json:"value_type"` // "int" | "float"
	DefaultValue float64        `json:"default_value"`
	DefaultSweep []float64      `json:"default_sweep"`
	Min          float64        `json:"min"`
	Max          float64        `json:"max"`
	Step         float64        `json:"step"`
	CoreDefault  bool           `json:"core_default"` // included in default core coverage matrix
}

// BehaviorDefinition describes one tunable behavior parameter (separate from Logic).
type BehaviorDefinition struct {
	Key          string    `json:"key"`
	Label        string    `json:"label"`
	Category     string    `json:"category"` // "direction" | "leverage" | "sizing" | "risk"
	ValueType    string    `json:"value_type"`
	DefaultValue float64   `json:"default_value"`
	DefaultSweep []float64 `json:"default_sweep"`
	Min          float64   `json:"min"`
	Max          float64   `json:"max"`
	Step         float64   `json:"step"`
	SearchByDef  bool      `json:"search_by_default"`
}

// MultiEnginePreset describes a one-click preset converted from legacy TradeModes or core templates.
type MultiEnginePreset struct {
	ID          string          `json:"id"`
	Name        string          `json:"name"`
	Category    string          `json:"category"` // "modern" | "legacy_converted" | "legacy_compat"
	LegacyMode  string          `json:"legacy_mode,omitempty"`
	Spec        MultiEngineSpec `json:"spec"`
}

// FactorCatalog returns the single source of truth for all factors across the platform.
func FactorCatalog() []FactorDefinition {
	return []FactorDefinition{
		// 趨勢與均線
		{Key: "fast_ma_period", Label: "快線 EMA(N)", Category: FactorCatTrend, GroupKey: "ma", ValueType: "int", DefaultValue: 5, DefaultSweep: []float64{3, 5, 8, 10, 15}, Min: 2, Max: 60, Step: 1, CoreDefault: false},
		{Key: "mid_ma_period", Label: "中線 EMA(M)", Category: FactorCatTrend, GroupKey: "ma", ValueType: "int", DefaultValue: 20, DefaultSweep: []float64{10, 15, 20, 30, 40, 60}, Min: 5, Max: 120, Step: 1, CoreDefault: true},
		{Key: "slow_ma_period", Label: "慢線 SMA(N)", Category: FactorCatTrend, GroupKey: "ma", ValueType: "int", DefaultValue: 80, DefaultSweep: []float64{40, 60, 80, 120, 160, 200}, Min: 15, Max: 250, Step: 5, CoreDefault: true},
		{Key: "exit_confirm_bars", Label: "跌破確認天數 K", Category: FactorCatStructure, GroupKey: "ma", ValueType: "int", DefaultValue: 3, DefaultSweep: []float64{1, 2, 3, 5, 7}, Min: 1, Max: 10, Step: 1, CoreDefault: true},
		{Key: "slope_lookback", Label: "均線斜率視窗", Category: FactorCatTrend, GroupKey: "slope", ValueType: "int", DefaultValue: 3, DefaultSweep: []float64{2, 3, 5, 8, 10}, Min: 1, Max: 20, Step: 1, CoreDefault: false},

		// 波動率濾網
		{Key: "downside_vol_period", Label: "下行波動視窗", Category: FactorCatVolatility, GroupKey: "downside_vol", ValueType: "int", DefaultValue: 20, DefaultSweep: []float64{10, 15, 20, 30, 40}, Min: 5, Max: 60, Step: 1, CoreDefault: false},
		{Key: "calm_vol_cap_pct", Label: "下行波動上限 V%", Category: FactorCatVolatility, GroupKey: "downside_vol", ValueType: "float", DefaultValue: 28, DefaultSweep: []float64{18, 22, 25, 28, 32, 38}, Min: 10, Max: 60, Step: 1, CoreDefault: true},
		{Key: "rel_vol_short_period", Label: "短波 HV(S)", Category: FactorCatVolatility, GroupKey: "rel_vol", ValueType: "int", DefaultValue: 10, DefaultSweep: []float64{5, 10, 15, 20}, Min: 3, Max: 40, Step: 1, CoreDefault: false},
		{Key: "rel_vol_long_period", Label: "長波 HV(L)", Category: FactorCatVolatility, GroupKey: "rel_vol", ValueType: "int", DefaultValue: 120, DefaultSweep: []float64{60, 90, 120, 180, 240}, Min: 30, Max: 300, Step: 10, CoreDefault: false},
		{Key: "rel_vol_ratio_cap", Label: "相對波動 HV短/長 ≤ R", Category: FactorCatVolatility, GroupKey: "rel_vol", ValueType: "float", DefaultValue: 1.25, DefaultSweep: []float64{1.05, 1.15, 1.25, 1.35, 1.5, 1.7}, Min: 0.8, Max: 2.5, Step: 0.05, CoreDefault: true},
		{Key: "rel_vol_guard_ma_period", Label: "高波防守均線 EMA", Category: FactorCatVolatility, GroupKey: "rel_vol", ValueType: "int", DefaultValue: 20, DefaultSweep: []float64{10, 15, 20, 30, 50}, Min: 5, Max: 120, Step: 1, CoreDefault: false},

		// 均值回歸
		{Key: "ibs_threshold", Label: "IBS 抄底 < T", Category: FactorCatMeanReversion, GroupKey: "ibs", ValueType: "float", DefaultValue: 0.15, DefaultSweep: []float64{0.05, 0.1, 0.15, 0.2, 0.3}, Min: 0.02, Max: 0.5, Step: 0.05, CoreDefault: true},
		{Key: "bear_rebound_rsi2", Label: "RSI(2) 抄底 < R2", Category: FactorCatMeanReversion, GroupKey: "rsi2", ValueType: "float", DefaultValue: 6, DefaultSweep: []float64{2, 4, 6, 10, 15}, Min: 1, Max: 30, Step: 1, CoreDefault: true},

		// 震盪 / 動能 / 通道 / 背離（整合自舊架構全指標）
		{Key: "rsi_period", Label: "RSI 週期", Category: FactorCatOscillator, GroupKey: "rsi", ValueType: "int", DefaultValue: 14, DefaultSweep: []float64{6, 10, 14, 21}, Min: 4, Max: 30, Step: 1, CoreDefault: false},
		{Key: "rsi_oversold", Label: "RSI 超賣閾值", Category: FactorCatOscillator, GroupKey: "rsi", ValueType: "float", DefaultValue: 30, DefaultSweep: []float64{20, 25, 30, 35, 40}, Min: 10, Max: 45, Step: 1, CoreDefault: false},
		{Key: "rsi_overbought", Label: "RSI 超買閾值", Category: FactorCatOscillator, GroupKey: "rsi", ValueType: "float", DefaultValue: 70, DefaultSweep: []float64{60, 65, 70, 75, 80}, Min: 55, Max: 90, Step: 1, CoreDefault: false},
		{Key: "macd_fast", Label: "MACD 快線", Category: FactorCatOscillator, GroupKey: "macd", ValueType: "int", DefaultValue: 12, DefaultSweep: []float64{6, 8, 12, 16}, Min: 4, Max: 24, Step: 1, CoreDefault: false},
		{Key: "macd_slow", Label: "MACD 慢線", Category: FactorCatOscillator, GroupKey: "macd", ValueType: "int", DefaultValue: 26, DefaultSweep: []float64{18, 21, 26, 34}, Min: 12, Max: 50, Step: 1, CoreDefault: false},
		{Key: "macd_signal", Label: "MACD 訊號線", Category: FactorCatOscillator, GroupKey: "macd", ValueType: "int", DefaultValue: 9, DefaultSweep: []float64{5, 7, 9, 12}, Min: 3, Max: 18, Step: 1, CoreDefault: false},
		{Key: "kdj_period", Label: "KDJ 週期", Category: FactorCatOscillator, GroupKey: "kdj", ValueType: "int", DefaultValue: 9, DefaultSweep: []float64{5, 9, 14, 18}, Min: 3, Max: 24, Step: 1, CoreDefault: false},
		{Key: "kdj_low", Label: "KDJ 低檔閾值", Category: FactorCatOscillator, GroupKey: "kdj", ValueType: "float", DefaultValue: 20, DefaultSweep: []float64{15, 20, 25, 30}, Min: 5, Max: 40, Step: 1, CoreDefault: false},
		{Key: "kdj_high", Label: "KDJ 高檔閾值", Category: FactorCatOscillator, GroupKey: "kdj", ValueType: "float", DefaultValue: 80, DefaultSweep: []float64{70, 75, 80, 85}, Min: 60, Max: 95, Step: 1, CoreDefault: false},
		{Key: "boll_period", Label: "BOLL 布林週期", Category: FactorCatOscillator, GroupKey: "boll", ValueType: "int", DefaultValue: 20, DefaultSweep: []float64{10, 15, 20, 30}, Min: 5, Max: 45, Step: 1, CoreDefault: false},
		{Key: "boll_std_dev", Label: "BOLL 標準差倍數", Category: FactorCatOscillator, GroupKey: "boll", ValueType: "float", DefaultValue: 2.0, DefaultSweep: []float64{1.5, 1.8, 2.0, 2.2, 2.5}, Min: 1.0, Max: 3.5, Step: 0.1, CoreDefault: false},
		{Key: "bias_threshold_pct", Label: "乖離門檻 %", Category: FactorCatStructure, GroupKey: "bias", ValueType: "float", DefaultValue: 5.0, DefaultSweep: []float64{2.5, 4.0, 5.0, 7.0, 9.0}, Min: 1.0, Max: 15.0, Step: 0.5, CoreDefault: false},
		{Key: "divergence_lookback", Label: "頂底背離視窗", Category: FactorCatStructure, GroupKey: "divergence", ValueType: "int", DefaultValue: 20, DefaultSweep: []float64{10, 15, 20, 30, 40}, Min: 5, Max: 60, Step: 1, CoreDefault: false},
	}
}

// BehaviorCatalog returns all tunable behavior parameters (orthogonal to Logic).
func BehaviorCatalog() []BehaviorDefinition {
	return []BehaviorDefinition{
		{Key: "long_leverage", Label: "做多槓桿倍數", Category: "leverage", ValueType: "float", DefaultValue: 1.0, DefaultSweep: []float64{1.0, 1.5, 2.0, 2.5, 3.0}, Min: 0.5, Max: 5.0, Step: 0.5, SearchByDef: true},
		{Key: "short_leverage", Label: "做空槓桿倍數", Category: "leverage", ValueType: "float", DefaultValue: 1.0, DefaultSweep: []float64{1.0, 1.5, 2.0, 3.0}, Min: 0.5, Max: 5.0, Step: 0.5, SearchByDef: false},
		{Key: "target_vol_pct", Label: "目標波動率倉位 % (0=滿倉)", Category: "sizing", ValueType: "float", DefaultValue: 0, DefaultSweep: []float64{0, 15, 20, 28, 35, 45}, Min: 0, Max: 80, Step: 5, SearchByDef: true},
		{Key: "stop_loss_pct", Label: "固定停損 % (0=關)", Category: "risk", ValueType: "float", DefaultValue: 0, DefaultSweep: []float64{0, 5, 8, 10, 15, 20}, Min: 0, Max: 40, Step: 1, SearchByDef: true},
		{Key: "trailing_stop_pct", Label: "移動停利 % (0=關)", Category: "risk", ValueType: "float", DefaultValue: 0, DefaultSweep: []float64{0, 8, 12, 15, 20, 25}, Min: 0, Max: 50, Step: 1, SearchByDef: true},
		{Key: "atr_period", Label: "ATR 週期", Category: "risk", ValueType: "int", DefaultValue: 14, DefaultSweep: []float64{10, 14, 20}, Min: 5, Max: 40, Step: 1, SearchByDef: false},
		{Key: "atr_stop_mult", Label: "ATR 停損倍數 (0=關)", Category: "risk", ValueType: "float", DefaultValue: 0, DefaultSweep: []float64{0, 1.5, 2.0, 2.5, 3.0, 4.0}, Min: 0, Max: 6.0, Step: 0.5, SearchByDef: true},
		{Key: "take_profit_pct", Label: "固定停利 % (0=關)", Category: "risk", ValueType: "float", DefaultValue: 0, DefaultSweep: []float64{0, 15, 25, 40, 60}, Min: 0, Max: 200, Step: 5, SearchByDef: true},
		{Key: "rebalance_deadband_pct", Label: "再平衡死區 %", Category: "sizing", ValueType: "float", DefaultValue: 15, DefaultSweep: []float64{5, 10, 15, 20}, Min: 0, Max: 40, Step: 5, SearchByDef: false},
	}
}

// PresetEngineConfigs returns one-click presets converted from legacy hardcoded TradeModes & core models.
func PresetEngineConfigs() []MultiEnginePreset {
	orStd := PresetDualEngineORSpec(false, 3.0)
	orFast := PresetDualEngineORSpec(true, 3.0)
	orMaxWave := PresetDualEngineORSpec(true, 3.0)
	orMaxWave.Engines[0].FastMAPeriod = TriStateParam{Mode: TriStateFixed, FixedValue: 5}
	orMaxWave.Engines[0].MidMAPeriod = TriStateParam{Mode: TriStateFixed, FixedValue: 10}
	orMaxWave.Engines[0].IBSThreshold = TriStateParam{Mode: TriStateFixed, FixedValue: 0.30}

	return []MultiEnginePreset{
		{
			ID:         "dual_engine_or",
			Name:       "OR融合雙引擎 (滿載)",
			Category:   "legacy_converted",
			LegacyMode: ModeDualEngineOR,
			Spec:       orStd,
		},
		{
			ID:         "dual_engine_fast",
			Name:       "OR融合+EMA20快進 (W1)",
			Category:   "legacy_converted",
			LegacyMode: ModeDualEngineFast,
			Spec:       orFast,
		},
		{
			ID:         "dual_engine_max_wave",
			Name:       "OR融合+EMA10+全IBS (W6)",
			Category:   "legacy_converted",
			LegacyMode: ModeDualEngineMaxWave,
			Spec:       orMaxWave,
		},
		{
			ID:         "adaptive_swing",
			Name:       "波動自適應短波段 (單引擎)",
			Category:   "legacy_converted",
			LegacyMode: ModeAdaptiveSwing,
			Spec: MultiEngineSpec{
				FusionMode:       FusionOR,
				LongLeverage:     1.0,
				FeeRate:          0.0002,
				SlippageRate:     0.0005,
				Engines: []EngineUnitSpec{
					{
						ID:                "engine_1",
						Name:              "自適應波動 + IBS 引擎",
						Enabled:           true,
						FastMAPeriod:      TriStateParam{Mode: TriStateFixed, FixedValue: 5},
						MidMAPeriod:       TriStateParam{Mode: TriStateFixed, FixedValue: 20},
						SlowMAPeriod:      TriStateParam{Mode: TriStateFixed, FixedValue: 80},
						ExitConfirmBars:   TriStateParam{Mode: TriStateFixed, FixedValue: 3},
						DownsideVolPeriod: TriStateParam{Mode: TriStateFixed, FixedValue: 20},
						CalmVolCapPct:     TriStateParam{Mode: TriStateFixed, FixedValue: 28},
						IBSThreshold:      TriStateParam{Mode: TriStateFixed, FixedValue: 0.15},
						BearReboundRSI2:   TriStateParam{Mode: TriStateFixed, FixedValue: 6},
					},
				},
			},
		},
		{
			ID:         "right_only",
			Name:       "純右側趨勢 (EMA+慢線+斜率)",
			Category:   "legacy_converted",
			LegacyMode: ModeRightOnly,
			Spec: MultiEngineSpec{
				FusionMode:   FusionOR,
				LongLeverage: 1.0,
				Direction:    "long_only",
				FeeRate:      0.0002,
				SlippageRate: 0.0005,
				Engines: []EngineUnitSpec{
					{
						ID:              "engine_right",
						Name:            "右側順勢引擎",
						Enabled:         true,
						FastMAPeriod:    TriStateParam{Mode: TriStateFixed, FixedValue: 5},
						MidMAPeriod:     TriStateParam{Mode: TriStateFixed, FixedValue: 20},
						SlowMAPeriod:    TriStateParam{Mode: TriStateFixed, FixedValue: 60},
						ExitConfirmBars: TriStateParam{Mode: TriStateFixed, FixedValue: 2},
						SlopeLookback:   TriStateParam{Mode: TriStateFixed, FixedValue: 3},
						SlopeFilter:     SlopeSlow,
					},
				},
			},
		},
		{
			ID:         "left_only",
			Name:       "純左側逆勢 (RSI+KDJ+BOLL+IBS)",
			Category:   "legacy_converted",
			LegacyMode: ModeLeftOnly,
			Spec: MultiEngineSpec{
				FusionMode:   FusionOR,
				LongLeverage: 1.0,
				Direction:    "long_only",
				FeeRate:      0.0002,
				SlippageRate: 0.0005,
				Engines: []EngineUnitSpec{
					{
						ID:            "engine_left",
						Name:          "左側超賣抄底引擎",
						Enabled:       true,
						RSIPeriod:     TriStateParam{Mode: TriStateFixed, FixedValue: 14},
						RSIOversold:   TriStateParam{Mode: TriStateFixed, FixedValue: 30},
						RSIOverbought: TriStateParam{Mode: TriStateFixed, FixedValue: 70},
						BOLLPeriod:    TriStateParam{Mode: TriStateFixed, FixedValue: 20},
						BOLLStdDev:    TriStateParam{Mode: TriStateFixed, FixedValue: 2.0},
						IBSThreshold:  TriStateParam{Mode: TriStateFixed, FixedValue: 0.2},
					},
				},
			},
		},
		{
			ID:         "dual_engine_orthogonal",
			Name:       "雙引擎正交融合 (短波控波 + 宏觀年線)",
			Category:   "legacy_converted",
			LegacyMode: ModeDualEngine,
			Spec: MultiEngineSpec{
				FusionMode:   FusionEqualWeight,
				LongLeverage: 1.0,
				Direction:    "long_only",
				FeeRate:      0.0002,
				SlippageRate: 0.0005,
				Engines: []EngineUnitSpec{
					{
						ID:                "engine_short_vol",
						Name:              "短波趨勢控波",
						Enabled:           true,
						FastMAPeriod:      TriStateParam{Mode: TriStateFixed, FixedValue: 5},
						MidMAPeriod:       TriStateParam{Mode: TriStateFixed, FixedValue: 20},
						SlowMAPeriod:      TriStateParam{Mode: TriStateFixed, FixedValue: 80},
						DownsideVolPeriod: TriStateParam{Mode: TriStateFixed, FixedValue: 20},
						CalmVolCapPct:     TriStateParam{Mode: TriStateFixed, FixedValue: 28},
					},
					{
						ID:                "engine_macro_200",
						Name:              "宏觀年線底盤",
						Enabled:           true,
						SlowMAPeriod:      TriStateParam{Mode: TriStateFixed, FixedValue: 200},
						RelVolShortPeriod: TriStateParam{Mode: TriStateFixed, FixedValue: 10},
						RelVolLongPeriod:  TriStateParam{Mode: TriStateFixed, FixedValue: 120},
						RelVolRatioCap:    TriStateParam{Mode: TriStateFixed, FixedValue: 1.25},
					},
				},
			},
		},
		{
			ID:         "oscillator_resonance",
			Name:       "全指標共鳴波段 (MA+RSI+MACD+KDJ+BOLL)",
			Category:   "legacy_converted",
			LegacyMode: ModeCombined,
			Spec: MultiEngineSpec{
				FusionMode:   FusionMajority,
				LongLeverage: 1.0,
				Direction:    "both",
				FeeRate:      0.0002,
				SlippageRate: 0.0005,
				Engines: []EngineUnitSpec{
					{
						ID:           "engine_trend",
						Name:         "均線 + MACD 趨勢引擎",
						Enabled:      true,
						FastMAPeriod: TriStateParam{Mode: TriStateFixed, FixedValue: 10},
						MidMAPeriod:  TriStateParam{Mode: TriStateFixed, FixedValue: 20},
						SlowMAPeriod: TriStateParam{Mode: TriStateFixed, FixedValue: 60},
						MACDFast:     TriStateParam{Mode: TriStateFixed, FixedValue: 12},
						MACDSlow:     TriStateParam{Mode: TriStateFixed, FixedValue: 26},
						MACDSignal:   TriStateParam{Mode: TriStateFixed, FixedValue: 9},
					},
					{
						ID:            "engine_osc",
						Name:          "RSI + KDJ + BOLL 震盪引擎",
						Enabled:       true,
						RSIPeriod:     TriStateParam{Mode: TriStateFixed, FixedValue: 14},
						RSIOversold:   TriStateParam{Mode: TriStateFixed, FixedValue: 30},
						RSIOverbought: TriStateParam{Mode: TriStateFixed, FixedValue: 70},
						KDJPeriod:     TriStateParam{Mode: TriStateFixed, FixedValue: 9},
						KDJLow:        TriStateParam{Mode: TriStateFixed, FixedValue: 20},
						KDJHigh:       TriStateParam{Mode: TriStateFixed, FixedValue: 80},
						BOLLPeriod:    TriStateParam{Mode: TriStateFixed, FixedValue: 20},
						BOLLStdDev:    TriStateParam{Mode: TriStateFixed, FixedValue: 2.0},
					},
				},
			},
		},
	}
}
