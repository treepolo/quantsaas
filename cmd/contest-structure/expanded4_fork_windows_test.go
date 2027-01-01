//go:build stage4capacity && amd64

package main

import (
	"bytes"
	"fmt"
	"slices"
	"testing"
	"unsafe"
)

// Sort the executable goals only. Day d is settled at d+1. The last
// closing target is retained in the input but cannot execute in this window.
func executable4(g *mask4) []byte {
	return unsafe.Slice((*byte)(unsafe.Pointer(g)), int(unsafe.Sizeof(day4{}))*(dates4-1))
}

type branchStats4 struct{ Steps, Leaves, Copies int }

// A branch starts with the exact parent book. A callback may consume the
// current balance for every identifier before we overwrite the scratch.
// No fingerprint, identical end-of-day holdings, or similar price is a key.
func (n *native4) fork4(p *pricesFast4, goals []mask4, visit func([]int, int, *nativeBook4)) branchStats4 {
	assert(len(goals) > 0 && len(goals) <= 128 && len(n.rows) == dates4, "fork dimensions")
	ids := interval4(0, len(goals))
	slices.SortFunc(ids, func(i, j int) int { return bytes.Compare(executable4(&goals[i]), executable4(&goals[j])) })
	var stats branchStats4
	book := (*nativeBook4)(aligned4(n.size))
	copies := make([]nativeBook4, len(ids)-1)
	n.simulate(book, p, &goals[ids[0]], 0, 1, nil)
	if visit != nil {
		visit(ids, 0, book)
	}
	var walk func([]int, int, int)
	walk = func(group []int, from, depth int) {
		first, last := &goals[group[0]], &goals[group[len(group)-1]]
		stop := from
		for stop < dates4-1 && first[stop] == last[stop] {
			stop++
		}
		if visit == nil {
			if stop > from {
				n.simulate(book, p, first, from+1, stop+1, nil)
			}
		} else {
			for d := from; d < stop; d++ {
				n.simulate(book, p, first, d+1, d+2, nil)
				visit(group, d+1, book)
			}
		}
		stats.Steps += stop - from
		if stop == dates4-1 {
			stats.Leaves++
			return
		}
		copies[depth] = *book
		for len(group) > 0 {
			end := 1
			for end < len(group) && goals[group[0]][stop] == goals[group[end]][stop] {
				end++
			}
			walk(group[:end], stop, depth+1)
			group = group[end:]
			if len(group) > 0 {
				*book = copies[depth]
				stats.Copies++
			}
		}
	}
	walk(ids, 0, 0)
	return stats
}

func TestSpeed4Fork(t *testing.T) {
	defer protect()()
	p := openFast4()
	m := expandedPanel4(p)
	n := nativeVariant4(3)
	defer n.dll.Release()
	n.bind(p, dates4)
	var s scratch4
	const size = 12
	goals := make([]mask4, size)
	refs := make([]*nativeBook4, size)
	for i := range goals {
		k := wide4 + 2*i
		s.combineMasks(&p.present, &m[0], &m[k+1], &m[k], p.meta.Age[baseOut4+i])
		goals[i] = s.goal
		for d := range n.rows {
			for w := range goals[i][d] {
				goals[i][d][w] &= n.rows[d].Valid[w]
			}
		}
		refs[i] = (*nativeBook4)(aligned4(n.size))
	}
	// Controlled divergences, including an identical history, a last-close
	// change, and different books that subsequently see the same targets.
	goals[1] = goals[0]
	goals[2] = goals[0]
	goals[2][dates4-1][0] ^= 1
	goals[3] = goals[0]
	goals[3][612] = goals[4][612]
	copy(goals[5][:800], goals[0][:800])
	var done [size]int
	audit := n.fork4(p, goals, func(ids []int, d int, b *nativeBook4) {
		for _, i := range ids {
			assert(done[i] == d, "branch ordering")
			n.simulate(refs[i], p, &goals[i], d, d+1, nil)
			assert(*refs[i] == *b, "fork state mismatch")
			done[i]++
		}
	})
	for _, v := range done {
		assert(v == dates4, "missing branch date")
	}
	assert(audit.Leaves <= size-2 && audit.Copies == audit.Leaves-1 && audit.Steps < size*(dates4-1), "branch coverage")
	fmt.Printf("books=%d dates=%d account_days=%d branches=%d different=0\n", size, dates4, size*dates4*36, audit.Leaves)
}
