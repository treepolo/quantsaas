package reversal

import (
	"math"
	"sort"
)

// Market is calculated from prices available on each date, without the
// retrospective labels. Each rank uses the right end of its tie group.
type Market struct {
	up, over, newHigh, mean [Days]float64
	returns                 [Days][]float64
}
type Load func(int) ([]Bar, error)

func BuildMarket(size, n int, load Load) (*Market, error) {
	if n < 2 || n > 240 {
		return nil, Err
	}
	m := new(Market)
	var den [3][Days]int
	for id := 0; id < size; id++ {
		b, e := load(id)
		if e != nil {
			return nil, e
		}
		var sum float64
		var deque [Days]int
		head, tail := 0, 0
		for t, x := range b {
			d := x.Time
			if t > 0 {
				den[0][d]++
				if x.C > b[t-1].C {
					m.up[d]++
				}
			}
			if t < n {
				sum += x.C
			} else {
				sum += x.C - b[t-n].C
			}
			if t >= n-1 {
				den[1][d]++
				if x.C > sum/float64(n) {
					m.over[d]++
				}
			}
			for head < tail && deque[head] < t-n {
				head++
			}
			if t >= n {
				den[2][d]++
				if x.C > b[deque[head]].C {
					m.newHigh[d]++
				}
				ret := x.C/b[t-n].C - 1
				m.mean[d] += ret
				m.returns[d] = append(m.returns[d], ret)
			}
			for head < tail && b[deque[tail-1]].C <= x.C {
				tail--
			}
			deque[tail] = t
			tail++
		}
	}
	for d := 0; d < Days; d++ {
		sort.Float64s(m.returns[d])
		for j, a := range []*[Days]float64{&m.up, &m.over, &m.newHigh, &m.mean} {
			de := den[min(j, 2)][d]
			if de > 0 {
				a[d] /= float64(de)
			} else {
				a[d] = math.NaN()
			}
		}
	}
	return m, nil
}
func (m *Market) Rank(b []Bar, t, n int) float64 {
	if t < n {
		return math.NaN()
	}
	r := b[t].C/b[t-n].C - 1
	v := m.returns[b[t].Time]
	return float64(sort.Search(len(v), func(i int) bool { return v[i] > r })) / float64(len(v))
}
func MarketPeriod(x Feature) int {
	if x.Family == 5 {
		return 2
	}
	if x.Family >= 28 && x.Family <= 32 {
		return x.N
	}
	return 0
}

func dual(x Feature, b []Bar, v []float64) {
	f, l, g := x.F, x.L, x.G
	if len(b) < l {
		return
	}
	a, z := 0., 0.
	for j := 0; j < f; j++ {
		a += b[j].C
	}
	if x.Family != 33 {
		a /= float64(f)
	}
	for j := f; j < l; j++ {
		if x.Family == 33 {
			a += b[j].C - b[j-f].C
		} else {
			a += (b[j].C - a) * 2 / float64(f+1)
		}
	}
	for j := 0; j < l; j++ {
		z += b[j].C
	}
	if x.Family != 33 {
		z /= float64(l)
	}
	y := 0.
	for j := l - 1; j < len(b); j++ {
		if x.Family == 33 {
			if j >= l {
				a += b[j].C - b[j-f].C
				z += b[j].C - b[j-l].C
			}
			v[j] = a/float64(f) - z/float64(l)
			continue
		}
		if j >= l {
			a += (b[j].C - a) * 2 / float64(f+1)
			z += (b[j].C - z) * 2 / float64(l+1)
		}
		d := a - z
		if g == 0 {
			v[j] = d
			continue
		}
		if j <= l+g-2 {
			y += d
			if j != l+g-2 {
				continue
			}
			y /= float64(g)
		} else {
			y += (d - y) * 2 / float64(g+1)
		}
		if x.Family == 35 {
			v[j] = y
		} else {
			v[j] = d - y
		}
	}
}

