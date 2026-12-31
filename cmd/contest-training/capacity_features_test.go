//go:build capacity && windows

package main

import (
	"cmp"
	"math"
	core "quantsaas/internal/researchcore"
	"runtime"
	"slices"
	"sync"
	"testing"
	"time"
)

// This is workload sampling, not a filter on periods for research.
var lengths = []int{2, 18, 34, 50, 66, 82, 98, 114, 129, 145, 161, 177, 193, 209, 225, 240}
var base = []string{"sma", "ema", "roc", "rsi", "atr", "highest", "lowest", "box", "efficiency", "volatility", "downside"}

func localSeries(s *sampleStock, sums []summary, n int, bars []core.Bar) {
	var x [32][]float64
	for k, kind := range base {
		v, e := core.Indicator(bars, core.Input{Kind: kind, Period: n})
		if e != nil {
			panic(e)
		}
		x[k] = v
	}
	// slope SMA/EMA, deviations, proportion up, SD, normalized BB width,
	// distance to previous high/low, drawdown, price percentile.
	for k := 11; k < 22; k++ {
		x[k] = make([]float64, len(s.C))
	}
	var up, sum, sq float64
	for j, c := range s.C {
		sum += c
		sq += c * c
		if j > 0 && c > s.C[j-1] {
			up++
		}
		if j >= n {
			old := s.C[j-n]
			sum -= old
			sq -= old * old
			if j > n && s.C[j-n] > s.C[j-n-1] {
				up--
			}
		}
		if j+1 < n {
			continue
		}
		ma := x[0][j]
		x[13][j] = c/ma - 1
		x[14][j] = c/x[1][j] - 1
		x[16][j] = math.Sqrt(max(0, (sq-sum*ma)/float64(n)))
		x[17][j] = 4 * x[16][j] / ma
		hi, below := c, 0
		for _, v := range s.C[j+1-n : j+1] {
			hi = max(hi, v)
			if v <= c {
				below++
			}
		}
		x[20][j] = c/hi - 1
		x[21][j] = float64(below) / float64(n)
		if j < n {
			continue
		}
		x[11][j] = ma - x[0][j-1]
		x[12][j] = x[1][j] - x[1][j-1]
		x[15][j] = up / float64(n)
		x[18][j] = c/x[5][j-1] - 1
		x[19][j] = c/x[6][j-1] - 1
	}
	for k := 0; k < 22; k++ {
		first := n - 1
		switch k {
		case 11, 12, 15, 18, 19:
			first = n
		}
		sums[k].collect(s, x[k], first)
	}
}
func candles(s *sampleStock, sums []summary, b []core.Bar) {
	ibs, e := core.Indicator(b, core.Input{Kind: "ibs"})
	if e != nil {
		panic(e)
	}
	sums[0].collect(s, ibs, 0)
	x := make([]float64, len(b))
	for k := 1; k <= 4; k++ {
		for j, p := range b {
			switch k {
			case 1:
				x[j] = (p.Close - p.Open) / p.Open
			case 2:
				x[j] = (p.High - max(p.Open, p.Close)) / p.Open
			case 3:
				x[j] = (min(p.Open, p.Close) - p.Low) / p.Open
			case 4:
				if j > 0 {
					x[j] = p.Open/b[j-1].Close - 1
				}
			}
		}
		first := 0
		if k == 4 {
			first = 1
		}
		sums[k].collect(s, x, first)
	}
}

func localPass(a sample, grid []int) []summary {
	var wg sync.WaitGroup
	var work [4][]summary
	for w := range work {
		wg.Go(func() {
			sums := make([]summary, 5+len(grid)*22)
			work[w] = sums
			for i := w; i < len(a.Stocks); i += len(work) {
				s := &a.Stocks[i]
				b := make([]core.Bar, len(s.C))
				for j := range b {
					b[j] = core.Bar{Open: s.O[j], High: s.H[j], Low: s.L[j], Close: s.C[j]}
				}
				candles(s, sums, b)
				for j, n := range grid {
					localSeries(s, sums[5+j*22:], n, b)
				}
			}
		})
	}
	wg.Wait()
	for _, sums := range work[1:] {
		for i := range sums {
			work[0][i].merge(&sums[i])
		}
	}
	return work[0]
}

