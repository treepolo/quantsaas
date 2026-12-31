package main

import (
	"fmt"
	"strconv"

	r "quantsaas/internal/saas/reversal"
	s "quantsaas/internal/saas/structures"
)

// Compare two already sealed decisions, not their separate control groups.
// The same stock cannot be on both sides of a comparison. Within each date
// and risk cell retain both full means and weight them by min(nLeft,nRight).
type contrastPlan struct {
	Key    string
	Labels []string
	Pairs  []struct{ A, B string }
}
type contrastBand struct {
	Cells                     int
	Left, Right               int
	A, B, ByDate, Top, Bottom gainCell
	Month                     [60]gainCell
}
type contrastWindow struct {
	Window             int
	Left, Right        [5]int
	Wide, Peers, Clean contrastBand
}
type contrastRole struct {
	Left, Right, Common int
	Periods             [len(lengths)]contrastWindow
}
type contrastRecord struct {
	A, B                string
	Ready               int
	Start, Target, Stop contrastRole
}
type duelBuckets [2][len(lengths)]gainCell

func (g *contrastBand) compare(a, b gainCell, day *gainCell) {
	w := min(a.N, b.N)
	if w == 0 {
		return
	}
	g.Cells++
	g.Left += a.N
	g.Right += b.N
	x, y := a.mean()*float64(w), b.mean()*float64(w)
	g.A.N += w
	g.A.Sum += x
	g.B.N += w
	g.B.Sum += y
	day.N += w
	day.Sum += x - y
}
func (g *contrastBand) closeDay(q gainCell, month int) {
	if q.N == 0 {
		return
	}
	g.ByDate.add(q.mean())
	if g.Top.N == 0 || q.Sum > g.Top.Sum {
		g.Top = q
	}
	if g.Bottom.N == 0 || q.Sum < g.Bottom.Sum {
		g.Bottom = q
	}
	g.Month[month].Sum += q.Sum
	g.Month[month].N += q.N
}

type contrastDay struct {
	wide   duelBuckets
	cells  [50]duelBuckets
	clean  [50]duelBuckets
	marked uint64
}

func (v *contrastDay) take(dst *contrastRole, k int, z *pathPoint) {
	if k == 0 {
		dst.Left++
	} else {
		dst.Right++
	}
	for i, f := range z.flags {
		kind := f & 7
		if k == 0 {
			dst.Periods[i].Left[kind]++
		} else {
			dst.Periods[i].Right[kind]++
		}
		if kind > unfilled {
			continue
		}
		x := float64(z.gain[i])
		v.wide[k][i].add(x)
		if z.cell < 50 {
			v.marked |= 1 << z.cell
			v.cells[z.cell][k][i].add(x)
			if f&(gapFlag|uncertainFlag) == 0 {
				// A genuinely delayed fill and an unfilled order are not data errors.
				v.clean[z.cell][k][i].add(x)
			}
		}
	}
}
func (v *contrastDay) close(dst *contrastRole, month int) {
	for i := range lengths {
		p := &dst.Periods[i]
		var wide, peers, clean gainCell
		p.Wide.compare(v.wide[0][i], v.wide[1][i], &wide)
		for j := range v.cells {
			if v.marked&(1<<j) == 0 {
				continue
			}
			p.Peers.compare(v.cells[j][0][i], v.cells[j][1][i], &peers)
			p.Clean.compare(v.clean[j][0][i], v.clean[j][1][i], &clean)
		}
		p.Wide.closeDay(wide, month)
		p.Peers.closeDay(peers, month)
		p.Clean.closeDay(clean, month)
	}
}
func (a masks) duel(b masks, calendar []string, rows [][]pathPoint) contrastRecord {
	out := contrastRecord{}
	left := [3][]uint64{a.on, a.target, a.off}
	right := [3][]uint64{b.on, b.target, b.off}
	roles := [3]*contrastRole{&out.Start, &out.Target, &out.Stop}
	for i := range roles {
		for j, k := range lengths {
			roles[i].Periods[j].Window = k
		}
	}
	for t, day := range rows {
		if len(day) == 0 {
			continue
		}
		month, e := strconv.Atoi(calendar[t][5:7])
		must(e)
		month += 12*int(calendar[t][3]-'3') - 1
		var state [3]contrastDay
		for j := range day {
			z := &day[j]
			k := int(z.i)
			if !a.at(k, a.ready) || !b.at(k, b.ready) {
				continue
			}
			out.Ready++
			for i, w := range roles {
				x, y := a.at(k, left[i]), b.at(k, right[i])
				switch {
				case x && y:
					w.Common++
				case x:
					state[i].take(w, 0, z)
				case y:
					state[i].take(w, 1, z)
				}
			}
		}
		for i, w := range roles {
			state[i].close(w, month)
		}
	}
	return out
}
func (o *origin) duels(code string, size int) {
	assert(s.Code.MatchString(code) && len(code) <= 30, "invalid comparison")
	var p contrastPlan
	read("duel-"+code+".json", &p)
	assert(p.Key == code && len(p.Pairs) > 0, "missing comparisons")
	byID := map[string]maskRef{}
	for _, v := range seriesRefs(p.Labels) {
		byID[v.id] = v
	}
	seen := map[[2]string]bool{}
	for _, pair := range p.Pairs {
		a, b := pair.A, pair.B
		assert(a != b && byID[a].id != "" && byID[b].id != "" && !seen[[2]string{a, b}] && !seen[[2]string{b, a}], "invalid pair")
		seen[[2]string{a, b}] = true
	}
	rows := o.paths(size)
	for j, q := range p.Pairs {
		a, b := q.A, q.B
		item := byID[a].load().duel(byID[b].load(), o.idx.Calendar, rows)
		item.A, item.B = a, b
		if size == r.Stocks {
			save(fmt.Sprintf("duels-%s-%04d.json", code, j), item)
		}
	}
	fmt.Printf("%s %d pairs × three roles × %d horizons, %d stocks\n", code, len(p.Pairs), len(lengths), size)
}
