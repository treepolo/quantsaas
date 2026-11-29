package resonance

import (
	"fmt"
	"math"
)

const (
	ModeRightOnly = "right_only"
	ModeLeftOnly  = "left_only"
	ModeCombined  = "combined"

	ExecNextOpen  = "next_open"
	ExecSameClose = "same_close"

	SignalLeftBuy    = "left_buy"
	SignalLeftSell   = "left_sell"
	SignalRightEntry = "right_entry"
	SignalRightExit  = "right_exit"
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
	BiasThresholdPct float64 `json:"bias_threshold_pct"`
	LeftMinScore     int     `json:"left_min_score"`
	RightMinScore    int     `json:"right_min_score"`
	LeftCooldownBars int     `json:"left_cooldown_bars"`

	// Trading & risk rules (no position sizing; full +1 / 0 / -1)
	TradeMode     string  `json:"trade_mode"`
	AllowShort    bool    `json:"allow_short"`
	ExecutionMode string  `json:"execution_mode"`
	StopLossPct   float64 `json:"stop_loss_pct"`
	TakeProfitPct float64 `json:"take_profit_pct"`
	FeeRate       float64 `json:"fee_rate"`
	SlippageRate  float64 `json:"slippage_rate"`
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
		BiasThresholdPct: 5.0,
		LeftMinScore:     3,
		RightMinScore:    3,
		LeftCooldownBars: 5,
		TradeMode:        ModeCombined,
		AllowShort:       true,
		ExecutionMode:    ExecNextOpen,
		StopLossPct:      0,
		TakeProfitPct:    0,
		FeeRate:          0.001,
		SlippageRate:     0.0005,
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
	if p.LeftMinScore < 1 || p.LeftMinScore > 5 {
		return p, fmt.Errorf("左側共鳴門檻須介於 1 到 5")
	}
	if p.RightMinScore < 1 || p.RightMinScore > 5 {
		return p, fmt.Errorf("右側共鳴門檻須介於 1 到 5")
	}
	if p.LeftCooldownBars < 0 {
		p.LeftCooldownBars = 0
	}
	switch p.TradeMode {
	case "":
		p.TradeMode = def.TradeMode
	case ModeRightOnly, ModeLeftOnly, ModeCombined:
	default:
		return p, fmt.Errorf("不支援的交易模式: %s", p.TradeMode)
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
	Position         int     `json:"position"`
	DrawdownPct      float64 `json:"drawdown_pct"`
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
	ExcessReturnPct     float64   `json:"excess_return_pct"`
	MaxDrawdownPct      float64   `json:"max_drawdown_pct"`
	BuyHoldMaxDDPct     float64   `json:"buy_hold_max_drawdown_pct"`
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
	bollLower []float64
	readyAt   int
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
	signals, barSignals := detectResonanceSignals(bars, ind, params)
	summary, equity, trades := simulateTrades(bars, barSignals, params)

	sigCounts := map[string]int{
		SignalLeftBuy:    0,
		SignalLeftSell:   0,
		SignalRightEntry: 0,
		SignalRightExit:  0,
	}
	for _, s := range signals {
		sigCounts[s.Type]++
	}
	summary.SignalCounts = sigCounts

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
	return ind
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
}

func detectResonanceSignals(bars []Bar, ind indicatorSeries, p Params) ([]SignalMarker, []barSignalFlags) {
	n := len(bars)
	markers := make([]SignalMarker, 0, 64)
	flags := make([]barSignalFlags, n)

	lastLeftBuy := -1_000_000
	lastLeftSell := -1_000_000
	rightState := 0 // 1 = bullish, -1 = bearish, 0 = neutral

	for i := ind.readyAt; i < n; i++ {
		b := bars[i]
		if b.Close <= 0 || ind.slowMA[i] <= 0 {
			continue
		}
		biasPct := (b.Close - ind.slowMA[i]) / ind.slowMA[i] * 100.0

		// 1) Left-side Buy (oversold bounce resonance)
		lbScore := 0
		lbReasons := make([]string, 0, 5)
		if b.Low <= ind.bollLower[i] || b.Close <= ind.bollLower[i]*1.005 {
			lbScore++
			lbReasons = append(lbReasons, "觸及BOLL下軌")
		}
		if ind.rsi[i] <= p.RSIOversold {
			lbScore++
			lbReasons = append(lbReasons, fmt.Sprintf("RSI超賣(%.1f)", ind.rsi[i]))
		}
		if ind.kdjK[i] <= p.KDJLow || ind.kdjJ[i] <= 10 || (ind.kdjK[i] < 35 && ind.kdjK[i] > ind.kdjD[i] && ind.kdjK[i-1] <= ind.kdjD[i-1]) {
			lbScore++
			lbReasons = append(lbReasons, fmt.Sprintf("KDJ低檔(K=%.0f)", ind.kdjK[i]))
		}
		if ind.macdHist[i] < 0 && ind.macdHist[i] > ind.macdHist[i-1] {
			lbScore++
			lbReasons = append(lbReasons, "MACD綠柱縮腳")
		}
		if biasPct <= -p.BiasThresholdPct {
			lbScore++
			lbReasons = append(lbReasons, fmt.Sprintf("負乖離(%.1f%%)", biasPct))
		}
		if lbScore >= p.LeftMinScore && i-lastLeftBuy > p.LeftCooldownBars {
			flags[i].leftBuy = true
			lastLeftBuy = i
			markers = append(markers, SignalMarker{
				Index:   i,
				TimeMs:  b.TimeMs,
				Type:    SignalLeftBuy,
				Price:   b.Low,
				Score:   lbScore,
				Reasons: lbReasons,
			})
		}

		// 2) Left-side Sell (overbought top resonance)
		lsScore := 0
		lsReasons := make([]string, 0, 5)
		if b.High >= ind.bollUpper[i] || b.Close >= ind.bollUpper[i]*0.995 {
			lsScore++
			lsReasons = append(lsReasons, "觸及BOLL上軌")
		}
		if ind.rsi[i] >= p.RSIOverbought {
			lsScore++
			lsReasons = append(lsReasons, fmt.Sprintf("RSI超買(%.1f)", ind.rsi[i]))
		}
		if ind.kdjK[i] >= p.KDJHigh || ind.kdjJ[i] >= 90 || (ind.kdjK[i] > 65 && ind.kdjK[i] < ind.kdjD[i] && ind.kdjK[i-1] >= ind.kdjD[i-1]) {
			lsScore++
			lsReasons = append(lsReasons, fmt.Sprintf("KDJ高檔(K=%.0f)", ind.kdjK[i]))
		}
		if ind.macdHist[i] > 0 && ind.macdHist[i] < ind.macdHist[i-1] {
			lsScore++
			lsReasons = append(lsReasons, "MACD紅柱縮短")
		}
		if biasPct >= p.BiasThresholdPct {
			lsScore++
			lsReasons = append(lsReasons, fmt.Sprintf("正乖離(+%.1f%%)", biasPct))
		}
		if lsScore >= p.LeftMinScore && i-lastLeftSell > p.LeftCooldownBars {
			flags[i].leftSell = true
			lastLeftSell = i
			markers = append(markers, SignalMarker{
				Index:   i,
				TimeMs:  b.TimeMs,
				Type:    SignalLeftSell,
				Price:   b.High,
				Score:   lsScore,
				Reasons: lsReasons,
			})
		}

		// 3) Right-side Entry (bullish trend + momentum resonance)
		reScore := 0
		reReasons := make([]string, 0, 5)
		if ind.fastMA[i] > ind.midMA[i] {
			reScore++
			reReasons = append(reReasons, "快線站上中線")
		}
		if b.Close > ind.midMA[i] && b.Close >= ind.bollMid[i] {
			reScore++
			reReasons = append(reReasons, "價格站上均線/BOLL中軌")
		}
		if ind.macdHist[i] > 0 || ind.macdDif[i] > ind.macdDea[i] {
			reScore++
			reReasons = append(reReasons, "MACD多頭動能")
		}
		if ind.rsi[i] > 50 {
			reScore++
			reReasons = append(reReasons, fmt.Sprintf("RSI強勢(%.1f)", ind.rsi[i]))
		}
		if ind.kdjK[i] > ind.kdjD[i] {
			reScore++
			reReasons = append(reReasons, "KDJ多頭排列")
		}

		// 4) Right-side Exit (bearish trend + momentum resonance)
		rxScore := 0
		rxReasons := make([]string, 0, 5)
		if ind.fastMA[i] < ind.midMA[i] {
			rxScore++
			rxReasons = append(rxReasons, "快線跌破中線")
		}
		if b.Close < ind.midMA[i] && b.Close <= ind.bollMid[i] {
			rxScore++
			rxReasons = append(rxReasons, "價格跌破均線/BOLL中軌")
		}
		if ind.macdHist[i] < 0 || ind.macdDif[i] < ind.macdDea[i] {
			rxScore++
			rxReasons = append(rxReasons, "MACD空頭動能")
		}
		if ind.rsi[i] < 50 {
			rxScore++
			rxReasons = append(rxReasons, fmt.Sprintf("RSI轉弱(%.1f)", ind.rsi[i]))
		}
		if ind.kdjK[i] < ind.kdjD[i] {
			rxScore++
			rxReasons = append(rxReasons, "KDJ空頭排列")
		}

		if reScore >= p.RightMinScore && reScore > rxScore && rightState != 1 {
			flags[i].rightEntry = true
			rightState = 1
			markers = append(markers, SignalMarker{
				Index:   i,
				TimeMs:  b.TimeMs,
				Type:    SignalRightEntry,
				Price:   b.Low,
				Score:   reScore,
				Reasons: reReasons,
			})
		} else if rxScore >= p.RightMinScore && rxScore > reScore && rightState != -1 {
			flags[i].rightExit = true
			rightState = -1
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

	return markers, flags
}

func desiredPositionFromFlags(f barSignalFlags, mode string, allowShort bool) (hasAction bool, targetPos int, reason string) {
	wantLong := false
	wantShort := false
	longReason := ""
	shortReason := ""

	switch mode {
	case ModeRightOnly:
		if f.rightEntry {
			wantLong = true
			longReason = "右側進場"
		}
		if f.rightExit {
			wantShort = true
			shortReason = "右側出場"
		}
	case ModeLeftOnly:
		if f.leftBuy {
			wantLong = true
			longReason = "左側博弈"
		}
		if f.leftSell {
			wantShort = true
			shortReason = "左側見頂"
		}
	default: // ModeCombined
		if f.rightEntry {
			wantLong = true
			longReason = "右側進場"
		} else if f.leftBuy {
			wantLong = true
			longReason = "左側博弈"
		}
		if f.rightExit {
			wantShort = true
			shortReason = "右側出場"
		} else if f.leftSell {
			wantShort = true
			shortReason = "左側見頂"
		}
	}

	if wantLong && !wantShort {
		return true, 1, longReason
	}
	if wantShort && !wantLong {
		if allowShort {
			return true, -1, shortReason
		}
		return true, 0, shortReason
	}
	return false, 0, ""
}

func simulateTrades(bars []Bar, flags []barSignalFlags, p Params) (Summary, []EquityPoint, []TradeRecord) {
	n := len(bars)
	equityCurve := make([]EquityPoint, n)
	trades := make([]TradeRecord, 0, 64)

	cashEquity := 1.0
	pos := 0 // +1 long, -1 short, 0 flat
	entryPrice := 0.0
	entryIdx := 0
	entryTimeMs := int64(0)
	entryReason := ""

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

	closePosition := func(exitIdx int, exitTimeMs int64, rawExitPrice float64, reason string) {
		if pos == 0 || entryPrice <= 0 || rawExitPrice <= 0 {
			pos = 0
			return
		}
		var effectiveExit float64
		var grossRet float64
		side := "long"
		if pos == 1 {
			effectiveExit = rawExitPrice * (1 - p.SlippageRate)
			grossRet = (effectiveExit - entryPrice) / entryPrice
		} else {
			side = "short"
			effectiveExit = rawExitPrice * (1 + p.SlippageRate)
			grossRet = (entryPrice - effectiveExit) / entryPrice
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
			ExitReason:  reason,
			HoldBars:    exitIdx - entryIdx,
			ReturnPct:   round2(roundTrip),
		})
		tradeID++
		pos = 0
		entryPrice = 0
	}

	openPosition := func(idx int, timeMs int64, rawEntryPrice float64, target int, reason string) {
		if target == 0 || rawEntryPrice <= 0 || cashEquity <= 0 {
			return
		}
		cashEquity *= (1 - p.FeeRate)
		if target == 1 {
			entryPrice = rawEntryPrice * (1 + p.SlippageRate)
		} else {
			entryPrice = rawEntryPrice * (1 - p.SlippageRate)
		}
		pos = target
		entryIdx = idx
		entryTimeMs = timeMs
		entryReason = reason
	}

	checkIntradayStops := func(i int, b Bar) bool {
		if pos == 0 || entryPrice <= 0 {
			return false
		}
		if pos == 1 {
			if p.StopLossPct > 0 {
				sl := entryPrice * (1 - p.StopLossPct/100)
				if b.Low <= sl {
					fill := sl
					if b.Open < fill {
						fill = b.Open
					}
					closePosition(i, b.TimeMs, fill, "固定停損")
					stopLossCount++
					return true
				}
			}
			if p.TakeProfitPct > 0 {
				tp := entryPrice * (1 + p.TakeProfitPct/100)
				if b.High >= tp {
					fill := tp
					if b.Open > fill {
						fill = b.Open
					}
					closePosition(i, b.TimeMs, fill, "固定停利")
					takeProfitCount++
					return true
				}
			}
		} else if pos == -1 {
			if p.StopLossPct > 0 {
				sl := entryPrice * (1 + p.StopLossPct/100)
				if b.High >= sl {
					fill := sl
					if b.Open > fill {
						fill = b.Open
					}
					closePosition(i, b.TimeMs, fill, "固定停損")
					stopLossCount++
					return true
				}
			}
			if p.TakeProfitPct > 0 {
				tp := entryPrice * (1 - p.TakeProfitPct/100)
				if b.Low <= tp {
					fill := tp
					if b.Open < fill {
						fill = b.Open
					}
					closePosition(i, b.TimeMs, fill, "固定停利")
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
					closePosition(i, b.TimeMs, b.Open, pendingReason)
				}
				if pendingTarget != 0 {
					openPosition(i, b.TimeMs, b.Open, pendingTarget, pendingReason)
				}
			}
			pendingAction = false
		}

		// Intraday SL/TP check during bar i (for already-open position)
		if pos != 0 && (p.ExecutionMode == ExecNextOpen || i > entryIdx) {
			checkIntradayStops(i, b)
		}

		// Evaluate end-of-bar resonance signal
		hasAct, targetPos, reason := desiredPositionFromFlags(flags[i], p.TradeMode, p.AllowShort)
		if hasAct && targetPos != pos {
			if p.ExecutionMode == ExecSameClose {
				if pos != 0 {
					closePosition(i, b.TimeMs, b.Close, reason)
				}
				if targetPos != 0 {
					openPosition(i, b.TimeMs, b.Close, targetPos, reason)
				}
			} else if i < n-1 {
				pendingAction = true
				pendingTarget = targetPos
				pendingReason = reason
			}
		}

		// Mark-to-market equity at bar i close
		mtm := cashEquity
		if pos == 1 && entryPrice > 0 {
			mtm = cashEquity * (1 + (b.Close-entryPrice)/entryPrice)
		} else if pos == -1 && entryPrice > 0 {
			mtm = cashEquity * (1 + (entryPrice-b.Close)/entryPrice)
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

		bh := b.Close / firstClose
		if bh > bhPeak {
			bhPeak = bh
		}
		if bhPeak > 0 {
			bhDD := (bh - bhPeak) / bhPeak * 100
			if bhDD < bhMaxDD {
				bhMaxDD = bhDD
			}
		}

		equityCurve[i] = EquityPoint{
			TimeMs:        b.TimeMs,
			Equity:        round4(mtm),
			BuyHoldEquity: round4(bh),
			Position:      pos,
			DrawdownPct:   round2(dd),
		}
	}

	// Close remaining open position at final close for complete trade stats
	if pos != 0 && n > 0 {
		last := bars[n-1]
		closePosition(n-1, last.TimeMs, last.Close, "期末平倉")
		equityCurve[n-1].Equity = round4(cashEquity)
		equityCurve[n-1].Position = 0
	}

	finalEquity := 1.0
	if n > 0 {
		finalEquity = equityCurve[n-1].Equity
	}
	totalReturnPct := (finalEquity - 1) * 100
	bhReturnPct := (bars[n-1].Close/firstClose - 1) * 100

	annReturnPct := 0.0
	years := float64(bars[n-1].TimeMs-bars[0].TimeMs) / (365.25 * 24 * 3600 * 1000)
	if years > 0.05 && finalEquity > 0 {
		annReturnPct = (math.Pow(finalEquity, 1/years) - 1) * 100
	}

	summary := Summary{
		TotalReturnPct:      round2(totalReturnPct),
		AnnualizedReturnPct: round2(annReturnPct),
		BuyHoldReturnPct:    round2(bhReturnPct),
		ExcessReturnPct:     round2(totalReturnPct - bhReturnPct),
		MaxDrawdownPct:      round2(maxDD),
		BuyHoldMaxDDPct:     round2(bhMaxDD),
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
