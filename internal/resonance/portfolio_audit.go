package resonance

import (
	"fmt"
	"math"
	"sort"
)

const (
	RegimeBullAttack  = "多頭進攻"
	RegimeLongShort   = "多空對沖"
	RegimeBearDefense = "熊市防禦/做空"
	RegimeSafeHaven   = "避險休兵"
)

func classifyPortfolioRegime(longPct, shortPct, safeHavenPct float64) string {
	if shortPct >= 15.0 && shortPct >= longPct*0.6 {
		return RegimeBearDefense
	}
	if longPct >= 30.0 && shortPct >= 12.0 {
		return RegimeLongShort
	}
	if longPct >= 30.0 {
		return RegimeBullAttack
	}
	if shortPct >= 10.0 {
		return RegimeBearDefense
	}
	return RegimeSafeHaven
}

func describeRegimeTransition(fromR, toR string, longPct, shortPct, shPct, prevScale, scale float64, shActive string) string {
	if fromR != toR {
		switch toR {
		case RegimeBullAttack:
			return fmt.Sprintf("進攻模型轉強，多頭倉位拉升至 %.0f%%（避險 %.0f%%）", longPct, shPct)
		case RegimeBearDefense:
			if shortPct >= 10 {
				return fmt.Sprintf("趨勢轉空，資金切換至熊市波段做空 %.0f%%（多頭降至 %.0f%%、避險 %.0f%%）", shortPct, longPct, shPct)
			}
			return fmt.Sprintf("趨勢轉弱，資金撤出多頭轉入防禦（避險 %.0f%%）", shPct)
		case RegimeLongShort:
			return fmt.Sprintf("市場分歧轉折，多頭 %.0f%% 與做空 %.0f%% 雙向對沖", longPct, shortPct)
		default:
			if shActive != "" {
				return fmt.Sprintf("進攻與做空多數休兵，資金自動停入避險資產 [%s] (%.0f%%)", shActive, shPct)
			}
			return fmt.Sprintf("多數模型休兵，總持倉降至 %.0f%%", longPct+shortPct)
		}
	}
	if scale-prevScale <= -0.25 {
		return fmt.Sprintf("10日下行波動急升，總倉位縮放倍率由 %.2fx 急煞降至 %.2fx", prevScale, scale)
	}
	if scale-prevScale >= 0.25 {
		return fmt.Sprintf("下行波動回穩，總倉位縮放倍率由 %.2fx 順風放大至 %.2fx", prevScale, scale)
	}
	return ""
}

func appendBacktestTrades(dst []PortfolioTradeRecord, bt BacktestResult, symbol, modelLabel, sleeveLabel string, p Params, weightLookup ...func(entryTimeMs int64) float64) []PortfolioTradeRecord {
	var lookup func(int64) float64
	if len(weightLookup) > 0 {
		lookup = weightLookup[0]
	}
	for _, tr := range bt.Trades {
		lev := p.LongLeverage
		if tr.Side == "short" {
			lev = p.ShortLeverage
		}
		if lev <= 0 {
			lev = 1.0
		}
		wtPct := 0.0
		if lookup != nil {
			wtPct = lookup(tr.EntryTimeMs)
		}
		if wtPct <= 0 && tr.EntryIndex >= 0 && tr.EntryIndex < len(bt.Equity) {
			wtPct = math.Abs(bt.Equity[tr.EntryIndex].WeightPct)
			if wtPct <= 0 {
				wtPct = 100.0
			}
		}
		dst = append(dst, PortfolioTradeRecord{
			Symbol:      symbol,
			ModelLabel:  modelLabel,
			SleeveLabel: sleeveLabel,
			Side:        tr.Side,
			Leverage:    round2(lev),
			WeightPct:   round2(wtPct),
			EntryTimeMs: tr.EntryTimeMs,
			EntryPrice:  tr.EntryPrice,
			EntryReason: tr.EntryReason,
			ExitTimeMs:  tr.ExitTimeMs,
			ExitPrice:   tr.ExitPrice,
			ExitReason:  tr.ExitReason,
			HoldBars:    tr.HoldBars,
			ReturnPct:   tr.ReturnPct,
		})
	}
	return dst
}

func buildPortfolioSymbolSeries(bars []Bar, symbol, label string, lev float64, minMs, maxMs int64) PortfolioSymbolSeries {
	if lev <= 0 {
		lev = 1.0
	}
	pts := make([]PortfolioSymbolPoint, 0, len(bars))
	for _, b := range bars {
		if minMs > 0 && b.TimeMs < minMs {
			continue
		}
		if maxMs > 0 && b.TimeMs > maxMs {
			continue
		}
		pts = append(pts, PortfolioSymbolPoint{
			TimeMs: b.TimeMs,
			Open:   b.Open,
			High:   b.High,
			Low:    b.Low,
			Close:  b.Close,
		})
	}
	return PortfolioSymbolSeries{
		Symbol:   symbol,
		Label:    label,
		Leverage: round2(lev),
		Bars:     pts,
	}
}

func finalizePortfolioTrades(trades []PortfolioTradeRecord, evalStartMs int64) []PortfolioTradeRecord {
	if evalStartMs > 0 {
		filtered := make([]PortfolioTradeRecord, 0, len(trades))
		for _, tr := range trades {
			if tr.ExitTimeMs >= evalStartMs {
				filtered = append(filtered, tr)
			}
		}
		trades = filtered
	}
	sort.Slice(trades, func(i, j int) bool {
		if trades[i].EntryTimeMs != trades[j].EntryTimeMs {
			return trades[i].EntryTimeMs < trades[j].EntryTimeMs
		}
		return trades[i].Symbol < trades[j].Symbol
	})
	return trades
}

func sliceAllocAndEvents(alloc []PortfolioAllocPoint, events []PortfolioRegimeEvent, evalStartMs int64) ([]PortfolioAllocPoint, []PortfolioRegimeEvent) {
	if evalStartMs <= 0 {
		return alloc, events
	}
	fa := make([]PortfolioAllocPoint, 0, len(alloc))
	for _, pt := range alloc {
		if pt.TimeMs >= evalStartMs {
			fa = append(fa, pt)
		}
	}
	fe := make([]PortfolioRegimeEvent, 0, len(events))
	for _, ev := range events {
		if ev.TimeMs >= evalStartMs {
			fe = append(fe, ev)
		}
	}
	return fa, fe
}

func formatTopBuckets(buckets map[string]float64, maxItems int) []string {
	type kv struct {
		k string
		v float64
	}
	arr := make([]kv, 0, len(buckets))
	for k, v := range buckets {
		if v >= 3.0 {
			arr = append(arr, kv{k, v})
		}
	}
	sort.Slice(arr, func(i, j int) bool { return arr[i].v > arr[j].v })
	if len(arr) > maxItems {
		arr = arr[:maxItems]
	}
	out := make([]string, len(arr))
	for i, item := range arr {
		out[i] = fmt.Sprintf("%s %.0f%%", item.k, math.Round(item.v))
	}
	return out
}
