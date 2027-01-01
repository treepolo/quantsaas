//go:build goexperiment.simd && amd64

package twbatch

import simd "simd/archsimd"

const Kernel = "avx2-f64"

func supported() bool { return simd.X86.AVX2() }

// Each lane is a different account, so the order of sums over the securities
// is unchanged. Use separate multiplies and adds. Never contract to FMA.
func mark(nav *Vector, p *position) bool {
	price := simd.BroadcastFloat64x4(p.last)
	var anyUnits simd.Float64x4
	for i := 0; i < Lanes; i += 4 {
		x := simd.LoadFloat64x4Slice(p.units[i:])
		value := simd.LoadFloat64x4Slice(nav[i:])
		value.Add(x.Mul(price)).StoreSlice(nav[i:])
		anyUnits = anyUnits.Max(x)
	}
	return anyUnits.Greater(simd.Float64x4{}).ToBits() != 0
}

func (b *Book) reserve(q *Session, units, weights, nav, need, settle *Vector) bool {
	open := simd.BroadcastFloat64x4(q.Open)
	capBuy, capSell := simd.BroadcastFloat64x4(q.Capacity), simd.BroadcastFloat64x4(-q.Capacity)
	var zero simd.Float64x4
	one := simd.BroadcastFloat64x4(1)
	slip := simd.BroadcastFloat64x4(1 + b.terms.Slip)
	total := simd.BroadcastFloat64x4(1 + b.terms.Buy)
	price := simd.BroadcastFloat64x4(q.SellPrice)
	rate := simd.BroadcastFloat64x4(-(b.terms.Sell + b.terms.Tax))
	for i := 0; i < Lanes; i += 4 {
		w := simd.LoadFloat64x4Slice(weights[i:])
		x := simd.LoadFloat64x4Slice(units[i:])
		want := simd.LoadFloat64x4Slice(nav[i:]).Mul(w).Div(open)
		if w.GreaterEqual(zero).And(w.LessEqual(one)).ToBits() != 15 {
			return false
		}
		dx := want.Floor().Sub(x).Masked(want.NotEqual(x))
		add := dx.Max(zero).Min(capBuy)
		add.StoreSlice(weights[i:])
		budget := add.Mul(open).Mul(slip).Mul(total)
		simd.LoadFloat64x4Slice(need[i:]).Add(budget).StoreSlice(need[i:])
		down := dx.Less(zero)
		if q.SellPrice != 0 && down.ToBits() != 0 {
			reduce := dx.Min(zero).Max(capSell)
			gross := reduce.Mul(price)
			fee := gross.Mul(rate)
			simd.LoadFloat64x4Slice(settle[i:]).Sub(gross.Add(fee)).StoreSlice(settle[i:])
			x.Add(reduce).StoreSlice(units[i:])
			simd.LoadFloat64x4Slice(b.Fees[i:]).Add(fee).StoreSlice(b.Fees[i:])
			// A true SIMD mask is -1 in each corresponding signed lane.
			simd.LoadInt64x4Slice(b.Trades[i:]).Sub(down.ToInt64x4()).StoreSlice(b.Trades[i:])
		}
	}
	return true
}

func (b *Book) buy(q *Session, units, delta, scale *Vector) {
	price := simd.BroadcastFloat64x4(q.BuyPrice)
	rate := simd.BroadcastFloat64x4(b.terms.Buy)
	for i := 0; i < Lanes; i += 4 {
		add := simd.LoadFloat64x4Slice(delta[i:]).Mul(simd.LoadFloat64x4Slice(scale[i:])).Floor()
		up := add.Greater(simd.Float64x4{})
		if up.ToBits() == 0 {
			continue
		}
		gross := add.Mul(price)
		fee := gross.Mul(rate)
		simd.LoadFloat64x4Slice(b.Cash[i:]).Sub(gross.Add(fee)).StoreSlice(b.Cash[i:])
		simd.LoadFloat64x4Slice(units[i:]).Add(add).StoreSlice(units[i:])
		simd.LoadFloat64x4Slice(b.Fees[i:]).Add(fee).StoreSlice(b.Fees[i:])
		simd.LoadInt64x4Slice(b.Trades[i:]).Sub(up.ToInt64x4()).StoreSlice(b.Trades[i:])
	}
}
