package resonance

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

const (
	RebalanceNone      = "none"
	RebalanceMonthly   = "monthly"
	RebalanceQuarterly = "quarterly"
	RebalanceYearly    = "yearly"
	RebalanceMomentum  = "momentum" // monthly risk-adjusted momentum tilt (63d/126d Sharpe rank)
	RebalanceInvVol    = "inv_vol"  // monthly 60d inverse-volatility risk parity

	IdleCashModeCash                = "cash"                   // 閒置現金留現金 (0% 報酬)
	IdleCashModeSafeHavenTop1       = "safe_haven_top1"        // 閒置現金轉最強趨勢避險 (Top1 Close>SMA)
	IdleCashModeSafeHavenEW         = "safe_haven_ew"          // 閒置現金轉趨勢避險等權 (All Close>SMA)
	IdleCashModeSafeHavenTop2InvVol = "safe_haven_top2_invvol" // 閒置現金轉前二強 Sharpe 反波動配權 (Top2 InvVol + SHY 保底)

	ModelAllocSingle             = "single"                // 各標的單一固定模型
	ModelAllocInvDnVol           = "inv_dnvol"             // 單腿多模型反下行方差風險平價動態切換
	ModelAllocActiveDnVol        = "active_dnvol"          // 單腿活躍優先反下行波動切換
	ModelAllocGlobalInvDnVol       = "global_inv_dnvol"        // 全域多槽反下行波動調度（所有 標的×模型 同場競爭配權，含單槽上限）
	ModelAllocNormGlobalInvDnVol   = "norm_global_inv_dnvol"   // 資產波動正規化全域多槽反下行調度（以各標的自身252日下行波為基準，高波標的永不被稀釋）
	ModelAllocActiveGlobalInvDnVol = "active_global_inv_dnvol" // 活躍優先全域多槽調度（閒置模型不瓜分資金，多頭波段由進攻原料滿載，熊市自動切換 B2/避險）
	ModelAllocSortinoGlobal        = "sortino_global"          // 跨資產 Sortino 動能輪動調度（只配給正動能主升段槽位，依 正報酬^m / 下行波^p 動態集中重倉）
	ModelAllocMultiSleeve          = "multi_sleeve"            // 跨資產分層子組合引擎（多組獨立子策略/跨資產趨勢腿按風險預算合成，支援晚上市資產動態進場與頂層10d下行波縮放）
)

// PortfolioSleeveSpec 跨資產分層子組合的單一子策略規格（可以是多標的/多模型子組合，或單標的獨立趨勢腿）。
type PortfolioSleeveSpec struct {
	Label     string            `json:"label"`
	WeightPct float64           `json:"weight_pct"` // 目標權重（自動歸一化；晚上市子組合暖機前權重為0）
	Config    *PortfolioConfig  `json:"config,omitempty"`
	SingleLeg *PortfolioLegSpec `json:"single_leg,omitempty"`
}

type PortfolioModelPoolItem struct {
	Label       string  `json:"label"`
	PriorWeight float64 `json:"prior_weight,omitempty"` // default 1.0 (e.g. 2.0 for bull prior tilt)
	Params      Params  `json:"params"`
}

type PortfolioLegSpec struct {
	InstrumentID string  `json:"instrument_id"`
	VersionID    uint    `json:"version_id"`
	SymbolLabel  string  `json:"symbol_label"`
	Interval     string  `json:"interval"`
	WeightPct    float64 `json:"weight_pct"` // e.g. 25, 33.33; normalized automatically
	Params       Params  `json:"params"`
}

type PortfolioConfig struct {
	Legs                []PortfolioLegSpec       `json:"legs"`
	RebalanceMode       string                   `json:"rebalance_mode"`     // "none" | "monthly" | "quarterly" | "yearly" | "momentum" | "inv_vol"
	RebalanceFeeRate    float64                  `json:"rebalance_fee_rate"` // e.g. 0.0007 (US) or 0.0014 (TW)
	EvalStartMs         int64                    `json:"eval_start_ms,omitempty"`
	IdleCashMode        string                   `json:"idle_cash_mode,omitempty"`         // "" | "cash" | "safe_haven_top1" | "safe_haven_ew" | "safe_haven_top2_invvol"
	SafeHavenSymbols    []string                 `json:"safe_haven_symbols,omitempty"`     // e.g. ["GLD", "TLT", "UUP", "DBC"]
	SafeHavenCashSymbol string                   `json:"safe_haven_cash_symbol,omitempty"` // optional T-bill floor & hurdle, e.g. "SHY"
	SafeHavenTrendMA    int                      `json:"safe_haven_trend_ma,omitempty"`    // default 150 (Close > SMA(N); 0 = no trend filter)
	SafeHavenMomDays    int                      `json:"safe_haven_mom_days,omitempty"`    // default 63 (momentum/Sharpe lookback)
	ModelAllocMode      string                   `json:"model_alloc_mode,omitempty"`       // "" | "single" | "inv_dnvol"
	ModelPool           []PortfolioModelPoolItem `json:"model_pool,omitempty"`             // 2+ models when model_alloc_mode == "inv_dnvol"
	ModelAllocLookback  int                      `json:"model_alloc_lookback,omitempty"`   // default 30 trading days
	ModelAllocPower     float64                  `json:"model_alloc_power,omitempty"`      // default 2.0 (inverse downside variance)
	ModelAllocEvery     int                      `json:"model_alloc_every,omitempty"`      // default 5 trading days
	ModelAllocEps        float64                  `json:"model_alloc_eps,omitempty"`        // downside-vol floor, default 0.08
	ModelAllocMaxSlotW    float64                 `json:"model_alloc_max_slot_w,omitempty"` // per-slot cap in global_inv_dnvol (0.20..0.70, default 0.40)
	ModelAllocIdleScale   float64                 `json:"model_alloc_idle_scale,omitempty"` // idle-slot prior multiplier in active_global_inv_dnvol (0=exclude idle, 0.05..0.5=soft cushion)
	ModelAllocMomPower    float64                 `json:"model_alloc_mom_power,omitempty"`  // positive-return exponent in sortino_global (default 1.5)
	PortfolioTargetVolPct float64                 `json:"portfolio_target_vol_pct,omitempty"` // optional causal 20d portfolio vol target % (0 = off, e.g. 55)
	PortfolioMaxLev       float64                 `json:"portfolio_max_lev,omitempty"`        // max portfolio scale when vol target is on (1.0..1.5, default 1.35)
	DynamicOnboarding     bool                    `json:"dynamic_onboarding,omitempty"`       // allow late-listed legs (e.g. GLD/TLT/DBC/BTC) to join seamlessly after warmup without truncating early history
	UseLegLeverage        bool                    `json:"use_leg_leverage,omitempty"`         // per-leg LongLeverage/ShortLeverage/AnnualDragPct/DividendYieldPct override inside shared ModelPool
	Sleeves               []PortfolioSleeveSpec   `json:"sleeves,omitempty"`                  // sub-portfolios / independent cross-asset legs when model_alloc_mode == "multi_sleeve"
}

// PortfolioPrecomp 供參數搜尋重複使用的預算結果（因果引擎對相同 K 線結果恆定，可安全快取）。
type PortfolioPrecomp struct {
	PoolBT [][]BacktestResult // [leg][poolIdx]：模型池各模型的單標的回測
	LegBT  []BacktestResult   // [leg]：single 模式下 cfg.Legs[i].Params 的單標的回測
}

// alignTailBacktests 將多個以相同 K 線、不同暖機長度產生的回測對齊到共同尾段，避免索引錯位。
func alignTailBacktests(bts []BacktestResult) []BacktestResult {
	minLen := -1
	for _, b := range bts {
		if minLen < 0 || len(b.Equity) < minLen {
			minLen = len(b.Equity)
		}
	}
	out := make([]BacktestResult, len(bts))
	for i, b := range bts {
		if len(b.Equity) > minLen {
			b.Equity = b.Equity[len(b.Equity)-minLen:]
		}
		out[i] = b
	}
	return out
}

