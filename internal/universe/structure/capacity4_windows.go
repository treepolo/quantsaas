//go:build stage4capacity

package structure

import "math"

// Capacity4Stats describes work, never the expression values or constants.
func (c *Program) Capacity4Stats() (map[string]int, int, int) {
	ops := map[string]int{}
	last := make([]int, len(c.nodes))
	for i, q := range c.nodes {
		ops[q.op]++
		last[i] = i
		for _, k := range [...]int{q.a, q.b, q.c} {
			if k >= 0 {
				last[k] = i
			}
		}
	}
	end := make([]int, len(c.nodes))
	for i, v := range last {
		if c.nodes[i].op != "ref" {
			end[v]++
		}
	}
	live, high := 0, 0
	for i, q := range c.nodes {
		if q.op != "ref" {
			live++
		}
		high = max(high, live)
		live -= end[i]
	}
	return ops, len(c.nodes), high
}

// Capacity4Plan replaces the all-nodes arena with live ranges. The caller
// consumes a terminal while its row is live. Never recycle an input in the
// middle of a rolling evaluation, even if this is its last consumer.
type Capacity4Plan struct {
	program           *Program
	slots, head, next []int
	width             int
}

func (c *Program) Capacity4Plan() *Capacity4Plan {
	p := &Capacity4Plan{program: c, slots: make([]int, len(c.nodes)), head: make([]int, len(c.nodes)), next: make([]int, len(c.ends))}
	for k, e := range c.ends {
		p.next[k] = p.head[e.a]
		p.head[e.a] = k + 1
	}
	last := make([]int, len(c.nodes))
	for j, q := range c.nodes {
		last[j] = j
		for _, i := range [...]int{q.a, q.b, q.c} {
			if i >= 0 {
				last[i] = j
			}
		}
	}
	var free []int
	for j, q := range c.nodes {
		if q.op == "ref" {
			p.slots[j] = -1
		} else if n := len(free); n > 0 {
			p.slots[j] = free[n-1]
			free = free[:n-1]
		} else {
			p.slots[j] = p.width
			p.width++
		}
		for _, i := range [...]int{q.a, q.b, q.c, j} {
			if i >= 0 && last[i] == j && p.slots[i] >= 0 {
				free = append(free, p.slots[i])
				last[i] = -1 // operands can repeat
			}
		}
	}
	return p
}

// Capacity4Stream evaluates exactly the entry expressions, in dependency
// order. A callback must not retain a reference to a scratch slice.
func (p *Capacity4Plan) Capacity4Stream(f PriceFrame, w *Workspace, maxDays int, visit func(int, []float64)) error {
	m := len(f.Calendar)
	if m == 0 || m > maxDays || maxDays > 20000 || p.width*maxDays > 10<<20 {
		return Invalid
	}
	if len(w.arena) < p.width*maxDays {
		w.arena = make([]float64, p.width*maxDays)
	}
	if len(w.val) < len(p.program.nodes) {
		w.val = make([][]float64, len(p.program.nodes))
	}
	if len(w.run) < maxDays {
		w.run = make([]int, maxDays)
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
	v := w.val
	for j, q := range p.program.nodes {
		slot := p.slots[j]
		if slot < 0 {
			v[j] = f.Price[q.key]
			if len(v[j]) != m {
				return Invalid
			}
		} else {
			o := w.arena[slot*maxDays:][:m:m]
			var x, y, z []float64
			if q.a >= 0 {
				x = v[q.a]
			}
			if q.b >= 0 {
				y = v[q.b]
			}
			if q.c >= 0 {
				z = v[q.c]
			}
			capacity4Eval(o, x, y, z, w.run[:m], q)
			v[j] = o
		}
		for k := p.head[j]; k != 0; k = p.next[k-1] {
			visit(k-1, v[j])
		}
	}
	return nil
}

// Dispatch once per row for the most frequent operators. Preserve missing
// values, including false AND missing, and the original order of addition.
func capacity4Eval(o, x, y, z []float64, run []int, q opcode) {
	n := q.n
	switch q.op {
	case "lag":
		for j := range min(n, len(o)) {
			o[j] = absent
		}
		if len(o) > n {
			copy(o[n:], x[:len(o)-n])
		}
	case "sum", "avg":
		seen := 0
		var sum float64
		for j, p := range x {
			if math.IsNaN(p) {
				sum, seen = 0, 0
			} else {
				if seen >= n {
					sum -= x[j-n]
				}
				sum += p
				seen++
			}
			if seen < n {
				o[j] = absent
			} else if q.op == "sum" {
				o[j] = sum
			} else {
				o[j] = sum / float64(n)
			}
		}
	case "and":
		for j, a := range x {
			b := y[j]
			if a == 0 || b == 0 {
				o[j] = 0
			} else if math.IsNaN(a + b) {
				o[j] = absent
			} else {
				o[j] = 1
			}
		}
	case "all":
		for j, a := range x {
			b, c := y[j], z[j]
			if a == 0 || b == 0 || c == 0 {
				o[j] = 0
			} else if math.IsNaN(a + b + c) {
				o[j] = absent
			} else {
				o[j] = 1
			}
		}
	case "gt", "lt":
		if q.op == "lt" {
			x, y = y, x
		}
		for j, a := range x {
			b := y[j]
			if math.IsNaN(a) || math.IsNaN(b) {
				o[j] = absent
			} else {
				o[j] = flag(a > b)
			}
		}
	case "ge", "le":
		if q.op == "le" {
			x, y = y, x
		}
		for j, a := range x {
			b := y[j]
			if math.IsNaN(a) || math.IsNaN(b) {
				o[j] = absent
			} else {
				o[j] = flag(a >= b)
			}
		}
	default:
		if n > 0 {
			roll(o, x, y, run, q.op, n)
		} else {
			calc(o, x, y, z, run, q.op, q.number)
		}
	}
}
