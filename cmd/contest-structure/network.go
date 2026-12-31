package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"os"
	r "quantsaas/internal/saas/reversal"
	s "quantsaas/internal/saas/structures"
	u "quantsaas/internal/universe/structure"
	"time"
)

// Observations are indexed by #2 quote ordinal, never by future cohort assignment.
type netBlock struct {
	File, SHA string
	Count     int
}
type networkIndex struct {
	Version, Origin              string
	Period, Lag, Rows, Connected int
	Blocks                       []netBlock
}
type netLine [4][3]float32

func netName(n, lag int) string { return fmt.Sprintf("peer-%d-%d", n, lag) }
func (o *origin) network(n, lag, size int) {
	key := netName(n, lag)
	full := size == r.Stocks
	started := time.Now()
	if full {
		if _, e := os.Stat(path(key + ".json")); e == nil {
			verifyNetwork(n, lag)
			fmt.Println(key, "verified existing")
			return
		}
	}
	changes := make([][]float64, size)
	times := make([][]uint16, size)
	for j, m := range o.idx.Members[:size] {
		row := make([]float64, r.Days)
		for d := range row {
			row[d] = math.NaN()
		}
		b, e := o.view.Series(m)
		must(e)
		for k, x := range b {
			if r.Adjacent(b, k) {
				row[x.Time] = x.C/b[k-1].C - 1
			}
			times[j] = append(times[j], x.Time)
		}
		changes[j] = row
	}
	model := u.NewMarket(u.Center(changes), n, lag)
	changes = nil
	h := networkIndex{Version: s.Version, Origin: s.Origin, Period: n, Lag: lag}
	for start := 0; start < size; start += 64 {
		end := min(size, start+64)
		var buffer bytes.Buffer
		for j := start; j < end; j++ {
			peers := model.For(j)
			lines := make([]netLine, len(times[j]))
			for k, d := range times[j] {
				p := peers[d]
				if p.Similar.Count > 0 && p.Leading.Count > 0 {
					h.Connected++
				}
				for z, v := range [4]u.PeerState{p.Similar, p.Leading, p.Following, p.Inverse} {
					x, b, w := v.Stats()
					lines[k][z] = [3]float32{float32(x), float32(b), float32(w)}
				}
			}
			h.Rows += len(lines)
			must(binary.Write(&buffer, binary.LittleEndian, lines))
		}
		f := fmt.Sprintf("%s-%02d.bin", key, start/64)
		h.Blocks = append(h.Blocks, netBlock{File: f, SHA: r.Hash(buffer.Bytes()), Count: buffer.Len() / 48})
		if full {
			writeNew(path(f), buffer.Bytes())
		}
	}
	if full {
		assert(h.Rows == r.AllBars, "network incomplete")
		save(key+".json", h)
		verifyNetwork(n, lag)
	}
	fmt.Printf("%s stocks=%d all=%d connected=%d seconds=%.3f\n", key, size, h.Rows, h.Connected, time.Since(started).Seconds())
}
func netIndex(n, lag int) networkIndex {
	var x networkIndex
	read(netName(n, lag)+".json", &x)
	assert(x.Version == s.Version && x.Origin == s.Origin && x.Rows == r.AllBars && x.Period == n && x.Lag == lag && len(x.Blocks) == (r.Stocks+63)/64, "network source")
	return x
}
func (x networkIndex) chunk(id int) []byte {
	b := x.Blocks[id]
	assert(b.File == fmt.Sprintf("%s-%02d.bin", netName(x.Period, x.Lag), id) && b.Count <= r.Days*64, "network file")
	f, e := os.Open(path(b.File))
	must(e)
	defer f.Close()
	data, e := io.ReadAll(io.LimitReader(f, int64(48*b.Count)+1))
	must(e)
	assert(len(data) == 48*b.Count && r.Hash(data) == b.SHA, "network chunk")
	return data
}
func verifyNetwork(n, lag int) {
	x := netIndex(n, lag)
	rows := 0
	for id := range x.Blocks {
		rows += len(x.chunk(id)) / 48
	}
	assert(rows == r.AllBars, "network readback")
}
func (o *origin) networks() {
	for _, n := range []int{60, 20, 120, 240} {
		for _, lag := range []int{1, 5} {
			o.network(n, lag, r.Stocks)
		}
	}
}
