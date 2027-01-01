//go:build stage4capacity

package main

import (
	"fmt"
	"math"
	"math/bits"
	"runtime"
	"slices"
	"sort"
	"sync"
	"testing"
	"time"

	r "quantsaas/internal/saas/reversal"
	s "quantsaas/internal/saas/structures"
	v "quantsaas/internal/universe"
	u "quantsaas/internal/universe/structure"
)

const (
	dates4 = r.Days - r.Warm
	words4 = (r.Stocks + 63) / 64
)

type day4 [words4]uint64
type mask4 [dates4]day4
type rule4 struct {
	on, off, can mask4
	horizon      int
}
type panel4 struct {
	rules   []rule4
	present mask4
	order   [dates4][]uint16
}

func (m *mask4) add(d, j int)      { m[d][j/64] |= 1 << (j % 64) }
func (m *mask4) has(d, j int) bool { return m[d][j/64]&(1<<(j%64)) != 0 }

// A is the entry event. B provides the exit and maximum signal age. Never
// combine completed trade masks: they already depend on the original exit.
type scratch4 struct {
	expires, goal mask4
	when          [r.Stocks]int
}

func (z *scratch4) combine(p *panel4, i, j int) {
	a, b := &p.rules[i], &p.rules[j]
	z.combineMasks(&p.present, &a.on, &b.can, &b.off, b.horizon)
}
func (z *scratch4) combineMasks(present, on, can, off *mask4, horizon int) {
	clear(z.expires[:])
	var held, late day4
	for d := 0; d < dates4; d++ {
		expiry := d + horizon
		for w := 0; w < words4; w++ {
			quote := present[d][w]
			due := late[w] | z.expires[d][w]
			late[w] = due &^ quote
			buy := on[d][w] & can[d][w] &^ held[w]
			sell := held[w] & quote & (off[d][w] | due)
			// If the signal ended early, its old timer cannot close a later entry.
			for m := sell &^ due; m != 0; m &= m - 1 {
				k := bits.TrailingZeros64(m)
				if end := z.when[w*64+k]; end < dates4 {
					z.expires[end][w] &^= 1 << k
				}
			}
			for m := buy; m != 0; m &= m - 1 {
				z.when[w*64+bits.TrailingZeros64(m)] = expiry
			}
			if expiry < dates4 {
				z.expires[expiry][w] = buy
			}
			held[w] = held[w]&^sell | buy
			z.goal[d][w] = held[w] & quote
		}
	}
}

func TestCapacity4Small(t *testing.T) {
	defer protect()()
	p := &panel4{rules: make([]rule4, 2)}
	p.rules[1].horizon = 3
	days := []int{0, 1, 2, 3, 5, 6, 7, 8, 9, 11, 12}
	x := u.Outputs{Enter: []float64{1, 1, 1, 1, 1, 1, 1, 1, 0, 1, 1}, Leave: []float64{0, 1, 0, 0, 0, math.NaN(), 0, 0, 1, 0, 0}, Horizon: 3}
	ref := make([]u.Signal, len(days))
	u.Decisions(days, 0, x, ref)
	for k, d := range days {
		p.present.add(d, 64)
		if x.Enter[k] > 0 {
			p.rules[0].on.add(d, 64)
		}
		if x.Leave[k] > 0 {
			p.rules[1].off.add(d, 64)
		} else if !math.IsNaN(x.Leave[k]) {
			p.rules[1].can.add(d, 64)
		}
	}
	var z scratch4
	z.combine(p, 0, 1)
	for k, d := range days {
		assert(z.goal.has(d, 64) == ref[k].Want, "expiry or gap mismatch")
	}
	// Compare the actual cash path, including a volume-limited fill, locked sale
	// and corporate action, against the ordinary daily book on the same targets.
	plan := budget4(1)
	plan.Allocation.Score = "c"
	full, e := v.NewBook(plan, false)
	must(e)
	thin, e := v.NewCapacity4Ledger(plan)
	must(e)
	goals := map[string]float64{}
	for d := 1; d <= 7; d++ {
		row := v.Price{Symbol: "T", Market: "TW", Open: 10, High: 11, Low: 9, Close: 11, Volume: 10000000, Tradable: true, FX: 1}
		if d == 2 {
			row.Volume = 5000
		}
		if d == 3 {
			row.Split = 1.1
			row.Dividend = .5
		}
		if d >= 4 {
			row.Close = 9
		}
		if d == 5 {
			row.NoSell = true
		}
		f := v.Frame{Day: fmt.Sprintf("2013-03-%02d", d), Bars: []v.Price{row}}
		must(full.Step(f, 1))
		eq, e := thin.Day(f.Bars, goals)
		must(e)
		assert(math.Abs(eq-full.Result().Equity) < 1e-7, "fill check")
		if d < 4 {
			goals["T"] = 1
		}
	}
}

