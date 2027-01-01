//go:build stage4capacity

package main

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"math/bits"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"

	r "quantsaas/internal/saas/reversal"
	s "quantsaas/internal/saas/structures"
	u "quantsaas/internal/universe/structure"
)

const (
	gridHash4     = "22c884790ad91dcd84ab47d614a64f318708f718ac35fe88ed185c653a56bb40"
	clockWords4   = (dates4 + 63) / 64
	firstSignals4 = 6
)

func artifact4(env string) string {
	id := os.Getenv("QS_TIMING_" + env)
	assert(s.Code.MatchString(id), "invalid measurement input")
	return filepath.Join(".cache", "fast4", id)
}

func loadGrid4(m input4) *gridSpec4 {
	b, e := os.ReadFile(filepath.Join(artifact4("GRID"), "grid.json"))
	must(e)
	assert(r.Hash(b) == gridHash4, "different expansion or training source")
	var spec gridSpec4
	must(json.Unmarshal(b, &spec))
	spec.check(m)
	return &spec
}

type clock4 [clockWords4]uint64
type flagSlot4 struct{ positive, nonzero, can int }
type roleSlots4 struct {
	fields      []flagSlot4
	size        int
	entry, exit [][2]int
	age         []int
}

// Zero always means an absent bitset. It is never confused with the
// permission to re-enter, which requires a real, finite nonpositive value.
func (g *gridSpec4) slots() *roleSlots4 {
	p := &roleSlots4{fields: make([]flagSlot4, len(g.Expressions)), size: 1}
	intern := func(j *int) int {
		if *j == 0 {
			*j = p.size
			p.size++
		}
		return *j
	}
	for _, v := range g.Entry {
		var pair [2]int
		if v[1] < 0 {
			pair[0] = intern(&p.fields[v[0]].positive)
		} else {
			pair[0] = intern(&p.fields[v[0]].nonzero)
			pair[1] = intern(&p.fields[v[1]].nonzero)
		}
		p.entry = append(p.entry, pair)
	}
	for _, v := range g.Exit {
		f := &p.fields[v[0]]
		p.exit = append(p.exit, [2]int{intern(&f.positive), intern(&f.can)})
		p.age = append(p.age, v[1])
	}
	assert(p.size < 65536, "signal dictionary overflow")
	return p
}

type signalBuffer4 struct {
	space u.Workspace
	v     []clock4
	dict  map[clock4]uint16
	data  []byte
}

func (p *roleSlots4) compute(program *u.Capacity4Plan, w *signalBuffer4, x *stock) {
	if len(w.v) == 0 {
		w.v = make([]clock4, p.size)
		w.dict = make(map[clock4]uint16, p.size)
		w.data = make([]byte, 0, p.size*(clockWords4*8+2))
	}
	clear(w.v)
	seen := 0
	must(program.Capacity4Stream(x.frame, &w.space, r.Days, func(i int, val []float64) {
		seen++
		s := p.fields[i]
		if s.positive > 0 {
			a := &w.v[s.positive]
			for j := x.m.Start; j < len(val); j++ {
				if val[j] > 0 && !math.IsInf(val[j], 0) {
					d := x.frame.Calendar[j] - r.Warm
					a[d/64] |= 1 << (d % 64)
				}
			}
		}
		if s.nonzero > 0 {
			a := &w.v[s.nonzero]
			for j := x.m.Start; j < len(val); j++ {
				if val[j] != 0 && !math.IsNaN(val[j]) {
					d := x.frame.Calendar[j] - r.Warm
					a[d/64] |= 1 << (d % 64)
				}
			}
		}
		if s.can > 0 {
			a := &w.v[s.can]
			for j := x.m.Start; j < len(val); j++ {
				if val[j] <= 0 && !math.IsInf(val[j], 0) {
					d := x.frame.Calendar[j] - r.Warm
					a[d/64] |= 1 << (d % 64)
				}
			}
		}
	}))
	assert(seen == len(p.fields), "missing signal expression")
}

func (p *roleSlots4) on(v []clock4, id int) clock4 {
	key := p.entry[id]
	z := v[key[0]]
	if key[1] != 0 {
		y := &v[key[1]]
		for i := range z {
			z[i] &= y[i]
		}
	}
	return z
}

// Encode complete bitsets, not digests. Equal rows share storage only
// after a comparison of every bit, and every role retains its index.
func (w *signalBuffer4) pack() []byte {
	clear(w.dict)
	b := w.data[:len(w.v)*2]
	for i := range w.v {
		k, found := w.dict[w.v[i]]
		if !found {
			k = uint16(len(w.dict))
			w.dict[w.v[i]] = k
			for _, m := range w.v[i] {
				b = binary.LittleEndian.AppendUint64(b, m)
			}
		}
		binary.LittleEndian.PutUint16(b[2*i:], k)
	}
	return b
}

