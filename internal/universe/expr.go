// Package universe computes only on caller-supplied, time-ordered observations.
// No provider, database, network or wall-clock dependencies.
package universe

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
)

type Expr struct {
	ID, Op                  string
	Filter                  string
	SameMarket, ExcludeSelf bool
	Args                    []string
	Scope                   []string
	N                       int
	Value                   float64
}
type Price struct {
	Volume                                        int64   `json:"-"`
	SignalFactor                                  float64 `json:",omitempty"`
	Upper, Lower                                  float64
	OpenMS, KnownMS                               int64
	Symbol, Market                                string
	Open, High, Low, Close                        float64
	FX, Split, Dividend                           float64
	Tradable, ObserveOnly, NoBuy, NoSell, Foreign bool
	Lot                                           int
	Groups                                        []string
	Last                                          string
	Settlement                                    *float64
}
type Frame struct {
	Day  string
	Bars []Price
}
type vector map[string]float64
type history struct {
	Data []float64
	Last float64
	Age  int
}
type evaluator struct {
	absent   map[string]Price
	markets  map[string]bool
	nodes    []Expr
	memory   map[string]map[string]*history
	quotes   map[string]Price
	previous map[string]vector
}

var signatures = map[string]string{
	"open": "", "high": "", "low": "", "close": "", "constant": "",
	"add": "ab", "sub": "ab", "mul": "ab", "div": "ab", "pow": "ab", "min": "ab", "max": "ab",
	"gt": "ab", "lt": "ab", "ge": "ab", "le": "ab", "eq": "ab", "and": "ab", "or": "ab", "not": "a", "if": "abc",
	"abs": "a", "neg": "a", "log": "a", "sqrt": "a", "exp": "a",
	"lag": "a", "return": "a", "change": "a", "slope": "a", "sma": "a", "emaFirst": "a", "ema": "a", "sum": "a", "sd": "a", "peak": "a", "trough": "a", "drawdown": "a", "percentile": "a", "since": "a", "streak": "a", "rsi": "a",
	"correlation": "ab", "cov": "ab", "beta": "ab", "residual": "ab", "then": "ab", "cross": "ab",
	"rank": "a", "pct": "a", "avg": "a", "median": "a", "quantile": "a", "z": "a", "dispersion": "a", "largest": "a", "smallest": "a", "count": "a", "weighted": "ab",
}

func compile(nodes []Expr) (*evaluator, error) {
	ev := &evaluator{memory: map[string]map[string]*history{}, quotes: map[string]Price{}, previous: map[string]vector{}}
	pending := map[string]Expr{}
	for _, n := range nodes {
		sig, ok := signatures[n.Op]
		if !ok || len(sig) != len(n.Args) || n.ID == "" || pending[n.ID].ID != "" {
			return nil, fmt.Errorf("指標格式錯誤 %q (%s)", n.ID, n.Op)
		}
		if needsN(n.Op) && n.N < 1 {
			return nil, fmt.Errorf("%s 缺少正週期", n.ID)
		}
		if n.Op == "quantile" && (n.Value < 0 || n.Value > 1) {
			return nil, errors.New("分位數超出範圍")
		}
		pending[n.ID] = n
	}
	seen := map[string]bool{}
	var visit func(string) error
	visit = func(id string) error {
		if ev.memory[id] != nil {
			return nil
		}
		n, ok := pending[id]
		if !ok || seen[id] {
			return fmt.Errorf("指標不存在或循環相依 %q", id)
		}
		seen[id] = true
		if n.Filter != "" {
			if e := visit(n.Filter); e != nil {
				return e
			}
		}
		for _, a := range n.Args {
			if e := visit(a); e != nil {
				return e
			}
		}
		ev.nodes = append(ev.nodes, n)
		ev.memory[id] = map[string]*history{}
		return nil
	}
	for _, n := range nodes {
		if e := visit(n.ID); e != nil {
			return nil, e
		}
	}
	return ev, nil
}
func needsN(op string) bool {
	return strings.Contains(" lag return change slope sma ema emaFirst sum sd peak trough drawdown percentile rsi correlation cov beta residual then ", " "+op+" ")
}
func in(scope []string, p Price) bool {
	if len(scope) == 0 {
		return true
	}
	for _, s := range scope {
		for _, g := range p.Groups {
			if s == g {
				return true
			}
		}
		if s == p.Market || s == p.Symbol {
			return true
		}
	}
	return false
}
func yes(v bool) float64 {
	if v {
		return 1
	}
	return 0
}
func finite(x float64) bool { return !math.IsNaN(x) && !math.IsInf(x, 0) }
func mean(xs []float64) float64 {
	v := 0.
	for _, x := range xs {
		v += x
	}
	return v / float64(len(xs))
}
func sd(xs []float64) float64 {
	m := mean(xs)
	s := 0.
	for _, x := range xs {
		s += (x - m) * (x - m)
	}
	return math.Sqrt(s / float64(len(xs)))
}
func (e *evaluator) next(frame Frame) map[string]vector {
	values := map[string]vector{}
	fresh := map[string]bool{}
	open := map[string]bool{}
	for k, v := range e.markets {
		open[k] = v
	}
	e.markets = nil
	for _, p := range frame.Bars {
		open[p.Market] = true
		fresh[p.Symbol] = true
	}
	if e.absent == nil {
		e.absent = map[string]Price{}
	}
	for id, p := range e.absent {
		if p.Last != "" && p.Last < frame.Day {
			delete(e.absent, id)
		}
	}
	for id, p := range e.quotes {
		if open[p.Market] && !fresh[id] && (p.Last == "" || p.Last >= frame.Day) {
			e.absent[id] = p
		}
		if (p.Last != "" && p.Last < frame.Day) || (open[p.Market] && !fresh[id]) {
			delete(e.quotes, id)
		}
	}
	for _, p := range frame.Bars {
		delete(e.absent, p.Symbol)
		e.quotes[p.Symbol] = p
	}
	for _, n := range e.nodes {
		v := vector{}
		values[n.ID] = v
		args := make([]vector, len(n.Args))
		for i, id := range n.Args {
			args[i] = values[id]
		}
		switch n.Op {
		case "rank", "pct", "avg", "median", "quantile", "z", "dispersion", "largest", "smallest", "count", "weighted":
			aggregate(n, e.quotes, args, values[n.Filter], v)
			continue
		}
		for id, p := range e.quotes {
			if n.Filter != "" && values[n.Filter][id] == 0 || !in(n.Scope, p) {
				continue
			}
			if !fresh[id] {
				if x, ok := e.previous[n.ID][id]; ok {
					v[id] = x
				}
				continue
			}
			var operands [3]float64
			ready := true
			for i, a := range args {
				val, ok := a[id]
				if !ok {
					ready = false
					break
				}
				operands[i] = val
			}
			if !ready {
				continue
			}
			mem := e.memory[n.ID][id]
			if mem == nil {
				mem = &history{Age: -1}
				e.memory[n.ID][id] = mem
			}
			x := scalar(n, p, operands, mem)
			if finite(x) {
				v[id] = x
			}
		}
	}
	e.previous = values
	return values
}

