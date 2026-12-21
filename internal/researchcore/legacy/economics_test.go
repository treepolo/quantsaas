package legacy

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"os"
	c "quantsaas/internal/researchcore"
	old "quantsaas/internal/resonance"
	"testing"
)

func TestFrozenEconomics(t *testing.T) {
	root := os.Getenv("S6ROOT")
	strict := os.Getenv("S6STRICT") == "1"
	if root == "" {
		if strict {
			t.Fatal("S6ROOT required")
		}
		t.Skip("requires independent local snapshot")
	}
	var src struct {
		Models []struct {
			ID        int
			Kind, Key string
			Params    old.Params
		}
		Series map[string]json.RawMessage
	}
	read(t, root, "input.json", &src)
	seen := map[int]bool{}
	var missing []int
	matched, signals, trades, events := 0, 0, 0, 0
	for _, m := range src.Models {
		if seen[m.ID] {
			t.Fatal("duplicate record", m.ID)
		}
		seen[m.ID] = true
		t.Run(fmt.Sprint(m.ID), func(t *testing.T) {
			var rows []old.Bar
			var plan c.Plan
			var err error
			if m.Kind == "futures" {
				var fb []old.FuturesBar
				if err := json.Unmarshal(src.Series[m.Key], &fb); err != nil {
					t.Fatal(err)
				}
				rows = old.FuturesBarsToStdBars(fb)
				plan, err = ImportFutures(m.Params)
				m.Params.LongLeverage, m.Params.ShortLeverage, m.Params.AnnualDragPct, m.Params.DividendYieldPct = 1, 1, 0, 0
			} else {
				if e := json.Unmarshal(src.Series[m.Key], &rows); e != nil {
					t.Fatal(e)
				}
				plan, err = Import(m.Params)
			}
			// Frozen JSON omits the causal next target. Verify serialized legacy output
			// before using the rerun for that field and the unarchived summary.
			ref, e := old.RunBacktest(rows, m.Params)
			if e != nil {
				t.Fatal(e)
			}
			var frozen []json.RawMessage
			read(t, root, fmt.Sprintf("trace-%d.json", m.ID), &frozen)
			for i, x := range []any{ref.Equity, ref.Trades, ref.Signals} {
				raw, e := json.Marshal(x)
				if e != nil || !bytes.Equal(raw, frozen[i]) {
					t.Fatal("frozen reference mismatch", i, e)
				}
			}
			signals += len(ref.Signals)
			if err != nil {
				missing = append(missing, m.ID)
				if strict {
					t.Fatal(err)
				}
				t.Skip(err)
			}
			bars := make([]c.Bar, len(rows))
			for i, x := range rows {
				bars[i] = c.Bar{Time: x.TimeMs / 1000, Open: x.Open, High: x.High, Low: x.Low, Close: x.Close, Volume: x.Volume}
			}
			got, e := c.Run(plan, bars)
			if e != nil {
				t.Fatal(e)
			}
			if len(got.Points) != len(ref.Equity) || len(rows) != len(got.Points) {
				t.Fatal("bar count")
			}
			checkEconomics(t, plan, rows, ref, got)
			if !t.Failed() {
				matched++
				trades += len(ref.Trades)
				events += len(got.Events)
			}
		})
	}
	if len(seen) != 33 {
		t.Error("expected 33 records", len(seen))
	}
	t.Logf("matched=%d trades=%d events=%d frozen markers=%d missing=%v", matched, trades, events, signals, missing)
}

