// Package structure evaluates anonymous price histories. Trading, future labels,
// storage, clocks and I/O never enter the feature computations.
package structure

import "math"

// Missing sessions must be NaN. Excess returns use same-day observations only.
func Center(raw [][]float64) [][]float64 {
	if len(raw) == 0 {
		return nil
	}
	d := len(raw[0])
	s := make([]float64, d)
	n := make([]int, d)
	for _, row := range raw {
		for t, x := range row {
			if !math.IsNaN(x) {
				s[t] += x
				n[t]++
			}
		}
	}
	out := make([][]float64, len(raw))
	for j, row := range raw {
		z := make([]float64, d)
		for t, x := range row {
			z[t] = math.NaN()
			if n[t] > 1 {
				z[t] = x - s[t]/float64(n[t])
			}
		}
		out[j] = z
	}
	return out
}

type PeerState struct {
	Count                          int
	Weight, Weighted, Rising, Mass float64
}

func (s *PeerState) add(w, r float64) {
	if w <= 0 {
		return
	}
	s.Count++
	s.Weight += w
	s.Weighted += w * r
	s.Mass += w * w
	if r > 0 {
		s.Rising += w
	}
}
func (s PeerState) Stats() (mean, rising, size float64) {
	if s.Weight <= 0 || s.Mass <= 0 {
		return math.NaN(), math.NaN(), 0
	}
	return s.Weighted / s.Weight, s.Rising / s.Weight, s.Weight * s.Weight / s.Mass
}

type NetworkDay struct{ Similar, Leading, Following, Inverse PeerState }
type Window struct{ mean, inv []float64 }
type Market struct {
	residual [][]float64
	w        []Window
	n, lag   int
}

// Each window at t ends at t-1. Shifted windows exclude t as well.
func NewMarket(a [][]float64, n, lag int) Market {
	if n < 2 || lag < 1 {
		panic("bad period")
	}
	m := Market{a, make([]Window, len(a)), n, lag}
	for i, r := range a {
		w := Window{make([]float64, len(r)), make([]float64, len(r))}
		var sum, v float64
		run := 0
		for j, x := range r {
			if run >= n {
				w.mean[j] = sum / float64(n)
				if d := v - w.mean[j]*sum; d > 1e-16 {
					w.inv[j] = 1 / math.Sqrt(d)
				}
				old := r[j-n]
				sum -= old
				v -= old * old
			}
			if math.IsNaN(x) {
				sum, v = 0, 0
				run = 0
				continue
			}
			sum += x
			v += x * x
			run++
		}
		m.w[i] = w
	}
	return m
}
func weight(c float64) float64 { x := math.Min(1, c*c); return x * x }

// All pairs are evaluated. No choice of the best peer using future labels.
// When the number of past paired observations is too small, inv is zero.
// Rolling products treat absent points as zero only in the accumulator;
// the validity check excludes any affected window before a weight is used.
func (m Market) For(i int) []NetworkDay {
	a := m.residual[i]
	wi := m.w[i]
	out := make([]NetworkDay, len(a))
	n, k := m.n, m.lag
	dn := float64(n)
	for j, b := range m.residual {
		if j == i {
			continue
		}
		wj := m.w[j]
		var ab, ba, xy float64
		for t := 1; t < len(a); t++ {
			q := t - 1
			xy += product(a[q], b[q])
			if q >= k {
				ab += product(a[q], b[q-k])
				ba += product(b[q], a[q-k])
			}
			if q >= n {
				xy -= product(a[q-n], b[q-n])
				if q >= n+k {
					ab -= product(a[q-n], b[q-n-k])
					ba -= product(b[q-n], a[q-n-k])
				}
			}
			r := b[t]
			if t < n || math.IsNaN(a[t]) || math.IsNaN(r) {
				continue
			}
			day := &out[t]
			if wi.inv[t] != 0 && wj.inv[t] != 0 {
				z := (xy - dn*wi.mean[t]*wj.mean[t]) * wi.inv[t] * wj.inv[t]
				if z > 0 {
					day.Similar.add(weight(z), r)
				} else {
					day.Inverse.add(weight(z), r)
				}
			}
			if t < n+k {
				continue
			}
			if wi.inv[t] != 0 && wj.inv[t-k] != 0 {
				z := (ab - dn*wi.mean[t]*wj.mean[t-k]) * wi.inv[t] * wj.inv[t-k]
				if z > 0 {
					day.Leading.add(weight(z), r)
				}
			}
			if wj.inv[t] != 0 && wi.inv[t-k] != 0 {
				z := (ba - dn*wj.mean[t]*wi.mean[t-k]) * wj.inv[t] * wi.inv[t-k]
				if z > 0 {
					day.Following.add(weight(z), r)
				}
			}
		}
	}
	return out
}
func product(a, b float64) float64 {
	p := a * b
	if math.IsNaN(p) {
		return 0
	}
	return p
}
