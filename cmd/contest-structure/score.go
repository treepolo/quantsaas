package main

import (
	"cmp"
	"math"
	r "quantsaas/internal/saas/reversal"
	s "quantsaas/internal/saas/structures"
	u "quantsaas/internal/universe/structure"
	"slices"
)

type accumulator struct {
	s.Result
	fractions []float32

	active, new, off, ready, groups []uint64
}
type work struct {
	signals []u.Signal
	days    []u.PositionDay
	trades  []u.Trade
}

func (v *work) setup() {
	v.signals = make([]u.Signal, r.Days)
	v.days = make([]u.PositionDay, r.Days)
	v.trades = make([]u.Trade, 0, r.Days/2+1)
}
func (a *accumulator) masks(n int) {
	size := (n + 63) / 64
	a.active = make([]uint64, size)
	a.new = make([]uint64, size)
	a.off = make([]uint64, size)
	a.ready = make([]uint64, size)
	a.groups = make([]uint64, (5714+63)/64)
}
func set(m []uint64, j int) { m[j>>6] |= uint64(1) << uint(j&63) }
func (w *world) step(q *s.Tally, x *stock, j int, sig u.Signal) {
	q.Eligible++
	if sig.Detect {
		q.Detections++
	}
	if !sig.Ready {
		q.Unknown++
	}
	if sig.Conflict {
		q.Conflict++
	}
	if sig.Want {
		q.Active++
	}
	if sig.Exit {
		q.Stops++
	}
	if !sig.Enter {
		return
	}
	q.Starts++
	z := int(x.future[j])
	q.Resolved[z]++
	if r.Adjacent(x.b, j+1) {
		q.Next++
		p := x.b[j+1].Role
		if p&1 != 0 {
			q.AtStart++
		}
		if p&2 != 0 {
			q.AtPeak++
		}
		if p&4 != 0 {
			q.AtPause++
		}
	}
	if !x.complete[j] {
		return
	}
	t := x.b[j].Time
	q.Full[z]++
	q.SameStockYear.Add(z, x.base[x.tape[j].Year])
	q.SameDate.Add(z, w.day[t])
	if ix := x.index[j]; ix < 50 {
		q.Peers.Add(z, w.groups[t][ix])
	} else {
		q.Peers.NoPeers++
	}
}
func exposure(b *s.Book, d u.PositionDay) {
	if d.Buy {
		b.Buys++
	}
	if d.Partial {
		b.Partial++
	}
	if d.Gap {
		b.Missing++
	}
	if d.Uncertain {
		b.Uncertain++
	}
	if d.Cancelled {
		b.Cancelled++
	}
	if d.Delayed {
		b.Deferred++
	}
	if d.NoFill {
		b.NoFill++
	}
	if d.Open {
		b.Days++
	}
}
func outcome(b *s.Book, tr u.Trade, inside bool) {
	b.Closed++
	b.Return += tr.Net
	if tr.Net > 0 {
		b.Profit++
		b.Positive += tr.Net
	}
	if tr.Net < 0 {
		b.Loss++
		b.Negative += tr.Net
	}
	if b.Closed == 1 || tr.Net > b.Highest {
		b.Highest = tr.Net
	}
	if b.Closed == 1 || tr.Net < b.Lowest {
		b.Lowest = tr.Net
	}
	b.Adverse += tr.Adverse
	b.Fees += tr.Cost
	if !tr.Gap && !tr.Uncertain && !tr.Partial {
		b.Clean++
		b.CleanReturn += tr.Net
		if tr.Net > 0 {
			b.CleanWins++
		}
	}
	if !inside {
		b.OffRally++
		b.OffReturn += tr.Net
		if tr.Net < 0 {
			b.OffLosses++
			b.OffLoss += tr.Net
		}
	}
}
func extreme[T any](a []T, x T, score func(T) float64, ticker func(T) string) []T {
	if len(a) == 3 && score(x) <= score(a[2]) {
		return a
	}
	for j, v := range a {
		if ticker(v) == ticker(x) {
			if score(v) >= score(x) {
				return a
			}
			a = slices.Delete(a, j, j+1)
			break
		}
	}
	a = append(a, x)
	slices.SortStableFunc(a, func(x, y T) int { return cmp.Compare(score(y), score(x)) })
	return a[:min(3, len(a))]
}
func (a *accumulator) score(w *world, x *stock, signal []u.Signal, days []u.PositionDay, trades []u.Trade, end u.Tail, offset int) {
	t := &a.Total
	start := x.m.Start
	cal := w.o.idx.Calendar
	a.Stocks++
	seen := false
	for j := start; j < len(x.b); j++ {
		sig, d := signal[j], days[j]
		y := &a.Years[x.tape[j].Year]
		w.step(&t.Observations, x, j, sig)
		w.step(&y.Observations, x, j, sig)
		exposure(&t.Trades, d)
		exposure(&y.Trades, d)
		seen = seen || d.Buy
		if a.active != nil {
			idx := x.m.From + j
			if sig.Want {
				set(a.active, idx)
			}
			if sig.Ready {
				set(a.ready, idx)
			}
			if sig.Enter {
				set(a.new, idx)
			}
			if sig.Exit {
				set(a.off, idx)
			}
		}
	}
	if seen {
		a.Trading++
	}
	if end.Holding {
		t.Trades.Open++
		t.Trades.OpenMark += end.Value
		y := &a.Years[x.tape[end.In].Year].Trades
		y.Open++
		y.OpenMark += end.Value
		if x.tape[len(x.tape)-1].T < r.Days-1 {
			t.Trades.EndGap++
			y.EndGap++
		}
	}
	if end.Pending {
		t.Trades.Pending++
	}
	sum := 0.
	symbol := x.m.Symbol
	day := func(idx int) string { return cal[x.b[idx].Time] }
	for _, v := range trades {
		inside := x.spans[v.In]
		sum += v.Net
		outcome(&t.Trades, v, inside)
		outcome(&a.Years[x.tape[v.In].Year].Trades, v, inside)
		example := s.Sample{Symbol: symbol, Signal: day(v.Signal), In: day(v.In), End: day(v.Trigger), Out: day(v.Out), Net: v.Net, Costs: v.Cost, Worst: v.Adverse, Best: v.Peak, Uncertain: v.Uncertain, Missing: v.Gap}
		key := func(z s.Sample) string { return z.Symbol }
		a.Best = extreme(a.Best, example, func(z s.Sample) float64 { return z.Net }, key)
		a.Worst = extreme(a.Worst, example, func(z s.Sample) float64 { return -z.Net }, key)
	}
	if sum > 0 {
		a.PositiveStocks++
	}
	a.capture(x, days, trades, offset, day)
}

