package resonance

import (
	"fmt"
	"math"
	"time"
)

const (
	FuturesExecNextDayOpen    = "next_day_open"    // 日盤收盤訊號 -> 隔日日盤開盤執行
	FuturesExecAfterHoursOpen = "after_hours_open" // 日盤收盤訊號 -> 當日下午夜盤(15:00)開盤執行
)

// FuturesBar 支援純日盤與夜盤分離檢核的期貨日線結構。
type FuturesBar struct {
	TimeMs  int64   `json:"time_ms"`
	Open    float64 `json:"open"`
	High    float64 `json:"high"`
	Low     float64 `json:"low"`
	Close   float64 `json:"close"`
	Rolled  bool    `json:"rolled,omitempty"`   // 當日是否為近月換月轉倉日
	RollGap float64 `json:"roll_gap,omitempty"` // 換月價差 (close_new(t-1) - close_old(t-1))，避免除息換月製造假跳空損益
	AHOpen  float64 `json:"ah_open,omitempty"`
	AHHigh  float64 `json:"ah_high,omitempty"`
	AHLow   float64 `json:"ah_low,omitempty"`
	AHClose float64 `json:"ah_close,omitempty"`
}

// FuturesContractSpec 定義台灣期交所或海外／通用期貨的真實契約規格與交易摩擦。
type FuturesContractSpec struct {
	Symbol            string  `json:"symbol"`
	Currency          string  `json:"currency,omitempty"`  // TWD | USD
	Multiplier        float64 `json:"multiplier"`          // 微台=10, 小台=50, 大台=200, 0050股期=10000, 1OZ黃金=1
	InitialMarginRate float64 `json:"initial_margin_rate"` // 台指期 ~0.085, 0050股期 0.135
	MaintMarginRate   float64 `json:"maint_margin_rate"`   // 台指期 ~0.065, 0050股期 0.1035
	TaxRate           float64 `json:"tax_rate"`            // 期交稅單邊 0.00002 (十萬分之二)
	FeeSlipRate       float64 `json:"fee_slip_rate"`       // 手續費+滑價單邊 (如 0.0002 = 2 bps)
	InitialCapital    float64 `json:"initial_capital"`     // 初始本金
	CashBufferRate    float64 `json:"cash_buffer_rate"`    // 預留現金緩衝比例，避免貼著原始保證金開倉
	ExecMode          string  `json:"exec_mode"`           // next_day_open | after_hours_open
}

func SpecMicroTX(initialCapital float64, execMode string) FuturesContractSpec {
	if initialCapital <= 0 {
		initialCapital = 1_000_000
	}
	if execMode == "" {
		execMode = FuturesExecNextDayOpen
	}
	return FuturesContractSpec{
		Symbol:            "TMF",
		Currency:          "TWD",
		Multiplier:        10.0,
		InitialMarginRate: 0.085,
		MaintMarginRate:   0.065,
		TaxRate:           0.00002,
		FeeSlipRate:       0.00018, // ~4 pts on 22,000 (fee + 2-3 ticks slippage)
		InitialCapital:    initialCapital,
		CashBufferRate:    0.15,
		ExecMode:          execMode,
	}
}

func Spec0050Futures(initialCapital float64) FuturesContractSpec {
	if initialCapital <= 0 {
		initialCapital = 3_000_000
	}
	return FuturesContractSpec{
		Symbol:            "NYF_0050",
		Currency:          "TWD",
		Multiplier:        10_000.0, // 1口 = 10張 = 10,000股
		InitialMarginRate: 0.135,
		MaintMarginRate:   0.1035,
		TaxRate:           0.00002,
		FeeSlipRate:       0.00028, // 略高於台指期的流動性滑價
		InitialCapital:    initialCapital,
		CashBufferRate:    0.15,
		ExecMode:          FuturesExecNextDayOpen,
	}
}

func SpecSmall0050Futures(initialCapital float64) FuturesContractSpec {
	if initialCapital <= 0 {
		initialCapital = 300_000
	}
	return FuturesContractSpec{
		Symbol:            "SRF_0050",
		Currency:          "TWD",
		Multiplier:        1_000.0, // 小型元大台灣50 ETF期貨 (SRF): 1口 = 1張 = 1,000股
		InitialMarginRate: 0.135,
		MaintMarginRate:   0.1035,
		TaxRate:           0.00002,
		FeeSlipRate:       0.00028,
		InitialCapital:    initialCapital,
		CashBufferRate:    0.15,
		ExecMode:          FuturesExecNextDayOpen,
	}
}

func SpecGold1OZ(initialCapital float64) FuturesContractSpec {
	if initialCapital <= 0 {
		initialCapital = 10_000
	}
	return FuturesContractSpec{
		Symbol:            "1OZ_GOLD",
		Currency:          "USD",
		Multiplier:        1.0,
		InitialMarginRate: 0.065,
		MaintMarginRate:   0.055,
		TaxRate:           0,
		FeeSlipRate:       0.00025,
		InitialCapital:    initialCapital,
		CashBufferRate:    0.15,
		ExecMode:          FuturesExecNextDayOpen,
	}
}

func SpecMicroGold(initialCapital float64) FuturesContractSpec {
	if initialCapital <= 0 {
		initialCapital = 30_000
	}
	return FuturesContractSpec{
		Symbol:            "MGC_GOLD",
		Currency:          "USD",
		Multiplier:        10.0,
		InitialMarginRate: 0.065,
		MaintMarginRate:   0.055,
		TaxRate:           0,
		FeeSlipRate:       0.00025,
		InitialCapital:    initialCapital,
		CashBufferRate:    0.15,
		ExecMode:          FuturesExecNextDayOpen,
	}
}

func SpecGold100OZ(initialCapital float64) FuturesContractSpec {
	if initialCapital <= 0 {
		initialCapital = 300_000
	}
	return FuturesContractSpec{
		Symbol:            "GC_GOLD",
		Currency:          "USD",
		Multiplier:        100.0,
		InitialMarginRate: 0.065,
		MaintMarginRate:   0.055,
		TaxRate:           0,
		FeeSlipRate:       0.0002,
		InitialCapital:    initialCapital,
		CashBufferRate:    0.15,
		ExecMode:          FuturesExecNextDayOpen,
	}
}

func SpecMicroSilver(initialCapital float64) FuturesContractSpec {
	if initialCapital <= 0 {
		initialCapital = 50_000
	}
	return FuturesContractSpec{
		Symbol:            "SIL_SILVER",
		Currency:          "USD",
		Multiplier:        1000.0,
		InitialMarginRate: 0.09,
		MaintMarginRate:   0.075,
		TaxRate:           0,
		FeeSlipRate:       0.0003,
		InitialCapital:    initialCapital,
		CashBufferRate:    0.15,
		ExecMode:          FuturesExecNextDayOpen,
	}
}

func SpecMicroNQ(initialCapital float64) FuturesContractSpec {
	if initialCapital <= 0 {
		initialCapital = 30_000
	}
	return FuturesContractSpec{
		Symbol:            "MNQ_NDX",
		Currency:          "USD",
		Multiplier:        2.0,
		InitialMarginRate: 0.08,
		MaintMarginRate:   0.07,
		TaxRate:           0,
		FeeSlipRate:       0.00018,
		InitialCapital:    initialCapital,
		CashBufferRate:    0.15,
		ExecMode:          FuturesExecNextDayOpen,
	}
}

func SpecMicroES(initialCapital float64) FuturesContractSpec {
	if initialCapital <= 0 {
		initialCapital = 30_000
	}
	return FuturesContractSpec{
		Symbol:            "MES_SPX",
		Currency:          "USD",
		Multiplier:        5.0,
		InitialMarginRate: 0.065,
		MaintMarginRate:   0.055,
		TaxRate:           0,
		FeeSlipRate:       0.00015,
		InitialCapital:    initialCapital,
		CashBufferRate:    0.15,
		ExecMode:          FuturesExecNextDayOpen,
	}
}

// SpecGenericSymbolFutures 供資料庫任意標的以標準化保證金契約進行離散浮動槓桿期貨模擬。
func SpecGenericSymbolFutures(symbol string, refPrice, initialCapital float64, currency string) FuturesContractSpec {
	cur := currency
	if cur == "" {
		cur = "USD"
	}
	if initialCapital <= 0 {
		if cur == "TWD" {
			initialCapital = 1_000_000
		} else {
			initialCapital = 100_000
		}
	}
	mult := 1.0
	if refPrice > 0 {
		if refPrice > initialCapital*0.15 {
			mult = 0.01
		} else {
			mult = math.Max(1.0, math.Round((initialCapital*0.05)/refPrice))
		}
	}
	return FuturesContractSpec{
		Symbol:            symbol,
		Currency:          cur,
		Multiplier:        mult,
		InitialMarginRate: 0.085,
		MaintMarginRate:   0.065,
		TaxRate:           0,
		FeeSlipRate:       0.00025,
		InitialCapital:    initialCapital,
		CashBufferRate:    0.15,
		ExecMode:          FuturesExecNextDayOpen,
	}
}

