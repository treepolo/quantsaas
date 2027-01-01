//go:build stage4capacity && amd64

package main

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math/bits"
	"os"
	"path/filepath"
	r "quantsaas/internal/saas/reversal"
	"sync"
	"sync/atomic"
	"testing"
)

// Distinct first-64-day projections cannot have shared descendants in
// a prefix tree. Charge one suffix per occupied bin, even if it contains
// many different prefixes. This never selects a candidate for trading.
func TestSpeed4Bound(t *testing.T) {
	defer protect()()
	a := timelines4()
	dir := artifact4("COUNTS")
	data, e := os.ReadFile(filepath.Join(dir, "stripes.json"))
	must(e)
	assert(r.Hash(data) == os.Getenv("QS_TIMING_STRIPES"), "census provenance")
	var parts []spanReport4
	must(json.Unmarshal(data, &parts))
	inputs := make([]strip4, entryCount4)
	jumps := make([][64]jump4, exitCount4)
	buf := make([]byte, a.spec.size*(clockWords4*8+2))
	v := make([]clock4, a.spec.size)
	for s := range 64 {
		j := (2*s + 1) * r.Stocks / 128
		a.read(j, buf, v)
		for i, k := range a.spec.entry {
			m := v[k[0]][0]
			if k[1] != 0 {
				m &= v[k[1]][0]
			}
			inputs[i][s] = m
		}
		for b, k := range a.spec.exit {
			q := &jumps[b][s]
			q.build(a.markets[j].Quote[0], a.markets[j].Ranked[0], v[k[1]][0], v[k[0]][0], a.spec.age[b])
			q.compare(inputs[(137*b+s)%entryCount4][s], a.markets[j].Quote[0], v[k[0]][0], a.spec.age[b])
		}
	}
	bins := make([]uint32, 1<<24)
	raw := make([]byte, 4*stripe4*exitCount4)
	covered := 0
	var total int64
	const discount = 65 * r.Stocks // remove first 64 decisions and final non-executed target
	for _, part := range parts {
		assert(part.Start == covered && part.End > part.Start && part.End <= entryCount4 && part.Cells == int64(part.End-part.Start)*exitCount4, "shape")
		b := raw[:part.Cells*4]
		f, e := os.Open(filepath.Join(dir, fmt.Sprintf("work-%06d.bin", part.Start)))
		must(e)
		_, e = f.ReadAt(b, 0)
		must(e)
		must(f.Close())
		assert(r.Hash(b) == part.Counts, "counts checksum")
		var wg sync.WaitGroup
		var counts [4]int64
		for k := range counts {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for i := part.Start + k; i < part.End; i += len(counts) {
					for j := range jumps {
						n := binary.LittleEndian.Uint32(b[((i-part.Start)*exitCount4+j)*4:])
						counts[k] += int64(n)
						if n <= discount {
							continue
						} // zero contribution to this bound
						h := uint64(1)
						for s, m := range inputs[i] {
							h = bits.RotateLeft64(h^jumps[j][s].path(m), 27) * 0x9e3779b97f4a7c15
						}
						cell := &bins[(h^(h>>31))&uint64(len(bins)-1)]
						for old := atomic.LoadUint32(cell); old < n-discount; old = atomic.LoadUint32(cell) {
							if atomic.CompareAndSwapUint32(cell, old, n-discount) {
								break
							}
						}
					}
				}
			}()
		}
		wg.Wait()
		subtotal := counts[0] + counts[1] + counts[2] + counts[3]
		assert(subtotal == part.Cost, "stripe sum")
		total += subtotal
		covered = part.End
	}
	assert(covered == entryCount4 && total == 30859790922357, "coverage")
	var lower int64
	var occupied int
	for _, n := range bins {
		lower += int64(n)
		if n > 0 {
			occupied++
		}
	}
	assert(lower > 0 && lower <= total, "bound")
	fmt.Printf("pairs=%d slots=%d bins=%d suffix_minimum=%d maximum_slot_reduction=%.3f authenticated=1\n", covered*exitCount4, total, occupied, lower, float64(total)/float64(lower))
}
