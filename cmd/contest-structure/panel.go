package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"os"
	r "quantsaas/internal/saas/reversal"
	s "quantsaas/internal/saas/structures"
	u "quantsaas/internal/universe/structure"
	"time"
)

type section struct {
	File, Hash string
	Bytes      int
}
type panelIndex struct {
	Source string
	Period int
	Bins   []section
}

func periodName(n int) string { return fmt.Sprintf("panel-%d", n) }
func (o *origin) panel(n, size int) {
	start := time.Now()
	base := periodName(n)
	if _, err := os.Stat(path(base + ".json")); err == nil && size == r.Stocks {
		loadPanel(n)
		return
	}
	days := make([][]u.Point, r.Days)
	num := 0
	for _, m := range o.idx.Members[:size] {
		b, e := o.view.Series(m)
		must(e)
		quotes := make([]u.Quote, len(b))
		for j, v := range b {
			quotes[j] = u.Quote{Index: int(v.Time), O: v.O, H: v.H, L: v.L, C: v.C}
		}
		u.Paint(quotes, m.From, n, days)
		num += len(b)
	}
	rows := make([]u.RankRow, num)
	day := u.Panel(days, rows)
	seen := 0
	for _, v := range day {
		seen += v.Count
	}
	count := 0
	for _, x := range rows {
		if !math.IsNaN(float64(x.Rank)) {
			count++
			assert(x.Rank > 0 && x.Rank <= 1 && x.Risk > 0 && x.Risk <= 1, "rank")
		}
	}
	assert(count == seen && seen > 0, "day totals")
	if size == r.Stocks {
		var idx = panelIndex{Source: s.Origin, Period: n}
		arr := make([]breadthPacket, r.Days)
		for j, v := range day {
			arr[j] = breadthPacket{v.Mean, v.Up, v.Over, v.Max, v.Min, v.Scatter, v.Rotation, int64(v.Count)}
		}
		for id, v := range []any{rows, arr} {
			var b bytes.Buffer
			must(binary.Write(&b, binary.LittleEndian, v))
			f := fmt.Sprintf("%s-%d.bin", base, id)
			idx.Bins = append(idx.Bins, section{f, r.Hash(b.Bytes()), b.Len()})
			writeNew(path(f), b.Bytes())
		}
		save(base+".json", idx)
		loadPanel(n)
	}
	fmt.Printf("panel n=%d stocks=%d defined=%d seconds=%.2f\n", n, size, count, time.Since(start).Seconds())
}

type groupData struct {
	rows   []u.RankRow
	market []u.Breadth
}
type breadthPacket struct {
	Mean, Up, Over, Max, Min, Scatter, Rotation float64
	Count                                       int64
}

func loadPanel(n int) groupData {
	var idx panelIndex
	base := periodName(n)
	read(base+".json", &idx)
	assert(idx.Period == n && idx.Source == s.Origin && len(idx.Bins) == 2, "index")
	data := groupData{make([]u.RankRow, r.AllBars), make([]u.Breadth, r.Days)}
	for id, item := range idx.Bins {
		assert(item.File == fmt.Sprintf("%s-%d.bin", base, id), "panel file")
		buf, e := os.ReadFile(path(item.File))
		must(e)
		assert(len(buf) == item.Bytes && r.Hash(buf) == item.Hash, "panel integrity")
		if id == 0 {
			must(binary.Read(bytes.NewReader(buf), binary.LittleEndian, data.rows))
		} else {
			arr := make([]breadthPacket, r.Days)
			must(binary.Read(bytes.NewReader(buf), binary.LittleEndian, arr))
			for j, v := range arr {
				data.market[j] = u.Breadth{Mean: v.Mean, Up: v.Up, Over: v.Over, Max: v.Max, Min: v.Min, Scatter: v.Scatter, Rotation: v.Rotation, Count: int(v.Count)}
			}
		}
	}
	return data
}
