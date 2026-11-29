package twdisposition

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

const (
	EntryStartOpen       = "start_open"
	EntryStartClose      = "start_close"
	EntryDayNClose       = "day_n_close"
	EntryBeforeEndNClose = "before_end_n_close"

	ExitEndClose           = "end_close"
	ExitReleaseOpen        = "release_open"
	ExitReleaseClose       = "release_close"
	ExitAfterReleaseNClose = "after_release_n_close"

	SideLong  = "long"
	SideShort = "short"
)

type DailyBar struct {
	Date  string  `json:"date"` // YYYY-MM-DD (Asia/Taipei trading date)
	Open  float64 `json:"open"`
	High  float64 `json:"high"`
	Low   float64 `json:"low"`
	Close float64 `json:"close"`
}

type FilterConfig struct {
	Market               string   `json:"market"`                 // all | TWSE | TPEx
	Regime               string   `json:"regime"`                 // all | legacy_pre_202608 | new_202608
	MatchIntervalMinutes int      `json:"match_interval_minutes"` // 0=all, 2, 5, 20
	MinDays              int      `json:"min_days"`
	MaxDays              int      `json:"max_days"`
	CountTag             string   `json:"count_tag"`        // all | first | repeat
	DayTradeFilter       string   `json:"day_trade_filter"` // all | yes | no
	StartDateFrom        string   `json:"start_date_from"`
	StartDateTo          string   `json:"start_date_to"`
	StockCodes           []string `json:"stock_codes,omitempty"`
}

type StrategyConfig struct {
	Side        string  `json:"side"` // long | short
	EntryRule   string  `json:"entry_rule"`
	EntryOffset int     `json:"entry_offset"` // used by day_n_close (1-based) or before_end_n_close
	ExitRule    string  `json:"exit_rule"`
	ExitOffset  int     `json:"exit_offset"` // used by after_release_n_close (1-based)
	StopLossPct float64 `json:"stop_loss_pct"`
	FeeRate     float64 `json:"fee_rate"`
	TaxRate     float64 `json:"tax_rate"`
}

func DefaultStrategyConfig() StrategyConfig {
	return StrategyConfig{
		Side:        SideLong,
		EntryRule:   EntryStartOpen,
		EntryOffset: 1,
		ExitRule:    ExitReleaseClose,
		ExitOffset:  1,
		StopLossPct: 0,
		FeeRate:     0.001425,
		TaxRate:     0.003,
	}
}

func NormalizeStrategy(cfg StrategyConfig) (StrategyConfig, error) {
	def := DefaultStrategyConfig()
	if cfg.Side == "" {
		cfg.Side = def.Side
	}
	if cfg.Side != SideLong && cfg.Side != SideShort {
		return cfg, fmt.Errorf("不支援的交易方向: %s", cfg.Side)
	}
	if cfg.EntryRule == "" {
		cfg.EntryRule = def.EntryRule
	}
	switch cfg.EntryRule {
	case EntryStartOpen, EntryStartClose, EntryDayNClose, EntryBeforeEndNClose:
	default:
		return cfg, fmt.Errorf("不支援的進場規則: %s", cfg.EntryRule)
	}
	if cfg.ExitRule == "" {
		cfg.ExitRule = def.ExitRule
	}
	switch cfg.ExitRule {
	case ExitEndClose, ExitReleaseOpen, ExitReleaseClose, ExitAfterReleaseNClose:
	default:
		return cfg, fmt.Errorf("不支援的出場規則: %s", cfg.ExitRule)
	}
	if cfg.EntryOffset < 1 {
		cfg.EntryOffset = 1
	}
	if cfg.ExitOffset < 1 {
		cfg.ExitOffset = 1
	}
	if cfg.StopLossPct < 0 || cfg.StopLossPct >= 100 {
		return cfg, fmt.Errorf("停損百分比須介於 0 到 100")
	}
	if cfg.FeeRate < 0 || cfg.TaxRate < 0 {
		return cfg, fmt.Errorf("手續費與交易稅率不可為負")
	}
	return cfg, nil
}

