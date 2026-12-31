package universe

import "testing"

func TestContestVolume(t *testing.T) {
	p := fixture()
	p.Lot = 1
	b, e := NewBook(p, true)
	if e != nil {
		t.Fatal(e)
	}
	for i, vol := range []int64{0, 29, 0, 31, 100} {
		a, x := bar("A", 10), bar("B", 5)
		a.Volume = vol
		if i >= 2 {
			x = bar("B", 20)
		}
		if e = b.Step(Frame{[]string{"2019-01-02", "2019-01-03", "2019-01-04", "2019-01-07", "2019-01-08"}[i], []Price{a, x}}, 100); e != nil {
			t.Fatal(e)
		}
	}
	l := b.Result().Ledger
	if l[1].Held["A"] != 2 || l[2].Held["A"] != 2 || l[3].Held["A"] != 0 {
		t.Fatal("cap or cancellation")
	}
	for _, z := range l {
		if z.Held["A"] > 2 {
			t.Fatal("stale buy")
		}
	}
}
func TestContestSellVolume(t *testing.T) {
	p := fixture()
	b, e := NewBook(p, true)
	if e != nil {
		t.Fatal(e)
	}
	for i, d := range []string{"2019-01-02", "2019-01-03", "2019-01-04", "2019-01-07"} {
		a, x := bar("A", 10), bar("B", 5)
		if i >= 1 {
			x = bar("B", 20)
		}
		if i == 2 {
			a.Volume = 15
		}
		if e = b.Step(Frame{d, []Price{a, x}}, 100); e != nil {
			t.Fatal(e)
		}
	}
	l := b.Result().Ledger
	if l[2].Held["A"] != 8.5 || l[3].Held["A"] != 0 {
		t.Fatal("fractional sell limit")
	}
}
