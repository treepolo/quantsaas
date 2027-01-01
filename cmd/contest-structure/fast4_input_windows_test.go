//go:build stage4capacity

package main

import (
	"cmp"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"os"
	"runtime"
	"slices"
	"time"

	r "quantsaas/internal/saas/reversal"
	v "quantsaas/internal/universe"
	f "quantsaas/internal/universe/twbatch"
)

type ranking4 struct {
	available day4
	sequence  [4][]uint16
	position  [][4]uint16
	strength  []float64
	breadth   float64
}
type pricesFast4 struct {
	meta     input4
	present  mask4
	sessions []f.Session
	rankings [dates4]ranking4
	names    []string
}

func raw4(block []byte, i int) (quote4, [4]float64) {
	var a [wordsPerSlot4]float64
	block = block[i*wordsPerSlot4*8:][:wordsPerSlot4*8]
	for k := range a {
		a[k] = math.Float64frombits(binary.LittleEndian.Uint64(block[8*k:]))
	}
	x := quote4{a[0], a[1], a[2], a[3], a[4], a[5], a[6], a[7], int64(binary.LittleEndian.Uint64(block[8*8:]))}
	return x, [4]float64{a[9], a[10], a[11], a[12]}
}

func openFast4() *pricesFast4 {
	start := time.Now()
	o, l, _ := timedInput()
	p := &pricesFast4{meta: loadMeta4(o, l), sessions: make([]f.Session, r.Stocks*dates4)}
	for i, m := range o.idx.Members {
		if i != 0 {
			assert(m.Symbol > p.names[i-1], "slot order")
		}
		p.names = append(p.names, m.Symbol)
	}
	terms := terms4()
	// The first score is the same rank used by the previous timing test.
	// The additional orderings are throughput fixtures, not selected models.
	scores := make([][3]float64, r.Stocks*dates4)
	for d := range p.rankings {
		p.rankings[d].strength = make([]float64, r.Stocks)
	}
	n := 0
	for w := 0; w < words4; w++ {
		block := tile4("tape", w, tileCells4*wordsPerSlot4, p.meta.Prices[w])
		for d := range p.rankings {
			row := &p.rankings[d]
			for j := 0; j < 64 && 64*w+j < r.Stocks; j++ {
				id := w*64 + j
				raw, stats := raw4(block, d*64+j)
				if raw.close == 0 {
					continue
				}
				n++
				p.present.add(d, id)
				at := d*r.Stocks + id
				p.sessions[at] = terms.Prepare(raw.open, raw.close, raw.upper, raw.lower, raw.split, raw.div,
					math.Floor(float64(raw.volume)/10), raw.upper > 0 && raw.low >= raw.upper, raw.lower > 0 && raw.high <= raw.lower)
				if stats[0] > 0 {
					row.strength[id] = stats[0]
					row.breadth = stats[3]
					row.available[w] |= 1 << j
					scores[at] = [3]float64{stats[1], stats[2], stats[0] + stats[1] + stats[2]}
				}
			}
		}
	}
	assert(n == r.Quoted, "all stock-days required")
	for d := range p.rankings {
		row := &p.rankings[d]
		row.position = make([][4]uint16, r.Stocks)
		base := make([]uint16, 0, r.Stocks)
		for id, strength := range row.strength {
			if strength > 0 {
				base = append(base, uint16(id))
			}
		}
		x := scores[d*r.Stocks : (d+1)*r.Stocks]
		for k := range row.sequence {
			ids := slices.Clone(base)
			slices.SortFunc(ids, func(a, b uint16) int {
				var code int
				if k == 0 {
					code = cmp.Compare(row.strength[b], row.strength[a])
				} else {
					code = cmp.Compare(x[b][k-1], x[a][k-1])
				}
				if code == 0 {
					return cmp.Compare(a, b)
				}
				return code
			})
			row.sequence[k] = ids
			for rank, id := range ids {
				row.position[id][k] = uint16(rank)
			}
		}
	}
	runtime.GC()
	fmt.Printf("loaded_s=%.3f quotes=%d days=%d stocks=%d\n", time.Since(start).Seconds(), n, dates4, r.Stocks)
	return p
}

// Load only a bounded stripe of entry roles. Validate the original tiles in
// each pass, including exits, before any account runs.
func (p *pricesFast4) masks(ids []int) []mask4 {
	out := make([]mask4, len(ids))
	size := (allIn4 + allOut4*2) * dates4 * 8
	data := make([]byte, size)
	for w := 0; w < words4; w++ {
		fp, e := os.Open(file4("input", w))
		must(e)
		st, e := fp.Stat()
		must(e)
		assert(st.Size() == int64(size), "signal tile length")
		_, e = io.ReadFull(fp, data)
		must(e)
		must(fp.Close())
		assert(r.Hash(data) == p.meta.Signals[w], "signal tile changed")
		for k, idx := range ids {
			src := data[idx*dates4*8:][:dates4*8]
			for d := 0; d < dates4; d++ {
				m := binary.LittleEndian.Uint64(src[d*8:])
				assert(m&^p.present[d][w] == 0, "signal without quote")
				out[k][d][w] = m
			}
		}
	}
	return out
}
func interval4(start, n int) []int {
	x := make([]int, n)
	for i := range x {
		x[i] = start + i
	}
	return x
}

// Test-only reader independent of the compact fill fields. Current day only.
type reference4 struct {
	input [words4]*os.File
	raw   []v.Price
	model *oracle4
}

func referencePrices4() *reference4 {
	x := &reference4{raw: make([]v.Price, r.Stocks), model: newOracle4()}
	for w := range x.input {
		fp, e := os.Open(file4("tape", w))
		must(e)
		x.input[w] = fp
	}
	return x
}
func (x *reference4) close() {
	for _, fp := range x.input {
		must(fp.Close())
	}
}
func (x *reference4) load(day int, names []string) {
	var block [64 * wordsPerSlot4 * 8]byte
	for w, fp := range x.input {
		_, e := fp.ReadAt(block[:], int64(day*len(block)))
		must(e)
		for j := 0; j < 64 && w*64+j < r.Stocks; j++ {
			id := w*64 + j
			q, _ := raw4(block[:], j)
			x.raw[id] = q.price(names[id])
		}
	}
}