// Take one position per original batch before looking at any scores. This is
// just a workload sample. No probe outputs are reused as research evidence.
func signalPanel4(o *origin, l *s.Library, a *s.Article) *panel4 {
	var rules []u.Rule
	first := 0
	for _, block := range a.Lineage {
		n := block.Coverage.Rules
		page, e := l.Load(first + n/2)
		must(e)
		assert(page.Label == block.Round, "batch order")
		rules = append(rules, page.Item.Rule)
		first += n
	}
	assert(first == 860 && len(rules) == 32, "timing sample")
	return panelFor4(o, rules)
}

func panelFor4(o *origin, rules []u.Rule) *panel4 {
	program, e := u.Compile(rules, s.Fields())
	must(e)
	program.Inputs["rank20"] = true
	w := o.open(r.Stocks, program.Inputs)
	defer w.close()
	p := &panel4{rules: make([]rule4, len(rules))}
	ref := make([]mask4, len(rules))
	rank := make([]float32, dates4*r.Stocks)
	var wk u.Workspace
	sig := make([]u.Signal, r.Days)
	var calc time.Duration
	for j := 0; j < r.Stocks; j++ {
		if j%64 == 0 {
			w.block(j)
		}
		q := w.stock(j, true)
		for k := q.m.Start; k < len(q.b); k++ {
			d := q.frame.Calendar[k] - r.Warm
			p.present.add(d, j)
			rank[d*r.Stocks+j] = float32(q.frame.Price["rank20"][k])
		}
		before := time.Now()
		must(program.Signals(q.frame, &wk, func(i int, x u.Outputs) {
			rec := &p.rules[i]
			rec.horizon = x.Horizon
			if j%31 == 0 {
				u.Decisions(q.frame.Calendar, q.m.Start, x, sig[:len(q.b)])
			}
			for k := q.m.Start; k < len(q.b); k++ {
				d := q.frame.Calendar[k] - r.Warm
				if x.Enter[k] > 0 && !math.IsInf(x.Enter[k], 0) {
					rec.on.add(d, j)
				}
				if x.Leave[k] > 0 {
					rec.off.add(d, j)
				} else if x.Leave[k] <= 0 && !math.IsInf(x.Leave[k], 0) {
					rec.can.add(d, j)
				}
				if j%31 == 0 && sig[k].Want {
					ref[i].add(d, j)
				}
			}
		}))
		calc += time.Since(before)
	}
	var z scratch4
	var checked int
	for i := range rules {
		z.combine(p, i, i)
		for j := 0; j < r.Stocks; j += 31 {
			for d := 0; d < dates4; d++ {
				assert(z.goal.has(d, j) == ref[i].has(d, j), "signal path mismatch")
				checked++
			}
		}
	}
	start := time.Now()
	for d := range p.order {
		row := rank[d*r.Stocks : (d+1)*r.Stocks]
		ids := make([]uint16, 0, r.Stocks)
		for id, score := range row {
			if score > 0 {
				ids = append(ids, uint16(id))
			}
		}
		sort.Slice(ids, func(i, j int) bool {
			x, y := ids[i], ids[j]
			return row[x] > row[y] || row[x] == row[y] && x < y
		})
		p.order[d] = ids
	}
	fmt.Printf("sample=%d decisions_checked=%d signals_s=%.4f sort_s=%.4f\n", len(rules), checked, calc.Seconds(), time.Since(start).Seconds())
	return p
}

type bench4 struct {
	panel   *panel4
	symbols []string
	slot    map[string]int
	quotes  []quote4
}

