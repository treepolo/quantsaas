package main

import (
	"math"
	u "quantsaas/internal/universe/structure"
	"testing"
)

func TestFixedFills(t *testing.T) {
	var w pathWork
	w.setup()
	tape := make([]u.Session, 7)
	for i := range tape {
		p := 100. + float64(i)
		tape[i] = u.Session{T: i, RawOpen: p, RawClose: p, AdjOpen: p, AdjClose: p, Capacity: 20}
	}
	tape[2].Dividend = 4
	tape[3].Share = 2
	tape[3].RawOpen = 52
	x, k := w.horizon(tape, 2, 6)
	want := (tape[3].Fill(false, 2).Net+4)/tape[1].Fill(true, 1).Net - 1
	if k != closedPath || math.Abs(float64(x)-want) > 1e-6 {
		t.Fatalf("actions %d %g %g", k, x, want)
	}
	tape[1].BlockBuy = true
	if _, k = w.horizon(tape, 1, 6); k != unfilled {
		t.Fatal("expired", k)
	}
	tape[3].BlockSell = true
	x, k = w.horizon(tape, 2, 6)
	want = tape[4].Fill(false, 2).Net/tape[2].Fill(true, 1).Net - 1
	if k != delayedFlag || math.Abs(float64(x)-want) > 1e-6 {
		t.Fatal("deferrals", k, x, want)
	}
	if _, k = w.horizon(tape[:4], 2, 6); k&7 != stillOpen {
		t.Fatal("unliquidated", k)
	}
	if _, k = w.horizon(tape[:2], 2, 6); k&7 != incomplete {
		t.Fatal("incomplete", k)
	}
	if _, k = w.horizon(tape, 6, 6); k != rightEdge {
		t.Fatal("future", k)
	}
	if _, k = w.horizon([]u.Session{tape[0], tape[3], tape[4]}, 2, 6); k&7 != incomplete {
		t.Fatal("gap", k)
	}
}
func TestFixedSelection(t *testing.T) {
	m := masks{ready: []uint64{63}, on: []uint64{1}, off: []uint64{2}, target: []uint64{1 + 4 + 8}}
	// A enters. B exits. C and D keep their targets, E and F end flat.
	// C, E belong to an unrelated risk bucket. Neither the new A nor
	// the off B belongs to the continuing-position pool.
	rows := make([]pathPoint, 6)
	for i := range rows {
		rows[i] = pathPoint{i: int32(i), stock: uint16(i), cell: 1}
		for j := range lengths {
			rows[i].gain[j] = float32(i)
		}
	}
	rows[2].cell = 0
	rows[4].cell = 0
	z := m.fixed("example", []string{"2013-01-03"}, [][]pathPoint{rows}, maskRef{starts: 1, stops: 1}, true)
	if a, b := z.Start[0], z.Stop[0]; a.Edge.N != 1 || a.Edge.Sum != -3 || b.Edge.Sum != -2 || a.LessStock.N != 0 || b.LessDate.N != 0 || b.Broad.mean() != 2.5 {
		t.Fatal(a, b)
	}
}
