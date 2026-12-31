package reversal

import (
	"bytes"
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func fixtureView(t *testing.T, b []Bar) (*View, Index) {
	t.Helper()
	root := t.TempDir()
	var buf bytes.Buffer
	i := Index{Calendar: make([]string, Warm+len(b))}
	for j, s := range []string{"1101", "2330", "4567"} {
		arr := append([]Bar(nil), b...)
		if j != 1 {
			for k := range arr {
				arr[k].C += float64(j+1) * math.Sin(float64(k)*.19)
			}
		}
		i.Members = append(i.Members, Stock{Symbol: s, Start: 0, Count: len(b), From: j * len(b)})
		if e := binary.Write(&buf, Order, arr); e != nil {
			t.Fatal(e)
		}
	}
	f := filepath.Join(root, "bars.bin")
	if e := os.WriteFile(f, buf.Bytes(), 0600); e != nil {
		t.Fatal(e)
	}
	return &View{Root: root, Catalog: Files{"bars.bin": {Bytes: int64(buf.Len()), Blocks: []string{Hash(buf.Bytes())}}}}, i
}
func TestInverse(t *testing.T) {
	b := fixture(520)
	at := len(b) - 1
	v, i := fixtureView(t, b)
	i.Calendar[b[at].Time] = "2017-12-29"
	x, e := v.Invert(&i, "2330", "2017-12-29")
	if e != nil {
		t.Fatal(e)
	}
	n := 0
	for _, r := range x.Count {
		for _, k := range r {
			n += k
		}
	}
	if x.NextKnown || x.Page(-1, 0, 0, 2).NextKnown {
		t.Fatal("unknown next day")
	}
	if n != Columns {
		t.Fatal(n)
	}
	load := func(j int) ([]Bar, error) { return v.Series(i.Members[j]) }
	check := func(id int, m *Market) {
		f := Describe(id)
		a := Values(f, b, m)
		want := Cross(f, b, a, at)
		if want != int(x.state[id]) {
			t.Fatal(f, want, x.state[id])
		}
	}
	for col := 0; col < Single; col++ {
		n := MarketPeriod(Describe(col))
		var m *Market
		if n != 0 {
			m, e = BuildMarket(3, n, load)
			if e != nil {
				t.Fatal(e)
			}
		}
		check(col, m)
	}
	for id := Single; id < Columns; id += 2411 {
		check(id, nil)
	}
	for _, z := range [][3]int{{12, 26, 12}, {12, 26, 26}, {2, 3, 2}, {114, 115, 116}, {239, 240, 240}} {
		for k := 33; k < 37; k++ {
			check(ID(k, 0, z[0], z[1], z[2]), nil)
		}
	}
	for _, way := range []int{0, 1} {
		p := x.Page(-1, way, 0, 3)
		for _, f := range p.Rows {
			if int(x.state[f.Column]) != 1-2*way {
				t.Fatal("orientation")
			}
		}
	}
	if _, err := v.Invert(&i, "2330", "2018-01-01"); err == nil {
		t.Fatal("date")
	}
}
func TestTrace(t *testing.T) {
	b := fixture(55)
	v, i := fixtureView(t, b)
	i.Calendar[Warm+54] = "2017-12-29"
	p, e := v.Trace(&i, "2330", "2017-12-29", ID(9, 20, 0, 0, 0), 0, 0, 0, 5)
	if e != nil || len(p.Positions) != 24 || p.Positions[13].Status != "outside" || p.Positions[12].Status != "observed" || p.Positions[0].Price != nil {
		t.Fatal(e, p)
	}
	if _, e = v.Trace(&i, "2330", "2024-01-01", 1, 0, 0, 0, 5); e == nil {
		t.Fatal("sealed")
	}
}
