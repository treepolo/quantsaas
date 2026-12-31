package main

import (
	"math"
	"testing"
)

func TestDuel(t *testing.T) {
	build := func(on, off, ready uint64) masks {
		return masks{ready: []uint64{ready}, on: []uint64{on}, target: []uint64{on}, off: []uint64{off}}
	}
	rows := make([][]pathPoint, 2)
	add := func(day, ix, cell, value, flag int) {
		p := pathPoint{i: int32(ix), cell: uint8(cell), stock: uint16(ix)}
		for k := range lengths {
			p.gain[k] = float32(value)
			p.flags[k] = uint8(flag)
		}
		rows[day] = append(rows[day], p)
	}
	// On day one A has 2 vs B's 1 in cell 0. One A is delayed, the
	// other uncertain. The asymmetric 1:2 cell has an unfilled A.
	add(0, 0, 0, 5, int(delayedFlag))
	add(0, 1, 0, 9, int(uncertainFlag))
	add(0, 2, 0, 1, 0)
	add(0, 3, 1, 0, int(unfilled))
	add(0, 4, 1, 1, 0)
	add(0, 5, 1, 3, 0)
	add(0, 6, 0, 100, 0)             // simultaneous
	add(0, 7, 0, 100, 0)             // B is not ready
	add(0, 8, 1, 99, int(rightEdge)) // censored
	add(0, 9, 255, 4, 0)             // no risk group
	add(1, 10, 4, -4, 0)
	add(1, 11, 4, 1, 0)
	aOn := uint64(1 + 2 + 8 + 64 + 128 + 256 + 512 + 1024)
	bOn := uint64(4 + 16 + 32 + 64 + 2048)
	a, b := build(aOn, bOn, 4095), build(bOn, aOn, 4095-128)
	cal := []string{"2013-01-03", "2014-10-22"}
	z := a.duel(b, cal, rows)
	if z.Ready != 11 || z.Start.Left != 6 || z.Start.Right != 4 || z.Start.Common != 1 {
		t.Fatal(z.Ready, z.Start.Left, z.Start.Right, z.Start.Common)
	}
	v := z.Start.Periods[0]
	p := v.Peers
	if v.Window != 1 || v.Left[1] != 1 || v.Left[4] != 1 || p.Cells != 3 || p.A.N != 3 || p.Left != 4 || p.Right != 4 || p.A.Sum != 3 || p.B.Sum != 4 || p.ByDate.N != 2 || p.ByDate.Sum != -3 {
		t.Fatal(p)
	}
	if p.Top.N != 2 || p.Top.Sum != 4 || p.Month[21].Sum != -5 || p.Bottom.N != 1 || p.Bottom.Sum != -5 || v.Wide.A.N != 4 || v.Clean.A.Sum != 1 {
		t.Fatal(p.Top, p.Bottom, v.Wide, v.Clean)
	}
	if z.Target.Periods[0] != v || z.Stop.Periods[0].Peers.A.Sum != p.B.Sum {
		t.Fatal("role")
	}
	back := b.duel(a, cal, rows)
	for i, k := range lengths {
		l, m := z.Start.Periods[i], back.Start.Periods[i]
		if m.Window != k || l.Peers.A != m.Peers.B || l.Peers.B != m.Peers.A || math.Abs(l.Peers.ByDate.Sum+m.Peers.ByDate.Sum) > 1e-12 {
			t.Fatal("order", i)
		}
	}
	same := a.duel(a, cal, rows)
	if same.Start.Periods[0].Wide.A.N != 0 || same.Stop.Left != 0 || same.Start.Common != 8 {
		t.Fatal("overlap")
	}
}
func TestDuelSeparateDates(t *testing.T) {
	a := masks{ready: []uint64{3}, on: []uint64{1}, target: []uint64{1}, off: []uint64{0}}
	b := masks{ready: []uint64{3}, on: []uint64{2}, target: []uint64{2}, off: []uint64{0}}
	d := a.duel(b, []string{"2013-01-04", "2013-01-07"}, [][]pathPoint{{{i: 0}}, {{i: 1}}})
	if d.Start.Left != 1 || d.Start.Right != 1 || d.Start.Periods[3].Wide.A.N != 0 {
		t.Fatal("mixed two dates")
	}
}
