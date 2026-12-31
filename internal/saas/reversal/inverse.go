package reversal

import (
	"math"
)

// Direct inversion for one training signal date. Pages are always in physical
// column order. A transition near the numerical guard is recomputed by the
// original recurrence; it is never dropped or rounded to zero.
type Matrix struct {
	Symbol, Date string
	Role, Next   uint8
	NextKnown    bool
	Step         int
	state        []int8
	Count        [Families][4]int
}
type Matched struct {
	Symbol, Date      string
	Role, Next        uint8
	NextKnown         bool
	Step, Total, From int
	Count             [Families][4]int
	Rows              []Feature
}

func (m *Matrix) Page(fam, way, start, size int) Matched {
	out := Matched{Symbol: m.Symbol, Date: m.Date, Role: m.Role, Next: m.Next, NextKnown: m.NextKnown, Step: m.Step, From: start, Count: m.Count, Rows: []Feature{}}
	code := int8(1 - 2*way)
	for f, a := range m.Count {
		if fam < 0 || f == fam {
			out.Total += a[way]
		}
	}
	if start >= out.Total {
		return out
	}
	for id, q := range m.state {
		if q != code {
			continue
		}
		if fam >= 0 && fam != Describe(id).Family {
			continue
		}
		if start > 0 {
			start--
			continue
		}
		out.Rows = append(out.Rows, Describe(id))
		if len(out.Rows) == size {
			break
		}
	}
	return out
}
func (m *Matrix) put(id, k, code int) {
	m.state[id] = int8(code)
	var a int
	switch code {
	case 1:
		a = 0
	case -1:
		a = 1
	case 0:
		a = 2
	default:
		a = 3
	}
	m.Count[k][a]++
}

// Only the last three quoted dates are needed for the market series. Do
// not materialize a 239 x symbol x day array in the server.
type dateMarket struct {
	over, newHigh, net, rank [241]float64
	ma, returns              [241]int
	up, obs                  int
}

