//go:build stage4capacity

package main

import (
	"encoding/binary"
	"fmt"
	"math"
	"math/bits"
	"math/rand/v2"
	"runtime"
	"sort"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	r "quantsaas/internal/saas/reversal"
	s "quantsaas/internal/saas/structures"
	u "quantsaas/internal/universe/structure"
)

// Compute a lower bound on distinct eligibility paths, not a return or
// a throughput projection. A difference anywhere in a prefix persists
// in the full path. A match here is NEVER used to merge or drop anything.
const (
	entryCount4 = 139287
	exitCount4  = 968
)

type strip4 [64]uint64 // stock slot -> first 64 trading days
type shortExit4 struct {
	can, off strip4
	age      int
}
type shortMarket4 struct {
	frames           [64]u.PriceFrame
	quote, available strip4
}

func prefixMarket4(o *origin, meta input4) *shortMarket4 {
	w := o.open(r.Stocks, s.Fields())
	defer w.close()
	w.block(0)
	m := new(shortMarket4)
	raw := tile4("tape", 0, tileCells4*wordsPerSlot4, meta.Prices[0])
	for j := range m.frames {
		x := w.stock(j, true)
		stop := sort.SearchInts(x.frame.Calendar, r.Warm+64)
		f := &m.frames[j]
		f.Calendar = append([]int(nil), x.frame.Calendar[:stop]...)
		f.Price = make(map[string][]float64)
		for key, v := range x.frame.Price {
			f.Price[key] = append([]float64(nil), v[:stop]...)
		}
		for k, d := range f.Calendar {
			if d < r.Warm {
				continue
			}
			m.quote[j] |= 1 << (d - r.Warm)
			if f.Price["rank20"][k] > 0 {
				m.available[j] |= 1 << (d - r.Warm)
			}
		}
		for d := range 64 {
			q, stats := raw4(raw, d*64+j)
			assert((q.close > 0) == (m.quote[j]&(1<<d) != 0) && (stats[0] > 0) == (m.available[j]&(1<<d) != 0), "prefix market mismatch")
		}
	}
	return m
}

// Only 48 expressions are live at once, even for the full sequence grid.
type stripCompiler4 struct {
	market    *shortMarket4
	enter     []strip4
	exit      []shortExit4
	rules     []u.Rule
	indexes   []int
	workspace [4]u.Workspace
}

func (c *stripCompiler4) add(z u.Rule, in bool, id int) {
	if !in {
		z.Enter = z.Leave
		c.exit[id].age = z.Horizon
		id += entryCount4
	}
	c.indexes = append(c.indexes, id)
	c.rules = append(c.rules, u.Rule{Enter: literal(z), Leave: "0", Horizon: 1})
	if len(c.rules) == 48 {
		c.flush()
	}
}
func (c *stripCompiler4) flush() {
	if len(c.rules) == 0 {
		return
	}
	program, e := u.Compile(c.rules, s.Fields())
	must(e)
	var wg sync.WaitGroup
	for k := range c.workspace {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := k; j < 64; j += len(c.workspace) {
				f := &c.market.frames[j]
				if c.market.quote[j] == 0 {
					continue
				}
				start := sort.SearchInts(f.Calendar, r.Warm)
				must(program.Signals(*f, &c.workspace[k], func(a int, v u.Outputs) {
					idx := c.indexes[a]
					var hi, lo uint64
					for h := start; h < len(v.Enter); h++ {
						value := v.Enter[h]
						d := f.Calendar[h] - r.Warm
						if value > 0 && (idx >= entryCount4 || !math.IsInf(value, 0)) {
							hi |= 1 << d
						}
						if idx >= entryCount4 && value <= 0 && !math.IsInf(value, 0) {
							lo |= 1 << d
						}
					}
					if idx < entryCount4 {
						c.enter[idx][j] = hi
					} else {
						ex := &c.exit[idx-entryCount4]
						ex.off[j], ex.can[j] = hi, lo
					}
				}))
			}
		}()
	}
	wg.Wait()
	c.rules = c.rules[:0]
	c.indexes = c.indexes[:0]
}

func prefixRoles4(o *origin, l *s.Library, a *s.Article, meta input4) ([]strip4, []shortExit4, strip4, strip4) {
	c := stripCompiler4{market: prefixMarket4(o, meta), enter: make([]strip4, entryCount4), exit: make([]shortExit4, exitCount4)}
	visitRoles4(l, a, c.add)
	c.flush()
	block := tile4("input", 0, (allIn4+2*allOut4)*dates4, meta.Signals[0])
	check := func(slot int, v *strip4) {
		for d := range 64 {
			mask := binary.LittleEndian.Uint64(block[(slot*dates4+d)*8:])
			for j, x := range v {
				assert((mask>>j)&1 == (x>>d)&1, "different prefix signal")
			}
		}
	}
	for i := range allIn4 {
		slot := i
		if i >= baseIn4 {
			slot = (2*(i-baseIn4) + 1) * entryCount4 / 32
		}
		check(i, &c.enter[slot])
	}
	for i := range allOut4 {
		slot := i
		if i >= baseOut4 {
			slot = (2*(i-baseOut4) + 1) * exitCount4 / 32
		}
		z := &c.exit[slot]
		assert(z.age == meta.Age[i], "different prefix horizon")
		check(allIn4+2*i, &z.off)
		check(allIn4+2*i+1, &z.can)
	}
	return c.enter, c.exit, c.market.quote, c.market.available
}

