//go:build stage4capacity && amd64

package main

import (
	"cmp"
	"fmt"
	"math/bits"
	"runtime"
	"slices"
	"sync"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

type tileEngine4 struct {
	*native4
	tile    *syscall.Proc
	workers []tileWork4
}
type tileWork4 struct {
	scratch scratch4
	storage unsafe.Pointer
	goals   []mask4
}
type tileBatch4 struct {
	plans   []exitSchedule4
	in, out []mask4
	horizon []int
}

func (x tileBatch4) combine(w *tileWork4, index, k int, p *pricesFast4) {
	a, b := index/len(x.horizon), index%len(x.horizon)
	if x.plans != nil {
		x.plans[b].apply(&w.scratch, &p.present, &x.in[a])
	} else {
		w.scratch.combineMasks(&p.present, &x.in[a], &x.out[2*b+1], &x.out[2*b], x.horizon[b])
	}
	w.goals[k] = w.scratch.goal
}
func newTiles4(n *native4, count, batch int) *tileEngine4 {
	assert(count >= 1 && count <= 6 && batch > 0 && batch <= 8 && n.size%32 == 0, "tile bounds")
	t := &tileEngine4{native4: n, workers: make([]tileWork4, count)}
	var e error
	t.tile, e = n.dll.FindProc("tileRun4")
	must(e)
	for k := range t.workers {
		w := &t.workers[k]
		w.storage = aligned4(n.size * uintptr(batch))
		w.goals = make([]mask4, batch)
	}
	return t
}
func (n *tileEngine4) advance(w *tileWork4, p *pricesFast4, count int) {
	if n.prepared {
		assert(count == 1, "prepared single pair")
		n.simulate((*nativeBook4)(w.storage), p, &w.goals[0], 0, dates4, nil)
		return
	}
	assert(count > 0 && count <= len(w.goals) && len(p.sessions) == len(n.rows)*len(n.rows[0].Keys), "tile dimensions")
	rc, _, _ := n.tile.Call(uintptr(w.storage), uintptr(unsafe.Pointer(&p.sessions[0])),
		uintptr(unsafe.Pointer(&n.rows[0])), uintptr(unsafe.Pointer(&w.goals[0])),
		uintptr(unsafe.Pointer(&n.table[0])), uintptr(unsafe.Pointer(&n.terms)), uintptr(count), uintptr(len(n.rows)))
	assert(rc == 0, "native tile failed")
}
func (n *tileEngine4) positions(goal *mask4) (count uint32) {
	for d := range n.rows {
		for w, v := range goal[d] {
			count += uint32(bits.OnesCount64(v & n.rows[d].Valid[w]))
		}
	}
	return
}
func (n *tileEngine4) measure(p *pricesFast4, x tileBatch4, counts []uint32, batch int) time.Duration {
	start := time.Now()
	if n.prepared {
		x.plans = make([]exitSchedule4, len(x.horizon))
		for b, h := range x.horizon {
			x.plans[b].compile(&p.present, &x.out[2*b], &x.out[2*b+1], h)
		}
	}
	assert(len(x.in)*len(x.horizon) == len(counts) && len(x.out) == 2*len(x.horizon), "batch bounds")
	work := make(chan []int, len(n.workers))
	visits := make([]byte, len(counts))
	ids := interval4(0, len(counts))
	// Work estimates determine dispatch order only. Also execute empty
	// paths during measurement to include cash-book and setup costs.
	slices.SortStableFunc(ids, func(a, b int) int { return cmp.Compare(counts[b], counts[a]) })
	var wg sync.WaitGroup
	for worker := range n.workers {
		wg.Add(1)
		go func(w *tileWork4) {
			defer wg.Done()
			for group := range work {
				for pos, id := range group {
					x.combine(w, id, pos, p)
					assert(n.positions(&w.goals[pos]) == counts[id], "independent eligibility total")
				}
				n.advance(w, p, len(group))
				for _, id := range group {
					visits[id]++
				}
			}
		}(&n.workers[worker])
	}
	for len(ids) > 0 {
		k := min(batch, len(ids))
		work <- ids[:k]
		ids = ids[k:]
	}
	close(work)
	wg.Wait()
	for _, n := range visits {
		assert(n == 1, "tile visits")
	}
	return time.Since(start)
}
func (n *tileEngine4) checkTiles(p *pricesFast4, x tileBatch4) {
	w := &n.workers[0]
	book := (*nativeBook4)(aligned4(n.size))
	for _, size := range []int{8, 3, 1} {
		for i := range size {
			x.combine(w, (size+53*i)%(wide4*wide4), i, p)
		}
		n.advance(w, p, size)
		for i := range size {
			n.simulate(book, p, &w.goals[i], 0, dates4, nil)
			dst := (*nativeBook4)(unsafe.Add(w.storage, uintptr(i)*n.size))
			assert(*book == *dst, "tile order affected state")
		}
	}
}

func TestSpeed4PreparedOnce(t *testing.T) {
	defer protect()()
	p := openFast4()
	m := expandedPanel4(p)
	x := tileBatch4{nil, m[:wide4], m[wide4:], p.meta.Age[baseOut4:]}
	assert(runtime.NumCPU() >= 6, "six cores required for comparison")
	runtime.GOMAXPROCS(6)
	n := nativeVariant4(6)
	defer n.dll.Release()
	start := time.Now()
	n.bind(p, dates4)
	prep := time.Since(start)
	e := newTiles4(n, 6, 1)
	loads := make([]uint32, wide4*wide4)
	var total int64
	for id := range loads {
		w := &e.workers[0]
		x.combine(w, id, 0, p)
		loads[id] = e.positions(&w.goals[0])
		total += int64(loads[id])
	}
	assert(total == 82557464, "workload mismatch")
	runtime.GC()
	elapsed := e.measure(p, x, loads, 1)
	fmt.Printf("variant=6 tile=1 workers=6 pairs=%d positions=%d bind_s=%.6f seconds=%.6f\n", len(loads), total, prep.Seconds(), elapsed.Seconds())
}

func TestSpeed4Tiles(t *testing.T) {
	defer protect()()
	p := openFast4()
	masks := expandedPanel4(p)
	x := tileBatch4{nil, masks[:wide4], masks[wide4:], p.meta.Age[baseOut4:]}
	cores := min(runtime.NumCPU(), 6)
	runtime.GOMAXPROCS(cores)
	loads := make([]uint32, wide4*wide4)
	for _, v := range []int{2, 3} {
		runtime.GC()
		n := nativeVariant4(v)
		if v == 3 {
			mockLedger4(n)
		}
		n.bind(p, dates4)
		if v == 3 {
			var s scratch4
			for a := range wide4 {
				ix := wide4 + 2*((a*7+5)%wide4)
				s.combineMasks(&p.present, &masks[a], &masks[ix+1], &masks[ix], p.meta.Age[baseOut4+(ix-wide4)/2])
				n.verify(p, &s.goal)
			}
		}
		e := newTiles4(n, cores, 8)
		e.checkTiles(p, x)
		var total int64
		for id := range loads {
			w := &e.workers[0]
			x.combine(w, id, 0, p)
			loads[id] = e.positions(&w.goals[0])
			total += int64(loads[id])
		}
		assert(total == 82557464, "tile census")
		for _, size := range []int{1, 2, 4, 8} {
			elapsed := e.measure(p, x, loads, size)
			fmt.Printf("variant=%d tile=%d workers=%d pairs=%d differences=0 seconds=%.6f\n", v, size, cores, len(loads), elapsed.Seconds())
		}
		must(n.dll.Release())
	}
}
