package main

import (
	"math"
	r "quantsaas/internal/saas/reversal"
	s "quantsaas/internal/saas/structures"
	u "quantsaas/internal/universe/structure"
	"testing"
)

func TestEpisodeReference(t *testing.T) {
	const n = 71
	x := stock{b: make([]r.Bar, n)}
	x.m.Start = 2
	d, z := make([]u.PositionDay, n), make([]u.Signal, n)
	for j := range n {
		x.b[j].Time = uint16(j)
		x.b[j].C = 100 + float64(j)
		x.b[j].O = x.b[j].C
		if j >= 31 {
			x.b[j].Time += 3
		}
		if j >= 53 {
			d[j].BlockedBars = 1
		}
		z[j].Ready = true
	}
	v := []u.Trade{{In: 4, Out: 12}, {In: 17, Out: 25}, {In: 29, Out: 34}, {In: 39, Out: 47, Partial: true}, {In: 57, Out: 67}}
	for _, a := range v {
		d[a.In].Buy = true
		d[a.Out].Sell = true
	}
	var f eventSeries
	f.prepare(x.b, x.m.Start, d, z)
	for length := 1; length < n; length++ {
		var want boundary
		for i := x.m.Start; i+length < n; i++ {
			j := i + length
			ok := true
			for k := i + 1; k <= j; k++ {
				if x.b[k].Time != x.b[k-1].Time+1 || d[k].BlockedBars != d[k-1].BlockedBars {
					ok = false
				}
			}
			if !ok {
				continue
			}
			want.n++
			a, b, q := false, false, false
			nearest, dist := -1, 6.
			for _, tr := range v {
				left := math.Abs(float64(x.b[tr.In].Time) - float64(x.b[i].Time))
				right := math.Abs(float64(x.b[tr.Out].Time) - float64(x.b[j].Time))
				if left <= 5 {
					a = true
				}
				if right <= 5 {
					b = true
					if right < dist {
						dist = right
						nearest = tr.Out
					}
				}
				if left <= 5 && right <= 5 && !tr.Partial && tr.In < j && tr.Out > i {
					q = true
				}
			}
			if a {
				want.hit[0]++
			}
			if b {
				want.hit[1]++
			}
			if q && nearest > i {
				want.hit[2]++
			}
		}
		if got := f.enumerate(&x, d, v, length); got != want {
			t.Fatalf("duration=%d got %v want %v", length, got, want)
		}
	}
}
func TestEpisodeExclusion(t *testing.T) {
	x := stock{b: make([]r.Bar, 12), turns: []s.Span{{Start: 0, Peak: 11, Group: 1}, {Start: 0, Peak: 10, Group: 1}, {Start: 1, Peak: 11, Group: 1}}}
	d, z := make([]u.PositionDay, 12), make([]u.Signal, 12)
	for j := range x.b {
		x.b[j].Time = uint16(j)
		x.b[j].C = 100 + float64(j)
		x.b[j].O = x.b[j].C
		d[j].CumExposure = float64(j)
		d[j].ExposureBars = j
		z[j].Ready = true
	}
	d[1].Buy = true
	d[11].Sell = true
	var b eventLedger
	b.measure(&x, d, z, []u.Trade{{In: 1, Out: 11}}, &eventSeries{})
	a := b.Overall
	if a.Spans != 3 || a.Comparable != 2 || a.Alternatives != 2 || a.Hit != [3]int{3, 3, 3} || a.Expected != [3]float64{2, 2, 2} || b.Groups != 1 || b.EqualHit != 1 || b.EqualExpected != 1 || b.EqualCapture != 1 || a != b.Band[0] {
		t.Fatal(b)
	}
	if bandFor(.5) != 1 || bandFor(1) != 2 || bandFor(2) != 3 {
		t.Fatal("band bounds")
	}
}
func TestEpisodeMiss(t *testing.T) {
	x := stock{b: make([]r.Bar, 20), turns: []s.Span{{Start: 0, Peak: 2, Group: 1}, {Start: 2, Peak: 5, Group: 1}, {Start: 5, Peak: 11, Group: 1}, {Start: 13, Peak: 17, Group: 2, Missing: 1}}}
	d, sig := make([]u.PositionDay, 20), make([]u.Signal, 20)
	m := masks{on: []uint64{1 << 3}, target: []uint64{1<<3 | 1<<4}, off: []uint64{1 << 5}, ready: []uint64{63}}
	m.recoverSignal(0, 0, sig)
	sig[5].Ready = false
	for i := range x.b {
		x.b[i].Time = uint16(i)
		x.b[i].C = 100 + float64(i)
	}
	var r eventLedger
	r.measure(&x, d, sig, nil, &eventSeries{})
	a := r.Overall
	if a.Spans != 3 || a.NoEntry != 1 || a.NoData != 1 || a.NoTarget != 1 || r.Excluded != 1 || a.Participated != 0 || r.Groups != 1 {
		t.Fatal(a)
	}
}
