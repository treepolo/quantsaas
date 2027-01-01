//go:build stage4capacity && amd64

package main

import (
	"fmt"
	"runtime"
	"sync"
	"testing"
	"time"
	"unsafe"
)

// Both libraries are built from the same kernel. Only the latter counts
// ticks. Counters never cross thread boundaries until the worker returns.
func TestSpeed4Breakdown(t *testing.T) {
	defer protect()()
	p := openFast4()
	x := expandedPanel4(p)
	fast, prof := nativeVariant4(3), nativeVariant4(5)
	defer fast.dll.Release()
	defer prof.dll.Release()
	fast.bind(p, dates4)
	p.rankings = [dates4]ranking4{}
	prof.rows, prof.table = fast.rows, fast.table
	runtime.GC()
	read, e := prof.dll.FindProc("profile4")
	must(e)
	type stats struct {
		ticks                    [9]uint64
		pairs                    int
		cross, plain, diagnostic time.Duration
	}
	var tasks [6]stats
	runtime.GOMAXPROCS(len(tasks))
	var wg sync.WaitGroup
	for i := range tasks {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r := &tasks[i]
			b := (*nativeBook4)(aligned4(fast.size))
			q := (*nativeBook4)(aligned4(prof.size))
			var s scratch4
			for idx := i; idx < wide4*wide4; idx += len(tasks) {
				a, c := idx/wide4, idx%wide4
				k := wide4 + c*2
				start := time.Now()
				s.combineMasks(&p.present, &x[a], &x[k+1], &x[k], p.meta.Age[baseOut4+c])
				r.cross += time.Since(start)
				for turn := range 2 {
					start = time.Now()
					if (turn+idx/len(tasks))%2 == 0 {
						fast.simulate(b, p, &s.goal, 0, dates4, nil)
						r.plain += time.Since(start)
					} else {
						prof.simulate(q, p, &s.goal, 0, dates4, nil)
						r.diagnostic += time.Since(start)
					}
				}
				assert(*q == *b, "instrumentation changed account")
				var tmp [9]uint64
				read.Call(uintptr(unsafe.Pointer(q)), uintptr(unsafe.Pointer(&tmp)))
				for j, v := range tmp {
					r.ticks[j] += v
				}
				r.pairs++
			}
		}()
	}
	wg.Wait()
	var total stats
	for _, r := range tasks {
		total.pairs += r.pairs
		total.cross += r.cross
		total.plain += r.plain
		total.diagnostic += r.diagnostic
		for j, v := range r.ticks {
			total.ticks[j] += v
		}
	}
	assert(total.pairs == wide4*wide4, "coverage")
	var sum uint64
	for _, v := range total.ticks[:7] {
		sum += v
	}
	fmt.Printf("pairs=%d terminal_differences=0 thread_seconds cross=%.4f plain=%.4f instrumented=%.4f\n", total.pairs, total.cross.Seconds(), total.plain.Seconds(), total.diagnostic.Seconds())
	for j, name := range []string{"rank", "actions", "nav", "weight_reserve_sale", "budget", "buy_hold", "close"} {
		fmt.Printf("%s=%.4f%%\n", name, 100*float64(total.ticks[j])/float64(sum))
	}
	fmt.Printf("nested_weight_estimate_pct=%.3f\n", 6400*(float64(total.ticks[7])-float64(total.ticks[8]))/float64(sum))
}
