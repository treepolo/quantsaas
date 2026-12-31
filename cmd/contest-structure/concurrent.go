package main

import (
	"fmt"
	"math"

	r "quantsaas/internal/saas/reversal"
	u "quantsaas/internal/universe/structure"
)

// Retrospective controls only. Nothing below is a pricing input. Each focal
// interval gets all OTHER stocks in its stratum with the exact same dates.
// Risk and strength are fixed before the earliest admissible entry.
type calendarCover struct {
	Spans, Missing, Boundary, Interrupted, Flagged, History, NoPeer, Comparable, Alternatives int
}
type calendarRef struct {
	member, at, length uint16
}
type calendarCase struct {
	day, length, peers int
}
type calendarVisit struct {
	caseID, start, end uint16
	own                bool
}
type calendarPlan struct {
	cover  calendarCover
	cases  []calendarCase
	visits [][]calendarVisit
}
type calendarBucket struct {
	day     uint16
	stratum uint8
}
type calendarFocal struct {
	key   calendarBucket
	owner calendarRef
}

// A contiguous eleven-session margin includes both sides of each endpoint.
// 'through' counts quotes, not assumed trading days. Gaps break it.
func forwardRun(b []r.Bar, reject uint32) []int {
	n := len(b)
	through := make([]int, n)
	for k := n - 1; k >= 0; k-- {
		if b[k].Flags&reject != 0 {
			continue
		}
		through[k] = 1
		if k+1 < n && b[k].Time+1 == b[k+1].Time {
			through[k] += through[k+1]
		}
	}
	return through
}
func (p *calendarPlan) addStock(j int, x *stock, pool map[calendarBucket][]calendarRef, focus *[]calendarFocal) {
	b, first := x.b, x.m.Start
	good := forwardRun(b, r.Uncertain)
	uninterrupted := forwardRun(b, 0)
	// A call to x.index[k] uses only the risk and strength ranks as of k-1.
	for k := first; k+11 < len(b); k++ {
		if x.index[k] >= 50 || good[k] < 12 {
			continue
		}
		key := calendarBucket{b[k+5].Time, x.index[k]}
		pool[key] = append(pool[key], calendarRef{uint16(j), uint16(k + 5), uint16(good[k] - 11)})
	}
	for _, t := range x.turns {
		p.cover.Spans++
		a, e := t.Start, t.Peak
		n := e - a
		if t.Missing != 0 || uninterrupted[a] < n+1 {
			p.cover.Missing++
			continue
		}
		if a-5 < first || e+5 >= len(b) {
			p.cover.Boundary++
			continue
		}
		if uninterrupted[a-5] < n+11 {
			p.cover.Interrupted++
			continue
		}
		if good[a-5] < n+11 {
			p.cover.Flagged++
			continue
		}
		if x.index[a-5] >= 50 {
			p.cover.History++
			continue
		}
		key := calendarBucket{b[a].Time, x.index[a-5]}
		*focus = append(*focus, calendarFocal{key, calendarRef{uint16(j), uint16(a), uint16(n)}})
	}
}
func (p *calendarPlan) assign(pool map[calendarBucket][]calendarRef, focus []calendarFocal) {
	for _, f := range focus {
		list := pool[f.key]
		n := f.owner.length
		others, own := 0, 0
		for _, v := range list {
			if v.length < n {
				continue
			}
			if v.member == f.owner.member {
				own++
			} else {
				others++
			}
		}
		assert(own == 1, "missing calendar subject")
		if others == 0 {
			p.cover.NoPeer++
			continue
		}
		idx := len(p.cases)
		assert(idx < 65536, "calendar table")
		p.cases = append(p.cases, calendarCase{int(f.key.day), int(n), others})
		p.cover.Comparable++
		p.cover.Alternatives += others
		for _, v := range list {
			if v.length < n {
				continue
			}
			p.visits[v.member] = append(p.visits[v.member], calendarVisit{uint16(idx), v.at, v.at + n, v.member == f.owner.member})
		}
	}
	c := p.cover
	assert(c.Spans == c.Missing+c.Boundary+c.Interrupted+c.Flagged+c.History+c.NoPeer+c.Comparable, "calendar counts")
}
func (w *world) calendarPlan() calendarPlan {
	p := calendarPlan{visits: make([][]calendarVisit, w.size)}
	pool := make(map[calendarBucket][]calendarRef)
	var focus []calendarFocal
	for j := 0; j < w.size; j++ {
		if j%64 == 0 {
			w.block(j)
		}
		x := w.stock(j, false)
		p.addStock(j, &x, pool, &focus)
	}
	p.assign(pool, focus)
	return p
}

// Independently nearest buy/sell, both in one complete position, then
// simultaneous timing errors <=0, 1, 3 sessions and price errors <=1, 3, 5%.
// The complete pair minimises total date distance; NEVER fit to prices.
type precisionBins [9]uint16
type precisionRow struct {
	ref              precisionBins
	own              precisionBins
	observed, others uint16
}
type precisionSummary struct {
	ID                                                       string
	Coverage                                                 calendarCover
	Stocks, Closed, Open, Observed, Earlier, Complete, Added int
	Actual                                                   precisionBins
	Expected                                                 [9]float64
	Conditional, ConditionalHit, WithFirst, WithFirstHit     int
	ConditionalExpected                                      float64
	Dates, MaxDateHits                                       int
	DateHit, DateExpected                                    float64
}

