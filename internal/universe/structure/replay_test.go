package structure

import "testing"
import "math"

func TestStateNoPosition(t *testing.T) {
	s := make([]Signal, 7)
	o := Outputs{[]float64{1, 1, 0, 1, 1, 0, 1}, []float64{0, 0, 0, 1, 0, 0, 0}, 3}
	Decisions([]int{0, 1, 3, 4, 5, 6, 9}, 1, o, s)
	if s[0].Want || !s[1].Enter || !s[2].Want || !s[3].Exit || !s[3].Conflict || !s[4].Enter || !s[6].Exit || s[6].Enter {
		t.Fatal(s)
	}
}
func TestCorporateAndCosts(t *testing.T) {
	market := make([]Session, 7)
	for j := range market {
		market[j] = Session{T: j, RawOpen: 100, RawClose: 100, AdjClose: 100, AdjOpen: 100, AdjLow: 95, AdjHigh: 105, Capacity: 100}
	}
	market[1].BlockBuy = true
	market[2].Upper = 100
	market[3].Share = 2
	market[3].Dividend = 3
	for j := 3; j < len(market); j++ {
		market[j].RawClose = 50
		market[j].RawOpen = 50
	}
	market[4].BlockSell = true
	market[5].Capacity = 1
	sig := []Signal{{Want: true, Enter: true}, {Want: true}, {Want: true}, {Exit: true}, {}, {}, {}}
	dst := make([]PositionDay, 7)
	a, tail := Replay(market, 0, sig, dst, nil)
	if len(a) != 1 || tail.Holding || a[0].In != 2 || a[0].Out != 6 || !a[0].Partial || a[0].Income != 6 || !dst[2].Delayed || !dst[6].Delayed {
		t.Fatal(a, tail)
	}
	expect := (100*.999*(1-.004425)+6)/(100*1.001425) - 1
	if math.Abs(a[0].Net-expect) > 1e-10 {
		t.Fatal(a, expect)
	}
}
func TestSupersededEntryAndMissing(t *testing.T) {
	b := []Session{{T: 0}, {T: 1, BlockBuy: true}, {T: 2, RawOpen: 10, Capacity: 100}, {T: 3, RawOpen: 10, Capacity: 100, AdjClose: 10, RawClose: 10}, {T: 7, RawOpen: 5, Capacity: 100, AdjClose: 5, RawClose: 5}, {T: 8, RawOpen: 4, Capacity: 100, AdjClose: 4, RawClose: 4}}
	x := []Signal{{Want: true, Enter: true}, {Exit: true}, {Want: true, Enter: true}, {Want: true}, {Exit: true}, {}}
	d := make([]PositionDay, len(b))
	tr, tail := Replay(b, 0, x, d, nil)
	if len(tr) != 1 || tr[0].In != 3 || tr[0].Out != 5 || !d[1].Cancelled || !tr[0].Gap || d[4].Sell || tail.Holding {
		t.Fatal(tr, tail, d)
	}
}
