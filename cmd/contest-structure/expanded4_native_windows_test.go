//go:build stage4capacity && amd64

package main

import (
	"fmt"
	"math"
	"math/rand/v2"
	"path/filepath"
	"runtime"
	"slices"
	"sync"
	"syscall"
	"testing"
	"time"
	"unsafe"

	r "quantsaas/internal/saas/reversal"
	f "quantsaas/internal/universe/twbatch"
)

// A plain numeric ABI. Only the locally built, test-only binary is loaded.
// Each call is synchronous, with no pointer retained in the native helper.
type packedValues4 [28]float64
type nativeBook4 struct {
	Cash, Equity, Fees packedValues4
	Trades             [28]int64
	Units              [r.Stocks]packedValues4
	Held               day4
	Last               [r.Stocks]float64
}
type nativeKey4 struct {
	Strength float64
	Position [4]uint16
}
type nativeRank4 struct {
	Valid   day4
	Breadth float64
	Keys    [r.Stocks]nativeKey4
}
type sessionPlan4 struct {
	actions day4
	inverse [r.Stocks]float64
}
type native4 struct {
	prepared bool
	plans    []sessionPlan4
	dll      *syscall.DLL
	run      *syscall.Proc
	size     uintptr
	rows     []nativeRank4
	table    [][2]float64
	terms    f.Terms
}

func lane4(i int) int {
	m, h, k := i/9, i/3%3, i%3
	if k == 0 {
		return h
	}
	return 4 + h*8 + (k-1)*4 + m
}

func aligned4(bytes uintptr) unsafe.Pointer {
	b := make([]byte, bytes+31)
	start := unsafe.Pointer(&b[0])
	return unsafe.Add(start, -uintptr(start)&31)
}
func nativeOpen4() *native4 {
	return nativeVariant4(0)
}
func nativeVariant4(v int) *native4 {
	file := "ledger.dll"
	if v != 0 {
		file = fmt.Sprintf("ledger%d.dll", v)
	}
	path, e := filepath.Abs(filepath.Join(logDir4(), file))
	must(e)
	lib, e := syscall.LoadDLL(path)
	must(e)
	size, e := lib.FindProc("workSize4")
	must(e)
	n, _, _ := size.Call(unsafe.Sizeof(nativeBook4{}), unsafe.Sizeof(nativeRank4{}), unsafe.Sizeof(f.Session{}), unsafe.Sizeof(f.Terms{}))
	assert(n >= unsafe.Sizeof(nativeBook4{}) && n < 2<<20, "native ABI")
	name := "run4"
	if v == 6 {
		name = "preparedRun4"
	}
	run, e := lib.FindProc(name)
	must(e)
	q := &native4{dll: lib, run: run, size: n, terms: terms4(), table: make([][2]float64, r.Stocks*(r.Stocks+1)/2)}
	for count := 1; count <= r.Stocks; count++ {
		den := float64(count * (count + 1))
		square := den * float64(2*count+1)
		for k := 1; k <= count; k++ {
			q.table[count*(count-1)/2+k-1] = [2]float64{2 * float64(k) / den, 6 * float64(k) * float64(k) / square}
		}
	}
	q.prepared = v == 6
	return q
}

func (n *native4) bind(p *pricesFast4, days int) {
	assert(days > 0 && days <= dates4 && len(p.sessions) == days*r.Stocks, "session dimensions")
	n.rows = make([]nativeRank4, days)
	if n.prepared {
		n.plans = make([]sessionPlan4, days)
	}
	for d := range days {
		row := &p.rankings[d]
		t := &n.rows[d]
		t.Valid = row.available
		t.Breadth = row.breadth
		var unique [4]day4
		for j, v := range row.strength {
			s := &p.sessions[d*r.Stocks+j]
			assert(s.Open >= 0 && s.Close >= 0 && s.Capacity >= 0 && s.Split >= 0 && s.Dividend >= 0 &&
				s.BuyPrice >= 0 && s.SellPrice >= 0 && !math.IsInf(s.Open+s.Close+s.Capacity+s.Split+s.Dividend+s.BuyPrice+s.SellPrice, 0), "nonfinite price input")
			assert(s.Close > 0 || *s == (f.Session{}), "inconsistent quote")
			if n.prepared && s.Open > 0 {
				n.plans[d].inverse[j] = 1 / s.Open
				if s.Split > 0 && s.Split != 1 || s.Dividend != 0 {
					n.plans[d].actions[j/64] |= 1 << (j % 64)
				}
			}
			assert((v > 0) == (t.Valid[j/64]&(1<<(j%64)) != 0), "rank mask")
			if v > 0 {
				assert(v <= 1 && s.Close > 0, "invalid ranking source")
				t.Keys[j] = nativeKey4{v, row.position[j]}
				for i, a := range row.position[j] {
					assert(int(a) < len(row.sequence[i]) && row.sequence[i][a] == uint16(j) && unique[i][a/64]&(1<<(a%64)) == 0, "invalid inverse ranking")
					unique[i][a/64] |= 1 << (a % 64)
				}
			}
		}
	}
}

