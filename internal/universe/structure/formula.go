// Package structure contains the deterministic, price-only structure
// evaluator used by the training worker. Formulae are data, not executable code.
package structure

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

type Rule struct {
	ID, Name, Family, Idea, Prediction, Falsifier, Parent, Scope string
	Enter, Leave                                                 string
	Horizon                                                      int // market sessions of eligibility since signal, unrelated to order history
	Params                                                       map[string]float64
	Variants                                                     []Change
}
type Change struct {
	Name string
	Set  map[string]float64
}
type PriceFrame struct {
	Calendar []int
	Price    map[string][]float64
}
type opcode struct {
	op, key    string
	a, b, c, n int
	number     float64
}
type endpoint struct {
	in, out   string
	a, b, ttl int
}
type Program struct {
	nodes  []opcode
	ends   []endpoint
	intern map[string]int
	Inputs map[string]bool
}
type parser struct {
	p      *Program
	parts  []string
	pos    int
	params map[string]float64
	fields map[string]bool
	used   map[string]bool
}

var Invalid = errors.New("結構定義不正確")
var arity = map[string]int{
	"gt": 2, "ge": 2, "lt": 2, "le": 2, "eq": 2, "cross": 2, "under": 2, "and": 2, "or": 2, "not": 1, "all": 3, "any": 3,
	"add": 2, "sub": 2, "mul": 2, "div": 2, "abs": 1, "neg": 1, "max": 2, "min": 2, "if": 3, "log": 1, "sqrt": 1,
}
var rolling = map[string]bool{"lag": true, "avg": true, "sum": true, "hi": true, "lo": true, "sd": true, "ema": true, "age": true, "since": true, "recent": true, "always": true, "roc": true, "pos": true, "slope": true, "wma": true, "highage": true, "lowage": true, "corr": true, "when": true, "rsi": true}

func tokens(x string) []string {
	return strings.Fields(strings.NewReplacer("(", " ( ", ")", " ) ").Replace(x))
}
func (p *parser) token() string {
	if p.pos >= len(p.parts) {
		return ""
	}
	p.pos++
	return p.parts[p.pos-1]
}
func (p *parser) num(s string) (float64, bool) {
	if v, ok := p.params[s]; ok {
		p.used[s] = true
		return v, finite(v)
	}
	v, e := strconv.ParseFloat(s, 64)
	return v, e == nil && finite(v)
}
func (p *parser) parse(depth int) (int, error) {
	if depth > 64 {
		return 0, Invalid
	}
	s := p.token()
	q := opcode{a: -1, b: -1, c: -1}
	if s == "(" {
		q.op = p.token()
		count := arity[q.op]
		if rolling[q.op] {
			token := p.token()
			v, ok := p.num(token)
			if !ok || v != math.Trunc(v) || v < 1 || v > 240 {
				return 0, fmt.Errorf("%w: %s 週期 %q", Invalid, q.op, token)
			}
			q.n = int(v)
			count = 1
			if q.op == "corr" || q.op == "when" {
				count = 2
			}
		}
		if count == 0 {
			return 0, fmt.Errorf("%w: %s", Invalid, q.op)
		}
		for _, where := range []*int{&q.a, &q.b, &q.c}[:count] {
			v, e := p.parse(depth + 1)
			if e != nil {
				return 0, e
			}
			*where = v
		}
		if p.token() != ")" {
			return 0, fmt.Errorf("%w: %s 括號或數量", Invalid, q.op)
		}
		q.key = fmt.Sprintf("%s/%d/%d/%d/%d", q.op, q.n, q.a, q.b, q.c)
	} else if p.fields[s] {
		q.op = "ref"
		q.key = s
		p.p.Inputs[s] = true
	} else if v, ok := p.num(s); ok {
		q.op = "const"
		q.number = v
		q.key = "=" + strconv.FormatFloat(v, 'g', -1, 64)
	} else {
		return 0, fmt.Errorf("%w: 未定義 %q", Invalid, s)
	}
	if id, ok := p.p.intern[q.key]; ok {
		return id, nil
	}
	id := len(p.p.nodes)
	p.p.nodes = append(p.p.nodes, q)
	p.p.intern[q.key] = id
	return id, nil
}
func finite(x float64) bool { return !math.IsInf(x, 0) && !math.IsNaN(x) }

