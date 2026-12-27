package universefeed

import (
	"context"
	"math"
	"os"
	"testing"
	"time"
)

func TestLimitsAndEvents(t *testing.T) {
	for _, x := range []struct {
		p, h, l float64
		etf     bool
	}{{100, 110, 90, false}, {51.3, 56.4, 46.2, false}, {51.3, 56.4, 46.17, true}, {9.99, 10.95, 9, false}} {
		h, l := Limits("2025-07-01", x.p, x.etf)
		if h != x.h || l != x.l {
			t.Fatal(x, h, l)
		}
	}
	a := Corporate{Events: []Distribution{{Day: "2025-06-11", Split: 4}}}
	s, _, m := a.At("2025-06-10", "2025-06-18", "2025-06-30")
	if s != 4 || m != 1 {
		t.Fatal(s, m)
	}
	_, _, m = a.At("", "2025-06-10", "2025-06-30")
	if m != 4 {
		t.Fatal(m)
	}
}
func TestCorporateLive(t *testing.T) {
	if os.Getenv("U4_LIVE") != "1" {
		t.Skip()
	}
	for _, x := range []struct {
		key, first, last string
		div              float64
	}{{"TW/0050", "2025-01-01", "2025-06-18", 2.7}, {"US/AAPL", "2020-08-01", "2020-09-01", .82}} {
		a, e := Actions(context.Background(), x.key, x.first, time.Now())
		if e != nil {
			t.Fatal(e)
		}
		s, d, _ := a.At(x.first, x.last, x.last)
		if s != 4 || math.Abs(d*4-x.div) > .001 {
			t.Fatal(x, s, d)
		}
		t.Log(x.key, a.Source, s, d*4)
	}
}
