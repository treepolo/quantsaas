package main

import (
	s "quantsaas/internal/saas/structures"
	"testing"
)

func TestPairOrientation(t *testing.T) {
	v := s.Overlap{A: "x", B: "y", AOnly: 6, BOnly: 2, ActiveA: 3, ActiveB: 8, FlipAB: 3, FlipBA: 1, Common: 11}
	a := orient(v, "y")
	if a.A != "y" || a.B != "x" || a.AOnly != 2 || a.FlipAB != 1 || a.Common != 11 || a.ActiveB != 3 || orient(a, "x") != v {
		t.Fatal("orientation")
	}
}
