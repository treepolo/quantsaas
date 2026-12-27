package universe

import (
	"errors"
	"math"
)

// Standardize each series. Multiplying by the weighted centroid gives the
// correlation matrix times weights without building a quadratic matrix.
func (d *decision) diversify(ids []string, goal vector) float64 {
	n := d.plan.Allocation.CorrelationDays
	center := make([]float64, n)
	standard := map[string][]float64{}
	total := 0.
	for _, id := range ids {
		w, ok := goal[id]
		if !ok {
			continue
		}
		xs := d.returns[id]
		if len(xs) != n {
			delete(goal, id)
			continue
		}
		m, s := mean(xs), sd(xs)
		if s == 0 {
			delete(goal, id)
			continue
		}
		z := make([]float64, n)
		for i, v := range xs {
			z[i] = (v - m) / s
			center[i] += w * z[i]
		}
		standard[id] = z
		total += w
	}
	if total == 0 {
		return 0
	}
	adjusted := 0.
	for _, id := range ids {
		z, ok := standard[id]
		if !ok {
			continue
		}
		cov := 0.
		for i, x := range z {
			cov += x * center[i]
		}
		goal[id] /= 1 + math.Max(0, cov/(float64(n)*total))
		adjusted += goal[id]
	}
	return adjusted
}
func (d *decision) recordMoves() {
	n := d.plan.Allocation.CorrelationDays
	if n < 2 {
		return
	}
	if d.previous == nil {
		d.previous = vector{}
		d.returns = map[string][]float64{}
	}
	for id, p := range d.ev.quotes {
		if prev := d.previous[id]; prev > 0 {
			a := append(d.returns[id], p.Close/prev-1)
			if len(a) > n {
				a = a[1:]
			}
			d.returns[id] = a
		}
		d.previous[id] = p.Close
	}
}
func (a Allocation) limit(ids []string, v map[string]vector) (int, error) {
	if a.Dynamic == "" {
		if a.Limit == 0 {
			return len(ids), nil
		}
		return a.Limit, nil
	}
	size := -1
	for _, id := range ids {
		x, ok := v[a.Dynamic][id]
		if !ok {
			continue
		}
		if x < 0 || a.Fraction && x > 1 || !a.Fraction && (x >= float64(math.MaxInt) || x != math.Trunc(x)) {
			return 0, errors.New("動態檔數或比例越界")
		}
		if a.Fraction {
			x = math.Ceil(float64(len(ids)) * x)
		}
		if size >= 0 && size != int(x) {
			return 0, errors.New("動態檔數不一致")
		}
		size = int(x)
	}
	return max(0, size), nil
}
