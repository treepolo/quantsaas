//go:build capacity

package universe

import (
	"fmt"
	"math"
	"runtime"
	"testing"
	"time"
)

func TestFullYearWidth(t *testing.T) {
	p := fixture()
	p.Allocation.Limit = 50
	p.Nodes = append(p.Nodes, Expr{ID: "peers", Op: "avg", Args: []string{"c"}, SameMarket: true, ExcludeSelf: true})
	b, err := NewBook(p, false)
	if err != nil {
		t.Fatal(err)
	}
	bars := make([]Price, 10000)
	for i := range bars {
		bars[i] = bar(fmt.Sprint(i), float64(1+i))
	}
	var a, z runtime.MemStats
	runtime.ReadMemStats(&a)
	var peak uint64
	start := time.Now()
	for i := 1; i <= 250; i++ {
		if err := b.Step(Frame{time.Date(2020, 1, i, 0, 0, 0, 0, time.UTC).Format(time.DateOnly), bars}, 1); err != nil {
			t.Fatal(err)
		}
		runtime.ReadMemStats(&z)
		peak = max(peak, z.HeapAlloc)
	}
	t.Logf("day-end sampled heap maximum=%d MiB", peak>>20)
	r := b.Result()
	runtime.ReadMemStats(&z)
	if r.Stats.MaxHoldings != 50 || r.Days != 250 || math.Abs(r.Equity-100) > 1e-8 {
		t.Fatal("portfolio mismatch")
	}
	t.Logf("synthetic 10000 x 250, elapsed=%v allocated=%d MiB heap=%d MiB", time.Since(start), (z.TotalAlloc-a.TotalAlloc)>>20, z.HeapAlloc>>20)
}
