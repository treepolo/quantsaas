//go:build stage4capacity

package main

import (
	"fmt"
	"math/bits"
	"runtime"
	"slices"
	"sync"
	"testing"
	"time"

	r "quantsaas/internal/saas/reversal"
	f "quantsaas/internal/universe/twbatch"
)

// Count required ledger operations in the same 16 x 16 expansion workload.
// No count is used to retain or reject candidates. No P&L leaves the book.
type workStats4 struct {
	sessions, cells, eligible, nonempty, equal, shared, active int64
	build, alloc, fill                                         time.Duration
}

func TestSpeed4Work(t *testing.T) {
	defer protect()()
	p := openFast4()
	ids := append(interval4(baseIn4, wide4), interval4(allIn4+baseOut4*2, wide4*2)...)
	x := p.masks(ids)
	workers := workersFast4()
	runtime.GC()
	var total [4]workStats4
	var days [wide4][wide4 * dates4]uint16
	var wg sync.WaitGroup
	first := time.Now()
	for k, w := range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s := &total[k]
			for a := k; a < wide4; a += len(workers) {
				var prior [wide4]mask4
				for b := range wide4 {
					q := wide4 + b*2
					t0 := time.Now()
					w.calc.combineMasks(&p.present, &x[a], &x[q+1], &x[q], p.meta.Age[baseOut4+b])
					w.book.Reset(1e6)
					w.orders = w.orders[:0]
					s.build += time.Since(t0)
					var diverged uint16
					for d := range dates4 {
						s.cells += int64(len(w.orders))
						t0 = time.Now()
						must(w.book.Step(p.sessions[d*r.Stocks:(d+1)*r.Stocks], w.orders))
						t1 := time.Now()
						w.allocate(&p.rankings[d], &w.calc.goal[d], false)
						s.fill += t1.Sub(t0)
						s.alloc += time.Since(t1)
						s.sessions++
						n := 0
						mask := &prior[b][d]
						for j, m := range w.calc.goal[d] {
							mask[j] = m & p.rankings[d].available[j]
							n += bits.OnesCount64(mask[j])
						}
						days[a][b*dates4+d] = uint16(n)
						s.eligible += int64(n)
						if n > 0 {
							s.nonempty++
						}
						if n <= 1 {
							s.equal++
						}
						shared, active := false, false
						for h := 0; h < b; h++ {
							if *mask == prior[h][d] {
								shared = true
								if diverged&(1<<h) == 0 {
									active = true
								}
							} else {
								diverged |= 1 << h
							}
						}
						if shared {
							s.shared++
						}
						if active {
							s.active++
						}
					}
				}
			}
		}()
	}
	wg.Wait()
	var sum workStats4
	var n []uint16
	for _, v := range total {
		sum.sessions += v.sessions
		sum.cells += v.cells
		sum.eligible += v.eligible
		sum.nonempty += v.nonempty
		sum.equal += v.equal
		sum.shared += v.shared
		sum.active += v.active
		sum.build += v.build
		sum.alloc += v.alloc
		sum.fill += v.fill
	}
	for i := range days {
		n = append(n, days[i][:]...)
	}
	slices.Sort(n)
	assert(sum.sessions == wide4*wide4*dates4 && len(n) == int(sum.sessions), "work accounting")
	fmt.Printf("kernel=%s sessions=%d accounts=%d cells=%d eligible=%d nonempty=%d up_to_one=%d day_reuse=%d prefix_reuse=%d p50=%d p95=%d p99=%d\n",
		f.Kernel, sum.sessions, wide4*wide4*f.Lanes, sum.cells, sum.eligible, sum.nonempty, sum.equal, sum.shared, sum.active, n[len(n)/2], n[len(n)*95/100], n[len(n)*99/100])
	fmt.Printf("wall_incl_diagnostics_s=%.3f thread_signal_s=%.3f thread_allocate_s=%.3f thread_book_s=%.3f\n", time.Since(first).Seconds(), sum.build.Seconds(), sum.alloc.Seconds(), sum.fill.Seconds())
}