// SpecGenericTrainProxy 供美股/跨市場訓練使用的標準化期貨契約（將每口名目控制在初始資金的 ~2.5% 以模擬微台粒度）。
func SpecGenericTrainProxy(symbol string, refPrice float64) FuturesContractSpec {
	initCap := 1_000_000.0
	mult := 1.0
	if refPrice > 0 {
		// Target ~25,000 notional per contract (same 2.5% granularity as TMF on 10M or ~20% on 1M -> use 10% granularity = 100,000)
		mult = math.Max(1.0, math.Round(100_000.0/refPrice))
	}
	return FuturesContractSpec{
		Symbol:            symbol,
		Multiplier:        mult,
		InitialMarginRate: 0.085,
		MaintMarginRate:   0.065,
		TaxRate:           0.00002,
		FeeSlipRate:       0.00018,
		InitialCapital:    initCap,
		CashBufferRate:    0.15,
		ExecMode:          FuturesExecNextDayOpen,
	}
}

// FuturesModelParams 通用期貨浮動槓桿模型參數（全部可由引擎搜尋，零手調）。
type FuturesModelParams struct {
	FastMA          int     `json:"fast_ma"`           // 快均線 (5..20)
	MidMA           int     `json:"mid_ma"`            // 中均線 (15..45)
	SlowMA          int     `json:"slow_ma"`           // 慢均線 (40..150)
	BreakoutLen     int     `json:"breakout_len"`      // Donchian 突破窗口 (0=關, 10..60)
	RSIPeriod       int     `json:"rsi_period"`        // RSI 週期 (14)
	RSILongMin      float64 `json:"rsi_long_min"`      // 做多最低 RSI (45..58)
	RSIShortMax     float64 `json:"rsi_short_max"`     // 做空最高 RSI (40..52)
	ATRPeriod       int     `json:"atr_period"`        // ATR 週期 (14)
	TrailATRMult    float64 `json:"trail_atr_mult"`    // 移動停損 ATR 倍數 (1.8..4.5)
	ExitConfirmDays int     `json:"exit_confirm_days"` // 均線跌破確認天數 (1..3)
	AllowShort      bool    `json:"allow_short"`       // 是否允許熊市放空
	ShortLevScale   float64 `json:"short_lev_scale"`   // 做空槓桿縮放比例 (0.3..1.0)
	VolLookback     int     `json:"vol_lookback"`      // 波動率回看天數 (10..30)
	TargetVolPct    float64 `json:"target_vol_pct"`    // 目標年化波動率% (30..110)
	MaxLongLev      float64 `json:"max_long_lev"`      // 做多最大浮動槓桿上限 (2.0..7.0)
	MaxShortLev     float64 `json:"max_short_lev"`     // 做空最大浮動槓桿上限 (1.0..4.5)
	PyramidMult     float64 `json:"pyramid_mult"`      // 浮盈利潤墊加碼係數 (0..12，浮盈 10% -> 加碼 1.2x)
	RebalDeadband   float64 `json:"rebal_deadband"`    // 口數調整緩衝帶 (0.15..0.35)
	DnVolBrakeLB    int     `json:"dn_vol_brake_lb"`   // 短期下行波動快煞車天數 (5..15, 0=關)
	DnVolBrakePct   float64 `json:"dn_vol_brake_pct"`  // 短期下行波動煞車門檻% (30..75)
}

type FuturesEquityPoint struct {
	TimeMs        int64   `json:"time_ms"`
	Equity        float64 `json:"equity"`
	Contracts     int     `json:"contracts"`
	FloatLeverage float64 `json:"float_leverage"`
	MaintRatio    float64 `json:"maint_ratio"` // 盤中最低維持率 (equity / maintMargin; < 1.0 = 追繳!)
	DrawdownPct   float64 `json:"drawdown_pct"`
}

type FuturesTradeRecord struct {
	Side          string  `json:"side"`
	EntryTimeMs   int64   `json:"entry_time_ms"`
	ExitTimeMs    int64   `json:"exit_time_ms"`
	EntryPrice    float64 `json:"entry_price"`
	ExitPrice     float64 `json:"exit_price"`
	MaxContracts  int     `json:"max_contracts"`
	PeakLeverage  float64 `json:"peak_leverage"`
	PnL           float64 `json:"pnl"`
	ReturnOnEqPct float64 `json:"return_on_eq_pct"`
	HoldBars      int     `json:"hold_bars"`
	ExitReason    string  `json:"exit_reason"`
}

type FuturesSplitWindow struct {
	StartDate           string  `json:"start_date"`
	EndDate             string  `json:"end_date"`
	AnnualizedReturnPct float64 `json:"annualized_return_pct"`
	MaxDrawdownPct      float64 `json:"max_drawdown_pct"`
	CalmarRatio         float64 `json:"calmar_ratio"`
	MaxUnderwaterMonths float64 `json:"max_underwater_months"`
	YearlyWinRatePct    float64 `json:"yearly_win_rate_pct"`
	WinRatePct          float64 `json:"win_rate_pct"`
	TradeCount          int     `json:"trade_count"`
	AvgFloatLev         float64 `json:"avg_float_lev"`
	PeakFloatLev        float64 `json:"peak_float_lev"`
	MinMaintRatio       float64 `json:"min_maint_ratio"`
	MarginCallDays      int     `json:"margin_call_days"`
}

type FuturesSplitSummaries struct {
	Full  *FuturesSplitWindow `json:"full,omitempty"`
	Train *FuturesSplitWindow `json:"train,omitempty"`
	Test  *FuturesSplitWindow `json:"test,omitempty"`
}

type FuturesBacktestSummary struct {
	InitialCapital      float64                `json:"initial_capital"`
	FinalEquity         float64                `json:"final_equity"`
	TotalReturnPct      float64                `json:"total_return_pct"`
	AnnualizedReturnPct float64                `json:"annualized_return_pct"`
	MaxDrawdownPct      float64                `json:"max_drawdown_pct"`
	CalmarRatio         float64                `json:"calmar_ratio"`
	MaxUnderwaterMonths float64                `json:"max_underwater_months"`
	YearlyWinRatePct    float64                `json:"yearly_win_rate_pct"`
	TradeCount          int                    `json:"trade_count"`
	WinRatePct          float64                `json:"win_rate_pct"`
	AvgFloatLev         float64                `json:"avg_float_lev"`
	PeakFloatLev        float64                `json:"peak_float_lev"`
	MinMaintRatio       float64                `json:"min_maint_ratio"` // 全歷史盤中最低維持率 (>= 1.0 才通過 Option B!)
	MarginCallDays      int                    `json:"margin_call_days"`
	BlownUp             bool                   `json:"blown_up"`
	TotalCostPaid       float64                `json:"total_cost_paid"`
	RollCount           int                    `json:"roll_count"`
	Splits              *FuturesSplitSummaries `json:"splits,omitempty"`
}

type FuturesBacktestResult struct {
	Spec    FuturesContractSpec    `json:"spec"`
	Params  FuturesModelParams     `json:"params"`
	Summary FuturesBacktestSummary `json:"summary"`
	Equity  []FuturesEquityPoint   `json:"equity,omitempty"`
	Trades  []FuturesTradeRecord   `json:"trades,omitempty"`
	Yearly  map[int]float64        `json:"yearly,omitempty"`
}

// FuturesSizingParams 控制期貨浮動槓桿、浮盈加碼、下行波煞車與離散口數調倉緩衝。
type FuturesSizingParams struct {
	VolLookback   int     `json:"vol_lookback"`    // 波動率回看天數 (10..30)
	TargetVolPct  float64 `json:"target_vol_pct"`  // 目標年化波動率% (35..160)
	MaxLongLev    float64 `json:"max_long_lev"`    // 做多最大浮動槓桿上限 (2.0..8.0)
	MaxShortLev   float64 `json:"max_short_lev"`   // 做空最大浮動槓桿上限 (1.0..5.0)
	ShortLevScale float64 `json:"short_lev_scale"` // 做空槓桿縮放比例 (0.3..1.0)
	PyramidMult   float64 `json:"pyramid_mult"`    // 浮盈利潤墊加碼係數 (0..15)
	RebalDeadband float64 `json:"rebal_deadband"`  // 口數調整緩衝帶 (0.10..0.35)
	DnVolBrakeLB  int     `json:"dn_vol_brake_lb"` // 短期下行波動快煞車天數 (5..15, 0=關)
	DnVolBrakePct float64 `json:"dn_vol_brake_pct"`// 短期下行波動煞車門檻% (30..90)
	MinConviction        float64 `json:"min_conviction"`                   // 最小開倉信念門檻 (0.05..0.40)
	DDGovFloorPct        float64 `json:"dd_gov_floor_pct"`                 // CPPI 回撤煞車地板% (如 45 = 回撤逼近 -45% 時指數降槓桿; 0=關)
	DDGovPower           float64 `json:"dd_gov_power"`                     // CPPI 降槓桿曲線指數 (1.0..2.5, 預設 1.5)
	MaxContracts         int     `json:"max_contracts,omitempty"`          // 單邊最大口數上限 (0=不限；避免無限流動性複利失真)
	IntradayTrailATRMult float64 `json:"intraday_trail_atr_mult,omitempty"`// 盤中真實 ATR 移動停損倍數 (0=關; 嚴格用前日 ATR 與前高點)
	IntradayStopPct      float64 `json:"intraday_stop_pct,omitempty"`      // 盤中固定停損 % (0=關; 嚴格以當日最低/最高價觸價結算)
	UseUSLead            bool    `json:"use_us_lead,omitempty"`            // 啟用美股清晨收盤領先訊號 (date < d_tw，僅用於日盤 08:45 開盤)
	USLeadBoost          float64 `json:"us_lead_boost,omitempty"`          // 美股強攻共鳴時於 08:45 順風加碼倍率 (如 0.35)
	USCrashCutPct        float64 `json:"us_crash_cut_pct,omitempty"`       // 美股昨夜加權跌幅超過此 % 時今早 08:45 強制撤防 (如 2.0)
}