func checkEconomics(t *testing.T, plan c.Plan, rows []old.Bar, ref old.BacktestResult, got c.Result) {
	t.Helper()
	r2 := func(x float64) float64 { return math.Round(x*100) / 100 }
	r4 := func(x float64) float64 { return math.Round(x*10000) / 10000 }
	byTime := map[int64]int{}
	for i, x := range got.Points {
		w := ref.Equity[i]
		byTime[x.Time] = i
		target := float64(w.NextTargetPos) * w.NextTargetWeight
		if w.NextTargetWeight == 0 {
			target = float64(w.NextTargetPos)
		}
		signed := x.NextTarget
		if math.Abs(signed) <= 1e-6 {
			signed = 0
		}
		if signed != target || x.Time*1000 != w.TimeMs {
			t.Fatalf("bar %d target %.17g want %.17g", i, signed, target)
		}
		if r4(x.Benchmark) != w.BuyHoldEquity {
			t.Fatalf("bar %d benchmark %g want %g", i, r4(x.Benchmark), w.BuyHoldEquity)
		}
	}
	var entry c.Event
	count := 0
	var gain, loss, win, net, holding float64
	for j, e := range got.Events {
		i, ok := byTime[e.Time]
		if !ok {
			t.Fatal("event outside curve", j)
		}
		if e.Reason == "settle" {
			if e.Fee != 0 || e.EquityAfter != e.EquityBefore {
				t.Fatal("settlement cost", j)
			}
		} else if plan.Full != nil {
			// In full-fill mode slippage is embedded in the fill, not charged again as a fee.
			rate := ref.Params.FeeRate
			expected := e.EquityBefore * rate
			if e.To == 0 {
				side := 1.
				if e.From < 0 && plan.Inverse == nil {
					side = -1
				}
				gross := entry.EquityBefore * (1 - rate) * (1 + side*(e.Price-entry.Price)/entry.Price)
				expected = max(0, gross*rate)
			}
			ulp := math.Nextafter(e.EquityBefore, math.Inf(1)) - e.EquityBefore
			if math.Abs(expected-e.Fee) > 4*ulp {
				t.Fatalf("event %d fee %g want %g", j, e.Fee, expected)
			}
		} else {
			before := e.EquityBefore
			if j > 0 && got.Events[j-1].Time == e.Time && e.From == 0 && got.Events[j-1].To == 0 {
				before = got.Events[j-1].EquityBefore
			}
			fee := math.Abs(e.To-e.From) * before * (ref.Params.FeeRate + ref.Params.SlippageRate)
			// Verify the cost identity in floating arithmetic; all visible fields
			// and branch decisions below still require exact agreement.
			ulp := math.Nextafter(before, math.Inf(1)) - before
			if math.Abs(fee-e.Fee) > 4*ulp || math.Abs(e.EquityBefore-e.Fee-e.EquityAfter) > 4*ulp {
				t.Fatalf("event %d cost %g want %g", j, e.Fee, fee)
			}
		}
		if e.From == 0 && e.To != 0 {
			entry = e
		}
		if e.From == 0 || e.To != 0 && e.Reason != "settle" {
			continue
		}
		if count >= len(ref.Trades) {
			t.Fatal("extra trade", count)
		}
		w := ref.Trades[count]
		a := byTime[entry.Time]
		side := "long"
		if entry.To < 0 {
			side = "short"
		}
		entryPx, exitPx := rows[a].Open, rows[i].Open
		base := entry.EquityAfter
		eq := e.EquityAfter
		if plan.End == "liquidate" {
			base = entry.EquityBefore
			entryPx, exitPx = entry.Price, e.Price
		} else if e.Reason == "settle" {
			exitPx = rows[i].Close
			eq = r4(eq)
		} else if j+1 < len(got.Events) && got.Events[j+1].Time == e.Time && got.Events[j+1].From == 0 {
			// Legacy reversal records account for both legs in one net rebalance.
			eq = got.Events[j+1].EquityAfter
		}
		ret := r2((eq/base - 1) * 100)
		if w.TradeID != count+1 || w.EntryIndex != a || w.ExitIndex != i || w.HoldBars != i-a || w.Side != side || w.EntryPrice != r4(entryPx) || w.ExitPrice != r4(exitPx) || w.ReturnPct != ret {
			t.Fatalf("trade %d %s [%d,%d] prices %g/%g net %g want %s [%d,%d] %g/%g %g", count, side, a, i, r4(entryPx), r4(exitPx), ret, w.Side, w.EntryIndex, w.ExitIndex, w.EntryPrice, w.ExitPrice, w.ReturnPct)
		}
		net += ret
		holding += float64(i - a)
		if ret > 0 {
			gain += ret
			win++
		} else {
			loss -= ret
		}
		count++
	}
	last := got.Points[len(got.Points)-1]
	years := float64(last.Time-got.Points[0].Time) / (365.25 * 86400)
	total := (r4(last.Equity) - 1) * 100
	bench := (r4(last.Benchmark) - 1) * 100
	annual := r2((math.Pow(r4(last.Equity), 1/years) - 1) * 100)
	sum := ref.Summary
	if count > 0 {
		pf := 0.
		if loss > 0 {
			pf = r2(gain / loss)
		} else if gain > 0 {
			pf = 99.99
		}
		n := float64(count)
		if sum.WinRate != r4(win/n) || sum.AvgReturnPct != r2(net/n) || sum.AvgHoldBars != r2(holding/n) || sum.ProfitFactor != pf {
			t.Fatalf("trade stats win=%g avg=%g duration=%g PF=%g want %g %g %g %g", r4(win/n), r2(net/n), r2(holding/n), pf, sum.WinRate, sum.AvgReturnPct, sum.AvgHoldBars, sum.ProfitFactor)
		}
	}
	if count != len(ref.Trades) || count != sum.TradeCount || r2(total) != sum.TotalReturnPct || r2(bench) != sum.BuyHoldReturnPct || r2(total-bench) != sum.ExcessReturnPct || annual != sum.AnnualizedReturnPct || r2(-got.MaxDrawdown*100) != sum.MaxDrawdownPct {
		t.Fatalf("summary %d %g %g %g %g %g want %d %g %g %g %g %g", count, r2(total), r2(bench), r2(total-bench), annual, r2(-got.MaxDrawdown*100), sum.TradeCount, sum.TotalReturnPct, sum.BuyHoldReturnPct, sum.ExcessReturnPct, sum.AnnualizedReturnPct, sum.MaxDrawdownPct)
	}
}