func unpack4(b []byte, v []clock4) {
	const size = clockWords4 * 8
	assert(len(b) > 2*len(v) && (len(b)-2*len(v))%size == 0, "bad packed signals")
	d := b[len(v)*2:]
	for i := range v {
		k := int(binary.LittleEndian.Uint16(b[2*i:]))
		a := d[k*size:][:size]
		for w := range v[i] {
			v[i][w] = binary.LittleEndian.Uint64(a[8*w:])
		}
	}
	assert(v[0] == (clock4{}), "reserved slot")
}

func (p *roleSlots4) compare(v []clock4, id int, src []byte, m *input4) {
	check := func(a clock4, slot int) {
		b := src[slot*dates4*8:][:dates4*8]
		for d := range dates4 {
			assert((a[d/64]>>(d%64))&1 == (binary.LittleEndian.Uint64(b[d*8:])>>(id%64))&1, "training signal mismatch")
		}
	}
	for k := range allIn4 {
		j := k
		if k >= baseIn4 {
			j = (2*(k-baseIn4) + 1) * entryCount4 / 32
		}
		check(p.on(v, j), k)
	}
	for k := range allOut4 {
		j := k
		if k >= baseOut4 {
			j = (2*(k-baseOut4) + 1) * exitCount4 / 32
		}
		assert(m.Age[k] == p.age[j], "mismatched horizon")
		for f, idx := range p.exit[j] {
			check(v[idx], allIn4+2*k+f)
		}
	}
}

// Independent, unmodified interpreter. Check every output decision on
// one complete history in addition to the prior tiles for all histories.
func (p *roleSlots4) oracle(g *gridSpec4, x *stock, v []clock4) int64 {
	var space u.Workspace
	var checks int64
	rules := make([]u.Rule, 0, 48)
	for j := 0; j < len(p.fields); j += 48 {
		rules = rules[:0]
		for _, exp := range g.Expressions[j:min(j+48, len(p.fields))] {
			rules = append(rules, u.Rule{Enter: exp, Leave: "0", Horizon: 1})
		}
		c, e := u.Compile(rules, s.Fields())
		must(e)
		must(c.Signals(x.frame, &space, func(i int, q u.Outputs) {
			f := p.fields[j+i]
			for k := x.m.Start; k < len(q.Enter); k++ {
				d := x.frame.Calendar[k] - r.Warm
				a := q.Enter[k]
				test := func(slot int, b bool) {
					if slot > 0 {
						assert((v[slot][d/64]&(1<<(d%64)) != 0) == b, "stream decision differs")
						checks++
					}
				}
				test(f.positive, a > 0 && !math.IsInf(a, 0))
				test(f.nonzero, a != 0 && !math.IsNaN(a))
				test(f.can, a <= 0 && !math.IsInf(a, 0))
			}
		}))
	}
	return checks
}

type burden4 struct {
	Quoted                                  int
	On, Allowed, Cooccur, MinSlots, Checked int64
	Bytes                                   int
	Hash                                    string
}
type census4 struct {
	Grid, Source string
	Width        int
	Rows         [r.Stocks]burden4
}

func (p *roleSlots4) count(v []clock4, id int, prices []byte) (s burden4) {
	var yes, can [dates4]int
	acc := func(a *clock4, dst *[dates4]int) {
		for i, m := range a {
			for ; m != 0; m &= m - 1 {
				dst[i*64+bits.TrailingZeros64(m)]++
			}
		}
	}
	for i := range p.entry {
		a := p.on(v, i)
		acc(&a, &yes)
	}
	for _, z := range p.exit {
		acc(&v[z[1]], &can)
	}
	// If On & Can at t, the signal was active at t-1 or becomes active at t.
	// Only count adjacent ranked dates whose following executions have
	// positive capacity. Choose disjoint pairs to avoid double counting.
	var ready, exec [dates4]bool
	for d := range dates4 {
		raw, h := raw4(prices, d*64+id%64)
		if raw.close != 0 {
			s.Quoted++
		}
		ready[d] = h[0] > 0
		exec[d] = raw.open > 0 && raw.volume >= 10
		s.On += int64(yes[d])
		s.Allowed += int64(can[d])
		s.Cooccur += int64(yes[d]) * int64(can[d])
	}
	var prior int64
	for d := 1; d+1 < dates4; d++ {
		claim := int64(0)
		if ready[d-1] && ready[d] && exec[d] && exec[d+1] {
			claim = int64(yes[d]) * int64(can[d])
		}
		prior, s.MinSlots = s.MinSlots, max(s.MinSlots, prior+claim)
	}
	return s
}

