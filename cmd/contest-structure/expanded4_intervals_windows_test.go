//go:build stage4capacity && amd64

package main

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"math/bits"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"testing"
	"unsafe"

	r "quantsaas/internal/saas/reversal"
	u "quantsaas/internal/universe/structure"
)

const stripe4 = 24576

type intervalCount4 struct{ Total, Check [exitCount4]uint32 }
type intervalMarket4 struct{ Quote, Ranked clock4 }
type interval4API struct {
	dll          *syscall.DLL
	size         uintptr
	build, sweep *syscall.Proc
	entries      [][2]uint16
	exits        [exitCount4][3]uint16
	tags         [dates4]uint16
}
type timeline4 struct {
	spec    *roleSlots4
	markets [r.Stocks]intervalMarket4
	meta    input4
	cache   census4
}

func timelines4() *timeline4 {
	o, l, _ := timedInput()
	a := &timeline4{meta: loadMeta4(o, l)}
	a.spec = loadGrid4(a.meta).slots()
	data, e := os.ReadFile(filepath.Join(artifact4("PANELS"), "census.json"))
	must(e)
	assert(r.Hash(data) == os.Getenv("QS_TIMING_CENSUS"), "signal verification digest")
	must(json.Unmarshal(data, &a.cache))
	assert(a.cache.Grid == gridHash4 && a.cache.Source == os.Getenv("QS_TIMING_HASH") && a.cache.Width == a.spec.size, "signal source")
	total := 0
	for w := range words4 {
		b := tile4("tape", w, tileCells4*wordsPerSlot4, a.meta.Prices[w])
		for j := w * 64; j < min(w*64+64, r.Stocks); j++ {
			m := &a.markets[j]
			n := 0
			for d := range dates4 {
				q, stats := raw4(b, d*64+j%64)
				if q.close > 0 {
					m.Quote[d/64] |= 1 << (d % 64)
					n++
				}
				if stats[0] > 0 {
					m.Ranked[d/64] |= 1 << (d % 64)
				}
			}
			assert(a.cache.Rows[j].Quoted == n, "missing signal history")
			total += n
		}
	}
	assert(total == r.Quoted, "price dates changed")
	return a
}
func (a *timeline4) read(j int, b []byte, v []clock4) {
	unpack4(a.packed(j, b), v)
}
func (a *timeline4) packed(j int, b []byte) []byte {
	dir := artifact4("PANELS")
	if j < firstSignals4 {
		dir = artifact4("CACHE")
	}
	f, e := os.Open(clockPath4(dir, j))
	must(e)
	stat, e := f.Stat()
	must(e)
	receipt := a.cache.Rows[j]
	assert(stat.Size() == int64(receipt.Bytes) && receipt.Bytes <= len(b), "unexpected panel length")
	b = b[:receipt.Bytes]
	_, e = io.ReadFull(f, b)
	must(e)
	must(f.Close())
	assert(r.Hash(b) == receipt.Hash, "panel changed")
	return b
}
func openIntervals4(p *roleSlots4) *interval4API {
	path, e := filepath.Abs(filepath.Join(logDir4(), "intervals.dll"))
	must(e)
	dll, e := syscall.LoadDLL(path)
	must(e)
	size, e := dll.FindProc("indexSize4")
	must(e)
	q := &interval4API{dll: dll}
	q.size, _, _ = size.Call(stripe4, unsafe.Sizeof(intervalCount4{}))
	assert(q.size > 0 && q.size < 16<<20, "interval ABI")
	q.build, e = dll.FindProc("prepareIndex4")
	must(e)
	q.sweep, e = dll.FindProc("sweep4")
	must(e)
	for _, x := range p.entry {
		q.entries = append(q.entries, [2]uint16{uint16(x[0]), uint16(x[1])})
	}
	for i, x := range p.exit {
		q.exits[i] = [3]uint16{uint16(x[0]), uint16(x[1]), uint16(p.age[i])}
	}
	for d := range q.tags {
		x := uint32(d+1) * 0x9e3779b1
		q.tags[d] = uint16((x ^ (x >> 16)) * 0x85ebca6b >> 16)
	}
	return q
}

type intervalTask4 struct {
	mem            unsafe.Pointer
	classes, stock int
}

func salt4(j int) uint32 { return uint32(j+1)*0x9e3779b1 | 1 }
func (q *interval4API) prepare(task *intervalTask4, v []clock4, market *intervalMarket4, j, start, n int) {
	assert(start >= 0 && n > 0 && n <= stripe4 && start+n <= len(q.entries), "interval stripe")
	count, _, _ := q.build.Call(uintptr(task.mem), uintptr(unsafe.Pointer(&v[0])), uintptr(len(v)),
		uintptr(unsafe.Pointer(&q.entries[start])), uintptr(n), uintptr(unsafe.Pointer(&q.exits)),
		uintptr(unsafe.Pointer(market)), uintptr(unsafe.Pointer(&q.tags)), uintptr(salt4(j)))
	assert(count > 0 && count <= uintptr(n), "invalid interval plan")
	task.classes, task.stock = int(count), j
}
func (q *interval4API) sum(task *intervalTask4, dst []intervalCount4) {
	var calls [3]int
	var wg sync.WaitGroup
	for k := range calls {
		wg.Add(1)
		go func() {
			defer wg.Done()
			count, _, _ := q.sweep.Call(uintptr(task.mem), uintptr(unsafe.Pointer(&dst[0])), uintptr(k), uintptr(len(calls)))
			calls[k] = int(count)
		}()
	}
	wg.Wait()
	assert(calls[0]+calls[1]+calls[2] == task.classes, "class coverage")
}