type ranked struct {
	symbol int
	value  float64
}

// One period at a time: date-major ranks, time-series updates per stock.
// One rank change lag for this timing profile. No return values are logged.
func marketPass(a sample, grid []int) []summary {
	nday, ns := len(a.Calendar), len(a.Stocks)
	ranks := make([]float64, nday*ns)
	out := make([]summary, 1+5*len(grid))
	for k, n := range grid {
		for i := range ranks {
			ranks[i] = math.NaN()
		}
		var num, den [4][]float64
		for j := range num {
			num[j] = make([]float64, nday)
			den[j] = make([]float64, nday)
		}
		ma := make([]float64, nday)
		for i, s := range a.Stocks {
			avg(s.C, ma, n, false)
			for j, d := range s.Days {
				c := s.C[j]
				if k == 0 && j > 0 {
					den[0][d]++
					if c > s.C[j-1] {
						num[0][d]++
					}
				}
				if j >= n-1 {
					den[1][d]++
					if c > ma[j] {
						num[1][d]++
					}
				}
				if j < n {
					continue
				}
				den[2][d]++
				if c > slices.Max(s.C[j-n:j]) {
					num[2][d]++
				}
				r := c/s.C[j-n] - 1
				den[3][d]++
				num[3][d] += r
				ranks[d*ns+i] = r
			}
		}
		row := make([]ranked, 0, ns)
		for day := range nday {
			for j := range num {
				num[j][day] /= den[j][day]
			}
			row = row[:0]
			v := ranks[day*ns : (day+1)*ns]
			for id, r := range v {
				if !math.IsNaN(r) {
					row = append(row, ranked{id, r})
				}
			}
			slices.SortFunc(row, func(x, y ranked) int { return cmp.Compare(x.value, y.value) })
			for j := 0; j < len(row); {
				p := j + 1
				for p < len(row) && row[p].value == row[j].value {
					p++
				}
				for ; j < p; j++ {
					v[row[j].symbol] = float64(p) / float64(len(row))
				}
			}
		}
		var x [6][]float64
		for j := range x {
			x[j] = make([]float64, nday)
		}
		for i := range a.Stocks {
			s := &a.Stocks[i]
			for j, d := range s.Days {
				for g := 0; g < 3; g++ {
					x[g][j] = num[g][d]
				}
				x[3][j] = ranks[d*ns+i]
				if j >= n {
					x[4][j] = s.C[j]/s.C[j-n] - 1 - num[3][d]
				}
				if j > n {
					x[5][j] = x[3][j] - x[3][j-1]
				}
			}
			for g, f := range []int{0, 0, 0, n, n, n + 1} {
				if g == 0 && k > 0 {
					continue
				}
				idx := 0
				if g > 0 {
					idx = k*5 + g
				}
				out[idx].collect(s, x[g][:len(s.C)], f)
			}
		}
	}
	return out
}
func TestCapacityFeatures(t *testing.T) {
	a := loadSample(t)
	for _, pass := range []struct {
		name string
		f    func(sample, []int) []summary
	}{{"local", localPass}, {"market", marketPass}} {
		runtime.GC()
		now := time.Now()
		z := pass.f(a, lengths)
		elapsed := time.Since(now).Seconds()
		for k := range z {
			if z[k][72].N == 0 || math.IsNaN(z[k][72].Sum) || math.IsInf(z[k][72].Square, 0) {
				t.Fatalf("invalid %s %d", pass.name, k)
			}
		}
		if z[0][72].N != 1873975 {
			t.Fatalf("calendar %s %d", pass.name, z[0][72].N)
		}
		t.Logf("%s periods=%d outputs=%d seconds=%.4f", pass.name, len(lengths), len(z), elapsed)
	}
}
