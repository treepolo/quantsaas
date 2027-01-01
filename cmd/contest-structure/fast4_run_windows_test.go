//go:build stage4capacity

package main

import (
	"fmt"
	"math/bits"
	"runtime"
	"sync"
	"testing"
	"time"

	r "quantsaas/internal/saas/reversal"
	f "quantsaas/internal/universe/twbatch"
)

type worker4 struct {
	calc     scratch4
	book     *f.Book
	orders   []f.Order
	rank     [r.Stocks][4]uint16
	sessions int64
}

func newWorker4() *worker4 {
	b, e := f.New(r.Stocks, terms4(), 1e6)
	must(e)
	return &worker4{book: b, orders: make([]f.Order, 0, r.Stocks)}
}

// Intersect the eligibility mask with today's available ranks without
// sorting or truncating the list of instruments separately for each account.
func (w *worker4) allocate(row *ranking4, goal *day4, legacy bool) {
	var mask day4
	n := 0
	for k := range mask {
		mask[k] = goal[k] & row.available[k]
		n += bits.OnesCount64(mask[k])
	}
	w.orders = w.book.Merge(w.orders, mask[:])
	if n == 0 {
		return
	}
	quality := 0.
	var selected [4]day4
	for k := range w.orders {
		id := w.orders[k].Index
		if mask[id/64]&(1<<(id%64)) != 0 {
			quality += row.strength[id]
			for method, pos := range row.position[id] {
				selected[method][pos/64] |= 1 << (pos % 64)
			}
		}
	}
	// These bits are positions in each pre-sorted list, not stock slots.
	// Ascending set bits give precisely the same order, including ties.
	for method, seq := range row.sequence {
		left := n
		for word, m := range &selected[method] {
			for ; m != 0; m &= m - 1 {
				id := seq[word*64+bits.TrailingZeros64(m)]
				w.rank[id][method] = uint16(left)
				left--
			}
		}
		assert(left == 0, "missing ranked security")
	}
	count := float64(n)
	exposures := [3]float64{min(1, count/20), quality / count, row.breadth}
	// Optional anchors to reproduce both of the previous timing fixtures.
	if legacy {
		exposures[0] = 1
	}
	den := float64(n * (n + 1))
	square := den * float64(2*n+1)
	for k := range w.orders {
		o := &w.orders[k]
		id := o.Index
		if mask[id/64]&(1<<(id%64)) == 0 {
			continue
		}
		for j, x := range w.rank[id] {
			rank := float64(x)
			eq, lin, pow := 1/count, 2*rank/den, 6*rank*rank/square
			for h, e := range exposures {
				at := j*9 + 3*h
				o.Weight[at], o.Weight[at+1], o.Weight[at+2] = e*eq, e*lin, e*pow
			}
		}
	}
}
func (w *worker4) run(p *pricesFast4, entry, can, off *mask4, age int, ref *reference4, legacy bool) {
	w.calc.combineMasks(&p.present, entry, can, off, age)
	w.book.Reset(1e6)
	w.orders = w.orders[:0]
	var before []f.Order
	for d := 0; d < dates4; d++ {
		if ref != nil {
			before = append(before[:0], w.orders...)
		}
		must(w.book.Step(p.sessions[d*r.Stocks:(d+1)*r.Stocks], w.orders))
		w.sessions += f.Lanes
		if ref != nil {
			ref.load(d, p.names)
			ref.model.check(d, p.names, ref.raw, before, w.book)
		}
		w.allocate(&p.rankings[d], &w.calc.goal[d], legacy)
		if ref != nil {
			checkWeights4(&p.rankings[d], &w.calc.goal[d], w.orders, legacy)
		}
	}
}