func timingBins(series *eventSeries, b []r.Bar, trades []u.Trade, i, j int) precisionBins {
	var x precisionBins
	if series.before[i] >= 0 {
		x[0] = 1
	}
	if series.after[j] >= 0 {
		x[1] = 1
	}
	if x[0]+x[1] != 2 {
		return x
	}
	a, z := paired(trades, b, i, j)
	if a < 0 {
		return x
	}
	x[2] = 1
	dt := max(gapSessions(b, i, a), gapSessions(b, j, z))
	ep := max(math.Abs(b[a].O/b[i].C-1), math.Abs(b[z].O/b[j].C-1))
	for k, v := range [...]int{0, 1, 3} {
		if dt <= v {
			x[3+k] = 1
		}
	}
	for k, v := range [...]float64{.01, .03, .05} {
		if ep <= v+1e-12 {
			x[6+k] = 1
		}
	}
	return x
}
func (s *precisionSummary) evaluate(x *stock, visits []calendarVisit, trades []u.Trade, d []u.PositionDay, f *eventSeries, rows []precisionRow) {
	for _, t := range x.turns {
		i, j := t.Start, t.Peak
		if t.Missing > 0 || d[j].BlockedBars != d[i].BlockedBars {
			continue
		}
		s.Observed++
		hit := timingBins(f, x.b, trades, i, j)
		if hit[2] == 0 {
			continue
		}
		s.Complete++
		// Count separately in case a previous sale is closer to a short span.
		if f.after[j] > i {
			s.Earlier++
		} else {
			s.Added++
		}
	}
	for _, v := range visits {
		i, j := int(v.start), int(v.end)
		result := timingBins(f, x.b, trades, i, j)
		row := &rows[v.caseID]
		if v.own {
			row.own = result
			row.observed++
			continue
		}
		row.others++
		for k, n := range result {
			row.ref[k] += n
		}
	}
}
func (s *precisionSummary) reduce(p *calendarPlan, rows []precisionRow) {
	s.Coverage = p.cover
	byDate := [r.Days]struct {
		n, hit   int
		expected float64
	}{}
	for j, item := range p.cases {
		row := rows[j]
		n := float64(item.peers)
		assert(row.observed == 1 && int(row.others) == item.peers && n > 0, "calendar controls")
		for k, a := range row.own {
			s.Actual[k] += a
			s.Expected[k] += float64(row.ref[k]) / n
		}
		if row.own[0] > 0 {
			s.WithFirst++
			s.WithFirstHit += int(row.own[2])
			if row.ref[0] > 0 {
				s.Conditional++
				s.ConditionalHit += int(row.own[2])
				s.ConditionalExpected += float64(row.ref[2]) / float64(row.ref[0])
			}
		}
		v := &byDate[item.day]
		v.n++
		v.hit += int(row.own[2])
		v.expected += float64(row.ref[2]) / n
	}
	for _, v := range byDate {
		if v.n > 0 {
			s.Dates++
			s.DateHit += float64(v.hit) / float64(v.n)
			s.DateExpected += v.expected / float64(v.n)
			s.MaxDateHits = max(s.MaxDateHits, v.hit)
		}
	}
	assert(s.Complete == s.Added+s.Earlier && int(s.Actual[2]) <= s.Complete && s.WithFirstHit == int(s.Actual[2]), "calendar pair count")
}
func (o *origin) timingControls(size int, labels []string) {
	refs := seriesRefs(labels)
	w := o.open(size, nil)
	defer w.close()
	p := w.calendarPlan()
	if size == r.Stocks {
		assert(p.cover.Spans == 27992 && p.cover.Missing == 2662 && p.cover.Comparable > 0, "training window bounds")
	}
	var buf work
	buf.setup()
	var f eventSeries
	const tile = 24
	for first := 0; first < len(refs); first += tile {
		a := refs[first:min(len(refs), first+tile)]
		summaries := make([]precisionSummary, len(a))
		masks := make([]masks, len(a))
		table := make([][]precisionRow, len(a))
		for k, v := range a {
			summaries[k].ID = v.id
			masks[k] = v.load()
			table[k] = make([]precisionRow, len(p.cases))
		}
		for j := 0; j < size; j++ {
			if j%64 == 0 {
				w.block(j)
			}
			x := w.stock(j, true)
			sig, days := buf.signals[:len(x.b)], buf.days[:len(x.b)]
			for k, m := range masks {
				m.recoverSignal(x.m.From, x.m.Start, sig)
				t, tail := u.Replay(x.tape, x.m.Start, sig, days, buf.trades)
				f.prepare(x.b, x.m.Start, days, sig)
				s := &summaries[k]
				s.Stocks++
				s.Closed += len(t)
				if tail.Holding {
					s.Open++
				}
				s.evaluate(&x, p.visits[j], t, days, &f, table[k])
			}
		}
		for j, v := range summaries {
			v.reduce(&p, table[j])
			if size != r.Stocks {
				continue
			}
			var original eventLedger
			read("events-"+a[j].label+"-"+v.ID+".json", &original)
			assert(original.ID == v.ID && original.Stocks == v.Stocks && original.Trades == v.Closed && original.Open == v.Open && original.Overall.Spans == v.Observed && original.Overall.Hit[2] == v.Earlier, "calendar reconciliation "+v.ID)
			save("precision-"+a[j].label+"-"+v.ID+".json", v)
		}
	}
	fmt.Printf("calendar controls %d rules, %d stocks, %d windows, %d alternatives\n", len(refs), size, p.cover.Comparable, p.cover.Alternatives)
}
