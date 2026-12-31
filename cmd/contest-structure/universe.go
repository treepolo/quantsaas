package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"os"
	t "quantsaas/internal/saas/contesttrain"
	r "quantsaas/internal/saas/reversal"
	s "quantsaas/internal/saas/structures"
	f "quantsaas/internal/saas/universefeed"
	u "quantsaas/internal/universe/structure"
)

const spansHash = "16f3e9db7b16c0252ca99db115dd01340e4c469665f9fa765ff3b6030322bee5"

type periodRef struct {
	n      int
	market []u.Breadth
	file   *os.File
	rows   []u.RankRow
}
type peerRef struct {
	net  networkIndex
	rows []netLine
}
type stock struct {
	m        r.Stock
	b        []r.Bar
	turns    []s.Span
	tape     []u.Session
	frame    u.PriceFrame
	index    []uint8
	future   []uint8
	base     [5]s.Count
	complete []bool
	spans    []bool
}
type world struct {
	o       *origin
	sources s.Source
	req     map[string]bool
	cross   []*periodRef
	peers   []*peerRef
	day     [r.Days]s.Count
	groups  [r.Days][50]s.Count
	size    int
}

func (o *origin) open(size int, req map[string]bool) *world {
	var src s.Source
	read("source.json", &src)
	assert(src.Parent == s.Origin && src.Archive == s.Archive && len(src.Turns) == r.Stocks && r.Hash(jsonBytes(src)) == spansHash, "source changed")
	w := &world{o: o, sources: src, req: req, size: size}
	for _, n := range s.Periods {
		need := n == 20 || n == 60
		for _, key := range s.Bench {
			need = need || req[fmt.Sprint(key, n)]
		}
		if !need {
			continue
		}
		// Validate the immutable cache, then keep only small sections resident.
		g := loadPanel(n)
		file, e := os.Open(path(periodName(n) + "-0.bin"))
		must(e)
		w.cross = append(w.cross, &periodRef{n: n, market: g.market, file: file})
	}
	for _, n := range []int{20, 60, 120, 240} {
		for _, h := range []int{1, 5} {
			need := false
			for _, stem := range s.Peer {
				key := s.NetworkKey(stem, n, h)
				need = need || req[key] || req[key+"_breadth"] || req[key+"_effective"]
			}
			if need {
				w.peers = append(w.peers, &peerRef{net: netIndex(n, h)})
			}
		}
	}
	return w
}
func (w *world) close() {
	for _, g := range w.cross {
		must(g.file.Close())
	}
}
func (w *world) block(start int) {
	first := w.o.idx.Members[start].From
	last := w.o.idx.Members[min(start+64, w.size)-1]
	n := last.From + last.Count - first
	for _, v := range w.cross {
		if cap(v.rows) < n {
			v.rows = make([]u.RankRow, n)
		}
		v.rows = v.rows[:n]
		must(binary.Read(io.NewSectionReader(v.file, int64(first)*12, int64(n)*12), binary.LittleEndian, v.rows))
	}
	for _, p := range w.peers {
		if cap(p.rows) < n {
			p.rows = make([]netLine, n)
		}
		p.rows = p.rows[:n]
		b := p.net.chunk(start / 64)
		must(binary.Read(bytes.NewReader(b), binary.LittleEndian, p.rows))
	}
}
func col(q map[string][]float64, key string, n int) []float64 {
	a := make([]float64, n)
	q[key] = a
	return a
}
func (w *world) stock(j int, rich bool) stock {
	m := w.o.idx.Members[j]
	b, e := w.o.view.Series(m)
	must(e)
	n := m.Count
	at := m.From - w.o.idx.Members[j/64*64].From
	x := stock{m: m, b: b, turns: w.sources.Turns[j], index: make([]uint8, n), future: make([]uint8, n), complete: make([]bool, n)}
	var risk, rank []u.RankRow
	for _, g := range w.cross {
		if g.n == 20 {
			risk = g.rows[at : at+n]
		}
		if g.n == 60 {
			rank = g.rows[at : at+n]
		}
	}
	cal := w.o.idx.Calendar
	for k := m.Start; k < n; k++ {
		t := int(b[k].Time)
		ix := uint8(255)
		x.future[k] = r.Forward60(b, k).Outcome
		if r.Adjacent(b, k) {
			if a, g := risk[k-1].Risk, rank[k-1].Rank; a > 0 && g > 0 {
				ix = uint8(int(math.Ceil(float64(a*10)))-1)*5 + uint8(math.Ceil(float64(g*5))) - 1
				assert(ix < 50, "group")
			}
			if k+60 < n && int(b[k+60].Time) == t+60 && b[k+1].Flags&(r.Uncertain|r.NoBuy) == 0 {
				x.complete[k] = true
				z := x.future[k]
				assert(z < 3, "window")
				x.base[int(cal[t][3]-'3')][z]++
				if !rich {
					w.day[t][z]++
					if ix < 50 {
						w.groups[t][ix][z]++
					}
				}
			}
		}
		x.index[k] = ix
	}
	if !rich {
		return x
	}
	x.frame = u.PriceFrame{Calendar: make([]int, n), Price: map[string][]float64{}}
	q := x.frame.Price
	for _, key := range []string{"o", "h", "l", "c"} {
		col(q, key, n)
	}
	for k, v := range b {
		x.frame.Calendar[k] = int(v.Time)
		q["o"][k] = v.O
		q["h"][k] = v.H
		q["l"][k] = v.L
		q["c"][k] = v.C
	}
	for _, g := range w.cross {
		for z, stem := range s.Bench {
			key := fmt.Sprint(stem, g.n)
			if !w.req[key] {
				continue
			}
			column := col(q, key, n)
			for k, v := range b {
				h := g.rows[at+k]
				d := g.market[v.Time]
				value := [10]float64{float64(h.Rank), float64(h.Risk), float64(h.Cohort), d.Mean, d.Up, d.Over, d.Max, d.Min, d.Scatter, d.Rotation}
				column[k] = value[z]
				if d.Count == 0 {
					column[k] = math.NaN()
				}
			}
		}
	}
	for _, g := range w.peers {
		for f, stem := range s.Peer {
			for z, add := range []string{"", "_breadth", "_effective"} {
				key := s.NetworkKey(stem, g.net.Period, g.net.Lag) + add
				if !w.req[key] {
					continue
				}
				dest := col(q, key, n)
				for k := range b {
					dest[k] = float64(g.rows[at+k][f][z])
				}
			}
		}
	}
	x.spans = make([]bool, n)
	for _, p := range x.turns {
		for k := p.Start; k < p.Peak; k++ {
			x.spans[k] = true
		}
	}
	x.tape = w.o.tape(j, b)
	return x
}
func (o *origin) tape(j int, b []r.Bar) []u.Session {
	data, e := t.Load(t.Root, t.ArchiveOwner, o.quotes.Members[j])
	must(e)
	tape := make([]u.Session, 0, len(b))
	cal := o.idx.Calendar
	prev, prior, ev := "", 0., 0
	for _, v := range data.Bars {
		if v.C == 0 {
			continue
		}
		day := cal[v.I]
		upper, lower := f.Limits(day, prior, false)
		start := ev
		for ev < len(data.Events) && data.Events[ev].Day <= day {
			z := data.Events[ev]
			ev++
			if prev == "" && z.Day != day {
				continue
			}
			upper, lower = f.Limits(day, z.Reference, false)
			if z.Upper > 0 {
				upper = z.Upper
			}
			if z.Lower > 0 {
				lower = z.Lower
			}
		}
		var act f.Corporate
		for _, a := range data.Events[start:ev] {
			act.Events = append(act.Events, a.Distribution)
		}
		split, div, _ := act.At(prev, day, "")
		p := b[len(tape)]
		assert(v.I == int(p.Time) && p.RawO == v.O && p.RawC == v.C && v.I < r.Days, "raw mismatch")
		z := u.Session{T: v.I, Year: int(day[3] - '3'), RawOpen: v.O, RawClose: v.C, AdjOpen: p.O, AdjClose: p.C, AdjHigh: p.H, AdjLow: p.L, Upper: upper, Lower: lower, Share: split, Dividend: div, Capacity: math.Floor(float64(v.Volume) / 10), BlockBuy: p.Flags&r.NoBuy != 0, BlockSell: p.Flags&r.NoSell != 0, Uncertain: p.Flags&r.Uncertain != 0}
		assert(z.BlockBuy == (v.Volume < 10 || upper > 0 && v.L >= upper) && z.BlockSell == (v.Volume < 10 || lower > 0 && v.H <= lower), "limit mismatch")
		tape = append(tape, z)
		prev, prior = day, v.C
	}
	assert(len(tape) == len(b), "tape length")
	return tape
}
func (w *world) baseline() {
	for j := 0; j < w.size; j++ {
		if j%64 == 0 {
			w.block(j)
		}
		w.stock(j, false)
	}
}
