package structure

import (
	"math"
	"testing"
)

func brute(x, y []float64) float64 {
	a, b := 0., 0.
	for j, v := range x {
		a += v
		b += y[j]
	}
	a /= float64(len(x))
	b /= float64(len(x))
	var u, v, h float64
	for j := range x {
		p, q := x[j]-a, y[j]-b
		u += p * p
		v += q * q
		h += p * q
	}
	if !(u > 1e-16 && v > 1e-16) {
		return 0
	}
	return h / math.Sqrt(u*v)
}
func TestNetwork(t *testing.T) {
	raw := make([][]float64, 8)
	for i := range raw {
		raw[i] = make([]float64, 100)
		for j := range raw[i] {
			raw[i][j] = .01*math.Cos(float64((i+1)*j)/11) + float64(i*j)/40000
		}
	}
	raw[2][48] = math.NaN()
	raw[6][40] = math.NaN()
	r := Center(raw)
	for _, n := range []int{5, 20, 60} {
		for _, lag := range []int{1, 5} {
			m := NewMarket(r, n, lag)
			for k, a := range r {
				got := m.For(k)
				for p, v := range got {
					var q NetworkDay
					if p >= n && !math.IsNaN(a[p]) {
						for j, b := range r {
							if j == k || math.IsNaN(b[p]) {
								continue
							}
							z := brute(a[p-n:p], b[p-n:p])
							if z > 0 {
								q.Similar.add(math.Pow(z, 4), b[p])
							} else {
								q.Inverse.add(math.Pow(z, 4), b[p])
							}
							if p >= lag+n {
								if z := brute(a[p-n:p], b[p-n-lag:p-lag]); z > 0 {
									q.Leading.add(math.Pow(z, 4), b[p])
								}
								if z := brute(a[p-n-lag:p-lag], b[p-n:p]); z > 0 {
									q.Following.add(math.Pow(z, 4), b[p])
								}
							}
						}
					}
					for j, d := range []PeerState{v.Similar, v.Leading, v.Following, v.Inverse} {
						w := []PeerState{q.Similar, q.Leading, q.Following, q.Inverse}[j]
						if math.Abs(d.Weight-w.Weight) > 1e-8 || math.Abs(d.Weighted-w.Weighted) > 1e-10 || math.Abs(d.Rising-w.Rising) > 1e-8 || math.Abs(d.Mass-w.Mass) > 1e-8 {
							t.Fatalf("k=%d p=%d n=%d lag=%d type=%d %.10g %.10g", k, p, n, lag, j, d.Weight, w.Weight)
						}
					}
				}
			}
		}
	}
	orig := NewMarket(r, 20, 1).For(0)
	raw[4][81] = 5
	after := NewMarket(Center(raw), 20, 1).For(0)
	for i := 0; i <= 80; i++ {
		if orig[i] != after[i] {
			t.Fatal("future peer")
		}
	}
	if orig[81].Similar.Weight != after[81].Similar.Weight {
		t.Fatal("weight knows current move")
	}
}