type PortfolioEquityPoint struct {
	TimeMs           int64   `json:"time_ms"`
	Equity           float64 `json:"equity"`
	BuyHoldEquity    float64 `json:"buy_hold_equity"`
	LevBuyHoldEquity float64 `json:"lev_buy_hold_equity,omitempty"`
	DrawdownPct      float64 `json:"drawdown_pct"`
	InvestedPct      float64 `json:"invested_pct"`
	SafeHavenPct     float64 `json:"safe_haven_pct,omitempty"`
	SafeHavenActive  string  `json:"safe_haven_active,omitempty"`
	Scale            float64 `json:"scale,omitempty"`
	Regime           string  `json:"regime,omitempty"`
}

// PortfolioTradeRecord 跨資產組合的單筆開平倉交易明細（由底層各標的／模型實算彙整）。
type PortfolioTradeRecord struct {
	Symbol      string  `json:"symbol"`
	ModelLabel  string  `json:"model_label"`
	SleeveLabel string  `json:"sleeve_label,omitempty"`
	Side        string  `json:"side"` // "long" | "short"
	Leverage    float64 `json:"leverage"`
	WeightPct   float64 `json:"weight_pct,omitempty"` // 進場當時佔組合實際資金部位（含縮放倍率，%）
	EntryTimeMs int64   `json:"entry_time_ms"`
	EntryPrice  float64 `json:"entry_price"`
	EntryReason string  `json:"entry_reason"`
	ExitTimeMs  int64   `json:"exit_time_ms"`
	ExitPrice   float64 `json:"exit_price"`
	ExitReason  string  `json:"exit_reason"`
	HoldBars    int     `json:"hold_bars"`
	ReturnPct   float64 `json:"return_pct"`
}

// PortfolioSymbolPoint 單一成分標的的日線行情點（供策略回測多商品行情連動圖使用）。
type PortfolioSymbolPoint struct {
	TimeMs int64   `json:"time_ms"`
	Open   float64 `json:"open"`
	High   float64 `json:"high"`
	Low    float64 `json:"low"`
	Close  float64 `json:"close"`
}

// PortfolioSymbolSeries 單一成分標的的完整行情序列。
type PortfolioSymbolSeries struct {
	Symbol   string                 `json:"symbol"`
	Label    string                 `json:"label"`
	Leverage float64                `json:"leverage"`
	Bars     []PortfolioSymbolPoint `json:"bars"`
}

// PortfolioAllocPoint 定期採樣的資金權重與縮放倍率時間點（供前端堆疊面積圖與倍率曲線繪製）。
type PortfolioAllocPoint struct {
	TimeMs        int64              `json:"time_ms"`
	Regime        string             `json:"regime"`
	Scale         float64            `json:"scale"`
	LongPct       float64            `json:"long_pct"`
	ShortPct      float64            `json:"short_pct"`
	SafeHavenPct  float64            `json:"safe_haven_pct"`
	CashPct       float64            `json:"cash_pct"`
	BucketWeights map[string]float64 `json:"bucket_weights,omitempty"`
}

// PortfolioRegimeEvent 市場狀態切換、緊急縮放煞車或跨資產動態進場事件。
type PortfolioRegimeEvent struct {
	TimeMs       int64    `json:"time_ms"`
	FromRegime   string   `json:"from_regime"`
	ToRegime     string   `json:"to_regime"`
	Scale        float64  `json:"scale"`
	InvestedPct  float64  `json:"invested_pct"`
	SafeHaven    string   `json:"safe_haven,omitempty"`
	SafeHavenPct float64  `json:"safe_haven_pct"`
	Reason       string   `json:"reason"`
	TopHoldings  []string `json:"top_holdings,omitempty"`
}

type PortfolioLegResult struct {
	SymbolLabel         string  `json:"symbol_label"`
	WeightPct           float64 `json:"weight_pct"`
	LongLeverage        float64 `json:"long_leverage"`
	TargetVolPct        float64 `json:"target_vol_pct"`
	TotalReturnPct      float64 `json:"total_return_pct"`
	AnnualizedReturnPct float64 `json:"annualized_return_pct"`
	MaxDrawdownPct      float64 `json:"max_drawdown_pct"`
	MaxUnderwaterBars   int     `json:"max_underwater_bars"`
	MaxUnderwaterDays   int     `json:"max_underwater_days"`
	CalmarRatio         float64 `json:"calmar_ratio"`
	WinRate             float64 `json:"win_rate"`
	TradeCount          int     `json:"trade_count"`
	BuyHoldReturnPct    float64 `json:"buy_hold_return_pct"`
	BuyHoldMaxDDPct     float64 `json:"buy_hold_max_drawdown_pct"`
}

type PortfolioSummary struct {
	TotalReturnPct          float64              `json:"total_return_pct"`
	AnnualizedReturnPct     float64              `json:"annualized_return_pct"`
	MaxDrawdownPct          float64              `json:"max_drawdown_pct"`
	MaxUnderwaterBars       int                  `json:"max_underwater_bars"`
	MaxUnderwaterDays       int                  `json:"max_underwater_days"`
	MaxUnderwaterStartMs    int64                `json:"max_underwater_start_ms,omitempty"`
	MaxUnderwaterEndMs      int64                `json:"max_underwater_end_ms,omitempty"`
	MaxUnderwaterOngoing    bool                 `json:"max_underwater_ongoing,omitempty"`
	CalmarRatio             float64              `json:"calmar_ratio"`
	BuyHoldReturnPct        float64              `json:"buy_hold_return_pct"`
	BuyHoldAnnualizedPct    float64              `json:"buy_hold_annualized_pct"`
	BuyHoldMaxDDPct         float64              `json:"buy_hold_max_drawdown_pct"`
	LevBuyHoldReturnPct     float64              `json:"lev_buy_hold_return_pct,omitempty"`
	LevBuyHoldAnnualizedPct float64              `json:"lev_buy_hold_annualized_pct,omitempty"`
	LevBuyHoldMaxDDPct      float64              `json:"lev_buy_hold_max_drawdown_pct,omitempty"`
	ExcessReturnPct         float64              `json:"excess_return_pct"`
	RebalanceCount          int                  `json:"rebalance_count"`
	WinYears                int                  `json:"win_years"`
	TotalYears              int                  `json:"total_years"`
	YearlyWinRatePct        float64              `json:"yearly_win_rate_pct"`
	WorstYearAlphaPct       float64              `json:"worst_year_alpha_pct"`
	SafeHavenAvgPct         float64              `json:"safe_haven_avg_pct,omitempty"`
	SafeHavenDaysPct        float64              `json:"safe_haven_days_pct,omitempty"`
	StartTimeMs             int64                `json:"start_time_ms"`
	EndTimeMs               int64                `json:"end_time_ms"`
	TradingDays             int                  `json:"trading_days"`
	Splits                  *PortfolioSplitStats `json:"splits,omitempty"` // 全區間／訓練集／測驗集三段績效（由服務層實算後附上）
}

type PortfolioYearlyStat struct {
	Year                int     `json:"year"`
	StrategyReturnPct   float64 `json:"strategy_return_pct"`
	BuyHoldReturnPct    float64 `json:"buy_hold_return_pct"`
	LevBuyHoldReturnPct float64 `json:"lev_buy_hold_return_pct,omitempty"`
	ExcessReturnPct     float64 `json:"excess_return_pct"`
}

type PortfolioBacktestResult struct {
	Config        PortfolioConfig         `json:"config"`
	Summary       PortfolioSummary        `json:"summary"`
	Legs          []PortfolioLegResult    `json:"legs"`
	Equity        []PortfolioEquityPoint  `json:"equity"`
	YearlyStats   []PortfolioYearlyStat   `json:"yearly_stats,omitempty"`
	Trades        []PortfolioTradeRecord  `json:"trades,omitempty"`
	AllocTimeline []PortfolioAllocPoint   `json:"alloc_timeline,omitempty"`
	RegimeEvents  []PortfolioRegimeEvent  `json:"regime_events,omitempty"`
	SymbolSeries  []PortfolioSymbolSeries `json:"symbol_series,omitempty"`
}

// RunPortfolioBacktest runs each leg independently using RunBacktest, aligns all legs
// on their common overlapping date range (forward-filling regional market holidays),
// and simulates an equal- or custom-weighted multi-asset portfolio with optional periodic rebalancing.
func RunPortfolioBacktest(legBars [][]Bar, cfg PortfolioConfig) (PortfolioBacktestResult, error) {
	return RunPortfolioBacktestWithSafeHavens(legBars, nil, cfg)
}

