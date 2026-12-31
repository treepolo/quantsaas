package reversal

import (
	"math"
	"testing"
)

func TestWindowControls(t *testing.T) {
	var idx Index
	idx.Calendar = make([]string, Days)
	for i := Warm; i < Days; i++ {
		idx.Calendar[i] = "2013-02-16"
		if i >= Warm+111 {
			idx.Calendar[i] = "2014-04-09"
		}
	}
	data := [][]Bar{fixture(381), fixture(323), fixture(368)}
	for j, b := range data {
		idx.Members = append(idx.Members, Stock{Count: len(b)})
		for i := range b {
			k := float64((i * j) % 13)
			b[i].H += k
			b[i].L -= k
			if i > 62 && j == 1 {
				b[i].Time++
			}
		}
	}
	data[0][27].Flags = NoBuy
	data[2][100].Flags = Uncertain
	if _, ok := fixed60(data[0], 26); ok {
		t.Error("lock")
	}
	if _, ok := fixed60(data[2], 99); ok {
		t.Error("uncertain")
	}
	if _, ok := fixed60(data[1], 20); ok {
		t.Error("gap")
	}
	if _, ok := fixed60(data[1], len(data[1])-60); ok {
		t.Error("short")
	}
	var x Relations
	year := make([]int, Days)
	for i := Warm + 111; i < Days; i++ {
		year[i] = 1
	}
	load := func(k int) ([]Bar, error) { return data[k], nil }
	for n := 2; n <= 240; n++ {
		ctx, err := BuildMarket(3, n, load)
		if err != nil {
			t.Fatal(err)
		}
		s := Scale{Period: n}
		for _, b := range data {
			Relate(&s, b, 0, year, ctx, make([]Forward, len(b)), func([]uint8) {})
		}
		x.Scales = append(x.Scales, s)
	}
	if err := x.WindowControls(&idx, load); err != nil {
		t.Fatal(err)
	}
	for _, n := range []int{2, 7, 20, 240} {
		for k, w := range x.Scales[n-2].Controls {
			groups := map[int]bins{}
			var counts [3]int
			for id, b := range data {
				for i := n + 1; i < len(b); i++ {
					a, ok := fixed60(b, i)
					if !ok || !Adjacent(b, i) {
						continue
					}
					hit := true
					for j := i - n; j < i; j++ {
						if (k == 0 && b[j].H >= b[i].C) || (k == 1 && b[j].L <= b[i].C) {
							hit = false
							break
						}
					}
					if hit {
						counts[a]++
					}
					d := int(b[i].Time)
					for _, group := range []int{d, -(10*id + year[d] + 1)} {
						p := groups[group]
						p[0][a]++
						if hit {
							p[1][a]++
						}
						groups[group] = p
					}
				}
			}
			if counts != w.Counts {
				t.Fatal(n, k, counts, w)
			}
			var q Panel
			for g, v := range groups {
				q.sum(v, 1, g < 0)
			}
			for j := 0; j < 3; j++ {
				if math.Abs(q.Date[j]-w.Date[j]) > 1e-8 || math.Abs(q.StockYear[j]-w.StockYear[j]) > 1e-8 || w.Years[0].Counts[j]+w.Years[1].Counts[j] != counts[j] {
					t.Fatal(n, k, q, w)
				}
			}
		}
	}
	x.Scales[0].Rows[1].N++
	if x.WindowControls(&idx, load) == nil {
		t.Error("corrupt comparison")
	}
}