// A candidate may have many overlapping spans. EqualGroups averages within
// each connected component first. No exposure is a zero, not a dropped row.
func (a *accumulator) capture(x *stock, days []u.PositionDay, trades []u.Trade, offset int, day func(int) string) {
	c := &a.Catch
	var group, num int
	var sum float64
	var touched bool
	finish := func() {
		if group < 1 {
			return
		}
		c.Groups++
		if num > 0 {
			c.GroupsSeen++
			c.EqualGroups += sum / float64(num)
			if touched {
				c.GroupsTouched++
				if a.groups != nil {
					set(a.groups, offset+group-1)
				}
			}
		}
	}
	for _, v := range x.turns {
		if v.Group != group {
			finish()
			group = v.Group
			num = 0
			sum = 0
			touched = false
		}
		c.Spans++
		i, j := v.Start, v.Peak
		if v.Missing > 0 || days[i].BlockedBars != days[j].BlockedBars {
			continue
		}
		c.Observed++
		num++
		p, q := x.b[i], x.b[j]
		gain := q.C/p.C - 1
		frac := (days[j].CumExposure - days[i].CumExposure) / (q.C - p.C)
		a.fractions = append(a.fractions, float32(frac))
		sum += frac
		c.Sum += frac
		c.TotalRise += gain
		c.Weighted += gain * frac
		if frac > 0 {
			c.Positive++
		}
		z := s.Hit{Symbol: x.m.Symbol, Start: day(i), Peak: day(j), Fraction: frac, Rise: gain}
		key := func(v s.Hit) string { return v.Symbol }
		if days[j].ExposureBars == days[i].ExposureBars {
			z.Missed = true
			c.Missed++
			c.MissedRise += gain
			a.Miss = extreme(a.Miss, z, func(q s.Hit) float64 { return q.Rise }, key)
		} else {
			touched = true
			c.Participated++
		}
		// Nearest actual order in a fixed, retrospective +/-5-session window.
		nearest := func(at int, buy bool) int {
			best := -1
			dist := 6
			for k := max(x.m.Start, at-5); k <= min(len(x.b)-1, at+5); k++ {
				if (buy && days[k].Buy) || (!buy && days[k].Sell && !days[k].Partial) {
					g := int(x.b[k].Time) - int(x.b[at].Time)
					if g < 0 {
						g = -g
					}
					if g < dist {
						best = k
						dist = g
					}
				}
			}
			return best
		}
		in, out := nearest(i, true), nearest(j, false)
		if in >= 0 {
			c.NearEntry++
			z.Entry = day(in)
			z.EntryDelta = x.b[in].O/p.C - 1
			c.EntryDistance += math.Abs(z.EntryDelta)
		}
		if out >= 0 {
			c.NearExit++
			z.Exit = day(out)
			z.ExitDelta = x.b[out].O/q.C - 1
			c.PeakDistance += math.Abs(z.ExitDelta)
		}
		if in >= 0 && out > i {
			// Entry and exit must be from the very same trade. Minimise the
			// calendar distance, without cherry picking prices inside the window.
			in, out = paired(trades, x.b, i, j)
			if in < 0 {
				continue
			}
			z.Entry = day(in)
			z.Exit = day(out)
			z.EntryDelta = x.b[in].O/p.C - 1
			z.ExitDelta = x.b[out].O/q.C - 1
			c.NearBoth++
			a.Precise = extreme(a.Precise, z, func(q s.Hit) float64 { return -math.Abs(q.EntryDelta) - math.Abs(q.ExitDelta) }, key)
		}
	}
	finish()
}
func (a *accumulator) finish(full bool) {
	c := &a.Catch
	if n := len(a.fractions); n > 0 {
		slices.Sort(a.fractions)
		pct := func(p float64) float64 {
			k := float64(n-1) * p
			i := int(k)
			u, v := float64(a.fractions[i]), float64(a.fractions[min(i+1, n-1)])
			return u + (v-u)*(k-float64(i))
		}
		c.FirstQuartile = pct(.25)
		c.Median = pct(.5)
		c.ThirdQuartile = pct(.75)
	}
	if c.TotalRise > 0 {
		c.Weighted /= c.TotalRise
		c.MissedRise /= c.TotalRise
	}
	if c.GroupsSeen > 0 {
		c.EqualGroups /= float64(c.GroupsSeen)
	}
	a.fractions = nil
	for _, y := range a.Years {
		if y.Trades.Return > 0 {
			a.YearWins++
		}
	}
	if full {
		assert(a.Stocks == r.Stocks && c.Spans == 27992 && c.Groups == 5714 && a.Total.Observations.Eligible == r.Quoted, "out of range group")
	}
	t := a.Total.Observations
	assert(c.Missed+c.Participated == c.Observed && t.Full.Total() == t.SameDate.Matched+t.SameDate.NoPeers && t.Starts == t.Resolved[0]+t.Resolved[1]+t.Resolved[2]+t.Resolved[3], "conservation")
	assert(a.Total.Trades.Closed+a.Total.Trades.Open == a.Total.Trades.Buys, "fill conservation")
}
func paired(v []u.Trade, b []r.Bar, i, j int) (int, int) {
	a, z, best := -1, -1, 11
	first, _ := slices.BinarySearchFunc(v, i-5, func(v u.Trade, k int) int { return cmp.Compare(v.In, k) })
	for k := first; k < len(v) && v[k].In < j && v[k].In <= i+5; k++ {
		t := v[k]
		if t.Out <= i || t.Partial {
			continue
		}
		l := int(b[t.In].Time) - int(b[i].Time)
		if l < 0 {
			l = -l
		}
		h := int(b[t.Out].Time) - int(b[j].Time)
		if h < 0 {
			h = -h
		}
		if l <= 5 && h <= 5 && l+h < best {
			a, z, best = t.In, t.Out, l+h
		}
	}
	return a, z
}