func (z *dateMarket) add(b []Bar, j int, target []Bar, t int) {
	if j < 0 {
		return
	}
	if j > 0 {
		z.obs++
		if b[j].C > b[j-1].C {
			z.up++
		}
	}
	price := b[j].C
	high := 0.
	sum := price
	for n := 1; n <= 240 && j >= n-1; n++ {
		if n > 1 {
			sum += b[j+1-n].C
		}
		nf := float64(n)
		if n >= 2 {
			ma := sum / nf
			// When the comparison is close enough for summation order to matter,
			// reproduce the market calculator's rolling order from the first bar.
			if math.Abs(price-ma) <= 1e-8*max(price, ma) {
				s := 0.
				for u := 0; u <= j; u++ {
					if u >= n {
						s += b[u].C - b[u-n].C
					} else {
						s += b[u].C
					}
				}
				ma = s / nf
			}
			z.ma[n]++
			if price > ma {
				z.over[n]++
			}
		}
		if n > j {
			continue
		}
		high = max(high, b[j-n].C)
		if n < 2 {
			continue
		}
		z.returns[n]++
		if price > high {
			z.newHigh[n]++
		}
		val := price/b[j-n].C - 1
		z.net[n] += val
		if t >= n && val <= target[t].C/target[t-n].C-1 {
			z.rank[n]++
		}
	}
}
func (z *dateMarket) feature(k, n int, b []Bar, t int) float64 {
	if t < 0 {
		return math.NaN()
	}
	switch k {
	case 5:
		return float64(z.up) / float64(z.obs)
	case 28:
		return z.over[n] / float64(z.ma[n])
	case 29:
		return z.newHigh[n] / float64(z.returns[n])
	case 30:
		if t >= n {
			return z.rank[n] / float64(z.returns[n])
		}
	case 31:
		if t >= n {
			return b[t].C/b[t-n].C - 1 - z.net[n]/float64(z.returns[n])
		}
	}
	return math.NaN()
}
func (v *View) Invert(i *Index, sym, date string) (*Matrix, error) {
	step := i.StockFor(sym)
	d := i.Day(date)
	if step < 0 || d < 0 {
		return nil, Err
	}
	b, e := v.Series(i.Members[step])
	if e != nil {
		return nil, e
	}
	t := quoteAt(b, d)
	if !Adjacent(b, t) {
		return nil, Err
	}
	out := &Matrix{Symbol: sym, Date: date, Step: step, Role: b[t].Role, state: make([]int8, Columns)}
	if Adjacent(b, t+1) {
		out.Next = b[t+1].Role
		out.NextKnown = true
	}
	var z [3]dateMarket
	for _, s := range i.Members {
		rows, e := v.Series(s)
		if e != nil {
			return nil, e
		}
		for delta := 0; delta < 3 && delta <= t; delta++ {
			day := t - delta
			j := quoteAt(rows, int(b[day].Time))
			z[delta].add(rows, j, b, day)
		}
	}
	b = b[:t+1]
	for col := 0; col < Single; col++ {
		f := Describe(col)
		k := f.Family
		n := MarketPeriod(f)
		var x []float64
		if n == 0 {
			x = Values(f, b, nil)
		} else {
			x = make([]float64, t+1)
			for j := 0; j < 3 && j <= t; j++ {
				if k == 32 {
					x[t-j] = math.NaN()
					if j < 2 && t-j > n {
						x[t-j] = z[j].feature(30, n, b, t-j) - z[j+1].feature(30, n, b, t-j-1)
					}
				} else {
					x[t-j] = z[j].feature(k, n, b, t-j)
				}
			}
		}
		out.put(col, k, Cross(f, b, x, t))
	}
	out.multi(b)
	return out, nil
}
func change(a, b float64) int {
	if b > 0 && a <= 0 {
		return 1
	}
	if b <= 0 && a > 0 {
		return -1
	}
	return 0
}
func (m *Matrix) multi(b []Bar) {
	t := len(b) - 1
	ema := make([][Days]float64, 241)
	sum := make([][480]float64, 241)
	var power [241][479]float64
	high := 0.
	for _, q := range b {
		high = max(high, q.C)
	}
	for p := 2; p <= 240 && p <= t; p++ {
		s := 0.
		for j := 0; j < p; j++ {
			s += b[j].C
		}
		s /= float64(p)
		for j := p - 1; j <= t; j++ {
			if j >= p {
				s += (b[j].C - s) * 2 / float64(p+1)
			}
			ema[p][j] = s
			if j < 479 {
				sum[p][j+1] = sum[p][j] + s
			}
		}
		decay := 1 - 2/float64(p+1)
		for k := 3; k <= min(478, t-1); k++ {
			power[p][k] = math.Pow(decay, float64(t-1-k))
		}
	}
	for l := 3; l <= 240; l++ {
		for f := 2; f < l; f++ {
			base := Single + Width*At(f, l)
			a, z := &ema[f], &ema[l]
			if t < l {
				for j := 0; j < Width; j++ {
					k := 33 + j
					if j >= 2 {
						k = 35 + j%2
					}
					m.put(base+j, k, -2)
				}
				continue
			}
			ma := Describe(base)
			m.put(base, 33, Cross(ma, b, Values(ma, b, nil), t))
			prev, cur := a[t-1]-z[t-1], a[t]-z[t]
			m.put(base+1, 34, change(prev, cur))
			for g := 2; g <= 240; g++ {
				col := base + 2 + 2*(g-2)
				k := l + g - 2
				if t <= k {
					m.put(col, 35, -2)
					m.put(col+1, 36, -2)
					continue
				}
				var y float64
				direct := g == f || g == l
				if !direct {
					alpha, beta := float64(f-1)/float64(f-g), float64(l-1)/float64(l-g)
					eg := &ema[g]
					at := alpha*(a[t-1]-eg[t-1]) - beta*(z[t-1]-eg[t-1])
					start := alpha*(a[k]-eg[k]) - beta*(z[k]-eg[k])
					seed := (sum[f][k+1] - sum[f][l-1] - (sum[l][k+1] - sum[l][l-1])) / float64(g)
					y = at + (seed-start)*power[g][k]
					next := y + (cur-y)*2/float64(g+1)
					eps := 1e-8 * high
					direct = min(math.Abs(y), math.Abs(next), math.Abs(prev-y), math.Abs(cur-next)) < eps
				}
				if direct {
					y = 0
					for j := l - 1; j <= k; j++ {
						y += a[j] - z[j]
					}
					y /= float64(g)
					for j := k + 1; j < t; j++ {
						y += (a[j] - z[j] - y) * 2 / float64(g+1)
					}
				}
				next := y + (cur-y)*2/float64(g+1)
				m.put(col, 35, change(y, next))
				m.put(col+1, 36, change(prev-y, cur-next))
			}
		}
	}
}
