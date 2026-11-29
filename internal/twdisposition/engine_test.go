package twdisposition

import (
	"math"
	"testing"
)

func TestParserROCDateRegimeAndOfficialCSV(t *testing.T) {
	csvData := "\uFEFF編號,公布日期,證券代號,證券名稱,累計,處置條件,處置起迄時間,處置措施,處置內容\n" +
		"1,115/11/24,3081,聯亞,1,連續三次達公布注意交易資訊標準,115/11/25～115/12/01,人工管制撮合終端機約每2分鐘撮合一次,單筆達10交易單位或多筆累積達30交易單位預收款券\n" +
		"2,114/03/10,2330,台積電,2,三十個營業日內曾發布處置且當日沖銷比率過高,114/03/11～114/03/26,約每20分鐘撮合一次,全部之買進價金預收\n" +
		"3,115/11/24,030852,某權證,1,連續三次,115/11/25～115/12/01,每2分鐘撮合一次,\n"

	events, err := ParseOfficialCSV(MarketTWSE, csvData, true)
	if err != nil {
		t.Fatalf("ParseOfficialCSV failed: %v", err)
	}
	if len(events) != 2 {
		t.Fatalf("expected 2 common stocks (excluding 6-digit warrant), got %d", len(events))
	}

	e0 := events[0]
	if e0.StockCode != "3081" || e0.StartDate != "2026-11-25" || e0.EndDate != "2026-12-01" {
		t.Fatalf("unexpected e0 dates: %+v", e0)
	}
	if e0.Regime != RegimeNew2026 || e0.MatchIntervalMinutes != 2 || e0.CountTag != CountTagFirst {
		t.Fatalf("unexpected e0 classification: %+v", e0)
	}

	e1 := events[1]
	if e1.StartDate != "2025-03-11" || e1.Regime != RegimeLegacy || e1.MatchIntervalMinutes != 20 || e1.CountTag != CountTagRepeat || !e1.IsDayTradeRelated {
		t.Fatalf("unexpected e1 classification: %+v", e1)
	}
}

func TestMinimalDispositionStrategyBacktest(t *testing.T) {
	ev := EnrichEvent(DispositionEvent{
		ID:                   1,
		Market:               MarketTWSE,
		StockCode:            "2330",
		StockName:            "台積電",
		AnnounceDate:         "2026-11-23",
		StartDate:            "2026-11-24",
		EndDate:              "2026-11-30",
		DispositionDays:      5,
		MatchIntervalMinutes: 2,
	})

	bars := map[string][]DailyBar{
		"2330.TW": {
			{Date: "2026-11-23", Open: 100, High: 105, Low: 99, Close: 104},
			{Date: "2026-11-24", Open: 100, High: 102, Low: 98, Close: 101}, // start_open=100
			{Date: "2026-11-25", Open: 101, High: 106, Low: 100, Close: 105},
			{Date: "2026-11-26", Open: 105, High: 108, Low: 104, Close: 107},
			{Date: "2026-11-27", Open: 107, High: 110, Low: 106, Close: 109},
			{Date: "2026-11-30", Open: 109, High: 112, Low: 108, Close: 110}, // end_close=110
			{Date: "2026-12-01", Open: 115, High: 122, Low: 114, Close: 120}, // release_close=120
		},
	}

	cfg := DefaultStrategyConfig()
	cfg.EntryRule = EntryStartOpen
	cfg.ExitRule = ExitReleaseClose
	cfg.FeeRate = 0
	cfg.TaxRate = 0

	res, err := RunBacktest([]DispositionEvent{ev}, bars, cfg)
	if err != nil {
		t.Fatalf("RunBacktest failed: %v", err)
	}
	if res.Summary.ExecutedTrades != 1 {
		t.Fatalf("ExecutedTrades = %d, want 1", res.Summary.ExecutedTrades)
	}
	if math.Abs(res.Trades[0].ReturnPct-20.0) > 0.01 {
		t.Fatalf("ReturnPct = %.2f, want 20.00", res.Trades[0].ReturnPct)
	}
	if res.Trades[0].EntryDate != "2026-11-24" || res.Trades[0].ExitDate != "2026-12-01" {
		t.Fatalf("unexpected entry/exit dates: %+v", res.Trades[0])
	}
}