// USLeadSignal 代表台指 08:45 開盤前已收盤（date < d_tw）之美股領先指標快照。
type USLeadSignal struct {
	RetWeighted float64 // 昨夜加權漲跌幅 (0.5*SOX + 0.3*NDX + 0.2*SPX)
	TrendScore  float64 // 三指數對 EMA20 / SMA50 之趨勢共鳴分數 ∈ [-1, +1]
	DnVol10     float64 // 美股近 10 日年化下行波動率
	Valid       bool
}

type usBarStats struct {
	date   string
	ret    float64
	trend  float64
	dnv10  float64
}

func computeUSBarStats(bars []Bar) []usBarStats {
	n := len(bars)
	if n == 0 {
		return nil
	}
	e20 := computeEMA(bars, 20)
	s50 := computeSMA(bars, 50)
	out := make([]usBarStats, n)
	rets := make([]float64, n)
	for i := 0; i < n; i++ {
		if i > 0 && bars[i-1].Close > 0 {
			rets[i] = bars[i].Close/bars[i-1].Close - 1.0
		}
		tr := 0.0
		if i >= 50 && s50[i] > 0 {
			if bars[i].Close > e20[i] && bars[i].Close > s50[i] {
				tr = 1.0
			} else if bars[i].Close > s50[i] || bars[i].Close > e20[i] {
				tr = 0.25
			} else if bars[i].Close < e20[i] && bars[i].Close < s50[i] {
				tr = -1.0
			} else {
				tr = -0.25
			}
		} else if i >= 20 && e20[i] > 0 {
			if bars[i].Close > e20[i] {
				tr = 0.5
			} else {
				tr = -0.5
			}
		}
		dv := 0.0
		if i >= 10 {
			sn2 := 0.0
			for j := i - 9; j <= i; j++ {
				if rets[j] < 0 {
					sn2 += rets[j] * rets[j]
				}
			}
			dv = math.Sqrt((sn2 / 10.0) * 252.0)
		}
		out[i] = usBarStats{
			date:  time.UnixMilli(bars[i].TimeMs).UTC().Format("2006-01-02"),
			ret:   rets[i],
			trend: tr,
			dnv10: dv,
		}
	}
	return out
}

// BuildUSLeadSeries 為台灣期貨日線逐日對齊「嚴格早於當日 (us_date < tw_date)」的最新已收盤美股領先訊號（零前視洩漏）。
func BuildUSLeadSeries(twBars []FuturesBar, soxBars, ndxBars, spxBars []Bar) []USLeadSignal {
	n := len(twBars)
	out := make([]USLeadSignal, n)
	if n == 0 {
		return out
	}
	soxSt := computeUSBarStats(soxBars)
	ndxSt := computeUSBarStats(ndxBars)
	spxSt := computeUSBarStats(spxBars)

	iSox, iNdx, iSpx := 0, 0, 0
	for i, tb := range twBars {
		dTw := time.UnixMilli(tb.TimeMs).UTC().Format("2006-01-02")
		for iSox < len(soxSt) && soxSt[iSox].date < dTw {
			iSox++
		}
		for iNdx < len(ndxSt) && ndxSt[iNdx].date < dTw {
			iNdx++
		}
		for iSpx < len(spxSt) && spxSt[iSpx].date < dTw {
			iSpx++
		}

		type srcItem struct {
			w  float64
			st usBarStats
		}
		var items []srcItem
		if iSox > 0 {
			items = append(items, srcItem{0.50, soxSt[iSox-1]})
		}
		if iNdx > 0 {
			items = append(items, srcItem{0.30, ndxSt[iNdx-1]})
		}
		if iSpx > 0 {
			items = append(items, srcItem{0.20, spxSt[iSpx-1]})
		}
		if len(items) == 0 {
			continue
		}
		wSum, rSum, tSum, dvSum := 0.0, 0.0, 0.0, 0.0
		for _, it := range items {
			wSum += it.w
			rSum += it.w * it.st.ret
			tSum += it.w * it.st.trend
			dvSum += it.w * it.st.dnv10
		}
		if wSum > 0 {
			out[i] = USLeadSignal{
				RetWeighted: rSum / wSum,
				TrendScore:  tSum / wSum,
				DnVol10:     dvSum / wSum,
				Valid:       true,
			}
		}
	}
	return out
}

// RunFuturesFromConviction 以任意嚴格因果訊號信念序列 conv[i] ∈ [-1, +1] 執行離散整數口數期貨回測。
// conv[i] 為 bar[i] 收盤時產生之訊號，於 bar[i+1] 開盤（或夜盤開盤）執行，嚴格無未來洩漏。
func RunFuturesFromConviction(
	bars []FuturesBar,
	spec FuturesContractSpec,
	conv []float64,
	sz FuturesSizingParams,
	warmup int,
	keepCurves bool,
) (FuturesBacktestResult, error) {
	return RunFuturesFromConvictionWithLead(bars, spec, conv, nil, sz, warmup, keepCurves)
}

