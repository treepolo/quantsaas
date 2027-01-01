//go:build stage4capacity

package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	t "quantsaas/internal/saas/contesttrain"
	r "quantsaas/internal/saas/reversal"
	s "quantsaas/internal/saas/structures"
	u "quantsaas/internal/universe/structure"
)

// Only the training-only capacity test can produce or read these tiles.
// Operator names, settings and results are never written to the timing log.
const (
	baseIn4       = 799
	baseOut4      = 16
	wide4         = 16
	allIn4        = baseIn4 + wide4
	allOut4       = baseOut4 + wide4
	wordsPerSlot4 = 13
	tileCells4    = 64 * dates4
	schema4       = "price-mask-v1"
)

type input4 struct {
	Format, Archive    string
	EnterMap, LeaveMap [860]int
	Probes             [16]int
	Age                [allOut4]int
	Prices, Signals    [words4]string
	Quoted, Check      int
}

func benchDir4() string {
	id := os.Getenv("QS_TIMING_INPUT")
	assert(s.Code.MatchString(id), "missing or invalid timing directory")
	return filepath.Join(".cache", "fast4", id)
}
func file4(label string, word int) string {
	return filepath.Join(benchDir4(), fmt.Sprintf("%s-%02d.bin", label, word))
}
func saveTile4(label string, word int, data []uint64) string {
	b, e := binary.Append(nil, binary.LittleEndian, data)
	must(e)
	writeNew(file4(label, word), b)
	return r.Hash(b)
}
func tile4(label string, word int, n int, h string) []byte {
	f := file4(label, word)
	st, e := os.Lstat(f)
	must(e)
	assert(st.Mode().IsRegular() && st.Size() == int64(n)*8, "unexpected tile")
	data, e := os.ReadFile(f)
	must(e)
	assert(r.Hash(data) == h, "timing input changed")
	return data
}

// Keep all source identities. Two entries may share an evaluation only after
// exact literal substitution. The exit role also owns the signal's horizon.
func rolePlan4(l *s.Library, a *s.Article, meta *input4) ([]u.Rule, []u.Rule) {
	samples := count4(l, a)
	entries := map[string]int{}
	exits := map[string]int{}
	var raw, in, out []u.Rule
	canon := func(x string) string {
		return strings.Join(strings.Fields(strings.NewReplacer("(", " ( ", ")", " ) ").Replace(x)), " ")
	}
	for _, line := range a.Lineage {
		b := roundContent(line.Round)
		for _, item := range b.Items {
			z := item.Rule
			k := len(raw)
			assert(z.ID == l.Rules[k].ID, "source offset")
			raw = append(raw, z)
			en := literal(z)
			z.Enter = z.Leave
			ex := literal(z)
			ek, lk := canon(en), fmt.Sprintf("%s/%d", canon(ex), z.Horizon)
			if _, ok := entries[ek]; !ok {
				entries[ek] = len(in)
				in = append(in, u.Rule{Enter: en, Leave: "0", Horizon: 1})
			}
			if _, ok := exits[lk]; !ok {
				exits[lk] = len(out)
				out = append(out, u.Rule{Enter: "0", Leave: ex, Horizon: z.Horizon})
			}
			meta.EnterMap[k], meta.LeaveMap[k] = entries[ek], exits[lk]
		}
	}
	assert(len(raw) == 860 && len(in) == baseIn4 && len(out) == baseOut4, "unexpected original coverage")
	for i := 0; i < wide4; i++ {
		id, ok := entries[canon(samples[i].Enter)]
		assert(ok && canon(samples[i].Leave) == canon(out[i].Leave) && samples[i].Horizon == out[i].Horizon, "old capacity probe")
		meta.Probes[i] = id
		x := samples[wide4+i]
		in = append(in, u.Rule{Enter: x.Enter, Leave: "0", Horizon: 1})
		out = append(out, u.Rule{Enter: "0", Leave: x.Leave, Horizon: x.Horizon})
	}
	for i, z := range out {
		meta.Age[i] = z.Horizon
	}
	return append(in, out...), raw
}

type group4 struct {
	first   int
	program *u.Program
}

func compile4(rules []u.Rule, req map[string]bool) []group4 {
	var groups []group4
	for i := 0; i < len(rules); i += 48 {
		c, e := u.Compile(rules[i:min(i+48, len(rules))], s.Fields())
		must(e)
		groups = append(groups, group4{i, c})
		for key := range c.Inputs {
			req[key] = true
		}
	}
	return groups
}