// Run the unchanged, quote-by-quote rule interpreter. The tag is only a
// witness to a difference. A collision never authorizes sharing a portfolio.
func (q *interval4API) check(a *timeline4, task *intervalTask4, j int, entries []int) int {
	p := a.spec
	v := make([]clock4, p.size)
	buf := make([]byte, p.size*(2+clockWords4*8))
	a.read(j, buf, v)
	orig := q.entries
	q.entries = nil
	for _, k := range entries {
		q.entries = append(q.entries, orig[k])
	}
	defer func() { q.entries = orig }()
	m := &a.markets[j]
	q.prepare(task, v, m, j, 0, len(entries))
	test := make([]intervalCount4, len(entries))
	q.sum(task, test)
	dates := make([]int, 0, dates4)
	for d := range dates4 {
		if m.Quote[d/64]&(1<<(d%64)) != 0 {
			dates = append(dates, d)
		}
	}
	sig := make([]u.Signal, len(dates))
	in := make([]float64, len(sig))
	out := make([]float64, len(sig))
	for e, z := range p.exit {
		for k, d := range dates {
			switch bit := uint64(1) << (d % 64); {
			case v[z[0]][d/64]&bit != 0:
				out[k] = 1
			case v[z[1]][d/64]&bit != 0:
				out[k] = 0
			default:
				out[k] = math.NaN()
			}
		}
		for i, idx := range entries {
			on := p.on(v, idx)
			for k, d := range dates {
				in[k] = float64((on[d/64] >> (d % 64)) & 1)
			}
			u.Decisions(dates, 0, u.Outputs{Enter: in, Leave: out, Horizon: p.age[e]}, sig)
			var total uint32
			var tag uint16
			for k, d := range dates {
				if sig[k].Want && m.Ranked[d/64]&(1<<(d%64)) != 0 {
					total++
					tag += q.tags[d]
				}
			}
			assert(total == test[i].Total[e] && uint32(tag)*salt4(j) == test[i].Check[e], "interval mismatch")
		}
	}
	return len(entries) * exitCount4
}
func TestSpeed4IntervalCheck(t *testing.T) {
	defer protect()()
	a := timelines4()
	q := openIntervals4(a.spec)
	defer q.dll.Release()
	task := intervalTask4{mem: aligned4(q.size)}
	entries := []int{0, 1, 0, regular4 - 1, regular4, entryCount4 - 1}
	for i := range wide4 {
		entries = append(entries, (2*i+1)*entryCount4/32)
	}
	tested := 0
	for _, j := range []int{0, firstSignals4, 66, 471, r.Stocks - 1} {
		tested += q.check(a, &task, j, entries)
	}
	fmt.Printf("stocks=5 histories=%d direct_exit_rules=%d different=0\n", tested, exitCount4)
}

// Independent daily comparison against every pair in the previous probe.
func (a *timeline4) controls(q *interval4API) (out [wide4][wide4][2]uint32) {
	var present, rank mask4
	for j, m := range a.markets {
		for d := range dates4 {
			if m.Quote[d/64]&(1<<(d%64)) != 0 {
				present.add(d, j)
			}
			if m.Ranked[d/64]&(1<<(d%64)) != 0 {
				rank.add(d, j)
			}
		}
	}
	ids := append(interval4(baseIn4, wide4), interval4(allIn4+baseOut4*2, wide4*2)...)
	x := make([]mask4, len(ids))
	for w := range words4 {
		b := tile4("input", w, (allIn4+2*allOut4)*dates4, a.meta.Signals[w])
		for k, id := range ids {
			for d := range dates4 {
				x[k][d][w] = binary.LittleEndian.Uint64(b[(id*dates4+d)*8:])
			}
		}
	}
	var scratch scratch4
	var sum uint64
	for i := range wide4 {
		for k := range wide4 {
			ix := wide4 + k*2
			scratch.combineMasks(&present, &x[i], &x[ix+1], &x[ix], a.meta.Age[baseOut4+k])
			var tags [r.Stocks]uint16
			for d := range dates4 {
				for w, m := range scratch.goal[d] {
					for v := m & rank[d][w]; v != 0; v &= v - 1 {
						tags[w*64+bits.TrailingZeros64(v)] += q.tags[d]
						out[i][k][0]++
					}
				}
			}
			for j, v := range tags {
				out[i][k][1] += uint32(v) * salt4(j)
			}
			sum += uint64(out[i][k][0])
		}
	}
	assert(sum == 82557464, "previous probe different")
	return out
}