// RunFuturesFromConvictionWithLead 同 RunFuturesFromConviction，另支援美股清晨收盤領先訊號與盤中真實移動停損（皆嚴格零前視）。
func RunFuturesFromConvictionWithLead(
	bars []FuturesBar,
	spec FuturesContractSpec,
	conv []float64,
	lead []USLeadSignal,
	sz FuturesSizingParams,
	warmup int,
	keepCurves bool,
) (FuturesBacktestResult, error) {
	n := len(bars)
	if n < 220 || len(conv) != n {
		return FuturesBacktestResult{}, fmt.Errorf("K線與訊號長度不符 (%d vs %d)", n, len(conv))
	}
	if warmup < 25 {
		warmup = 25
	}
	if warmup >= n-20 {
		return FuturesBacktestResult{}, fmt.Errorf("暖機長度過長")
	}

	volLB := maxInt(5, sz.VolLookback)
	dnLB := sz.DnVolBrakeLB
	rets := make([]float64, n)
	rvol := make([]float64, n)
	dnvol := make([]float64, n)
	atrSeries := make([]float64, n)
	const atrAlpha = 1.0 / 14.0
	for i := 0; i < n; i++ {
		if i > 0 && bars[i-1].Close > 0 {
			rets[i] = bars[i].Close/bars[i-1].Close - 1.0
		}
		// Strictly causal Wilder ATR(14) with RollGap adjustment
		tr := bars[i].High - bars[i].Low
		if i > 0 {
			pc := bars[i-1].Close
			if bars[i].Rolled && bars[i].RollGap != 0 {
				pc += bars[i].RollGap
			}
			dH := math.Abs(bars[i].High - pc)
			dL := math.Abs(bars[i].Low - pc)
			if dH > tr {
				tr = dH
			}
			if dL > tr {
				tr = dL
			}
			atrSeries[i] = atrAlpha*tr + (1.0-atrAlpha)*atrSeries[i-1]
		} else {
			atrSeries[0] = tr
		}
		if i >= volLB {
			s2 := 0.0
			for j := i - volLB + 1; j <= i; j++ {
				s2 += rets[j] * rets[j]
			}
			rvol[i] = math.Max(0.06, math.Sqrt((s2/float64(volLB))*252.0))
		} else {
			rvol[i] = 0.20
		}
		if dnLB > 0 && i >= dnLB {
			sn2 := 0.0
			for j := i - dnLB + 1; j <= i; j++ {
				if rets[j] < 0 {
					sn2 += rets[j] * rets[j]
				}
			}
			dnvol[i] = math.Max(0.05, math.Sqrt((sn2/float64(dnLB))*252.0))
		}
	}

	equity := spec.InitialCapital
	peakEq := equity
	peakTime := bars[warmup].TimeMs
	maxDD := 0.0
	maxUWDays := 0

	curN := 0
	prevClose := bars[warmup].Close
	entryEq := equity
	entryPrice := 0.0
	entryTime := int64(0)
	trailPeak := 0.0
	trailTrough := 0.0
	maxAbsN := 0
	peakTradeLev := 0.0
	holdBars := 0

	minMaintRatio := 999.0
	marginCallDays := 0
	blownUp := false
	totalCost := 0.0
	rollCount := 0
	sumLev := 0.0
	peakLev := 0.0
	levDays := 0

	var eqCurve []FuturesEquityPoint
	var trades []FuturesTradeRecord
	if keepCurves {
		eqCurve = make([]FuturesEquityPoint, 0, n-warmup)
	}
	yrStart := make(map[int]float64)
	yrEnd := make(map[int]float64)

	plannedDir := 0
	plannedTargetLev := 0.0
	mult := spec.Multiplier
	useAH := spec.ExecMode == FuturesExecAfterHoursOpen
	minConv := sz.MinConviction
	if minConv <= 0 {
		minConv = 0.05
	}

	for i := warmup; i < n; i++ {
		b := bars[i]
		execPx := b.Open
		if useAH && b.AHOpen > 0 {
			execPx = b.AHOpen
		}
		if execPx <= 0 {
			execPx = b.Close
		}

		// Step A: Overnight gap PnL on curN (subtract exact calendar-spread RollGap on roll days!)
		if b.Rolled && b.RollGap != 0 {
			prevClose += b.RollGap
			if curN != 0 {
				entryPrice += b.RollGap
				if trailPeak > 0 {
					trailPeak += b.RollGap
				}
				if trailTrough > 0 {
					trailTrough += b.RollGap
				}
			}
		}
		if curN != 0 {
			gapPnL := float64(curN) * mult * (execPx - prevClose)
			equity += gapPnL
			maintReq := math.Abs(float64(curN)) * mult * execPx * spec.MaintMarginRate
			if maintReq > 0 {
				mr := equity / maintReq
				if mr < minMaintRatio {
					minMaintRatio = mr
				}
				if mr < 1.0 {
					marginCallDays++
				}
			}
			if equity <= 0 {
				blownUp = true
				equity = 0
				curN = 0
				break
			}
		}

		// Pre-open causal US overnight lead adjustment (available ~05:00 TST before 08:45 TW open)
		effDir := plannedDir
		effLev := plannedTargetLev
		if sz.UseUSLead && !useAH && len(lead) == n && lead[i].Valid && effDir != 0 {
			ld := lead[i]
			cutPct := sz.USCrashCutPct
			if cutPct <= 0 {
				cutPct = 2.5
			}
			cutFrac := cutPct / 100.0
			if sz.DnVolBrakePct > 0 && ld.DnVol10 > 1.5*(sz.DnVolBrakePct/100.0) {
				usBrake := (1.5 * sz.DnVolBrakePct / 100.0) / ld.DnVol10
				if usBrake < effLev {
					effLev = usBrake
				}
			}
			if ld.RetWeighted <= -cutFrac {
				if effDir > 0 {
					if ld.TrendScore <= 0.0 {
						effDir = 0
						effLev = 0
					} else {
						effLev *= 0.45
					}
				} else if effDir < 0 && sz.USLeadBoost > 0 {
					effLev = math.Min(sz.MaxShortLev, effLev*(1.0+sz.USLeadBoost))
				}
			} else if ld.RetWeighted >= math.Max(0.010, cutFrac*0.6) && ld.TrendScore >= 0.30 {
				if effDir > 0 && sz.USLeadBoost > 0 {
					effLev = math.Min(sz.MaxLongLev, effLev*(1.0+sz.USLeadBoost))
				} else if effDir < 0 {
					effDir = 0
					effLev = 0
				}
			}
		}

		// Step B: Discrete integer target contracts
		targetN := 0
		if effDir != 0 && equity > 0 && effLev > 0 {
			refNotional := execPx * mult
			rawN := int(math.Floor((equity * effLev) / refNotional))
			maxMarginN := int(math.Floor((equity * (1.0 - spec.CashBufferRate)) / (refNotional * spec.InitialMarginRate)))
			if rawN > maxMarginN {
				rawN = maxMarginN
			}
			if sz.MaxContracts > 0 && rawN > sz.MaxContracts {
				rawN = sz.MaxContracts
			}
			if rawN < 0 {
				rawN = 0
			}
			targetN = effDir * rawN
		}
		if curN != 0 && targetN != 0 && ((curN > 0 && targetN > 0) || (curN < 0 && targetN < 0)) {
			diff := math.Abs(float64(targetN - curN))
			if diff/math.Max(1.0, math.Abs(float64(curN))) < sz.RebalDeadband {
				targetN = curN
			}
		}

		// Step C: Execute delta contracts
		dN := targetN - curN
		if dN != 0 {
			gapSize := math.Abs(execPx/prevClose - 1.0)
			slipMult := 1.0
			if gapSize >= 0.03 {
				slipMult = 2.0
			}
			cost := math.Abs(float64(dN)) * mult * execPx * (spec.TaxRate + spec.FeeSlipRate*slipMult)
			equity -= cost
			totalCost += cost

			if curN != 0 && (targetN == 0 || (curN > 0 && targetN < 0) || (curN < 0 && targetN > 0)) {
				retOnEq := 0.0
				if entryEq > 0 {
					retOnEq = (equity/entryEq - 1.0) * 100.0
				}
				sideStr := "long"
				if curN < 0 {
					sideStr = "short"
				}
				trades = append(trades, FuturesTradeRecord{
					Side:          sideStr,
					EntryTimeMs:   entryTime,
					ExitTimeMs:    b.TimeMs,
					EntryPrice:    entryPrice,
					ExitPrice:     execPx,
					MaxContracts:  maxAbsN,
					PeakLeverage:  round2(peakTradeLev),
					PnL:           round2(equity - entryEq),
					ReturnOnEqPct: round2(retOnEq),
					HoldBars:      holdBars,
					ExitReason:    "訊號平倉",
				})
				curN = 0
				holdBars = 0
				maxAbsN = 0
				peakTradeLev = 0
			}
			if curN == 0 && targetN != 0 {
				entryEq = equity
				entryPrice = execPx
				entryTime = b.TimeMs
				trailPeak = execPx
				trailTrough = execPx
				holdBars = 0
				maxAbsN = int(math.Abs(float64(targetN)))
				peakTradeLev = (float64(maxAbsN) * mult * execPx) / math.Max(1.0, equity)
			}
			curN = targetN
			if absN := int(math.Abs(float64(curN))); absN > maxAbsN {
				maxAbsN = absN
			}
		}

		if b.Rolled && curN != 0 {
			rollCost := math.Abs(float64(curN)) * mult * execPx * (spec.TaxRate*2.0 + spec.FeeSlipRate*1.5)
			equity -= rollCost
			totalCost += rollCost
			rollCount++
		}

		// Step D: Real Intraday Trailing Stop + Option B Worst-Case Margin Check
		dayMaintRatio := 999.0
		stoppedToday := false
		stoppedDir := 0
		atrPrev := 0.0
		if i > 0 {
			atrPrev = atrSeries[i-1]
		}
		if curN != 0 && (sz.IntradayTrailATRMult > 0 || sz.IntradayStopPct > 0) {
			stopPx := 0.0
			hasStop := false
			if curN > 0 {
				if sz.IntradayStopPct > 0 && entryPrice > 0 {
					s := entryPrice * (1.0 - sz.IntradayStopPct/100.0)
					if !hasStop || s > stopPx {
						stopPx, hasStop = s, true
					}
				}
				if sz.IntradayTrailATRMult > 0 && atrPrev > 0 && trailPeak > 0 {
					s := trailPeak - sz.IntradayTrailATRMult*atrPrev
					if !hasStop || s > stopPx {
						stopPx, hasStop = s, true
					}
				}
				worstLow := b.Low
				if useAH && b.AHLow > 0 && b.AHLow < worstLow {
					worstLow = b.AHLow
				}
				if hasStop && stopPx > 0 && worstLow <= stopPx {
					fill := stopPx
					if execPx < fill {
						fill = execPx
					}
					fillEq := equity + float64(curN)*mult*(fill-execPx)
					mReq := math.Abs(float64(curN)) * mult * fill * spec.MaintMarginRate
					if mReq > 0 {
						dayMaintRatio = fillEq / mReq
						if dayMaintRatio < minMaintRatio {
							minMaintRatio = dayMaintRatio
						}
						if dayMaintRatio < 1.0 {
							marginCallDays++
						}
					}
					if fillEq <= 0 {
						blownUp = true
						equity = 0
						curN = 0
						break
					}
					stopCost := math.Abs(float64(curN)) * mult * fill * (spec.TaxRate + spec.FeeSlipRate*1.5)
					equity = fillEq - stopCost
					totalCost += stopCost
					retOnEq := 0.0
					if entryEq > 0 {
						retOnEq = (equity/entryEq - 1.0) * 100.0
					}
					trades = append(trades, FuturesTradeRecord{
						Side: "long", EntryTimeMs: entryTime, ExitTimeMs: b.TimeMs,
						EntryPrice: entryPrice, ExitPrice: fill, MaxContracts: maxAbsN,
						PeakLeverage: round2(peakTradeLev), PnL: round2(equity - entryEq),
						ReturnOnEqPct: round2(retOnEq), HoldBars: holdBars + 1, ExitReason: "盤中移動停損",
					})
					curN, holdBars, maxAbsN, peakTradeLev = 0, 0, 0, 0
					trailPeak, trailTrough = 0, 0
					stoppedToday = true
					stoppedDir = 1
				}
			} else {
				if sz.IntradayStopPct > 0 && entryPrice > 0 {
					s := entryPrice * (1.0 + sz.IntradayStopPct/100.0)
					if !hasStop || s < stopPx {
						stopPx, hasStop = s, true
					}
				}
				if sz.IntradayTrailATRMult > 0 && atrPrev > 0 && trailTrough > 0 {
					s := trailTrough + sz.IntradayTrailATRMult*atrPrev
					if !hasStop || s < stopPx {
						stopPx, hasStop = s, true
					}
				}
				worstHigh := b.High
				if useAH && b.AHHigh > 0 && b.AHHigh > worstHigh {
					worstHigh = b.AHHigh
				}
				if hasStop && stopPx > 0 && worstHigh >= stopPx {
					fill := stopPx
					if execPx > fill {
						fill = execPx
					}
					fillEq := equity + float64(curN)*mult*(fill-execPx)
					mReq := math.Abs(float64(curN)) * mult * fill * spec.MaintMarginRate
					if mReq > 0 {
						dayMaintRatio = fillEq / mReq
						if dayMaintRatio < minMaintRatio {
							minMaintRatio = dayMaintRatio
						}
						if dayMaintRatio < 1.0 {
							marginCallDays++
						}
					}
					if fillEq <= 0 {
						blownUp = true
						equity = 0
						curN = 0
						break
					}
					stopCost := math.Abs(float64(curN)) * mult * fill * (spec.TaxRate + spec.FeeSlipRate*1.5)
					equity = fillEq - stopCost
					totalCost += stopCost
					retOnEq := 0.0
					if entryEq > 0 {
						retOnEq = (equity/entryEq - 1.0) * 100.0
					}
					trades = append(trades, FuturesTradeRecord{
						Side: "short", EntryTimeMs: entryTime, ExitTimeMs: b.TimeMs,
						EntryPrice: entryPrice, ExitPrice: fill, MaxContracts: maxAbsN,
						PeakLeverage: round2(peakTradeLev), PnL: round2(equity - entryEq),
						ReturnOnEqPct: round2(retOnEq), HoldBars: holdBars + 1, ExitReason: "盤中移動停損",
					})
					curN, holdBars, maxAbsN, peakTradeLev = 0, 0, 0, 0
					trailPeak, trailTrough = 0, 0
					stoppedToday = true
					stoppedDir = -1
				}
			}
		}
		if curN != 0 {
			worstPx := b.Low
			if curN < 0 {
				worstPx = b.High
			}
			if useAH && b.AHLow > 0 && b.AHHigh > 0 {
				if curN > 0 && b.AHLow < worstPx {
					worstPx = b.AHLow
				}
				if curN < 0 && b.AHHigh > worstPx {
					worstPx = b.AHHigh
				}
			}
			worstEq := equity + float64(curN)*mult*(worstPx-execPx)
			maintReq := math.Abs(float64(curN)) * mult * worstPx * spec.MaintMarginRate
			if maintReq > 0 {
				dayMaintRatio = worstEq / maintReq
				if dayMaintRatio < minMaintRatio {
					minMaintRatio = dayMaintRatio
				}
				if dayMaintRatio < 1.0 {
					marginCallDays++
				}
			}
			if worstEq <= 0 {
				blownUp = true
				equity = 0
				curN = 0
				break
			}
			equity += float64(curN) * mult * (b.Close - execPx)
			if equity <= 0 {
				blownUp = true
				equity = 0
				curN = 0
				break
			}
			// Update trailing extremes STRICTLY AFTER close so bar i High never leaks into bar i Low
			if curN > 0 {
				hi := b.High
				if useAH && b.AHHigh > hi {
					hi = b.AHHigh
				}
				if hi > trailPeak {
					trailPeak = hi
				}
			} else {
				lo := b.Low
				if useAH && b.AHLow > 0 && b.AHLow < lo {
					lo = b.AHLow
				}
				if lo > 0 && (trailTrough == 0 || lo < trailTrough) {
					trailTrough = lo
				}
			}
			holdBars++
		}

		floatLev := 0.0
		if curN != 0 && equity > 0 {
			floatLev = (math.Abs(float64(curN)) * mult * b.Close) / equity
			if floatLev > peakLev {
				peakLev = floatLev
			}
			if floatLev > peakTradeLev {
				peakTradeLev = floatLev
			}
		}
		sumLev += floatLev
		levDays++

		if equity >= peakEq {
			peakEq = equity
			peakTime = b.TimeMs
		} else {
			dd := (equity/peakEq - 1.0) * 100.0
			if dd < maxDD {
				maxDD = dd
			}
			dDays := int((b.TimeMs - peakTime) / (86400 * 1000))
			if dDays > maxUWDays {
				maxUWDays = dDays
			}
		}
		curDD := (equity/peakEq - 1.0) * 100.0
		yr := time.UnixMilli(b.TimeMs).UTC().Year()
		if _, ok := yrStart[yr]; !ok {
			yrStart[yr] = equity
		}
		yrEnd[yr] = equity

		if keepCurves {
			eqCurve = append(eqCurve, FuturesEquityPoint{
				TimeMs:        b.TimeMs,
				Equity:        round2(equity),
				Contracts:     curN,
				FloatLeverage: round2(floatLev),
				MaintRatio:    round2(math.Min(99.9, dayMaintRatio)),
				DrawdownPct:   round2(curDD),
			})
		}

		// Step E: End-of-day causal conviction -> next-day target floating leverage
		prevClose = b.Close
		cv := conv[i]
		if math.Abs(cv) < minConv {
			plannedDir = 0
			plannedTargetLev = 0
		} else {
			if cv > 0 {
				plannedDir = 1
			} else {
				plannedDir = -1
			}
			baseLev := (sz.TargetVolPct / 100.0) / math.Max(0.06, rvol[i])
			if sz.DnVolBrakeLB > 0 && sz.DnVolBrakePct > 0 && dnvol[i] > 0 {
				brakeLev := (sz.DnVolBrakePct / 100.0) / dnvol[i]
				if brakeLev < baseLev {
					baseLev = brakeLev
				}
			}
			if sz.PyramidMult > 0 && curN != 0 && ((curN > 0 && plannedDir > 0) || (curN < 0 && plannedDir < 0)) && entryEq > 0 {
				openProfitFrac := (equity - entryEq) / entryEq
				if openProfitFrac > 0 {
					baseLev += sz.PyramidMult * openProfitFrac
				}
			}
			// Scale smoothly by conviction magnitude |cv| ∈ (0, 1]
			baseLev *= math.Min(1.0, math.Abs(cv))
			// CPPI Drawdown Governor: smoothly throttle floating leverage as drawdown approaches DDGovFloorPct
			if sz.DDGovFloorPct > 5 && curDD < 0 {
				remFrac := math.Max(0.10, 1.0-(-curDD)/sz.DDGovFloorPct)
				powG := sz.DDGovPower
				if powG <= 0 {
					powG = 1.5
				}
				baseLev *= math.Pow(remFrac, powG)
			}
			if plannedDir < 0 {
				sScale := sz.ShortLevScale
				if sScale <= 0 {
					sScale = 0.6
				}
				baseLev *= sScale
				if baseLev > sz.MaxShortLev {
					baseLev = sz.MaxShortLev
				}
			} else {
				if baseLev > sz.MaxLongLev {
					baseLev = sz.MaxLongLev
				}
			}
			plannedTargetLev = baseLev
		}
		if stoppedToday && plannedDir == stoppedDir {
			plannedDir = 0
			plannedTargetLev = 0
		}
	}

	yrs := float64(bars[n-1].TimeMs-bars[warmup].TimeMs) / (365.25 * 86400 * 1000)
	totRet := (equity/spec.InitialCapital - 1.0) * 100.0
	cagr := -100.0
	if !blownUp && equity > 0 && yrs > 0.05 {
		cagr = (math.Pow(equity/spec.InitialCapital, 1.0/yrs) - 1.0) * 100.0
	}
	calmar := 0.0
	if maxDD < -0.1 {
		calmar = cagr / (-maxDD)
	}
	winTrades := 0
	for _, tr := range trades {
		if tr.PnL > 0 {
			winTrades++
		}
	}
	winRate := 0.0
	if len(trades) > 0 {
		winRate = float64(winTrades) / float64(len(trades)) * 100.0
	}
	yrRet := make(map[int]float64, len(yrStart))
	posY, totY := 0, 0
	for y, se := range yrStart {
		if ee, ok := yrEnd[y]; ok && se > 0 {
			r := (ee/se - 1.0) * 100.0
			yrRet[y] = round2(r)
			totY++
			if r > 0 {
				posY++
			}
		}
	}
	yrWinPct := 0.0
	if totY > 0 {
		yrWinPct = float64(posY) / float64(totY) * 100.0
	}
	avgLev := 0.0
	if levDays > 0 {
		avgLev = sumLev / float64(levDays)
	}
	if minMaintRatio > 900 {
		minMaintRatio = 99.9
	}

	return FuturesBacktestResult{
		Spec: spec,
		Summary: FuturesBacktestSummary{
			InitialCapital:      spec.InitialCapital,
			FinalEquity:         round2(equity),
			TotalReturnPct:      round2(totRet),
			AnnualizedReturnPct: round2(cagr),
			MaxDrawdownPct:      round2(maxDD),
			CalmarRatio:         round2(calmar),
			MaxUnderwaterMonths: round2(float64(maxUWDays) / 30.4375),
			YearlyWinRatePct:    round2(yrWinPct),
			TradeCount:          len(trades),
			WinRatePct:          round2(winRate),
			AvgFloatLev:         round2(avgLev),
			PeakFloatLev:        round2(peakLev),
			MinMaintRatio:       round2(minMaintRatio),
			MarginCallDays:      marginCallDays,
			BlownUp:             blownUp,
			TotalCostPaid:       round2(totalCost),
			RollCount:           rollCount,
		},
		Equity: eqCurve,
		Trades: trades,
		Yearly: yrRet,
	}, nil
}