func (n *native4) simulate(b *nativeBook4, p *pricesFast4, goal *mask4, from, to int, weights *[r.Stocks]packedValues4) {
	assert(from >= 0 && from < to && to <= len(n.rows) && to*r.Stocks <= len(p.sessions), "ledger range")
	var status uintptr
	if n.prepared {
		status, _, _ = n.run.Call(uintptr(unsafe.Pointer(b)), uintptr(unsafe.Pointer(&p.sessions[0])),
			uintptr(unsafe.Pointer(&n.rows[0])), uintptr(unsafe.Pointer(goal)), uintptr(unsafe.Pointer(&n.table[0])),
			uintptr(unsafe.Pointer(&n.terms)), uintptr(from), uintptr(to), uintptr(unsafe.Pointer(weights)),
			uintptr(unsafe.Pointer(&n.plans[0])), unsafe.Sizeof(sessionPlan4{}))
	} else {
		status, _, _ = n.run.Call(uintptr(unsafe.Pointer(b)), uintptr(unsafe.Pointer(&p.sessions[0])),
			uintptr(unsafe.Pointer(&n.rows[0])), uintptr(unsafe.Pointer(goal)), uintptr(unsafe.Pointer(&n.table[0])),
			uintptr(unsafe.Pointer(&n.terms)), uintptr(from), uintptr(to), uintptr(unsafe.Pointer(weights)))
	}
	if status != 0 {
		panic(fmt.Sprintf("native ledger check=%d first=%d end=%d", status, from, to))
	}
}

func (n *native4) verify(p *pricesFast4, goal *mask4, inspect ...func(*nativeBook4)) int64 {
	w := newWorker4()
	explain := (*nativeBook4)(aligned4(n.size))
	fast := (*nativeBook4)(aligned4(n.size))
	var targets *[r.Stocks]packedValues4
	targets = (*[r.Stocks]packedValues4)(aligned4(unsafe.Sizeof(*targets)))
	var count int64
	for d := range n.rows {
		n.simulate(explain, p, goal, d, d+1, targets)
		n.simulate(fast, p, goal, d, d+1, nil)
		for k := range w.orders {
			id := w.orders[k].Index
			for i, q := range w.orders[k].Weight {
				if q != targets[id][lane4(i)] {
					panic(fmt.Sprintf("weight day %d lane %d", d, i))
				}
			}
		}
		must(w.book.Step(p.sessions[d*r.Stocks:(d+1)*r.Stocks], w.orders))
		for _, x := range []*nativeBook4{fast, explain} {
			assert(slices.Equal(w.book.Held(), x.Held[:]), "held symbols")
			for i := range f.Lanes {
				k := lane4(i)
				if x.Cash[k] != w.book.Cash[i] || x.Equity[k] != w.book.Equity[i] || x.Fees[k] != w.book.Fees[i] || x.Trades[k] != w.book.Trades[i] {
					panic(fmt.Sprintf("balances day %d lane %d cash=%t equity=%t fees=%t trades=%t", d, i,
						x.Cash[k] != w.book.Cash[i], x.Equity[k] != w.book.Equity[i], x.Fees[k] != w.book.Fees[i], x.Trades[k] != w.book.Trades[i]))
				}
			}
			for j := range w.orders {
				id := w.orders[j].Index
				u := w.book.Units(id)
				for i, q := range u {
					if x.Units[id][lane4(i)] != q {
						panic(fmt.Sprintf("units day %d lane %d", d, i))
					}
				}
			}
		}
		count += int64(len(w.orders)) * f.Lanes
		w.allocate(&p.rankings[d], &goal[d], false)
	}
	// The one-call path also exercises reset and the actual timer boundary.
	n.simulate(fast, p, goal, 0, len(n.rows), nil)
	assert(*explain == *fast, "non-equivalent reset or uninterrupted path")
	for _, fn := range inspect {
		fn(fast)
	}
	return count
}

