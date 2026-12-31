package main

import (
	"fmt"
	"math"
	"math/rand/v2"
	r "quantsaas/internal/saas/reversal"
	s "quantsaas/internal/saas/structures"
	"slices"
	"strconv"
)

type member struct {
	i                   int32
	stock               uint16
	risk, context, fate uint8
}
type contribution struct {
	n int
	d [3]float64
}
type stats struct {
	a     s.Delta
	stock [r.Stocks]contribution
	month [60]contribution
	year  [5]contribution
	day   contribution
}

func (c *contribution) add(d [3]float64) {
	c.n++
	for k, v := range d {
		c.d[k] += v
	}
}
func (c contribution) merge(a *[3]float64) {
	for k, x := range c.d {
		a[k] += x / float64(c.n)
	}
}
func (c *stats) one(y, m int, v member, q s.Count) {
	a := &c.a
	n := q.Total()
	if n == 0 {
		a.NoControl++
		return
	}
	if n < a.Smallest || a.Smallest == 0 {
		a.Smallest = n
	}
	a.N++
	a.Observed[v.fate]++
	var delta [3]float64
	delta[v.fate] = 1
	for k, h := range q {
		x := float64(h) / float64(n)
		a.Expected[k] += x
		delta[k] -= x
	}
	c.stock[v.stock].add(delta)
	c.month[m].add(delta)
	c.year[y].add(delta)
	c.day.add(delta)
}
func (c *stats) reset() {
	if c.day.n > 0 {
		c.day.merge(&c.a.Day)
		c.a.Dates++
		c.day = contribution{}
	}
}
func balanced(data []contribution, out *[3]float64) int {
	n := 0
	for _, v := range data {
		if v.n > 0 {
			v.merge(out)
			n++
		}
	}
	if n > 0 {
		for k := range out {
			out[k] /= float64(n)
		}
	}
	return n
}
func (c *stats) finish() s.Delta {
	v := &c.a
	v.Stock = [3]float64{}
	v.Stocks = balanced(c.stock[:], &v.Stock)
	v.Months = balanced(c.month[:], &v.Month)
	if v.N == 0 {
		return *v
	}
	for j := range v.Day {
		v.Day[j] /= float64(v.Dates)
	}
	seen := 0
	for j, y := range c.year {
		v.Years[j] = y.n
		if y.n == 0 {
			continue
		}
		for k := range 2 {
			d := y.d[k] / float64(y.n)
			v.Edges[j][k] = d
			if seen == 0 || d < v.WorstYear[k] {
				v.WorstYear[k] = d
			}
			if seen == 0 || d > v.BestYear[k] {
				v.BestYear[k] = d
			}
		}
		seen++
	}
	// Same deterministic indices for every rule (paired resampling).
	rng := rand.New(rand.NewPCG(325, 97))
	var u, l []float64
	for range 2048 {
		n := 0
		a, b := 0., 0.
		for range 20 {
			off := rng.IntN(60)
			for k := 0; k < 3; k++ {
				x := c.month[(off+k)%60]
				n += x.n
				a += x.d[0]
				b += x.d[1]
			}
		}
		if n == 0 {
			v.Lost++
			continue
		}
		u = append(u, a/float64(n))
		l = append(l, b/float64(n))
	}
	v.Blocks = len(l)
	for j, q := range [][]float64{u, l} {
		if len(q) == 0 {
			continue
		}
		slices.Sort(q)
		v.Low[j], v.Median[j], v.High[j] = q[len(q)/40], q[len(q)/2], q[len(q)*39/40]
	}
	return *v
}
func (o *origin) pool() [][]member {
	days := make([][]member, r.Days)
	w := o.open(r.Stocks, nil)
	defer w.close()
	for j := 0; j < r.Stocks; j++ {
		if j%64 == 0 {
			w.block(j)
		}
		x := w.stock(j, false)
		for k := x.m.Start; k < len(x.b); k++ {
			if !x.complete[k] {
				continue
			}
			q := x.b[k]
			var side uint8 = 255
			if k >= 20 && x.index[k] < 50 && q.Time-x.b[k-20].Time == 20 {
				side = x.index[k]
				up, down := true, true
				for _, v := range x.b[k-20 : k] {
					up = up && q.C > v.H
					down = down && q.C < v.L
				}
				if up {
					side += 50
				}
				if down {
					side += 100
				}
			}
			days[q.Time] = append(days[q.Time], member{int32(x.m.From + k), uint16(j), x.index[k], side, x.future[k]})
		}
	}
	return days
}
func (m masks) compare(label string, calendar []string, rows [][]member) s.Timing {
	a := s.Timing{ID: label}
	var b, j, c stats
	counts := []int{}
	hhi := 0.
	for t, x := range rows {
		if len(x) == 0 {
			continue
		}
		var broad s.Count
		var joint [50]s.Count
		var same [150]s.Count
		y := int(calendar[t][3] - '3')
		month, e := strconv.Atoi(calendar[t][5:7])
		must(e)
		month += 12*y - 1
		for _, v := range x {
			if !m.at(int(v.i), m.ready) || m.at(int(v.i), m.target) {
				continue
			}
			broad[v.fate]++
			if v.risk < 50 {
				joint[v.risk][v.fate]++
			}
			if v.context < 150 {
				same[v.context][v.fate]++
			}
		}
		n := 0
		for _, v := range x {
			if !m.at(int(v.i), m.on) {
				continue
			}
			n++
			a.Full++
			a.Distribution[v.fate]++
			b.one(y, month, v, broad)
			if v.risk < 50 {
				j.one(y, month, v, joint[v.risk])
			} else {
				a.UnknownRisk++
			}
			if v.context < 150 {
				c.one(y, month, v, same[v.context])
			} else {
				a.UnknownBreakout++
			}
		}
		b.reset()
		j.reset()
		c.reset()
		if n > 0 {
			counts = append(counts, n)
			hhi += float64(n) * float64(n)
		}
	}
	a.Broad = b.finish()
	a.Joint = j.finish()
	a.Context = c.finish()
	a.TriggerDates = len(counts)
	if len(counts) > 0 {
		slices.Sort(counts)
		slices.Reverse(counts)
		a.EffectiveDays = math.Pow(float64(a.Full), 2) / hhi
		a.FirstDayN = counts[0]
		for _, n := range counts[:min(10, len(counts))] {
			a.FirstTenN += n
		}
	}
	assert(a.Broad.N+a.Broad.NoControl == a.Full && a.Joint.N+a.Joint.NoControl+a.UnknownRisk == a.Full && a.Context.N+a.Context.NoControl+a.UnknownBreakout == a.Full, "unmatched")
	return a
}
func (o *origin) match(labels []string) {
	days := o.pool()
	for _, v := range seriesRefs(labels) {
		m := v.load()
		a := m.compare(v.id, o.idx.Calendar, days)
		save("timing-"+v.label+"-"+v.id+".json", a)
	}
	fmt.Printf("matched %d sets\n", len(labels))
}