type EventTradeResult struct {
	EventID              uint    `json:"event_id"`
	Market               string  `json:"market"`
	StockCode            string  `json:"stock_code"`
	StockName            string  `json:"stock_name"`
	StartDate            string  `json:"start_date"`
	EndDate              string  `json:"end_date"`
	DispositionDays      int     `json:"disposition_days"`
	MatchIntervalMinutes int     `json:"match_interval_minutes"`
	CountTag             string  `json:"count_tag"`
	Regime               string  `json:"regime"`
	IsDayTradeRelated    bool    `json:"is_day_trade_related"`
	EntryDate            string  `json:"entry_date"`
	EntryPrice           float64 `json:"entry_price"`
	ExitDate             string  `json:"exit_date"`
	ExitPrice            float64 `json:"exit_price"`
	ExitReason           string  `json:"exit_reason"`
	HoldBars             int     `json:"hold_bars"`
	ReturnPct            float64 `json:"return_pct"`
	MaxFavorablePct      float64 `json:"max_favorable_pct"`
	MaxAdversePct        float64 `json:"max_adverse_pct"`
}

type GroupStats struct {
	GroupKey     string  `json:"group_key"`
	GroupLabel   string  `json:"group_label"`
	TradeCount   int     `json:"trade_count"`
	WinRate      float64 `json:"win_rate"`
	MeanReturn   float64 `json:"mean_return_pct"`
	MedianReturn float64 `json:"median_return_pct"`
	P25Return    float64 `json:"p25_return_pct"`
	P75Return    float64 `json:"p75_return_pct"`
	BestReturn   float64 `json:"best_return_pct"`
	WorstReturn  float64 `json:"worst_return_pct"`
}

type CurvePoint struct {
	Index            int     `json:"index"`
	Date             string  `json:"date"`
	StockCode        string  `json:"stock_code"`
	TradeReturnPct   float64 `json:"trade_return_pct"`
	CompoundEquity   float64 `json:"compound_equity"`
	CumulativeSumPct float64 `json:"cumulative_sum_pct"`
}

type Summary struct {
	MatchedEvents      int     `json:"matched_events"`
	ExecutedTrades     int     `json:"executed_trades"`
	MissingPriceEvents int     `json:"missing_price_events"`
	WinRate            float64 `json:"win_rate"`
	MeanReturnPct      float64 `json:"mean_return_pct"`
	MedianReturnPct    float64 `json:"median_return_pct"`
	P25ReturnPct       float64 `json:"p25_return_pct"`
	P75ReturnPct       float64 `json:"p75_return_pct"`
	BestReturnPct      float64 `json:"best_return_pct"`
	WorstReturnPct     float64 `json:"worst_return_pct"`
	AvgHoldBars        float64 `json:"avg_hold_bars"`
	StopLossCount      int     `json:"stop_loss_count"`
	CompoundReturnPct  float64 `json:"compound_return_pct"`
	MaxDrawdownPct     float64 `json:"max_drawdown_pct"`
}

type BacktestResult struct {
	Strategy   StrategyConfig     `json:"strategy"`
	Summary    Summary            `json:"summary"`
	ByRegime   []GroupStats       `json:"by_regime"`
	ByInterval []GroupStats       `json:"by_interval"`
	ByCountTag []GroupStats       `json:"by_count_tag"`
	ByMarket   []GroupStats       `json:"by_market"`
	Curve      []CurvePoint       `json:"curve"`
	Trades     []EventTradeResult `json:"trades"`
}

func FilterEvents(events []DispositionEvent, f FilterConfig) []DispositionEvent {
	codeSet := map[string]bool{}
	for _, c := range f.StockCodes {
		c = strings.TrimSpace(strings.ToUpper(c))
		if c != "" {
			codeSet[c] = true
		}
	}
	out := make([]DispositionEvent, 0, len(events))
	for _, ev := range events {
		if f.Market != "" && f.Market != "all" && !strings.EqualFold(ev.Market, f.Market) {
			continue
		}
		if f.Regime != "" && f.Regime != "all" && ev.Regime != f.Regime {
			continue
		}
		if f.MatchIntervalMinutes > 0 && ev.MatchIntervalMinutes != f.MatchIntervalMinutes {
			continue
		}
		if f.MinDays > 0 && ev.DispositionDays < f.MinDays {
			continue
		}
		if f.MaxDays > 0 && ev.DispositionDays > f.MaxDays {
			continue
		}
		if f.CountTag != "" && f.CountTag != "all" && ev.CountTag != f.CountTag {
			continue
		}
		if f.DayTradeFilter == "yes" && !ev.IsDayTradeRelated {
			continue
		}
		if f.DayTradeFilter == "no" && ev.IsDayTradeRelated {
			continue
		}
		if f.StartDateFrom != "" && ev.StartDate < f.StartDateFrom {
			continue
		}
		if f.StartDateTo != "" && ev.StartDate > f.StartDateTo {
			continue
		}
		if len(codeSet) > 0 && !codeSet[strings.ToUpper(ev.StockCode)] {
			continue
		}
		out = append(out, ev)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].StartDate != out[j].StartDate {
			return out[i].StartDate < out[j].StartDate
		}
		return out[i].StockCode < out[j].StockCode
	})
	return out
}

