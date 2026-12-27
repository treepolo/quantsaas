package universe

import (
	"fmt"
	"math"
	"runtime"
	"testing"
	"time"
)

func TestDiversification(t *testing.T) {
	p := fixture()
	p.Allocation.CorrelationDays = 3
	p.Allocation.Limit = 0
	p.Allocation.Dynamic = "one"
	p.Allocation.Fraction = true
	b, e := NewBook(p, true)
	if e != nil {
		t.Fatal(e)
	}
	for i, vals := range [][]float64{{10, 5}, {11, 4}, {10, 5}, {11, 4}} {
		if e = b.Step(Frame{fmt.Sprintf("2020-01-0%d", i+1), []Price{bar("A", vals[0]), bar("B", vals[0]), bar("C", vals[1])}}, 1); e != nil {
			t.Fatal(e)
		}
	}
	v := b.Result().Ledger[3].Goal
	if v["C"] <= v["A"] || v["A"] != v["B"] || math.Abs(v["A"]+v["B"]+v["C"]-1) > 1e-10 {
		t.Fatal(v)
	}
}
func TestFullWidth(t *testing.T) {
	p := fixture()
	p.Allocation.Limit = 50
	p.Nodes = append(p.Nodes, Expr{ID: "peers", Op: "avg", Args: []string{"c"}, SameMarket: true, ExcludeSelf: true})
	b, _ := NewBook(p, false)
	bars := make([]Price, 10000)
	for i := range bars {
		bars[i] = bar(fmt.Sprint(i), float64(1+i))
	}
	var a, z runtime.MemStats
	runtime.ReadMemStats(&a)
	start := time.Now()
	for i := 1; i <= 10; i++ {
		if err := b.Step(Frame{fmt.Sprintf("2020-01-%02d", i), bars}, 1); err != nil {
			t.Fatal(err)
		}
	}
	r := b.Result()
	runtime.ReadMemStats(&z)
	if r.Stats.MaxHoldings != 50 || r.Days != 10 || math.Abs(r.Equity-100) > 1e-8 {
		t.Fatal("portfolio mismatch")
	}
	t.Logf("synthetic 10000 x 10, elapsed=%v allocated=%d MiB heap=%d MiB", time.Since(start), (z.TotalAlloc-a.TotalAlloc)>>20, z.HeapAlloc>>20)
}
