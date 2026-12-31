package reversal

import (
	"math"
	"reflect"
	"slices"
	"testing"
)

func fixture(n int) []Bar {
	b := make([]Bar, n)
	for i := range b {
		p := 100 + 13*math.Sin(float64(i)*.24) + math.Sin(float64(i)*.12)
		b[i] = Bar{Time: uint16(Warm + i), O: p - .1, L: p - .2, H: p + .2, C: p}
	}
	return b
}
func TestPriceInputs(t *testing.T) {
	b := fixture(640)
	altered := slices.Clone(b)
	for j := range altered {
		altered[j].Role = 7
		altered[j].Fate = 3
		altered[j].Flags = High | NoBuy
	}
	for j := 500; j < len(b); j++ {
		altered[j].C *= 2
		altered[j].H *= 2
		altered[j].L *= 2
	}
	for k := 0; k < Families; k++ {
		f := Describe(ID(k, 12, 5, 12, 8))
		p := max(2, MarketPeriod(f))
		m, e := BuildMarket(2, p, func(id int) ([]Bar, error) { return b, nil })
		if e != nil {
			t.Fatal(e)
		}
		a, c := Values(f, b, m), Values(f, altered, m)
		if math.IsNaN(a[499]) {
			t.Fatal(k)
		}
		for j := 0; j < 500; j++ {
			if math.Float64bits(a[j]) != math.Float64bits(c[j]) || Cross(f, b, a, j) != Cross(f, altered, c, j) {
				t.Fatal(k, j)
			}
		}
	}
	if Cross(Describe(0), b, make([]float64, len(b)), 0) != -2 {
		t.Fatal("first bar")
	}
	b[3].Time++
	if Cross(Describe(0), b, make([]float64, len(b)), 3) != -2 {
		t.Fatal("gap")
	}
}
func TestForward(t *testing.T) {
	b := fixture(62)
	for j := range b {
		b[j].C = 100
		b[j].O = 100
	}
	b[1].Flags = NoBuy
	b[1].C = 120
	b[2].C = 89
	x := Forward60(b, 0)
	if x.Outcome != 1 || !x.Late {
		t.Fatal(x)
	}
	b[1].Flags = 0
	if Forward60(b, 0).Outcome != 0 || Forward60(b, 61).Outcome != 3 {
		t.Fatal("observation")
	}
	b[1].Time++
	if Forward60(b, 0).Outcome != 3 {
		t.Fatal("missing")
	}
}
func TestScopes(t *testing.T) {
	b := fixture(658)
	m, e := BuildMarket(1, 20, func(i int) ([]Bar, error) { return b, nil })
	if e != nil {
		t.Fatal(e)
	}
	a := Scale{Period: 20}
	year := make([]int, Days)
	Relate(&a, b, 0, year, m, make([]Forward, len(b)), func(sig []uint8) {
		for k, id := range []int{24, 25, 6, 30} {
			x := Describe(ID(id, 20, 0, 0, 0))
			v := Values(x, b, m)
			for j := 21; j < len(b); j++ {
				z := Cross(x, b, v, j)
				if k == 0 && (v[j] > 0) != (sig[j]&1 != 0) || k == 1 && (v[j] < 0) != (sig[j]&2 != 0) || k >= 2 && (z == 1) != (sig[j]&(1<<(k*2-2)) != 0) {
					t.Fatal(id, j)
				}
			}
		}
	})
	q := a.Rows
	if q[0].N != 637 || q[3].N == 0 || q[3].N != q[10].N+q[20].N || !reflect.DeepEqual(q[3], q[17]) {
		t.Fatal("partition")
	}
}
