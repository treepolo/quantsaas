//go:build capacity && windows

package main

import (
	"bufio"
	"encoding/binary"
	"math"
	"math/bits"
	"os"
	u "quantsaas/internal/universe"
	"runtime"
	"sync"
	"testing"
	"time"
)

// One unconditional distribution and three anchor roles at each of 24 offsets.
// Only timing and counts leave this test.
type moment struct {
	N, Positive            int64
	Sum, Square, Low, High float64
}

func (m *moment) add(x float64) {
	if m.N == 0 || x < m.Low {
		m.Low = x
	}
	if m.N == 0 || x > m.High {
		m.High = x
	}
	m.N++
	if x > 0 {
		m.Positive++
	}
	m.Sum += x
	m.Square += x * x
}

type summary [73]moment

func (dst *summary) collect(s *sampleStock, x []float64, first int) {
	first = max(first, s.Start)
	if first >= len(x) {
		return
	}
	for _, v := range x[first:] {
		if !math.IsNaN(v) {
			dst[72].add(v)
		}
	}
	for _, r := range s.Refs {
		if r.Bar < first {
			continue
		}
		v := x[r.Bar]
		if math.IsNaN(v) {
			continue
		}
		for b := r.Roles; b != 0; b &= b - 1 {
			dst[24*bits.TrailingZeros8(b)+int(r.Offset)].add(v)
		}
	}
}
func (dst *summary) merge(src *summary) {
	for i, m := range src {
		if m.N == 0 {
			continue
		}
		d := &dst[i]
		if d.N == 0 || m.Low < d.Low {
			d.Low = m.Low
		}
		if d.N == 0 || m.High > d.High {
			d.High = m.High
		}
		d.N += m.N
		d.Positive += m.Positive
		d.Sum += m.Sum
		d.Square += m.Square
	}
}

// Same initialization and arithmetic as universe's "ema" (SMA seed).
func avg(x, out []float64, n int, exp bool) {
	if n > len(x) {
		return
	}
	sum := 0.
	for _, v := range x[:n] {
		sum += v
	}
	last := sum / float64(n)
	out[n-1] = last
	if exp {
		for j := n; j < len(x); j++ {
			last += (x[j] - last) * 2 / float64(n+1)
			out[j] = last
		}
	} else {
		for j := n; j < len(x); j++ {
			sum += x[j] - x[j-n]
			out[j] = sum / float64(n)
		}
	}
}
func diff(a, b, out []float64, first int) {
	for j := first; j < len(out); j++ {
		out[j] = a[j] - b[j]
	}
}
func verifyMACD(t *testing.T, a sample) {
	s := a.Stocks[0]
	for _, v := range [][3]int{{2, 3, 2}, {12, 26, 9}, {120, 240, 240}} {
		f, l, g := v[0], v[1], v[2]
		ev, e := u.NewEventScan([]u.Expr{
			{ID: "c", Op: "close"}, {ID: "f", Op: "ema", Args: []string{"c"}, N: f}, {ID: "l", Op: "ema", Args: []string{"c"}, N: l},
			{ID: "d", Op: "sub", Args: []string{"f", "l"}}, {ID: "s", Op: "ema", Args: []string{"d"}, N: g}, {ID: "h", Op: "sub", Args: []string{"d", "s"}},
		}, u.EventSpec{Trigger: "c", Kind: "move", Inspect: []string{"d", "s", "h"}, Horizon: 1, Direction: "up"})
		check(t, e)
		ev.Detail = true
		n := len(s.C)
		for j, d := range s.Days {
			check(t, ev.Add([]u.Frame{{Day: a.Calendar[d], Bars: []u.Price{{Symbol: "a", Open: s.O[j], High: s.H[j], Low: s.L[j], Close: s.C[j]}}}}))
		}
		result, e := ev.Result()
		check(t, e)
		if len(result.Cases) != n-1 || n < l+g {
			t.Fatal("unexpected reference path")
		}
		x, y, z := make([]float64, n), make([]float64, n), make([]float64, n)
		avg(s.C, x, f, true)
		avg(s.C, y, l, true)
		diff(x, y, z, l-1)
		avg(z[l-1:], y[l-1:], g, true)
		diff(z, y, x, l+g-2)
		for i, c := range result.Cases {
			for key, values := range map[string][]float64{"d": z, "s": y, "h": x} {
				val, ok := c.Path[0].Indicators[key]
				start := l + g - 2
				if key == "d" {
					start = l - 1
				}
				if ok != (i >= start) || ok && math.Abs(val-values[i]) > 1e-9 {
					t.Fatalf("reference mismatch %v %d %s", v, i, key)
				}
			}
		}
	}
	var counts summary
	var total int64
	for j := range a.Stocks {
		p := &a.Stocks[j]
		counts.collect(p, p.C, 0)
	}
	for _, m := range counts[:72] {
		total += m.N
	}
	if total != 2485166 || counts[72].N != 1873975 {
		t.Fatal("reference count mismatch")
	}
}

