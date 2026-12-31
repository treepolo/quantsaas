package main

import (
	"cmp"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	r "quantsaas/internal/saas/reversal"
	u "quantsaas/internal/universe"
	"slices"
	"sort"
	"time"
)

type sample struct {
	b      []r.Bar
	future []r.Forward
	turns  []r.Turn
}

func loadTurns(id int, m r.Stock, b []r.Bar, cal []string) []r.Turn {
	var at [r.Days]int
	for j, x := range b {
		at[x.Time] = j + 1
	}
	locate := func(d string, role uint8) int {
		k := sort.SearchStrings(cal, d)
		require(k >= r.Warm && k < r.Days && cal[k] == d && at[k] > 0 && b[at[k]-1].Role&role != 0, "波段位置")
		return at[k] - 1
	}
	var out []r.Turn
	for {
		var page struct {
			Symbol, Source string
			Total, From    int
			Rows           []struct{ Start, Peak struct{ Date string } }
		}
		get(fmt.Sprintf("/trace/%d?view=rallies&from=%d&limit=200", id, len(out)), &page)
		require(page.Symbol == m.Symbol && page.Source == r.Source && page.From == len(out), "漲段來源")
		for _, x := range page.Rows {
			out = append(out, r.Turn{Start: locate(x.Start.Date, 1), Peak: locate(x.Peak.Date, 2)})
		}
		if len(out) == page.Total {
			break
		}
		require(len(page.Rows) > 0 && len(out) < page.Total, "漲段分頁")
	}
	return out
}
func measureTurns(s sample, sig []uint8, m r.Stock, cal []string, result *[3]r.Capture, fractions *[3][]float64) {
	b := s.b
	find := func(k int, bit uint8, limit int) int {
		end := b[k].Time + 5
		for j := max(m.Start, k-1, limit); j < len(b) && b[j].Time <= end; j++ {
			if b[j].Time+1 >= b[k].Time && sig[j]&bit != 0 {
				return j
			}
		}
		return -1
	}
	for _, t := range s.turns {
		for direction := 0; direction < 3; direction++ {
			c := &result[direction]
			c.Seen++
			p := find(t.Start, 1<<(direction*2), 0)
			if p < 0 || p >= t.Peak {
				continue
			}
			q := find(t.Peak, 2<<(direction*2), p+1)
			if q < 0 {
				continue
			}
			c.Paired++
			if p < t.Start {
				c.BeforeStart++
			}
			if q < t.Peak {
				c.BeforePeak++
			}
			first, last := r.Executable(b, p, 0), r.Executable(b, q, 1)
			if first < 0 || last < 0 || first > q || first >= last || b[first].Flags&r.Uncertain != 0 || b[last].Flags&r.Uncertain != 0 {
				continue
			}
			lo, hi := min(t.Start, p), max(t.Peak, last)
			if int(b[hi].Time-b[lo].Time) != hi-lo {
				c.Interrupted++
				continue
			}
			low, high := b[t.Start].C, b[t.Peak].C
			share := (b[last].O - b[first].O) / (high - low)
			c.Clean++
			fractions[direction] = append(fractions[direction], share)
			if len(c.Best) == 3 && share <= c.Best[2].Fraction {
				continue
			}
			adverse := 0.
			for j := first; j < last; j++ {
				adverse = min(adverse, b[j].L/b[first].O-1)
			}
			ex := r.Example{Symbol: m.Symbol, Low: cal[b[t.Start].Time], High: cal[b[t.Peak].Time], InSignal: cal[b[p].Time], InAt: cal[b[first].Time], OutSignal: cal[b[q].Time], OutAt: cal[b[last].Time], InDistance: b[first].O/low - 1, OutDistance: b[last].O/high - 1, Rise: high/low - 1, Fraction: share, Against: adverse}
			for k, v := range c.Best {
				if v.Symbol == m.Symbol {
					if share <= v.Fraction {
						ex = v
					}
					c.Best = slices.Delete(c.Best, k, k+1)
					break
				}
			}
			c.Best = append(c.Best, ex)
			slices.SortStableFunc(c.Best, func(a, b r.Example) int { return cmp.Compare(b.Fraction, a.Fraction) })
			c.Best = c.Best[:min(len(c.Best), 3)]
		}
	}
}
func highCheck(out []r.PauseTable, b []r.Bar, m *r.Market, n int, ma []float64) {
	for t, p := range b {
		if p.Flags&r.High == 0 {
			continue
		}
		maxp, seen := 0., 0
		for i := t + 1; i < len(b) && b[i].Time <= p.Time+uint16(n); i++ {
			seen++
			maxp = max(maxp, b[i].C)
		}
		group := 4
		fate := uint8(4)
		if seen == n {
			k := t + n
			if !math.IsNaN(ma[k]) && !math.IsNaN(m.Rank(b, k, n)) {
				group = 0
				if b[k].C <= ma[k] {
					group += 2
				}
				if m.Rank(b, k, n) <= .5 {
					group++
				}
			}
			fate, _ = r.FlagFuture(b, k)
		}
		for i := range out {
			z := &out[i]
			z.Highs++
			if maxp*100 >= p.C*float64(100+z.Level)*(1-1e-12) {
				z.Breakout++
			} else if seen != n {
				z.Unknown++
			} else {
				z.Stall++
				z.Outcome[group][fate-1]++
			}
		}
	}
}
func relations(pilot bool) {
	start := time.Now()
	src := source()
	idx, e := r.Open(r.Dir)
	check(e)
	require(slices.Equal(src.Calendar, idx.Calendar), "日曆")
	file, e := os.Open(filepath.Join(r.Dir, "bars.bin"))
	check(e)
	defer file.Close()
	num := len(idx.Members)
	if pilot {
		num = 6
	}
	samples := make([]sample, num)
	year := make([]int, len(idx.Calendar))
	for j, d := range idx.Calendar {
		year[j] = int(d[3] - '3')
	}
	for i := range samples {
		m := idx.Members[i]
		b, e := r.ReadBars(file, m)
		check(e)
		q := sample{b: b, future: make([]r.Forward, len(b))}
		for k := m.Start; k < len(b); k++ {
			q.future[k] = r.Forward60(b, k)
		}
		q.turns = loadTurns(i, m, b, idx.Calendar)
		samples[i] = q
	}
	report := r.Relations{Shapes: r.PatternNames}
	grid := u.TrainingGrid()
	for n := 2; n <= 240; n++ {
		if pilot && !slices.Contains([]int{2, 5, 20, 240}, n) {
			continue
		}
		ctx, e := r.BuildMarket(num, n, func(id int) ([]r.Bar, error) { return samples[id].b, nil })
		check(e)
		var x r.Scale
		x.Period = n
		var ratios [3][]float64
		var windows []r.PauseTable
		if slices.Contains(grid.Days, n) {
			for _, k := range grid.Continuation {
				windows = append(windows, r.PauseTable{Days: n, Level: k})
			}
		}
		for id, q := range samples {
			m := idx.Members[id]
			r.Relate(&x, q.b, m.Start, year, ctx, q.future, func(z []uint8) { measureTurns(q, z, m, idx.Calendar, &x.Captures, &ratios) })
			if len(windows) > 0 {
				ma := r.Values(r.Describe(r.ID(6, n, 0, 0, 0)), q.b, nil)
				highCheck(windows, q.b, ctx, n, ma)
			}
		}
		for k, vs := range ratios {
			if len(vs) == 0 {
				continue
			}
			slices.Sort(vs)
			c := &x.Captures[k]
			c.Q1 = vs[(len(vs)-1)/4]
			c.Median = vs[(len(vs)-1)/2]
			c.Q3 = vs[3*(len(vs)-1)/4]
		}
		report.Scales = append(report.Scales, x)
		report.Highs = append(report.Highs, windows...)
	}
	if !pilot {
		check(report.Check())
		saveJSON("relations.json", report)
	}
	fmt.Printf("stocks=%d scales=%d contrasts=%d windows=%d seconds=%.2f\n", num, len(report.Scales), len(report.Scales)*r.NP, len(report.Highs), time.Since(start).Seconds())
}

// auditWindows uses the raw block reader to cross-check the server's
// sensitivity table. Only print the digest of the evidence, never prices.
func auditWindows() {
	_ = source()
	i, e := r.Open(r.Dir)
	check(e)
	file, e := os.Open(filepath.Join(r.Dir, "bars.bin"))
	check(e)
	defer file.Close()
	var x r.Relations
	load("relations.json", &x)
	check(x.Check())
	check(x.WindowControls(&i, func(j int) ([]r.Bar, error) { return r.ReadBars(file, i.Members[j]) }))
	digest, e := json.Marshal(x.Scales)
	check(e)
	fmt.Printf("sensitivity=%d comparison_rows=%d scales_sha256=%s\n", len(x.Scales)*2, len(x.Scales)*3, r.Hash(digest))
}
