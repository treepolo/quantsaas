//go:build stage4capacity && amd64

package main

import (
	"fmt"
	"math/rand/v2"
	"runtime"
	"testing"
)

// The buy at d-h is still the active instance at d exactly when there
// was no quoted exit in [d-h+1,d). On d itself expiry and exit agree.
// Thus early exits invalidate timers for all entries using one exit rule.
// Use two adjacent blocks of h-1 days, not a per-pair loop over securities.
type exitSchedule4 struct {
	off, can  *mask4
	cancelled mask4
	horizon   int
}

func (x *exitSchedule4) compile(present, off, can *mask4, h int) {
	assert(h > 0 && h <= dates4, "invalid horizon")
	x.off, x.can, x.horizon = off, can, h
	clear(x.cancelled[:])
	span := h - 1
	if span == 0 || h == dates4 {
		return
	}
	for base := span; base < dates4; base += span {
		stop := min(base+span, dates4)
		var suffix, prefix day4
		for d := base + span - 1; d >= base; d-- {
			j := d - span
			for w := range words4 {
				suffix[w] |= off[j][w] & present[j][w]
			}
			if d < stop {
				x.cancelled[d] = suffix
			}
		}
		for d := base; d < stop; d++ {
			for w := range words4 {
				x.cancelled[d][w] |= prefix[w]
				prefix[w] |= off[d][w] & present[d][w]
			}
		}
	}
}
func (x *exitSchedule4) apply(s *scratch4, present, on *mask4) {
	var held, late day4
	// Only reads earlier rows written by this call. No clear between pairs.
	for d := range dates4 {
		var expiry day4
		if d >= x.horizon {
			expiry = s.expires[d-x.horizon]
		}
		for w, q := range present[d] {
			due := late[w] | (expiry[w] &^ x.cancelled[d][w])
			late[w] = due &^ q
			bought := on[d][w] & x.can[d][w] &^ held[w]
			sold := held[w] & q & (x.off[d][w] | due)
			held[w] = held[w]&^sold | bought
			s.expires[d][w] = bought
			s.goal[d][w] = held[w] & q
		}
	}
}

func TestSpeed4Schedule(t *testing.T) {
	defer protect()()
	rng := rand.New(rand.NewPCG(754, 91))
	var present, off, on, can mask4
	var optimized, original scratch4
	var schedule exitSchedule4
	count := 0
	for _, h := range []int{1, 2, 3, 5, 17, 64, 127, 600, 615, 1227, 1228} {
		for d := range dates4 {
			// Include illiquid stocks, prolonged quote gaps and
			// alternating early exits. Do not fill the padding bits.
			for w := range words4 - 1 {
				q := rng.Uint64() | rng.Uint64()
				if d%100 < 8 {
					q = 0
				}
				present[d][w] = q
				f := rng.Uint64() & rng.Uint64()
				if w%2 == 0 {
					f = 0
				}
				off[d][w] = f & q
				can[d][w] = q &^ f & rng.Uint64()
				on[d][w] = rng.Uint64() & q
			}
		}
		schedule.compile(&present, &off, &can, h)
		for i := range 2 {
			if i == 1 {
				for d := range dates4 {
					for w := range words4 {
						on[d][w] ^= present[d][w]
					}
				}
			}
			original.combineMasks(&present, &on, &can, &off, h)
			schedule.apply(&optimized, &present, &on)
			assert(original.goal == optimized.goal, "expiry schedule mismatch")
			count++
		}
	}
	fmt.Printf("synthetic_paths=%d different=0\n", count)
}

// Exercise the same path a full grid traversal would use. Rows are loaded
// by the actual expanded indices rather than the legacy probe offsets.
func TestSpeed4Linked(t *testing.T) {
	defer protect()()
	p := openFast4()
	control := expandedPanel4(p)
	spec := loadGrid4(p.meta).slots()
	runtime.GC()
	c := bank4(spec)
	defer c.close()
	n := nativeVariant4(6)
	defer n.dll.Release()
	n.bind(p, dates4)
	var baseline, computed scratch4
	entries := make([]mask4, wide4)
	for i := range entries {
		c.entry((2*i+1)*entryCount4/32, &entries[i])
		assert(entries[i] == control[i], "entry identity")
	}
	var schedule exitSchedule4
	var off, can mask4
	var pairs, checked int
	for b := range wide4 {
		id := (2*b + 1) * exitCount4 / 32
		c.exit(id, &off, &can)
		assert(off == control[wide4+2*b] && can == control[wide4+2*b+1] && spec.age[id] == p.meta.Age[baseOut4+b], "exit identity")
		schedule.compile(&p.present, &off, &can, spec.age[id])
		for i := range entries {
			schedule.apply(&computed, &p.present, &entries[i])
			baseline.combineMasks(&p.present, &control[i], &control[wide4+2*b+1], &control[wide4+2*b], p.meta.Age[baseOut4+b])
			assert(computed.goal == baseline.goal, "linked target mismatch")
			pairs++
			if i == b {
				n.verify(p, &computed.goal)
				checked++
			}
		}
	}
	assert(pairs == wide4*wide4 && checked == wide4, "linked coverage")
	fmt.Printf("pairs=%d decisions=%d account_days=%d different=0\n", pairs, pairs*dates4*len(n.rows[0].Keys), checked*dates4*36)
}
