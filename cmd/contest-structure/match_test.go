package main

import (
	"math"
	"reflect"
	"testing"
)

func TestNonParticipants(t *testing.T) {
	m := masks{[]uint64{255}, []uint64{33}, []uint64{37}, nil, nil}
	rows := [][]member{{{0, 0, 0, 0, 0}, {1, 1, 0, 50, 1}, {2, 2, 0, 0, 0}, {3, 3, 1, 51, 1}, {4, 4, 0, 0, 2}}, {{5, 0, 0, 0, 1}}}
	cal := []string{"2013-01-02", "2013-01-03"}
	a := m.compare("x", cal, rows)
	if a.Full != 2 || a.EffectiveDays != 2 || a.Joint.N != 1 || a.Context.N != 1 || a.Broad.N != 1 || a.Joint.NoControl != 1 || a.Joint.Expected[1] != .5 || a.Context.Expected[2] != 1 || math.Abs(a.Broad.Expected[1]-2./3) > 1e-8 || a.Joint.Low[0] != 1 || a.Joint.High[1] != -.5 || a.Joint.Blocks+a.Joint.Lost != 2048 {
		t.Fatal(a)
	}
	if !reflect.DeepEqual(a, m.compare("x", cal, rows)) {
		t.Fatal("not reproducible")
	}
}
