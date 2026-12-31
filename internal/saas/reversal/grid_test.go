package reversal

import (
	"encoding/binary"
	"math"
	"testing"
)

func TestGrid(t *testing.T) {
	if binary.Size(Both{}) != BothBytes || binary.Size(Bar{}) != 56 || binary.Size(Edge{}) != 40 || binary.Size(Power{}) != 32 || binary.Size(Moment{}) != 48 {
		t.Fatal("layout")
	}
	var count [Families]int
	for id := 0; id < Columns; id++ {
		x := Describe(id)
		if x.Family < 0 || ID(x.Family, x.N, x.F, x.L, x.G) != id {
			t.Fatal(id, x)
		}
		count[x.Family]++
	}
	for k, n := range count {
		want := 1
		if k >= 6 {
			want = 239
		}
		if k >= 33 {
			want = Pairs
		}
		if k >= 35 {
			want *= 239
		}
		if n != want {
			t.Fatal(k, n)
		}
	}
	_, n := PowerOffset(0, 0, 0)
	if n != int64(6797399-2*Pairs)*73*32+int64(476*73*4) {
		t.Fatal(n)
	}
	if ID(35, 0, 2, 2, 9) != -1 || ID(36, 0, 3, 240, 241) != -1 || Describe(Columns).Family != -1 {
		t.Fatal("outside grid")
	}
	x := Describe(ID(35, 0, 12, 26, 9))
	if len(x.Nearby()) != 6 {
		t.Fatal("neighbors")
	}
	point := Moment{N: 2, Sum: 6, Square: 20}.Point(Moment{N: 4, Sum: 6, Square: 20}, -1)
	if point.Mean != 3 || point.Other != 0 || math.Abs(point.Z-3/math.Sqrt(2.75)) > 1e-12 {
		t.Fatal(point)
	}
}