// RunFuturesBacktest 執行嚴格因果、真實離散整數口數、盤中極值零追繳檢核的期貨回測。
func RunFuturesBacktest(bars []FuturesBar, spec FuturesContractSpec, p FuturesModelParams, keepCurves bool) (FuturesBacktestResult, error) {
	n := len(bars)
	if n < 220 {
		return FuturesBacktestResult{}, fmt.Errorf("K線筆數不足 (%d)", n)
	}
	if spec.Multiplier <= 0 || spec.InitialCapital <= 0 || spec.MaintMarginRate <= 0 {
		return FuturesBacktestResult{}, fmt.Errorf("期貨契約規格無效")
	}

	// 1. Precompute strictly causal indicators on day-session Close/High/Low
	fastEMA := make([]float64, n)
	midEMA := make([]float64, n)
	slowEMA := make([]float64, n)
	atr := make([]float64, n)
	rsi := make([]float64, n)
	rvol := make([]float64, n)
	dnvol := make([]float64, n)
	donHi := make([]float64, n)
	donLo := make([]float64, n)

	kFast := 2.0 / float64(maxInt(2, p.FastMA)+1)
	kMid := 2.0 / float64(maxInt(3, p.MidMA)+1)
	kSlow := 2.0 / float64(maxInt(5, p.SlowMA)+1)
	atrN := maxInt(5, p.ATRPeriod)
	rsiN := maxInt(5, p.RSIPeriod)
	volLB := maxInt(5, p.VolLookback)
	dnLB := p.DnVolBrakeLB

	rets := make([]float64, n)
	fastEMA[0], midEMA[0], slowEMA[0] = bars[0].Close, bars[0].Close, bars[0].Close
	avgG, avgL := 0.0, 0.0

	for i := 1; i < n; i++ {
		c := bars[i].Close
		pc := bars[i-1].Close
		if pc > 0 {
			rets[i] = c/pc - 1.0
		}
		fastEMA[i] = fastEMA[i-1] + kFast*(c-fastEMA[i-1])
		midEMA[i] = midEMA[i-1] + kMid*(c-midEMA[i-1])
		slowEMA[i] = slowEMA[i-1] + kSlow*(c-slowEMA[i-1])

		tr := math.Max(bars[i].High-bars[i].Low, math.Max(math.Abs(bars[i].High-pc), math.Abs(bars[i].Low-pc)))
		if i <= atrN {
			atr[i] = (atr[i-1]*float64(i-1) + tr) / float64(i)
		} else {
			atr[i] = (atr[i-1]*float64(atrN-1) + tr) / float64(atrN)
		}

		chg := c - pc
		g, l := 0.0, 0.0
		if chg > 0 {
			g = chg
		} else {
			l = -chg
		}
		if i <= rsiN {
			avgG += g / float64(rsiN)
			avgL += l / float64(rsiN)
		} else {
			avgG = (avgG*float64(rsiN-1) + g) / float64(rsiN)
			avgL = (avgL*float64(rsiN-1) + l) / float64(rsiN)
		}
		if avgL == 0 {
			rsi[i] = 100
		} else {
			rsi[i] = 100.0 - 100.0/(1.0+avgG/avgL)
		}

		if i >= volLB {
			s2 := 0.0
			for j := i - volLB + 1; j <= i; j++ {
				s2 += rets[j] * rets[j]
			}
			rvol[i] = math.Max(0.06, math.Sqrt((s2/float64(volLB))*252.0))
		} else {
			rvol[i] = 0.20
		}

		if dnLB > 0 && i >= dnLB {
			sn2 := 0.0
			for j := i - dnLB + 1; j <= i; j++ {
				if rets[j] < 0 {
					sn2 += rets[j] * rets[j]
				}
			}
			dnvol[i] = math.Max(0.05, math.Sqrt((sn2/float64(dnLB))*252.0))
		}

		if p.BreakoutLen > 0 && i >= p.BreakoutLen {
			hi, lo := bars[i-p.BreakoutLen].High, bars[i-p.BreakoutLen].Low
			for j := i - p.BreakoutLen + 1; j < i; j++ {
				if bars[j].High > hi {
					hi = bars[j].High
				}
				if bars[j].Low < lo {
					lo = bars[j].Low
				}
			}
			donHi[i] = hi
			donLo[i] = lo
		}
	}

	warmup := maxInt(p.SlowMA+5, maxInt(p.BreakoutLen+5, volLB+5))
	if warmup >= n-20 {
		return FuturesBacktestResult{}, fmt.Errorf("暖機長度過長")
	}

	// 2. Simulation state (Mark-to-Market + Discrete Integer Contracts + Intraday Option B Check)
	equity := spec.InitialCapital
	peakEq := equity
	peakTime := bars[warmup].TimeMs
	maxDD := 0.0
	maxUWDays := 0

	curN := 0 // signed integer contracts (+long, -short, 0 flat)
	prevClose := bars[warmup].Close
	entryEq := equity
	entryPrice := 0.0
	entryTime := int64(0)
	maxAbsN := 0
	peakTradeLev := 0.0
	holdBars := 0
	peakFavPrice := 0.0
	exitConfirmCnt := 0

	minMaintRatio := 999.0
	marginCallDays := 0
	blownUp := false
	totalCost := 0.0
	rollCount := 0
	sumLev := 0.0
	peakLev := 0.0
	levDays := 0

	var eqCurve []FuturesEquityPoint
	var trades []FuturesTradeRecord
	if keepCurves {
		eqCurve = make([]FuturesEquityPoint, 0, n-warmup)
	}
	yrStart := make(map[int]float64)
	yrEnd := make(map[int]float64)

	// Next-day planned order decided at close[i-1]
	plannedDir := 0
	plannedTargetLev := 0.0
	plannedExitReason := ""

	mult := spec.Multiplier
	useAH := spec.ExecMode == FuturesExecAfterHoursOpen

	for i := warmup; i < n; i++ {
		b := bars[i]
		// Determine execution price for orders decided at close[i-1]
		execPx := b.Open
		if useAH && b.AHOpen > 0 {
			execPx = b.AHOpen
		}
		if execPx <= 0 {
			execPx = b.Close
		}

		// Step A: Overnight gap PnL on existing position curN from prevClose -> execPx
		if curN != 0 {
			gapPnL := float64(curN) * mult * (execPx - prevClose)
			equity += gapPnL
			// Check Option B at execution gap open
			maintReq := math.Abs(float64(curN)) * mult * execPx * spec.MaintMarginRate
			if maintReq > 0 {
				mr := equity / maintReq
				if mr < minMaintRatio {
					minMaintRatio = mr
				}
				if mr < 1.0 {
					marginCallDays++
				}
			}
			if equity <= 0 {
				blownUp = true
				equity = 0
				curN = 0
				break
			}
		}

		// Step B: Compute discrete integer target contracts from plannedDir & plannedTargetLev
		targetN := 0
		if plannedDir != 0 && equity > 0 && plannedTargetLev > 0 {
			refNotional := execPx * mult
			rawN := int(math.Floor((equity * plannedTargetLev) / refNotional))
			maxMarginN := int(math.Floor((equity * (1.0 - spec.CashBufferRate)) / (refNotional * spec.InitialMarginRate)))
			if rawN > maxMarginN {
				rawN = maxMarginN
			}
			if rawN < 0 {
				rawN = 0
			}
			targetN = plannedDir * rawN
		}

		// Apply rebalance deadband when staying in same direction
		if curN != 0 && targetN != 0 && ((curN > 0 && targetN > 0) || (curN < 0 && targetN < 0)) {
			diff := math.Abs(float64(targetN - curN))
			if diff/math.Max(1.0, math.Abs(float64(curN))) < p.RebalDeadband {
				targetN = curN
			}
		}

		// Step C: Execute delta contracts & pay real TAIFEX friction (double slippage on >3% gap days)
		dN := targetN - curN
		if dN != 0 {
			gapSize := math.Abs(execPx/prevClose - 1.0)
			slipMult := 1.0
			if gapSize >= 0.03 {
				slipMult = 2.0
			}
			cost := math.Abs(float64(dN)) * mult * execPx * (spec.TaxRate + spec.FeeSlipRate*slipMult)
			equity -= cost
			totalCost += cost

			// Track trade open/close
			if curN != 0 && (targetN == 0 || (curN > 0 && targetN < 0) || (curN < 0 && targetN > 0)) {
				retOnEq := 0.0
				if entryEq > 0 {
					retOnEq = (equity/entryEq - 1.0) * 100.0
				}
				sideStr := "long"
				if curN < 0 {
					sideStr = "short"
				}
				reason := plannedExitReason
				if reason == "" {
					reason = "訊號平倉"
				}
				trades = append(trades, FuturesTradeRecord{
					Side:          sideStr,
					EntryTimeMs:   entryTime,
					ExitTimeMs:    b.TimeMs,
					EntryPrice:    entryPrice,
					ExitPrice:     execPx,
					MaxContracts:  maxAbsN,
					PeakLeverage:  round2(peakTradeLev),
					PnL:           round2(equity - entryEq),
					ReturnOnEqPct: round2(retOnEq),
					HoldBars:      holdBars,
					ExitReason:    reason,
				})
				curN = 0
				holdBars = 0
				maxAbsN = 0
				peakTradeLev = 0
			}

			if curN == 0 && targetN != 0 {
				entryEq = equity
				entryPrice = execPx
				entryTime = b.TimeMs
				peakFavPrice = execPx
				holdBars = 0
				maxAbsN = int(math.Abs(float64(targetN)))
				peakTradeLev = (float64(maxAbsN) * mult * execPx) / math.Max(1.0, equity)
			}
			curN = targetN
			if absN := int(math.Abs(float64(curN))); absN > maxAbsN {
				maxAbsN = absN
			}
		}

		// Contract roll cost if holding across monthly roll day
		if b.Rolled && curN != 0 {
			rollCost := math.Abs(float64(curN)) * mult * execPx * (spec.TaxRate*2.0 + spec.FeeSlipRate*1.5)
			equity -= rollCost
			totalCost += rollCost
			rollCount++
		}

		// Step D: Intraday Option B Worst-Case Margin Check (High/Low + AH High/Low when night-session mode!)
		dayMaintRatio := 999.0
		if curN != 0 {
			worstPx := b.Low
			if curN < 0 {
				worstPx = b.High
			}
			if useAH && b.AHLow > 0 && b.AHHigh > 0 {
				if curN > 0 && b.AHLow < worstPx {
					worstPx = b.AHLow
				}
				if curN < 0 && b.AHHigh > worstPx {
					worstPx = b.AHHigh
				}
			}
			worstEq := equity + float64(curN)*mult*(worstPx-execPx)
			maintReq := math.Abs(float64(curN)) * mult * worstPx * spec.MaintMarginRate
			if maintReq > 0 {
				dayMaintRatio = worstEq / maintReq
				if dayMaintRatio < minMaintRatio {
					minMaintRatio = dayMaintRatio
				}
				if dayMaintRatio < 1.0 {
					marginCallDays++
				}
			}
			if worstEq <= 0 {
				blownUp = true
				equity = 0
				curN = 0
				break
			}

			// Mark-to-market at day Close
			equity += float64(curN) * mult * (b.Close - execPx)
			if equity <= 0 {
				blownUp = true
				equity = 0
				curN = 0
				break
			}
			holdBars++
			if curN > 0 && b.High > peakFavPrice {
				peakFavPrice = b.High
			}
			if curN < 0 && b.Low < peakFavPrice {
				peakFavPrice = b.Low
			}
		}

		// Compute end-of-day floating leverage & drawdown
		floatLev := 0.0
		if curN != 0 && equity > 0 {
			floatLev = (math.Abs(float64(curN)) * mult * b.Close) / equity
			if floatLev > peakLev {
				peakLev = floatLev
			}
			if floatLev > peakTradeLev {
				peakTradeLev = floatLev
			}
		}
		sumLev += floatLev
		levDays++

		if equity >= peakEq {
			peakEq = equity
			peakTime = b.TimeMs
		} else {
			dd := (equity/peakEq - 1.0) * 100.0
			if dd < maxDD {
				maxDD = dd
			}
			dDays := int((b.TimeMs - peakTime) / (86400 * 1000))
			if dDays > maxUWDays {
				maxUWDays = dDays
			}
		}
		curDD := (equity/peakEq - 1.0) * 100.0
		yr := time.UnixMilli(b.TimeMs).UTC().Year()
		if _, ok := yrStart[yr]; !ok {
			yrStart[yr] = equity
		}
		yrEnd[yr] = equity

		if keepCurves {
			eqCurve = append(eqCurve, FuturesEquityPoint{
				TimeMs:        b.TimeMs,
				Equity:        round2(equity),
				Contracts:     curN,
				FloatLeverage: round2(floatLev),
				MaintRatio:    round2(math.Min(99.9, dayMaintRatio)),
				DrawdownPct:   round2(curDD),
			})
		}

		// Step E: Strictly causal end-of-day signal & target floating leverage for bar i+1
		prevClose = b.Close
		plannedExitReason = ""

		// 1. Trend & Breakout signal
		bullTrend := b.Close > slowEMA[i] && fastEMA[i] > midEMA[i] && rsi[i] >= p.RSILongMin
		bullBreak := p.BreakoutLen > 0 && donHi[i] > 0 && b.Close > donHi[i] && b.Close > slowEMA[i]
		bearTrend := p.AllowShort && b.Close < slowEMA[i] && fastEMA[i] < midEMA[i] && rsi[i] <= p.RSIShortMax
		bearBreak := p.AllowShort && p.BreakoutLen > 0 && donLo[i] > 0 && b.Close < donLo[i] && b.Close < slowEMA[i]

		nextDir := 0
		if curN > 0 {
			// Check ATR trailing stop or trend exit
			trailStop := peakFavPrice - p.TrailATRMult*atr[i]
			if p.TrailATRMult > 0 && b.Close < trailStop {
				nextDir = 0
				plannedExitReason = "ATR移動停損"
				exitConfirmCnt = 0
			} else if fastEMA[i] < midEMA[i] || b.Close < slowEMA[i] {
				exitConfirmCnt++
				if exitConfirmCnt >= maxInt(1, p.ExitConfirmDays) {
					nextDir = 0
					plannedExitReason = "趨勢轉弱出場"
					exitConfirmCnt = 0
				} else {
					nextDir = 1
				}
			} else {
				exitConfirmCnt = 0
				nextDir = 1
			}
			// Allow immediate flip to short if strong bear signal
			if nextDir == 0 && (bearTrend || bearBreak) {
				nextDir = -1
			}
		} else if curN < 0 {
			trailStop := peakFavPrice + p.TrailATRMult*atr[i]
			if p.TrailATRMult > 0 && b.Close > trailStop {
				nextDir = 0
				plannedExitReason = "空單ATR停損"
				exitConfirmCnt = 0
			} else if fastEMA[i] > midEMA[i] || b.Close > slowEMA[i] {
				exitConfirmCnt++
				if exitConfirmCnt >= maxInt(1, p.ExitConfirmDays) {
					nextDir = 0
					plannedExitReason = "空單趨勢反轉回補"
					exitConfirmCnt = 0
				} else {
					nextDir = -1
				}
			} else {
				exitConfirmCnt = 0
				nextDir = -1
			}
			if nextDir == 0 && (bullTrend || bullBreak) {
				nextDir = 1
			}
		} else {
			exitConfirmCnt = 0
			if bullTrend || bullBreak {
				nextDir = 1
			} else if bearTrend || bearBreak {
				nextDir = -1
			}
		}

		// 2. Dynamic Volatility-Targeted + Profit-Cushion Floating Leverage
		plannedDir = nextDir
		if nextDir != 0 {
			baseLev := (p.TargetVolPct / 100.0) / math.Max(0.06, rvol[i])
			// Short-term downside-vol fast brake (compresses leverage before crash gaps!)
			if p.DnVolBrakeLB > 0 && p.DnVolBrakePct > 0 && dnvol[i] > 0 {
				brakeLev := (p.DnVolBrakePct / 100.0) / dnvol[i]
				if brakeLev < baseLev {
					baseLev = brakeLev
				}
			}
			// Profit-cushion pyramiding ONLY when existing trade is already in profit
			if p.PyramidMult > 0 && curN != 0 && ((curN > 0 && nextDir > 0) || (curN < 0 && nextDir < 0)) && entryEq > 0 {
				openProfitFrac := (equity - entryEq) / entryEq
				if openProfitFrac > 0 {
					baseLev += p.PyramidMult * openProfitFrac
				}
			}
			if nextDir < 0 {
				sScale := p.ShortLevScale
				if sScale <= 0 {
					sScale = 0.6
				}
				baseLev *= sScale
				if baseLev > p.MaxShortLev {
					baseLev = p.MaxShortLev
				}
			} else {
				if baseLev > p.MaxLongLev {
					baseLev = p.MaxLongLev
				}
			}
			if baseLev < 0.5 {
				baseLev = 0.5
			}
			plannedTargetLev = baseLev
		} else {
			plannedTargetLev = 0
		}
	}

	// Summary stats
	yrs := float64(bars[n-1].TimeMs-bars[warmup].TimeMs) / (365.25 * 86400 * 1000)
	totRet := (equity/spec.InitialCapital - 1.0) * 100.0
	cagr := -100.0
	if !blownUp && equity > 0 && yrs > 0.05 {
		cagr = (math.Pow(equity/spec.InitialCapital, 1.0/yrs) - 1.0) * 100.0
	}
	calmar := 0.0
	if maxDD < -0.1 {
		calmar = cagr / (-maxDD)
	}
	winTrades := 0
	for _, tr := range trades {
		if tr.PnL > 0 {
			winTrades++
		}
	}
	winRate := 0.0
	if len(trades) > 0 {
		winRate = float64(winTrades) / float64(len(trades)) * 100.0
	}
	yrRet := make(map[int]float64, len(yrStart))
	posY, totY := 0, 0
	for y, se := range yrStart {
		if ee, ok := yrEnd[y]; ok && se > 0 {
			r := (ee/se - 1.0) * 100.0
			yrRet[y] = round2(r)
			totY++
			if r > 0 {
				posY++
			}
		}
	}
	yrWinPct := 0.0
	if totY > 0 {
		yrWinPct = float64(posY) / float64(totY) * 100.0
	}
	avgLev := 0.0
	if levDays > 0 {
		avgLev = sumLev / float64(levDays)
	}
	if minMaintRatio > 900 {
		minMaintRatio = 99.9
	}

	return FuturesBacktestResult{
		Spec:   spec,
		Params: p,
		Summary: FuturesBacktestSummary{
			InitialCapital:      spec.InitialCapital,
			FinalEquity:         round2(equity),
			TotalReturnPct:      round2(totRet),
			AnnualizedReturnPct: round2(cagr),
			MaxDrawdownPct:      round2(maxDD),
			CalmarRatio:         round2(calmar),
			MaxUnderwaterMonths: round2(float64(maxUWDays) / 30.4375),
			YearlyWinRatePct:    round2(yrWinPct),
			TradeCount:          len(trades),
			WinRatePct:          round2(winRate),
			AvgFloatLev:         round2(avgLev),
			PeakFloatLev:        round2(peakLev),
			MinMaintRatio:       round2(minMaintRatio),
			MarginCallDays:      marginCallDays,
			BlownUp:             blownUp,
			TotalCostPaid:       round2(totalCost),
			RollCount:           rollCount,
		},
		Equity: eqCurve,
		Trades: trades,
		Yearly: yrRet,
	}, nil
}

