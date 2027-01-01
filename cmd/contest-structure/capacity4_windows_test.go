//go:build stage4capacity

// Timing only. Run explicitly from the workspace root with the locally built
// test binary. There is no queue/write path, no ranking output and no search.
package main

import (
	"fmt"
	"math"
	t "quantsaas/internal/saas/contesttrain"
	r "quantsaas/internal/saas/reversal"
	s "quantsaas/internal/saas/structures"
	v "quantsaas/internal/universe"
	u "quantsaas/internal/universe/structure"
	"testing"
	"time"
)

func timedInput() (*origin, *s.Library, *s.Article) {
	o := verified()
	var reply struct {
		Run struct {
			Kind, Status, Digest string
			Done, Total          int
		}
		Structure s.Digest
	}
	official("runs/3/summary", &reply)
	x := reply.Structure
	assert(reply.Run.Status == "completed" && reply.Run.Kind == "structure" && reply.Run.Done == 861 && reply.Run.Total == 861 && x.ArchiveID == "525e69d51cd26f91e4bc57f3ea3e76d90a03f6fdb5849a83d1750eaa53be8ff7", "unexpected #3")
	l, a, e := s.Open(x.ArchiveID)
	must(e)
	assert(l.Source == x && x.Rules == 860 && x.Tests == 171974 && o.idx.Valid() && x.From == s.Epoch && x.To == s.End, "timing input")
	return o, l, a
}

// Keep just the price and execution data. All references to the label fields
// in the input archive are excluded from the account workload.
type quote4 struct {
	open, high, low, close, upper, lower, split, div float64
	volume                                           int64
}

func (q quote4) price(id string) v.Price {
	return v.Price{Symbol: id, Market: "TW", Open: q.open, High: q.high, Low: q.low, Close: q.close,
		FX: 1, Tradable: true, Volume: q.volume, Upper: q.upper, Lower: q.lower, Split: q.split, Dividend: q.div}
}
func tape4(o *origin, width int) []quote4 {
	data := make([]quote4, width*r.Days)
	count := 0
	for i, m := range o.idx.Members[:width] {
		bars, e := o.view.Series(m)
		must(e)
		orig, e := t.Load(t.Root, t.ArchiveOwner, o.quotes.Members[i])
		must(e)
		tape := o.tape(i, bars)
		j := 0
		for _, q := range orig.Bars {
			if q.C == 0 {
				continue
			}
			y := tape[j]
			j++
			assert(y.T == q.I && q.I >= 0 && q.I < r.Days && q.Volume >= 0, "session")
			data[q.I*width+i] = quote4{q.O, q.H, q.L, q.C, y.Upper, y.Lower, y.Share, y.Dividend, q.Volume}
			if q.I >= r.Warm {
				count++
			}
		}
	}
	assert(width != r.Stocks || count == r.Quoted, "timed quote count")
	return data
}
func budget4(n int) v.Plan {
	// Small generic graph solely to time the existing complete account path.
	return v.Plan{Capital: 1e6, Lot: 1, Execution: "open", Rates: map[string]v.Rates{"TW": {Buy: u.Commission, Sell: u.Commission, Tax: u.Tax}}, Slippage: u.Slip,
		Benchmark: "capacity", Gap: "reject", Overlap: "reject",
		Nodes: []v.Expr{{ID: "c", Op: "close"}, {ID: "o", Op: "open"}, {ID: "one", Op: "constant", Value: 1},
			{ID: "up", Op: "gt", Args: []string{"c", "o"}}, {ID: "down", Op: "lt", Args: []string{"c", "o"}},
			{ID: "order", Op: "return", Args: []string{"c"}, N: 20}},
		Routes:     []v.Route{{When: "one", Model: v.Model{Rule: "or", Missing: "skip", Engines: []v.Engine{{Entry: "and", Exit: "or", Factors: []v.Factor{{Entry: "up", Exit: "down"}}}}}}},
		Allocation: v.Allocation{Score: "order", Weight: "one", Exposure: "one", Limit: n, Compare: "eligible", Shortage: "redistribute", Schedule: "daily"}}
}
func fullBook4(o *origin, data []quote4, width, end, n int) {
	b, e := v.NewBook(budget4(n), false)
	must(e)
	f := v.Frame{Bars: make([]v.Price, 0, width)}
	start := time.Now()
	var warm time.Duration
	for day, d := range o.idx.Calendar[:end] {
		f.Day = d
		f.Bars = f.Bars[:0]
		for j, q := range data[day*width : (day+1)*width] {
			if q.close != 0 {
				f.Bars = append(f.Bars, q.price(o.idx.Members[j].Symbol))
			}
		}
		if day < r.Warm {
			must(b.Warm(f))
			continue
		}
		if day == r.Warm {
			warm = time.Since(start)
		}
		must(b.Step(f, 1))
	}
	z := b.Result()
	assert(z.Days == end-r.Warm && z.Trades > 0 && z.First == s.Epoch && z.Last == o.idx.Calendar[end-1] && len(z.LedgerDigest) == 64 && z.Equity > 0 && !math.IsInf(z.Equity, 0), "incomplete account workload")
	elapsed := time.Since(start)
	fmt.Printf("book width=%d days=%d n=%d warm_s=%.4f account_s=%.4f total_s=%.4f\n", width, z.Days, n, warm.Seconds(), (elapsed - warm).Seconds(), elapsed.Seconds())
}
func TestCapacity4Book(t *testing.T) {
	defer protect()()
	o, _, _ := timedInput()
	fullBook4(o, tape4(o, 64), 64, r.Warm+40, 10)
	start := time.Now()
	data := tape4(o, r.Stocks)
	fmt.Printf("tape_s=%.4f quotes=%d\n", time.Since(start).Seconds(), r.Quoted)
	for _, n := range []int{10, 50} {
		fullBook4(o, data, r.Stocks, r.Days, n)
	}
}