// Values reproduces the archived column, including its own first valid bar.
// Missing observations are absent, with separate adjacency checks for triggers.
func Values(x Feature, b []Bar, m *Market) []float64 {
	v := make([]float64, len(b))
	for j := range v {
		v[j] = math.NaN()
	}
	k, n := x.Family, x.N
	if k < 0 || MarketPeriod(x) > 0 && m == nil {
		return v
	}
	if k >= 33 {
		dual(x, b, v)
		return v
	}
	if n == 0 {
		n = 2
	}
	nf := float64(n)
	alpha := 2 / (nf + 1)
	var sum, sq, ema, up, dn, atr, ups, sr, sr2, neg float64
	var ret [Days]float64
	for j, p := range b {
		c, h, l, o := p.C, p.H, p.L, p.O
		d := p.Time
		switch k {
		case 0:
			v[j] = .5
			if h != l {
				v[j] = (c - l) / (h - l)
			}
			continue
		case 1:
			v[j] = (c - o) / o
			continue
		case 2:
			v[j] = (h - max(c, o)) / o
			continue
		case 3:
			v[j] = (min(c, o) - l) / o
			continue
		case 4:
			if j > 0 {
				v[j] = o/b[j-1].C - 1
			}
			continue
		case 5:
			v[j] = m.up[d]
			continue
		case 28:
			v[j] = m.over[d]
			continue
		case 29:
			v[j] = m.newHigh[d]
			continue
		case 30:
			v[j] = m.Rank(b, j, n)
			continue
		case 31:
			if j >= n {
				v[j] = c/b[j-n].C - 1 - m.mean[d]
			}
			continue
		case 32:
			if j > n {
				v[j] = m.Rank(b, j, n) - m.Rank(b, j-1, n)
			}
			continue
		}
		if k == 8 {
			if j >= n {
				v[j] = c/b[j-n].C - 1
			}
			continue
		}
		if k == 15 || k == 16 {
			if j > 0 {
				r := math.Log(c / b[j-1].C)
				ret[j] = r
				old := 0.
				if j >= n {
					old = ret[j-n]
				}
				sr += r
				sr -= old
				sr2 += r * r
				sr2 -= old * old
				neg += min(0., r) * min(0., r)
				neg -= min(0., old) * min(0., old)
			}
			if j >= n {
				v[j] = math.Sqrt(max(0, sr2/nf-sr/nf*(sr/nf))) * (math.Sqrt(252.) * 100)
				if k == 16 {
					v[j] = math.Sqrt(max(0, neg/nf)) * (math.Sqrt(504.) * 100)
				}
			}
			continue
		}
		prevMA, prevEMA := sum/nf, ema
		sum += c
		sq += c * c
		if j >= n {
			a := b[j-n].C
			sum -= a
			sq -= a * a
		}
		ema = c
		if j > 0 {
			ema = float64(alpha*c) + float64((1-alpha)*prevEMA)
		}
		tr := h - l
		if j > 0 {
			last := b[j-1].C
			change := c - last
			tr = max(tr, math.Abs(h-last), math.Abs(l-last))
			up += (max(change, 0) - up) / float64(min(j, n))
			dn += (max(-change, 0) - dn) / float64(min(j, n))
			if change > 0 {
				ups++
			}
			if j > n && b[j-n].C > b[j-n-1].C {
				ups--
			}
		}
		atr += (tr - atr) / float64(min(n, j+1))
		if j < n-1 {
			continue
		}
		ma := sum / nf
		switch k {
		case 6:
			v[j] = ma
		case 7:
			v[j] = ema
		case 9:
			if j >= n {
				v[j] = 50
				if up+dn > 0 {
					v[j] = 100 * up / (up + dn)
				}
			}
		case 10:
			v[j] = atr
		case 11, 12, 13, 24, 25, 26, 27:
			end := j
			if k == 24 || k == 25 {
				if j < n {
					continue
				}
				end--
			}
			high, low, peak, below := b[end].H, b[end].L, b[end].C, 0
			for a := end - n + 1; a <= end; a++ {
				high = max(high, b[a].H)
				low = min(low, b[a].L)
				peak = max(peak, b[a].C)
				if b[a].C <= c {
					below++
				}
			}
			switch k {
			case 11:
				v[j] = high
			case 12:
				v[j] = low
			case 13:
				v[j] = .5
				if high-low > 1e-9 {
					v[j] = (c - low) / (high - low)
				}
			case 24:
				v[j] = c/high - 1
			case 25:
				v[j] = c/low - 1
			case 26:
				v[j] = c/peak - 1
			case 27:
				v[j] = float64(below) / nf
			}
		case 14:
			if j >= n {
				move := 0.
				for a := j - n + 1; a <= j; a++ {
					move += math.Abs(b[a].C - b[a-1].C)
				}
				v[j] = 0
				if move > 1e-9 {
					v[j] = math.Abs(c-b[j-n].C) / move
				}
			}
		case 17:
			if j >= n {
				v[j] = ma - prevMA
			}
		case 18:
			if j >= n {
				v[j] = ema - prevEMA
			}
		case 19:
			v[j] = c/ma - 1
		case 20:
			v[j] = c/ema - 1
		case 21:
			if j >= n {
				v[j] = ups / nf
			}
		case 22, 23:
			v[j] = math.Sqrt(max(0, (sq-sum*ma)/nf))
			if k == 23 {
				v[j] = 4 * v[j] / ma
			}
		}
	}
	return v
}
func State(f Feature, b []Bar, v []float64, j int) int {
	if j < 0 || j >= len(v) || math.IsNaN(v[j]) {
		return -1
	}
	x := v[j]
	var yes bool
	switch f.Family {
	case 0, 5, 13, 14, 21, 27, 28, 30:
		yes = x > .5
	case 9:
		yes = x > 50
	case 6, 7:
		yes = b[j].C > x
	case 26:
		yes = x >= 0
	case 2, 3, 10, 11, 12, 15, 16, 22, 23, 29:
		if j == 0 || math.IsNaN(v[j-1]) {
			return -1
		}
		yes = x > v[j-1]
	default:
		yes = x > 0
	}
	if yes {
		return 1
	}
	return 0
}

// 1 enters the indicated state, -1 leaves it, 0 unchanged, -2 unavailable.
func Cross(f Feature, b []Bar, v []float64, t int) int {
	if !Adjacent(b, t) || b[t].Time < Warm {
		return -2
	}
	p, q := State(f, b, v, t-1), State(f, b, v, t)
	if p < 0 || q < 0 {
		return -2
	}
	return q - p
}
