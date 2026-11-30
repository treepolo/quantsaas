package resonance

import (
	"math"
	"testing"
)

func syntheticSwingBars(n int) []Bar {
	bars := make([]Bar, n)
	price := 100.0
	for i := 0; i < n; i++ {
		// Smooth multi-wave bear + bounce + bull pattern
		wave := 20*math.Sin(float64(i)/12.0) + 10*math.Cos(float64(i)/25.0)
		trend := 100.0 - 0.15*float64(i)
		if i > n/2 {
			trend = 100.0 - 0.15*float64(n/2) + 0.35*float64(i-n/2)
		}
		closePrice := math.Max(20, trend+wave)
		openPrice := price
		if i == 0 {
			openPrice = closePrice
		}
		hi := math.Max(openPrice, closePrice) * 1.015
		lo := math.Min(openPrice, closePrice) * 0.985
		bars[i] = Bar{
			TimeMs: int64(i+1) * 86400 * 1000,
			Open:   openPrice,
			High:   hi,
			Low:    lo,
			Close:  closePrice,
		}
		price = closePrice
	}
	return bars
}

func TestResonanceSignalsAndThreeModes(t *testing.T) {
	bars := syntheticSwingBars(240)
	modes := []string{ModeRightOnly, ModeLeftOnly, ModeCombined}
	for _, mode := range modes {
		p := DefaultParams()
		p.TradeMode = mode
		p.AllowShort = true
		res, err := RunBacktest(bars, p)
		if err != nil {
			t.Fatalf("mode %s failed: %v", mode, err)
		}
		if len(res.Bars) != len(bars) || len(res.Equity) != len(bars) {
			t.Fatalf("mode %s length mismatch", mode)
		}
		if len(res.Signals) == 0 {
			t.Fatalf("mode %s expected resonance signals on swing data", mode)
		}
		if res.Summary.TradeCount == 0 {
			t.Fatalf("mode %s expected at least 1 trade", mode)
		}
	}
}

func TestStopLossTriggersConservativelyOnGapOrIntradayLow(t *testing.T) {
	bars := syntheticSwingBars(260)
	pNoSL := DefaultParams()
	pNoSL.TradeMode = ModeRightOnly
	pNoSL.AllowShort = true
	pNoSL.RegimeFilter = false
	pNoSL.LongExitRule = ExitRuleFastMid
	pNoSL.ExitConfirmBars = 1
	pNoSL.StopLossPct = 0

	resNoSL, err := RunBacktest(bars, pNoSL)
	if err != nil {
		t.Fatalf("no-SL failed: %v", err)
	}
	if len(resNoSL.Trades) == 0 {
		t.Fatalf("expected at least 1 trade in no-SL baseline")
	}

	// Inject an intraday adverse spike on the first trade's holding bar
	spiked := make([]Bar, len(bars))
	copy(spiked, bars)
	tr := resNoSL.Trades[0]
	hitIdx := tr.EntryIndex + 1
	if hitIdx < len(spiked) {
		if tr.Side == "long" {
			spiked[hitIdx].Low = tr.EntryPrice * 0.90
		} else {
			spiked[hitIdx].High = tr.EntryPrice * 1.10
		}
	}

	pWithSL := pNoSL
	pWithSL.StopLossPct = 3.0
	resWithSL, err := RunBacktest(spiked, pWithSL)
	if err != nil {
		t.Fatalf("with-SL failed: %v", err)
	}
	if resNoSL.Summary.StopLossCount != 0 {
		t.Fatalf("no-SL StopLossCount = %d, want 0", resNoSL.Summary.StopLossCount)
	}
	if resWithSL.Summary.StopLossCount == 0 {
		t.Fatalf("expected tight 3%% stop loss to trigger on adverse intraday spike")
	}
}

func TestLongOnlyDisablesShortPositions(t *testing.T) {
	bars := syntheticSwingBars(200)
	p := DefaultParams()
	p.AllowShort = false
	res, err := RunBacktest(bars, p)
	if err != nil {
		t.Fatalf("RunBacktest failed: %v", err)
	}
	if res.Summary.Short.Trades != 0 {
		t.Fatalf("expected 0 short trades when AllowShort=false, got %d", res.Summary.Short.Trades)
	}
	for _, pt := range res.Equity {
		if pt.Position < 0 {
			t.Fatalf("found negative position %d when AllowShort=false", pt.Position)
		}
	}
}