// FuturesBarsToStdBars builds strictly causal forward ratio-adjusted continuous bars for indicator calculation.
func FuturesBarsToStdBars(fb []FuturesBar) []Bar {
	n := len(fb)
	out := make([]Bar, n)
	cumRatio := 1.0
	for i := 0; i < n; i++ {
		if i > 0 && fb[i].Rolled && fb[i-1].Close > 0 && fb[i].RollGap != 0 {
			r := fb[i-1].Close / (fb[i-1].Close + fb[i].RollGap)
			if r > 0.5 && r < 1.5 {
				cumRatio *= r
			}
		}
		b := fb[i]
		out[i] = Bar{TimeMs: b.TimeMs, Open: b.Open * cumRatio, High: b.High * cumRatio, Low: b.Low * cumRatio, Close: b.Close * cumRatio}
	}
	return out
}

// ExtractFuturesConviction extracts strictly causal end-of-day conviction conv[i] ∈ [-1, +1] from RunBacktest.
// conv[i] uses ONLY NextTargetPos/NextTargetWeight decided at bar[i] close (never leaking bar[i+1] intraday stops!).
func ExtractFuturesConviction(fb []FuturesBar, p Params) ([]float64, []float64, int) {
	p1 := p
	p1.LongLeverage = 1.0
	p1.ShortLeverage = 1.0
	p1.AnnualDragPct = 0
	p1.DividendYieldPct = 0
	std := FuturesBarsToStdBars(fb)
	bt, err := RunBacktest(std, p1)
	if err != nil {
		return nil, nil, 0
	}
	n := len(fb)
	conv := make([]float64, n)
	dayRet := make([]float64, n)
	eqByMs := make(map[int64]EquityPoint, len(bt.Equity))
	for _, pt := range bt.Equity {
		eqByMs[pt.TimeMs] = pt
	}
	prevEq := 1.0
	for i, b := range fb {
		if pt, ok := eqByMs[b.TimeMs]; ok {
			w := math.Min(1.0, math.Abs(pt.NextTargetWeight))
			if w == 0 && pt.NextTargetPos != 0 {
				w = 1.0
			}
			if pt.NextTargetPos > 0 {
				conv[i] = w
			} else if pt.NextTargetPos < 0 {
				conv[i] = -w
			}
			if prevEq > 0 && pt.Equity > 0 {
				dayRet[i] = pt.Equity/prevEq - 1.0
			}
			if pt.Equity > 0 {
				prevEq = pt.Equity
			}
		}
	}
	return conv, dayRet, WarmupBars(p1)
}