func (b *bench4) run(z *scratch4, n int, weighted bool) int {
	// All outputs here are discarded. Only the number of ledger sessions and
	// timing are used. This is a cost model, not an alternate trading engine.
	ledger, e := v.NewCapacity4Ledger(budget4(n))
	must(e)
	goals := make(map[string]float64, 2*n)
	rows := make([]v.Price, 0, 2*n)
	keys := make([]string, 0, 2*n)
	selected := make([]uint16, 0, n)
	touched := 0
	for d := 0; d < dates4; d++ {
		keys = keys[:0]
		for id := range goals {
			keys = append(keys, id)
		}
		slices.Sort(keys)
		rows = rows[:0]
		for _, id := range keys {
			q := b.quotes[(d+r.Warm)*r.Stocks+b.slot[id]]
			if q.close > 0 {
				rows = append(rows, q.price(id))
			}
		}
		eq, e := ledger.Day(rows, goals)
		must(e)
		assert(eq > 0 && !math.IsInf(eq, 0), "account computation")
		selected = selected[:0]
		for _, j := range b.panel.order[d] {
			if z.goal.has(d, int(j)) {
				selected = append(selected, j)
				if len(selected) == n {
					break
				}
			}
		}
		count := len(selected)
		for k, j := range selected {
			weight := 1 / float64(count)
			if weighted {
				weight = 2 * float64(count-k) / float64(count*(count+1))
			}
			goals[b.symbols[j]] = weight
		}
		touched += len(rows)
	}
	return touched
}

func (b *bench4) measure(workers, n, passes int) {
	start := time.Now()
	jobs := len(b.panel.rules) * passes
	totals := make([]int, workers)
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			z := new(scratch4)
			for k := w; k < jobs; k += workers {
				a := k % 32
				j := (a + k/32*7) % 32
				z.combine(b.panel, a, j)
				if n > 0 {
					totals[w] += b.run(z, n, k%2 == 1)
				} else {
					for d := range z.goal {
						for _, word := range z.goal[d] {
							totals[w] += bits.OnesCount64(word)
						}
					}
				}
			}
		}()
	}
	wg.Wait()
	elapsed := time.Since(start)
	total := 0
	for _, nrows := range totals {
		total += nrows
	}
	assert(total > 0, "no timing work")
	fmt.Printf("workers=%d limit=%d trials=%d elapsed_s=%.5f wall_ms_per_trial=%.5f\n", workers, n, jobs, elapsed.Seconds(), elapsed.Seconds()*1e3/float64(jobs))
}

func TestCapacity4Pairs(t *testing.T) {
	defer protect()()
	start := time.Now()
	o, l, a := timedInput()
	p := signalPanel4(o, l, a)
	runtime.GC()
	fmt.Printf("prepare_s=%.4f\n", time.Since(start).Seconds())
	b := &bench4{panel: p, slot: map[string]int{}}
	for i, m := range o.idx.Members {
		b.symbols = append(b.symbols, m.Symbol)
		b.slot[m.Symbol] = i
	}
	b.measure(1, 0, 8)
	b.measure(4, 0, 32)
	runtime.GC()
	b.quotes = tape4(o, r.Stocks)
	for _, n := range []int{10, 50} {
		b.measure(1, n, 1)
		b.measure(4, n, 4)
	}
	b.measure(4, r.Stocks, 1)
}

// The same cross-section of entry and exit roles is timed at each width.
// This is a finite timing grid, never a job generator or a performance report.
func (b *bench4) cross(group, n int) {
	const jobs = 16 * 16
	queue := make(chan int, jobs)
	for k := 0; k < jobs; k++ {
		queue <- k
	}
	close(queue)
	var wg sync.WaitGroup
	var counts [4]int
	start := time.Now()
	for worker := range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			z := new(scratch4)
			for k := range queue {
				i, j := k/16, k%16
				z.combine(b.panel, group*16+i, group*16+j)
				b.run(z, n, (i+j)%2 != 0)
				counts[worker]++
			}
		}()
	}
	wg.Wait()
	elapsed := time.Since(start)
	assert(counts[0]+counts[1]+counts[2]+counts[3] == jobs, "incomplete measurement")
	fmt.Printf("group=%d workers=4 limit=%d trials=%d elapsed_s=%.5f wall_ms_per_trial=%.5f\n", group, n, jobs, elapsed.Seconds(), elapsed.Seconds()*1e3/jobs)
}
func TestCapacity4Breadth(t *testing.T) {
	defer protect()()
	o, l, a := timedInput()
	rules := count4(l, a)
	runtime.GC()
	p := panelFor4(o, rules)
	runtime.GC()
	b := &bench4{panel: p, slot: map[string]int{}}
	for i, m := range o.idx.Members {
		b.symbols = append(b.symbols, m.Symbol)
		b.slot[m.Symbol] = i
	}
	b.quotes = tape4(o, r.Stocks)
	for _, n := range []int{10, 50, r.Stocks} {
		for group := range 2 {
			b.cross(group, n)
		}
	}
}