func TestSpeed4Events(t *testing.T) {
	defer protect()()
	n := nativeVariant4(4)
	defer n.dll.Release()
	activity, e := n.dll.FindProc("activity4")
	must(e)
	mock, _ := mockLedger4(n)
	n.rows = nil
	runtime.GC()
	p := openFast4()
	masks := expandedPanel4(p)
	n.bind(p, dates4)
	var s scratch4
	var visits, fills uint64
	for a := range wide4 {
		b := (a*7 + 5) % wide4
		k := wide4 + 2*b
		s.combineMasks(&p.present, &masks[a], &masks[k+1], &masks[k], p.meta.Age[baseOut4+b])
		n.verify(p, &s.goal, func(book *nativeBook4) {
			var stats [2]uint64
			activity.Call(uintptr(unsafe.Pointer(book)), uintptr(unsafe.Pointer(&stats)))
			var actual uint64
			for _, v := range book.Trades {
				actual += uint64(v)
			}
			assert(actual == stats[1] && actual <= stats[0], "settlement coverage")
			visits += stats[0]
			fills += stats[1]
		})
	}
	assert(visits > 0 && fills > 0, "empty activity")
	fmt.Printf("mock_days=%d real_account_days=%d visits=%d fills=%d event_fraction=%.6f differences=0\n", mock, wide4*dates4*f.Lanes, visits, fills, float64(fills)/float64(visits))
}

func mockLedger4(n *native4) (int, int64) {
	const days = 96
	g := rand.New(rand.NewPCG(232, 467))
	p := &pricesFast4{sessions: make([]f.Session, days*r.Stocks)}
	var goal mask4
	terms := terms4()
	var last [r.Stocks]float64
	for d := range days {
		row := &p.rankings[d]
		row.strength = make([]float64, r.Stocks)
		row.position = make([][4]uint16, r.Stocks)
		row.breadth = g.Float64()
		if d%11 == 0 {
			row.breadth = 0
		}
		threshold := [...]int{0, 1, 19, 20, 21, 63, 64, 65, 154, 851, 1707, 1707}[d%12]
		for j := range r.Stocks {
			if d%12 != 11 && g.IntN(31) == 0 {
				continue
			}
			base := last[j]
			if base == 0 {
				base = 2 + 2000*g.Float64()
			}
			lo, hi := base*.9, base*1.1
			open, close := base*(.97+.06*g.Float64()), base*(.97+.06*g.Float64())
			cap, split, div := 1e5, 0., 0.
			buy, sell := false, false
			switch g.IntN(23) {
			case 0:
				cap = 0
			case 1:
				cap = 3
			case 2:
				open, close, buy = hi, hi, true
			case 3:
				open, close, sell = lo, lo, true
			case 4:
				open = lo
			case 5:
				open = hi
			case 6:
				split, div = 1.05, .31
			case 7:
				div = .7
			case 8:
				split = .6
			}
			last[j] = close
			p.sessions[d*r.Stocks+j] = terms.Prepare(open, close, hi, lo, split, div, cap, buy, sell)
			row.available[j/64] |= 1 << (j % 64)
			row.strength[j] = float64(1+g.IntN(20)) / 20
			if j < threshold {
				goal.add(d, j)
			}
			for k := range row.sequence {
				row.sequence[k] = append(row.sequence[k], uint16(j))
			}
		}
		for k, seq := range row.sequence {
			g.Shuffle(len(seq), func(i, j int) { seq[i], seq[j] = seq[j], seq[i] })
			for pos, j := range seq {
				row.position[j][k] = uint16(pos)
			}
		}
	}
	n.bind(p, days)
	return days, n.verify(p, &goal)
}

