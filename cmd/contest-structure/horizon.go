package main

import (
	"fmt"
	r "quantsaas/internal/saas/reversal"
	u "quantsaas/internal/universe/structure"
)

// Fixed holding tests start on the signal date with no position. The execution
// tape is read here only AFTER the originally computed signals have been sealed.
var lengths = [...]int{1, 5, 10, 20, 40, 60}

const (
	closedPath uint8 = iota
	unfilled
	incomplete
	stillOpen
	rightEdge
)
const (
	gapFlag       uint8 = 8
	delayedFlag   uint8 = 16
	uncertainFlag uint8 = 32
)

type pathPoint struct {
	i     int32
	stock uint16
	cell  uint8
	flags [len(lengths)]uint8
	gain  [len(lengths)]float32
}
type pathWork struct {
	want   []u.Signal
	days   []u.PositionDay
	trades []u.Trade
}

func (w *pathWork) setup() {
	w.want = make([]u.Signal, r.Days)
	w.days = make([]u.PositionDay, r.Days)
	w.trades = make([]u.Trade, 0, 1)
}

func (w *pathWork) horizon(series []u.Session, h, last int) (float32, uint8) {
	origin := series[0].T
	end := origin + h + 1
	if end > last {
		return 0, rightEdge
	}
	// Include the expiry close and its next executable opening, and never
	// infer a fill from the last available price of a missing security.
	ix := min(h+1, len(series)-1)
	for ix > 0 && series[ix-1].T >= end {
		ix--
	}
	flag := uint8(0)
	if series[ix].T < end {
		return 0, incomplete | gapFlag
	}
	if series[ix].T != origin+ix {
		flag |= gapFlag
	}
	for j, z := range series[:ix+1] {
		w.want[j] = u.Signal{Ready: true, Enter: j == 0, Want: z.T < end-1}
		if j > 0 && z.Uncertain {
			flag |= uncertainFlag
		}
	}
	do := func(n int) ([]u.Trade, u.Tail) {
		return u.Replay(series[:n], 0, w.want[:n], w.days[:n], w.trades)
	}
	tr, tail := do(ix + 1)
	if tail.Holding && ix < len(series)-1 {
		clear(w.want[ix+1 : len(series)])
		tr, tail = do(len(series))
	}
	if tail.Holding {
		return 0, flag | stillOpen | delayedFlag
	}
	if len(tr) == 0 {
		if flag&gapFlag != 0 {
			return 0, flag | incomplete
		}
		return 0, flag | unfilled
	}
	assert(len(tr) == 1, "a diagnostic has one entry")
	t := tr[0]
	if series[t.In].T != origin+1 || series[t.Out].T != end {
		flag |= delayedFlag
	}
	if t.Gap {
		flag |= gapFlag
	}
	if t.Uncertain {
		flag |= uncertainFlag
	}
	return float32(t.Net), flag
}
func (o *origin) paths(size int) [][]pathPoint {
	rows := make([][]pathPoint, r.Days)
	for j := r.Warm; j < len(rows); j++ {
		rows[j] = make([]pathPoint, 0, size)
	}
	w := o.open(size, nil)
	defer w.close()
	var a pathWork
	a.setup()
	n := 0
	for j := range size {
		if j%64 == 0 {
			w.block(j)
		}
		x := w.stock(j, true)
		for k := x.m.Start; k < len(x.tape); k++ {
			v := pathPoint{i: int32(x.m.From + k), stock: uint16(j), cell: x.index[k]}
			for i, h := range lengths {
				v.gain[i], v.flags[i] = a.horizon(x.tape[k:], h, r.Days-1)
			}
			t := x.tape[k].T
			rows[t] = append(rows[t], v)
			n++
		}
	}
	assert(size < r.Stocks || n == r.Quoted, "missing paths")
	return rows
}

type gainCell struct {
	Sum float64
	N   int
}

func (q *gainCell) add(z float64) { q.N++; q.Sum += z }
func (q gainCell) mean() float64 {
	if q.N == 0 {
		return 0
	}
	return q.Sum / float64(q.N)
}

type fixedCohort struct {
	Window                                                                                              int
	Outcomes                                                                                            [5]int
	Gaps, Delayed, Uncertain, UnknownRisk, NoPeer, NoDate                                               int
	All, Closing, DatePool, DateDiff, Signal, Broad, Matched, Edge, ByStock, ByDay, LessDate, LessStock gainCell
	Year                                                                                                [5]gainCell
}
type cohortStats struct {
	fixedCohort
	stocks    [r.Stocks]gainCell
	dateMax   float64
	dateCount int
}

