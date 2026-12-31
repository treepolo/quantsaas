package main

import (
	"bufio"
	"fmt"
	"math"
	"os"
	"path/filepath"
	r "quantsaas/internal/saas/reversal"
	u "quantsaas/internal/universe"
	"sort"
	"time"
)

func plainReader(name string, off int64, out any) error {
	f, e := os.Open(filepath.Join(r.Dir, name))
	if e != nil {
		return e
	}
	defer f.Close()
	return r.ReadAt(f, off, out)
}
func censusDay(m *r.Moment, x float64) {
	if m.N == 0 {
		m.High = x
		m.Low = x
	}
	m.N++
	if x > 0 {
		m.Positive++
	}
	m.Sum += x
	m.Square += x * x
	m.High = max(m.High, x)
	m.Low = min(m.Low, x)
}

// Independent chronological replay, without masks, SIMD, GPU or event selection.
// Compare every counter, including missing days, years and top cases.
func validateColumn(idx r.Index, f r.Feature, load r.Load, market *r.Market, ranks [3][]uint32) float64 {
	var result r.Both
	var table r.Table
	offsets := u.TrainingGrid().Offsets
	for i, m := range idx.Members {
		b, e := load(i)
		check(e)
		v := r.Values(f, b, market)
		var ord [r.Days]int
		for j, x := range b {
			ord[x.Time] = j + 1
			if j >= m.Start && !math.IsNaN(v[j]) {
				censusDay(&table[72], v[j])
			}
		}
		var hit [5][3]int
		var risk [5]int
		var count [2][5]int
		var seen [2][3]bool
		var best [2][3]uint32
		for j := m.Start; j < len(b); j++ {
			x := b[j]
			for k := 0; k < 3; k++ {
				if x.Role&(1<<k) == 0 {
					continue
				}
				for z, off := range offsets {
					t := int(x.Time) + off
					if t < r.Warm || t >= r.Days || ord[t] == 0 {
						continue
					}
					value := v[ord[t]-1]
					if !math.IsNaN(value) {
						censusDay(&table[k*24+z], value)
					}
				}
			}
			code := r.Cross(f, b, v, j)
			if code == -2 {
				continue
			}
			year := int(idx.Calendar[x.Time][3] - '3')
			next := r.Adjacent(b, j+1)
			if next {
				risk[year]++
				for k := 0; k < 3; k++ {
					if b[j+1].Role&(1<<k) != 0 {
						hit[year][k]++
					}
				}
			}
			if code == 0 {
				continue
			}
			d := 0
			if code < 0 {
				d = 1
			}
			p := &result[d]
			p.Total++
			full := j+5 < len(b) && b[j+5].Time-x.Time == 5
			if full {
				p.Full5++
			}
			if next {
				p.Known++
				count[d][year]++
				if z := b[j+1].Fate; z > 0 {
					p.Fate[z-1]++
				}
			}
			for k := 0; k < 3; k++ {
				flag := uint8(1 << k)
				if x.Role&flag != 0 {
					p.Same[k]++
				}
				if b[j-1].Role&flag != 0 {
					p.Late[k]++
				}
				if full {
					for lag := 2; lag <= 5; lag++ {
						if b[j+lag].Role&flag != 0 {
							p.Early[k]++
							break
						}
					}
				}
				if !next {
					continue
				}
				a := b[j+1]
				if a.Role&flag != 0 {
					p.Hit[k]++
					p.Years[year][k]++
					seen[d][k] = true
					best[d][k] = max(best[d][k], ranks[k][m.From+j])
				} else if p.Miss[k] == 0 && (k == 0 && a.Flags&r.NoRally60 != 0 || k == 1 && a.Flags&r.NoFall20 != 0 || k == 2 && a.Flags&r.High != 0 && a.Flags&r.Continues != 0) {
					p.Miss[k] = uint32(m.From + j + 1)
				}
			}
		}
		for d := 0; d < 2; d++ {
			for k := 0; k < 3; k++ {
				p := &result[d]
				if seen[d][k] {
					p.Stocks[k]++
				}
				v := [4]uint32{p.Best[k], p.More[k][0], p.More[k][1], best[d][k]}
				sort.Slice(v[:], func(m, n int) bool { return v[m] > v[n] })
				p.Best[k] = v[0]
				p.More[k] = [2]uint32{v[1], v[2]}
				var sum float32
				for y, sz := range risk {
					if sz > 0 {
						sum += float32(hit[y][k]*count[d][y]) / float32(sz)
					}
				}
				p.Expected[k] += sum
			}
		}
	}
	reader := r.Reader(plainReader)
	q, e := reader.Signals(f.Column)
	check(e)
	for k, obs := range q {
		for j, y := range obs.Expected {
			require(math.Abs(float64(result[k].Expected[j]-y)) <= .01, fmt.Sprintf("期望 %d", f.Column))
			obs.Expected[j] = 0
			result[k].Expected[j] = 0
		}
		if result[k] != obs {
			panic(fmt.Sprintf("訊號 %d/%d 逐日與分組不符 %v %v", f.Column, k, result[k], obs))
		}
	}
	ref, e := reader.Profile(f.Column)
	check(e)
	var worst float64
	for i, z := range table {
		y := ref[i]
		diff := max(math.Abs(y.Sum-z.Sum)/max(1, math.Sqrt(z.Square*float64(z.N))), math.Abs(y.Square-z.Square)/max(1, z.Square), math.Abs(y.Low-z.Low)/max(1, math.Abs(z.Low)), math.Abs(y.High-z.High)/max(1, math.Abs(z.High)))
		if y.N != z.N || y.Positive != z.Positive || !(diff <= 1e-10) {
			panic(fmt.Sprintf("分布 %d/%d n=%d vs %d positive=%d vs %d diff=%g", f.Column, i, y.N, z.N, y.Positive, z.Positive, diff))
		}
		worst = max(worst, diff)
	}
	return worst
}
func replay(singles bool) {
	start := time.Now()
	idx, e := r.Open(r.Dir)
	check(e)
	f, e := os.Open(filepath.Join(r.Dir, "bars.bin"))
	check(e)
	defer f.Close()
	var ranks [3][]uint32
	ref, e := os.Open(filepath.Join(r.Dir, "labels.bin"))
	check(e)
	defer ref.Close()
	_, e = ref.Seek(64+r.Days, 0)
	check(e)
	in := bufio.NewReader(ref)
	for i := range ranks {
		ranks[i] = make([]uint32, r.AllBars)
		var n uint32
		read(in, &n)
		keys := make([]uint32, n)
		read(in, keys)
		for k := 1; k < len(keys); k++ {
			ranks[i][keys[k]] = uint32(k)
		}
	}
	all := make([][]r.Bar, r.Stocks)
	for k, m := range idx.Members {
		all[k], e = r.ReadBars(f, m)
		check(e)
	}
	load := func(k int) ([]r.Bar, error) { return all[k], nil }
	var ids []int
	if singles {
		for k := 0; k < 33; k++ {
			ids = append(ids, r.ID(k, 20, 0, 0, 0))
		}
		for _, k := range []int{6, 9, 18, 23, 24, 25, 27} {
			for _, n := range []int{2, 240} {
				ids = append(ids, r.ID(k, n, 0, 0, 0))
			}
		}
	} else {
		for _, s := range [][3]int{{2, 3, 2}, {2, 3, 240}, {12, 26, 9}, {12, 26, 26}, {114, 115, 116}, {3, 240, 3}, {176, 237, 229}, {239, 240, 240}} {
			for k := 33; k <= 36; k++ {
				ids = append(ids, r.ID(k, 0, s[0], s[1], s[2]))
			}
		}
	}
	n := 0
	var ctx *r.Market
	var worst float64
	for _, id := range ids {
		feature := r.Describe(id)
		period := r.MarketPeriod(feature)
		if period != 0 && period != n {
			ctx = nil
			ctx, e = r.BuildMarket(r.Stocks, period, load)
			check(e)
			n = period
		}
		worst = max(worst, validateColumn(idx, feature, load, ctx, ranks))
	}
	fmt.Printf("chronological columns=%d cells=%d min_sources=1707 relative=%.3g seconds=%.2f\n", len(ids), 73*len(ids), worst, time.Since(start).Seconds())
}
