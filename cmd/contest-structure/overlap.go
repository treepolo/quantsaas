package main

import (
	"encoding/binary"
	"fmt"
	"math/bits"
	"os"
	r "quantsaas/internal/saas/reversal"
	s "quantsaas/internal/saas/structures"
)

type maskRef struct {
	label, id                            string
	starts, stops, active, known, groups int
}

func seriesRefs(labels []string) []maskRef {
	var list []maskRef
	ids := map[string]bool{}
	for _, code := range labels {
		assert(s.Code.MatchString(code), "invalid batch id")
		var part s.Partition
		read("result-"+code+".json", &part)
		var batch s.Batch
		read("batch-"+code+".json", &batch)
		assert(batch.Round == code && part.Metadata.Round == code && part.SourceHash == r.Hash(jsonBytes(batch)) && len(batch.Rules) == len(part.Items), "batch inputs")
		for j, v := range part.Items {
			i := v.Rule.ID
			assert(s.Code.MatchString(i) && batch.Rules[j].ID == i && !ids[i], "duplicate or different rule")
			ids[i] = true
			q := v.Result.Total.Observations
			list = append(list, maskRef{code, i, q.Starts, q.Stops, q.Active, q.Eligible - q.Unknown, v.Result.Catch.GroupsTouched})
		}
	}
	return list
}

type masks struct{ ready, on, target, off, groups []uint64 }

func pop(a []uint64) int {
	v := 0
	for _, q := range a {
		v += bits.OnesCount64(q)
	}
	return v
}
func (m masks) at(k int, x []uint64) bool { return x[k>>6]&(uint64(1)<<(k&63)) != 0 }
func (v maskRef) load() masks {
	name := "mask-" + v.label + "-" + v.id
	var entry section
	read(name+".json", &entry)
	nb, ng := (r.AllBars+63)/64, (5714+63)/64
	assert(entry.File == name+".bin" && entry.Bytes == 8*(4*nb+ng), "mask index")
	data, e := os.ReadFile(path(entry.File))
	must(e)
	assert(len(data) == entry.Bytes && r.Hash(data) == entry.Hash, "mask seal")
	a := make([]uint64, entry.Bytes/8)
	for i := range a {
		a[i] = binary.LittleEndian.Uint64(data[i*8:])
	}
	m := masks{a[:nb], a[nb : 2*nb], a[2*nb : 3*nb], a[3*nb : 4*nb], a[4*nb:]}
	assert(pop(m.ready) == v.known && pop(m.on) == v.starts && pop(m.target) == v.active && pop(m.off) == v.stops && pop(m.groups) == v.groups, "mask counts")
	return m
}
func relate(a, b masks) s.Overlap {
	d := s.Overlap{}
	for j, x := range a.target {
		y := b.target[j]
		z := a.ready[j] & b.ready[j]
		d.Known += bits.OnesCount64(z)
		d.ActiveA += bits.OnesCount64(x & z)
		d.ActiveB += bits.OnesCount64(y & z)
		d.Both += bits.OnesCount64(x & y & z)
		d.Neither += bits.OnesCount64(z &^ (x | y))
		d.Enters += bits.OnesCount64(a.on[j] & b.on[j])
		d.Exits += bits.OnesCount64(a.off[j] & b.off[j])
		d.FlipAB += bits.OnesCount64(a.off[j] & b.on[j])
		d.FlipBA += bits.OnesCount64(b.off[j] & a.on[j])
		d.AtOdds += bits.OnesCount64((a.off[j] & y) | (b.off[j] & x))
	}
	for j, x := range a.groups {
		y := b.groups[j]
		d.AOnly += bits.OnesCount64(x &^ y)
		d.BOnly += bits.OnesCount64(y &^ x)
		d.Common += bits.OnesCount64(x & y)
	}
	assert(d.Neither+d.ActiveA+d.ActiveB-d.Both == d.Known, "overlap")
	return d
}
func overlap(key string, labels []string) {
	assert(s.Code.MatchString(key), "bad output")
	refs := seriesRefs(labels)
	n := len(refs)
	out := s.Universe{Labels: labels}
	for _, v := range refs {
		out.IDs = append(out.IDs, v.id)
	}
	const tile = 40
	for j := 0; j < n; j += tile {
		block := make([]masks, min(tile, n-j))
		for i := range block {
			block[i] = refs[i+j].load()
		}
		for k := j + 1; k < n; k++ {
			var b masks
			if k-j < len(block) {
				b = block[k-j]
			} else {
				b = refs[k].load()
			}
			for i, a := range block {
				if i+j >= k {
					break
				}
				d := relate(a, b)
				d.A, d.B = refs[i+j].id, refs[k].id
				out.Pairs = append(out.Pairs, d)
			}
		}
	}
	assert(len(out.Pairs) == n*(n-1)/2 && n >= 2, "pair count")
	save("overlap-"+key+".json", out)
	fmt.Printf("overlap rules=%d pairs=%d\n", n, len(out.Pairs))
}
