package api

import (
	"fmt"
	core "quantsaas/internal/researchcore"
	u "quantsaas/internal/universe"
	"testing"
)

func TestUniverseBridge(t *testing.T) {
	a := core.Cond{Op: ">", Left: core.Input{Kind: "close"}, Right: core.Input{Kind: "ema", Period: 3}}
	z := a
	z.Op = "<="
	p := core.Plan{Models: []core.Model{{Engines: []core.Engine{{Factors: []core.Factor{{Entry: a, Exit: z}}}}}}}
	v, e := translateSignals(p)
	if e != nil {
		t.Fatal(e)
	}
	v.Routes[0].Model.Missing = "skip"
	one := v.Routes[0].When
	b, e := u.NewBook(u.Plan{Nodes: v.Nodes, Routes: v.Routes, Capital: 100, Gap: "cash", Overlap: "reject", Allocation: u.Allocation{Score: one, Weight: one, Exposure: one, Schedule: "daily", Compare: "eligible", Shortage: "cash"}}, true)
	if e != nil {
		t.Fatal(e)
	}
	var bars []core.Bar
	for i, price := range []float64{10, 6, 8.2, 11, 3, 2, 5} {
		bars = append(bars, core.Bar{Time: int64(i + 1), Open: price, High: price, Low: price, Close: price})
		if e = b.Step(u.Frame{Day: fmt.Sprintf("2020-01-%02d", i+1), Bars: []u.Price{{Market: "US", Symbol: "A", Tradable: true, FX: 1, Open: price, High: price, Low: price, Close: price}}}, 1); e != nil {
			t.Fatal(e)
		}
	}
	truth, e := core.Observe(bars, a)
	if e != nil {
		t.Fatal(e)
	}
	for i, row := range b.Result().Ledger {
		if (len(row.Eligible) > 0) != (truth[i] == 1) {
			t.Fatal(i, row, truth)
		}
	}
	p.Models[0].Engines[0].Factors[0].Entry.Left.Kind = "volume"
	if _, e = translateSignals(p); e == nil {
		t.Fatal("non price")
	}
}