func (v *cohortStats) record(flag uint8, x float64, stock, year int, market, peers gainCell, validCell bool, current *gainCell) {
	fate := flag & 7
	v.Outcomes[fate]++
	if flag&gapFlag != 0 {
		v.Gaps++
	}
	if flag&delayedFlag != 0 {
		v.Delayed++
	}
	if flag&uncertainFlag != 0 {
		v.Uncertain++
	}
	if fate > unfilled {
		return
	}
	v.All.add(x)
	if fate == closedPath {
		v.Closing.add(x)
	}
	if market.N > 0 {
		v.DatePool.add(market.mean())
		v.DateDiff.add(x - market.mean())
	} else {
		v.NoDate++
	}
	if !validCell {
		v.UnknownRisk++
		return
	}
	if peers.N == 0 {
		v.NoPeer++
		return
	}
	v.Signal.add(x)
	v.Broad.add(market.mean())
	v.Matched.add(peers.mean())
	d := x - peers.mean()
	v.Edge.add(d)
	v.Year[year].add(d)
	v.stocks[stock].add(d)
	current.add(d)
}
func (v *cohortStats) reset(g gainCell) {
	if g.N == 0 {
		return
	}
	v.ByDay.add(g.mean())
	if v.dateCount == 0 || g.Sum > v.dateMax {
		v.dateMax = g.Sum
		v.dateCount = g.N
	}
}
func (v *cohortStats) finish(h, expected int, full bool) fixedCohort {
	v.Window = h
	c := 0
	for _, n := range v.Outcomes {
		c += n
	}
	if full {
		assert(c == expected, "diagnostic signals")
	}
	assert(v.UnknownRisk+v.NoPeer+v.Signal.N == v.All.N && v.NoDate+v.DateDiff.N == v.All.N, "control counts")
	v.LessDate = gainCell{v.Edge.Sum - v.dateMax, v.Edge.N - v.dateCount}
	top := gainCell{}
	for _, g := range v.stocks {
		if g.N == 0 {
			continue
		}
		if top.N == 0 || g.Sum > top.Sum {
			top = g
		}
		v.ByStock.add(g.mean())
	}
	v.LessStock = gainCell{v.Edge.Sum - top.Sum, v.Edge.N - top.N}
	return v.fixedCohort
}

type cohortBook struct {
	ID          string
	Start, Stop [len(lengths)]fixedCohort
}

func (m masks) fixed(label string, calendar []string, rows [][]pathPoint, ref maskRef, full bool) cohortBook {
	const K = len(lengths)
	z := cohortBook{ID: label}
	var start, stop [K]cohortStats
	for t, day := range rows {
		if len(day) == 0 {
			continue
		}
		// A date with no transition has no treated row.
		on, off := false, false
		for i := range day {
			k := int(day[i].i)
			on = on || m.at(k, m.on)
			off = off || m.at(k, m.off)
			if on && off {
				break
			}
		}
		if !on && !off {
			continue
		}
		y := int(calendar[t][3] - '3')
		var flat, held [51][K]gainCell
		var entry, exit [K]gainCell
		for i := range day {
			v := &day[i]
			k := int(v.i)
			if !m.at(k, m.ready) {
				continue
			}
			q := &flat
			if m.at(k, m.target) {
				if !off || m.at(k, m.on) {
					continue
				}
				q = &held
			} else if !on {
				continue
			}
			for j, flag := range v.flags {
				if flag&7 > unfilled {
					continue
				}
				x := float64(v.gain[j])
				q[50][j].add(x)
				if v.cell < 50 {
					q[v.cell][j].add(x)
				}
			}
		}
		for i := range day {
			v := &day[i]
			k := int(v.i)
			var out *[K]cohortStats
			var q *[51][K]gainCell
			var d *[K]gainCell
			if m.at(k, m.on) {
				out = &start
				q = &flat
				d = &entry
			} else if m.at(k, m.off) {
				out = &stop
				q = &held
				d = &exit
			} else {
				continue
			}
			for j, flag := range v.flags {
				out[j].record(flag, float64(v.gain[j]), int(v.stock), y, q[50][j], q[min(v.cell, 50)][j], v.cell < 50, &d[j])
			}
		}
		for j := range lengths {
			start[j].reset(entry[j])
			stop[j].reset(exit[j])
		}
	}
	for j, h := range lengths {
		z.Start[j] = start[j].finish(h, ref.starts, full)
		z.Stop[j] = stop[j].finish(h, ref.stops, full)
	}
	return z
}
func (o *origin) forward(labels []string, size int) {
	assert(len(labels) > 0, "study labels")
	days := o.paths(size)
	for _, v := range seriesRefs(labels) {
		m := v.load()
		b := m.fixed(v.id, o.idx.Calendar, days, v, size == r.Stocks)
		if size == r.Stocks {
			save("horizon-"+v.label+"-"+v.id+".json", b)
		}
	}
	fmt.Printf("fixed horizons: %d sets, %d stocks, %d periods\n", len(labels), size, len(lengths))
}
