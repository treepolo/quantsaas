package main

import (
	"fmt"
	"math"

	r "quantsaas/internal/saas/reversal"
	u "quantsaas/internal/universe/structure"
)

// This diagnostic sees sealed signals only, after research decisions. The
// reference distribution is the complete set of other start dates of the
// same duration in this stock, not permutations of any trading decisions.
type eventBand struct {
	Spans, Participated, NoTarget, NoEntry, NoData, OpenAtLow  int
	Hit, ComparableHit                                         [3]int
	Comparable, Alternatives                                   int
	Expected                                                   [3]float64
	EntryError, ExitError, Capture, PositiveMass, NegativeMass float64
}
type eventLedger struct {
	ID                                    string
	Stocks, Trades, Open, Excluded        int
	Overall                               eventBand
	Band                                  [4]eventBand
	Groups, PairedGroups, GroupsCompared  int
	EqualCapture, EqualHit, EqualExpected float64
}
type eventSeries struct {
	before, after, goals, ready []int
}
type boundary struct {
	n   int
	hit [3]int
}

func (v *eventSeries) prepare(b []r.Bar, first int, d []u.PositionDay, z []u.Signal) {
	if cap(v.before) < len(b) {
		v.before = make([]int, len(b))
		v.after = make([]int, len(b))
		v.goals = make([]int, len(b)+1)
		v.ready = make([]int, len(b)+1)
	}
	v.goals[first] = 0
	v.ready[first] = 0
	for j := first; j < len(b); j++ {
		v.before[j], v.after[j] = -1, -1
		v.goals[j+1], v.ready[j+1] = v.goals[j], v.ready[j]
		if z[j].Want {
			v.goals[j+1]++
		}
		if z[j].Ready {
			v.ready[j+1]++
		}
	}
	for j := first; j < len(b); j++ {
		if !d[j].Buy && (!d[j].Sell || d[j].Partial) {
			continue
		}
		for k := max(first, j-5); k <= min(len(b)-1, j+5); k++ {
			dist := gapSessions(b, j, k)
			if dist > 5 {
				continue
			}
			if d[j].Buy && (v.before[k] < 0 || dist < gapSessions(b, v.before[k], k)) {
				v.before[k] = j
			}
			if d[j].Sell && !d[j].Partial && (v.after[k] < 0 || dist < gapSessions(b, v.after[k], k)) {
				v.after[k] = j
			}
		}
	}
}
func gapSessions(b []r.Bar, i, j int) int {
	return max(int(b[i].Time)-int(b[j].Time), int(b[j].Time)-int(b[i].Time))
}
func (v *eventSeries) observation(b []r.Bar, trades []u.Trade, i, j int) ([3]int, int, int) {
	var hit [3]int
	if v.before[i] >= 0 {
		hit[0] = 1
	}
	if v.after[j] >= 0 {
		hit[1] = 1
	}
	if hit[0] > 0 && v.after[j] > i {
		a, k := paired(trades, b, i, j)
		if a >= 0 {
			hit[2] = 1
			return hit, a, k
		}
	}
	return hit, -1, -1
}
func (v *eventSeries) enumerate(x *stock, d []u.PositionDay, trades []u.Trade, length int) boundary {
	var out boundary
	for i := x.m.Start; i+length < len(x.b); i++ {
		j := i + length
		if int(x.b[j].Time-x.b[i].Time) != length || d[j].BlockedBars != d[i].BlockedBars {
			continue
		}
		out.n++
		if v.before[i] < 0 && v.after[j] < 0 {
			continue
		}
		h, _, _ := v.observation(x.b, trades, i, j)
		for k, n := range h {
			out.hit[k] += n
		}
	}
	return out
}
func bandFor(gain float64) int {
	switch {
	case gain < .5:
		return 0
	case gain < 1:
		return 1
	case gain < 2:
		return 2
	default:
		return 3
	}
}
func (out *eventLedger) measure(x *stock, d []u.PositionDay, z []u.Signal, trades []u.Trade, w *eventSeries) {
	if len(x.turns) == 0 {
		return
	}
	w.prepare(x.b, x.m.Start, d, z)
	var group, count, n, both int
	var capsum, comparable, expected float64
	finish := func() {
		if count == 0 {
			return
		}
		out.Groups++
		if both > 0 {
			out.PairedGroups++
		}
		out.EqualCapture += capsum / float64(count)
		if n > 0 {
			out.GroupsCompared++
			out.EqualHit += comparable / float64(n)
			out.EqualExpected += expected / float64(n)
		}
	}
	memo := map[int]boundary{}
	for _, span := range x.turns {
		if span.Group != group {
			finish()
			count, n, both = 0, 0, 0
			capsum, comparable, expected = 0, 0, 0
			group = span.Group
		}
		i, j := span.Start, span.Peak
		if span.Missing > 0 || d[i].BlockedBars != d[j].BlockedBars {
			out.Excluded++
			continue
		}
		assert(i >= x.m.Start && j > i && int(x.b[j].Time-x.b[i].Time) == j-i, "episode endpoints")
		c, m := x.b[i].C, x.b[j].C
		f := (d[j].CumExposure - d[i].CumExposure) / (m - c)
		hit, a, b := w.observation(x.b, trades, i, j)
		ref, ok := memo[j-i]
		if !ok {
			ref = w.enumerate(x, d, trades, j-i)
			memo[j-i] = ref
		}
		assert(ref.n > 0, "focal window not in reference")
		count++
		capsum += f
		both += hit[2]
		if ref.n > 1 {
			n++
			comparable += float64(hit[2])
			expected += float64(ref.hit[2]-hit[2]) / float64(ref.n-1)
		}
		for _, g := range []*eventBand{&out.Overall, &out.Band[bandFor(m/c-1)]} {
			g.Spans++
			g.Capture += f
			g.PositiveMass += max(0, f)
			g.NegativeMass += min(0, f)
			if d[i].Open {
				g.OpenAtLow++
			}
			switch {
			case d[j].ExposureBars > d[i].ExposureBars:
				g.Participated++
			case w.goals[j] > w.goals[i]:
				g.NoEntry++
			case w.ready[j] == w.ready[i]:
				g.NoData++
			default:
				g.NoTarget++
			}
			for k := range hit {
				g.Hit[k] += hit[k]
			}
			if a >= 0 {
				g.EntryError += math.Abs(x.b[a].O/c - 1)
				g.ExitError += math.Abs(x.b[b].O/m - 1)
			}
			if ref.n <= 1 {
				continue
			}
			g.Comparable++
			g.Alternatives += ref.n - 1
			for k := range hit {
				g.ComparableHit[k] += hit[k]
				g.Expected[k] += float64(ref.hit[k]-hit[k]) / float64(ref.n-1)
			}
		}
	}
	finish()
}
func (m masks) recoverSignal(base, first int, dst []u.Signal) {
	clear(dst)
	for j := first; j < len(dst); j++ {
		k := base + j
		dst[j] = u.Signal{Ready: m.at(k, m.ready), Enter: m.at(k, m.on), Exit: m.at(k, m.off), Want: m.at(k, m.target)}
	}
}
func (o *origin) events(size int, labels []string) {
	refs := seriesRefs(labels)
	w := o.open(size, nil)
	defer w.close()
	var buf work
	buf.setup()
	var scratch eventSeries
	// Keep only a tile of compact decision masks. No indicator is recomputed.
	const width = 32
	for first := 0; first < len(refs); first += width {
		ids := refs[first:min(first+width, len(refs))]
		ledgers := make([]eventLedger, len(ids))
		set := make([]masks, len(ids))
		for k, ref := range ids {
			ledgers[k].ID = ref.id
			set[k] = ref.load()
		}
		for j := 0; j < size; j++ {
			if j%64 == 0 {
				w.block(j)
			}
			x := w.stock(j, true)
			start := x.m.Start
			sig, days := buf.signals[:len(x.b)], buf.days[:len(x.b)]
			for k, m := range set {
				m.recoverSignal(x.m.From, start, sig)
				trades, tail := u.Replay(x.tape, start, sig, days, buf.trades)
				v := &ledgers[k]
				v.Stocks++
				v.Trades += len(trades)
				if tail.Holding {
					v.Open++
				}
				v.measure(&x, days, sig, trades, &scratch)
			}
		}
		if size == r.Stocks {
			for k, ref := range ids {
				save("events-"+ref.label+"-"+ref.id+".json", ledgers[k])
			}
		}
	}
	fmt.Printf("timing references: %d rules, %d stocks\n", len(refs), size)
}