// One sorted vector per scope. Leave-one-out queries reuse totals and
// skip a single sorted index, including interpolation for quantiles.
func aggregate(n Expr, quotes map[string]Price, args []vector, filter, output vector) {
	groups := map[string][]string{}
	for id, p := range quotes {
		key := ""
		if n.SameMarket {
			key = p.Market
		}
		groups[key] = append(groups[key], id)
	}
	for _, receivers := range groups {
		ids := []string{}
		for _, id := range receivers {
			if _, exists := args[0][id]; exists && in(n.Scope, quotes[id]) && (filter == nil || filter[id] != 0) {
				ids = append(ids, id)
			}
		}
		sort.Slice(ids, func(i, j int) bool {
			x, y := args[0][ids[i]], args[0][ids[j]]
			return x < y || x == y && ids[i] < ids[j]
		})
		pos := map[string]int{}
		sum, weight, m2, mu := 0., 0., 0., 0.
		for i, id := range ids {
			pos[id] = i
			x := args[0][id]
			w := 1.
			if n.Op == "weighted" {
				w = args[1][id]
			}
			sum += x * w
			weight += w
			delta := x - mu
			mu += delta / float64(i+1)
			m2 += delta * (x - mu)
		}
		for _, id := range receivers {
			idx, member := pos[id]
			exclude := member && n.ExcludeSelf
			count := len(ids)
			numerator, denom, variance := sum, weight, m2
			x := args[0][id]
			if exclude {
				count--
				w := 1.
				if n.Op == "weighted" {
					w = args[1][id]
				}
				numerator -= x * w
				denom -= w
				if count > 0 {
					variance -= (x - mu) * (x - numerator/float64(count))
				}
			}
			if count == 0 && n.Op != "count" {
				continue
			}
			at := func(i int) float64 {
				if exclude && i >= idx {
					i++
				}
				return args[0][ids[i]]
			}
			var value float64
			switch n.Op {
			case "rank", "pct":
				if !member {
					continue
				}
				above := sort.Search(count, func(i int) bool { return at(i) > x })
				value = float64(count - above + 1)
				if n.Op == "pct" {
					value = float64(above) / float64(count)
				}
			case "count":
				value = float64(count)
			case "z", "dispersion":
				value = math.Sqrt(math.Max(0, variance) / float64(count))
				if n.Op == "z" {
					if !member || value == 0 {
						continue
					}
					value = (x - numerator/denom) / value
				}
			case "smallest":
				value = at(0)
			case "largest":
				value = at(count - 1)
			case "weighted", "avg":
				if denom == 0 {
					continue
				}
				value = numerator / denom
			case "median", "quantile":
				q := n.Value
				if n.Op == "median" {
					q = .5
				}
				offset := q * float64(count-1)
				k := int(offset)
				value = at(k) + (offset-float64(k))*(at(int(math.Ceil(offset)))-at(k))
			}
			if finite(value) {
				output[id] = value
			}
		}
	}
}
func scalar(n Expr, p Price, o [3]float64, h *history) float64 {
	a, b := o[0], o[1]
	na := math.NaN()
	switch n.Op {
	case "open":
		return p.Open
	case "close":
		return p.Close
	case "low":
		return p.Low
	case "high":
		return p.High
	case "constant":
		return n.Value
	case "add":
		return a + b
	case "sub":
		return a - b
	case "mul":
		return a * b
	case "div":
		return a / b
	case "pow":
		return math.Pow(a, b)
	case "min":
		return math.Min(a, b)
	case "max":
		return math.Max(a, b)
	case "gt":
		return yes(a > b)
	case "lt":
		return yes(a < b)
	case "ge":
		return yes(a >= b)
	case "le":
		return yes(a <= b)
	case "eq":
		return yes(a == b)
	case "and":
		return yes(a != 0 && b != 0)
	case "or":
		return yes(a != 0 || b != 0)
	case "not":
		return yes(a == 0)
	case "if":
		if a != 0 {
			return b
		}
		return o[2]
	case "abs":
		return math.Abs(a)
	case "neg":
		return -a
	case "log":
		return math.Log(a)
	case "exp":
		return math.Exp(a)
	case "sqrt":
		return math.Sqrt(a)
	case "cross":
		ok := h.Age >= 0 && h.Last <= 0 && a > b
		h.Age = 0
		h.Last = a - b
		return yes(ok)
	case "then":
		ok := b != 0 && h.Age >= 0 && h.Age < n.N
		if a != 0 {
			h.Age = 0
		} else if h.Age >= 0 {
			h.Age++
		}
		return yes(ok)
	case "since":
		if a != 0 {
			h.Age = 0
		} else if h.Age >= 0 {
			h.Age++
		}
		if h.Age < 0 {
			return na
		}
		return float64(h.Age)
	case "emaFirst":
		if h.Age < 0 {
			h.Last = a
		} else {
			alpha := 2 / (float64(n.N) + 1)
			h.Last = alpha*a + (1-alpha)*h.Last
		}
		h.Age++
		if h.Age < n.N-1 {
			return na
		}
		return h.Last
	case "streak":
		if a != 0 {
			h.Last++
		} else {
			h.Last = 0
		}
		return h.Last
	case "correlation", "cov", "beta", "residual":
		h.Data = append(h.Data, a, b)
		if len(h.Data)/2 > n.N {
			h.Data = h.Data[2:]
		}
		if len(h.Data)/2 < n.N {
			return na
		}
		var x, y, xx, xy, yy float64
		for i := 0; i < len(h.Data); i += 2 {
			u, w := h.Data[i], h.Data[i+1]
			x += u
			y += w
			xx += u * u
			xy += u * w
			yy += w * w
		}
		k := float64(n.N)
		cov := (xy - x*y/k) / k
		vx := (xx - x*x/k) / k
		vy := (yy - y*y/k) / k
		if n.Op == "cov" {
			return cov
		}
		if vy <= 0 {
			return na
		}
		if n.Op == "beta" {
			return cov / vy
		}
		if n.Op == "residual" {
			return a - x/k - cov/vy*(b-y/k)
		}
		return cov / math.Sqrt(vx*vy)
	}
	size := n.N
	switch n.Op {
	case "lag", "change", "return", "slope", "rsi":
		size++
	}
	h.Data = append(h.Data, a)
	if len(h.Data) > size {
		h.Data = h.Data[1:]
	}
	x := h.Data
	if len(x) < size {
		return na
	}
	switch n.Op {
	case "ema":
		if h.Age < 0 {
			h.Last = mean(x)
			h.Age = 0
		} else {
			h.Last += (a - h.Last) * 2 / (1 + float64(size))
		}
		return h.Last
	case "sma":
		return mean(x)
	case "sd":
		return sd(x)
	case "sum":
		return mean(x) * float64(size)
	case "lag":
		return x[0]
	case "change":
		return a - x[0]
	case "return":
		return a/x[0] - 1
	case "slope":
		return (a - x[0]) / float64(n.N)
	case "rsi":
		plus, total := 0., 0.
		for i := 1; i < len(x); i++ {
			d := x[i] - x[i-1]
			plus += math.Max(d, 0)
			total += math.Abs(d)
		}
		return 100 * plus / total
	case "peak", "trough", "drawdown", "percentile":
		hi, lo, t := a, a, 0.
		for _, v := range x {
			hi = math.Max(hi, v)
			lo = math.Min(lo, v)
			t += yes(v <= a)
		}
		if n.Op == "peak" {
			return hi
		}
		if n.Op == "trough" {
			return lo
		}
		if n.Op == "drawdown" {
			return a/hi - 1
		}
		return t / float64(size)
	}
	return na
}

// Paid rights are not cash income. The official ratio already incorporates
// both the free distribution and the effect of the subscription rights.
func (p Price) signalScale(scale float64) float64 {
	if scale == 0 {
		scale = 1
	}
	if p.SignalFactor > 0 {
		return scale * p.SignalFactor
	}
	if p.Split > 0 {
		scale *= p.Split
	}
	if p.Dividend > 0 {
		scale *= 1 + p.Dividend/p.Close
	}
	return scale
}
