package universe

import "testing"

func TestEarlierMarketCannotBorrowLaterProceeds(t *testing.T) {
	p := fixture()
	b, err := NewBook(p, true)
	if err != nil {
		t.Fatal(err)
	}
	for i, day := range []string{"2023-01-03", "2023-01-04", "2023-01-05", "2023-01-06"} {
		us := bar("US/A", 20)
		us.Market = "US"
		tw := bar("TW/B", 10)
		if i > 0 {
			tw = bar("TW/B", 40)
		}
		if err = b.Step(Frame{day, []Price{us, tw}}, 100); err != nil {
			t.Fatal(err)
		}
	}
	l := b.Result().Ledger
	if l[1].Held["US/A"] != 5 || l[2].Held["TW/B"] != 0 || l[2].Cash != 100 || l[3].Held["TW/B"] != 2.5 {
		t.Fatal(l)
	}
}
func TestNoPerformanceGate(t *testing.T) {
	p := fixture()
	p.Routes[0].Model.Engines[0].Factors = []Factor{{"zero", "one"}}
	b, err := NewBook(p, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, day := range []string{"2022-01-03", "2023-01-03"} {
		if err = b.Step(Frame{day, []Price{bar("A", 10)}}, 10); err != nil {
			t.Fatal(err)
		}
	}
	if r := b.Result(); r.Trades != 0 || r.Annual != 0 || r.Equity != 100 {
		t.Fatal(r)
	}
}
