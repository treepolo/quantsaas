package structure

import (
	"math"
	"slices"
	"testing"
)

func TestPanel(t *testing.T) {
	panel := func(z float64) ([]RankRow, []Breadth) {
		days := make([][]Point, 6)
		// 10 names. The two highest are the same group before day 2.
		for j := 0; j < 10; j++ {
			y := 100. + float64(j)
			d := y * 1.05
			if j == 9 {
				d = y * .9
			}
			Paint([]Quote{{0, 100, 100, 100, 100}, {1, y, y, y, y}, {2, d, d, d, d}, {3, z, z, z, z}, {5, z, z, z, z}}, 5*j, 1, days)
		}
		rows := make([]RankRow, 50)
		market := Panel(days, rows)
		return rows, market
	}
	a, g := panel(1)
	b, h := panel(9999)
	for _, j := range []int{8, 9} {
		p := 5*j + 2
		want := .05
		if j == 8 {
			want = -.1
		}
		if math.Abs(float64(a[p].Cohort)-want) > 1e-6 || a[p] != b[p] {
			t.Fatal(j, a[p], b[p])
		}
		if !math.IsNaN(float64(a[p+2].Rank)) {
			t.Fatal("gap")
		}
	}
	if g[2].Up != .9 || g[2].Count != 10 || !slices.Equal(g[2:3], h[2:3]) {
		t.Fatal(g[2])
	}
}
