package reversal

// Check the effect of censoring separately. A same-date control answers a
// different question from the same-stock same-year control. Do not pool them.
type Panel struct {
	Counts          [3]int
	StockYear, Date [3]float64
}
type WindowCheck struct {
	Panel
	Years [5]Panel
}
type bins [3][3]int32
type ranges [242]bins

// Each stock-day contributes to an interval of lookbacks. For a fixed close
// the first prior high >= it invalidates all longer breakout lookbacks.
// Store range endpoints, including the N+1 quote required by Relate.
func bounds(b []Bar, t int) [3]int {
	n := min(240, t-1)
	v := [3]int{n, n, n}
	for j := 1; j <= n; j++ {
		p := b[t-j]
		if v[1] == n && b[t].C <= p.H {
			v[1] = j - 1
		}
		if v[2] == n && b[t].C >= p.L {
			v[2] = j - 1
		}
		if v[1] < n && v[2] < n {
			break
		}
	}
	return v
}
func (x *ranges) add(maxN [3]int, fate uint8) {
	for k, n := range maxN {
		if n >= 2 {
			x[2][k][fate]++
			x[n+1][k][fate]--
		}
	}
}
func (x *ranges) each(visit func(n int, b bins)) {
	var cur bins
	for n := 2; n <= 240; n++ {
		for i, a := range x[n] {
			for k, v := range a {
				cur[i][k] += v
			}
		}
		visit(n, cur)
	}
}
func (q *Panel) sum(b bins, k int, stock bool) {
	d := b[0][0] + b[0][1] + b[0][2]
	if d == 0 {
		return
	}
	weight := float64(b[k][0]+b[k][1]+b[k][2]) / float64(d)
	for j, c := range b[k] {
		if stock {
			q.Counts[j] += int(c)
			q.StockYear[j] += weight * float64(b[0][j])
		} else {
			q.Date[j] += weight * float64(b[0][j])
		}
	}
}
func fixed60(b []Bar, t int) (uint8, bool) {
	if t+60 >= len(b) || b[t+60].Time != b[t].Time+60 || b[t+1].Flags&(NoBuy|Uncertain) != 0 {
		return 0, false
	}
	return Forward60(b, t).Outcome, true
}
func (x *Relations) WindowControls(idx *Index, load Load) error {
	if len(x.Scales) != 239 || len(idx.Calendar) != Days {
		return Err
	}
	date := make([]ranges, Days)
	var all ranges
	var year [Days]int
	for j := Warm; j < Days; j++ {
		s := idx.Calendar[j]
		if len(s) != 10 || s[:4] < "2013" || s[:4] > "2017" {
			return Err
		}
		year[j] = int(s[3] - '3')
	}
	for i := range x.Scales {
		x.Scales[i].Controls = [2]WindowCheck{}
	}
	apply := func(g *ranges, y int, stock bool) {
		g.each(func(n int, b bins) {
			for k := 1; k <= 2; k++ {
				q := &x.Scales[n-2].Controls[k-1]
				q.Panel.sum(b, k, stock)
				q.Years[y].sum(b, k, stock)
			}
		})
	}
	for i, m := range idx.Members {
		b, err := load(i)
		if err != nil || len(b) != m.Count {
			return Err
		}
		var annual [5]ranges
		for t := max(3, m.Start); t < len(b); t++ {
			if !Adjacent(b, t) {
				continue
			}
			d := int(b[t].Time)
			if d < Warm || d >= Days {
				return Err
			}
			v := bounds(b, t)
			all.add(v, 0)
			fate, ok := fixed60(b, t)
			if !ok {
				continue
			}
			if fate > 2 {
				return Err
			}
			annual[year[d]].add(v, fate)
			date[d].add(v, fate)
		}
		for y := range annual {
			apply(&annual[y], y, true)
		}
	}
	for d := Warm; d < Days; d++ {
		apply(&date[d], year[d], false)
	}
	var err error
	all.each(func(n int, b bins) {
		for k, v := range b {
			if x.Scales[n-2].Rows[k].N != int(v[0]) {
				err = Err
			}
		}
	})
	return err
}
