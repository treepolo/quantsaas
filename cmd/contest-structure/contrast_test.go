package main

import (
	"math"
	"reflect"
	"testing"
)

func TestPairControl(t *testing.T) {
	for _, exclusive := range []bool{true, false} {
		q := matched{}
		a := pairDay{}
		q.take(sideCounts{2, 1, 0}, sideCounts{3, 1, 1}, exclusive, &a)
		q.take(sideCounts{1, 0, 0}, sideCounts{1, 0, 0}, exclusive, &a)
		q.finish(a)
		if q.N != 3 || q.Isolated != 1 || q.Dates != 1 || math.Abs(q.Ref[0]+q.Ref[1]+q.Ref[2]-3) > 1e-9 {
			t.Fatal(q)
		}
		want := [3]float64{1.75, .5, .75}
		if exclusive {
			want = [3]float64{1.5, 0, 1.5}
		}
		if q.Ref != want {
			t.Fatal(q)
		}
	}
}
func TestControlBuckets(t *testing.T) {
	x := []observation{{maxN: 2, hi: 2, risk: 1, mom: 1, outcome: 3}, {maxN: 2, risk: 1, mom: 1, outcome: 0}, {maxN: 2, hi: 2, risk: 2, mom: 2, outcome: 1}}
	y := append([]observation{}, x...)
	y[0].outcome = 2
	z := new(contrastReport)
	makeDay(x, 0, z)
	if z.Daily[0][0].Other.N != 0 || z.Daily[0][0].Day.N != 1 {
		t.Fatal(z.Daily[0][0])
	}
	makeDay(y, 0, z)
	for j := range x {
		if !reflect.DeepEqual(x[j].bucket, y[j].bucket) {
			t.Fatal("future")
		}
	}
}
