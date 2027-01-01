//go:build !goexperiment.simd || !amd64

package twbatch

import "math"

const Kernel = "scalar"

func supported() bool { return true }

func mark(nav *Vector, p *position) bool {
	var anyUnits float64
	for i, x := range &p.units {
		nav[i] += float64(x * p.last)
		anyUnits += x
	}
	return anyUnits != 0
}

func (b *Book) reserve(q *Session, units, weights, nav, need, settle *Vector) bool {
	sellRate := b.terms.Sell + b.terms.Tax
	buySlip, buyReserve := 1+b.terms.Slip, 1+b.terms.Buy
	for i, w := range weights {
		if !(w >= 0 && w <= 1) {
			return false
		}
		want := nav[i] * w / q.Open
		// A split can leave fractional units. Book.execute checks the
		// unrounded request before acting on a rounded sell quantity.
		if want == units[i] {
			weights[i] = 0
			continue
		}
		dx := math.Floor(want) - units[i]
		if math.Abs(dx) > q.Capacity {
			dx = math.Copysign(q.Capacity, dx)
		}
		if dx > 0 {
			need[i] += float64(dx * q.Open * buySlip * buyReserve)
			weights[i] = dx
		} else {
			weights[i] = 0
			if dx < 0 && q.SellPrice != 0 {
				gross := float64(dx * q.SellPrice)
				fee := -gross * sellRate
				settle[i] -= gross + fee
				units[i] += dx
				b.Fees[i] += fee
				b.Trades[i]++
			}
		}
	}
	return true
}

func (b *Book) buy(q *Session, units, delta, scale *Vector) {
	for i, v := range delta {
		if v == 0 {
			continue
		}
		dx := math.Floor(v * scale[i])
		if dx > 0 {
			gross := float64(dx * q.BuyPrice)
			fee := gross * b.terms.Buy
			b.Cash[i] -= gross + fee
			units[i] += dx
			b.Fees[i] += fee
			b.Trades[i]++
		}
	}
}
