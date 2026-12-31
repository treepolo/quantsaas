package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	r "quantsaas/internal/saas/reversal"
	s "quantsaas/internal/saas/structures"
	u "quantsaas/internal/universe/structure"
	"time"
)

func (a *accumulator) writeMasks(batch string) {
	var b bytes.Buffer
	for _, p := range [][]uint64{a.ready, a.new, a.active, a.off, a.groups} {
		must(binary.Write(&b, binary.LittleEndian, p))
	}
	name := fmt.Sprintf("mask-%s-%s", batch, a.ID)
	writeNew(path(name+".bin"), b.Bytes())
	save(name+".json", section{name + ".bin", r.Hash(b.Bytes()), b.Len()})
}
func (o *origin) study(label string, size int) {
	assert(s.Code.MatchString(label), "label")
	var batch s.Batch
	read("batch-"+label+".json", &batch)
	assert(batch.Round == label, "batch")
	o.evaluate(batch, size, true)
}
func (o *origin) evaluate(batch s.Batch, size int, keepMasks bool) {
	start := time.Now()
	label := batch.Round
	part, rules, dst, err := batch.Prepare()
	must(err)
	part.SourceHash = r.Hash(jsonBytes(batch))
	name := "result-" + label + ".json"
	full := size == r.Stocks
	program, err := u.Compile(rules, s.Fields())
	must(err)
	if full {
		if _, e := os.Stat(path(name)); e == nil {
			var stored s.Partition
			read(name, &stored)
			assert(stored.SourceHash == part.SourceHash && stored.Metadata == part.Metadata && len(stored.Items) == len(part.Items), "stale results")
			fmt.Printf("existing %s rules=%d settings=%d\n", label, len(part.Items), len(dst))
			return
		}
	}
	if size <= 0 {
		fmt.Printf("compiled %s rules=%d settings=%d\n", label, len(part.Items), len(dst))
		return
	}
	assert(len(rules) <= 300, "split into smaller work units without changing research coverage")
	w := o.open(size, program.Inputs)
	defer w.close()
	w.baseline()
	var wk work
	wk.setup()
	var space u.Workspace
	data := make([]accumulator, len(dst))
	for j, v := range dst {
		data[j].Result = *v
		if full && keepMasks && v.Setting == "原設定" {
			data[j].masks(r.AllBars)
		}
	}
	offset := 0
	for j := 0; j < size; j++ {
		if j%64 == 0 {
			w.block(j)
		}
		x := w.stock(j, true)
		sig, days := wk.signals[:len(x.b)], wk.days[:len(x.b)]
		must(program.Signals(x.frame, &space, func(k int, out u.Outputs) {
			u.Decisions(x.frame.Calendar, x.m.Start, out, sig)
			trades, tail := u.Replay(x.tape, x.m.Start, sig, days, wk.trades)
			data[k].score(w, &x, sig, days, trades, tail, offset)
		}))
		if len(x.turns) > 0 {
			offset += x.turns[len(x.turns)-1].Group
		}
	}
	for j := range data {
		v := &data[j]
		v.finish(full)
		if full && v.active != nil {
			v.writeMasks(label)
		}
		*dst[j] = v.Result
	}
	if full {
		save(name, part)
	}
	fmt.Printf("%s stocks=%d rules=%d settings=%d groups=%d seconds=%.2f\n", label, size, len(part.Items), len(dst), offset, time.Since(start).Seconds())
}