// ExtractRSI2MRConviction produces a strictly causal Connors-style short-term RSI(n) dip-bounce conviction ∈ [0, +1].
func ExtractRSI2MRConviction(fb []FuturesBar, rsiLen int, entryRSI, exitRSI float64, trendMA int, maxHold int) []float64 {
	std := FuturesBarsToStdBars(fb)
	n := len(std)
	conv := make([]float64, n)
	if n < trendMA+20 {
		return conv
	}
	rsi := make([]float64, n)
	sma := make([]float64, n)
	avgG, avgL := 0.0, 0.0
	for i := 1; i < n; i++ {
		chg := std[i].Close - std[i-1].Close
		g, l := 0.0, 0.0
		if chg > 0 {
			g = chg
		} else {
			l = -chg
		}
		if i <= rsiLen {
			avgG += g / float64(rsiLen)
			avgL += l / float64(rsiLen)
		} else {
			avgG = (avgG*float64(rsiLen-1) + g) / float64(rsiLen)
			avgL = (avgL*float64(rsiLen-1) + l) / float64(rsiLen)
		}
		if avgL == 0 {
			rsi[i] = 100
		} else {
			rsi[i] = 100.0 - 100.0/(1.0+avgG/avgL)
		}
	}
	sumC := 0.0
	for i := 0; i < n; i++ {
		sumC += std[i].Close
		if i >= trendMA {
			sumC -= std[i-trendMA].Close
			sma[i] = sumC / float64(trendMA)
		} else if i == trendMA-1 {
			sma[i] = sumC / float64(trendMA)
		}
	}
	pos, hold := 0, 0
	startIdx := maxInt(trendMA, rsiLen+5)
	for i := 1; i < n; i++ {
		if pos == 1 {
			hold++
		}
		if i >= startIdx {
			if pos == 0 {
				above := trendMA <= 0 || std[i].Close > sma[i]
				if above && rsi[i] < entryRSI {
					pos = 1
					hold = 0
				}
			} else if rsi[i] > exitRSI || hold >= maxHold {
				pos = 0
				hold = 0
			}
		}
		if pos == 1 {
			conv[i] = 1.0
		}
	}
	return conv
}

