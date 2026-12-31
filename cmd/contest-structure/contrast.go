package main

import (
	"fmt"
	"math"
	r "quantsaas/internal/saas/reversal"
	"slices"
	"sort"
)

// Work within each signal date. Bucket boundaries are fixed before adding any
// future outcome. A peer may be another signal only in the leave-one-out table.
type sideCounts [3]int

func (q sideCounts) size() int { return q[0] + q[1] + q[2] }

type matched struct {
	N, Isolated, MinPeers, Dates int
	Obs                          sideCounts
	Ref                          [3]float64
	EqualDate                    [3]float64
}
type pairDay struct {
	d    sideCounts
	diff [3]float64
}

func (m *matched) take(x, all sideCounts, excl bool, day *pairDay) {
	count, held := x.size(), all.size()
	if count <= 0 {
		return
	}
	if excl {
		held -= count
	} else {
		held--
	}
	if held == 0 {
		m.Isolated += count
		return
	}
	m.N += count
	if m.MinPeers == 0 || m.MinPeers > held {
		m.MinPeers = held
	}
	for k := range x {
		// Aggregate the leave-one-out denominators. Each event excludes itself.
		ref := (count*all[k] - x[k])
		if excl {
			ref = count * (all[k] - x[k])
		}
		q := float64(ref) / float64(held)
		day.d[k] += x[k]
		day.diff[k] += float64(x[k]) - q
		m.Obs[k] += x[k]
		m.Ref[k] += q
	}
}
func (m *matched) finish(q pairDay) {
	if n := q.d.size(); n > 0 {
		m.Dates++
		for k, x := range q.diff {
			m.EqualDate[k] += x / float64(n)
		}
	}
}

type byPeer struct {
	Total                                  int
	Seen                                   sideCounts
	Day, Vol, Joint, Other                 matched
	Weak, Strong, Down, Up, Crowded, Alone matched
	Unclassified                           int
}
type observation struct {
	maxN, hi, lo uint8
	outcome      uint8
	risk, mom    float32
	bucket       int8
}

func contrasts(b []r.Bar, start int, day [][]observation) {
	for j := max(3, start); j < len(b); j++ {
		if !r.Adjacent(b, j) {
			continue
		}
		n := min(240, j-1)
		x := observation{maxN: uint8(n), hi: uint8(n), lo: uint8(n), outcome: 3, bucket: -1}
		for t := 1; t <= n; t++ {
			if int(x.hi) == n && b[j].C <= b[j-t].H {
				x.hi = uint8(t - 1)
			}
			if int(x.lo) == n && b[j].C >= b[j-t].L {
				x.lo = uint8(t - 1)
			}
			if int(x.hi) < n && int(x.lo) < n {
				break
			}
		}
		if j >= 61 && b[j-61].Time+61 == b[j].Time {
			var m, c float64
			for k := j - 20; k < j; k++ {
				v := math.Log(b[k].C / b[k-1].C)
				m += v
				c += v * v
			}
			x.risk = float32(math.Sqrt(math.Max(0, c/20-m*m/400)))
			x.mom = float32(b[j-1].C/b[j-61].C - 1)
			x.bucket = 0
		}
		if j+60 < len(b) && b[j+60].Time == b[j].Time+60 && b[j+1].Flags&(r.NoBuy|r.Uncertain) == 0 {
			x.outcome = r.Forward60(b, j).Outcome
		}
		day[b[j].Time] = append(day[b[j].Time], x)
	}
}
func quantile(v []float32, x float32, n int) int {
	// Same value -> same bucket, even if multiple bins are spanned.
	i, _ := slices.BinarySearch(v, x)
	j := sort.Search(len(v), func(i int) bool { return v[i] > x })
	return min(n-1, n*(i+j)/(2*len(v)))
}

type baseDay struct {
	all sideCounts
	hit [2]sideCounts
}

func (s *baseDay) add(x observation, mask [2]bool) {
	s.all[x.outcome]++
	for k, yes := range mask {
		if yes {
			s.hit[k][x.outcome]++
		}
	}
}

type byPeriod [239][2]byPeer
type contrastReport struct {
	Daily  byPeriod
	Years  [5]byPeriod
	Stocks int
}