func clockPath4(dir string, j int) string { return filepath.Join(dir, fmt.Sprintf("rows-%04d.bin", j)) }
func clockDir4(j int) string {
	if j < firstSignals4 {
		return artifact4("CACHE")
	}
	return logDir4()
}

func signalRun4(limit int) {
	defer protect()()
	start := time.Now()
	o, l, _ := timedInput()
	m := loadMeta4(o, l)
	g := loadGrid4(m)
	p := g.slots()
	c := g.compile()
	plan := c.Capacity4Plan()
	w := o.open(r.Stocks, c.Inputs)
	defer w.close()
	var out census4
	out.Grid = gridHash4
	out.Source = g.Source
	out.Width = p.size
	first := 0
	if limit == r.Stocks {
		b, e := os.ReadFile(filepath.Join(artifact4("CACHE"), "census.json"))
		must(e)
		must(json.Unmarshal(b, &out))
		assert(out.Grid == gridHash4 && out.Source == g.Source && out.Width == p.size, "incompatible signal check")
		first = firstSignals4
		for j := range first {
			b, e := os.ReadFile(clockPath4(clockDir4(j), j))
			must(e)
			assert(r.Hash(b) == out.Rows[j].Hash, "changed signal proof")
		}
	}
	runtime.GC()
	prep := time.Since(start)
	var workers [3]signalBuffer4
	for k := 0; k*64 < limit; k++ {
		w.block(k * 64)
		old := tile4("input", k, (allIn4+2*allOut4)*dates4, m.Signals[k])
		raw := tile4("tape", k, tileCells4*wordsPerSlot4, m.Prices[k])
		var wg sync.WaitGroup
		var view sync.Mutex // Shared file view caches one decoded source page.
		for z := range workers {
			wg.Add(1)
			go func() {
				defer wg.Done()
				worker := &workers[z]
				for j := max(first, k*64) + z; j < min(limit, (k+1)*64); j += len(workers) {
					view.Lock()
					x := w.stock(j, true)
					view.Unlock()
					p.compute(plan, worker, &x)
					p.compare(worker.v, j, old, &m)
					b := p.count(worker.v, j, raw)
					assert(b.Quoted == x.m.Count-x.m.Start, "unexpected price coverage")
					data := worker.pack()
					if j == 0 {
						reload := make([]clock4, p.size)
						unpack4(data, reload)
						for i := range reload {
							assert(reload[i] == worker.v[i], "signal codec changed bits")
						}
						b.Checked = p.oracle(g, &x, reload)
					}
					b.Hash = r.Hash(data)
					b.Bytes = len(data)
					writeNew(clockPath4(logDir4(), j), data)
					out.Rows[j] = b
				}
			}()
		}
		wg.Wait()
		// This local receipt is complete only for this stripe. A later
		// interruption must not invalidate already verified source rows.
		if limit == r.Stocks {
			writeNew(filepath.Join(logDir4(), fmt.Sprintf("block-%02d.json", k)), jsonBytes(out.Rows[k*64:min(limit, (k+1)*64)]))
		}
	}
	var sum burden4
	for j := range limit {
		q := out.Rows[j]
		assert(q.Hash != "" && q.Bytes > 0, "stock not covered")
		sum.Quoted += q.Quoted
		sum.On += q.On
		sum.Allowed += q.Allowed
		sum.Cooccur += q.Cooccur
		sum.MinSlots += q.MinSlots
		sum.Checked += q.Checked
		sum.Bytes += q.Bytes
	}
	assert(sum.Checked > 0 && (limit != r.Stocks || sum.Quoted == r.Quoted), "unexpected dates")
	census := jsonBytes(out)
	writeNew(filepath.Join(logDir4(), "census.json"), census)
	fmt.Printf("stocks=%d new=%d days=%d quotes=%d entries=%d exits=%d slots=%d oracle=%d tile_checks=%d different=0\n", limit, limit-first, dates4, sum.Quoted, len(p.entry), len(p.exit), p.size, sum.Checked, int64(limit)*dates4*(allIn4+2*allOut4))
	fmt.Printf("on=%d allowed=%d simultaneous=%d active_min=%d weighted_min=%d bytes=%d census=%s\n", sum.On, sum.Allowed, sum.Cooccur, sum.MinSlots, sum.MinSlots*36, sum.Bytes, r.Hash(census))
	fmt.Printf("prep_s=%.3f process_s=%.3f total_s=%.3f\n", prep.Seconds(), (time.Since(start) - prep).Seconds(), time.Since(start).Seconds())
}
func TestSpeed4SignalCheck(t *testing.T) { signalRun4(firstSignals4) }
func TestSpeed4Signals(t *testing.T)     { signalRun4(r.Stocks) }
