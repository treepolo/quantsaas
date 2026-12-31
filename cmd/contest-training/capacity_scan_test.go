//go:build capacity && windows

package main

import (
	"fmt"
	u "quantsaas/internal/universe"
	"runtime"
	"testing"
	"time"
)

// Time the existing general-purpose evaluator, excluding HTTP, labels,
// candidate scoring, path details and persistence. No new study is created.
func TestCapacityScan(t *testing.T) {
	a := loadSample(t)
	frames := make([]u.Frame, len(a.Calendar))
	for d, day := range a.Calendar {
		frames[d].Day = day
	}
	bars := 0
	for j := 0; j < 96; j++ {
		s := a.Stocks[j*len(a.Stocks)/96]
		name := fmt.Sprint(j)
		for i, d := range s.Days {
			frames[d].Bars = append(frames[d].Bars, u.Price{Symbol: name, Open: s.O[i], High: s.H[i], Low: s.L[i], Close: s.C[i]})
			bars++
		}
	}
	for _, n := range []int{1, 8, 24} {
		nodes := []u.Expr{{ID: "c", Op: "close"}, {ID: "a", Op: "ema", N: 12, Args: []string{"c"}}, {ID: "b", Op: "ema", N: 26, Args: []string{"c"}}, {ID: "dif", Op: "sub", Args: []string{"a", "b"}}}
		for j := 0; j < n; j++ {
			sig, h := fmt.Sprint("s", j), fmt.Sprint("h", j)
			nodes = append(nodes, u.Expr{ID: sig, Op: "ema", N: 2 + (j*103+7)%239, Args: []string{"dif"}}, u.Expr{ID: h, Op: "sub", Args: []string{"dif", sig}})
		}
		runtime.GC()
		start := time.Now()
		ev, err := u.NewEventScan(nodes, u.EventSpec{Trigger: "h0", Horizon: 1, Direction: "up"})
		check(t, err)
		ev.Start = "2013-01-01"
		check(t, ev.Add(frames))
		t.Logf("EventScan.Add %d bars %d triples shared DIF %.4fs", bars, n, time.Since(start).Seconds())
	}
}
