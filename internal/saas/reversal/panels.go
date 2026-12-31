package reversal

import (
	"math"
	"slices"
)

var PatternNames = []string{
	"同口徑全部股日", "收盤突破前高", "收盤跌破前低", "收盤上穿均線", "收盤下穿均線", "排名進入上半", "排名離開上半",
	"排名先強，再上穿均線", "先上穿均線，再進入上半", "同日排名轉強且上穿均線", "其餘上穿均線", "其餘排名轉強",
	"突破，收高且多數在均線上", "突破，收高且少數在均線上", "突破，收低且多數在均線上", "突破，收低且少數在均線上",
	"上穿均線，排名仍在下半", "上穿均線，排名在上半", "下穿均線，排名仍在上半", "下穿均線，排名在下半",
	"上穿均線，順序資料不足", "排名轉強，順序資料不足",
}

const NP = 22

// Direction is determined before passing the signal to any future label code.
type Observation struct {
	N, Next                  int
	Hits                     [3]int
	Future                   [4]int
	Delayed, NoFill, Flagged int
}

func (o Observation) Resolved() int { return o.Future[0] + o.Future[1] + o.Future[2] }

type Comparison struct {
	Observation
	Expected             [3]float64
	RandomUp, RandomDown float64
	ByYear               [5][4]int
	Stocks               int
}

func (c *Comparison) Join(a, b Observation, y int) {
	c.N += a.N
	c.Next += a.Next
	for j, n := range a.Hits {
		c.Hits[j] += n
		if b.Next > 0 {
			c.Expected[j] += float64(a.Next*b.Hits[j]) / float64(b.Next)
		}
	}
	for k, x := range a.Future {
		c.Future[k] += x
		c.ByYear[y][k] += x
	}
	c.Delayed += a.Delayed
	c.NoFill += a.NoFill
	c.Flagged += a.Flagged
	if n := b.Resolved(); n > 0 {
		c.RandomUp += float64(a.Resolved()*b.Future[0]) / float64(n)
		c.RandomDown += float64(a.Resolved()*b.Future[1]) / float64(n)
	}
}

type Forward struct {
	Outcome               uint8
	Late, NoFill, Flagged bool
}

func Forward60(b []Bar, t int) Forward {
	j := Executable(b, t, 0)
	if j < 0 {
		return Forward{Outcome: 3, NoFill: true}
	}
	out := Forward{Outcome: 3, Late: b[j].Time != b[t].Time+1, Flagged: b[j].Flags&Uncertain != 0}
	if out.Flagged || int(b[j].Time-b[t].Time) != j-t {
		return out
	}
	for p := j; p < j+60; p++ {
		if p >= len(b) || !Adjacent(b, p) {
			return out
		}
		if b[p].C >= 1.20*b[j].O*(1-1e-12) {
			out.Outcome = 0
			return out
		}
		if b[p].C <= .90*b[j].O*(1+1e-12) {
			out.Outcome = 1
			return out
		}
	}
	out.Outcome = 2
	return out
}
func (o *Observation) Add(b []Bar, t int, a Forward) {
	o.N++
	if Adjacent(b, t+1) {
		o.Next++
		for r := 0; r < 3; r++ {
			if b[t+1].Role&(1<<r) != 0 {
				o.Hits[r]++
			}
		}
	}
	o.Future[a.Outcome]++
	if a.Late {
		o.Delayed++
	}
	if a.NoFill {
		o.NoFill++
	}
	if a.Flagged {
		o.Flagged++
	}
}

type Turn struct{ Start, Peak int }
type Capture struct {
	Seen, Paired, Clean, BeforeStart, BeforePeak, Interrupted int
	Median, Q1, Q3                                            float64
	Best                                                      []Example
}
type Example struct {
	Symbol, Low, High, InSignal, InAt, OutSignal, OutAt string
	InDistance, OutDistance, Rise, Fraction, Against    float64
}
type Scale struct {
	Period   int
	Rows     [NP]Comparison
	Captures [3]Capture
	Controls [2]WindowCheck
}
type PauseTable struct {
	Days, Level, Highs, Breakout, Stall, Unknown int
	Outcome                                      [5][4]int // above/below SMA crossed with upper/lower rank, or not enough data
}
type Relations struct {
	Shapes []string
	Scales []Scale
	Highs  []PauseTable
}