// Jump directly to the first available entry after the exit. Expiry is
// measured in market days; the exit still waits for a quote. No re-entry on
// the exit bar. Each 64-day word starts flat at the training boundary.
type jump4 struct {
	buy, available uint64
	interval       [64]uint64
}

func (q *jump4) build(quote, avail, can, off uint64, age int) {
	assert(age > 0, "missing horizon")
	q.buy, q.available = can, avail
	const all = ^uint64(0)
	for m := can; m != 0; m &= m - 1 {
		k := bits.TrailingZeros64(m)
		exits := quote & ((off & (all << (k + 1))) | (all << (k + age)))
		end := bits.TrailingZeros64(exits)
		q.interval[k] = (all << k) &^ (all << end)
	}
}
func (q *jump4) path(entry uint64) uint64 {
	var result uint64
	for m := entry & q.buy; m != 0; {
		hold := q.interval[bits.TrailingZeros64(m)]
		result |= hold
		m &= ^(hold | (hold << 1))
	}
	return result & q.available
}
func (q *jump4) compare(entry, quoted, off uint64, age int) {
	var x, y [64]float64
	var days [64]int
	var sig [64]u.Signal
	n := 0
	for m := quoted; m != 0; m &= m - 1 {
		k := bits.TrailingZeros64(m)
		days[n] = k
		if entry&(1<<k) != 0 {
			x[n] = 1
		}
		if off&(1<<k) != 0 {
			y[n] = 1
		} else if q.buy&(1<<k) == 0 {
			y[n] = math.NaN()
		}
		n++
	}
	u.Decisions(days[:n], 0, u.Outputs{Enter: x[:n], Leave: y[:n], Horizon: age}, sig[:n])
	var want uint64
	for k := range n {
		if sig[k].Want {
			want |= 1 << days[k]
		}
	}
	assert(q.path(entry) == (want&q.available), "jump disagrees with Decisions")
}

func checkJumps4() {
	rng := rand.New(rand.NewPCG(53, 79))
	var v jump4
	for _, age := range []int{1, 2, 3, 5, 31, 32, 63, 64, 65, 1228} {
		for n := range 512 {
			on, off, quote, avail, valid := rng.Uint64(), rng.Uint64(), rng.Uint64(), rng.Uint64(), rng.Uint64()
			if n%2 == 0 {
				quote = ^uint64(0)
			}
			if n%3 == 0 {
				off = 0
			}
			if n%5 == 0 {
				on = ^uint64(0)
			}
			v.build(quote, avail&quote, quote&valid&^off, off&quote, age)
			v.compare(on, quote, off&quote, age)
		}
	}
}

// One bit per occupied bin. Two different bins prove two different paths.
// Collisions can only make the bound more conservative. This is not a cache.
func distinctPrefix4(entries []strip4, exits []shortExit4, quoted, available strip4) int {
	bins := make([]uint64, 1<<23)
	var wg sync.WaitGroup
	var visits [4]int
	for k := range visits {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var jump [64]jump4
			for b := k; b < len(exits); b += len(visits) {
				v := &exits[b]
				for j := range jump {
					jump[j].build(quoted[j], available[j], v.can[j], v.off[j], v.age)
					jump[j].compare(entries[(b*137+j)%len(entries)][j], quoted[j], v.off[j], v.age)
				}
				for a := range entries {
					h := uint64(1)
					for j, on := range &entries[a] {
						h = bits.RotateLeft64(h^jump[j].path(on), 27) * 0x9e3779b97f4a7c15
					}
					h ^= h >> 31
					atom := &bins[(h>>6)&uint64(len(bins)-1)]
					atomic.OrUint64(atom, 1<<(h%64))
				}
				visits[k] += len(entries)
			}
		}()
	}
	wg.Wait()
	n := 0
	for _, x := range visits {
		n += x
	}
	assert(n == len(entries)*len(exits), "prefix coverage")
	occupied := 0
	for _, m := range bins {
		occupied += bits.OnesCount64(m)
	}
	return occupied
}

func TestSpeed4Prefix(t *testing.T) {
	defer protect()()
	start := time.Now()
	o, l, a := timedInput()
	in, out, quote, avail := prefixRoles4(o, l, a, loadMeta4(o, l))
	runtime.GC()
	t0 := time.Now()
	bound := distinctPrefix4(in, out, quote, avail)
	fmt.Printf("prefix_days=64 slots=64 entries=%d exits=%d decisions_checked=%d cells=%d distinct_at_least=%d compare_s=%.3f total_s=%.3f\n",
		len(in), len(out), len(out)*64, len(in)*len(out), bound, time.Since(t0).Seconds(), time.Since(start).Seconds())
}