// RunBacktest evaluates the minimalist Taiwan disposition event strategy over
// filtered events and per-symbol daily bars in O(E * W).
func RunBacktest(events []DispositionEvent, barsBySymbol map[string][]DailyBar, rawCfg StrategyConfig) (BacktestResult, error) {
	cfg, err := NormalizeStrategy(rawCfg)
	if err != nil {
		return BacktestResult{}, err
	}

	trades := make([]EventTradeResult, 0, len(events))
	missing := 0
	stopLossCount := 0

	for _, ev := range events {
		bars := barsBySymbol[ev.YahooSymbol]
		if len(bars) == 0 {
			missing++
			continue
		}
		tr, ok := simulateEventTrade(ev, bars, cfg)
		if !ok {
			missing++
			continue
		}
		if tr.ExitReason == "固定停損" {
			stopLossCount++
		}
		trades = append(trades, tr)
	}

	sort.Slice(trades, func(i, j int) bool {
		if trades[i].ExitDate != trades[j].ExitDate {
			return trades[i].ExitDate < trades[j].ExitDate
		}
		return trades[i].StockCode < trades[j].StockCode
	})

	curve := make([]CurvePoint, 0, len(trades))
	equity := 1.0
	peakEquity := 1.0
	maxDD := 0.0
	cumSum := 0.0
	returns := make([]float64, 0, len(trades))
	wins := 0
	holdSum := 0

	for idx, tr := range trades {
		returns = append(returns, tr.ReturnPct)
		holdSum += tr.HoldBars
		if tr.ReturnPct > 0 {
			wins++
		}
		cumSum += tr.ReturnPct
		equity *= (1 + tr.ReturnPct/100)
		if equity < 0 {
			equity = 0
		}
		if equity > peakEquity {
			peakEquity = equity
		}
		if peakEquity > 0 {
			dd := (equity - peakEquity) / peakEquity * 100
			if dd < maxDD {
				maxDD = dd
			}
		}
		curve = append(curve, CurvePoint{
			Index:            idx + 1,
			Date:             tr.ExitDate,
			StockCode:        tr.StockCode,
			TradeReturnPct:   tr.ReturnPct,
			CompoundEquity:   round4(equity),
			CumulativeSumPct: round2(cumSum),
		})
	}

	summary := Summary{
		MatchedEvents:      len(events),
		ExecutedTrades:     len(trades),
		MissingPriceEvents: missing,
		StopLossCount:      stopLossCount,
		CompoundReturnPct:  round2((equity - 1) * 100),
		MaxDrawdownPct:     round2(maxDD),
	}
	if len(trades) > 0 {
		stats := calcGroup("all", "全部", returns)
		summary.WinRate = stats.WinRate
		summary.MeanReturnPct = stats.MeanReturn
		summary.MedianReturnPct = stats.MedianReturn
		summary.P25ReturnPct = stats.P25Return
		summary.P75ReturnPct = stats.P75Return
		summary.BestReturnPct = stats.BestReturn
		summary.WorstReturnPct = stats.WorstReturn
		summary.AvgHoldBars = round2(float64(holdSum) / float64(len(trades)))
	}

	return BacktestResult{
		Strategy:   cfg,
		Summary:    summary,
		ByRegime:   buildGroups(trades, func(t EventTradeResult) (string, string) { return t.Regime, regimeLabel(t.Regime) }),
		ByInterval: buildGroups(trades, func(t EventTradeResult) (string, string) { return fmt.Sprintf("%d", t.MatchIntervalMinutes), intervalLabel(t.MatchIntervalMinutes) }),
		ByCountTag: buildGroups(trades, func(t EventTradeResult) (string, string) { return t.CountTag, countTagLabel(t.CountTag) }),
		ByMarket:   buildGroups(trades, func(t EventTradeResult) (string, string) { return t.Market, marketLabel(t.Market) }),
		Curve:      curve,
		Trades:     trades,
	}, nil
}