func (x Relations) Check() error {
	if !slices.Equal(x.Shapes, PatternNames) || len(x.Scales) != 239 || len(x.Highs) != 63 {
		return Err
	}
	for j, s := range x.Scales {
		if s.Period != j+2 {
			return Err
		}
		for _, q := range s.Rows {
			if q.N != q.Resolved()+q.Future[3] || q.Next > q.N || q.Stocks > Stocks || math.IsNaN(q.RandomUp) {
				return Err
			}
		}
		v := s.Rows
		if v[3].N != v[7].N+v[9].N+v[10].N+v[20].N || v[5].N != v[8].N+v[9].N+v[11].N+v[21].N || v[1].N != v[12].N+v[13].N+v[14].N+v[15].N || v[3].N != v[16].N+v[17].N || v[4].N != v[18].N+v[19].N {
			return Err
		}
		for _, p := range s.Captures {
			if p.Seen != 27992 || p.Paired > p.Seen || p.Clean > p.Paired || p.Interrupted > p.Paired || len(p.Best) > 3 {
				return Err
			}
		}
	}
	for _, z := range x.Highs {
		n := 0
		for _, v := range z.Outcome {
			for _, k := range v {
				n += k
			}
		}
		if z.Highs != 88420 || z.Highs != z.Breakout+z.Stall+z.Unknown || z.Stall != n {
			return Err
		}
	}
	return nil
}

// Partition all transitions, including simultaneous and unobservable histories.
func Relate(x *Scale, b []Bar, start int, year []int, ctx *Market, a []Forward, collect func([]uint8)) {
	n := x.Period
	sig := make([]uint8, len(b))
	var group [5][NP]Observation
	var ma float64
	var prevAbove, prevStrong bool
	prevMA, prevRank := -100, -100
	var highs, lows [Days]int
	u, v, l, h := 0, 0, 0, 0
	for t, p := range b {
		ma += p.C
		if t >= n {
			ma -= b[t-n].C
		}
		for u < v && highs[u] < t-n {
			u++
		}
		for l < h && lows[l] < t-n {
			l++
		}
		upBreak := t >= n && p.C > b[highs[u]].H
		downBreak := t >= n && p.C < b[lows[l]].L
		for v > u && b[highs[v-1]].H <= p.H {
			v--
		}
		for h > l && b[lows[h-1]].L >= p.L {
			h--
		}
		highs[v] = t
		v++
		lows[h] = t
		h++
		if t < n {
			continue
		}
		above := p.C > ma/float64(n)
		strong := ctx.Rank(b, t, n) > .5
		crossU, crossD := above && !prevAbove, !above && prevAbove
		rankU, rankD := strong && !prevStrong, !strong && prevStrong
		prevAbove, prevStrong = above, strong
		if !Adjacent(b, t) {
			prevMA, prevRank = -100, -100
		}
		if t == n || t < start || !Adjacent(b, t) {
			continue
		}
		d := int(p.Time)
		rows := &group[year[d]]
		add := func(k int) { rows[k].Add(b, t, a[t]) }
		add(0)
		if upBreak {
			sig[t] |= 1
			add(1)
			k := 12
			if p.C <= (p.H+p.L)/2 {
				k += 2
			}
			if ctx.over[d] <= .5 {
				k++
			}
			add(k)
		}
		if downBreak {
			sig[t] |= 2
			add(2)
		}
		if crossU {
			sig[t] |= 4
			add(3)
			if strong {
				add(17)
			} else {
				add(16)
			}
		}
		if crossD {
			sig[t] |= 8
			add(4)
			if strong {
				add(18)
			} else {
				add(19)
			}
		}
		if rankU {
			sig[t] |= 16
			add(5)
		}
		if rankD {
			sig[t] |= 32
			add(6)
		}
		history := t >= max(n+6, start+5) && p.Time == b[t-6].Time+6
		switch {
		case crossU && rankU:
			add(9)
		case crossU:
			if !history {
				add(20)
			} else if d-prevRank <= 5 {
				add(7)
			} else {
				add(10)
			}
		case rankU:
			if !history {
				add(21)
			} else if d-prevMA <= 5 {
				add(8)
			} else {
				add(11)
			}
		}
		if crossU {
			prevMA = d
		}
		if rankU {
			prevRank = d
		}
	}
	for k := range x.Rows {
		seen := false
		for y := range group {
			z := group[y][k]
			if z.N == 0 {
				continue
			}
			x.Rows[k].Join(z, group[y][0], y)
			seen = true
		}
		if seen {
			x.Rows[k].Stocks++
		}
	}
	collect(sig)
}