type safeHavenDayState struct {
	on     bool
	ret    float64 // Close[i]/Close[i-1] - 1
	retC2O float64 // Open[i]/Close[i-1] - 1 (overnight priorIdle)
	retO2C float64 // Close[i]/Open[i] - 1 (intraday openIdle)
	mom    float64
	sharpe float64
	hv20   float64
}

type safeHavenResolved struct {
	active  string
	ret     float64
	retC2O  float64
	retO2C  float64
	weights map[string]float64
}

func effectiveOpenWeightPct(pt EquityPoint) float64 {
	w := math.Abs(pt.OpenWeightPct)
	if w == 0 {
		w = math.Abs(pt.WeightPct)
		if w == 0 && pt.Position != 0 {
			w = 100.0
		}
	}
	return math.Min(100.0, w)
}

func lookupSafeHavenDayState(sym, d string, shSignals map[string]map[string]safeHavenDayState, cashSym string, cashSignals map[string]safeHavenDayState) (safeHavenDayState, bool) {
	if cashSym != "" && sym == cashSym && cashSignals != nil {
		st, ok := cashSignals[d]
		return st, ok
	}
	if sm, ok := shSignals[sym]; ok {
		st, ok2 := sm[d]
		return st, ok2
	}
	return safeHavenDayState{}, false
}

// calcSafeHavenSlotReturn computes exact open-rebalanced safe-haven return minus turnover fee:
//   - Held share min(priorW, openW): earns full close-to-close return (ret)
//   - Exited at open max(0, priorW - openW): earns overnight (retC2O) and pays shFeeRate
//   - Entered at open max(0, openW - priorW): earns intraday (retO2C) and pays shFeeRate
func calcSafeHavenSlotReturn(
	d string,
	priorIdle, openIdle float64,
	prevSH, curSH safeHavenResolved,
	shSignals map[string]map[string]safeHavenDayState,
	cashSym string,
	cashSignals map[string]safeHavenDayState,
	shFeeRate float64,
) float64 {
	if priorIdle < 0 {
		priorIdle = 0
	} else if priorIdle > 1 {
		priorIdle = 1
	}
	if openIdle < 0 {
		openIdle = 0
	} else if openIdle > 1 {
		openIdle = 1
	}
	if shFeeRate <= 0 {
		shFeeRate = 0.0005
	}
	if (priorIdle == 0 || len(prevSH.weights) == 0) && (openIdle == 0 || len(curSH.weights) == 0) {
		return 0
	}

	retSum := 0.0
	turn := 0.0
	for sym, cw := range curSH.weights {
		pw := prevSH.weights[sym]
		oldW := priorIdle * pw
		newW := openIdle * cw
		minW := math.Min(oldW, newW)
		exPrev := oldW - minW
		exCur := newW - minW
		st, ok := lookupSafeHavenDayState(sym, d, shSignals, cashSym, cashSignals)
		if ok {
			retSum += minW*st.ret + exPrev*st.retC2O + exCur*st.retO2C
		}
		turn += exPrev + exCur
	}
	for sym, pw := range prevSH.weights {
		if _, ok := curSH.weights[sym]; ok {
			continue
		}
		oldW := priorIdle * pw
		if oldW <= 0 {
			continue
		}
		st, ok := lookupSafeHavenDayState(sym, d, shSignals, cashSym, cashSignals)
		if ok {
			retSum += oldW * st.retC2O
		}
		turn += oldW
	}
	return retSum - turn*shFeeRate
}

func buildSafeHavenDailySignals(safeHavenBars map[string][]Bar, symbols []string, trendMA, momDays int) map[string]map[string]safeHavenDayState {
	out := make(map[string]map[string]safeHavenDayState, len(symbols))
	if len(safeHavenBars) == 0 || len(symbols) == 0 {
		return out
	}
	if momDays <= 0 {
		momDays = 63
	}
	for _, rawSym := range symbols {
		sym := strings.TrimSpace(rawSym)
		if sym == "" {
			continue
		}
		bars := safeHavenBars[sym]
		if len(bars) < 2 {
			continue
		}
		var ma []float64
		if trendMA > 0 {
			ma = computeSMA(bars, trendMA)
		}
		hv20 := computeRealizedVol(bars, 20)
		hvMom := computeRealizedVol(bars, momDays)
		m := make(map[string]safeHavenDayState, len(bars))
		for i := 1; i < len(bars); i++ {
			if bars[i-1].Close <= 0 || bars[i].Close <= 0 {
				continue
			}
			// Strictly causal: signal, momentum, Sharpe & vol for day i are computed solely from bar i-1 CLOSE.
			p := i - 1
			on := true
			if trendMA > 0 {
				on = (p >= trendMA-1) && ma[p] > 0 && bars[p].Close > ma[p]
			}
			mom := 0.0
			baseIdx := p - momDays
			if baseIdx < 0 {
				baseIdx = 0
			}
			if bars[baseIdx].Close > 0 {
				mom = bars[p].Close/bars[baseIdx].Close - 1.0
			}
			v20 := hv20[p]
			if v20 < 3.0 {
				v20 = 3.0
			}
			vM := hvMom[p]
			if vM < 3.0 {
				vM = 3.0
			}
			sh := mom / (vM / 100.0)
			ret := bars[i].Close/bars[p].Close - 1.0
			retC2O, retO2C := 0.0, ret
			if bars[i].Open > 0 {
				retC2O = bars[i].Open/bars[p].Close - 1.0
				retO2C = bars[i].Close/bars[i].Open - 1.0
			}
			d := time.UnixMilli(bars[i].TimeMs).UTC().Format("2006-01-02")
			m[d] = safeHavenDayState{on: on, ret: ret, retC2O: retC2O, retO2C: retO2C, mom: mom, sharpe: sh, hv20: v20}
		}
		out[sym] = m
	}
	return out
}

func resolveSafeHavenDayDetail(
	d string,
	idleMode string,
	symbols []string,
	cashSym string,
	shSignals map[string]map[string]safeHavenDayState,
	cashSignals map[string]safeHavenDayState,
) safeHavenResolved {
	out := safeHavenResolved{}
	hasCashFloor := cashSym != "" && cashSignals != nil
	cashMomHurdle := -1e18
	var cashSt safeHavenDayState
	hasCashDay := false
	if hasCashFloor {
		if cst, ok := cashSignals[d]; ok {
			cashMomHurdle = cst.mom
			cashSt = cst
			hasCashDay = true
		}
	}
	if idleMode == IdleCashModeSafeHavenTop2InvVol {
		type cand struct {
			sym    string
			sharpe float64
			invVol float64
			st     safeHavenDayState
		}
		cands := make([]cand, 0, len(symbols))
		for _, sym := range symbols {
			sym = strings.TrimSpace(sym)
			if sm, ok := shSignals[sym]; ok {
				if st, ok2 := sm[d]; ok2 && st.on && (!hasCashFloor || st.mom > cashMomHurdle) {
					cands = append(cands, cand{sym: sym, sharpe: st.sharpe, invVol: 1.0 / st.hv20, st: st})
				}
			}
		}
		if len(cands) > 0 {
			sort.Slice(cands, func(a, b int) bool { return cands[a].sharpe > cands[b].sharpe })
			if len(cands) > 2 {
				cands = cands[:2]
			}
			invSum := 0.0
			for _, c := range cands {
				invSum += c.invVol
			}
			names := make([]string, 0, len(cands))
			out.weights = make(map[string]float64, len(cands))
			for _, c := range cands {
				w := c.invVol / invSum
				out.ret += w * c.st.ret
				out.retC2O += w * c.st.retC2O
				out.retO2C += w * c.st.retO2C
				out.weights[c.sym] = w
				names = append(names, c.sym)
			}
			out.active = strings.Join(names, "+")
		} else if hasCashFloor {
			out.active = cashSym
			out.weights = map[string]float64{cashSym: 1.0}
			if hasCashDay {
				out.ret = cashSt.ret
				out.retC2O = cashSt.retC2O
				out.retO2C = cashSt.retO2C
			}
		}
	} else if idleMode == IdleCashModeSafeHavenTop1 {
		bestMom := -1e18
		bestSym := ""
		var bestSt safeHavenDayState
		for _, sym := range symbols {
			sym = strings.TrimSpace(sym)
			if sm, ok := shSignals[sym]; ok {
				if st, ok2 := sm[d]; ok2 && st.on && (!hasCashFloor || st.mom > cashMomHurdle) {
					if bestSym == "" || st.mom > bestMom {
						bestMom = st.mom
						bestSt = st
						bestSym = sym
					}
				}
			}
		}
		if bestSym != "" {
			out.active = bestSym
			out.ret = bestSt.ret
			out.retC2O = bestSt.retC2O
			out.retO2C = bestSt.retO2C
			out.weights = map[string]float64{bestSym: 1.0}
		} else if hasCashFloor {
			out.active = cashSym
			out.weights = map[string]float64{cashSym: 1.0}
			if hasCashDay {
				out.ret = cashSt.ret
				out.retC2O = cashSt.retC2O
				out.retO2C = cashSt.retO2C
			}
		}
	} else if idleMode == IdleCashModeSafeHavenEW {
		var sts []safeHavenDayState
		names := make([]string, 0, len(symbols))
		for _, sym := range symbols {
			sym = strings.TrimSpace(sym)
			if sm, ok := shSignals[sym]; ok {
				if st, ok2 := sm[d]; ok2 && st.on && (!hasCashFloor || st.mom > cashMomHurdle) {
					sts = append(sts, st)
					names = append(names, sym)
				}
			}
		}
		if len(sts) > 0 {
			w := 1.0 / float64(len(sts))
			out.weights = make(map[string]float64, len(sts))
			for idx, st := range sts {
				out.ret += w * st.ret
				out.retC2O += w * st.retC2O
				out.retO2C += w * st.retO2C
				out.weights[names[idx]] = w
			}
			out.active = strings.Join(names, "+")
		} else if hasCashFloor {
			out.active = cashSym
			out.weights = map[string]float64{cashSym: 1.0}
			if hasCashDay {
				out.ret = cashSt.ret
				out.retC2O = cashSt.retC2O
				out.retO2C = cashSt.retO2C
			}
		}
	}
	return out
}

