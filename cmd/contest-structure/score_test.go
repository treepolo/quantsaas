package main

import (
	r "quantsaas/internal/saas/reversal"
	s "quantsaas/internal/saas/structures"
	u "quantsaas/internal/universe/structure"
	"testing"
)

func TestSameEpisode(t *testing.T) {
	b := make([]r.Bar, 40)
	for j := range b {
		b[j].Time = uint16(j)
		b[j].O = 10 + float64(j)
		b[j].C = b[j].O
	}
	actual := []u.Trade{{In: 4, Out: 10}, {In: 15, Out: 29}}
	if a, z := paired(actual, b, 5, 30); a != -1 || z != -1 {
		t.Fatal("mixed fills")
	}
	if a, z := paired(actual, b, 16, 31); a != 15 || z != 29 {
		t.Fatal("lost timed pair")
	}
	b[31].Time += 5
	if a, _ := paired(actual, b, 16, 31); a != -1 {
		t.Fatal("stale comparison")
	}
}
func TestEquivalentGroupWeight(t *testing.T) {
	x := stock{b: make([]r.Bar, 21), turns: []s.Span{{Start: 0, Peak: 5, Group: 1}, {Start: 1, Peak: 5, Group: 1}, {Start: 7, Peak: 14, Group: 2}, {Start: 15, Peak: 20, Group: 3, Missing: 1}}}
	d := make([]u.PositionDay, len(x.b))
	for j := range d {
		x.b[j].C = float64(10 + j)
		x.b[j].Time = uint16(j)
		d[j].CumExposure = float64(min(5, j))
		d[j].ExposureBars = min(5, j)
	}
	a := accumulator{}
	a.masks(64)
	a.capture(&x, d, nil, 64, func(k int) string { return "day" })
	a.finish(false)
	c := a.Catch
	if c.Spans != 4 || c.Groups != 3 || c.Observed != 3 || c.GroupsSeen != 2 || c.Missed != 1 || c.Participated != 2 || c.EqualGroups != .5 || a.groups[1] != 1 {
		t.Fatal(c)
	}
}
func TestSignalScope(t *testing.T) {
	w := world{}
	x := stock{b: make([]r.Bar, 2), future: []uint8{1, 3}, complete: []bool{true, false}, index: []uint8{1}, tape: []u.Session{{}}}
	x.b[1].Time = 1
	x.b[1].Role = 3
	x.base[0] = s.Count{0, 1, 0}
	w.day[0] = s.Count{3, 1, 0}
	w.groups[0][1] = s.Count{1, 1, 1}
	q := s.Tally{}
	w.step(&q, &x, 0, u.Signal{Want: true, Ready: true, Enter: true, Detect: true})
	w.step(&q, &x, 1, u.Signal{Conflict: true, Detect: true, Ready: true, Exit: true})
	if q.SameStockYear.NoPeers != 1 || q.SameDate.Base[0] != 1 || q.Peers.Base[0] != .5 || q.Peers.Hits[1] != 1 || q.AtStart != 1 || q.AtPeak != 1 || q.Detections != 2 || q.Starts != 1 || q.Conflict != 1 {
		t.Fatal(q)
	}
}
