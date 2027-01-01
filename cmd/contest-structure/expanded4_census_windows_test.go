//go:build stage4capacity && amd64

package main

import (
	"bufio"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"time"
	"unsafe"

	r "quantsaas/internal/saas/reversal"
)

// Two fixed-size scratch areas. While one stock is evaluated on three
// cores the decoder can prepare just the next one. The stock order and
// accumulation order are deterministic.
type pipeline4 struct {
	free   chan *intervalTask4
	buf    []byte
	clocks []clock4
}

func newPipeline4(q *interval4API, n int) *pipeline4 {
	w := &pipeline4{make(chan *intervalTask4, 2), make([]byte, n*(clockWords4*8+2)), make([]clock4, n)}
	for range 2 {
		w.free <- &intervalTask4{mem: aligned4(q.size)}
	}
	return w
}
func (w *pipeline4) stripe(q *interval4API, a *timeline4, start int, dst []intervalCount4) int64 {
	ready := make(chan *intervalTask4, 1)
	go func() {
		defer close(ready)
		for j := range r.Stocks {
			task := <-w.free
			a.read(j, w.buf, w.clocks)
			q.prepare(task, w.clocks, &a.markets[j], j, start, len(dst))
			ready <- task
		}
	}()
	clear(dst)
	var classes int64
	stocks := 0
	for task := range ready {
		assert(task.stock == stocks, "stock sequence")
		q.sum(task, dst)
		classes += int64(task.classes)
		stocks++
		w.free <- task
	}
	assert(stocks == r.Stocks, "stock sweep incomplete")
	return classes
}

// Store workload counts in identifier order, never use hashes for sharing.
// For the separate lower-bound audit, sort the witnesses in-place and
// merge the small number of sorted stripes with bounded read buffers.
type spanReport4 struct {
	Start, End                  int
	Cells, Cost, Empty, Classes int64
	Counts, Sorted              string
}