func simulateEventTrade(ev DispositionEvent, bars []DailyBar, cfg StrategyConfig) (EventTradeResult, bool) {
	// Binary search first trading bar >= StartDate
	startIdx := sort.Search(len(bars), func(i int) bool { return bars[i].Date >= ev.StartDate })
	if startIdx >= len(bars) {
		return EventTradeResult{}, false
	}
	// Last trading bar <= EndDate
	afterEndIdx := sort.Search(len(bars), func(i int) bool { return bars[i].Date > ev.EndDate })
	endIdx := afterEndIdx - 1
	if endIdx < startIdx {
		return EventTradeResult{}, false
	}

	var entryIdx int
	var entryPrice float64
	entryAtOpen := false
	switch cfg.EntryRule {
	case EntryStartOpen:
		entryIdx = startIdx
		entryPrice = bars[entryIdx].Open
		entryAtOpen = true
	case EntryStartClose:
		entryIdx = startIdx
		entryPrice = bars[entryIdx].Close
	case EntryDayNClose:
		entryIdx = startIdx + cfg.EntryOffset - 1
		if entryIdx > endIdx {
			entryIdx = endIdx
		}
		entryPrice = bars[entryIdx].Close
	case EntryBeforeEndNClose:
		entryIdx = endIdx - cfg.EntryOffset
		if entryIdx < startIdx {
			entryIdx = startIdx
		}
		entryPrice = bars[entryIdx].Close
	}
	if entryPrice <= 0 {
		return EventTradeResult{}, false
	}

	var targetExitIdx int
	exitAtOpen := false
	switch cfg.ExitRule {
	case ExitEndClose:
		targetExitIdx = endIdx
	case ExitReleaseOpen:
		targetExitIdx = endIdx + 1
		exitAtOpen = true
	case ExitReleaseClose:
		targetExitIdx = endIdx + 1
	case ExitAfterReleaseNClose:
		targetExitIdx = endIdx + cfg.ExitOffset
	}
	if targetExitIdx >= len(bars) || targetExitIdx < entryIdx {
		return EventTradeResult{}, false
	}
	if targetExitIdx == entryIdx && !(entryAtOpen && !exitAtOpen) {
		return EventTradeResult{}, false
	}

	exitIdx := targetExitIdx
	exitPrice := bars[targetExitIdx].Close
	if exitAtOpen {
		exitPrice = bars[targetExitIdx].Open
	}
	exitReason := exitRuleLabel(cfg.ExitRule, cfg.ExitOffset)

	maxFav := 0.0
	maxAdv := 0.0

	checkStart := entryIdx
	if !entryAtOpen {
		checkStart = entryIdx + 1
	}

	for j := checkStart; j <= targetExitIdx; j++ {
		b := bars[j]
		isExitOpenOnly := (j == targetExitIdx && exitAtOpen)
		if isExitOpenOnly {
			break
		}
		if cfg.Side == SideLong {
			fav := (b.High - entryPrice) / entryPrice * 100
			adv := (b.Low - entryPrice) / entryPrice * 100
			if fav > maxFav {
				maxFav = fav
			}
			if adv < maxAdv {
				maxAdv = adv
			}
			if cfg.StopLossPct > 0 {
				sl := entryPrice * (1 - cfg.StopLossPct/100)
				if b.Low <= sl {
					fill := sl
					if b.Open < fill {
						fill = b.Open
					}
					exitIdx = j
					exitPrice = fill
					exitReason = "固定停損"
					break
				}
			}
		} else {
			fav := (entryPrice - b.Low) / entryPrice * 100
			adv := (entryPrice - b.High) / entryPrice * 100
			if fav > maxFav {
				maxFav = fav
			}
			if adv < maxAdv {
				maxAdv = adv
			}
			if cfg.StopLossPct > 0 {
				sl := entryPrice * (1 + cfg.StopLossPct/100)
				if b.High >= sl {
					fill := sl
					if b.Open > fill {
						fill = b.Open
					}
					exitIdx = j
					exitPrice = fill
					exitReason = "固定停損"
					break
				}
			}
		}
	}

	if exitPrice <= 0 {
		return EventTradeResult{}, false
	}

	var grossRet float64
	if cfg.Side == SideLong {
		grossRet = (exitPrice - entryPrice) / entryPrice
	} else {
		grossRet = (entryPrice - exitPrice) / entryPrice
	}
	// Apply two-way commission + single-side Taiwan securities transaction tax
	netFactor := (1 - cfg.FeeRate) * (1 + grossRet) * (1 - cfg.FeeRate - cfg.TaxRate)
	netRetPct := (netFactor - 1) * 100

	return EventTradeResult{
		EventID:              ev.ID,
		Market:               ev.Market,
		StockCode:            ev.StockCode,
		StockName:            ev.StockName,
		StartDate:            ev.StartDate,
		EndDate:              ev.EndDate,
		DispositionDays:      ev.DispositionDays,
		MatchIntervalMinutes: ev.MatchIntervalMinutes,
		CountTag:             ev.CountTag,
		Regime:               ev.Regime,
		IsDayTradeRelated:    ev.IsDayTradeRelated,
		EntryDate:            bars[entryIdx].Date,
		EntryPrice:           round2(entryPrice),
		ExitDate:             bars[exitIdx].Date,
		ExitPrice:            round2(exitPrice),
		ExitReason:           exitReason,
		HoldBars:             exitIdx - entryIdx,
		ReturnPct:            round2(netRetPct),
		MaxFavorablePct:      round2(maxFav),
		MaxAdversePct:        round2(maxAdv),
	}, true
}

