package main

import (
	"math"
	"testing"

	r "quantsaas/internal/saas/reversal"
	s "quantsaas/internal/saas/structures"
	u "quantsaas/internal/universe/structure"
)

func precisionFixture(n, offset int) stock {
	x := stock{b: make([]r.Bar, n), index: make([]uint8, n)}
	for j := 0; j < n; j++ {
		x.b[j] = r.Bar{Time: uint16(j + offset), O: 100, C: 100}
		x.index[j] = 11
	}
	return x
}

func TestPrecisionWindowCoverage(t *testing.T) {
	// Only stock 1 has the same stratum before the entry window and complete dates.
	p := calendarPlan{visits: make([][]calendarVisit, 5)}
	pool := make(map[calendarBucket][]calendarRef)
	var focus []calendarFocal
	for k := 0; k < 5; k++ {
		x := precisionFixture(32-k, k)
		switch k {
		case 0:
			x.turns = []s.Span{{Start: 10, Peak: 18}, {Start: 4, Peak: 25}, {Start: 20, Peak: 29}, {Start: 10, Peak: 19, Missing: 1}}
		case 1:
			x.index[9] = 8 // changing the event-day stratum has no effect
		case 2:
			x.index[3] = 255
		case 3:
			x.b[18].Flags = r.Uncertain
		case 4:
			for j := 9; j < len(x.b); j++ {
				x.b[j].Time++
			}
		}
		p.addStock(k, &x, pool, &focus)
	}
	p.assign(pool, focus)
	if p.cover != (calendarCover{Spans: 4, Boundary: 2, Missing: 1, Comparable: 1, Alternatives: 1}) {
		t.Fatal(p.cover)
	}
	if len(p.visits[0]) != 1 || len(p.visits[1]) != 1 || !p.visits[0][0].own || p.visits[1][0] != (calendarVisit{0, 9, 17, false}) {
		t.Fatal(p.visits)
	}
	if p.cases[0] != (calendarCase{10, 8, 1}) {
		t.Fatal(p.cases)
	}
}

func TestPrecisionNoSelfAndMissing(t *testing.T) {
	p := calendarPlan{visits: make([][]calendarVisit, 1)}
	pool := make(map[calendarBucket][]calendarRef)
	var focus []calendarFocal
	x := precisionFixture(100, 0)
	x.turns = []s.Span{{Start: 10, Peak: 15}, {Start: 30, Peak: 35}, {Start: 50, Peak: 55}, {Start: 70, Peak: 75}}
	x.index[5] = 255
	x.b[27].Flags = r.Uncertain
	for j := 58; j < len(x.b); j++ {
		x.b[j].Time++
	}
	p.addStock(0, &x, pool, &focus)
	p.assign(pool, focus)
	if p.cover != (calendarCover{Spans: 4, History: 1, Flagged: 1, Interrupted: 1, NoPeer: 1}) || len(p.visits[0]) > 0 {
		t.Fatal(p.cover, p.visits)
	}
}

func TestPrecisionDatesAndPrices(t *testing.T) {
	x := precisionFixture(25, 0)
	x.b[12].O = 103
	x.b[18].O = 95
	f := eventSeries{}
	days := make([]u.PositionDay, 25)
	sig := make([]u.Signal, 25)
	days[12].Buy = true
	days[18].Sell = true
	f.prepare(x.b, 0, days, sig)
	got := timingBins(&f, x.b, []u.Trade{{In: 12, Out: 18}}, 11, 15)
	if got != (precisionBins{1, 1, 1, 0, 0, 1, 0, 0, 1}) {
		t.Fatal(got)
	}
	got = timingBins(&f, x.b, []u.Trade{{In: 12, Out: 18, Partial: true}}, 11, 15)
	if got[2] != 0 {
		t.Fatal("partial exit", got)
	}
	x.b[12].O = 100
	x.b[18].O = 100
	got = timingBins(&f, x.b, []u.Trade{{In: 12, Out: 18}}, 12, 18)
	for i, n := range got {
		if n != 1 {
			t.Fatal(i, n)
		}
	}
}

func TestPrecisionEarlierSaleCannotHidePair(t *testing.T) {
	x := precisionFixture(30, 0)
	x.turns = []s.Span{{Start: 8, Peak: 10}}
	days := make([]u.PositionDay, 30)
	trades := []u.Trade{{In: 2, Out: 8}, {In: 9, Out: 13}}
	for _, tr := range trades {
		days[tr.In].Buy = true
		days[tr.Out].Sell = true
	}
	var f eventSeries
	f.prepare(x.b, 0, days, make([]u.Signal, 30))
	var result precisionSummary
	result.evaluate(&x, nil, trades, days, &f, nil)
	if result.Observed != 1 || result.Earlier != 0 || result.Complete != 1 || result.Added != 1 {
		t.Fatal(result)
	}
}

func TestPrecisionConditionalControl(t *testing.T) {
	p := calendarPlan{cases: []calendarCase{{day: 1, peers: 4}, {day: 1, peers: 1}, {day: 2, peers: 3}}}
	rows := []precisionRow{
		{own: precisionBins{1, 1, 1}, ref: precisionBins{2, 1, 1}, observed: 1, others: 4},
		{own: precisionBins{1}, observed: 1, others: 1},
		{own: precisionBins{}, ref: precisionBins{3, 3, 3}, observed: 1, others: 3},
	}
	v := precisionSummary{Complete: 1, Earlier: 1}
	v.reduce(&p, rows)
	if v.Dates != 2 || v.WithFirst != 2 || v.Conditional != 1 || v.ConditionalHit != 1 || v.ConditionalExpected != .5 || math.Abs(v.Expected[2]-1.25) > 1e-12 || v.DateHit != .5 || v.DateExpected != 1.125 {
		t.Fatal(v)
	}
}