func expandedPanel4(p *pricesFast4) []mask4 {
	return p.masks(append(interval4(baseIn4, wide4), interval4(allIn4+baseOut4*2, wide4*2)...))
}
func TestSpeed4NativeCheck(t *testing.T) {
	defer protect()()
	checkNative4(nativeOpen4())
}
func TestSpeed4Prepared(t *testing.T) {
	defer protect()()
	checkNative4(nativeVariant4(6))
}
func checkNative4(n *native4) {
	defer n.dll.Release()
	synthetic, cells := mockLedger4(n)
	n.rows = nil
	runtime.GC()
	p := openFast4()
	x := expandedPanel4(p)
	n.bind(p, dates4)
	var scratch scratch4
	for a := range wide4 {
		b := (7*a + 5) % wide4
		ix := wide4 + 2*b
		scratch.combineMasks(&p.present, &x[a], &x[ix+1], &x[ix], p.meta.Age[baseOut4+b])
		cells += n.verify(p, &scratch.goal)
	}
	fmt.Printf("mock_days=%d pairs=%d real_account_days=%d weights_and_units=%d lanes=%d differences=0\n", synthetic, wide4, wide4*dates4*f.Lanes, cells, f.Lanes)
}

type nativeWorker4 struct {
	scratch scratch4
	book    *nativeBook4
}

func (n *native4) dispatch(p *pricesFast4, workers []*nativeWorker4, x []mask4) int {
	var plans []exitSchedule4
	if n.prepared {
		plans = make([]exitSchedule4, wide4)
		for b := range plans {
			k := wide4 + 2*b
			plans[b].compile(&p.present, &x[k], &x[k+1], p.meta.Age[baseOut4+b])
		}
	}
	work := make(chan pair4, 32)
	var wg sync.WaitGroup
	var seen [wide4 * wide4]byte
	for _, w := range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for pair := range work {
				a, b := pair.a, pair.b
				ix := wide4 + 2*b
				if n.prepared {
					plans[b].apply(&w.scratch, &p.present, &x[a])
				} else {
					w.scratch.combineMasks(&p.present, &x[a], &x[ix+1], &x[ix], p.meta.Age[baseOut4+b])
				}
				n.simulate(w.book, p, &w.scratch.goal, 0, dates4, nil)
				seen[a*wide4+b]++
			}
		}()
	}
	for a := range wide4 {
		for b := range wide4 {
			work <- pair4{a, b}
		}
	}
	close(work)
	wg.Wait()
	for _, v := range seen {
		assert(v == 1, "native pair coverage")
	}
	return len(seen)
}
func TestSpeed4Native(t *testing.T) {
	defer protect()()
	p := openFast4()
	x := expandedPanel4(p)
	start := time.Now()
	n := nativeOpen4()
	defer n.dll.Release()
	n.bind(p, dates4)
	workers := make([]*nativeWorker4, 4)
	for i := range workers {
		workers[i] = &nativeWorker4{book: (*nativeBook4)(aligned4(n.size))}
	}
	runtime.GC()
	prep := time.Since(start)
	start = time.Now()
	pairs := n.dispatch(p, workers, x)
	fmt.Printf("group=1 pairs=%d accounts=%d account_days=%d native_prep_s=%.6f seconds=%.6f\n", pairs, pairs*f.Lanes, pairs*f.Lanes*dates4, prep.Seconds(), time.Since(start).Seconds())
}

// The dense and guarded-reciprocal paths each have to agree with the
// original account on all fields before they may be timed. Same 16x16
// fixture, tested with the old worker count and the local core count.
func TestSpeed4Tune(t *testing.T) {
	defer protect()()
	p := openFast4()
	masks := expandedPanel4(p)
	for _, v := range []int{1, 2} {
		runtime.GC()
		n := nativeVariant4(v)
		mock, cells := mockLedger4(n)
		n.bind(p, dates4)
		var s scratch4
		for a := range wide4 {
			b := (a*7 + 5) % wide4
			k := wide4 + 2*b
			s.combineMasks(&p.present, &masks[a], &masks[k+1], &masks[k], p.meta.Age[baseOut4+b])
			cells += n.verify(p, &s.goal)
		}
		fmt.Printf("variant=%d mock_days=%d checked=%d positions=%d different=0\n", v, mock, wide4*dates4*f.Lanes, cells)
		cores := min(runtime.NumCPU(), 6)
		workers := make([]*nativeWorker4, cores)
		for k := range workers {
			workers[k] = &nativeWorker4{book: (*nativeBook4)(aligned4(n.size))}
		}
		runtime.GC()
		for _, count := range slices.Compact([]int{min(4, cores), cores}) {
			start := time.Now()
			pairs := n.dispatch(p, workers[:count], masks)
			fmt.Printf("variant=%d workers=%d pairs=%d accounts=%d seconds=%.6f\n", v, count, pairs, pairs*f.Lanes, time.Since(start).Seconds())
		}
		must(n.dll.Release())
	}
}
