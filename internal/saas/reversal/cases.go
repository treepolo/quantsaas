package reversal

import (
	"math"
	u "quantsaas/internal/universe"
	"sort"
)

func (i *Index) StockFor(symbol string) int {
	j := sort.Search(len(i.Members), func(j int) bool { return i.Members[j].Symbol >= symbol })
	if j == len(i.Members) || i.Members[j].Symbol != symbol {
		return -1
	}
	return j
}
func (i *Index) Day(date string) int {
	d := sort.SearchStrings(i.Calendar, date)
	if d < Warm || d == len(i.Calendar) || i.Calendar[d] != date {
		return -1
	}
	return d
}
func quoteAt(b []Bar, t int) int {
	j := sort.Search(len(b), func(j int) bool { return int(b[j].Time) >= t })
	if j == len(b) || int(b[j].Time) != t {
		return -1
	}
	return j
}

type Case struct {
	Symbol, Signal, At, Fill      string
	Step, Gap                     int
	Close, Anchor, SignalDistance float64
	Open, Raw, FillDistance       *float64
	Low, High, After              *float64
	NextRole, Fate                uint8
	Uncertain, FullWindow         bool
}

func ptr(v float64) *float64 { return &v }
func (i *Index) Case(step int, b []Bar, j, role int) Case {
	p := b[j]
	cal := i.Calendar
	q := Case{Symbol: i.Members[step].Symbol, Signal: cal[p.Time], Close: p.C, Step: step, Gap: -1}
	if !Adjacent(b, j+1) {
		return q
	}
	a := b[j+1]
	q.At, q.Anchor, q.NextRole, q.Fate = cal[a.Time], a.C, a.Role, a.Fate
	q.SignalDistance = p.C/a.C - 1
	f := Executable(b, j, role)
	if f >= 0 {
		v := b[f]
		q.Fill = cal[v.Time]
		q.Raw = ptr(v.RawO)
		q.Open = ptr(v.O)
		q.FillDistance = ptr(v.O/a.C - 1)
		q.Gap = int(v.Time - a.Time)
		q.Uncertain = v.Flags&Uncertain != 0 || int(v.Time-p.Time) != f-j
	}
	// The next 20 complete market sessions after the anchor, separate from fill error.
	if j+21 < len(b) && b[j+21].Time == a.Time+20 {
		high, low := b[j+2].C, b[j+2].C
		for _, x := range b[j+2 : j+22] {
			high = max(high, x.C)
			low = min(low, x.C)
		}
		q.High, q.Low, q.After = ptr(high/a.C-1), ptr(low/a.C-1), ptr(b[j+21].C/a.C-1)
		q.FullWindow = true
	}
	return q
}
func (v *View) Example(i *Index, id uint32, role int, match bool) (Case, error) {
	if id >= AllBars {
		return Case{}, Err
	}
	k := sort.Search(len(i.Members), func(j int) bool { return i.Members[j].From+i.Members[j].Count > int(id) })
	if k == len(i.Members) {
		return Case{}, Err
	}
	s := i.Members[k]
	b, e := v.Series(s)
	j := int(id) - s.From
	if e != nil || j < s.Start || !Adjacent(b, j+1) || (b[j+1].Role&(1<<role) != 0) != match {
		return Case{}, Err
	}
	return i.Case(k, b, j, role), nil
}

type Neighbor struct {
	Feature  Feature
	N, Hit   uint32
	Expected float32
}
type Detail struct {
	Feature    Feature
	Role, Way  int
	Background Point
	Profile    [24]Point
	Probe      Probe
	Nearby     []Neighbor
	Cases      []Case
	Counter    *Case
}

func (v *View) Detail(i *Index, id, role, way int) (Detail, error) {
	var d Detail
	if role < 0 || role > 2 || way < 0 || way > 1 || id < 0 || id >= Columns {
		return d, Err
	}
	read := Reader(v.Read)
	m, e := read.Profile(id)
	if e != nil {
		return d, e
	}
	p, e := read.Signals(id)
	if e != nil {
		return d, e
	}
	q := p[way]
	d = Detail{Describe(id), role, way, m[72].Point(m[72], 0), m.Series(role), q, []Neighbor{}, []Case{}, nil}
	for _, adj := range d.Feature.Nearby() {
		pair, e := read.Signals(adj)
		if e != nil {
			return d, e
		}
		item := pair[way]
		d.Nearby = append(d.Nearby, Neighbor{Describe(adj), item.Known, item.Hit[role], item.Expected[role]})
	}
	for _, rank := range []uint32{q.Best[role], q.More[role][0], q.More[role][1]} {
		if rank == 0 {
			continue
		}
		at, e := v.Rank(role, rank)
		if e != nil {
			return d, e
		}
		c, e := v.Example(i, at, role, true)
		if e != nil {
			return d, e
		}
		d.Cases = append(d.Cases, c)
	}
	if q.Miss[role] > 0 {
		z, e := v.Example(i, q.Miss[role]-1, role, false)
		if e != nil {
			return d, e
		}
		d.Counter = &z
	}
	return d, nil
}

type Position struct {
	Offset         int
	Status, Date   string
	Value, Price   *float64
	Trigger, State int
	Role, Fate     uint8
}
type Trace struct {
	Symbol      string
	Step        int
	Feature     Feature
	Anchor      string
	Positions   []Position
	Total, From int
	Events      []Case
}

func (v *View) Trace(i *Index, symbol, date string, id, role, way, from, limit int) (Trace, error) {
	var out Trace
	k := i.StockFor(symbol)
	d := i.Day(date)
	f := Describe(id)
	if k < 0 || date != "" && d < 0 || f.Family < 0 || role < 0 || role > 2 || way < 0 || way > 1 || limit < 1 || limit > 200 || from < 0 {
		return out, Err
	}
	item := i.Members[k]
	b, e := v.Series(item)
	if e != nil {
		return out, e
	}
	var market *Market
	if n := MarketPeriod(f); n > 0 {
		market, e = BuildMarket(len(i.Members), n, func(j int) ([]Bar, error) { return v.Series(i.Members[j]) })
		if e != nil {
			return out, e
		}
	}
	x := Values(f, b, market)
	out = Trace{Symbol: symbol, Step: k, Feature: f, Anchor: date, From: from, Events: []Case{}}
	if d >= 0 {
		for _, off := range u.TrainingGrid().Offsets {
			day := d + off
			p := Position{Offset: off, Status: "outside", Trigger: -2, State: -1}
			if day >= Warm && day < len(i.Calendar) {
				p.Date = i.Calendar[day]
				p.Status = "gap"
				if j := quoteAt(b, day); j >= 0 {
					p.Price = ptr(b[j].C)
					p.Role = b[j].Role
					p.Fate = b[j].Fate
					p.Status = "warmup"
					if !math.IsNaN(x[j]) {
						p.Value = ptr(x[j])
						p.Status = "observed"
						p.State = State(f, b, x, j)
						p.Trigger = Cross(f, b, x, j)
					}
				}
			}
			out.Positions = append(out.Positions, p)
		}
	}
	for j := item.Start; j < len(b); j++ {
		if Cross(f, b, x, j) != 1-2*way {
			continue
		}
		if out.Total >= from && len(out.Events) < limit {
			out.Events = append(out.Events, i.Case(k, b, j, role))
		}
		out.Total++
	}
	return out, nil
}