// Verify against the literal daily weight definitions and the independent
// generic execution function. Do not expose any return or account ranking.
func checkWeights4(row *ranking4, goal *day4, orders []f.Order, legacy bool) {
	byID := make(map[int]*f.Vector, len(orders))
	for k := range orders {
		byID[orders[k].Index] = &orders[k].Weight
	}
	n := 0
	quality := 0.
	for id, x := range row.strength {
		i := goal[id/64]&(1<<(id%64)) != 0 && x > 0
		if !i {
			if values := byID[id]; values != nil {
				assert(*values == (f.Vector{}), "stale target")
			}
			continue
		}
		assert(byID[id] != nil, "missing target")
		n++
		quality += x
	}
	if n == 0 {
		return
	}
	for method, seq := range row.sequence {
		k := 0
		for _, j := range seq {
			id := int(j)
			if goal[id/64]&(1<<(id%64)) == 0 {
				continue
			}
			weight := []float64{1 / float64(n), 2 * float64(n-k) / float64(n*(n+1)), float64(6*(n-k)*(n-k)) / float64(n*(n+1)*(2*n+1))}
			budget := []float64{min(1, float64(n)/20), quality / float64(n), row.breadth}
			if legacy {
				budget[0] = 1
			}
			for i, v := range budget {
				for z, w := range weight {
					assert(byID[id][9*method+i*3+z] == v*w, "weight differs")
				}
			}
			k++
		}
		assert(k == n, "rank coverage")
	}
}
func TestSpeed4Check(t *testing.T) {
	defer protect()()
	p := openFast4()
	slots := []int{}
	// Predefined pairs, covering all original exit roles in the mask load.
	for _, i := range p.meta.Probes {
		slots = append(slots, i)
	}
	slots = append(slots, interval4(baseIn4, wide4)...)
	slots = append(slots, interval4(allIn4, 2*allOut4)...)
	values := p.masks(slots)
	verify := referencePrices4()
	defer verify.close()
	w := newWorker4()
	traded := false
	runs := [...]struct {
		entry, exit int
		legacy      bool
	}{{0, 0, true}, {6, 12, false}, {11, 7, false}, {22, 20, true}, {28, 27, false}}
	for _, q := range runs {
		verify.model = newOracle4()
		exit := 32 + q.exit*2
		w.run(p, &values[q.entry], &values[exit+1], &values[exit], p.meta.Age[q.exit], verify, q.legacy)
		for _, n := range w.book.Trades {
			traded = traded || n > 0
		}
	}
	assert(traded, "no trading workload")
	fmt.Printf("real_pairs=%d lanes=%d exact_account_days=%d differences=0\n", len(runs), f.Lanes, len(runs)*dates4*f.Lanes)
}

type pair4 struct{ a, b int }

func (p *pricesFast4) dispatch(workers []*worker4, on, leave []mask4, exitStart int, legacy bool, seen []uint8) {
	assert(len(leave)%2 == 0 && len(on)*(len(leave)/2) == len(seen), "incorrect measurement grid")
	q := make(chan pair4, 64)
	var wg sync.WaitGroup
	for _, worker := range workers {
		worker.sessions = 0
		wg.Add(1)
		go func() {
			defer wg.Done()
			for item := range q {
				a, b := item.a, item.b
				worker.run(p, &on[a], &leave[2*b+1], &leave[2*b], p.meta.Age[exitStart+b], nil, legacy)
				seen[a*(len(leave)/2)+b]++
			}
		}()
	}
	for a := range on {
		for b := 0; b < len(leave)/2; b++ {
			q <- pair4{a, b}
		}
	}
	close(q)
	wg.Wait()
	var total int64
	for _, worker := range workers {
		total += worker.sessions
	}
	assert(total == int64(len(seen))*dates4*f.Lanes, "incomplete ledger sessions")
	for _, n := range seen {
		assert(n == 1, "duplicate or skipped pair")
	}
}
func workersFast4() []*worker4 {
	workers := make([]*worker4, 4)
	for i := range workers {
		workers[i] = newWorker4()
	}
	return workers
}
func TestSpeed4Probe(t *testing.T) {
	defer protect()()
	p := openFast4()
	slots := append([]int{}, p.meta.Probes[:]...)
	slots = append(slots, interval4(baseIn4, wide4+2*allOut4)...)
	vals := p.masks(slots)
	workers := workersFast4()
	runtime.GC()
	for g := 0; g < 2; g++ {
		start := time.Now()
		p.dispatch(workers, vals[g*16:g*16+16], vals[32+32*g:64+32*g], 16*g, false, make([]uint8, 256))
		fmt.Printf("group=%d pairs=256 accounts=%d seconds=%.6f\n", g, 256*f.Lanes, time.Since(start).Seconds())
	}
}