// BlendFuturesConvictionsCausal blends multiple model conviction streams via strictly causal 1/dnVol^pow weighting.
func BlendFuturesConvictionsCausal(convs [][]float64, rets [][]float64, priors []float64, lb int, pow float64, eps float64) []float64 {
	mCnt := len(convs)
	if mCnt == 0 {
		return nil
	}
	n := len(convs[0])
	out := make([]float64, n)
	w := make([]float64, mCnt)
	for m := 0; m < mCnt; m++ {
		w[m] = 1.0 / float64(mCnt)
	}
	for i := 0; i < n; i++ {
		if i >= lb+5 && (i%5 == 0) {
			sumW := 0.0
			for m := 0; m < mCnt; m++ {
				sn2 := 0.0
				for j := i - lb; j < i; j++ {
					if rets[m][j] < 0 {
						sn2 += rets[m][j] * rets[m][j]
					}
				}
				dv := math.Sqrt((sn2/float64(lb))*252.0) + eps
				w[m] = priors[m] / math.Pow(dv, pow)
				sumW += w[m]
			}
			if sumW > 0 {
				for m := 0; m < mCnt; m++ {
					w[m] /= sumW
				}
			}
		}
		net := 0.0
		for m := 0; m < mCnt; m++ {
			net += w[m] * convs[m][i]
		}
		out[i] = net
	}
	return out
}