func flags4(data []uint64, slot int) []uint64 { return data[slot*dates4 : (slot+1)*dates4] }
func (g group4) evaluate(x *stock, space *u.Workspace, bit uint64, data []uint64) {
	must(g.program.Signals(x.frame, space, func(i int, q u.Outputs) {
		i += g.first
		if i < allIn4 {
			v := flags4(data, i)
			for j := x.m.Start; j < len(q.Enter); j++ {
				if q.Enter[j] > 0 && !math.IsInf(q.Enter[j], 0) {
					v[x.frame.Calendar[j]-r.Warm] |= bit
				}
			}
			return
		}
		id := allIn4 + 2*(i-allIn4)
		off, can := flags4(data, id), flags4(data, id+1)
		for j := x.m.Start; j < len(q.Leave); j++ {
			d := x.frame.Calendar[j] - r.Warm
			if q.Leave[j] > 0 {
				off[d] |= bit
			} else if q.Leave[j] <= 0 && !math.IsInf(q.Leave[j], 0) {
				can[d] |= bit
			}
		}
	}))
}
func checkOriginal4(groups []group4, x *stock, space *u.Workspace, meta *input4, data []uint64) {
	for _, g := range groups {
		must(g.program.Signals(x.frame, space, func(i int, q u.Outputs) {
			slot := g.first + i
			exit := meta.LeaveMap[slot]
			assert(q.Horizon == meta.Age[exit], "age changed")
			en := flags4(data, meta.EnterMap[slot])
			off, can := flags4(data, allIn4+2*exit), flags4(data, allIn4+2*exit+1)
			for j := x.m.Start; j < len(q.Enter); j++ {
				d := x.frame.Calendar[j] - r.Warm
				assert((en[d]&1 != 0) == (q.Enter[j] > 0 && !math.IsInf(q.Enter[j], 0)) &&
					(off[d]&1 != 0) == (q.Leave[j] > 0) && (can[d]&1 != 0) == (q.Leave[j] <= 0 && !math.IsInf(q.Leave[j], 0)), "literal binding mismatch")
				meta.Check++
			}
		}))
	}
}

// Store raw, unrounded execution inputs and only causal ranking information.
// Neither turning points nor future labels can enter this format.
func prices4(o *origin, j int, q *stock, dst []uint64) int {
	source, e := t.Load(t.Root, t.ArchiveOwner, o.quotes.Members[j])
	must(e)
	price := q.frame.Price
	n := 0
	for _, row := range source.Bars {
		if row.C == 0 {
			continue
		}
		k := n
		n++
		if k < q.m.Start {
			continue
		}
		y := q.tape[k]
		assert(row.I == y.T && row.I >= r.Warm && row.I < r.Days && row.Volume >= 0, "price tile")
		rank := price["rank20"][k]
		eff, accel := 0., 0.
		if rank > 0 {
			assert(k >= 20 && q.frame.Calendar[k-20] == row.I-20, "ranking warmup")
			travel := 0.
			for h := k - 19; h <= k; h++ {
				travel += math.Abs(price["c"][h] - price["c"][h-1])
			}
			if travel > 0 {
				eff = (price["c"][k] - price["c"][k-20]) / travel
			}
			accel = price["rank10"][k] - price["rank10"][k-10]
			assert(!math.IsNaN(eff+accel+price["advance20"][k]), "incomplete causal data")
		}
		base := ((row.I-r.Warm)*64 + j%64) * wordsPerSlot4
		for i, v := range [...]float64{row.O, row.H, row.L, row.C, y.Upper, y.Lower, y.Share, y.Dividend, 0, rank, eff, accel, price["advance20"][k]} {
			dst[base+i] = math.Float64bits(v)
		}
		dst[base+8] = uint64(row.Volume)
	}
	assert(n == q.m.Count, "compressed count")
	return n - q.m.Start
}

func TestSpeed4Prepare(t *testing.T) {
	defer protect()()
	start := time.Now()
	o, l, a := timedInput()
	meta := input4{Format: schema4, Archive: l.Source.ArchiveID}
	rules, raw := rolePlan4(l, a, &meta)
	req := map[string]bool{"rank10": true, "rank20": true, "advance20": true}
	groups := compile4(rules, req)
	check := compile4(raw, req)
	runtime.GC()
	w := o.open(r.Stocks, req)
	defer w.close()
	prep := time.Since(start)
	sigs := make([]uint64, (allIn4+2*allOut4)*dates4)
	prices := make([]uint64, tileCells4*wordsPerSlot4)
	var spaces [4]u.Workspace
	var oracle u.Workspace
	for block := 0; block < words4; block++ {
		clear(sigs)
		clear(prices)
		w.block(block * 64)
		for j := block * 64; j < min((block+1)*64, r.Stocks); j++ {
			x := w.stock(j, true)
			meta.Quoted += prices4(o, j, &x, prices)
			var wg sync.WaitGroup
			for worker := range spaces {
				wg.Add(1)
				go func() {
					defer wg.Done()
					for k := worker; k < len(groups); k += len(spaces) {
						groups[k].evaluate(&x, &spaces[worker], 1<<(j%64), sigs)
					}
				}()
			}
			wg.Wait()
			if j%64 == 0 {
				checkOriginal4(check, &x, &oracle, &meta, sigs)
			}
		}
		meta.Prices[block] = saveTile4("tape", block, prices)
		meta.Signals[block] = saveTile4("input", block, sigs)
	}
	assert(meta.Quoted == r.Quoted && meta.Check > 0, "training coverage mismatch")
	payload := jsonBytes(meta)
	writeNew(filepath.Join(benchDir4(), "input.json"), payload)
	fmt.Printf("source_s=%.3f total_prepare_s=%.3f stocks=%d quotes=%d blocks=%d mapping_checks=%d id=%s\n", prep.Seconds(), time.Since(start).Seconds(), r.Stocks, meta.Quoted, words4, meta.Check, r.Hash(payload))
}

func loadMeta4(o *origin, l *s.Library) input4 {
	b, e := os.ReadFile(filepath.Join(benchDir4(), "input.json"))
	must(e)
	assert(r.Hash(b) == os.Getenv("QS_TIMING_HASH"), "unexpected input digest")
	var m input4
	must(json.Unmarshal(b, &m))
	assert(m.Format == schema4 && m.Archive == l.Source.ArchiveID && m.Quoted == r.Quoted && o.idx.Valid() && m.Check > 0, "timing version")
	assert(bytes.Equal(b, jsonBytes(m)), "noncanonical timing source")
	return m
}