func makeDay(row []observation, train int, report *contrastReport) {
	var v, m []float32
	for _, x := range row {
		if x.bucket >= 0 {
			v = append(v, x.risk)
			m = append(m, x.mom)
		}
	}
	slices.Sort(v)
	slices.Sort(m)
	for j, x := range row {
		if x.bucket >= 0 {
			row[j].bucket = int8(quantile(v, x.risk, 10)*5 + quantile(m, x.mom, 5))
		}
	}
	for n := 2; n <= 240; n++ {
		var all baseDay
		var vol [10]baseDay
		var joint [50]baseDay
		var active [2]int
		var hits [2]int
		var count int
		for _, x := range row {
			if int(x.maxN) < n {
				continue
			}
			count++
			mask := [2]bool{int(x.hi) >= n, int(x.lo) >= n}
			for k, f := range mask {
				if f {
					active[k]++
				}
			}
			if x.outcome > 2 {
				continue
			}
			all.add(x, mask)
			if x.bucket < 0 {
				continue
			}
			for k, f := range mask {
				if f {
					hits[k]++
				}
			}
			vol[x.bucket/5].add(x, mask)
			joint[x.bucket].add(x, mask)
		}
		for k := 0; k < 2; k++ {
			for _, target := range []*byPeer{&report.Daily[n-2][k], &report.Years[train][n-2][k]} {
				target.Total += active[k]
				for j, f := range all.hit[k] {
					target.Seen[j] += f
				}
				target.Unclassified += all.hit[k].size() - hits[k]
				var day [10]pairDay
				target.Day.take(all.hit[k], all.all, false, &day[0])
				for _, g := range vol {
					target.Vol.take(g.hit[k], g.all, false, &day[1])
				}
				// Current-side breadth relative to the opposite breakout is known on the signal date.
				for id, g := range joint {
					target.Joint.take(g.hit[k], g.all, false, &day[2])
					target.Other.take(g.hit[k], g.all, true, &day[3])
					if id%5 == 0 {
						target.Weak.take(g.hit[k], g.all, true, &day[4])
					}
					if id%5 == 4 {
						target.Strong.take(g.hit[k], g.all, true, &day[5])
					}
					if active[0] < active[1] {
						target.Down.take(g.hit[k], g.all, true, &day[6])
					} else {
						target.Up.take(g.hit[k], g.all, true, &day[7])
					}
					if 10*active[k] >= count {
						target.Crowded.take(g.hit[k], g.all, true, &day[8])
					} else {
						target.Alone.take(g.hit[k], g.all, true, &day[9])
					}
				}
				for ix, t := range []*matched{&target.Day, &target.Vol, &target.Joint, &target.Other, &target.Weak, &target.Strong, &target.Down, &target.Up, &target.Crowded, &target.Alone} {
					t.finish(day[ix])
				}
			}
		}
	}
}
func (o *origin) contrast(limit int) {
	var official []r.Scale
	read("scales.json", &official)
	assert(len(official) == 239, "scales")
	out := new(contrastReport)
	out.Stocks = limit
	byDate := make([][]observation, r.Days)
	for _, m := range o.idx.Members[:limit] {
		b, e := o.view.Series(m)
		must(e)
		contrasts(b, m.Start, byDate)
	}
	for t, x := range byDate {
		if len(x) > 0 {
			makeDay(x, int(o.idx.Calendar[t][3]-'3'), out)
		}
	}
	for i, rows := range out.Daily {
		for k, z := range rows {
			n := z.Seen.size()
			if limit == r.Stocks {
				assert(z.Total == official[i].Rows[k+1].N && [3]int(z.Seen) == official[i].Controls[k].Counts, "control totals")
			}
			assert(z.Day.N+z.Day.Isolated == n && z.Joint.N+z.Joint.Isolated+z.Unclassified == n && z.Other.N == z.Crowded.N+z.Alone.N && z.Other.N == z.Down.N+z.Up.N && z.Other.Obs.size() == z.Other.N, "conservation")
		}
	}
	if limit == r.Stocks {
		save("contrast.json", out)
	}
	fmt.Printf("contrast stocks=%d periods=%d breakout20=%d low20=%d\n", limit, len(out.Daily), out.Daily[18][0].Seen.size(), out.Daily[18][1].Seen.size())
}