type span struct{ fast, slow int }

func pairs(count, phase, phases int) []span {
	var p []span
	for long := 3; long <= 240; long++ {
		for short := 2; short < long; short++ {
			p = append(p, span{short, long})
		}
	}
	out := make([]span, count)
	for i := range out {
		out[i] = p[((i*phases+phase)*2+1)*len(p)/(2*count*phases)]
	}
	return out
}

// type 0: SMA and EMA pair spreads. 1: MACD arithmetic only. 2: histogram
// with summaries. 3: signal and histogram with summaries. DIF is shared.
func batch(a sample, pp []span, mode int) []summary {
	const workers = 4
	var wg sync.WaitGroup
	var parts [workers][]summary
	width := []int{2, 1, 239, 478}[mode]
	for w := range workers {
		wg.Go(func() {
			sums := make([]summary, width*len(pp))
			parts[w] = sums
			n := len(a.Calendar)
			buf := make([]float64, 5*n)
			for si := w; si < len(a.Stocks); si += workers {
				s := &a.Stocks[si]
				size := len(s.C)
				x, y, d, signal, hist := buf[:size], buf[n:n+size], buf[2*n:2*n+size], buf[3*n:3*n+size], buf[4*n:4*n+size]
				for j, p := range pp {
					k := j * width
					first := p.slow - 1
					if first >= size {
						continue
					}
					avg(s.C, x, p.fast, true)
					avg(s.C, y, p.slow, true)
					diff(x, y, d, first)
					if mode == 0 {
						sums[k].collect(s, d, first)
						avg(s.C, x, p.fast, false)
						avg(s.C, y, p.slow, false)
						diff(x, y, d, first)
						sums[k+1].collect(s, d, first)
						continue
					}
					for g := 2; g <= 240; g++ {
						start := first + g - 1
						if start >= size {
							break
						}
						avg(d[first:], signal[first:], g, true)
						diff(d, signal, hist, start)
						if mode == 1 {
							sums[k][0].add(hist[size-1])
							continue
						}
						sums[k+g-2].collect(s, hist, start)
						if mode == 3 {
							sums[k+239+g-2].collect(s, signal, start)
						}
					}
				}
			}
		})
	}
	wg.Wait()
	for _, p := range parts[1:] {
		for i := range p {
			parts[0][i].merge(&p[i])
		}
	}
	return parts[0]
}
func saveBatch(t *testing.T, z []summary) (int64, float64) {
	start := time.Now()
	f, err := os.CreateTemp(".cache/stage2time", "block-*.tmp")
	check(t, err)
	defer os.Remove(f.Name())
	buf := bufio.NewWriterSize(f, 1<<18)
	for i := range z {
		check(t, binary.Write(buf, binary.LittleEndian, &z[i]))
	}
	check(t, buf.Flush())
	check(t, f.Sync())
	n, e := f.Seek(0, 1)
	check(t, e)
	check(t, f.Close())
	if n != int64(len(z)*73*48) {
		t.Fatal("incomplete block")
	}
	return n, time.Since(start).Seconds()
}
func TestCapacityGrid(t *testing.T) {
	a := loadSample(t)
	verifyMACD(t, a)
	for mode := 0; mode <= 3; mode++ {
		count, passes := 8, 3
		if mode == 0 {
			count = 128
		}
		if mode == 1 {
			passes = 1
		}
		for i := 0; i < passes; i++ {
			pp := pairs(count, i, passes)
			runtime.GC()
			start := time.Now()
			z := batch(a, pp, mode)
			sec := time.Since(start).Seconds()
			for j := range z {
				m := z[j][72]
				if mode == 1 {
					m = z[j][0]
				}
				if m.N == 0 || math.IsNaN(m.Sum) || math.IsInf(m.Square, 0) {
					t.Fatal("bad projection")
				}
			}
			var bytes int64
			var write float64
			if mode == 3 {
				bytes, write = saveBatch(t, z)
			}
			t.Logf("mode=%d pairs=%d batch=%d secs=%.4f bytes=%d write=%.4f", mode, count, i, sec, bytes, write)
		}
	}
}