// Compile shares common subexpressions across rules and neighbouring settings.
// No registered field may expose an event label, a quote flag or execution data.
func Compile(rules []Rule, fields map[string]bool) (*Program, error) {
	if len(rules) == 0 {
		return nil, Invalid
	}
	c := &Program{intern: map[string]int{}, Inputs: map[string]bool{}}
	for _, z := range rules {
		if z.Horizon < 1 || z.Horizon > 1228 || len(z.Enter)+len(z.Leave) > 8192 {
			return nil, Invalid
		}
		var id [2]int
		used := map[string]bool{}
		for name, v := range z.Params {
			if fields[name] || !finite(v) || len(name) < 1 || len(name) > 32 {
				return nil, Invalid
			}
			if _, e := strconv.ParseFloat(name, 64); e == nil {
				return nil, Invalid
			}
		}
		for k, source := range []string{z.Enter, z.Leave} {
			p := parser{p: c, fields: fields, parts: tokens(source), params: z.Params, used: used}
			ref, e := p.parse(0)
			if e != nil {
				return nil, fmt.Errorf("%s: %w", z.ID, e)
			}
			if p.pos != len(p.parts) {
				return nil, fmt.Errorf("%s: %w 結尾", z.ID, Invalid)
			}
			id[k] = ref
		}
		for k := range z.Params {
			if !used[k] {
				return nil, fmt.Errorf("%s: %w 未使用 %s", z.ID, Invalid, k)
			}
		}
		c.ends = append(c.ends, endpoint{z.Enter, z.Leave, id[0], id[1], z.Horizon})
	}
	return c, nil
}
func (z Rule) Apply(c Change) (Rule, error) {
	r := z
	r.Params = map[string]float64{}
	r.Variants = nil
	for k, v := range z.Params {
		r.Params[k] = v
	}
	for k, v := range c.Set {
		if _, ok := r.Params[k]; !ok || !finite(v) {
			return Rule{}, Invalid
		}
		r.Params[k] = v
	}
	return r, nil
}

type Workspace struct {
	val   [][]float64
	arena []float64
	run   []int
}

func flag(q bool) float64 {
	if q {
		return 1
	}
	return 0
}

type Outputs struct {
	Enter, Leave []float64
	Horizon      int
}

func (c *Program) Signals(f PriceFrame, w *Workspace, visit func(int, Outputs)) error {
	m := len(f.Calendar)
	if m == 0 || m > 20000 {
		return Invalid
	}
	rows := len(c.nodes) - len(c.Inputs)
	if rows*m > 10<<20 {
		return Invalid
	}
	if cap(w.arena) < rows*m {
		w.arena = make([]float64, rows*m)
	}
	a := w.arena[:rows*m]
	if len(w.val) < len(c.nodes) {
		w.val = make([][]float64, len(c.nodes))
	}
	if len(w.run) < m {
		w.run = make([]int, m)
	}
	for j, t := range f.Calendar {
		w.run[j] = 1
		if j > 0 {
			if t <= f.Calendar[j-1] {
				return Invalid
			}
			if t == f.Calendar[j-1]+1 {
				w.run[j] += w.run[j-1]
			}
		}
	}
	val := w.val
	for j, q := range c.nodes {
		if q.op == "ref" {
			v := f.Price[q.key]
			if len(v) != m {
				return fmt.Errorf("%w 缺 %s", Invalid, q.key)
			}
			val[j] = v
			continue
		}
		var x, y, z []float64
		if q.a >= 0 {
			x = val[q.a]
		}
		if q.b >= 0 {
			y = val[q.b]
		}
		if q.c >= 0 {
			z = val[q.c]
		}
		dest := a[:m:m]
		a = a[m:]
		val[j] = dest
		if q.n > 0 {
			roll(dest, x, y, w.run, q.op, q.n)
		} else {
			calc(dest, x, y, z, w.run, q.op, q.number)
		}
	}
	for j, t := range c.ends {
		visit(j, Outputs{val[t.a], val[t.b], t.ttl})
	}
	return nil
}

var absent = math.NaN()

func calc(out, x, y, z []float64, run []int, op string, k float64) {
	if op == "const" {
		for j := range out {
			out[j] = k
		}
		return
	}
	for j, p := range x {
		q, r := 0., 0.
		if y != nil {
			q = y[j]
		}
		if z != nil {
			r = z[j]
		}
		v := absent
		if op == "if" {
			if !math.IsNaN(p) {
				if p != 0 {
					v = q
				} else {
					v = r
				}
			}
		} else if op == "all" || op == "and" {
			if p == 0 || q == 0 || op == "all" && r == 0 {
				v = 0
			} else if !math.IsNaN(p + q + r) {
				v = 1
			}
		} else if op == "any" || op == "or" {
			if p != 0 && !math.IsNaN(p) || q != 0 && !math.IsNaN(q) || r != 0 && !math.IsNaN(r) {
				v = 1
			} else if !math.IsNaN(p + q + r) {
				v = 0
			}
		} else if !math.IsNaN(p) && !math.IsNaN(q) {
			switch op {
			case "gt":
				v = flag(p > q)
			case "ge":
				v = flag(p >= q)
			case "lt":
				v = flag(p < q)
			case "le":
				v = flag(p <= q)
			case "eq":
				v = flag(p == q)
			case "not":
				v = flag(p == 0)
			case "cross", "under":
				if run[j] >= 2 && !math.IsNaN(x[j-1]+y[j-1]) {
					if op == "cross" {
						v = flag(p > q && x[j-1] <= y[j-1])
					} else {
						v = flag(p <= q && x[j-1] > y[j-1])
					}
				}
			case "add":
				v = p + q
			case "sub":
				v = p - q
			case "mul":
				v = p * q
			case "div":
				if q != 0 {
					v = p / q
				}
			case "abs":
				v = math.Abs(p)
			case "neg":
				v = -p
			case "max":
				v = max(p, q)
			case "min":
				v = min(p, q)
			case "log":
				if p > 0 {
					v = math.Log(p)
				}
			case "sqrt":
				if p >= 0 {
					v = math.Sqrt(p)
				}
			}
		}
		if math.IsInf(v, 0) {
			v = absent
		}
		out[j] = v
	}
}
