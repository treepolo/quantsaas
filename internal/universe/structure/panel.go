package structure

import (
	"math"
	"slices"
	"sort"
)

type Quote struct {
	Index      int
	O, H, L, C float64
}
type Point struct {
	Index            int
	R, V, One        float64
	Above, High, Low bool
}
type RankRow struct{ Rank, Risk, Cohort float32 }
type Breadth struct {
	Mean, Up, Over, Max, Min, Scatter, Rotation float64
	Count                                       int
}

func Paint(b []Quote, offset, n int, days [][]Point) {
	for j := n; j < len(b); j++ {
		if b[j].Index-b[j-n].Index != n {
			continue
		}
		var z, w, total float64
		hi, lo := b[j-1].H, b[j-1].L
		for k := j; k > j-n; k-- {
			ret := math.Log(b[k].C / b[k-1].C)
			z += ret
			w += ret * ret
			total += b[k].C
			hi = max(hi, b[k-1].H)
			lo = min(lo, b[k-1].L)
		}
		q := float64(n)
		p := Point{offset + j, b[j].C/b[j-n].C - 1, math.Sqrt(max(0, w/q-z*z/(q*q))), b[j].C/b[j-1].C - 1, b[j].C > total/q, b[j].C > hi, b[j].C < lo}
		t := b[j].Index
		days[t] = append(days[t], p)
	}
}
func timedRank(a []float64, r float64) float64 {
	return float64(sort.Search(len(a), func(i int) bool { return a[i] > r })) / float64(len(a))
}
func piece(r float32) int {
	if math.IsNaN(float64(r)) {
		return -1
	}
	return min(4, max(0, int(math.Ceil(float64(r*5)))-1))
}

// Cohort by yesterday's return rank, not by today's outcome. Each stock's
// cohort return excludes itself. A gap invalidates the affected cross-section window.
func Panel(days [][]Point, rows []RankRow) []Breadth {
	na := float32(absent)
	for j := range rows {
		rows[j] = RankRow{na, na, na}
	}
	out := make([]Breadth, len(days))
	for t, pts := range days {
		if len(pts) == 0 {
			continue
		}
		r, v := make([]float64, 0, len(pts)), make([]float64, 0, len(pts))
		g := Breadth{Count: len(pts), Rotation: absent}
		var sum [5]float64
		var ns [5]int
		for _, p := range pts {
			r = append(r, p.R)
			v = append(v, p.V)
			g.Mean += p.R
			g.Up += flag(p.R > 0)
			g.Over += flag(p.Above)
			g.Max += flag(p.High)
			g.Min += flag(p.Low)
			k := piece(rows[p.Index-1].Rank)
			if k >= 0 {
				sum[k] += p.One
				ns[k]++
			}
		}
		n := float64(len(pts))
		g.Mean /= n
		g.Up /= n
		g.Over /= n
		g.Max /= n
		g.Min /= n
		slices.Sort(r)
		slices.Sort(v)
		if ns[0] > 0 && ns[4] > 0 {
			g.Rotation = sum[4]/float64(ns[4]) - sum[0]/float64(ns[0])
		}
		for _, p := range pts {
			q := &rows[p.Index]
			q.Rank = float32(timedRank(r, p.R))
			q.Risk = float32(timedRank(v, p.V))
			k := piece(rows[p.Index-1].Rank)
			if k >= 0 && ns[k] > 1 {
				q.Cohort = float32((sum[k] - p.One) / float64(ns[k]-1))
			}
			g.Scatter += (p.R - g.Mean) * (p.R - g.Mean)
		}
		g.Scatter = math.Sqrt(g.Scatter / n)
		out[t] = g
	}
	return out
}