func buildGroups(trades []EventTradeResult, keyFn func(EventTradeResult) (string, string)) []GroupStats {
	buckets := map[string][]float64{}
	labels := map[string]string{}
	keys := make([]string, 0, 4)
	for _, tr := range trades {
		k, lbl := keyFn(tr)
		if _, exists := buckets[k]; !exists {
			keys = append(keys, k)
			labels[k] = lbl
		}
		buckets[k] = append(buckets[k], tr.ReturnPct)
	}
	sort.Strings(keys)
	out := make([]GroupStats, 0, len(keys))
	for _, k := range keys {
		out = append(out, calcGroup(k, labels[k], buckets[k]))
	}
	return out
}

func calcGroup(key, label string, values []float64) GroupStats {
	n := len(values)
	if n == 0 {
		return GroupStats{GroupKey: key, GroupLabel: label}
	}
	sorted := make([]float64, n)
	copy(sorted, values)
	sort.Float64s(sorted)
	sum := 0.0
	wins := 0
	for _, v := range sorted {
		sum += v
		if v > 0 {
			wins++
		}
	}
	return GroupStats{
		GroupKey:     key,
		GroupLabel:   label,
		TradeCount:   n,
		WinRate:      round4(float64(wins) / float64(n)),
		MeanReturn:   round2(sum / float64(n)),
		MedianReturn: round2(percentile(sorted, 0.50)),
		P25Return:    round2(percentile(sorted, 0.25)),
		P75Return:    round2(percentile(sorted, 0.75)),
		BestReturn:   round2(sorted[n-1]),
		WorstReturn:  round2(sorted[0]),
	}
}

func percentile(sorted []float64, p float64) float64 {
	n := len(sorted)
	if n == 0 {
		return 0
	}
	if n == 1 {
		return sorted[0]
	}
	pos := p * float64(n-1)
	lo := int(math.Floor(pos))
	hi := int(math.Ceil(pos))
	if lo == hi {
		return sorted[lo]
	}
	return sorted[lo] + (pos-float64(lo))*(sorted[hi]-sorted[lo])
}

func regimeLabel(r string) string {
	if r == RegimeNew2026 {
		return "2026/08 新制"
	}
	return "舊制 (2026/08/10 前)"
}

func intervalLabel(m int) string {
	if m <= 0 {
		return "未標明分盤"
	}
	return fmt.Sprintf("%d 分盤", m)
}

func countTagLabel(c string) string {
	if c == CountTagRepeat {
		return "再次／多次處置"
	}
	return "初次處置"
}

func marketLabel(m string) string {
	if m == MarketTPEx {
		return "上櫃 (TPEx)"
	}
	return "上市 (TWSE)"
}

func exitRuleLabel(rule string, offset int) string {
	switch rule {
	case ExitEndClose:
		return "處置末日收盤"
	case ExitReleaseOpen:
		return "出關首日開盤"
	case ExitReleaseClose:
		return "出關首日收盤"
	case ExitAfterReleaseNClose:
		return fmt.Sprintf("出關後第 %d 日收盤", offset)
	default:
		return rule
	}
}

func TaipeiDateFromMs(ms int64) string {
	loc := time.FixedZone("Asia/Taipei", 8*3600)
	return time.UnixMilli(ms).In(loc).Format("2006-01-02")
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }
func round4(v float64) float64 { return math.Round(v*10000) / 10000 }
