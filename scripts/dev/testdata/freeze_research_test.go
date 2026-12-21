package resonance

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"

	"os"
	"reflect"

	"testing"
)

type S2Input struct {
	Series map[string]json.RawMessage
	Models []struct {
		ID        int
		Kind, Key string
		Params    json.RawMessage
	}
}
type S2Row struct {
	ID, N, W, Targets, Trades, Prefix              int
	Mode, Kind, Key, Hash                          string
	Changed, Static, Rejected, Normalized, Missing []string
	Diff                                           map[string]int
}

func TestFreezeResearch(t *testing.T) {
	root := os.Getenv("S6ROOT") + "/"
	b, err := os.ReadFile(root + "input.json")
	if err != nil {
		t.Fatal(err)
	}
	var x S2Input
	if err = json.Unmarshal(b, &x); err != nil {
		t.Fatal(err)
	}
	if len(x.Models) != 33 {
		t.Fatal(len(x.Models))
	}
	var out []S2Row
	for _, m := range x.Models {
		var bars []Bar
		var fb []FuturesBar
		var p Params
		var raw map[string]any
		must := func(e error) {
			if e != nil {
				t.Fatal(m.ID, e)
			}
		}
		must(json.Unmarshal(x.Series[m.Key], &bars))
		must(json.Unmarshal(m.Params, &p))
		must(json.Unmarshal(m.Params, &raw))
		fut := m.Kind == "futures"
		if fut {
			must(json.Unmarshal(x.Series[m.Key], &fb))
			bars = FuturesBarsToStdBars(fb)
		}
		run := func(q Params, n int) (BacktestResult, error) {
			if fut {
				q.LongLeverage = 1
				q.ShortLeverage = 1
				q.AnnualDragPct = 0
				q.DividendYieldPct = 0
			}
			return RunBacktest(bars[:n], q)
		}
		n := len(bars)
		a, e := run(p, n)
		must(e)
		a2, e := run(p, n)
		must(e)
		if !reflect.DeepEqual(a, a2) || len(a.Equity) != n {
			t.Fatal("repeat", m.ID)
		}
		row := S2Row{ID: m.ID, N: n, W: WarmupBars(a.Params), Mode: p.TradeMode, Kind: m.Kind, Key: m.Key, Trades: len(a.Trades), Diff: map[string]int{}}
		var conv, rt []float64
		if fut {
			conv, rt, row.W = ExtractFuturesConviction(fb, p)
			if len(conv) != n || len(rt) != n {
				t.Fatal("conv", m.ID)
			}
		}
		prev := 1.
		for i, pt := range a.Equity {
			if pt.NextTargetPos != 0 {
				row.Targets++
			}
			if fut {
				v := float64(pt.NextTargetPos) * pt.NextTargetWeight
				if pt.NextTargetWeight == 0 {
					v = float64(pt.NextTargetPos)
				}
				r := 0.
				if prev > 0 && pt.Equity > 0 {
					r = pt.Equity/prev - 1
				}
				if pt.Equity > 0 {
					prev = pt.Equity
				}
				if conv[i] != v || rt[i] != r {
					t.Fatal("bridge", m.ID, i)
				}
			}
		}
		for _, size := range []int{n / 2, n - 1} {
			short, e := run(p, size)
			must(e)
			for i, u := range short.Equity {
				v := a.Equity[i]
				if u.NextTargetPos != v.NextTargetPos || u.NextTargetWeight != v.NextTargetWeight {
					row.Prefix++
					break
				}
			}
		}
		data, e := json.Marshal([]any{a.Equity, a.Trades, a.Signals, conv, rt})
		must(e)
		must(os.WriteFile(root+fmt.Sprintf("trace-%d.json", m.ID), data, 0600))
		row.Hash = fmt.Sprintf("%x", sha256.Sum256(data))
		out = append(out, row)
	}
	result, e := json.Marshal(out)
	if e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(root+"results.json", result, 0600); e != nil {
		t.Fatal(e)
	}
}
