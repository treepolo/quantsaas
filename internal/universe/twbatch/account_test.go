package twbatch

import (
	"math"
	"testing"
)

func account(t *testing.T, width int) *Book {
	t.Helper()
	b, err := New(width, Terms{}, 100)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
func day(t *testing.T, b *Book, market []Session, weights ...float64) {
	t.Helper()
	orders := make([]Order, len(weights))
	for id, w := range weights {
		orders[id].Index = id
		for i := range orders[id].Weight {
			orders[id].Weight[i] = w
		}
	}
	if e := b.Step(market, orders); e != nil {
		t.Fatal(e)
	}
}
func TestSplitWithExactFractionalTarget(t *testing.T) {
	b := account(t, 1)
	var terms Terms
	day(t, b, []Session{terms.Prepare(100, 100, 0, 0, 0, 0, 100, false, false)}, 1)
	day(t, b, []Session{terms.Prepare(80, 80, 0, 0, 1.5, 0, 100, false, false)}, 1)
	for lane := range Lanes {
		if b.Units(0)[lane] != 1.5 || b.Trades[lane] != 1 || b.Equity[lane] != 120 || b.Cash[lane] != 0 {
			t.Fatal("a matching fractional target must not sell the fractional part")
		}
	}
}

func TestUnlockProceedsAndPartialOrderReplacement(t *testing.T) {
	b := account(t, 2)
	var terms Terms
	q := terms.Prepare(10, 10, 0, 0, 0, 0, 100, false, false)
	day(t, b, []Session{q, q}, 1, 0)
	// A missing quote maintains the mark, without releasing any cash.
	day(t, b, []Session{{}, q}, 0, 1)
	if b.Equity[0] != 100 || b.Units(0)[0] != 10 || b.Units(1)[0] != 0 {
		t.Fatal("missing quote")
	}
	locked := terms.Prepare(9, 9, 0, 9, 0, 0, 100, false, true)
	day(t, b, []Session{locked, q}, 0, 1)
	if b.Equity[0] != 90 || b.Cash[0] != 0 || b.Units(0)[0] != 10 {
		t.Fatal("locked sale")
	}
	unlocked := terms.Prepare(9, 10, 0, 9, 0, 0, 100, false, false)
	day(t, b, []Session{unlocked, q}, 0, 1)
	if b.Cash[0] != 90 || b.Units(0)[0] != 0 || b.Units(1)[0] != 0 {
		t.Fatal("spent intraday proceeds early")
	}
	limited := terms.Prepare(10, 10, 0, 0, 0, 0, 2, false, false)
	day(t, b, []Session{q, limited}, 0, 1)
	if b.Units(1)[0] != 2 || b.Cash[0] != 70 {
		t.Fatal("capacity")
	}
	day(t, b, []Session{q, q}, 1, 0)
	if b.Units(1)[0] != 0 || b.Units(0)[0] != 9 || b.Cash[0] != 0 {
		t.Fatal("stale order")
	}
	b.Reset(100)
	if b.Units(0) != (Vector{}) || b.Trades[0] != 0 || b.Held()[0] != 0 || b.Cash[0] != 100 {
		t.Fatal("block leaked into next computation")
	}
}

func TestRejectUnorderedOrMissingAndInvalidTargets(t *testing.T) {
	q := Terms{}.Prepare(10, 10, 0, 0, 0, 0, 100, false, false)
	for _, slots := range [][]Order{{{Index: 0}, {Index: 0}}, {{Index: 1}, {Index: 0}}, {{Index: -1}}, {{Index: 2}}, {{Weight: Vector{35: math.NaN()}}}, {{Weight: Vector{2: 1.1}}}, {{Weight: Vector{9: -.01}}}} {
		if account(t, 2).Step([]Session{q, q}, slots) == nil {
			t.Fatal("invalid order accepted")
		}
	}
	b := account(t, 2)
	day(t, b, []Session{q, q}, 0, 1)
	if b.Step([]Session{q, q}, nil) == nil {
		t.Fatal("held symbol was omitted")
	}
}
