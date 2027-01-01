//go:build stage4capacity && amd64

package main

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	r "quantsaas/internal/saas/reversal"
	"testing"
	"time"
)

// Refine a partition after each complete stock calendar. A representative
// never changes. Every non-representative has matched its representative on
// every earlier stock as well as this one. Map keys hold the actual bits.
type aliasMap4 struct {
	Entries, Exits []int
}
type refinement4 struct {
	aliasMap4
	todoIn, todoOut []int
}

func aliases4() *refinement4 {
	return &refinement4{
		aliasMap4: aliasMap4{make([]int, entryCount4), make([]int, exitCount4)},
		todoIn:    interval4(1, entryCount4-1),
		todoOut:   interval4(1, exitCount4-1),
	}
}

func (x *refinement4) split(p *roleSlots4, v []clock4) {
	type inKey struct {
		old int
		on  clock4
	}
	type outKey struct {
		old, life int
		off, can  clock4
	}
	newIn := make(map[inKey]int)
	left := x.todoIn[:0]
	for _, i := range x.todoIn {
		k := x.Entries[i]
		on := p.on(v, i)
		if on != p.on(v, k) {
			key := inKey{k, on}
			r, ok := newIn[key]
			if !ok {
				newIn[key], x.Entries[i] = i, i
				continue
			}
			x.Entries[i] = r
		}
		left = append(left, i)
	}
	x.todoIn = left
	newOut := make(map[outKey]int)
	left = x.todoOut[:0]
	for _, i := range x.todoOut {
		k := x.Exits[i]
		a, b := p.exit[i], p.exit[k]
		if p.age[k] != p.age[i] || v[a[0]] != v[b[0]] || v[a[1]] != v[b[1]] {
			key := outKey{k, p.age[i], v[a[0]], v[a[1]]}
			r, ok := newOut[key]
			if !ok {
				newOut[key], x.Exits[i] = i, i
				continue
			}
			x.Exits[i] = r
		}
		left = append(left, i)
	}
	x.todoOut = left
}
func (x aliasMap4) check() (int, int) {
	assert(len(x.Entries) == entryCount4 && len(x.Exits) == exitCount4, "alias dimensions")
	count := func(m []int) int {
		n := 0
		for i, k := range m {
			assert(k >= 0 && k <= i && m[k] == k, "noncanonical alias")
			if k == i {
				n++
			}
		}
		return n
	}
	return count(x.Entries), count(x.Exits)
}

// Reuse the independently verified counts from Census. Only byte-identical
// signals on all dates and stocks, or a proven all-cash book, qualify here.
type folded4 struct {
	aliasMap4
	Grid, Census, Counts                   string
	Nonempty, Slots, RawSlots, Represented int64
}

func TestSpeed4Fold(t *testing.T) {
	defer protect()()
	start := time.Now()
	a := timelines4()
	x := aliases4()
	buf := make([]byte, a.spec.size*(clockWords4*8+2))
	stock := make([]clock4, a.spec.size)
	for j := range r.Stocks {
		a.read(j, buf, stock)
		x.split(a.spec, stock)
	}
	ne, no := x.check()
	f := folded4{aliasMap4: x.aliasMap4, Grid: gridHash4, Census: os.Getenv("QS_TIMING_CENSUS"), Counts: os.Getenv("QS_TIMING_STRIPES")}
	var parts []spanReport4
	dir := artifact4("COUNTS")
	b, e := os.ReadFile(filepath.Join(dir, "stripes.json"))
	must(e)
	assert(r.Hash(b) == f.Counts, "unexpected counts")
	must(json.Unmarshal(b, &parts))
	multiplicity := func(indices []int) []int64 {
		q := make([]int64, len(indices))
		for _, k := range indices {
			q[k]++
		}
		return q
	}
	entries, exits := multiplicity(f.Entries), multiplicity(f.Exits)
	covered := 0
	var total, unfolded, distinct int64
	for _, v := range parts {
		assert(v.Start == covered && v.End > v.Start && v.End <= entryCount4 && v.End-v.Start <= stripe4, "count order")
		values, e := os.ReadFile(filepath.Join(dir, fmt.Sprintf("work-%06d.bin", v.Start)))
		must(e)
		assert(int64(len(values)) == 4*v.Cells && r.Hash(values) == v.Counts, "workload file changed")
		at := 0
		var check int64
		for i := v.Start; i < v.End; i++ {
			for j := range exitCount4 {
				n := int64(binary.LittleEndian.Uint32(values[at:]))
				at += 4
				check += n
				if entries[i] == 0 || exits[j] == 0 {
					continue
				}
				copies := entries[i] * exits[j]
				f.Represented += copies
				distinct++
				unfolded += n * copies
				if n != 0 {
					f.Nonempty++
					f.Slots += n
				}
			}
		}
		assert(check == v.Cost && at == len(values), "position census mismatch")
		total += check
		covered = v.End
	}
	f.RawSlots = total
	assert(covered == entryCount4 && f.Represented == entryCount4*exitCount4 && distinct == int64(ne)*int64(no) && unfolded == total, "unfolding failed")
	out := jsonBytes(f)
	writeNew(filepath.Join(logDir4(), "aliases.json"), out)
	fmt.Printf("exact_entries=%d exact_exits=%d canonical_pairs=%d nonempty=%d active_slots=%d represented=%d slots=%d aliases=%s seconds=%.3f\n",
		ne, no, distinct, f.Nonempty, f.Slots, f.Represented, f.RawSlots, r.Hash(out), time.Since(start).Seconds())
}