func resolveSafeHavenDay(
	d string,
	idleMode string,
	symbols []string,
	cashSym string,
	shSignals map[string]map[string]safeHavenDayState,
	cashSignals map[string]safeHavenDayState,
) (float64, string) {
	res := resolveSafeHavenDayDetail(d, idleMode, symbols, cashSym, shSignals, cashSignals)
	return res.ret, res.active
}

// synthesizeInvDnVolLegBacktest runs each model in cfg.ModelPool on a single asset's bars
// and dynamically allocates across them using strictly-causal rolling Model Inverse-Downside-Vol Risk Parity:
//
//	w_m ~ prior_m / (dnVol_m + 0.08)^power (rebalanced every ModelAllocEvery trading days).
//
// Idle cash inside each model optionally earns the safe-haven basket return (strictly causal).
func synthesizeInvDnVolLegBacktest(
	bars []Bar,
	cfg PortfolioConfig,
	useSafeHaven bool,
	shSignals map[string]map[string]safeHavenDayState,
	cashSignals map[string]safeHavenDayState,
	pre []BacktestResult,
) (BacktestResult, error) {
	mCnt := len(cfg.ModelPool)
	subBTs := make([]BacktestResult, mCnt)
	for m := 0; m < mCnt; m++ {
		if len(pre) == mCnt && len(pre[m].Equity) > 0 {
			subBTs[m] = pre[m]
			continue
		}
		bt, err := RunBacktest(bars, cfg.ModelPool[m].Params)
		if err != nil {
			return BacktestResult{}, fmt.Errorf("模型池 %s 回測失敗: %w", cfg.ModelPool[m].Label, err)
		}
		subBTs[m] = bt
	}
	subBTs = alignTailBacktests(subBTs)
	n := len(subBTs[0].Equity)
	if n < 2 {
		return BacktestResult{}, fmt.Errorf("模型池淨值點數不足")
	}

	lookback := cfg.ModelAllocLookback
	if lookback <= 0 {
		lookback = 30
	}
	power := cfg.ModelAllocPower
	if power <= 0 {
		power = 2.0
	}
	rebalEvery := cfg.ModelAllocEvery
	if rebalEvery <= 0 {
		rebalEvery = 5
	}
	feeRate := cfg.RebalanceFeeRate
	if feeRate < 0 {
		feeRate = 0
	}
	priors := make([]float64, mCnt)
	for m := 0; m < mCnt; m++ {
		pr := cfg.ModelPool[m].PriorWeight
		if pr <= 0 {
			pr = 1.0
		}
		priors[m] = pr
	}

	eps := cfg.ModelAllocEps
	if eps <= 0 {
		eps = 0.08
	}
	hist := make([][]float64, mCnt)
	for m := 0; m < mCnt; m++ {
		hist[m] = make([]float64, 0, n)
	}
	curW := make([]float64, mCnt)
	for m := 0; m < mCnt; m++ {
		curW[m] = 1.0 / float64(mCnt)
	}

	curve := make([]EquityPoint, n)
	eq := 1.0
	peak := 1.0
	maxDD := 0.0
	idleMode := strings.TrimSpace(cfg.IdleCashMode)
	cashSym := strings.TrimSpace(cfg.SafeHavenCashSymbol)

	curve[0] = EquityPoint{
		TimeMs:           subBTs[0].Equity[0].TimeMs,
		Equity:           1.0,
		BuyHoldEquity:    subBTs[0].Equity[0].BuyHoldEquity,
		LevBuyHoldEquity: subBTs[0].Equity[0].LevBuyHoldEquity,
		Position:         0,
		DrawdownPct:      0,
		WeightPct:        0,
	}

	activeOnly := strings.TrimSpace(cfg.ModelAllocMode) == ModelAllocActiveDnVol
	prevEffW := make([]float64, mCnt)
	copy(prevEffW, curW)
	var prevSH safeHavenResolved
	for i := 1; i < n; i++ {
		pt0 := subBTs[0].Equity[i]
		d := time.UnixMilli(pt0.TimeMs).UTC().Format("2006-01-02")
		var curSH safeHavenResolved
		if useSafeHaven {
			curSH = resolveSafeHavenDayDetail(d, idleMode, cfg.SafeHavenSymbols, cashSym, shSignals, cashSignals)
		}

		// Rebalance base model weights every rebalEvery days using strictly causal returns up to i-1
		turnFee := 0.0
		if (i-1)%rebalEvery == 0 && len(hist[0]) >= 10 {
			newW := make([]float64, mCnt)
			sw := 0.0
			for m := 0; m < mCnt; m++ {
				arr := hist[m]
				start := len(arr) - lookback
				if start < 0 {
					start = 0
				}
				win := arr[start:]
				sumNeg2 := 0.0
				for _, r := range win {
					if r < 0 {
						sumNeg2 += r * r
					}
				}
				dv := math.Sqrt((sumNeg2/float64(len(win)))*252.0) + eps
				newW[m] = priors[m] / math.Pow(dv, power)
				sw += newW[m]
			}
			if sw > 0 {
				turn := 0.0
				for m := 0; m < mCnt; m++ {
					newW[m] /= sw
					turn += math.Abs(newW[m] - curW[m])
				}
				if !activeOnly {
					turnFee = (turn * 0.5) * feeRate
				}
				curW = newW
			}
		}

		// Effective weights for day i: in active_dnvol mode, only models with an active causal position
		// (entering day i from bar i-1) compete for capital; flat models release their share to active ones.
		effW := curW
		if activeOnly {
			actSum := 0.0
			for m := 0; m < mCnt; m++ {
				prevPt := subBTs[m].Equity[i-1]
				if prevPt.Position != 0 || math.Abs(prevPt.WeightPct) > 0.01 {
					actSum += curW[m]
				}
			}
			if actSum > 0 {
				effW = make([]float64, mCnt)
				for m := 0; m < mCnt; m++ {
					prevPt := subBTs[m].Equity[i-1]
					if prevPt.Position != 0 || math.Abs(prevPt.WeightPct) > 0.01 {
						effW[m] = curW[m] / actSum
					}
				}
			}
			turn := 0.0
			for m := 0; m < mCnt; m++ {
				turn += math.Abs(effW[m] - prevEffW[m])
			}
			turnFee = (turn * 0.5) * feeRate
			copy(prevEffW, effW)
		}

		dayRet := 0.0
		effStockWt := 0.0
		effOpenWt := 0.0
		for m := 0; m < mCnt; m++ {
			prevPt := subBTs[m].Equity[i-1]
			curPt := subBTs[m].Equity[i]
			sr := 0.0
			if prevPt.Equity > 0 {
				sr = curPt.Equity/prevPt.Equity - 1.0
			}
			priorW := math.Abs(prevPt.WeightPct)
			if priorW == 0 && prevPt.Position != 0 {
				priorW = 100.0
			}
			openW := effectiveOpenWeightPct(curPt)
			priorIdle := 1.0 - math.Min(100.0, priorW)/100.0
			openIdle := 1.0 - math.Min(100.0, openW)/100.0
			totMRet := sr
			if useSafeHaven && (curSH.active != "" || prevSH.active != "") {
				totMRet += calcSafeHavenSlotReturn(d, priorIdle, openIdle, prevSH, curSH, shSignals, cashSym, cashSignals, feeRate)
			}
			hist[m] = append(hist[m], totMRet)
			dayRet += effW[m] * totMRet
			cw := math.Abs(curPt.WeightPct)
			if cw == 0 && curPt.Position != 0 {
				cw = 100.0
			}
			effStockWt += effW[m] * cw
			effOpenWt += effW[m] * openW
		}
		if useSafeHaven {
			prevSH = curSH
		}

		eq *= math.Max(0.0001, 1.0+dayRet-turnFee)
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
		pos := 0
		if effStockWt > 1.0 {
			pos = 1
		}
		curve[i] = EquityPoint{
			TimeMs:           pt0.TimeMs,
			Equity:           round4(eq),
			BuyHoldEquity:    pt0.BuyHoldEquity,
			LevBuyHoldEquity: pt0.LevBuyHoldEquity,
			Position:         pos,
			DrawdownPct:      round2(dd),
			WeightPct:        round2(effStockWt),
			OpenWeightPct:    effOpenWt,
		}
	}

	years := float64(curve[n-1].TimeMs-curve[0].TimeMs) / (365.25 * 24 * 3600 * 1000)
	annPct := 0.0
	if years > 0.05 && eq > 0 {
		annPct = (math.Pow(eq, 1.0/years) - 1.0) * 100.0
	}
	calmar := 0.0
	if absDD := math.Abs(maxDD); absDD >= 0.01 {
		calmar = annPct / absDD
	}
	res := BacktestResult{
		Summary: Summary{
			TotalReturnPct:      round2((eq - 1.0) * 100.0),
			AnnualizedReturnPct: round2(annPct),
			MaxDrawdownPct:      round2(maxDD),
			CalmarRatio:         round2(calmar),
			BuyHoldReturnPct:    subBTs[0].Summary.BuyHoldReturnPct,
			BuyHoldMaxDDPct:     subBTs[0].Summary.BuyHoldMaxDDPct,
		},
		Equity: curve,
	}
	populateSummaryUnderwater(&res.Summary, curve)
	return res, nil
}