func stripePath4(start int, label string) string {
	return filepath.Join(logDir4(), fmt.Sprintf("%s-%06d.bin", label, start))
}
func stripeReport4(start int, x []intervalCount4, classes int64) spanReport4 {
	stats := spanReport4{Start: start, End: start + len(x), Classes: classes}
	file, e := os.OpenFile(stripePath4(start, "work"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	must(e)
	hash := sha256.New()
	out := bufio.NewWriterSize(io.MultiWriter(hash, file), 256*1024)
	all := unsafe.Slice((*uint64)(unsafe.Pointer(&x[0])), len(x)*exitCount4)
	var row [exitCount4]uint64
	var buf [exitCount4 * 4]byte
	for i := range x {
		for k, n := range x[i].Total {
			assert(n <= r.Stocks*dates4, "excess positions")
			if n == 0 {
				assert(x[i].Check[k] == 0, "empty path fingerprint")
				stats.Empty++
			}
			stats.Cells++
			stats.Cost += int64(n)
			row[k] = uint64(n)<<32 | uint64(x[i].Check[k])
			binary.LittleEndian.PutUint32(buf[4*k:], n)
		}
		_, e = out.Write(buf[:])
		must(e)
		copy(all[i*exitCount4:], row[:])
	}
	must(out.Flush())
	must(file.Sync())
	must(file.Close())
	stats.Counts = fmt.Sprintf("%x", hash.Sum(nil))
	slices.Sort(all)
	b := unsafe.Slice((*byte)(unsafe.Pointer(&all[0])), len(all)*8)
	stats.Sorted = r.Hash(b)
	writeNew(stripePath4(start, "sorted"), b)
	writeNew(stripePath4(start, "summary"), jsonBytes(stats))
	return stats
}

type sortedReader4 struct {
	r     *bufio.Reader
	left  int
	value uint64
}

func (v *sortedReader4) next() {
	if v.left == 0 {
		v.value = ^uint64(0)
		return
	}
	b, e := v.r.Peek(8)
	must(e)
	n := binary.LittleEndian.Uint64(b)
	assert(n >= v.value, "unsorted path file")
	v.value = n
	_, e = v.r.Discard(8)
	must(e)
	v.left--
}

func mergeReport4(reports []spanReport4) {
	readers := make([]sortedReader4, len(reports))
	var checks []func()
	var total, empty, cost, classes int64
	n := 0
	for i, part := range reports {
		assert(part.Start == n && part.Cells == int64(part.End-part.Start)*exitCount4, "stripe sequence")
		n = part.End
		total += part.Cells
		cost += part.Cost
		empty += part.Empty
		classes += part.Classes
		f, e := os.Open(stripePath4(part.Start, "sorted"))
		must(e)
		st, e := f.Stat()
		must(e)
		assert(st.Size() == part.Cells*8, "stripe length")
		h := sha256.New()
		readers[i] = sortedReader4{r: bufio.NewReaderSize(io.TeeReader(f, h), 256*1024), left: int(part.Cells)}
		readers[i].next()
		checks = append(checks, func() {
			must(f.Close())
			assert(fmt.Sprintf("%x", h.Sum(nil)) == part.Sorted, "different witness file")
		})
	}
	assert(n == entryCount4 && total == entryCount4*exitCount4, "interval coverage")
	var checked, weight, distinct, uniqueCost int64
	var median, p95, p99, peak uint64
	last := ^uint64(0)
	for {
		v := ^uint64(0)
		at := -1
		for i := range readers {
			if readers[i].value < v {
				v, at = readers[i].value, i
			}
		}
		if at < 0 {
			break
		}
		if v != last {
			last = v
			distinct++
			uniqueCost += int64(v >> 32)
		}
		weight += int64(v >> 32)
		checked++
		switch checked {
		case total / 2:
			median = v >> 32
		case total * 95 / 100:
			p95 = v >> 32
		case total * 99 / 100:
			p99 = v >> 32
		}
		peak = v >> 32
		readers[at].next()
	}
	for _, check := range checks {
		check()
	}
	assert(checked == total && weight == cost, "independent count")
	fmt.Printf("pairs=%d stocks=%d days=%d histories=%d classes_by_stock_and_stripe=%d empty=%d eligible=%d workload_days=%d\n",
		total, r.Stocks, dates4, total*r.Stocks, classes, empty, cost, total*dates4)
	fmt.Printf("distinct_at_least=%d distinct_work_at_least=%d p50=%d p95=%d p99=%d peak=%d\n", distinct, uniqueCost, median, p95, p99, peak)
}
func TestSpeed4Census(t *testing.T) {
	defer protect()()
	start := time.Now()
	a := timelines4()
	q := openIntervals4(a.spec)
	defer q.dll.Release()
	ref := a.controls(q)
	runtime.GC()
	pipe := newPipeline4(q, a.spec.size)
	data := make([]intervalCount4, stripe4)
	prep := time.Since(start)
	var reports []spanReport4
	var duration time.Duration
	var probes int
	for off := 0; off < entryCount4; off += stripe4 {
		rows := data[:min(stripe4, entryCount4-off)]
		t0 := time.Now()
		classes := pipe.stripe(q, a, off, rows)
		duration += time.Since(t0)
		for i, tests := range ref {
			j := (2*i+1)*entryCount4/32 - off
			if j >= 0 && j < len(rows) {
				for k, want := range tests {
					s := (2*k + 1) * exitCount4 / 32
					assert(rows[j].Total[s] == want[0] && rows[j].Check[s] == want[1], "reference probe differs")
					probes++
				}
			}
		}
		reports = append(reports, stripeReport4(off, rows, classes))
	}
	assert(probes == wide4*wide4, "incomplete daily controls")
	mergeReport4(reports)
	b := jsonBytes(reports)
	writeNew(filepath.Join(logDir4(), "stripes.json"), b)
	fmt.Printf("verified_probes=%d different=0 stripes=%d sha=%s prep_s=%.3f sweep_s=%.3f total_s=%.3f\n", probes, len(reports), r.Hash(b), prep.Seconds(), duration.Seconds(), time.Since(start).Seconds())
}
