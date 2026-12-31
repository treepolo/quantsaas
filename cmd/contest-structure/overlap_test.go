package main

import (
	"math/rand/v2"
	"testing"
)

func TestPairCounts(t *testing.T) {
	eval := func(x uint64, masks ...uint64) []uint64 { return append([]uint64{x}, masks...) }
	rng := rand.New(rand.NewPCG(811, 91))
	for range 50 {
		mk := func() masks {
			return masks{eval(rng.Uint64()), eval(rng.Uint64()), eval(rng.Uint64()), eval(rng.Uint64()), eval(rng.Uint64())}
		}
		a, b := mk(), mk()
		v := relate(a, b)
		w := relate(b, a)
		if v.Common != w.Common || v.AOnly != w.BOnly || v.FlipAB != w.FlipBA || v.Enters != w.Enters || v.Known != w.Known || v.ActiveA != w.ActiveB {
			t.Fatal("symmetry")
		}
		n := 0
		for j := range 64 {
			if a.at(j, a.ready) && b.at(j, b.ready) && a.at(j, a.target) && b.at(j, b.target) {
				n++
			}
		}
		if v.Both != n {
			t.Fatal("both")
		}
	}
}