// RunPortfolioBacktestWithSafeHavens extends RunPortfolioBacktest with optional strictly-causal
// idle-cash deployment into 1x trend-filtered safe-haven assets (e.g., GLD / TLT above SMA150)
// and optional multi-model Inverse-Downside-Vol Risk Parity switching.
func RunPortfolioBacktestWithSafeHavens(legBars [][]Bar, safeHavenBars map[string][]Bar, cfg PortfolioConfig) (PortfolioBacktestResult, error) {
	return RunPortfolioBacktestPre(legBars, safeHavenBars, cfg, nil)
}

// RunPortfolioBacktestPre 與 RunPortfolioBacktestWithSafeHavens 相同，但可帶入預算好的單模型回測（搜尋加速用）。
func RunPortfolioBacktestPre(legBars [][]Bar, safeHavenBars map[string][]Bar, cfg PortfolioConfig, pre *PortfolioPrecomp) (PortfolioBacktestResult, error) {
	am := strings.TrimSpace(cfg.ModelAllocMode)
	if am == ModelAllocMultiSleeve && len(cfg.Sleeves) >= 2 {
		return runMultiSleevePortfolio(legBars, safeHavenBars, cfg)
	}
	if (am == ModelAllocGlobalInvDnVol || am == ModelAllocNormGlobalInvDnVol || am == ModelAllocActiveGlobalInvDnVol || am == ModelAllocSortinoGlobal) && len(cfg.ModelPool) >= 2 {
		return runGlobalInvDnVolPortfolio(legBars, safeHavenBars, cfg, pre)
	}
	nLegs := len(cfg.Legs)
	if nLegs == 0 || len(legBars) != nLegs {
		return PortfolioBacktestResult{}, fmt.Errorf("組合標的數量與行情資料不符")
	}
	mode := cfg.RebalanceMode
	switch mode {
	case "", RebalanceNone, RebalanceMonthly, RebalanceQuarterly, RebalanceYearly, RebalanceMomentum, RebalanceInvVol:
		if mode == "" {
			mode = RebalanceQuarterly
		}
	default:
		return PortfolioBacktestResult{}, fmt.Errorf("不支援的再平衡週期: %s", mode)
	}
	cfg.RebalanceMode = mode
	if cfg.RebalanceFeeRate < 0 {
		cfg.RebalanceFeeRate = 0
	}

	// Normalize leg weights
	weights := make([]float64, nLegs)
	wSum := 0.0
	for i, l := range cfg.Legs {
		w := l.WeightPct
		if w <= 0 {
			w = 100.0 / float64(nLegs)
		}
		weights[i] = w
		wSum += w
	}
	for i := range weights {
		weights[i] /= wSum
		cfg.Legs[i].WeightPct = round2(weights[i] * 100.0)
	}

	// Precompute safe-haven signals up front so multi-model inv_dnvol pool can include idle safe-haven returns causally
	idleMode := strings.TrimSpace(cfg.IdleCashMode)
	cashSym := strings.TrimSpace(cfg.SafeHavenCashSymbol)
	useSafeHaven := (idleMode == IdleCashModeSafeHavenTop1 || idleMode == IdleCashModeSafeHavenEW || idleMode == IdleCashModeSafeHavenTop2InvVol) && len(safeHavenBars) > 0 && (len(cfg.SafeHavenSymbols) > 0 || cashSym != "")
	var shSignals map[string]map[string]safeHavenDayState
	var cashSignals map[string]safeHavenDayState
	if useSafeHaven {
		trendMA := cfg.SafeHavenTrendMA
		if trendMA < 0 {
			trendMA = 0
		} else if trendMA == 0 {
			trendMA = 150
		}
		momDays := cfg.SafeHavenMomDays
		if momDays <= 0 {
			momDays = 63
		}
		shSignals = buildSafeHavenDailySignals(safeHavenBars, cfg.SafeHavenSymbols, trendMA, momDays)
		if cashSym != "" {
			if cm := buildSafeHavenDailySignals(safeHavenBars, []string{cashSym}, 0, momDays); cm != nil {
				cashSignals = cm[cashSym]
			}
		}
	}

	allocMode := strings.TrimSpace(cfg.ModelAllocMode)
	multiModelActive := (allocMode == ModelAllocInvDnVol || allocMode == ModelAllocActiveDnVol) && len(cfg.ModelPool) >= 2

	// Run individual leg backtests
	legBT := make([]BacktestResult, nLegs)
	minCommonMs := int64(0)
	maxCommonMs := int64(0)
	for i := 0; i < nLegs; i++ {
		var (
			bt  BacktestResult
			err error
		)
		if multiModelActive {
			var preLeg []BacktestResult
			if pre != nil && i < len(pre.PoolBT) {
				preLeg = pre.PoolBT[i]
			}
			bt, err = synthesizeInvDnVolLegBacktest(legBars[i], cfg, useSafeHaven, shSignals, cashSignals, preLeg)
		} else if pre != nil && i < len(pre.LegBT) && len(pre.LegBT[i].Equity) > 0 {
			bt = pre.LegBT[i]
		} else {
			bt, err = RunBacktest(legBars[i], cfg.Legs[i].Params)
		}
		if err != nil {
			return PortfolioBacktestResult{}, fmt.Errorf("標的 %s 回測失敗: %w", cfg.Legs[i].SymbolLabel, err)
		}
		if len(bt.Equity) < 2 {
			return PortfolioBacktestResult{}, fmt.Errorf("標的 %s 淨值點數不足", cfg.Legs[i].SymbolLabel)
		}
		legBT[i] = bt
		sMs := bt.Equity[0].TimeMs
		eMs := bt.Equity[len(bt.Equity)-1].TimeMs
		if i == 0 || sMs > minCommonMs {
			minCommonMs = sMs
		}
		if i == 0 || eMs < maxCommonMs {
			maxCommonMs = eMs
		}
	}
	if maxCommonMs <= minCommonMs {
		return PortfolioBacktestResult{}, fmt.Errorf("各標的之間沒有重疊的交易日期區間")
	}

	// Build union calendar of dates within [minCommonMs, maxCommonMs]
	dayTime := make(map[string]int64, 4096)
	eqMaps := make([]map[string]float64, nLegs)
	bhMaps := make([]map[string]float64, nLegs)
	lbhMaps := make([]map[string]float64, nLegs)
	wtMaps := make([]map[string]float64, nLegs)
	openWtMaps := make([]map[string]float64, nLegs)
	for k := 0; k < nLegs; k++ {
		eqMaps[k] = make(map[string]float64, len(legBT[k].Equity))
		bhMaps[k] = make(map[string]float64, len(legBT[k].Equity))
		lbhMaps[k] = make(map[string]float64, len(legBT[k].Equity))
		wtMaps[k] = make(map[string]float64, len(legBT[k].Equity))
		openWtMaps[k] = make(map[string]float64, len(legBT[k].Equity))
		for _, pt := range legBT[k].Equity {
			if pt.TimeMs < minCommonMs || pt.TimeMs > maxCommonMs {
				continue
			}
			d := time.UnixMilli(pt.TimeMs).UTC().Format("2006-01-02")
			eqMaps[k][d] = pt.Equity
			bhMaps[k][d] = pt.BuyHoldEquity
			if pt.LevBuyHoldEquity > 0 {
				lbhMaps[k][d] = pt.LevBuyHoldEquity
			} else {
				lbhMaps[k][d] = pt.BuyHoldEquity
			}
			wPct := pt.WeightPct
			if wPct == 0 && pt.Position != 0 {
				wPct = 100.0
			}
			wtMaps[k][d] = wPct
			openWtMaps[k][d] = effectiveOpenWeightPct(pt)
			if prev, ok := dayTime[d]; !ok || pt.TimeMs > prev {
				dayTime[d] = pt.TimeMs
			}
		}
	}
	days := make([]string, 0, len(dayTime))
	for d := range dayTime {
		days = append(days, d)
	}
	sort.Strings(days)
	if len(days) < 2 {
		return PortfolioBacktestResult{}, fmt.Errorf("重疊交易日不足（僅 %d 日）", len(days))
	}

	periodKey := func(d string) string {
		switch mode {
		case RebalanceMonthly, RebalanceMomentum, RebalanceInvVol:
			return d[:7]
		case RebalanceQuarterly:
			m := d[5:7]
			q := "Q1"
			if m >= "04" && m <= "06" {
				q = "Q2"
			} else if m >= "07" && m <= "09" {
				q = "Q3"
			} else if m >= "10" {
				q = "Q4"
			}
			return d[:4] + q
		case RebalanceYearly:
			return d[:4]
		default:
			return ""
		}
	}

	// Precompute aligned forward-filled underlying B&H series for dynamic momentum / inv-vol weighting
	bhHistory := make([][]float64, nLegs)
	for k := 0; k < nLegs; k++ {
		bhHistory[k] = make([]float64, len(days))
		lastB := 1.0
		for i, d := range days {
			if v, ok := bhMaps[k][d]; ok && v > 0 {
				lastB = v
			}
			bhHistory[k][i] = lastB
		}
	}

	computeDynamicWeights := func(i int) []float64 {
		w := make([]float64, nLegs)
		copy(w, weights)
		if nLegs < 2 || i < 126 {
			return w
		}
		vols := make([]float64, nLegs)
		moms := make([]float64, nLegs)
		for k := 0; k < nLegs; k++ {
			sv := 0.0
			for j := i - 59; j <= i; j++ {
				if bhHistory[k][j-1] > 0 {
					dr := bhHistory[k][j]/bhHistory[k][j-1] - 1.0
					sv += dr * dr
				}
			}
			vols[k] = math.Sqrt(sv/60.0) + 1e-4
			if bhHistory[k][i-63] > 0 && bhHistory[k][i-126] > 0 {
				r63 := bhHistory[k][i]/bhHistory[k][i-63] - 1.0
				r126 := bhHistory[k][i]/bhHistory[k][i-126] - 1.0
				moms[k] = 0.5*r63 + 0.5*r126
			}
		}
		if mode == RebalanceInvVol {
			sum := 0.0
			for k := 0; k < nLegs; k++ {
				w[k] = 1.0 / vols[k]
				sum += w[k]
			}
			for k := range w {
				w[k] /= sum
			}
			return w
		}
		if mode == RebalanceMomentum {
			type ranked struct {
				idx int
				val float64
			}
			arr := make([]ranked, nLegs)
			for k := 0; k < nLegs; k++ {
				arr[k] = ranked{idx: k, val: moms[k] / vols[k]}
			}
			sort.Slice(arr, func(a, b int) bool { return arr[a].val > arr[b].val })
			// Linear rank tilt: strongest gets highest share, weakest still keeps a small diversification floor
			sum := 0.0
			for rank, item := range arr {
				score := float64(nLegs-rank) + 0.25
				w[item.idx] = score
				sum += score
			}
			if nLegs == 3 {
				w[arr[0].idx], w[arr[1].idx], w[arr[2].idx] = 0.50, 0.35, 0.15
				return w
			}
			if nLegs == 4 {
				w[arr[0].idx], w[arr[1].idx], w[arr[2].idx], w[arr[3].idx] = 0.40, 0.35, 0.15, 0.10
				return w
			}
			for k := range w {
				w[k] /= sum
			}
			return w
		}
		return w
	}

	alloc := make([]float64, nLegs)
	bhAlloc := make([]float64, nLegs)
	lbhAlloc := make([]float64, nLegs)
	prevEq := make([]float64, nLegs)
	prevBH := make([]float64, nLegs)
	prevLBH := make([]float64, nLegs)
	lastWt := make([]float64, nLegs)
	inited := make([]bool, nLegs)
	for k := 0; k < nLegs; k++ {
		alloc[k] = weights[k]
		bhAlloc[k] = weights[k]
		lbhAlloc[k] = weights[k]
	}

	// Note: when multiModelActive is true, safe-haven returns on idle cash were already compounded inside synthesizeInvDnVolLegBacktest.
	applyOuterSafeHaven := useSafeHaven && !multiModelActive

	curve := make([]PortfolioEquityPoint, len(days))
	rebalOnDay := make([]bool, len(days))
	peak, maxDD := 1.0, 0.0
	bhPeak, bhMaxDD := 1.0, 0.0
	lbhPeak, lbhMaxDD := 1.0, 0.0
	rebalCount := 0
	lastPeriod := ""
	var prevSH safeHavenResolved

	for i, d := range days {
		// Determine today's causal safe-haven resolution (strictly from bar i-1 close)
		var curSH safeHavenResolved
		if useSafeHaven && i > 0 {
			curSH = resolveSafeHavenDayDetail(d, idleMode, cfg.SafeHavenSymbols, cashSym, shSignals, cashSignals)
		}
		shActive := curSH.active

		// Capture prior day's leg invested weight (causal entering day i)
		priorWt := make([]float64, nLegs)
		copy(priorWt, lastWt)

		total := 0.0
		bhTotal := 0.0
		lbhTotal := 0.0
		daySafeAllocSum := 0.0
		for k := 0; k < nLegs; k++ {
			openWtK := priorWt[k]
			if ow, ok := openWtMaps[k][d]; ok {
				openWtK = ow
			}
			idlePrevK := 1.0 - math.Min(100.0, math.Max(0.0, priorWt[k]))/100.0
			idleOpenK := 1.0 - math.Min(100.0, math.Max(0.0, openWtK))/100.0

			if px, ok := eqMaps[k][d]; ok && px > 0 {
				bhPx := bhMaps[k][d]
				lbhPx := lbhMaps[k][d]
				if !inited[k] {
					prevEq[k] = px
					prevBH[k] = bhPx
					prevLBH[k] = lbhPx
					inited[k] = true
				} else {
					legFactor := 1.0
					if prevEq[k] > 0 {
						legFactor = px / prevEq[k]
					}
					if useSafeHaven && (curSH.active != "" || prevSH.active != "") {
						if applyOuterSafeHaven {
							legFactor += calcSafeHavenSlotReturn(d, idlePrevK, idleOpenK, prevSH, curSH, shSignals, cashSym, cashSignals, cfg.RebalanceFeeRate)
						}
						if curSH.active != "" && idleOpenK > 0 {
							daySafeAllocSum += alloc[k] * idleOpenK
						}
					}
					if legFactor < 0.0001 {
						legFactor = 0.0001
					}
					alloc[k] *= legFactor
					if prevBH[k] > 0 && bhPx > 0 {
						bhAlloc[k] *= bhPx / prevBH[k]
					}
					if prevLBH[k] > 0 && lbhPx > 0 {
						lbhAlloc[k] *= lbhPx / prevLBH[k]
					}
					prevEq[k] = px
					prevBH[k] = bhPx
					prevLBH[k] = lbhPx
				}
			} else if applyOuterSafeHaven && (curSH.active != "" || prevSH.active != "") && inited[k] {
				// Market holiday on stock leg k, US safe haven still trades
				if idlePrevK > 0 || idleOpenK > 0 {
					shAdd := calcSafeHavenSlotReturn(d, idlePrevK, idleOpenK, prevSH, curSH, shSignals, cashSym, cashSignals, cfg.RebalanceFeeRate)
					legFactor := math.Max(0.0001, 1.0+shAdd)
					if curSH.active != "" && idleOpenK > 0 {
						daySafeAllocSum += alloc[k] * idleOpenK
					}
					alloc[k] *= legFactor
				}
			}
			if wv, ok := wtMaps[k][d]; ok {
				lastWt[k] = wv
			}
			total += alloc[k]
			bhTotal += bhAlloc[k]
			lbhTotal += lbhAlloc[k]
		}

		curSHPct := 0.0
		if useSafeHaven && shActive != "" && total > 0 {
			curSHPct = math.Min(100.0, math.Max(0.0, (daySafeAllocSum/total)*100.0))
		}
		if useSafeHaven && i > 0 {
			prevSH = curSH
		}

		if mode != RebalanceNone {
			pk := periodKey(d)
			if i > 0 && lastPeriod != "" && pk != lastPeriod {
				targetW := weights
				if mode == RebalanceMomentum || mode == RebalanceInvVol {
					targetW = computeDynamicWeights(i)
				}
				turnover := 0.0
				for k := 0; k < nLegs; k++ {
					turnover += math.Abs(alloc[k] - total*targetW[k])
				}
				cost := (turnover / 2.0) * cfg.RebalanceFeeRate
				total = math.Max(1e-9, total-cost)
				for k := 0; k < nLegs; k++ {
					alloc[k] = total * targetW[k]
					bhAlloc[k] = bhTotal * weights[k]
					lbhAlloc[k] = lbhTotal * weights[k]
				}
				rebalCount++
				rebalOnDay[i] = true
			}
			lastPeriod = pk
		}

		if total > peak {
			peak = total
		}
		dd := 0.0
		if peak > 0 {
			dd = (total - peak) / peak * 100.0
		}
		if dd < maxDD {
			maxDD = dd
		}
		if bhTotal > bhPeak {
			bhPeak = bhTotal
		}
		if bhPeak > 0 {
			if bdd := (bhTotal - bhPeak) / bhPeak * 100.0; bdd < bhMaxDD {
				bhMaxDD = bdd
			}
		}
		if lbhTotal > lbhPeak {
			lbhPeak = lbhTotal
		}
		if lbhPeak > 0 {
			if lbdd := (lbhTotal - lbhPeak) / lbhPeak * 100.0; lbdd < lbhMaxDD {
				lbhMaxDD = lbdd
			}
		}

		invested := 0.0
		if total > 0 {
			for k := 0; k < nLegs; k++ {
				invested += (alloc[k] / total) * lastWt[k]
			}
		}

		curve[i] = PortfolioEquityPoint{
			TimeMs:           dayTime[d],
			Equity:           round4(total),
			BuyHoldEquity:    round4(bhTotal),
			LevBuyHoldEquity: round4(lbhTotal),
			DrawdownPct:      round2(dd),
			InvestedPct:      round2(invested),
			SafeHavenPct:     round2(curSHPct),
			SafeHavenActive:  shActive,
		}
	}

	// If EvalStartMs is specified (pre-loaded warmup bars before user's start date),
	// slice and re-base equity curves to 1.0 at the exact evaluation start date.
	if cfg.EvalStartMs > 0 {
		cutIdx := -1
		for i, pt := range curve {
			if pt.TimeMs >= cfg.EvalStartMs {
				cutIdx = i
				break
			}
		}
		if cutIdx > 0 && cutIdx < len(curve)-1 {
			baseEq := curve[cutIdx].Equity
			baseBH := curve[cutIdx].BuyHoldEquity
			baseLBH := curve[cutIdx].LevBuyHoldEquity
			if baseEq <= 0 {
				baseEq = 1.0
			}
			if baseBH <= 0 {
				baseBH = 1.0
			}
			if baseLBH <= 0 {
				baseLBH = baseBH
			}
			sliced := make([]PortfolioEquityPoint, len(curve)-cutIdx)
			peak, maxDD = 1.0, 0.0
			bhPeak, bhMaxDD = 1.0, 0.0
			lbhPeak, lbhMaxDD = 1.0, 0.0
			rebalCount = 0
			for j := range sliced {
				src := curve[cutIdx+j]
				eq := src.Equity / baseEq
				bh := src.BuyHoldEquity / baseBH
				lbh := src.LevBuyHoldEquity / baseLBH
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
				if lbh > lbhPeak {
					lbhPeak = lbh
				}
				if lbhPeak > 0 {
					if lbdd := (lbh - lbhPeak) / lbhPeak * 100.0; lbdd < lbhMaxDD {
						lbhMaxDD = lbdd
					}
				}
				if j > 0 && rebalOnDay[cutIdx+j] {
					rebalCount++
				}
				sliced[j] = PortfolioEquityPoint{
					TimeMs:           src.TimeMs,
					Equity:           round4(eq),
					BuyHoldEquity:    round4(bh),
					LevBuyHoldEquity: round4(lbh),
					DrawdownPct:      round2(dd),
					InvestedPct:      src.InvestedPct,
					SafeHavenPct:     src.SafeHavenPct,
					SafeHavenActive:  src.SafeHavenActive,
				}
			}
			curve = sliced
		}
	}

	finalEq := curve[len(curve)-1].Equity
	finalBH := curve[len(curve)-1].BuyHoldEquity
	finalLBH := curve[len(curve)-1].LevBuyHoldEquity
	startMs := curve[0].TimeMs
	endMs := curve[len(curve)-1].TimeMs
	years := float64(endMs-startMs) / (365.25 * 24 * 3600 * 1000)

	annPct, bhAnnPct, lbhAnnPct := 0.0, 0.0, 0.0
	if years > 0.05 {
		if finalEq > 0 {
			annPct = (math.Pow(finalEq, 1/years) - 1) * 100.0
		}
		if finalBH > 0 {
			bhAnnPct = (math.Pow(finalBH, 1/years) - 1) * 100.0
		}
		if finalLBH > 0 {
			lbhAnnPct = (math.Pow(finalLBH, 1/years) - 1) * 100.0
		}
	}
	calmar := 0.0
	if absDD := math.Abs(maxDD); absDD >= 0.01 {
		calmar = annPct / absDD
	}

	// Yearly win rate vs Buy-and-Hold benchmark
	yrEnd := make(map[int]int, 64)
	for i, pt := range curve {
		y := time.UnixMilli(pt.TimeMs).UTC().Year()
		yrEnd[y] = i
	}
	yrList := make([]int, 0, len(yrEnd))
	for y := range yrEnd {
		yrList = append(yrList, y)
	}
	sort.Ints(yrList)
	winYears, totalYears := 0, 0
	worstYearAlpha := 0.0
	yearlyStats := make([]PortfolioYearlyStat, 0, len(yrList))
	for idx := 1; idx < len(yrList); idx++ {
		sIdx, eIdx := yrEnd[yrList[idx-1]], yrEnd[yrList[idx]]
		if curve[sIdx].Equity <= 0 || curve[sIdx].BuyHoldEquity <= 0 {
			continue
		}
		sr := (curve[eIdx].Equity/curve[sIdx].Equity - 1.0) * 100.0
		br := (curve[eIdx].BuyHoldEquity/curve[sIdx].BuyHoldEquity - 1.0) * 100.0
		lbr := br
		if curve[sIdx].LevBuyHoldEquity > 0 && curve[eIdx].LevBuyHoldEquity > 0 {
			lbr = (curve[eIdx].LevBuyHoldEquity/curve[sIdx].LevBuyHoldEquity - 1.0) * 100.0
		}
		alpha := sr - br
		totalYears++
		if alpha > 0 {
			winYears++
		}
		if totalYears == 1 || alpha < worstYearAlpha {
			worstYearAlpha = alpha
		}
		yearlyStats = append(yearlyStats, PortfolioYearlyStat{
			Year:                yrList[idx],
			StrategyReturnPct:   round2(sr),
			BuyHoldReturnPct:    round2(br),
			LevBuyHoldReturnPct: round2(lbr),
			ExcessReturnPct:     round2(alpha),
		})
	}
	yearlyWinRatePct := 0.0
	if totalYears > 0 {
		yearlyWinRatePct = float64(winYears) * 100.0 / float64(totalYears)
	}

	// Compute portfolio Max Underwater Duration & safe-haven utilization stats
	pTimes := make([]int64, len(curve))
	pEqs := make([]float64, len(curve))
	shPctSum := 0.0
	shActiveDays := 0
	for i, pt := range curve {
		pTimes[i] = pt.TimeMs
		pEqs[i] = pt.Equity
		shPctSum += pt.SafeHavenPct
		if pt.SafeHavenPct > 0.1 {
			shActiveDays++
		}
	}
	shAvgPct := 0.0
	shDaysPct := 0.0
	if len(curve) > 0 {
		shAvgPct = shPctSum / float64(len(curve))
		shDaysPct = float64(shActiveDays) * 100.0 / float64(len(curve))
	}
	uwBars, uwDays, uwStart, uwEnd, uwOngoing := computeMaxUnderwater(pTimes, pEqs)

	legResults := make([]PortfolioLegResult, nLegs)
	for k := 0; k < nLegs; k++ {
		bt := legBT[k]
		if cfg.EvalStartMs > 0 {
			bt = SliceBacktestResult(bt, cfg.EvalStartMs)
		}
		s := bt.Summary
		legResults[k] = PortfolioLegResult{
			SymbolLabel:         cfg.Legs[k].SymbolLabel,
			WeightPct:           cfg.Legs[k].WeightPct,
			LongLeverage:        cfg.Legs[k].Params.LongLeverage,
			TargetVolPct:        cfg.Legs[k].Params.TargetVolPct,
			TotalReturnPct:      s.TotalReturnPct,
			AnnualizedReturnPct: s.AnnualizedReturnPct,
			MaxDrawdownPct:      s.MaxDrawdownPct,
			MaxUnderwaterBars:   s.MaxUnderwaterBars,
			MaxUnderwaterDays:   s.MaxUnderwaterDays,
			CalmarRatio:         s.CalmarRatio,
			WinRate:             s.WinRate,
			TradeCount:          s.TradeCount,
			BuyHoldReturnPct:    s.BuyHoldReturnPct,
			BuyHoldMaxDDPct:     s.BuyHoldMaxDDPct,
		}
	}

	var allTrades []PortfolioTradeRecord
	var allocTimeline []PortfolioAllocPoint
	var regimeEvents []PortfolioRegimeEvent
	var symbolSeries []PortfolioSymbolSeries
	if pre == nil {
		symbolSeries = make([]PortfolioSymbolSeries, 0, nLegs)
		for k := 0; k < nLegs; k++ {
			sym := cfg.Legs[k].SymbolLabel
			if sym == "" {
				sym = cfg.Legs[k].InstrumentID
			}
			symbolSeries = append(symbolSeries, buildPortfolioSymbolSeries(legBars[k], sym, sym, cfg.Legs[k].Params.LongLeverage, startMs, endMs))
			lbl := cfg.Legs[k].Params.TradeMode
			if len(cfg.ModelPool) >= 2 && (cfg.ModelAllocMode == ModelAllocInvDnVol || cfg.ModelAllocMode == ModelAllocActiveDnVol) {
				lbl = "多模型動態切換"
			}
			allTrades = appendBacktestTrades(allTrades, legBT[k], sym, lbl, "", cfg.Legs[k].Params)
		}
		if useSafeHaven {
			symbolSeries, allTrades = appendSafeHavenSeriesAndTrades(
				symbolSeries, allTrades, curve, safeHavenBars, cfg.SafeHavenSymbols, cashSym, startMs, endMs,
			)
		}
		allTrades = finalizePortfolioTrades(allTrades, cfg.EvalStartMs)
		prevR := ""
		for i, pt := range curve {
			longP := math.Min(100.0, math.Max(0.0, pt.InvestedPct))
			shP := math.Min(100.0-longP, math.Max(0.0, pt.SafeHavenPct))
			cashP := math.Max(0, 100.0-longP-shP)
			reg := classifyPortfolioRegime(longP, 0, shP)
			curve[i].Scale = 1.0
			curve[i].Regime = reg
			changed := prevR != "" && reg != prevR
			if prevR == "" {
				prevR = reg
			} else if changed {
				reason := describeRegimeTransition(prevR, reg, longP, 0, shP, 1.0, 1.0, pt.SafeHavenActive)
				if reason != "" {
					regimeEvents = append(regimeEvents, PortfolioRegimeEvent{
						TimeMs:       pt.TimeMs,
						FromRegime:   prevR,
						ToRegime:     reg,
						Scale:        1.0,
						InvestedPct:  round2(longP),
						SafeHaven:    pt.SafeHavenActive,
						SafeHavenPct: round2(shP),
						Reason:       reason,
					})
				}
				prevR = reg
			}
			b := map[string]float64{"進攻持倉": round2(longP)}
			if shP > 0.5 {
				b["避險資產"] = round2(shP)
			}
			allocTimeline = append(allocTimeline, PortfolioAllocPoint{
				TimeMs:        pt.TimeMs,
				Regime:        reg,
				Scale:         1.0,
				LongPct:       round2(longP),
				ShortPct:      0,
				SafeHavenPct:  round2(shP),
				CashPct:       round2(cashP),
				BucketWeights: b,
			})
		}
	}

	return PortfolioBacktestResult{
		Config: cfg,
		Summary: PortfolioSummary{
			TotalReturnPct:          round2((finalEq - 1) * 100.0),
			AnnualizedReturnPct:     round2(annPct),
			MaxDrawdownPct:          round2(maxDD),
			MaxUnderwaterBars:       uwBars,
			MaxUnderwaterDays:       uwDays,
			MaxUnderwaterStartMs:    uwStart,
			MaxUnderwaterEndMs:      uwEnd,
			MaxUnderwaterOngoing:    uwOngoing,
			CalmarRatio:             round2(calmar),
			BuyHoldReturnPct:        round2((finalBH - 1) * 100.0),
			BuyHoldAnnualizedPct:    round2(bhAnnPct),
			BuyHoldMaxDDPct:         round2(bhMaxDD),
			LevBuyHoldReturnPct:     round2((finalLBH - 1) * 100.0),
			LevBuyHoldAnnualizedPct: round2(lbhAnnPct),
			LevBuyHoldMaxDDPct:      round2(lbhMaxDD),
			ExcessReturnPct:         round2((finalEq - finalBH) * 100.0),
			RebalanceCount:          rebalCount,
			WinYears:                winYears,
			TotalYears:              totalYears,
			YearlyWinRatePct:        round2(yearlyWinRatePct),
			WorstYearAlphaPct:       round2(worstYearAlpha),
			SafeHavenAvgPct:         round2(shAvgPct),
			SafeHavenDaysPct:        round2(shDaysPct),
			StartTimeMs:             startMs,
			EndTimeMs:               endMs,
			TradingDays:             len(curve),
		},
		Legs:          legResults,
		Equity:        curve,
		YearlyStats:   yearlyStats,
		Trades:        allTrades,
		AllocTimeline: allocTimeline,
		RegimeEvents:  regimeEvents,
		SymbolSeries:  symbolSeries,
	}, nil
}
